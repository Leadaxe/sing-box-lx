package masque

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxdatagram"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 204 ALGORITHM O19 — the two ways through the helper: its plain UDP to
// the server (M8), and the temporary tunnel over HTTP/2 (M4) when that does not
// work. Here are the choice, its memory and what is seen of it from outside (S7).

const (
	udpDialTimeLx   = 5 * time.Second
	udpAnswerWaitLx = 2 * time.Second
	udpMemoryLx     = time.Hour
	// udpRefusalsLx is how many refused reads in a row are the end of the UDP of the
	// helper: a socket may give nothing else, at once and for ever.
	udpRefusalsLx = 8

	foreignAnswerLx = "the server that answered is not WARP"

	// The hints of F9 and F10: some addresses of WARP take one version alone.
	noHTTP2HintLx = "; the server address may not serve WARP over HTTP/2"
	noHTTP3HintLx = "; the server address may not serve WARP over HTTP/3"

	udpMemoryOverLx    = "the memory of the helper without UDP is over: 1h has passed"
	udpMemoryChangedLx = "the memory of the helper without UDP is over: the network changed"
	udpMemoryDroppedLx = "the memory of the helper without UDP is over: the temporary tunnel has not opened either"
)

var errHelperNoUDPLx error = detourErrorLx{E.New("the helper carries no UDP"), adapter.HandshakeDetourFailureNoUDP}

// udpFailedLx is the cause of an opening that got no tunnel over the UDP of the
// helper: the path is to blame.
type udpFailedLx struct{ error }

// detourPathLx is how the last connection was opened (S7).
type detourPathLx struct {
	udp    string
	tunnel string
	moved  bool

	failure string
}

// detourErrorLx is the error of an opening with its code for the status (S7).
type detourErrorLx struct {
	error
	failure string
}

func (e detourErrorLx) Unwrap() error { return e.error }

func failureOfLx(err error, other string) string {
	if coded, isCoded := errors.AsType[detourErrorLx](err); isCoded {
		return coded.failure
	}
	return other
}

// noteFailure keeps the code of an opening that failed. One that is cut has none.
func (d *handshakeDetourLx) noteFailure(ctx context.Context, opening *detourOpeningLx, err error) {
	if err == nil || isCutLx(ctx) {
		return
	}
	failure := adapter.HandshakeDetourFailureHandshake // F2
	if opening.replied {
		failure = adapter.HandshakeDetourFailureDirectLine // F3
	}
	failure = failureOfLx(err, failure)
	d.access.Lock()
	defer d.access.Unlock()
	if d.rehearsal.cuts == opening.cuts {
		d.path.failure = failure
	}
}

// learnHelper takes the first end of a temporary tunnel after the UDP path has
// failed (O19): without one (F1) the helper is down, which says nothing of its UDP.
// A cut opening leaves the question to the next one.
func (d *handshakeDetourLx) learnHelper(ctx context.Context, opening *detourOpeningLx, err error) {
	if !opening.triesTunnel {
		return
	}
	var isDown bool
	if _, isClosed := err.(carrierClosedLx); err != nil && !isClosed && !opening.replied {
		failure := failureOfLx(err, "")
		isDown = failure == adapter.HandshakeDetourFailureHelper || failure == adapter.HandshakeDetourFailureNoHTTP2
	}
	isCut := err != nil && isCutLx(ctx)
	d.access.Lock()
	isCut = isCut || err != nil && d.rehearsal.cuts != opening.cuts
	isOver := isDown && !isCut && d.noUDPDoubted && !d.noUDPUntil.IsZero()
	if isOver {
		d.noUDPUntil = time.Time{}
	}
	if !isCut {
		d.noUDPDoubted = false
	}
	d.access.Unlock()
	if isOver {
		d.logger.Debug(udpMemoryDroppedLx)
	}
}

func (d *handshakeDetourLx) notePath(note func(path *detourPathLx)) {
	d.access.Lock()
	defer d.access.Unlock()
	note(&d.path)
}

// isCutLx tells an opening that was ended by us from one that ran out of time.
func isCutLx(ctx context.Context) bool {
	return ctx.Err() != nil && !errors.Is(context.Cause(ctx), context.DeadlineExceeded)
}

// choosePath tells whether the opening goes over the UDP of the helper, and why
// it does not.
func (d *handshakeDetourLx) choosePath() (overUDP bool, reason string, err error) {
	if d.mode == option.HandshakeDetourModeH2 {
		return false, "handshake.mode is h2", nil
	}
	// A group names the networks of its choice. One that is not there fails at the
	// dial.
	helper, loaded := d.outbounds.Outbound(d.helper)
	if loaded && !slices.Contains(helper.Network(), N.NetworkUDP) {
		if d.mode == option.HandshakeDetourModeH3 {
			return false, "", errHelperNoUDPLx
		}
		return false, errHelperNoUDPLx.Error(), nil
	}
	if d.mode != option.HandshakeDetourModeH3 && d.remembersNoUDP() {
		return false, "UDP through the helper has failed within the last hour", nil
	}
	return true, "", nil
}

func (d *handshakeDetourLx) remembersNoUDP() bool {
	d.access.Lock()
	isRemembered := !d.noUDPUntil.IsZero()
	isOver := isRemembered && !d.now().Before(d.noUDPUntil)
	if isOver {
		d.noUDPUntil = time.Time{}
	}
	d.access.Unlock()
	if isOver {
		d.logger.Debug(udpMemoryOverLx)
	}
	return isRemembered && !isOver
}

// takeUDPCause returns why the UDP path has failed when this opening goes on
// from that failure at once.
func (d *handshakeDetourLx) takeUDPCause(opening *detourOpeningLx) {
	d.access.Lock()
	defer d.access.Unlock()
	if d.udpCauseCuts == opening.cuts { // no pause or network change since
		opening.udpCause = d.udpCause
	}
	d.udpCause = nil
}

// learnPath takes the end of an opening over UDP that got no tunnel and returns
// its error. ctx is the one the opening was given, without its own ends.
func (d *handshakeDetourLx) learnPath(ctx context.Context, opening *detourOpeningLx, err error) error {
	if err == nil || !opening.overUDP || opening.replied {
		return err
	}
	failed, isFailed := err.(udpFailedLx) // the other is a refused registration
	isCut := isCutLx(ctx)
	d.access.Lock()
	isCut = isCut || d.rehearsal.cuts != opening.cuts
	if !isCut {
		d.path.udp = adapter.HandshakeDetourFailed
		if isFailed && d.mode != option.HandshakeDetourModeH3 {
			d.noUDPUntil, d.noUDPDoubted = d.now().Add(udpMemoryLx), true
		}
	}
	d.access.Unlock()
	switch {
	case isCut || !isFailed:
		return err
	case d.mode == option.HandshakeDetourModeH3:
		return d.carrierError(detourErrorLx{E.Cause(failed.error, "over UDP"), adapter.HandshakeDetourFailureNoUDP})
	}
	opening.udpCause = failed.error
	d.endSeries() // the next opening has the whole of its time
	d.logger.Info("handshake detour ", d.helper, ": UDP does not work: ", failed.error, "; reopening through the temporary tunnel, remembered for 1h if it opens")
	return masque.ErrReopenLx
}

// keepUDPCause hands the cause to an opening that follows at once.
func (d *handshakeDetourLx) keepUDPCause(opening *detourOpeningLx) {
	d.access.Lock()
	defer d.access.Unlock()
	d.udpCause, d.udpCauseCuts = opening.udpCause, opening.cuts
}

// udpError is the error of a main connection that got no tunnel over UDP.
func (d *handshakeDetourLx) udpError(err error) error {
	if errors.Is(err, transportHTTP.ErrRegistrationRefusedLx) {
		return E.Cause(err, "handshake through ", d.helper)
	}
	if isForeignServer(err) {
		err = E.Cause(err, foreignAnswerLx)
	}
	return udpFailedLx{err}
}

// tunnelError is F1 of the temporary tunnel, with the cause of the UDP path
// before it when that was tried (F8).
func (d *handshakeDetourLx) tunnelError(opening *detourOpeningLx, cause error) error {
	if opening.udpCause == nil {
		return d.carrierError(cause)
	}
	return d.carrierError(E.Cause(cause, "over UDP: ", opening.udpCause, "; temporary tunnel"))
}

// dialInTimeLx dials UDP for udpDialTimeLx at most. The context of a dial that is
// over lives on with the opening: the conn of some helpers ends with it.
func dialInTimeLx(ctx context.Context, helperDialer N.Dialer, server M.Socksaddr) (net.Conn, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	errLate := E.New("UDP did not open in ", udpDialTimeLx)
	timer := time.AfterFunc(udpDialTimeLx, func() { cancel(errLate) })
	conn, err := helperDialer.DialContext(ctx, N.NetworkUDP, server)
	if timer.Stop() {
		return conn, err
	}
	if err == nil {
		conn.Close()
	}
	if cause := context.Cause(ctx); cause != nil {
		return nil, cause
	}
	return nil, errLate
}

// openUDP opens the UDP path (M8).
func (d *handshakeDetourLx) openUDP(ctx context.Context, opening *detourOpeningLx, helperDialer N.Dialer, server netip.AddrPort, local netip.Addr) (*movableConnLx, error) {
	// The helper may bring a datagram in a stream: one that is too long is cut, not
	// an error.
	line, err := dialInTimeLx(ctx, lxdatagram.UnguardedDialer(helperDialer, d.logger), M.SocksaddrFromNetIP(server))
	if err != nil {
		return nil, err
	}
	conn := newMovableConnLx(server, netip.AddrPortFrom(local, innerPortLx()), d.options.HTTP3Options.InitialPacketSize)
	conn.overUDP = true
	conn.carry(&udpCarrierLx{Conn: line, onSilence: func() {
		if !conn.answered.Load() {
			opening.cancel(udpFailedLx{E.New("no answer in ", udpAnswerWaitLx)})
		}
	}})
	go conn.readUDP(line, func(err error) {
		if !conn.hasReply() { // after it the move needs the direct line alone
			opening.cancel(udpFailedLx{E.Cause(err, "UDP through the helper broke")})
		}
	})
	return conn, nil
}

// carrierLx takes the datagrams of the main connection to the server until the
// move. One goroutine sends and closes.
type carrierLx interface {
	// send takes what movableConnLx.frame has made.
	send(packet *buf.Buffer)
	// cut ends a send that is stuck.
	cut()
	Close() error
}

type tunnelCarrierLx struct {
	*masque.Client
	httpClient *transportHTTP.Client
}

func (t *tunnelCarrierLx) send(packet *buf.Buffer) {
	_ = t.WritePacketBuffers([]*buf.Buffer{packet}, false)
}

func (t *tunnelCarrierLx) cut() { t.httpClient.ResetConnections() }

type udpCarrierLx struct {
	net.Conn
	onSilence func()
	silence   *time.Timer // from the first datagram sent
}

func (u *udpCarrierLx) send(packet *buf.Buffer) {
	if u.silence == nil {
		u.silence = time.AfterFunc(udpAnswerWaitLx, u.onSilence)
	}
	_, _ = u.Write(packet.Bytes()) // lost, as on any path
	packet.Release()
}

func (u *udpCarrierLx) cut() { u.Conn.Close() }

func (u *udpCarrierLx) Close() error {
	if u.silence != nil {
		u.silence.Stop()
	}
	return u.Conn.Close()
}

// readUDP reads the UDP of the helper until the conn closes it. onBreak is for an
// end that is not ours.
func (c *movableConnLx) readUDP(line net.Conn, onBreak func(err error)) {
	buffer := make([]byte, movableBufferLx)
	var refusals int
	for {
		n, err := line.Read(buffer)
		if err != nil {
			if errors.Is(err, syscall.ECONNREFUSED) {
				refusals++
				if refusals < udpRefusalsLx {
					continue // an ICMP answer to one datagram
				}
			}
			if !isClosedLx(c.released) {
				onBreak(err)
			}
			return
		}
		refusals = 0
		c.receiveCarried(buffer[:n])
	}
}

// isForeignServer tells an error of the certificate: a server that is not WARP
// has answered.
func isForeignServer(err error) bool {
	return strings.Contains(err.Error(), foreignServerError)
}
