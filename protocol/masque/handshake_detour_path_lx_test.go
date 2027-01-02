//go:build with_quic

package masque

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 204 — O19, the UDP of the helper and the change to the temporary
// tunnel, on the stand of handshake_detour_lx_test.go.

// helperUDP is the UDP side of a helper: every dial is a socket of its own, which
// the server knows as an exit.
type helperUDP struct {
	server *detourServer
	silent atomic.Bool // loses all that goes through it
	breaks bool        // ends at the first datagram
	refuse int64       // so many first reads are refused, all of them when negative
	err    error       // of every dial
	hangs  bool        // no dial ends by itself
	to     *detourServer
	dials  atomic.Int64

	access sync.Mutex
	conns  []net.Conn
}

func (h *helperUDP) dial(ctx context.Context, _ string, destination M.Socksaddr) (net.Conn, error) {
	h.dials.Add(1)
	if h.hangs {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if h.err != nil {
		return nil, h.err
	}
	if h.to != nil {
		destination = h.to.address
	}
	conn, err := net.Dial(N.NetworkUDP, destination.String())
	if err != nil {
		return nil, err
	}
	h.server.access.Lock()
	h.server.exits[conn.LocalAddr().String()] = true
	h.server.access.Unlock()
	h.access.Lock()
	h.conns = append(h.conns, conn)
	h.access.Unlock()
	return &helperUDPConn{Conn: conn, helper: h, broken: make(chan struct{})}, nil
}

type helperUDPConn struct {
	net.Conn
	helper *helperUDP
	once   sync.Once
	broken chan struct{}
	reads  int64 // the reader's alone
}

func (c *helperUDPConn) Write(p []byte) (int, error) {
	if c.helper.breaks {
		c.once.Do(func() { close(c.broken) })
	}
	if c.helper.breaks || c.helper.silent.Load() {
		return len(p), nil
	}
	return c.Conn.Write(p)
}

func (c *helperUDPConn) Read(p []byte) (int, error) {
	if c.helper.breaks {
		<-c.broken
		return 0, io.EOF
	}
	if c.reads++; c.helper.refuse < 0 || c.reads <= c.helper.refuse {
		return 0, E.Cause(syscall.ECONNREFUSED, "read")
	}
	return c.Conn.Read(p)
}

// newPathStand is a stand whose helper names UDP. mode is auto when empty.
func newPathStand(t *testing.T, mode string, options detourOptions, udp *helperUDP) *detourStand {
	t.Helper()
	prepare := options.prepare
	options.mode = mode
	if mode == "" {
		options.mode = "auto"
	}
	options.prepare = func(stand *detourStand) {
		stand.udp = udp
		if prepare != nil {
			prepare(stand)
		}
	}
	return newDetourStand(t, options)
}

func (s *detourStand) requirePath(t *testing.T, udp string, tunnel string, moved bool) {
	t.Helper()
	status := s.endpoint.MASQUEStatus()
	require.Equal(t, []any{udp, tunnel, moved}, []any{status.HandshakeDetourUDP, status.HandshakeDetourTunnel, status.HandshakeDetourMoved}, "%s", s.journal.all())
}

// requireFailure is asked in the pause after the opening: the next one clears it.
func (s *detourStand) requireFailure(t *testing.T, failure string) {
	t.Helper()
	status := s.endpoint.MASQUEStatus()
	require.Equal(t, adapter.EndpointStateDown, status.State)
	require.Equal(t, failure, status.HandshakeDetourFailure, "%s", status.LastError)
}

func (s *detourStand) requireReleased(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool { return s.through.open.Load() == 0 }, 5*time.Second, time.Millisecond)
}

func (s *detourStand) advance(step time.Duration) {
	detour := s.endpoint.handshakeDetour
	detour.access.Lock()
	defer detour.access.Unlock()
	before := detour.now
	detour.now = func() time.Time { return before().Add(step) }
}

const (
	overUDPLine    = "INFO handshake detour helper: opening over UDP"
	overTunnelLine = "INFO handshake detour helper: opening through a temporary tunnel over HTTP/2: "
	udpFailedLine  = "INFO handshake detour helper: UDP does not work: "
	udpMovedLine   = "INFO handshake detour helper: the move to the direct line got no answer after the opening over UDP; reopening through the temporary tunnel, remembered for 1h unless the move fails there too"

	detourMoveBothError = "move to the direct line: over UDP: no answer; temporary tunnel: no answer; UDP to the server may be blocked"
)

// openLineAfterUDP waits until so many moves from the UDP path have ended without an
// answer and opens the direct line for the temporary tunnel that follows.
func (s *detourStand) openLineAfterUDP(t *testing.T, count int) {
	t.Helper()
	require.Eventually(t, func() bool { return s.journal.count(udpMovedLine) == count }, 15*time.Second, time.Millisecond, "%s", s.journal.all())
	s.direct.blocked.Store(false)
}

// Scenarios 28, 31: the connection is opened from the address of the helper and
// moves, no temporary tunnel is opened.
func TestHandshakeDetourUDP(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"auto", "h3"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			udp := new(helperUDP)
			stand := newPathStand(t, mode, detourOptions{probe: true}, udp)
			for conns := 1; conns <= 2; conns++ {
				stand.waitConns(t, conns)
				stand.requireUp(t)
				_, wide := stand.direct.last()
				require.True(t, wide)
				stand.requirePath(t, "ok", "", true)
				stand.requireReleased(t)
				require.Equal(t, conns, stand.journal.count(overUDPLine))
				if conns == 1 {
					stand.endpoint.InterfaceUpdated(t.Context())
				}
			}
			require.Equal(t, int64(2), udp.dials.Load())
			require.Zero(t, stand.helper.dials.Load())
			require.Zero(t, stand.server.accepts.Load())
			require.Zero(t, stand.journal.count(overTunnelLine))
			require.Zero(t, stand.journal.count("ERROR connection closed"))
			stand.requireRehearsals(t, 2, 0, 0)
		})
	}
}

// A few refused reads are answers to single datagrams.
func TestHandshakeDetourUDPRefusedOnce(t *testing.T) {
	t.Parallel()
	stand := newPathStand(t, "", detourOptions{probe: true}, &helperUDP{refuse: udpRefusalsLx - 1})
	stand.requireUp(t)
	stand.requirePath(t, "ok", "", true)
	require.Zero(t, stand.helper.dials.Load())
}

// O19: a move from the UDP path that gets no answer is the path that did not work.
// The temporary tunnel follows at once, in the same mode of O17, and it is
// remembered for an hour or until the network changes. The status names every step.
func TestHandshakeDetourUDPMoveFails(t *testing.T) {
	t.Parallel()
	udp := new(helperUDP)
	stand := newPathStand(t, "", detourOptions{probe: true, prepare: blockedLine}, udp)
	stand.openLineAfterUDP(t, 1)
	require.InDelta(t, moveTimeLx.Seconds(), time.Since(stand.begun).Seconds(), 1.5)
	require.Empty(t, stand.endpoint.MASQUEStatus().LastError)
	stand.waitConns(t, 2)
	stand.requireUp(t)
	stand.requirePath(t, "failed", "ok", true)
	stand.requireReleased(t)
	status := stand.endpoint.MASQUEStatus()
	require.Empty(t, status.LastError)
	require.Empty(t, status.HandshakeDetourFailure)
	require.Empty(t, status.HandshakeDetourStage)
	require.True(t, stand.endpoint.handshakeDetour.remembersNoUDP())
	require.Equal(t, int64(1), udp.dials.Load())
	require.Equal(t, int64(1), stand.helper.dials.Load())
	require.Equal(t, 1, stand.journal.count(overTunnelLine+"UDP through the helper has failed within the last hour"))
	require.Zero(t, stand.journal.count("ERROR connection closed"))
	stand.requireRehearsals(t, 2, 0, 0)
	require.Equal(t, []string{"udp udp", "direct moving", "tcp tunnel", "direct moving"}, stand.stageLog())

	stand.breakConn(t) // within the hour: the temporary tunnel at once
	stand.waitConns(t, 3)
	stand.requireUp(t)
	stand.requirePath(t, "", "ok", true)
	require.Equal(t, int64(1), udp.dials.Load())
	stand.advance(udpMemoryLx)
	stand.breakConn(t)
	stand.waitConns(t, 4)
	stand.requireUp(t)
	stand.requirePath(t, "ok", "", true)
	require.Equal(t, int64(2), udp.dials.Load())
	require.Equal(t, 1, stand.journal.count("DEBUG "+udpMemoryOverLx))

	stand.direct.blocked.Store(true)
	stand.breakConn(t)
	stand.openLineAfterUDP(t, 2)
	stand.waitConns(t, 6)
	stand.requireUp(t)
	require.True(t, stand.endpoint.handshakeDetour.remembersNoUDP())
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.waitConns(t, 7)
	stand.requireUp(t)
	stand.requirePath(t, "ok", "", true)
	require.Equal(t, int64(4), udp.dials.Load())
	require.Equal(t, 1, stand.journal.count("DEBUG "+udpMemoryChangedLx))
}

// O19, F8: no answer to the move on both paths is the direct line. The error names
// both, the memory ends, and the attempt after the pause begins with UDP again.
func TestHandshakeDetourUDPMoveFailsBoth(t *testing.T) {
	t.Parallel()
	udp := new(helperUDP)
	stand := newPathStand(t, "", detourOptions{probe: true, prepare: blockedLine}, udp)
	require.Equal(t, detourMoveBothError, stand.requireFailed(t))
	stand.requirePath(t, "failed", "ok", false)
	stand.requireFailure(t, "direct_line")
	require.Empty(t, stand.endpoint.MASQUEStatus().HandshakeDetourStage)
	require.False(t, stand.endpoint.handshakeDetour.remembersNoUDP())
	require.Equal(t, 1, stand.journal.count(udpMovedLine))
	require.Equal(t, 1, stand.journal.count("DEBUG "+udpMemoryMovedLx))
	require.Equal(t, int64(1), udp.dials.Load())
	require.Equal(t, int64(1), stand.helper.dials.Load())
	stand.direct.blocked.Store(false)
	stand.requireUp(t)
	stand.requirePath(t, "ok", "", true)
	require.Equal(t, int64(2), udp.dials.Load())
	require.Equal(t, int64(1), stand.helper.dials.Load())
}

// C9: with h3 a move that gets no answer is F3 at once, and nothing is remembered.
func TestHandshakeDetourUDPMoveFailsAlone(t *testing.T) {
	t.Parallel()
	udp := new(helperUDP)
	stand := newPathStand(t, "h3", detourOptions{probe: true, prepare: blockedLine}, udp)
	require.Equal(t, detourMoveError, stand.requireFailed(t))
	require.InDelta(t, moveTimeLx.Seconds(), time.Since(stand.begun).Seconds(), 1.5)
	stand.requirePath(t, "ok", "", false)
	stand.requireFailure(t, "direct_line")
	require.False(t, stand.endpoint.handshakeDetour.remembersNoUDP())
	require.Zero(t, stand.journal.count(udpMovedLine))
	stand.direct.blocked.Store(false)
	stand.requireUp(t)
	stand.requirePath(t, "ok", "", true)
	require.Equal(t, int64(2), udp.dials.Load())
	require.Zero(t, stand.helper.dials.Load())
}

// F8: the temporary tunnel that does not open after such a move names it, and the
// memory ends as after any UDP path that did not work.
func TestHandshakeDetourUDPMoveFailsHelperDown(t *testing.T) {
	t.Parallel()
	stand := newPathStand(t, "", detourOptions{probe: true, prepare: func(stand *detourStand) {
		blockedLine(stand)
		stand.helper.stop()
	}}, new(helperUDP))
	message := stand.requireFailed(t)
	require.True(t, strings.HasPrefix(message, "handshake detour helper: over UDP: move to the direct line: no answer; temporary tunnel: "), message)
	stand.requirePath(t, "failed", "failed", false)
	stand.requireFailure(t, "helper")
	require.False(t, stand.endpoint.handshakeDetour.remembersNoUDP())
	require.Equal(t, 1, stand.journal.count("DEBUG "+udpMemoryDroppedLx))
}

// S7: while the tunnel is coming up the status tells of the opening that runs, not
// of the one before it; an opening on the old connection leaves what was there.
func TestHandshakeDetourStatusOfOpening(t *testing.T) {
	t.Parallel()
	detour := &handshakeDetourLx{helper: detourHelperTag}
	past := detourPathLx{udp: adapter.HandshakeDetourOK, moved: true}
	detour.path = past
	fields := func(state string) []any {
		status := detour.status(adapter.MASQUEStatus{State: state})
		return []any{status.HandshakeDetourStage, status.HandshakeDetourUDP, status.HandshakeDetourTunnel, status.HandshakeDetourMoved, status.HandshakeDetourFailure}
	}
	require.Equal(t, []any{"", "ok", "", true, ""}, fields(adapter.EndpointStateDown))
	require.Equal(t, []any{"", "ok", "", true, ""}, fields(adapter.EndpointStateAsleep))
	require.Equal(t, []any{"", "", "", false, ""}, fields(adapter.EndpointStateConnecting))

	opening := new(detourOpeningLx)
	before := detour.beginPath(opening)
	require.Equal(t, []any{"", "", "", false, ""}, fields(adapter.EndpointStateConnecting))
	detour.setStage(new(detourOpeningLx), adapter.HandshakeDetourStageMoving) // of an opening that is over
	detour.setStage(opening, adapter.HandshakeDetourStageTunnel)
	detour.notePath(func(path *detourPathLx) { path.tunnel = adapter.HandshakeDetourOpen })
	require.Equal(t, []any{"tunnel", "", "open", false, ""}, fields(adapter.EndpointStateConnecting))
	opening.dialed = true
	detour.endPath(opening, before)
	require.Equal(t, []any{"", "", "open", false, ""}, fields(adapter.EndpointStateDown))

	opening = &detourOpeningLx{udpCause: errUDPMoveLx}
	before = detour.beginPath(opening)
	require.Equal(t, []any{"", "failed", "", false, ""}, fields(adapter.EndpointStateConnecting))
	detour.endPath(opening, before) // no new connection
	require.Equal(t, []any{"", "", "open", false, ""}, fields(adapter.EndpointStateUp))
}

// Scenario 30, the memory: two seconds of silence, then the temporary tunnel at
// once. It holds for an hour or until the network changes.
func TestHandshakeDetourUDPSilent(t *testing.T) {
	t.Parallel()
	udp := new(helperUDP)
	udp.silent.Store(true)
	stand := newPathStand(t, "", detourOptions{probe: true}, udp)
	requireTunnel := func(conns int, udpDials int64, status string) {
		t.Helper()
		stand.waitConns(t, conns)
		stand.requireUp(t)
		stand.requirePath(t, status, "ok", true)
		stand.requireReleased(t)
		require.Equal(t, udpDials, udp.dials.Load())
	}
	requireTunnel(1, 1, "failed")
	took := stand.endpoint.MASQUEStatus().ConnectedSince.Sub(stand.begun)
	require.GreaterOrEqual(t, took, udpAnswerWaitLx)
	require.Less(t, took, udpAnswerWaitLx+3*time.Second)
	require.Equal(t, 1, stand.journal.count(udpFailedLine+"no answer in 2s; reopening through the temporary tunnel, remembered for 1h if it opens"))
	require.Empty(t, stand.endpoint.MASQUEStatus().LastError)
	require.Zero(t, stand.journal.count("ERROR connection closed"))

	stand.breakConn(t)
	requireTunnel(2, 1, "")
	require.Equal(t, 2, stand.journal.count(overTunnelLine+"UDP through the helper has failed within the last hour"))
	_, conn, _ := stand.server.lastConn()
	stand.endpoint.client.Suspend() // sleep does not end the memory
	require.Eventually(t, func() bool { return conn.Context().Err() != nil }, 5*time.Second, time.Millisecond)
	stand.endpoint.client.Resume()
	requireTunnel(3, 1, "")
	stand.advance(udpMemoryLx - time.Minute)
	stand.breakConn(t)
	requireTunnel(4, 1, "")
	stand.advance(time.Minute)
	stand.breakConn(t)
	requireTunnel(5, 2, "failed")
	require.Equal(t, 1, stand.journal.count("DEBUG "+udpMemoryOverLx))

	udp.silent.Store(false)
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.waitConns(t, 6)
	stand.requireUp(t)
	stand.requirePath(t, "ok", "", true)
	require.Equal(t, 1, stand.journal.count("DEBUG "+udpMemoryChangedLx))
}

// The other ends of the UDP path that lead to the temporary tunnel.
func TestHandshakeDetourUDPFails(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		udp    func(t *testing.T) *helperUDP
		answer func(http.ResponseWriter, *quic.Conn) // to the first connection
		cause  string
	}{
		"the dial":     {udp: func(*testing.T) *helperUDP { return &helperUDP{err: E.New("no associate")} }, cause: "no associate"},
		"a break":      {udp: func(*testing.T) *helperUDP { return &helperUDP{breaks: true} }, cause: "UDP through the helper broke: EOF"},
		"refused":      {udp: func(*testing.T) *helperUDP { return &helperUDP{refuse: -1} }, cause: "UDP through the helper broke: read: connection refused"},
		"not WARP":     {udp: func(t *testing.T) *helperUDP { return &helperUDP{to: startDetourServer(t, false)} }, cause: "the server that answered is not WARP: "},
		"another code": {udp: func(*testing.T) *helperUDP { return new(helperUDP) }, answer: answerForbidden, cause: "unexpected status: 403 Forbidden"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stand := newPathStand(t, "", detourOptions{probe: true, prepare: func(stand *detourStand) {
				if test.answer != nil {
					answer := func(writer http.ResponseWriter, conn *quic.Conn) {
						stand.server.answer.Store(nil)
						test.answer(writer, conn)
					}
					stand.server.answer.Store(&answer)
				}
			}}, test.udp(t))
			stand.requireUp(t)
			stand.requirePath(t, "failed", "ok", true)
			stand.requireReleased(t)
			require.Equal(t, int64(1), stand.udp.dials.Load())
			if name == "refused" {
				require.Less(t, stand.endpoint.MASQUEStatus().ConnectedSince.Sub(stand.begun), udpAnswerWaitLx, "the silence is not waited for")
			}
			require.Equal(t, 1, stand.journal.count(udpFailedLine+test.cause), "%s", stand.journal.all())
			require.Empty(t, stand.endpoint.MASQUEStatus().LastError)
			require.Empty(t, stand.endpoint.MASQUEStatus().HandshakeDetourFailure)
			require.Zero(t, stand.journal.count("ERROR connection closed"))
		})
	}
}

// Scenarios 29 and 35: the temporary tunnel at once, no UDP.
func TestHandshakeDetourNoUDP(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		mode   string
		udp    *helperUDP
		reason string
	}{
		"the helper names no UDP": {"auto", nil, "the helper carries no UDP"},
		"h2":                      {"h2", new(helperUDP), "handshake.mode is h2"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stand := newPathStand(t, test.mode, detourOptions{probe: true}, test.udp)
			stand.requireUp(t)
			stand.requirePath(t, "", "ok", true)
			require.Equal(t, 1, stand.journal.count(overTunnelLine+test.reason))
			require.Zero(t, stand.journal.count(overUDPLine))
			if test.udp != nil {
				require.Zero(t, test.udp.dials.Load())
			}
		})
	}
}

// Scenario 36 and C9: with h3 nothing leads to the temporary tunnel, and nothing
// is remembered.
func TestHandshakeDetourUDPAlone(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		udp    *helperUDP
		want   string
		status string
	}{
		"silence":                 {func() *helperUDP { udp := new(helperUDP); udp.silent.Store(true); return udp }(), "over UDP: no answer in 2s", "failed"},
		"the dial":                {&helperUDP{err: E.New("no associate")}, "over UDP: no associate", "failed"},
		"the dial hangs":          {&helperUDP{hangs: true}, "over UDP: UDP did not open in 5s", "failed"},
		"the helper names no UDP": {nil, "the helper carries no UDP", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stand := newPathStand(t, "h3", detourOptions{}, test.udp)
			require.Equal(t, "handshake detour helper: "+test.want, stand.requireFailed(t))
			stand.requirePath(t, test.status, "", false)
			stand.requireFailure(t, "no_udp")
			require.Eventually(t, func() bool { return stand.journal.count("ERROR connection closed: ") == 2 }, 20*time.Second, time.Millisecond)
			if test.udp != nil {
				require.GreaterOrEqual(t, test.udp.dials.Load(), int64(2), "the next attempt is over UDP too")
			}
			require.Zero(t, stand.helper.dials.Load())
			require.Zero(t, stand.direct.count())
			require.Zero(t, stand.journal.count(udpFailedLine))
			require.False(t, stand.endpoint.handshakeDetour.remembersNoUDP())
		})
	}
}

// A helper that takes the dial and says nothing has five seconds.
func TestHandshakeDetourUDPDialHangs(t *testing.T) {
	t.Parallel()
	stand := newPathStand(t, "", detourOptions{probe: true}, &helperUDP{hangs: true})
	require.Eventually(t, func() bool { return stand.journal.count(udpFailedLine+"UDP did not open in 5s") == 1 }, 20*time.Second, time.Millisecond, "%s", stand.journal.all())
	require.InDelta(t, udpDialTimeLx.Seconds(), time.Since(stand.begun).Seconds(), 2)
	stand.requireUp(t)
	stand.requirePath(t, "failed", "ok", true)
}

// Scenario 39: a helper that is down says nothing of its UDP. The attempt after the
// pause begins with UDP again, and works once the helper is up.
func TestHandshakeDetourUDPHelperDown(t *testing.T) {
	t.Parallel()
	udp := new(helperUDP)
	udp.silent.Store(true)
	stand := newPathStand(t, "", detourOptions{probe: true, prepare: func(stand *detourStand) { stand.helper.stop() }}, udp)
	stand.requireFailed(t)
	stand.requireFailure(t, "helper")
	require.False(t, stand.endpoint.handshakeDetour.remembersNoUDP())
	require.Equal(t, 1, stand.journal.count("DEBUG "+udpMemoryDroppedLx))
	udp.silent.Store(false)
	stand.requireUp(t)
	stand.requirePath(t, "ok", "", true)
	require.Equal(t, int64(2), udp.dials.Load())
}

// The temporary tunnel has opened, so the helper is up: whatever fails after that,
// the memory stays.
func TestHandshakeDetourUDPMemoryStays(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		prepare func(stand *detourStand)
		failure string
	}{
		"F2": {func(stand *detourStand) { stand.server.dropCarried.Store(true) }, "server_no_http3"},
		"F3": {blockedLine, "direct_line"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			udp := new(helperUDP)
			udp.silent.Store(true)
			stand := newPathStand(t, "", detourOptions{probe: true, prepare: test.prepare}, udp)
			stand.requireFailed(t)
			stand.requireFailure(t, test.failure)
			require.True(t, stand.endpoint.handshakeDetour.remembersNoUDP())
			require.Zero(t, stand.journal.count(udpMemoryDroppedLx))
			require.Equal(t, int64(1), udp.dials.Load())
		})
	}
}

// Only the first temporary tunnel after the UDP path may end the memory: a later
// failure says nothing new. A cut opening leaves the question to the next one.
func TestLearnHelper(t *testing.T) {
	t.Parallel()
	detour := &handshakeDetourLx{logger: &detourJournal{}, now: time.Now}
	down := detour.carrierError(E.New("connection refused"))
	through := func() *detourOpeningLx {
		return &detourOpeningLx{triesTunnel: true, cuts: detour.rehearsalCuts()}
	}
	for name, test := range map[string]struct {
		before func()
		isLast bool
	}{
		"at once": {before: func() {}},
		"after a cut one": {before: func() {
			opening := through()
			detour.paused()()
			detour.learnHelper(t.Context(), opening, down)
		}},
		"after one that opened":    {before: func() { detour.learnHelper(t.Context(), through(), nil) }, isLast: true},
		"after the early sign":     {before: func() { detour.learnHelper(t.Context(), through(), carrierClosedLx{down}) }, isLast: true},
		"after one without answer": {before: func() { detour.learnHelper(t.Context(), through(), E.New("F2")) }, isLast: true},
	} {
		detour.noUDPUntil, detour.noUDPDoubted = time.Now().Add(time.Hour), true
		test.before()
		require.True(t, detour.remembersNoUDP(), name)
		detour.learnHelper(t.Context(), through(), down)
		require.Equal(t, test.isLast, detour.remembersNoUDP(), name)
	}
}

// O16 on both ways: three openings without a verified address are F3. The server had
// replied, so nothing goes over to the temporary tunnel and nothing is remembered.
func TestHandshakeDetourUDPUnverified(t *testing.T) {
	t.Parallel()
	for name, isSilent := range map[string]bool{"over UDP": false, "through the temporary tunnel": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			udp := new(helperUDP)
			udp.silent.Store(isSilent)
			stand := newPathStand(t, "", detourOptions{probe: true, limited: &limitedConn{deaf: 3}}, udp)
			message := stand.requireFailed(t)
			require.True(t, strings.HasPrefix(message, unverifiedFailLx), message)
			stand.requireFailure(t, "direct_line")
			require.Equal(t, 3, stand.server.connCount())
			require.Equal(t, 2, stand.journal.count("INFO "+unverifiedReopenLx))
			require.Equal(t, isSilent, stand.endpoint.handshakeDetour.remembersNoUDP())
			if isSilent {
				stand.requirePath(t, "failed", "ok", true)
				require.Equal(t, int64(1), udp.dials.Load())
				require.Equal(t, int64(3), stand.helper.dials.Load())
			} else {
				stand.requirePath(t, "ok", "", true)
				require.Equal(t, int64(3), udp.dials.Load())
				require.Zero(t, stand.helper.dials.Load())
			}
			stand.requireUp(t)
		})
	}
}

// F5: with a helper that is down every attempt is two openings, the second one at
// once, and the pauses between the attempts grow all the same.
func TestHandshakeDetourUDPPauses(t *testing.T) {
	t.Parallel()
	stand := newPathStand(t, "", detourOptions{prepare: func(stand *detourStand) { stand.helper.stop() }}, &helperUDP{err: E.New("no associate")})
	stand.requireFailed(t)
	require.Less(t, time.Since(stand.begun), 900*time.Millisecond, "no pause before the temporary tunnel")
	require.Eventually(t, func() bool { return stand.journal.count(overUDPLine) == 4 }, 20*time.Second, time.Millisecond, "%s", stand.journal.all())
	require.GreaterOrEqual(t, time.Since(stand.begun), 6900*time.Millisecond, "1, 2 and 4 s")
}

// A sleep of the device ends the memory of the turns (O17), not the one of the UDP of
// the helper.
func TestHandshakeDetourUDPMemorySleep(t *testing.T) {
	t.Parallel()
	udp := new(helperUDP)
	udp.silent.Store(true)
	stand := newPathStand(t, "", detourOptions{probe: true}, udp)
	stand.requireUp(t)
	cuts := stand.endpoint.handshakeDetour.rehearsalCuts()
	stand.slept.Store(int64(time.Minute))
	stand.breakConn(t)
	stand.waitConns(t, 2)
	stand.requireUp(t)
	require.Equal(t, cuts+1, stand.endpoint.handshakeDetour.rehearsalCuts())
	stand.requirePath(t, "", "ok", true)
	require.Equal(t, int64(1), udp.dials.Load())
}

// Scenario 33: a server that closes the temporary tunnel has nothing to close here.
func TestHandshakeDetourUDPZeroTrust(t *testing.T) {
	t.Parallel()
	stand := newPathStand(t, "", detourOptions{probe: true, prepare: closingServer}, new(helperUDP))
	stand.requireUp(t)
	stand.endpoint.handshakeDetour.access.Lock()
	stand.endpoint.handshakeDetour.early = true // the memory of O18 is not read
	stand.endpoint.handshakeDetour.access.Unlock()
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.waitConns(t, 2)
	stand.requireUp(t)
	_, wide := stand.direct.last()
	require.True(t, wide)
	stand.requirePath(t, "ok", "", true)
	require.Zero(t, stand.helper.dials.Load())
	require.Zero(t, stand.journal.count(earlyOrderLx))
	require.True(t, stand.endpoint.handshakeDetour.isEarly(), "nor changed")
}

// A registration WARP has refused and an opening that is cut say nothing of the
// path.
func TestHandshakeDetourUDPNotCounted(t *testing.T) {
	t.Parallel()
	t.Run("refused", func(t *testing.T) {
		t.Parallel()
		stand := newPathStand(t, "", detourOptions{warp: true, prepare: func(stand *detourStand) {
			answer := answerStale
			stand.server.answer.Store(&answer)
		}}, new(helperUDP))
		message := stand.requireFailed(t)
		require.True(t, strings.HasPrefix(message, "handshake through helper: "+warpRefusalTextLx), message)
		require.False(t, stand.endpoint.handshakeDetour.remembersNoUDP())
		require.Zero(t, stand.helper.dials.Load())
		stand.requirePath(t, "failed", "", false)
		stand.requireFailure(t, "handshake")
	})
	t.Run("cut", func(t *testing.T) {
		t.Parallel()
		udp := new(helperUDP)
		udp.silent.Store(true)
		stand := newPathStand(t, "", detourOptions{probe: true}, udp)
		require.Eventually(t, func() bool { return udp.dials.Load() == 1 }, 5*time.Second, time.Millisecond)
		udp.silent.Store(false)
		stand.endpoint.client.Suspend()
		stand.endpoint.client.Resume()
		stand.requireUp(t)
		stand.requirePath(t, "ok", "", true)
		require.Zero(t, stand.helper.dials.Load())
		require.Zero(t, stand.journal.count(udpFailedLine))
	})
}

// F8, F9, F10: the texts, and the fields of the status with them.
func TestHandshakeDetourPathErrors(t *testing.T) {
	t.Parallel()
	_, otherKey := detourCertificate(t)
	otherTLS := `"certificate_public_key_sha256": "` + otherKey + `"`
	hang := func(writer http.ResponseWriter, conn *quic.Conn) { <-conn.Context().Done() }
	foreignInside := func(stand *detourStand) {
		certificate, _ := detourCertificate(t)
		stand.server.foreign.Store(&certificate)
	}
	silentInside := func(stand *detourStand) { stand.server.dropCarried.Store(true) }
	for name, test := range map[string]struct {
		mode    string
		err     error // of the UDP of the helper
		options detourOptions
		prefix  string
		suffix  string
		without string
		tunnel  string
		failure string
	}{
		"F8": {
			err: E.New("no associate"), options: detourOptions{prepare: func(stand *detourStand) { stand.helper.stop() }},
			prefix: "handshake detour helper: over UDP: no associate; temporary tunnel: ", suffix: "connection refused", tunnel: "failed", failure: "helper",
		},
		"F8 with F9": {
			err: E.New("no associate"), options: detourOptions{tls: otherTLS},
			prefix: "handshake detour helper: over UDP: no associate; temporary tunnel: the server that answered is not WARP, 6 tries: ", suffix: noHTTP2HintLx, tunnel: "failed", failure: "server_no_http2",
		},
		"F9": {
			mode: "h2", options: detourOptions{tls: otherTLS},
			prefix: "handshake detour helper: the server that answered is not WARP, 6 tries: ", suffix: noHTTP2HintLx, tunnel: "failed", failure: "server_no_http2",
		},
		"F10": {
			mode: "h2", options: detourOptions{prepare: silentInside},
			prefix: "handshake through helper: ", suffix: noHTTP3HintLx, tunnel: "open", failure: "server_no_http3",
		},
		"F10, another server": {
			mode: "h2", options: detourOptions{prepare: foreignInside},
			prefix: "handshake through helper: the server that answered is not WARP: CRYPTO_ERROR ", suffix: noHTTP3HintLx, tunnel: "open", failure: "server_no_http3",
		},
		"F8 with F10, another server": {
			err: E.New("no associate"), options: detourOptions{prepare: foreignInside},
			prefix: "handshake detour helper: over UDP: no associate; temporary tunnel: the server that answered is not WARP: CRYPTO_ERROR ", suffix: noHTTP3HintLx, tunnel: "open", failure: "server_no_http3",
		},
		"F8 with F10": {
			err: E.New("no associate"), options: detourOptions{prepare: silentInside},
			prefix: "handshake detour helper: over UDP: no associate; temporary tunnel: ", suffix: noHTTP3HintLx, tunnel: "open", failure: "server_no_http3",
		},
		"the server has answered": {
			mode: "h2", options: detourOptions{prepare: func(stand *detourStand) { stand.server.answer.Store(&hang) }},
			prefix: "handshake through helper: ", without: noHTTP3HintLx, tunnel: "open", failure: "handshake",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stand := newPathStand(t, test.mode, test.options, &helperUDP{err: test.err})
			message := stand.requireFailed(t)
			require.True(t, strings.HasPrefix(message, test.prefix) && strings.HasSuffix(message, test.suffix), message)
			if test.without != "" {
				require.NotContains(t, message, test.without)
			}
			udp := ""
			if test.err != nil {
				udp = "failed"
			}
			stand.requirePath(t, udp, test.tunnel, false)
			stand.requireFailure(t, test.failure)
			require.Equal(t, adapter.EndpointStateDown, stand.endpoint.MASQUEStatus().State)
			require.Zero(t, stand.direct.count())
			if test.err == nil {
				return
			}
			require.Equal(t, test.tunnel == "open", stand.endpoint.handshakeDetour.remembersNoUDP())
			if test.tunnel == "failed" { // nothing is remembered, UDP goes first again
				require.Eventually(t, func() bool { return stand.journal.count(overUDPLine) == 2 }, 10*time.Second, time.Millisecond)
				return
			}
			// The attempt after the pause does not try UDP: the text is as before.
			require.Eventually(t, func() bool {
				last := stand.endpoint.MASQUEStatus().LastError
				return last != message && !strings.Contains(last, "over UDP")
			}, 40*time.Second, time.Millisecond, "%s", stand.journal.all())
		})
	}
}

// The cause of the UDP path is for the opening that follows at once: not for one
// after a pause or a network change.
func TestHandshakeDetourUDPCauseCut(t *testing.T) {
	t.Parallel()
	detour := new(handshakeDetourLx)
	failed := E.New("no answer")
	for _, cut := range []bool{false, true} {
		detour.keepUDPCause(&detourOpeningLx{cuts: detour.rehearsalCuts(), udpCause: failed})
		want := failed
		if cut {
			detour.paused()()
			want = nil
		}
		for range 2 {
			next := &detourOpeningLx{cuts: detour.rehearsalCuts()}
			detour.takeUDPCause(next)
			require.Equal(t, want, next.udpCause)
			want = nil
		}
	}
}
