//go:build with_quic

package masque

import (
	"context"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxdatagram"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	F "github.com/sagernet/sing/common/format"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 204 — openings cut in the middle and what the temporary tunnel
// leaves behind, on the stand of handshake_detour_lx_test.go.

func silentHelper(stand *detourStand) { stand.helper.silent.Store(true) }
func blockedLine(stand *detourStand)  { stand.direct.blocked.Store(true) }

func (s *detourStand) waitMoving(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool { return s.direct.count() == 1 }, 5*time.Second, time.Millisecond)
}

// breakConn ends the connection in force, the next opening comes by F5.
func (s *detourStand) breakConn(t *testing.T) {
	t.Helper()
	_, conn, _ := s.server.lastConn()
	require.NoError(t, conn.CloseWithError(0x100, ""))
}

// O10: a pause while the connection moves ends the opening.
func TestHandshakeDetourSleepWhileMoving(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: blockedLine})
	stand.waitMoving(t)
	_, conn, _ := stand.server.lastConn()
	stand.endpoint.client.Suspend()
	require.Eventually(t, func() bool { return stand.through.open.Load() == 0 && conn.Context().Err() != nil }, 2*time.Second, time.Millisecond)
	require.Equal(t, adapter.EndpointStateAsleep, stand.endpoint.MASQUEStatus().State)
	time.Sleep(time.Second)
	require.Equal(t, 1, stand.direct.count())
	stand.direct.blocked.Store(false)
	stand.endpoint.client.Resume()
	stand.requireUp(t)
	require.Zero(t, stand.journal.count(rehearsalTurned))
	require.NotContains(t, stand.journal.all(), "ERROR")
}

// F3: the end of the connection while it moves is seen before the time of the
// move is over.
func TestHandshakeDetourBreakWhileMoving(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: blockedLine})
	stand.waitMoving(t)
	stand.breakConn(t)
	message := stand.requireFailed(t)
	require.True(t, strings.HasPrefix(message, "move to the direct line: "), message)
	require.Contains(t, message, "H3_NO_ERROR")
	require.Less(t, time.Since(stand.begun), 3*time.Second)
}

// O8, W2: the direct line stays deaf for more than a second and then works: the
// port has not changed. A large datagram the carrier brings meanwhile is not one
// of the direct line.
func TestHandshakeDetourLateMove(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: blockedLine})
	stand.waitMoving(t)
	opener, _, _ := stand.server.lastConn()
	stand.server.sendLarge(opener, 1452)
	time.Sleep(2 * time.Second)
	require.Zero(t, stand.journal.count("large datagram on the direct line"))
	require.False(t, stand.endpoint.handshakeDetour.wide.Load())
	stand.direct.blocked.Store(false)
	stand.requireUp(t)
	require.Equal(t, 1, stand.direct.count())
	_, wide := stand.direct.last()
	require.True(t, wide)
}

// The sign belongs to the connection in force: the one before it closes its
// socket late and changes nothing.
func TestHandshakeDetourWidthInForce(t *testing.T) {
	t.Parallel()
	detour := &handshakeDetourLx{logger: log.NewNOPFactory().Logger()}
	old, next := &movableConnLx{wide: true}, &movableConnLx{wide: true}
	detour.begin(old)
	detour.directLarge(old, 1452)
	require.True(t, detour.wide.Load())
	detour.begin(next)
	require.False(t, detour.wide.Load())
	detour.directLarge(old, 1452)
	require.False(t, detour.wide.Load())
	detour.directLarge(next, 1333)
	detour.ended(old)
	require.True(t, detour.wide.Load())
	detour.ended(next)
	require.False(t, detour.wide.Load())
}

// Closing the endpoint ends an opening at once, whatever its stage.
func TestHandshakeDetourClose(t *testing.T) {
	t.Parallel()
	for _, moving := range []bool{false, true} {
		t.Run(F.ToString("moving ", moving), func(t *testing.T) {
			t.Parallel()
			prepare := silentHelper
			if moving {
				prepare = blockedLine
			}
			stand := newDetourStand(t, detourOptions{probe: true, prepare: prepare})
			if moving {
				stand.waitMoving(t)
			} else {
				require.Eventually(t, func() bool { return stand.helper.open() == 1 }, 5*time.Second, time.Millisecond)
			}
			begun := time.Now()
			stand.scope.Close()
			require.Less(t, time.Since(begun), time.Second)
			require.Empty(t, stand.endpoint.handshakeDetour.rehearsal.next)
			require.Eventually(t, func() bool { return stand.helper.open() == 0 && stand.through.open.Load() == 0 }, 2*time.Second, time.Millisecond)
			dials := stand.helper.dials.Load()
			time.Sleep(1500 * time.Millisecond)
			require.Equal(t, dials, stand.helper.dials.Load())
		})
	}
}

// The helper dies while the connection moves: the carrier has done its part.
func TestHandshakeDetourHelperDiesWhileMoving(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: blockedLine})
	stand.waitMoving(t)
	stand.helper.stop()
	time.Sleep(1200 * time.Millisecond) // the carrier has noticed
	stand.direct.blocked.Store(false)
	stand.requireUp(t)
	require.Equal(t, int64(1), stand.helper.dials.Load())
	require.NotContains(t, stand.journal.all(), "ERROR")
}

// The helper stops taking data once the connection is open: the temporary
// tunnel is cut a second after the move, though a write into it does not return.
func TestHandshakeDetourHelperStuck(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: func(stand *detourStand) {
		stand.direct.onDial = func(conn *movableConnLx) {
			stand.helper.stuck.Store(true)
			for full := 0; full < 100; { // until the writer of the carrier waits
				if len(conn.upward) < cap(conn.upward) {
					full = 0
					_, _ = conn.Write(make([]byte, 1200))
				} else {
					full++
					time.Sleep(time.Millisecond)
				}
			}
		}
	}})
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	require.NoError(t, stand.endpoint.client.WaitSessionLx(ctx, false))
	opened := time.Now()
	require.Equal(t, int64(1), stand.through.open.Load())
	require.Eventually(t, func() bool { return stand.through.open.Load() == 0 }, 5*time.Second, time.Millisecond)
	require.InDelta(t, 1, time.Since(opened).Seconds(), 0.7)
	stand.requireEcho(t)
}

// S5: a connection past its rotation takes no new tunnel, the next one is
// opened through the helper. Without a rotation the moved connection takes it.
func TestHandshakeDetourRotation(t *testing.T) {
	t.Parallel()
	for node, conns := range map[string]int{``: 1, `, "connection_rotation_interval": "1ms"`: 2} {
		t.Run(strconv.Itoa(conns), func(t *testing.T) {
			t.Parallel()
			stand := newDetourStand(t, detourOptions{probe: true, node: node})
			stand.requireUp(t)
			first := stand.endpoint.MASQUEStatus().ConnectedSince
			stand.requireEcho(t) // the rotation is due, the tunnel stays
			require.Equal(t, 1, stand.server.connCount())
			stand.server.endTunnel()
			require.Eventually(t, func() bool {
				status := stand.endpoint.MASQUEStatus()
				return status.State == adapter.EndpointStateUp && status.ConnectedSince.After(first)
			}, 10*time.Second, 5*time.Millisecond)
			stand.requireUp(t)
			require.Equal(t, conns, stand.server.connCount())
			require.Equal(t, int64(conns), stand.helper.dials.Load())
			require.Equal(t, conns, stand.direct.count())
		})
	}
}

// lx.sniff_guard neither shapes nor judges the sockets a connection moves to.
// Suspect, a path gets the decoy at once; clean, only after a socket closed soon
// has counted as a handshake that failed.
func TestHandshakeDetourSniffGuard(t *testing.T) {
	t.Parallel()
	for _, label := range []string{option.LXSniffGuardSuspect, option.LXSniffGuardClean} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			newGuard := func() *lxsniffguard.Guard {
				return lxsniffguard.New(lxsniffguard.Config{
					Policy: option.LXSniffGuardResolved{QUIC: option.LXSniffGuardSectionResolved{
						Method:      option.LXSniffGuardQUICDecoy,
						DetourTypes: map[string]string{option.LXSniffGuardDirect: label, option.LXSniffGuardWildcard: option.LXSniffGuardNever},
					}},
					Nodes:  map[string]lxsniffguard.NodeInfo{"warp": {Type: "masque-client", SNIMismatch: true}},
					Logger: log.NewNOPFactory().Logger(),
				})
			}
			// bind dials three sockets, each closed soon, and tells whether the
			// guard put its decoy on one of them.
			bind := func(dialer N.Dialer) (decoy bool) {
				peer, err := net.ListenPacket("udp4", "127.0.0.1:0")
				require.NoError(t, err)
				defer peer.Close()
				for range 3 {
					conn, err := dialer.DialContext(t.Context(), N.NetworkUDP, M.SocksaddrFromNet(peer.LocalAddr()))
					require.NoError(t, err)
					require.NoError(t, conn.Close())
				}
				require.NoError(t, peer.SetReadDeadline(time.Now().Add(200*time.Millisecond)))
				_, _, err = peer.ReadFrom(make([]byte, 100))
				return err == nil
			}
			stand := newDetourStand(t, detourOptions{guard: newGuard(), prepare: silentHelper})
			require.False(t, bind(stand.direct.Dialer))
			// The control: the dialer of an endpoint without the key.
			ctx := lxsniffguard.ContextWith(context.Background(), newGuard())
			require.True(t, bind(lxdatagram.Dialer(ctx, "warp", N.SystemDialer, stand.journal)))
		})
	}
}

// The probes of the packet size do not go through the carrier.
func TestMovableConnDropsProbes(t *testing.T) {
	t.Parallel()
	conn := newMovableConnLx(netip.MustParseAddrPort("192.0.2.1:443"), netip.MustParseAddrPort("172.16.0.2:20000"), 1331)
	defer conn.Close()
	for _, size := range []int{1200, 1332, 1331, 1391} {
		n, err := conn.Write(make([]byte, size))
		require.NoError(t, err)
		require.Equal(t, size, n)
	}
	require.Len(t, conn.upward, 2)
}

// The helper is a reference, so it is not put to sleep, and not a dependency,
// so the order of the start does not change (C5).
func TestHandshakeDetourReferences(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{prepare: silentHelper})
	references, servers := stand.endpoint.References()
	require.Equal(t, []string{detourHelperTag}, references)
	require.Empty(t, servers)
	require.Empty(t, stand.endpoint.Dependencies())
}
