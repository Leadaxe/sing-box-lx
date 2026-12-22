package masque

import (
	"io"
	"net"
	"sync/atomic"

	"github.com/sagernet/sing-box/common/lxmss"
	"github.com/sagernet/sing/common/logger"
)

// lx: SPEC 197 — smaller TCP segments over IPv6 while the path to WARP is not
// known to be wide.
//
// WARP drops an inner TCP segment that, with 53 bytes of its own headers, is
// larger than the UDP payload WARP has measured on the path to the client.
// Over IPv4 it shrinks the segments itself, over IPv6 only down to 1280 bytes:
// on a path narrower than 1361 every full-size IPv6 segment is lost and the
// connection hangs. Hence the MSS of our SYN is lowered until the server has
// shown that large datagrams reach us. WARP measures with bare QUIC packets,
// so their size is visible on the outer UDP socket only.
//
// widePathDatagrams datagrams of lxmss.WideDatagram bytes make the path wide.
// One is not enough: the acknowledgement of a probe may be lost, and WARP then
// stays on the smaller size.
const widePathDatagrams = 2

// pathWidth is what one QUIC connection knows about its path: narrow from the
// start, wide after enough large datagrams and until the connection ends. nil
// stands for a tunnel these rules do not cover (HTTP/2, profile standard).
type pathWidth struct {
	logger logger.Logger
	large  atomic.Uint32
}

func (p *pathWidth) narrow() bool {
	return p != nil && p.large.Load() < widePathDatagrams
}

// watch returns conn with the size of every datagram read from it counted.
// quic-go must read through the returned conn and through nothing below it.
func (p *pathWidth) watch(conn net.Conn) net.Conn {
	return &pathWatchConn{Conn: conn, path: p}
}

func (p *pathWidth) largeDatagram() {
	if p.narrow() && p.large.Add(1) == widePathDatagrams {
		p.logger.Debug("masque: the path carries datagrams from ", lxmss.WideDatagram, " bytes, new TCP connections over IPv6 use full-size segments")
	}
}

// pathWatchConn hides the conn it wraps on purpose (no Upstream): a reader
// that unwrapped it would leave the datagrams uncounted.
type pathWatchConn struct {
	net.Conn
	path *pathWidth
}

func (c *pathWatchConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n >= lxmss.WideDatagram {
		c.path.largeDatagram()
	}
	return n, err
}

// tunnelPath is the path of the tunnel closer belongs to, nil for HTTP/2.
func tunnelPath(closer io.Closer) *pathWidth {
	if h3, isH3 := closer.(*h3Closer); isH3 {
		return h3.path
	}
	return nil
}
