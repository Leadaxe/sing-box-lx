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
	verifyTimeLx     = time.Second // without an answer; with one, 4 round trips if that is more
	verifyIntervalLx = 150 * time.Millisecond
	// verifyAnswersLx is how many answers of a server that has not verified the
	// address condemn the opening. The first may have crossed our PATH_RESPONSE.
	verifyAnswersLx = 2
	// verifyReopenLx is how many openings in a row may end that way, and
	// verifySeriesLx how long they may take together.
	verifyReopenLx = 2
	verifySeriesLx = 15 * time.Second
	// answerOverheadLx is what QUIC adds to a datagram with an answer in it when
	// it does not pad it: headers, the tag and an ACK.
	answerOverheadLx = 64

	unverifiedReopenLx = "the server has not verified the address of the direct line, reopening"
	unverifiedAcceptLx = "the server has not verified the address of the direct line, the tunnel is opened as it is"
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
	for first := range w.sent {
		var sum int
		var withQuestion bool
		for _, size := range w.sent[first:min(first+3, len(w.sent))] {
			sum += size
			withQuestion = withQuestion || size > question
			if holder == 3*sum {
				if withQuestion {
					return pathUnverifiedLx
				}
				return pathUnknownLx
			}
		}
	}
	if holder > 0 && holder <= answer+answerOverheadLx {
		return pathVerifiedLx
	}
	return pathUnknownLx // padded for a reason of its own: a probe of the path
}

// verifyAddress is O16: questions through the tunnel, one at a time, until the
// address is known to be verified or known not to be. Without a verdict in its
// time the opening goes on.
func (d *handshakeDetourLx) verifyAddress(ctx context.Context, conn *movableConnLx, stream transportHTTP.DatagramStream, question *pathQuestionLx) (pathVerdictLx, error) {
	watch := conn.watch.Load()
	watch.begin()
	begun := time.Now()
	asked := make(map[uint16]time.Time) // an answer may come after the next question
	limit, interval := verifyTimeLx, pathQuestionIntervalLx
	var unverified int
	for watch.verdict(0, 0) != pathVerifiedLx {
		left := limit - time.Since(begun)
		if left <= 0 {
			return pathUnknownLx, nil
		}
		question.renew()
		asked[question.id] = time.Now()
		err := stream.SendDatagram(question.datagram)
		if errors.Is(err, transportHTTP.ErrDatagramUnsupported) || err != nil && isClosedLx(conn.closed) {
			return pathUnknownLx, E.Cause(err, "move to the direct line")
		}
		answer, askedAt, err := question.await(ctx, stream, asked, min(interval, left))
		if ctx.Err() != nil {
			if errors.Is(context.Cause(ctx), context.DeadlineExceeded) {
				return pathUnknownLx, nil
			}
			return pathUnknownLx, context.Cause(ctx)
		}
		if err != nil {
			return pathUnknownLx, E.Cause(err, "move to the direct line")
		}
		if answer == 0 {
			continue
		}
		roundTrip := time.Since(askedAt)
		question.roundTrip = roundTrip
		limit = max(limit, 4*roundTrip)
		interval = max(verifyIntervalLx, 2*roundTrip)
		switch watch.verdict(len(question.datagram), answer) {
		case pathVerifiedLx:
			return pathVerifiedLx, nil
		case pathUnverifiedLx:
			unverified++
			if unverified == verifyAnswersLx {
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
		q.syn.take(stream, datagram)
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
	if d.checkTCP {
		question.syn = newPathSYNLx(opening.conn.local.Addr())
		_ = question.syn.send(stream)
	}
	verdict, err := d.verifyAddress(ctx, opening.conn, stream, question)
	if err != nil {
		return false, err
	}
	reopen, accept := unverifiedReopenLx, unverifiedAcceptLx
	if verdict != pathUnverifiedLx {
		var opensTCP bool
		if question.syn != nil {
			opensTCP, err = d.verifyTCP(ctx, opening.conn, stream, question.syn, question.roundTrip)
			if err != nil {
				return false, err
			}
		}
		if question.syn == nil || opensTCP {
			d.endSeries()
			return true, nil
		}
		reopen, accept = silentTCPReopenLx, silentTCPAcceptLx
	}
	if d.reopenUnverified(opening) {
		d.logger.Info(reopen)
		return false, masque.ErrReopenLx
	}
	d.logger.Warn(accept)
	// The address is verified when TCP alone is silent: O9 may judge.
	return verdict != pathUnverifiedLx, nil
}

// reopenUnverified counts an opening that ended with an address the server has
// not verified and tells whether one more fits the series.
func (d *handshakeDetourLx) reopenUnverified(opening *detourOpeningLx) bool {
	d.access.Lock()
	defer d.access.Unlock()
	now := d.now()
	if d.unverified == 0 || now.Sub(d.unverifiedSince) > verifySeriesLx {
		d.unverified, d.unverifiedSince = 0, opening.begun
	}
	// The next one takes about as long as this one has.
	if d.unverified == verifyReopenLx || now.Sub(d.unverifiedSince)+now.Sub(opening.begun) > verifySeriesLx {
		d.unverified = 0
		return false
	}
	d.unverified++
	return true
}

func (d *handshakeDetourLx) endSeries() {
	d.access.Lock()
	defer d.access.Unlock()
	d.unverified = 0
}
