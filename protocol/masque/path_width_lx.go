package masque

// lx: SPEC 197 — whether the QUIC connection of a WARP tunnel is wide enough
// for full-size TCP segments over IPv6. WARP measures the path to the client
// with its own QUIC packets, and those are seen only on the outer UDP socket:
// the sign is their size. The rules S1–S8 are in
// SPECS/TASKS/197-MASQUE_PATH_PROBE/ALGORITHM.md.

import (
	"context"
	"net"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-box/common/lxmss"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

const (
	// pathWidthProtocolLx is the protocol token of Cloudflare WARP (S1).
	pathWidthProtocolLx = "cf-connect-ip"
	// pathWidthDatagramsLx is how many large datagrams make a connection wide
	// (M4): after one alone WARP may have lost the acknowledgement of its probe
	// and stayed on a smaller size.
	pathWidthDatagramsLx = 2
	pathWidthLineLx      = "path carries full-size packets, new TCP connections over IPv6 use them" // S8
)

// pathWidthLx is the dialer that watches the UDP sockets of one endpoint.
type pathWidthLx struct {
	N.Dialer
	logger logger.Logger
	// wide belongs to the last opened of the sockets still open (S3). The
	// packet path only loads it.
	wide    atomic.Bool
	access  sync.Mutex
	sockets []*pathWidthConnLx // open, in the order of opening
}

// newPathWidthLx wraps the dialer of a WARP endpoint and returns the sign for
// masque.ClientLXOptions.WidePath; for another protocol the dialer stays as it
// is and there is no sign.
func newPathWidthLx(logger logger.Logger, protocol string, dialer N.Dialer) (N.Dialer, *atomic.Bool) {
	if protocol != pathWidthProtocolLx {
		return dialer, nil
	}
	width := &pathWidthLx{Dialer: dialer, logger: logger}
	return width, &width.wide
}

func (w *pathWidthLx) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	conn, err := w.Dialer.DialContext(ctx, network, destination)
	if err != nil || N.NetworkName(network) != N.NetworkUDP {
		return conn, err
	}
	socket := &pathWidthConnLx{Conn: conn, width: w}
	w.access.Lock()
	defer w.access.Unlock()
	w.sockets = append(w.sockets, socket)
	w.updateLocked()
	return socket, nil
}

func (w *pathWidthLx) Upstream() any {
	return w.Dialer
}

func (w *pathWidthLx) updateLocked() {
	count := len(w.sockets)
	w.wide.Store(count > 0 && w.sockets[count-1].wide)
}

// widened marks a socket wide. The line is about the sign in force (S8): an old
// connection that becomes wide next to a newer narrow one changes nothing.
func (w *pathWidthLx) widened(socket *pathWidthConnLx) {
	w.access.Lock()
	socket.wide = true
	w.updateLocked()
	isInForce := len(w.sockets) > 0 && w.sockets[len(w.sockets)-1] == socket
	w.access.Unlock()
	if isInForce {
		w.logger.Debug(pathWidthLineLx)
	}
}

func (w *pathWidthLx) closed(socket *pathWidthConnLx) {
	w.access.Lock()
	defer w.access.Unlock()
	w.sockets = slices.DeleteFunc(w.sockets, func(it *pathWidthConnLx) bool { return it == socket })
	w.updateLocked()
}

// pathWidthConnLx counts the large datagrams of one socket. It exposes the
// net.Conn methods of the conn and nothing else, as lxdatagram.OwnedSocketDialer
// does: given the socket, quic-go would read it past Read. "Don't fragment" of
// udp_fragment: false is set on the socket by the dialer that opened it.
type pathWidthConnLx struct {
	net.Conn
	width *pathWidthLx
	large atomic.Uint32
	wide  bool // guarded by width.access
}

func (c *pathWidthConnLx) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n >= lxmss.WideDatagram && c.large.Load() < pathWidthDatagramsLx && c.large.Add(1) == pathWidthDatagramsLx {
		c.width.widened(c)
	}
	return n, err
}

func (c *pathWidthConnLx) Close() error {
	c.width.closed(c)
	return c.Conn.Close()
}
