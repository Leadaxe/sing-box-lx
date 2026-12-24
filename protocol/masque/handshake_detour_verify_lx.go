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
	// verifyTimeLx is for a server that has not answered. With an answer it is
	// verifyRoundsLx round trips if that is more, and moveTimeLx at most.
	verifyTimeLx   = time.Second
	verifyRoundsLx = 5
	// verifyIntervalLx, or two round trips if that is more, is the wait for an
	// answer. It is also how long after an answer of a server that keeps to the
	// limit a question is sent whose answer can condemn the opening: on a line
	// that works the limit goes 0.1 to 0.2 s after the move.
	verifyIntervalLx = 200 * time.Millisecond
	verifyPaceLx     = 50 * time.Millisecond // between two questions
	// verifyReopenLx is how many openings in a row may end that way, and
	// verifySeriesLx how long they may take together.
	verifyReopenLx = 2
	verifySeriesLx = 15 * time.Second
	// answerOverheadLx is what QUIC adds to a datagram with an answer in it when
	// it does not pad it: headers, the tag and an ACK.
	answerOverheadLx = 64
	// questionOverheadLx is the least it adds to a question: the tag.
	questionOverheadLx = 16

	unverifiedReopenLx = "the server has not verified the address of the direct line, reopening"
	unverifiedAcceptLx = "the server has not verified the address of the direct line, the tunnel is opened as it is"
	unverifiedDoubtLx  = "it is not clear whether the server has verified the address of the direct line, no check for large datagrams"
)

// pathWatchLx takes the sizes of the datagrams of the direct line from its bind
// to the end of the check.
type pathWatchLx struct {
	access        sync.Mutex
	sentTotal     int
	receivedTotal int
	sent          []int // since the check began
	received      []int
}

func (w *pathWatchLx) noteSent(size int) {
	if w == nil {
		return
	}
	w.access.Lock()
	defer w.access.Unlock()
	w.sentTotal += size
	w.sent = append(w.sent, size)
}

func (w *pathWatchLx) noteReceived(size int) {
	if w == nil || size <= 0 {
		return
	}
	w.access.Lock()
	defer w.access.Unlock()
	w.receivedTotal += size
	w.received = append(w.received, size)
}

// begin forgets the sizes from before the check, not the totals.
func (w *pathWatchLx) begin() {
	w.access.Lock()
	defer w.access.Unlock()
	w.sent, w.received = w.sent[:0], w.received[:0]
}

type pathVerdictLx int

const (
	pathUnknownLx pathVerdictLx = iota
	pathVerifiedLx
	pathUnverifiedLx
	// pathDoubtfulLx: the time has run out with a sign of the limit and no proof
	// of its end. The large datagram of O9 may be held back by the limit.
	pathDoubtfulLx
)

// verdict judges by what has come. More than three times what was sent is the
// proof that the limit is off. answer is the size of an answer that has just
// been read, 0 without one: a server under the limit pads the datagram that holds
// it to three times the question to the byte.
func (w *pathWatchLx) verdict(question int, answer int) pathVerdictLx {
	w.access.Lock()
	defer w.access.Unlock()
	if w.receivedTotal > 3*w.sentTotal {
		return pathVerifiedLx
	}
	if answer == 0 {
		return pathUnknownLx
	}
	var holder int // the last datagram the answer fits in
	for _, size := range w.received {
		if size > answer {
			holder = size
		}
	}
	var padded bool
	for first := range w.sent {
		var sum int
		var withQuestion bool
		for _, size := range w.sent[first:min(first+3, len(w.sent))] {
			sum += size
			withQuestion = withQuestion || size >= question+questionOverheadLx
			if holder != 3*sum {
				continue
			}
			if withQuestion {
				return pathUnverifiedLx
			}
			padded = true // to an ACK of ours
		}
	}
	if !padded && holder > 0 && holder <= answer+answerOverheadLx {
		return pathVerifiedLx
	}
	return pathUnknownLx // padded for a reason of its own: a probe of the path
}

// verifyAddress is O16: questions through the tunnel until the address is known
// to be verified or known not to be. Without a verdict in its time the opening
// goes on.
func (d *handshakeDetourLx) verifyAddress(ctx context.Context, conn *movableConnLx, stream transportHTTP.DatagramStream, question *pathQuestionLx) (pathVerdictLx, error) {
	watch := conn.watch.Load()
	watch.begin()
	begun := time.Now()
	asked := make(map[uint16]time.Time) // an answer may come after the next question
	limit, interval := verifyTimeLx, pathQuestionIntervalLx
	var lastAsked, nextAsk time.Time
	var condemnFrom time.Time // zero without a sign of the limit
	undecided := func() pathVerdictLx {
		if condemnFrom.IsZero() {
			return pathUnknownLx
		}
		return pathDoubtfulLx
	}
	for watch.verdict(0, 0) != pathVerifiedLx {
		now := time.Now()
		left := limit - now.Sub(begun)
		if left <= 0 {
			return undecided(), nil
		}
		if !now.Before(nextAsk) {
			question.renew()
			asked[question.id] = now
			lastAsked, nextAsk = now, now.Add(interval)
			err := stream.SendDatagram(question.datagram)
			if errors.Is(err, transportHTTP.ErrDatagramUnsupported) || err != nil && isClosedLx(conn.closed) {
				return pathUnknownLx, E.Cause(err, "move to the direct line")
			}
		}
		answer, askedAt, err := question.await(ctx, stream, asked, min(nextAsk.Sub(now), left))
		if ctx.Err() != nil {
			if errors.Is(context.Cause(ctx), context.DeadlineExceeded) {
				return pathDoubtfulLx, nil // the time of the opening, not of the line
			}
			return pathUnknownLx, context.Cause(ctx)
		}
		if err != nil {
			return pathUnknownLx, E.Cause(err, "move to the direct line")
		}
		if answer == 0 {
			continue
		}
		answered := time.Now()
		roundTrip := answered.Sub(askedAt)
		limit = min(max(limit, verifyRoundsLx*roundTrip), moveTimeLx)
		interval = max(verifyIntervalLx, 2*roundTrip)
		nextAsk = lastAsked.Add(verifyPaceLx)
		switch watch.verdict(len(question.datagram), answer) {
		case pathVerifiedLx:
			return pathVerifiedLx, nil
		case pathUnverifiedLx:
			if condemnFrom.IsZero() {
				condemnFrom = answered.Add(interval)
			} else if !askedAt.Before(condemnFrom) {
				return pathUnverifiedLx, nil
			}
		}
	}
	return pathVerifiedLx, nil
}

// await returns the size of the first answer to one of the questions asked and
// when that one was sent, a zero size when none has come in time.
func (q *pathQuestionLx) await(ctx context.Context, stream transportHTTP.DatagramStream, asked map[uint16]time.Time, timeout time.Duration) (int, time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		datagram, err := stream.ReceiveDatagram(ctx)
		if err != nil {
			if ctx.Err() != nil {
				err = nil
			}
			return 0, time.Time{}, err
		}
		id, isAnswer := q.answerID(datagram)
		askedAt, isAsked := asked[id]
		if isAnswer && isAsked {
			delete(asked, id)
			return len(datagram), askedAt, nil
		}
	}
}

// proveAddress is O16 with what follows from it: ErrReopenLx, or the tunnel as
// it is when the openings of the series are spent. checked tells that O9 may
// judge the line.
func (d *handshakeDetourLx) proveAddress(ctx context.Context, opening *detourOpeningLx, stream transportHTTP.DatagramStream, question *pathQuestionLx) (checked bool, err error) {
	verdict, err := d.verifyAddress(ctx, opening.conn, stream, question)
	if err != nil {
		return false, err
	}
	switch verdict {
	case pathUnverifiedLx:
		if d.reopenUnverified(opening) {
			d.logger.Info(unverifiedReopenLx)
			return false, masque.ErrReopenLx
		}
		d.logger.Warn(unverifiedAcceptLx)
		return false, nil
	case pathVerifiedLx:
		d.endSeries()
		return true, nil
	case pathDoubtfulLx:
		d.logger.Debug(unverifiedDoubtLx)
		return false, nil
	default:
		return true, nil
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
