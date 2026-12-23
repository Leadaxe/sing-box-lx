package http

import (
	"context"
	"time"

	C "github.com/sagernet/sing-box/constant"
)

// lx: SPEC 161 — the bound of a CONNECT exchange with the proxy.
//
// The connection manager dials without a deadline, and the TCP connect timeout
// ends once the proxy accepts the socket. A proxy that accepts and then never
// answers CONNECT parks DialContext for ever: every retry of the client adds a
// goroutine and a socket (issue #74).
//
// Until 1.15.0-alpha.18 upstream bounded the exchange itself (484a6220b, five
// places); it dropped the bounds together with the SOCKS one ("remove
// SOCKS/HTTP handshake timeouts", stable 67e6c92cd). handshakeContextLx stands
// in four: HTTP/1.1 and HTTP/2 CONNECT, the HTTP/1.1 tunnel and HTTP/3
// CONNECT. The bound covers the exchange only: it starts once the connection
// to the proxy is there, and an HTTP/2 or HTTP/3 stream lives on its own
// context. In HTTP/2 the dial, the wait for the proxy's SETTINGS and the
// request sit inside http2client.Open, so the wait for SETTINGS has the same
// bound of its own there (Config.SettingsTimeoutLx).
var handshakeTimeoutLx = C.TCPTimeout

func handshakeContextLx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, handshakeTimeoutLx)
}

// handshakeContextH3Lx is the bound of an HTTP/3 CONNECT, taken once the QUIC
// connection and the request stream are there. A tunnel open (extended
// CONNECT, masque-client) with no fallback to a lower version keeps the
// caller's context, as upstream has it: the tunnel lives on that stream, and a
// dead one is found by the QUIC idle timeout. With a fallback the wait for
// HTTP/3 bounds it by a deadline of the stream (limitTunnelAnswerLx, SPEC 110
// G11).
func handshakeContextH3Lx(ctx context.Context, extendedConnect bool) (context.Context, context.CancelFunc) {
	if extendedConnect {
		return ctx, func() {}
	}
	return handshakeContextLx(ctx)
}

// lx: SPEC 110 §15, G9 — how long the opening of a stream waits for HTTP/3
// before the client falls back to a lower version. Upstream's value is
// C.TCPConnectTimeout; a caller that has its own puts it into the context of
// the opening. The value names its client: the same context reaches the
// dialer of that client, and through a detour another HTTP client, which
// keeps upstream's wait.

type http3FallbackTimeoutKeyLx struct{}

type http3FallbackTimeoutValueLx struct {
	owner   http3Client
	timeout time.Duration
}

// WithHTTP3FallbackTimeoutLx sets the wait for HTTP/3 of the openings this
// client makes with ctx.
func (c *Client) WithHTTP3FallbackTimeoutLx(ctx context.Context, timeout time.Duration) context.Context {
	if c.http3 == nil || timeout <= 0 {
		return ctx
	}
	return context.WithValue(ctx, http3FallbackTimeoutKeyLx{}, http3FallbackTimeoutValueLx{c.http3, timeout})
}

// http3FallbackTimeoutLx is the wait of owner for ctx: the one set for it, or
// upstream's.
func http3FallbackTimeoutLx(ctx context.Context, owner http3Client, upstream time.Duration) time.Duration {
	if value, isSet := ctx.Value(http3FallbackTimeoutKeyLx{}).(http3FallbackTimeoutValueLx); isSet && value.owner == owner {
		return value.timeout
	}
	return upstream
}
