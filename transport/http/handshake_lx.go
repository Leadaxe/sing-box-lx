package http

import (
	"context"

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
// CONNECT, masque-client) keeps the caller's context, as upstream has it: the
// tunnel lives on that stream, and a dead one is found by the QUIC idle
// timeout.
func handshakeContextH3Lx(ctx context.Context, extendedConnect bool) (context.Context, context.CancelFunc) {
	if extendedConnect {
		return ctx, func() {}
	}
	return handshakeContextLx(ctx)
}
