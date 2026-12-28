package wireguard

import (
	"context"
	"net"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxdatagram"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// detourDialTimeout bounds the dial of the socket through a detour (SPEC 071).
// The transport dials under a lock its Close needs, and a dial into a half-alive
// node can block for ever. C.TCPTimeout (15 s) is the established probe budget
// (SPEC 052). A var for the tests.
var detourDialTimeout = C.TCPTimeout

// detourDialer dials the sockets of the link through the detour. The transport
// opens one with the first datagram; the guard of the masquerade burst has to
// know the path before that (SPEC 060), so path opens it ahead and ListenPacket
// hands it over.
type detourDialer struct {
	N.Dialer
	ctx     context.Context
	dials   *adapter.SocketDialGate // LinkOptions.Dials
	access  sync.Mutex
	parked  *detourSocket
	current *detourSocket
}

type detourSocket struct {
	net.PacketConn
	path lxsniffguard.Path
	is6  bool
}

func (d *detourDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	d.access.Lock()
	parked := d.parked
	d.parked = nil
	d.access.Unlock()
	if parked != nil {
		if parked.is6 == destination.IsIPv6() {
			return parked.PacketConn, nil
		}
		parked.Close()
	}
	socket, err := d.dial(ctx, destination)
	if err != nil {
		return nil, err
	}
	d.access.Lock()
	d.current = socket
	d.access.Unlock()
	return socket.PacketConn, nil
}

func (d *detourDialer) dial(ctx context.Context, destination M.Socksaddr) (*detourSocket, error) {
	// The timer ends the dial only. The context lives on with the binding: a
	// detour may keep the socket on it past the return (SPEC 072).
	ctx, cancel := context.WithCancelCause(ctx)
	timer := time.AfterFunc(detourDialTimeout, func() { cancel(context.DeadlineExceeded) })
	if err := d.dials.Enter(ctx); err != nil {
		timer.Stop()
		cancel(nil)
		return nil, err
	}
	defer d.dials.Leave()
	ctx, carrier := adapter.ContextWithCarrierRecord(ctx) // SPEC 060 — which outbound carries the socket
	ctx, nodeSocket := adapter.ContextWithNodeSocket(ctx) // SPEC 210 — the endpoints below stay awake under it
	conn, err := d.Dialer.ListenPacket(ctx, destination)
	if !timer.Stop() && err == nil { // too late, and the context of the socket is gone
		conn.Close()
		err = context.DeadlineExceeded
	}
	if err != nil {
		if cause := context.Cause(ctx); cause == context.DeadlineExceeded {
			err = cause
		}
		nodeSocket.Closed()
		cancel(nil)
		return nil, err
	}
	socket := &detourSocket{path: lxdatagram.GuardPath(conn, carrier), is6: destination.IsIPv6()}
	if _, isSystem := conn.(*net.UDPConn); isSystem {
		nodeSocket.Closed()
		cancel(nil) // a socket of the system does not need it
		socket.PacketConn = conn
	} else {
		socket.PacketConn = &detourConn{PacketConn: conn, nodeSocket: nodeSocket, release: cancel}
	}
	return socket, nil
}

// detourConn ends the context of its dial when it is closed: a link opens many
// sockets, and the endpoint they are dialed for lives to the end of the box. The
// endpoints below stop counting it then as well (SPEC 210).
type detourConn struct {
	net.PacketConn
	nodeSocket *adapter.NodeSocket
	release    context.CancelCauseFunc
}

func (c *detourConn) Close() error {
	err := c.PacketConn.Close()
	c.nodeSocket.Closed()
	c.release(nil)
	return err
}

func (c *detourConn) Upstream() any           { return c.PacketConn }
func (c *detourConn) ReaderReplaceable() bool { return true }
func (c *detourConn) WriterReplaceable() bool { return true }

// path returns the path of the socket and the socket as its generation.
func (d *detourDialer) path(destination M.Socksaddr) (lxsniffguard.Path, any, error) {
	d.access.Lock()
	current := d.current
	d.access.Unlock()
	if current != nil {
		return current.path, current, nil
	}
	socket, err := d.dial(d.ctx, destination)
	if err != nil {
		return lxsniffguard.Path{}, nil, err
	}
	d.access.Lock()
	previous := d.parked
	d.parked, d.current = socket, socket
	d.access.Unlock()
	if previous != nil {
		previous.Close()
	}
	return socket.path, socket, nil
}

// forget makes the next path ask again: the socket is gone or about to be.
func (d *detourDialer) forget() {
	d.access.Lock()
	d.current = nil
	d.access.Unlock()
}

func (d *detourDialer) reset() {
	d.access.Lock()
	parked := d.parked
	d.parked, d.current = nil, nil
	d.access.Unlock()
	if parked != nil {
		parked.Close()
	}
}
