package wireguard

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxdatagram"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/wireguard-go/conn"
)

var _ conn.Bind = (*ClientBind)(nil)

// clientBindDialTimeout bounds the detour dial in connect() (lx: SPEC 071).
// C.TCPTimeout (15 s) is the established probe budget (SPEC 052): generous for
// a slow-but-alive detour chain, finite for a dead one. A var, not a const —
// tests shrink it to keep the red/green run fast.
var clientBindDialTimeout = C.TCPTimeout

type ClientBind struct {
	ctx                 context.Context
	logger              logger.Logger
	bindCtx             context.Context
	bindDone            context.CancelFunc
	dialer              N.Dialer
	reservedAccess      sync.RWMutex
	reservedForEndpoint map[netip.AddrPort][3]uint8
	reservedSet         atomic.Bool // lx: SPEC 026 — some entry of reservedForEndpoint is non-zero
	connAccess          sync.Mutex
	conn                atomic.Pointer[wireConn]
	done                chan struct{}
	destination         M.Socksaddr
	reserved            [3]uint8
	dials               *adapter.SocketDialGate // lx: SPEC 210
	stopped             atomic.Bool             // lx: SPEC 210 — stopDial until the next Open
	dialCancel          atomic.Pointer[context.CancelFunc]
}

func NewClientBind(ctx context.Context, logger logger.Logger, dialer N.Dialer, destination M.Socksaddr, reserved [3]uint8) *ClientBind {
	return &ClientBind{
		ctx:                 ctx,
		logger:              logger,
		dialer:              dialer,
		reservedForEndpoint: make(map[netip.AddrPort][3]uint8),
		done:                make(chan struct{}),
		destination:         destination,
		reserved:            reserved,
	}
}

// hasReserved reports whether any Cloudflare "reserved" value is configured
// (WARP). When none is set the bind must leave bytes 1-3 untouched, so a plain
// WireGuard / AmneziaWG endpoint keeps its magic header intact.
//
// It is asked per received packet, while the endpoint resolver of a domain peer
// writes the map on every handshake, so it reads a flag kept by the writer and
// never the map.
func (c *ClientBind) hasReserved() bool {
	return c.reserved != [3]uint8{} || c.reservedSet.Load()
}

func (c *ClientBind) connect() (*wireConn, error) {
	serverConn := c.conn.Load()
	if serverConn != nil {
		select {
		case <-serverConn.done:
		default:
			return serverConn, nil
		}
	}
	c.connAccess.Lock()
	defer c.connAccess.Unlock()
	select {
	case <-c.done:
		return nil, net.ErrClosed
	default:
	}
	serverConn = c.conn.Load()
	if serverConn != nil {
		select {
		case <-serverConn.done:
		default:
			return serverConn, nil
		}
	}
	// lx: SPEC 071/072 — bound the dial. It runs while holding connAccess, and a
	// detour dial into a half-alive node can block forever (field dump: 54
	// minutes inside an unread XHTTP upload pipe), starving every Send, the
	// bind's own Close, and — through the bind-close chain — the process-wide
	// pause manager. The deadline bounds the whole XHTTP raise because the
	// XHTTP dial itself parks until the HTTP layer has adopted the upload body
	// (lx: SPEC 077; until then SPEC 050's watchDialContext reached a blocked
	// pipe write from outside the dial): a raise that FAILS fails the dial with
	// its cause, a raise that outlives this deadline fails it with the context
	// error, and a raise that fails after the conn was handed up breaks the
	// pipe itself (v2rayxhttp fail paths, SPEC 072). The deadline never reaches
	// past the dial: XHTTP requests ride a conn-scoped context under the
	// transport lifetime, so this timer firing after the return does not abort
	// a healthy conn (the lx.27-rc.2 field dump showed the opposite arrangement
	// cycling every detour conn at 15 s and re-rolling the raise dice until the
	// freeze hit).
	dialCtx, dialCancel := context.WithTimeout(c.bindCtx, clientBindDialTimeout)
	// lx:begin SPEC 210 — see stopDial
	c.dialCancel.Store(&dialCancel)
	defer c.dialCancel.Store(nil)
	if c.stopped.Load() {
		dialCancel()
		return nil, net.ErrClosed
	}
	if err := c.dials.Enter(dialCtx); err != nil {
		dialCancel()
		if err == net.ErrClosed {
			err = errDialRefused
		}
		return nil, err
	}
	defer c.dials.Leave()
	// lx:end SPEC 210
	dialCtx, carrier := adapter.ContextWithCarrierRecord(dialCtx) // lx: SPEC 060 — which outbound carries the socket
	dialCtx, nodeSocket := adapter.ContextWithNodeSocket(dialCtx) // lx: SPEC 210 — the endpoints below stay awake under it
	udpConn, err := c.dialer.ListenPacket(dialCtx, c.destination)
	if err != nil {
		nodeSocket.Closed() // lx: SPEC 210
		dialCancel()
		return nil, err
	}
	serverConn = &wireConn{
		PacketConn: bufio.NewPacketConn(udpConn),
		done:       make(chan struct{}),
		path:       lxdatagram.GuardPath(udpConn, carrier), // lx: SPEC 060
		nodeSocket: nodeSocket,                             // lx: SPEC 210
	}
	// lx: SPEC 071 — release the timeout context only when this connection
	// generation dies, NOT on return. Since SPEC 077 the XHTTP dial returns
	// only with the stream raised, so a cancel here would be harmless for it —
	// the net.Dialer contract every detour transport now keeps; the deferred
	// release stays as the conservative form (one timer per generation) for
	// any detour dialer whose dial context still reaches past its return. The
	// stream itself rides the transport-lifetime conn context, not dialCtx
	// (lx: SPEC 072), so the timer firing after the return is a no-op.
	go func() {
		<-serverConn.done
		dialCancel()
	}()
	c.conn.Store(serverConn)
	return serverConn, nil
}

func (c *ClientBind) Open(port uint16) (fns []conn.ReceiveFunc, actualPort uint16, err error) {
	select {
	case <-c.done:
		c.done = make(chan struct{})
	default:
	}
	c.bindCtx, c.bindDone = context.WithCancel(c.ctx)
	c.stopped.Store(false) // lx: SPEC 210
	return []conn.ReceiveFunc{c.receive}, 0, nil
}

func (c *ClientBind) receive(packets [][]byte, sizes []int, eps []conn.Endpoint) (count int, err error) {
	udpConn, err := c.connect()
	if err != nil {
		select {
		case <-c.done:
			return
		default:
		}
		if !c.stopped.Load() && err != errDialRefused { // lx: SPEC 210 — ended by our own Down, no fault
			c.logger.Error(E.Cause(err, "connect to server"))
		}
		err = nil
		select {
		case <-c.done:
		case <-time.After(time.Second):
		}
		return
	}
	n, addr, err := udpConn.ReadFrom(packets[0])
	if err != nil {
		udpConn.Close()
		select {
		case <-c.done:
		default:
			c.logger.Error(E.Cause(err, "read packet"))
			err = nil
		}
		return
	}
	sizes[0] = n
	// lx: only strip the Cloudflare "reserved" bytes when a reserved value is
	// actually configured (WARP). AmneziaWG writes a full uint32 magic header
	// into bytes 0-3; unconditionally clearing 1-3 (as upstream ClientBind did)
	// destroys ranged h1-h4 headers, so the AWG endpoint drops every packet.
	// StdNetBind (the no-detour path) never clears on receive either.
	if n > 3 && c.hasReserved() {
		b := packets[0]
		clear(b[1:4])
	}
	eps[0] = remoteEndpoint(M.SocksaddrFromNet(addr).Unwrap().AddrPort())
	count = 1
	return
}

func (c *ClientBind) Close() error {
	select {
	case <-c.done:
	default:
		close(c.done)
	}
	if c.bindDone != nil {
		c.bindDone()
	}
	c.connAccess.Lock()
	defer c.connAccess.Unlock()
	common.Close(common.PtrOrNil(c.conn.Load()))
	return nil
}

func (c *ClientBind) SetMark(mark uint32) error {
	return nil
}

func (c *ClientBind) Send(bufs [][]byte, ep conn.Endpoint, offset int) error {
	return c.send(bufs, ep, offset, true)
}

// lx: SPEC 026 — conn.VerbatimSender: AmneziaWG decoys and junk are not
// WireGuard messages and go out without the reserved stamp.
func (c *ClientBind) SendVerbatim(bufs [][]byte, ep conn.Endpoint, offset int) error {
	return c.send(bufs, ep, offset, false)
}

var _ conn.VerbatimSender = (*ClientBind)(nil)

func (c *ClientBind) send(bufs [][]byte, ep conn.Endpoint, offset int, stampReserved bool) error {
	udpConn, err := c.connect()
	if err != nil {
		time.Sleep(time.Second)
		return err
	}
	destination := netip.AddrPort(ep.(remoteEndpoint))
	for _, buf := range bufs {
		if offset > 0 {
			buf = buf[offset:]
		}
		if stampReserved && len(buf) > 3 {
			c.reservedAccess.RLock()
			reserved, loaded := c.reservedForEndpoint[destination]
			c.reservedAccess.RUnlock()
			if !loaded {
				reserved = c.reserved
			}
			// lx: only stamp the reserved bytes when non-zero (WARP). For a
			// plain WG / AmneziaWG endpoint reserved is [0,0,0]; overwriting
			// bytes 1-3 would zero the upper bytes of an AWG magic header and
			// break the tunnel. See the matching guard in receive().
			if reserved != [3]uint8{} {
				copy(buf[1:4], reserved[:])
			}
		}
		_, err = udpConn.WriteTo(buf, M.SocksaddrFromNetIP(destination).UDPAddr())
		if err != nil {
			// lx: SPEC 212 — an IPv6 address does not fit an IPv4 socket, and the
			// answer to what has gone to IPv4 is on its way to this very one.
			if !otherFamily(udpConn.PacketConn, destination) {
				udpConn.Close()
			}
			return err
		}
	}
	return nil
}

func (c *ClientBind) ParseEndpoint(s string) (conn.Endpoint, error) {
	ap, err := netip.ParseAddrPort(s)
	if err != nil {
		return nil, err
	}
	return remoteEndpoint(ap), nil
}

func (c *ClientBind) BatchSize() int {
	return 1
}

func (c *ClientBind) SetReservedForEndpoint(destination netip.AddrPort, reserved [3]byte) {
	c.reservedAccess.Lock()
	c.reservedForEndpoint[destination] = reserved
	// lx: SPEC 026 — see hasReserved
	hasReserved := false
	for _, value := range c.reservedForEndpoint {
		hasReserved = hasReserved || value != [3]uint8{}
	}
	c.reservedSet.Store(hasReserved)
	c.reservedAccess.Unlock()
}

type wireConn struct {
	net.PacketConn
	access sync.Mutex
	done   chan struct{}
	// path records where the conn as dialled went: a kernel socket (no
	// detour, or a detour to a direct outbound) or the relay that carries it
	// — lx: SPEC 060.
	path lxsniffguard.Path
	// nodeSocket holds the WG/AWG endpoints the socket goes through awake —
	// lx: SPEC 210.
	nodeSocket *adapter.NodeSocket
}

// Path reports the path of the bind's socket and its generation (the
// connection itself, compared by identity), dialling it first when no
// connection generation is alive (the handshake that asks would dial it on
// its first Send anyway). A dial failure is returned as is; the caller leaves
// the burst alone and the Send reports the fault. lx: SPEC 060.
func (c *ClientBind) Path() (lxsniffguard.Path, any, error) {
	serverConn, err := c.connect()
	if err != nil {
		return lxsniffguard.Path{}, nil, err
	}
	return serverConn.path, serverConn, nil
}

func (w *wireConn) Close() error {
	w.access.Lock()
	defer w.access.Unlock()
	select {
	case <-w.done:
		return net.ErrClosed
	default:
	}
	w.PacketConn.Close()
	w.nodeSocket.Closed() // lx: SPEC 210
	close(w.done)
	return nil
}

var _ conn.Endpoint = (*remoteEndpoint)(nil)

type remoteEndpoint netip.AddrPort

func (e remoteEndpoint) ClearSrc() {
}

func (e remoteEndpoint) SrcToString() string {
	return ""
}

func (e remoteEndpoint) DstToString() string {
	return netip.AddrPort(e).String()
}

func (e remoteEndpoint) DstToBytes() []byte {
	b, _ := netip.AddrPort(e).MarshalBinary()
	return b
}

func (e remoteEndpoint) DstIP() netip.Addr {
	return netip.AddrPort(e).Addr()
}

func (e remoteEndpoint) SrcIP() netip.Addr {
	return netip.Addr{}
}
