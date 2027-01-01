//go:build with_quic

package masque

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 204 — O18, the early order, on the stand of
// handshake_detour_lx_test.go.

func closingServer(stand *detourStand) { stand.server.closes = true }

// requireEarly checks an open tunnel: nothing but the handshake of its connection
// has gone inside the temporary tunnel.
func (s *detourStand) requireEarly(t *testing.T) {
	t.Helper()
	s.requireUp(t)
	opener, _, _ := s.server.lastConn()
	require.False(t, s.server.isInside(opener))
	require.True(t, s.endpoint.handshakeDetour.isEarly())
}

// The server closes the temporary tunnel: the second opening works, and the next
// ones begin in the early order.
func TestHandshakeDetourEarly(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: closingServer})
	stand.requireEarly(t)
	require.Equal(t, 2, stand.server.connCount())
	require.Equal(t, int64(2), stand.helper.dials.Load())
	stand.requireRehearsals(t, 1, 0, 0)
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.waitConns(t, 3)
	stand.requireEarly(t)
	require.Equal(t, 3, stand.server.connCount())
	stand.requireRehearsals(t, 2, 0, 0)
	require.Equal(t, 1, stand.journal.count(earlyOrderLx))
	require.Empty(t, stand.endpoint.MASQUEStatus().LastError)
	require.NotContains(t, stand.journal.all(), "ERROR")
	require.Equal(t, int64(1), stand.direct.open.Load())
}

// A server that leaves the temporary tunnel alone gets the usual order.
func TestHandshakeDetourUsualOrder(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true})
	for conns := 1; conns <= 2; conns++ {
		stand.waitConns(t, conns)
		stand.requireUp(t)
		opener, _, _ := stand.server.lastConn()
		require.True(t, stand.server.isInside(opener))
		_, wide := stand.direct.last()
		require.True(t, wide)
		stand.endpoint.InterfaceUpdated(t.Context())
	}
	require.False(t, stand.endpoint.handshakeDetour.isEarly())
	require.Zero(t, stand.journal.count(earlyOrderLx))
}

// A temporary tunnel that breaks before the handshake is over says nothing of the
// order.
func TestHandshakeDetourBreakBeforeHandshake(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{prepare: func(stand *detourStand) {
		closingServer(stand)
		stand.server.dropCarried.Store(true)
	}})
	require.Eventually(t, func() bool { return stand.journal.count("carrier open") == 1 }, 5*time.Second, time.Millisecond)
	stand.helper.breakAll()
	message := stand.requireFailed(t)
	require.True(t, strings.HasPrefix(message, "handshake detour helper: the temporary tunnel broke: "), message)
	require.False(t, stand.endpoint.handshakeDetour.isEarly())
	require.Zero(t, stand.journal.count(earlyOrderLx))
}

// An early opening that fails ends the memory: the next one goes in the usual
// order. A line that brings nothing gives the early order three openings first (O8).
func TestHandshakeDetourEarlyFails(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: func(stand *detourStand) {
		closingServer(stand)
		blockedLine(stand)
	}})
	require.Equal(t, detourMoveError, stand.requireFailed(t))
	require.False(t, stand.endpoint.handshakeDetour.isEarly())
	require.Equal(t, 1, stand.journal.count(earlyOrderOverLx))
	require.Equal(t, 2, stand.journal.count("INFO "+silentMoveLx))
	require.Equal(t, 3, stand.direct.count())
	stand.direct.blocked.Store(false)
	stand.requireEarly(t)
	require.Equal(t, 6, stand.server.connCount(), "%s", stand.journal.all())
	require.Equal(t, 2, stand.journal.count(earlyOrderLx))
	require.Equal(t, 1, stand.journal.count("ERROR"))
	stand.requireRehearsals(t, 2, 2, 0)
	require.Equal(t, int64(1), stand.direct.open.Load())
}

// A helper that does not work says nothing of the order.
func TestHandshakeDetourEarlyHelperFails(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: closingServer})
	stand.requireEarly(t)
	stand.helper.stop()
	stand.endpoint.InterfaceUpdated(t.Context())
	require.True(t, strings.HasPrefix(stand.requireFailed(t), "handshake detour helper: "))
	require.True(t, stand.endpoint.handshakeDetour.isEarly())
}

// What happens while the direct line is being bound next to the opening.
func TestHandshakeDetourEarlyInterrupted(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		interrupt func(stand *detourStand)
		after     func(t *testing.T, stand *detourStand)
	}{
		"close": {
			interrupt: func(stand *detourStand) { stand.scope.Close() },
		},
		"network change": {
			interrupt: func(stand *detourStand) { stand.endpoint.InterfaceUpdated(context.Background()) },
			after:     func(t *testing.T, stand *detourStand) { stand.waitConns(t, 3) },
		},
		"pause": {
			interrupt: func(stand *detourStand) { stand.endpoint.client.Suspend() },
			after: func(t *testing.T, stand *detourStand) {
				require.Eventually(t, func() bool { return stand.direct.open.Load() == 0 }, 5*time.Second, time.Millisecond)
				require.Equal(t, adapter.EndpointStateAsleep, stand.endpoint.MASQUEStatus().State)
				stand.endpoint.client.Resume()
				stand.waitConns(t, 3)
			},
		},
		"the temporary tunnel breaks": {
			interrupt: func(stand *detourStand) {
				stand.helper.breakAll()
				time.Sleep(1500 * time.Millisecond) // its client sees it in the next attempt
			},
			after: func(*testing.T, *detourStand) {},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			reached, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			stand := newDetourStand(t, detourOptions{probe: true, prepare: func(stand *detourStand) {
				closingServer(stand)
				stand.direct.onDial = func(*movableConnLx) {
					once.Do(func() {
						close(reached)
						<-release
					})
				}
			}})
			select {
			case <-reached:
			case <-time.After(10 * time.Second):
				require.Fail(t, "no early move", "%s", stand.journal.all())
			}
			interrupted := make(chan struct{})
			go func() {
				defer close(interrupted)
				test.interrupt(stand)
			}()
			select {
			case <-interrupted:
			case <-time.After(200 * time.Millisecond): // it waits for the opening
			}
			if name == "the temporary tunnel breaks" {
				<-interrupted
			}
			close(release)
			select {
			case <-interrupted:
			case <-time.After(10 * time.Second):
				require.Fail(t, "the opening does not end")
			}
			left := int64(0)
			if test.after != nil {
				test.after(t, stand)
				stand.requireEarly(t)
				left = 1
			}
			require.Eventually(t, func() bool { return stand.direct.open.Load() == left && stand.through.open.Load() == 0 }, 5*time.Second, time.Millisecond)
			require.Equal(t, 1, stand.journal.count(earlyOrderLx))
			require.NotContains(t, stand.journal.all(), "ERROR")
		})
	}
}

// A helper with a round trip of a second: the move waits for the whole of it, and
// the opening fits its time.
func TestHandshakeDetourEarlySlowHelper(t *testing.T) {
	t.Parallel()
	waited := make(chan time.Duration, 8)
	stand := newDetourStand(t, detourOptions{probe: true, prepare: func(stand *detourStand) {
		closingServer(stand)
		stand.helper.delay = 500 * time.Millisecond
		stand.direct.onDial = func(conn *movableConnLx) {
			conn.early.access.Lock()
			defer conn.early.access.Unlock()
			waited <- time.Since(conn.early.finished)
		}
	}})
	stand.requireEarly(t)
	require.GreaterOrEqual(t, <-waited, time.Second)
	require.Equal(t, 2, stand.server.connCount())
	require.NotContains(t, stand.journal.all(), "ERROR")
	t.Log(stand.endpoint.MASQUEStatus().ConnectedSince.Sub(stand.begun))
}

// The line that is bound after the end of the connection is closed too.
func TestMovableConnBindClosed(t *testing.T) {
	t.Parallel()
	conn := newMovableConnLx(netip.MustParseAddrPort("127.0.0.1:443"), netip.MustParseAddrPort("172.16.0.2:20000"), 1331)
	conn.early = newEarlyMoveLx()
	require.NoError(t, conn.Close())
	line, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 443})
	require.NoError(t, err)
	conn.bind(line)
	<-conn.line.Load().pumped
	_, err = line.Write([]byte{0})
	require.ErrorIs(t, err, net.ErrClosed)
}

// quicPacket is a packet of a client: kind 0 is Initial, 2 Handshake.
func quicPacket(kind byte, size int) []byte {
	packet := binary.BigEndian.AppendUint32([]byte{0xc0 | kind<<4}, 1)
	packet = append(packet, 4, 1, 2, 3, 4, 0) // the connection IDs
	if kind == 0 {
		packet = append(packet, 2, 0xff, 0xff) // the token
	}
	packet = binary.BigEndian.AppendUint16(packet, 0x4000|uint16(size))
	return append(packet, make([]byte, size)...)
}

func TestShortPacket(t *testing.T) {
	t.Parallel()
	initial, handshake, short := quicPacket(0, 100), quicPacket(2, 70), append([]byte{0x41}, make([]byte, 40)...)
	join := func(packets ...[]byte) (datagram []byte) {
		for _, packet := range packets {
			datagram = append(datagram, packet...)
		}
		return datagram
	}
	require.Equal(t, 0, shortPacketLx(short))
	require.Equal(t, len(handshake), shortPacketLx(join(handshake, short)))
	require.Equal(t, len(initial)+len(handshake), shortPacketLx(join(initial, handshake, short)))
	other := join(handshake, short)
	other[4] = 2 // another version
	for _, datagram := range [][]byte{nil, initial, join(initial, handshake), other} {
		require.Equal(t, -1, shortPacketLx(datagram))
	}
	whole := join(initial, handshake)
	for size := range whole {
		if size != len(initial) {
			require.Equal(t, -1, shortPacketLx(whole[:size]), "%d", size)
		}
	}
}

// The sign of a handshake that is over, also when its end shares a datagram with
// the first packet after it.
func TestMovableConnShaken(t *testing.T) {
	t.Parallel()
	conn := newMovableConnLx(netip.MustParseAddrPort("192.0.2.1:443"), netip.MustParseAddrPort("172.16.0.2:20000"), 1331)
	defer conn.Close()
	for _, packet := range [][]byte{quicPacket(0, 100), quicPacket(2, 70)} {
		_, err := conn.Write(packet)
		require.NoError(t, err)
	}
	require.False(t, conn.shaken.Load())
	_, err := conn.Write(append(quicPacket(2, 70), 0x41, 1, 2, 3))
	require.NoError(t, err)
	require.True(t, conn.shaken.Load())
}

func TestEarlyMove(t *testing.T) {
	t.Parallel()
	run := func(name string, test func(t *testing.T, early *earlyMoveLx)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) { test(t, newEarlyMoveLx()) })
		})
	}
	handshake, short := quicPacket(2, 70), []byte{0x41, 1, 2, 3}
	run("what goes into the carrier", func(t *testing.T, early *earlyMoveLx) {
		require.Equal(t, handshake, early.hold(handshake))
		require.Empty(t, early.held)
		both := append(append([]byte(nil), handshake...), short...)
		given := append([]byte(nil), both...)
		carried := early.hold(given)
		require.Equal(t, both, given, "the buffer is that of QUIC")
		require.Len(t, carried, len(both))
		require.Equal(t, both[:len(both)-1], carried[:len(both)-1])
		require.NotEqual(t, both[len(both)-1], carried[len(both)-1])
		require.Nil(t, early.hold(short))
		require.Equal(t, [][]byte{short, short}, early.takeHeld())
		for range earlyHeldLx + 5 {
			require.Nil(t, early.hold(short))
		}
		require.Len(t, early.takeHeld(), earlyHeldLx)
	})
	run("a round trip", func(t *testing.T, early *earlyMoveLx) {
		early.hold(handshake)
		time.Sleep(2 * time.Second)
		early.noteCarried(false)
		early.noteCarried(true) // before the Finished message
		require.False(t, early.isReady())
		early.hold(short)
		require.True(t, early.isReady())
		finished := time.Now()
		require.True(t, early.wait(t.Context(), nil))
		require.Equal(t, 2*time.Second+earlyMarginLx, time.Since(finished))
	})
	run("the server is later than that", func(t *testing.T, early *earlyMoveLx) {
		early.hold(handshake)
		time.Sleep(100 * time.Millisecond)
		early.noteCarried(false)
		early.hold(short)
		time.Sleep(time.Second)
		require.False(t, early.isReady())
		early.noteCarried(true)
		begun := time.Now()
		require.True(t, early.wait(t.Context(), nil))
		require.Zero(t, time.Since(begun))
	})
	run("cut", func(t *testing.T, early *earlyMoveLx) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		require.False(t, early.wait(ctx, nil))
		early.hold(handshake)
		time.Sleep(time.Second)
		early.noteCarried(true)
		early.hold(short)
		closed := make(chan struct{})
		close(closed)
		require.False(t, early.wait(t.Context(), closed))
	})
}
