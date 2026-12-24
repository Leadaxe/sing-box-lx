//go:build with_quic

package http

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/sagernet/quic-go/http3"
	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 110 §15, G11 — the wait for HTTP/3 covers the whole opening of a
// tunnel: the QUIC handshake, SETTINGS and the answer to CONNECT. Upstream's
// ends once the request stream is there. A path that goes silent right after
// the handshake then took the whole attempt, no lower version was tried, and
// the next attempt opened its stream on the same silent connection.
//
// A connection that has not opened a tunnel within the wait takes no more
// streams and closes with its last one. That is not always a silent one: when
// SETTINGS come at the very end of the wait, a healthy connection has no time
// left for the answer and goes too.

var (
	errHTTP3WaitLx      = E.New("the wait for HTTP/3 has ended") // the cause of the context of the opening
	errNoTunnelAnswerLx = E.New("no answer to CONNECT")
)

// limitTunnelAnswerLx puts what is left of the wait on the stream of a tunnel
// request and returns the func that takes it off. It is a deadline of the
// stream, not a context that cancels it: an answer that has been read is good
// whatever the clock says.
func (c *http3ClientImpl) limitTunnelAnswerLx(openCtx context.Context, stream *http3.RequestStream, extendedConnect bool) func() {
	deadline, isSet := openCtx.Deadline()
	if !isSet || !extendedConnect || !c.allowFallback {
		return func() {}
	}
	stream.SetDeadline(deadline)
	return func() { stream.SetDeadline(time.Time{}) }
}

// retireLateLx retires a connection the wait has ended on before the tunnel
// request was sent: no SETTINGS, or no room for a stream. The end of the
// caller's context is not the end of the wait, unless HTTP/3 has lost to
// another version (openTunnelRaceLx, G12).
func (c *http3ClientImpl) retireLateLx(openCtx context.Context, conn *http3Conn, extendedConnect bool, err error) {
	if !extendedConnect {
		return
	}
	switch context.Cause(openCtx) {
	case errHTTP3WaitLx:
		if errors.Is(err, context.DeadlineExceeded) {
			c.retireConnLx(conn)
		}
	case ErrTunnelRaceLostLx:
		if errors.Is(err, context.Canceled) {
			c.retireConnLx(conn)
		}
	}
}

// lateAnswerLx reports a tunnel request the wait has ended on, as an error the
// client falls back from, and retires its connection; a request that has lost
// to another version (G12) likewise, with the error of its context.
func (c *http3ClientImpl) lateAnswerLx(ctx context.Context, conn *http3Conn, err error) error {
	if context.Cause(ctx) == ErrTunnelRaceLostLx {
		c.retireConnLx(conn)
		return ctx.Err()
	}
	if !errors.Is(err, os.ErrDeadlineExceeded) { // only limitTunnelAnswerLx sets a deadline
		return nil
	}
	c.retireConnLx(conn)
	return E.Cause1(ErrHTTP3Unavailable, errNoTunnelAnswerLx)
}

func (c *http3ClientImpl) retireConnLx(conn *http3Conn) {
	c.access.Lock()
	defer c.access.Unlock()
	if c.conn == conn {
		c.retire()
	}
}
