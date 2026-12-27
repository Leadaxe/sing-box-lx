package masque

import (
	"context"
	"errors"
	"net"
	"time"

	transportHTTP "github.com/sagernet/sing-box/transport/http"
	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 204 ALGORITHM O17 — a whole handshake on the direct line before the
// move. A network that keeps the state of every flow sees the main connection
// begin in the middle, and some lose such a flow. So the socket first carries a
// handshake with the same server, which then is left without a word: the network
// has seen a usual beginning and the reply of the server.

// rehearseTimeLx is for one round trip, which is all the handshake takes. With a
// first datagram lost QUIC repeats it after 200 ms, and a round trip up to 200 ms
// still fits. largeHoldLx counts on it.
const rehearseTimeLx = 400 * time.Millisecond

// rehearse makes that handshake on conn. Whatever its end, the move goes on with
// the line it returns, on the same port. The line drops the late datagrams of the
// handshake: they prove nothing about the main connection (O7, O8, O9, O16).
func (d *handshakeDetourLx) rehearse(ctx context.Context, conn net.Conn) net.Conn {
	const name = "handshake on the direct line before the move "
	if d.client == nil {
		d.logger.Debug(name, "not made: no client")
		return conn
	}
	begun := time.Now()
	ctx, cancel := context.WithTimeoutCause(ctx, rehearseTimeLx, E.New("no end of it in ", rehearseTimeLx))
	defer cancel()
	line, certificateErr, err := d.client.RehearseHTTP3Lx(ctx, conn)
	took := time.Since(begun).Milliseconds()
	switch {
	case errors.Is(err, transportHTTP.ErrNotRehearsedLx):
		d.logger.Debug(name, err)
	case err != nil:
		d.logger.Info(name, "failed after ", took, " ms, moving without it: ", err)
	case certificateErr != nil:
		d.logger.Info(name, "done in ", took, " ms, with a wrong certificate of the server: ", certificateErr)
	default:
		d.logger.Info(name, "done in ", took, " ms")
	}
	return line
}
