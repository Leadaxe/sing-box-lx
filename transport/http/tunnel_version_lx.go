package http

// lx: SPEC 110 — on which HTTP version a tunnel was opened and why not on a
// higher one.

import (
	"io"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/transport/http2client"
)

// http3FailureLx is the error openTunnel last fell back from HTTP/3 with. It
// stays while the client remembers HTTP/3 as broken or unsupported and skips
// it: the tunnels opened meanwhile are still on a lower version because of it.
type http3FailureLx struct {
	last atomic.Pointer[HTTP3FailureLx]
}

func (f *http3FailureLx) store(err error) {
	f.last.Store(&HTTP3FailureLx{Err: err, At: time.Now()})
}

// HTTP3FailureLx is a failed attempt to open a tunnel over HTTP/3 (lx: SPEC 203).
type HTTP3FailureLx struct {
	Err error
	At  time.Time
}

// HTTP3FailureLx returns the last failure openTunnel fell back from HTTP/3
// with, nil when there was none.
func (c *Client) HTTP3FailureLx() *HTTP3FailureLx {
	return c.http3FailureLx.last.Load()
}

// ServerLx returns the address the client connects to, for the errors of its
// callers.
func (c *Client) ServerLx() string {
	return c.server.String()
}

// TunnelFallbackLx is a version a tunnel was not opened on, and the reason.
type TunnelFallbackLx struct {
	Version string
	Err     error
}

// TunnelVersionLx reports the HTTP version ("h3", "h2", "h1") carrying a
// stream OpenTunnel has returned, and the higher versions it fell back from.
func (c *Client) TunnelVersionLx(stream io.ReadWriteCloser) (version string, fallbacks []TunnelFallbackLx) {
	if _, isHTTP3 := stream.(DatagramStream); isHTTP3 {
		return "h3", nil
	}
	if c.http3 != nil {
		if failure := c.HTTP3FailureLx(); failure != nil {
			fallbacks = append(fallbacks, TunnelFallbackLx{"h3", failure.Err})
		}
	}
	if _, isHTTP2 := stream.(*http2client.StreamConn); isHTTP2 {
		return "h2", fallbacks
	}
	if c.http2 != nil {
		err := ErrHTTP2Unsupported
		if !c.http2Unsupported.Load() && c.http2ExtendedConnectUnsupported.Load() {
			err = http2client.ErrExtendedConnectUnsupported
		}
		fallbacks = append(fallbacks, TunnelFallbackLx{"h2", err})
	}
	return "h1", fallbacks
}
