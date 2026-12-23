//go:build with_quic

package http

import (
	"context"

	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 110 §15, G11 — the wait for HTTP/3 covers the whole opening of a
// tunnel: the QUIC handshake, SETTINGS and the answer to CONNECT. Upstream's
// ends once the request stream is there. A path that goes silent right after
// the handshake then took the whole attempt, no lower version was tried, and
// the next attempt opened its stream on the same silent connection.

var errTunnelAnswerTimeoutLx = E.New("no answer to CONNECT")

// connectContextLx is the context of the CONNECT exchange. openCtx is the
// context the stream was opened with; it differs from ctx when a fallback is
// allowed, and its deadline goes on for the answer to a tunnel request.
func connectContextLx(ctx context.Context, openCtx context.Context, extendedConnect bool) (context.Context, context.CancelFunc) {
	if deadline, isSet := openCtx.Deadline(); isSet && extendedConnect && openCtx != ctx {
		return context.WithDeadlineCause(ctx, deadline, errTunnelAnswerTimeoutLx)
	}
	return handshakeContextH3Lx(ctx, extendedConnect)
}

// silentConnLx reports a CONNECT exchange that ended with the wait for HTTP/3,
// as an error the client falls back from. The connection takes no more streams
// and closes with its last one; the stream of the exchange is released before.
func (c *http3ClientImpl) silentConnLx(ctx context.Context, conn *http3Conn) error {
	if context.Cause(ctx) != errTunnelAnswerTimeoutLx {
		return nil
	}
	c.access.Lock()
	defer c.access.Unlock()
	if c.conn == conn {
		c.retire()
	}
	return E.Cause1(ErrHTTP3Unavailable, errTunnelAnswerTimeoutLx)
}
