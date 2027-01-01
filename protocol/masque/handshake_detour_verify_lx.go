package masque

import (
	"context"
	"errors"
	"sync"
	"time"

	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-box/transport/masque"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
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
	// verifySeriesLx how long they may take together with the next one, which has
	// verifyLastLx or more: with losses 190 of 191 took 4.2 s at most.
	verifyReopenLx = 2
	verifySeriesLx = 15 * time.Second
	verifyLastLx   = 5 * time.Second
	// smallDatagramLx is above a bare ACK of the server, which has 23 bytes and
	// with the gaps of a lossy line up to 44, and below all it has sent under the
	// limit, 88 bytes and more: it pads every datagram to all it may send.
	smallDatagramLx = 60

	// silentMoveTimeLx is the time without a datagram that ends a move (O8),
	// silentMoveRoundsLx times the one of the first datagram if that is more, or
	// what silentTime says before it.
	silentMoveTimeLx      = 1500 * time.Millisecond
	silentMoveRoundsLx    = 10
	silentCarriedRoundsLx = 3

	unverifiedReopenLx = "the server has not verified the address of the direct line, reopening"
	unverifiedAcceptLx = "the server has not verified the address of the direct line, the tunnel is opened as it is"
)

// pathWatchLx looks at the datagrams of the direct line from its bind to the end
// of the check for the proof that the server has verified the address: a small
// one. More bytes than the limit allows are no proof of a tunnel of use: WARP may
// go on with large datagrams alone, which pad its next check, and then stop.
type pathWatchLx struct {
	access   sync.Mutex
	first    time.Time     // when the first datagram came
	last     time.Time     // and the last
	smallest int           // of the datagrams that came, 0 without any
	verified chan struct{} // closed with the proof
}

func newPathWatchLx() *pathWatchLx {
	return &pathWatchLx{verified: make(chan struct{})}
}

func (w *pathWatchLx) noteReceived(size int) {
	if w == nil || size <= 0 {
		return
	}
	w.access.Lock()
	defer w.access.Unlock()
	w.last = time.Now()
	if w.first.IsZero() {
		w.first = w.last
	}
	if w.smallest == 0 || size < w.smallest {
		w.smallest = size
	}
	if size <= smallDatagramLx && !isClosedLx(w.verified) {
		close(w.verified)
	}
}

// holdsProbe tells to lose a datagram larger than the first one of QUIC: a probe
// of the packet size. Before the proof it only gives the server the credit to pad
// its PATH_CHALLENGE to a size a narrow line does not carry.
func (w *pathWatchLx) holdsProbe(size int, largest int) bool {
	return w != nil && size > largest && !isClosedLx(w.verified)
}

func (w *pathWatchLx) silentSince(from time.Time) bool {
	w.access.Lock()
	defer w.access.Unlock()
	return !w.last.After(from)
}

// isEmpty tells that no datagram has come; false once the opening is over.
func (w *pathWatchLx) isEmpty() bool {
	if w == nil {
		return false
	}
	w.access.Lock()
	defer w.access.Unlock()
	return w.first.IsZero()
}

// wentSilent tells that the line bound at boundAt has brought nothing for the time
// of silence, or has brought something and then stopped.
func (w *pathWatchLx) wentSilent(boundAt time.Time, silence time.Duration) bool {
	w.access.Lock()
	defer w.access.Unlock()
	if w.first.IsZero() {
		return time.Since(boundAt) > silence
	}
	return time.Since(w.last) > max(silentMoveTimeLx, silentMoveRoundsLx*w.first.Sub(boundAt))
}

// seen is for the log.
func (w *pathWatchLx) seen() string {
	w.access.Lock()
	defer w.access.Unlock()
	if w.smallest == 0 {
		return ", no datagram came"
	}
	return F.ToString(", smallest datagram ", w.smallest, " bytes")
}

type pathVerdictLx int

const (
	pathVerifiedLx   pathVerdictLx = iota
	pathUnverifiedLx               // datagrams come, not one of them small
	pathSilentLx                   // nothing comes: a server that pads all it sends to a size the line loses
	pathExpiredLx
)

// verifyAddress is O16: questions through the tunnel, which the server has to
// acknowledge, until the proof. moved is how long the move has taken: the answer
// to its question is the only measure of the line before the first one here. At
// the deadline of the opening nothing is known: pathExpiredLx.
func (d *handshakeDetourLx) verifyAddress(ctx context.Context, conn *movableConnLx, stream transportHTTP.DatagramStream, question *pathQuestionLx, moved time.Duration) (pathVerdictLx, error) {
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
		whole := min(limit, moveTimeLx)
		left := whole - now.Sub(begun)
		if left <= 0 {
			// A reply to the first question comes later than the move has taken
			// only when the move was quicker than one round trip.
			if watch.silentSince(begun.Add(min(moved, whole/2))) {
				return pathSilentLx, nil
			}
			return pathUnverifiedLx, nil
		}
		if !now.Before(nextAsk) {
			question.renew()
			asked[question.id] = now
			lastAsked, nextAsk = now, now.Add(verifyIntervalLx)
			err := stream.SendDatagram(question.datagram)
			if errors.Is(err, transportHTTP.ErrDatagramUnsupported) || err != nil && isClosedLx(conn.closed) {
				return pathUnverifiedLx, E.Cause(err, "move to the direct line")
			}
		}
		askedAt, isAnswered, err := question.await(waitCtx, stream, asked, min(nextAsk.Sub(now), left))
		if isClosedLx(watch.verified) {
			break
		}
		if ctx.Err() != nil {
			if errors.Is(context.Cause(ctx), context.DeadlineExceeded) {
				return pathExpiredLx, nil
			}
			return pathUnverifiedLx, context.Cause(ctx)
		}
		if err != nil {
			return pathUnverifiedLx, E.Cause(err, "move to the direct line")
		}
		if isAnswered {
			limit = max(verifyTimeLx, verifyRoundsLx*time.Since(askedAt))
			nextAsk = lastAsked.Add(verifyPaceLx)
		}
	}
	return pathVerifiedLx, nil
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
	verdict, err := d.verifyAddress(ctx, conn, stream, question, time.Since(conn.boundAt))
	switch {
	case err != nil:
		return false, err
	case verdict == pathVerifiedLx:
		d.endSeries()
		return true, nil
	case verdict == pathSilentLx && conn.wide && !isClosedLx(conn.directProven):
		d.remember(opening.network) // what O9 would find
		return false, masque.ErrReopenLx
	case verdict != pathExpiredLx && d.reopenSeries(opening):
		d.logger.Info(unverifiedReopenLx, conn.watch.Load().seen())
		return false, masque.ErrReopenLx
	default:
		d.logger.Warn(unverifiedAcceptLx, conn.watch.Load().seen())
		return false, nil
	}
}

// reopenSeries is reopenUnverified with the mode of the next opening (O17).
func (d *handshakeDetourLx) reopenSeries(opening *detourOpeningLx) bool {
	if !d.reopenUnverified(opening) {
		return false
	}
	d.turnInSeries(opening)
	return true
}

// reopenUnverified counts an opening that ended with an address the server has
// not verified, or with its silence during the move, and tells whether one more fits the series.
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
	next := max(now.Sub(opening.begun), verifyLastLx)
	if d.unverified == verifyReopenLx || now.Sub(d.unverifiedSince)+next > verifySeriesLx {
		return false
	}
	d.unverified++
	return true
}

// seriesRest is the time an opening has when it goes on a series: what is left
// of verifySeriesLx, verifyLastLx at least. Zero for any other opening.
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
	return max(rest, verifyLastLx)
}

// endSeries is for an opening that ended in another way than reopenUnverified.
func (d *handshakeDetourLx) endSeries() {
	d.access.Lock()
	defer d.access.Unlock()
	d.unverified = 0
}
