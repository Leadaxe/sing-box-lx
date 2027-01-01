package masque

import (
	"context"
	"encoding/binary"
	"errors"
	"sync"
	"time"

	"github.com/sagernet/sing-box/transport/masque"
	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 204 ALGORITHM O18 — the early order. The server of Cloudflare Zero
// Trust closes the temporary tunnel when the request of a tunnel comes from
// inside it, and the main connection goes with it. There the connection moves
// when its handshake is done, and the request leaves from the direct line.

const (
	// earlyMarginLx goes on top of the round trip the move waits for: the time of
	// one packet is not the time of the next.
	earlyMarginLx = 50 * time.Millisecond
	// earlyHeldLx is more than QUIC sends before it needs an answer.
	earlyHeldLx = 32

	earlyOrderLx     = "the server closes the temporary tunnel when a tunnel is requested inside it, reopening: from now on the connection moves to the direct line before the request"
	earlyOrderOverLx = "the move before the request of the tunnel has not worked, the next opening makes the request first"
)

var errNoMoveAnswerLx = E.New("move to the direct line: no answer; UDP to the server may be blocked")

// carrierClosedLx is the end of a carrier that asks for the early order.
type carrierClosedLx struct{ error }

// learnOrder takes the end of an opening and returns its error. ctx is the one
// the opening was given, without its own ends.
func (d *handshakeDetourLx) learnOrder(ctx context.Context, opening *detourOpeningLx, err error) error {
	if _, isClosed := err.(carrierClosedLx); isClosed {
		d.access.Lock()
		d.early = true
		d.access.Unlock()
		d.logger.Info(earlyOrderLx)
		return masque.ErrReopenPacedLx
	}
	// Without a connection the helper is to blame, which says nothing of the order.
	if err == nil || err == masque.ErrReopenLx || !opening.early || opening.conn == nil {
		return err
	}
	isCut := ctx.Err() != nil && !errors.Is(context.Cause(ctx), context.DeadlineExceeded)
	d.access.Lock()
	isOver := !isCut && d.rehearsal.cuts == opening.cuts
	if isOver {
		d.early = false
	}
	d.access.Unlock()
	if isOver {
		d.logger.Debug(earlyOrderOverLx)
	}
	return err
}

func (d *handshakeDetourLx) isEarly() bool {
	d.access.Lock()
	defer d.access.Unlock()
	return d.early
}

// earlyMoveLx is what a conn of the early order knows of the handshake of QUIC.
type earlyMoveLx struct {
	access   sync.Mutex
	asked    time.Time     // the first datagram has left
	trip     time.Duration // from then to the first one of the server
	finished time.Time     // QUIC had its first packet with a short header: its Finished has left
	answered bool          // the server has sent one
	held     [][]byte      // of QUIC, for the direct line

	ready   chan struct{} // closed when both sides have sent a short header
	done    chan struct{} // closed when the line is bound, or never will be
	replied chan struct{} // closed when the server has opened the tunnel
}

func newEarlyMoveLx() *earlyMoveLx {
	return &earlyMoveLx{ready: make(chan struct{}), done: make(chan struct{}), replied: make(chan struct{})}
}

// isReady tells that the connection can do without the carrier.
func (e *earlyMoveLx) isReady() bool {
	return e != nil && isClosedLx(e.ready)
}

func (e *earlyMoveLx) checkReady() {
	if e.answered && !e.finished.IsZero() && !isClosedLx(e.ready) {
		close(e.ready)
	}
}

// noteCarried takes a datagram of the server.
func (e *earlyMoveLx) noteCarried(isShort bool) {
	e.access.Lock()
	defer e.access.Unlock()
	if e.trip == 0 && !e.asked.IsZero() {
		e.trip = time.Since(e.asked)
	}
	if isShort {
		e.answered = true
		e.checkReady()
	}
}

// hold takes a datagram of QUIC and returns what of it goes into the carrier,
// nil for nothing. The packet with a short header waits for the direct line: it
// may hold the request of the tunnel. In a datagram that begins with the
// handshake it is spoiled and not cut off: a datagram with an Initial packet has
// a least size.
func (e *earlyMoveLx) hold(datagram []byte) (carried []byte) {
	e.access.Lock()
	defer e.access.Unlock()
	if e.asked.IsZero() {
		e.asked = time.Now()
	}
	short := shortPacketLx(datagram)
	if short < 0 {
		return datagram
	}
	if e.finished.IsZero() {
		e.finished = time.Now()
		e.checkReady()
	}
	if len(e.held) < earlyHeldLx { // QUIC repeats the rest
		e.held = append(e.held, append([]byte(nil), datagram[short:]...))
	}
	if short == 0 {
		return nil
	}
	carried = append([]byte(nil), datagram...)
	carried[len(carried)-1] ^= 0xff // in the tag of its encryption
	return carried
}

// wait waits until the server has the Finished message of QUIC. The only word of
// the server about it is encrypted, but the message has come after one round trip
// for certain, and the first exchange has measured one. A packet of the server
// with a short header alone is no sign: it may send some before the message.
func (e *earlyMoveLx) wait(ctx context.Context, closed <-chan struct{}) bool {
	select {
	case <-e.ready:
	case <-closed:
		return false
	case <-ctx.Done():
		return false
	}
	e.access.Lock()
	rest := time.Until(e.finished.Add(e.trip + earlyMarginLx))
	e.access.Unlock()
	timer := time.NewTimer(rest)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-closed:
	case <-ctx.Done():
	}
	return false
}

// takeHeld is for the line that is bound: nothing is held any more.
func (e *earlyMoveLx) takeHeld() [][]byte {
	e.access.Lock()
	defer e.access.Unlock()
	held := e.held
	e.held = nil
	return held
}

// moveEarly binds the direct line next to an opening that waits for the reply
// of the server, and ends that opening when none comes. The conn owns the line:
// it closes one bound after its own end too.
func (d *handshakeDetourLx) moveEarly(ctx context.Context, opening *detourOpeningLx) {
	conn, early := opening.conn, opening.conn.early
	if !early.wait(ctx, conn.closed) {
		close(early.done)
		return
	}
	d.logger.Debug("handshake through ", d.helper, " done, moving to the direct line before the request of the tunnel")
	ctx, cancel := context.WithTimeout(ctx, moveTimeLx)
	defer cancel()
	line, err := d.dialDirect(ctx, conn)
	if err != nil {
		opening.cancel(E.Cause(err, "move to the direct line"))
		close(early.done)
		return
	}
	conn.bind(line)
	for _, datagram := range early.takeHeld() {
		_, _ = conn.Write(datagram)
	}
	close(early.done)
	silence := time.NewTimer(conn.silentTime()) // O8
	defer silence.Stop()
	for {
		select {
		case <-early.replied:
			return
		case <-conn.closed:
			return
		case <-silence.C:
			if ctx.Err() != nil || !conn.watch.Load().isEmpty() {
				continue // the reply may take its time
			}
			if d.reopenSeries(opening) {
				d.logger.Info(silentMoveLx, conn.watch.Load().seen())
				opening.cancel(masque.ErrReopenLx)
				return
			}
		case <-ctx.Done():
		}
		opening.cancel(errNoMoveAnswerLx) // nothing when the opening is over
		return
	}
}

// shortPacketLx finds the packet with a short header in a datagram of QUIC, which
// is always the last one; -1 without it.
func shortPacketLx(datagram []byte) int {
	for offset := 0; offset < len(datagram); {
		if datagram[offset]&0x80 == 0 {
			return offset
		}
		size := longPacketSizeLx(datagram[offset:])
		if size == 0 {
			return -1
		}
		offset += size
	}
	return -1
}

// longPacketSizeLx is the size of the packet with a long header a datagram of a
// client begins with, 0 when it is not of QUIC version 1.
func longPacketSizeLx(datagram []byte) int {
	if len(datagram) < 6 || binary.BigEndian.Uint32(datagram[1:]) != 1 {
		return 0
	}
	offset := 5
	for range 2 { // the connection IDs
		if offset >= len(datagram) {
			return 0
		}
		offset += 1 + int(datagram[offset])
	}
	fields := 1
	if datagram[0]>>4&3 == 0 {
		fields = 2 // Initial: the token
	}
	for range fields {
		if offset >= len(datagram) {
			return 0
		}
		width := 1 << (datagram[offset] >> 6)
		if offset+width > len(datagram) {
			return 0
		}
		length := uint64(datagram[offset] & 0x3f)
		for _, next := range datagram[offset+1 : offset+width] {
			length = length<<8 | uint64(next)
		}
		offset += width
		if length > uint64(len(datagram)-offset) {
			return 0
		}
		offset += int(length)
	}
	return offset
}
