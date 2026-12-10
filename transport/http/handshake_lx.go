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
// CONNECT. The bound covers the exchange only: an HTTP/2 or HTTP/3 stream
// lives on its own context, and the connection to the proxy outlives it.
var handshakeTimeoutLx = C.TCPTimeout

func handshakeContextLx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, handshakeTimeoutLx)
}
