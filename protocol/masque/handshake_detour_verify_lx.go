package masque

import (
	"context"
	"errors"
	"sync"
	"time"

	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-box/transport/masque"
	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 204 ALGORITHM O16 — whether the server has verified the address the
// connection moved to. Until it has, it sends three bytes for each one it gets
// (RFC 9000, 8.1 and 9.3): a tunnel that looks open and carries next to nothing.
// The end of it takes a PATH_CHALLENGE and our PATH_RESPONSE. When one of the
// two is lost, WARP asks again after ten seconds and more, and nothing the
// client may send makes it ask sooner.

const (
	// verifyTimeLx is the time for the proof, verifyRoundsLx round trips if that
	// is more, and moveTimeLx at most.
	verifyTimeLx     = time.Second
	verifyRoundsLx   = 5
	verifyIntervalLx = 200 * time.Millisecond // between two questions without an answer
	verifyPaceLx     = 50 * time.Millisecond  // after an answer
	// verifyReopenLx is how many openings in a row may end without the proof, and
	// verifySeriesLx how long they may take together.
	verifyReopenLx = 2
	verifySeriesLx = 15 * time.Second
	// smallDatagramLx is above a bare ACK of the server, 23 to 34 bytes, and far
	// below what it sends under the limit: it pads every datagram to all it may
	// send, three times our smallest one, 123 bytes, or more.
	smallDatagramLx = 40

	unverifiedReopenLx = "the server has not verified the address of the direct line, reopening"
	unverifiedAcceptLx = "the server has not verified the address of the direct line, the tunnel is opened as it is"
)

// pathWatchLx looks at the datagrams of the direct line from its bind to the end
// of the check for the proof that the server has verified the address: a small
// one, or more bytes than the limit allows. What we sent counts whether it has
// arrived or not, so losses do not forge the second.
type pathWatchLx struct {
	access   sync.Mutex
	sent     int
	received int
	verified chan struct{} // closed with the proof
}

func newPathWatchLx() *pathWatchLx {
	return &pathWatchLx{verified: make(chan struct{})}
}

func (w *pathWatchLx) noteSent(size int) {
	if w == nil {
		return
	}
	w.access.Lock()
	defer w.access.Unlock()
	w.sent += size
}

func (w *pathWatchLx) noteReceived(size int) {
	if w == nil || size <= 0 {
		return
	}
	w.access.Lock()
	defer w.access.Unlock()
	w.received += size
	if (size <= smallDatagramLx || w.received > 3*w.sent) && !isClosedLx(w.verified) {
		close(w.verified)
	}
}

// verifyAddress is O16: questions through the tunnel, which the server has to
// acknowledge, until the proof. moved is how long the move has taken: the answer
// to its question is the only measure of the line before the first one here. At
// the deadline of the opening nothing is known: expired.
func (d *handshakeDetourLx) verifyAddress(ctx context.Context, conn *movableConnLx, stream transportHTTP.DatagramStream, question *pathQuestionLx, moved time.Duration) (verified bool, expired bool, err error) {
	watch := conn.watch.Load()
	waitCtx, proven := context.WithCancel(ctx)
	defer proven()
	go func() {
		select {
		case <-watch.verified:
			proven()
		case <-waitCtx.Done():
		}
	}()
	begun := time.Now()
	asked := make(map[uint16]time.Time) // an answer may come after the next question
	limit := max(verifyTimeLx, 3*moved)
	var lastAsked, nextAsk time.Time
	for !isClosedLx(watch.verified) {
		now := time.Now()
		left := min(limit, moveTimeLx) - now.Sub(begun)
		if left <= 0 {
			return false, false, nil
		}
		if !now.Before(nextAsk) {
			question.renew()
			asked[question.id] = now
			lastAsked, nextAsk = now, now.Add(verifyIntervalLx)
			err = stream.SendDatagram(question.datagram)
			if errors.Is(err, transportHTTP.ErrDatagramUnsupported) || err != nil && isClosedLx(conn.closed) {
				return false, false, E.Cause(err, "move to the direct line")
			}
		}
		askedAt, isAnswered, err := question.await(waitCtx, stream, asked, min(nextAsk.Sub(now), left))
		if isClosedLx(watch.verified) {
			break
		}
		if ctx.Err() != nil {
			if errors.Is(context.Cause(ctx), context.DeadlineExceeded) {
				return false, true, nil
			}
			return false, false, context.Cause(ctx)
		}
		if err != nil {
			return false, false, E.Cause(err, "move to the direct line")
		}
		if isAnswered {
			limit = max(verifyTimeLx, verifyRoundsLx*time.Since(askedAt))
			nextAsk = lastAsked.Add(verifyPaceLx)
		}
	}
	return true, false, nil
}

// await reads the tunnel until an answer to one of the questions asked and
// returns when that one was sent.
func (q *pathQuestionLx) await(ctx context.Context, stream transportHTTP.DatagramStream, asked map[uint16]time.Time, timeout time.Duration) (askedAt time.Time, isAnswered bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		datagram, err := stream.ReceiveDatagram(ctx)
		if err != nil {
			if ctx.Err() != nil {
				err = nil
			}
			return time.Time{}, false, err
		}
		id, isAnswer := q.answerID(datagram)
		askedAt, isAsked := asked[id]
		if isAnswer && isAsked {
			delete(asked, id)
			return askedAt, true, nil
		}
	}
}

// proveAddress is O16 with what follows from it: ErrReopenLx, or the tunnel as
// it is when the openings of the series are spent. checked tells that O9 may
// judge the line: under the limit its large datagram may be held back.
func (d *handshakeDetourLx) proveAddress(ctx context.Context, opening *detourOpeningLx, stream transportHTTP.DatagramStream, question *pathQuestionLx) (checked bool, err error) {
	conn := opening.conn
	verified, expired, err := d.verifyAddress(ctx, conn, stream, question, time.Since(conn.boundAt))
	switch {
	case err != nil:
		return false, err
	case verified:
		d.endSeries()
		return true, nil
	case !expired && d.reopenUnverified(opening):
		d.logger.Info(unverifiedReopenLx)
		return false, masque.ErrReopenLx
	default:
		d.logger.Warn(unverifiedAcceptLx)
		return false, nil
	}
}

// reopenUnverified counts an opening that ended with an address the server has
// not verified and tells whether one more fits the series.
func (d *handshakeDetourLx) reopenUnverified(opening *detourOpeningLx) bool {
	d.access.Lock()
	defer d.access.Unlock()
	if d.network != opening.network {
		return true // the change of the network opens the tunnel again anyway
	}
	now := d.now()
	if d.unverified == 0 {
		d.unverifiedSince = opening.begun
	}
	// The next one takes about as long as this one has.
	if d.unverified == verifyReopenLx || now.Sub(d.unverifiedSince)+now.Sub(opening.begun) > verifySeriesLx {
		return false
	}
	d.unverified++
	return true
}

// seriesRest is the time an opening has when it goes on a series: what is left
// of verifySeriesLx. Zero for any other opening.
func (d *handshakeDetourLx) seriesRest() time.Duration {
	d.access.Lock()
	defer d.access.Unlock()
	if d.unverified == 0 {
		return 0
	}
	rest := verifySeriesLx - d.now().Sub(d.unverifiedSince)
	if rest <= 0 { // a pause came between
		d.unverified = 0
		return 0
	}
	return rest
}

// endSeries is for an opening that ended in another way than reopenUnverified.
func (d *handshakeDetourLx) endSeries() {
	d.access.Lock()
	defer d.access.Unlock()
	d.unverified = 0
}
