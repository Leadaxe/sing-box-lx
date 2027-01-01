package masque

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-box/transport/masque"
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

const rehearsalNameLx = "handshake on the direct line before the move "

// The reasons to go without it.
const (
	rehearsalTurnedLx  = "the attempt before this one went with it"
	rehearsalDefaultLx = "the last tunnel that worked went without it"
)

// lineLifeTimeLx is how long after the opening the server has to be still
// answering for the attempt to be a good one. A network that needs the handshake
// may let a tunnel without it open and then lose it. QUIC asks an idle
// server every 15 s.
const lineLifeTimeLx = 30 * time.Second

// lineLifeLx tells whether a datagram of the server came lineLifeTimeLx after the
// opening or later. The break itself is seen much later than the last datagram.
type lineLifeLx struct {
	isDue  atomic.Bool // the time has passed, the next datagram is the proof
	proven atomic.Bool
}

func (l *lineLifeLx) begin(after time.Duration) {
	time.AfterFunc(after, func() { l.isDue.Store(true) })
}

// noteReceived is on the path of every datagram.
func (l *lineLifeLx) noteReceived(size int) {
	if l.isDue.Load() && size > 0 {
		l.proven.Store(true)
		l.isDue.Store(false)
	}
}

// rehearsalTurnLx is the mode of the next attempt: a network that knows the
// beginning of QUIC spoils the port with the handshake, one that keeps the state of
// flows needs it. A mode that has worked in this network is the default and begins
// every attempt; one that has not is followed by the other. A network change and a
// sleep of the device make it another network: all is forgotten, and the next attempt
// makes the handshake. A mode is why to go without it, empty to go with it.
type rehearsalTurnLx struct {
	next      string
	byDefault string
	hasWorked bool // byDefault is the mode of a good attempt
	// isRepeated tells that a tunnel by default has ended too soon and the default was
	// tried once more. Without an end to that a tunnel that opens and goes silent would
	// come again and again.
	isRepeated bool

	// Of the tunnel opened last.
	mode       string
	life       *lineLifeLx
	cutsAtOpen int

	cuts int // counts the pauses, the network changes and the sleeps
}

func (r *rehearsalTurnLx) opened(life *lineLifeLx) {
	// The end of the one before may have been no news: a refused registration.
	r.settleLast()
	r.mode, r.life, r.cutsAtOpen = r.next, life, r.cuts
}

// turn is the end of an attempt in the given mode.
func (r *rehearsalTurnLx) turn(mode string) {
	r.next = ""
	if mode == "" {
		r.next = rehearsalTurnedLx
	}
}

// ended is the end of an open tunnel by itself. One that a pause or a network change
// has cut may bring it too, after the cut.
func (r *rehearsalTurnLx) ended() {
	if r.life == nil || r.cuts != r.cutsAtOpen {
		return
	}
	switch {
	case r.settle():
		r.next = r.byDefault
	case r.hasWorked && !r.isRepeated && (r.mode == "") == (r.byDefault == ""):
		r.next, r.isRepeated = r.byDefault, true
	default:
		r.turn(r.mode)
	}
}

// cut is a pause: the network is the same.
func (r *rehearsalTurnLx) cut() {
	r.settleLast()
	r.cuts++
	r.next = r.byDefault
}

// forget is a network change or a sleep of the device.
func (r *rehearsalTurnLx) forget() {
	*r = rehearsalTurnLx{cuts: r.cuts + 1}
}

func (r *rehearsalTurnLx) settleLast() {
	if r.life != nil && r.cuts == r.cutsAtOpen {
		r.settle()
	}
}

// settle sets the default when the last tunnel was a good attempt.
func (r *rehearsalTurnLx) settle() (isGood bool) {
	if !r.life.proven.Load() {
		return false
	}
	r.byDefault, r.hasWorked, r.isRepeated = "", true, false
	if r.mode != "" {
		r.byDefault = rehearsalDefaultLx
	}
	return true
}

func (d *handshakeDetourLx) rehearsalCuts() int {
	d.access.Lock()
	defer d.access.Unlock()
	return d.rehearsal.cuts
}

// rehearses tells whether the opening makes the handshake.
func (d *handshakeDetourLx) rehearses() bool {
	if d.warmup != option.HandshakeDetourWarmupAuto {
		return d.warmup == option.HandshakeDetourWarmupAlways
	}
	d.access.Lock()
	skip := d.rehearsal.next
	d.access.Unlock()
	if skip != "" {
		d.logger.Info(rehearsalNameLx, "skipped: ", skip)
	}
	return skip == ""
}

// learnRehearsal takes the end of an opening. It is an attempt when it has come to
// the direct line and nothing has cut it; ErrReopenLx goes on with the same one, see
// turnInSeries.
func (d *handshakeDetourLx) learnRehearsal(ctx context.Context, opening *detourOpeningLx, err error) {
	if d.warmup != option.HandshakeDetourWarmupAuto || opening.conn.line.Load() == nil || err == masque.ErrReopenLx {
		return
	}
	isCut := err != nil && ctx.Err() != nil && !errors.Is(context.Cause(ctx), context.DeadlineExceeded)
	d.access.Lock()
	defer d.access.Unlock()
	// A network change closes the connection, which may be seen here before the end
	// of ctx.
	if isCut || d.rehearsal.cuts != opening.cuts {
		return
	}
	if err != nil {
		d.rehearsal.turn(d.rehearsal.next)
		return
	}
	d.rehearsal.opened(opening.conn.life)
	opening.conn.life.begin(d.lifeTime)
}

// turnInSeries makes the next opening of a series go the other way than this one,
// which the server has not verified (O16).
func (d *handshakeDetourLx) turnInSeries(opening *detourOpeningLx) {
	if d.warmup != option.HandshakeDetourWarmupAuto {
		return
	}
	d.access.Lock()
	defer d.access.Unlock()
	if d.rehearsal.cuts == opening.cuts {
		d.rehearsal.turn(d.rehearsal.next)
	}
}

// broken, paused, slept and wallNow are those of masque.ClientLXOptions of the
// endpoint, nil without the key.
func (d *handshakeDetourLx) broken() func() {
	return d.onRehearsal((*rehearsalTurnLx).ended)
}

func (d *handshakeDetourLx) paused() func() {
	return d.onRehearsal((*rehearsalTurnLx).cut)
}

func (d *handshakeDetourLx) slept() func() {
	return d.onRehearsal((*rehearsalTurnLx).forget)
}

func (d *handshakeDetourLx) wallNow() func() time.Time {
	if d == nil {
		return nil
	}
	return func() time.Time {
		d.access.Lock()
		now := d.now
		d.access.Unlock()
		return now()
	}
}

func (d *handshakeDetourLx) onRehearsal(do func(*rehearsalTurnLx)) func() {
	if d == nil {
		return nil
	}
	return func() {
		d.access.Lock()
		defer d.access.Unlock()
		do(&d.rehearsal)
	}
}

// rehearse makes that handshake on conn. Whatever its end, the move goes on with
// the line it returns, on the same port. The line drops the late datagrams of the
// handshake: they prove nothing about the main connection (O7, O8, O9, O16).
func (d *handshakeDetourLx) rehearse(ctx context.Context, conn net.Conn) net.Conn {
	if d.client == nil {
		d.logger.Debug(rehearsalNameLx, "not made: no client")
		return conn
	}
	begun := time.Now()
	ctx, cancel := context.WithTimeoutCause(ctx, rehearseTimeLx, E.New("no end of it in ", rehearseTimeLx))
	defer cancel()
	line, certificateErr, err := d.client.RehearseHTTP3Lx(ctx, conn)
	took := time.Since(begun).Milliseconds()
	switch {
	case errors.Is(err, transportHTTP.ErrNotRehearsedLx):
		d.logger.Debug(rehearsalNameLx, err)
	case err != nil:
		d.logger.Info(rehearsalNameLx, "failed after ", took, " ms, moving without it: ", err)
	case certificateErr != nil:
		d.logger.Info(rehearsalNameLx, "done in ", took, " ms, with a wrong certificate of the server: ", certificateErr)
	default:
		d.logger.Info(rehearsalNameLx, "done in ", took, " ms")
	}
	return line
}
