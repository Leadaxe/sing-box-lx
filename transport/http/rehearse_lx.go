package http

import (
	"context"
	"fmt"
	"net"

	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 204 ALGORITHM O17 — a handshake that is only for the network between.

// ErrNotRehearsedLx goes in front of the cause when nothing has left the socket.
var ErrNotRehearsedLx = E.New("not made")

// RehearseHTTP3Lx makes a whole QUIC handshake with the server on conn, a UDP
// socket to it, as a connection of this client would, and leaves it without a
// word: no CONNECTION_CLOSE, no request, no client certificate. The returned
// line, given with an error too, is conn without the late datagrams of that
// handshake. certificate is what the client has against the certificate of the
// server: nothing is sent to it, so the handshake goes on.
func (c *Client) RehearseHTTP3Lx(ctx context.Context, conn net.Conn) (line net.Conn, certificate error, err error) {
	client, isIncluded := c.http3.(interface {
		rehearseLx(ctx context.Context, conn net.Conn) (net.Conn, error, error)
	})
	if !isIncluded {
		return conn, nil, fmt.Errorf("%w: %w", ErrNotRehearsedLx, C.ErrQUICNotIncluded)
	}
	return client.rehearseLx(ctx, conn)
}
