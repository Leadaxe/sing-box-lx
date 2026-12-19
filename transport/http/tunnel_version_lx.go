package http

// lx: SPEC 110 — on which HTTP version a tunnel was opened and why not on a
// higher one.

import (
	"io"
	"sync/atomic"

	"github.com/sagernet/sing-box/transport/http2client"
)

// http3FailureLx is the error openTunnel last fell back from HTTP/3 with. It
// stays while the client remembers HTTP/3 as broken or unsupported and skips
// it: the tunnels opened meanwhile are still on a lower version because of it.
type http3FailureLx struct {
	err atomic.Pointer[error]
}

func (f *http3FailureLx) store(err error) {
	f.err.Store(&err)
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
		if err := c.http3FailureLx.err.Load(); err != nil {
			fallbacks = append(fallbacks, TunnelFallbackLx{"h3", *err})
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
