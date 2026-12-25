//go:build with_quic

package masque

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/transport/masque"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 204 — the check of the direct line (O9), the opening for a narrow line
// (O13) and its memory (O14), on the stand of handshake_detour_lx_test.go.

func narrowLine(stand *detourStand) { stand.direct.narrow.Store(true) }

func silentLine(stand *detourStand) { stand.server.holdDirect.Store(true) }

// waitChecking waits until the move is proven and the line is not.
func (s *detourStand) waitChecking(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool { return s.journal.count("moved to the direct line") == 1 }, 5*time.Second, time.Millisecond)
	port, _ := s.direct.last()
	_, conn, _ := s.server.lastConn()
	require.Eventually(t, func() bool { return conn.RemoteAddr().String() == port }, 5*time.Second, time.Millisecond)
}

func (s *detourStand) waitConns(t *testing.T, count int) {
	t.Helper()
	require.Eventually(t, func() bool { return s.server.connCount() == count }, 10*time.Second, time.Millisecond, "%s", s.journal.all())
}

// O9: until the large datagram comes the tunnel is not open, then it has the full
// MSS from its first connection.
func TestHandshakeDetourLineCheck(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: silentLine})
	stand.waitChecking(t)
	time.Sleep(200 * time.Millisecond)
	status := stand.endpoint.MASQUEStatus()
	require.Equal(t, adapter.EndpointStateConnecting, status.State)
	require.Empty(t, status.Transport)
	require.Zero(t, stand.journal.count("tunnel established"))
	port, _ := stand.direct.last()
	stand.server.sendLarge(port, 1332)
	time.Sleep(50 * time.Millisecond)
	require.Zero(t, stand.journal.count("tunnel established"))
	stand.server.sendLarge(port, 1333)
	stand.requireUp(t)
	require.Equal(t, 1, stand.server.connCount())
	require.Zero(t, stand.journal.count(narrowLineLx))
}

// O9, O13, O14: a narrow line costs two openings once, then one, and two again
// after an hour. A network change ends the memory, sleep does not.
func TestHandshakeDetourNarrowLine(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: narrowLine})
	detour := stand.endpoint.handshakeDetour
	advance := func(step time.Duration) {
		detour.access.Lock()
		defer detour.access.Unlock()
		before := detour.now
		detour.now = func() time.Time { return before().Add(step) }
	}
	requireNarrow := func(conns int, reopened int) {
		t.Helper()
		stand.waitConns(t, conns)
		stand.requireUp(t)
		_, wide := stand.direct.last()
		require.False(t, wide)
		require.Equal(t, uint16(narrowMSSLx), stand.dial(t))
		require.Equal(t, conns, stand.direct.count())
		require.Equal(t, int64(conns), stand.helper.dials.Load())
		require.Equal(t, reopened, stand.journal.count("INFO "+narrowLineLx))
	}
	require.Eventually(t, func() bool { return stand.journal.count(narrowLineLx) == 1 }, 5*time.Second, time.Millisecond)
	require.Equal(t, adapter.EndpointStateConnecting, stand.endpoint.MASQUEStatus().State)
	require.Eventually(t, func() bool { return stand.helper.dials.Load() == 2 }, 700*time.Millisecond, time.Millisecond, "no pause of F5")
	requireNarrow(2, 1)
	stand.server.access.Lock()
	for _, opener := range stand.server.openers { // F4
		require.True(t, stand.server.exits[opener])
	}
	stand.server.access.Unlock()
	require.NotContains(t, stand.journal.all(), "ERROR")
	require.Empty(t, stand.endpoint.MASQUEStatus().LastError)
	require.Equal(t, 1, stand.journal.count("opening for a narrow line, no wait"))

	stand.breakConn(t)
	requireNarrow(3, 1)
	_, conn, _ := stand.server.lastConn()
	stand.endpoint.client.Suspend()
	require.Eventually(t, func() bool { return conn.Context().Err() != nil }, 5*time.Second, time.Millisecond)
	stand.endpoint.client.Resume()
	requireNarrow(4, 1)
	advance(narrowMemoryLx - time.Minute)
	stand.breakConn(t)
	requireNarrow(5, 1)
	require.Zero(t, stand.journal.count(narrowLineOverLx))
	advance(time.Minute)
	stand.breakConn(t)
	requireNarrow(7, 2)
	require.Equal(t, 1, stand.journal.count("DEBUG "+narrowLineOverLx))

	stand.direct.narrow.Store(false)
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.waitConns(t, 8)
	stand.requireUp(t)
	_, wide := stand.direct.last()
	require.True(t, wide)
	require.Equal(t, 1, stand.journal.count("DEBUG "+narrowLineChangedLx))
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.waitConns(t, 9)
	require.Equal(t, 1, stand.journal.count(narrowLineChangedLx), "nothing was remembered")
}

// F4: the opening after a check that failed has no way around the helper either.
func TestHandshakeDetourNarrowLineHelperDown(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: narrowLine})
	stand.waitChecking(t)
	stand.helper.stop()
	message := stand.requireFailed(t)
	require.True(t, strings.HasPrefix(message, "handshake detour helper: "), message)
	require.Equal(t, 1, stand.journal.count(narrowLineLx))
	time.Sleep(1500 * time.Millisecond) // the next attempt
	require.Equal(t, 1, stand.direct.count())
	require.Equal(t, 1, stand.server.connCount())
}

// O10: a check cut by a network change, a pause or the end of the connection says
// nothing about the line.
func TestHandshakeDetourLineCheckCut(t *testing.T) {
	t.Parallel()
	for name, cut := range map[string]func(t *testing.T, stand *detourStand){
		"network change": func(t *testing.T, stand *detourStand) { stand.endpoint.InterfaceUpdated(t.Context()) },
		"sleep": func(t *testing.T, stand *detourStand) {
			stand.endpoint.client.Suspend()
			require.Eventually(t, func() bool { return stand.through.open.Load() == 0 }, 5*time.Second, time.Millisecond)
			require.Equal(t, adapter.EndpointStateAsleep, stand.endpoint.MASQUEStatus().State)
			stand.endpoint.client.Resume()
		},
		"break": func(t *testing.T, stand *detourStand) {
			stand.breakConn(t)
			message := stand.requireFailed(t)
			require.True(t, strings.HasPrefix(message, "move to the direct line: "), message)
			require.Contains(t, message, "H3_NO_ERROR")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stand := newDetourStand(t, detourOptions{probe: true, prepare: silentLine})
			stand.waitChecking(t)
			time.Sleep(50 * time.Millisecond) // the server has decided not to send
			stand.server.holdDirect.Store(false)
			cut(t, stand)
			stand.waitConns(t, 2)
			stand.requireUp(t)
			_, wide := stand.direct.last()
			require.True(t, wide)
			require.Zero(t, stand.journal.count(narrowLineLx))
			if name != "break" {
				require.NotContains(t, stand.journal.all(), "ERROR")
			}
		})
	}
}

// O9: the deadline of the opening ends the check as its own second does. What was
// learned on a network that is gone is not remembered.
func TestLineCheckDeadline(t *testing.T) {
	t.Parallel()
	detour := &handshakeDetourLx{logger: log.NewNOPFactory().Logger(), now: time.Now}
	opening := &detourOpeningLx{conn: &movableConnLx{directProven: make(chan struct{})}}
	check := func() error {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
		defer cancel()
		return detour.checkLine(ctx, opening, nil, nil)
	}
	require.Equal(t, masque.ErrReopenLx, check())
	narrow, network := detour.remembered()
	require.True(t, narrow)
	require.Zero(t, network)
	detour.networkChanged()
	require.Equal(t, masque.ErrReopenLx, check())
	narrow, network = detour.remembered()
	require.False(t, narrow)
	require.Equal(t, 1, network)
}
