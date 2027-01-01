package masque

import (
	"context"
	"net/netip"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-box/common/urltest"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 221 — a connection cuts the pause between two attempts to open the
// tunnel. The server is in memory (idleServer), the clock is the fake one of
// testing/synctest.

// failUntilLongPause leaves the tunnel at the beginning of a pause of a minute:
// the attempts fail at once, with pauses of 1, 2, 4, 8, 16, 32 and 60 s.
func failUntilLongPause(t *testing.T, s *idleStand) {
	t.Helper()
	s.server.set(0, true)
	s.InterfaceUpdated(t.Context())
	time.Sleep(63*time.Second + 100*time.Millisecond)
	synctest.Wait()
	require.Equal(t, 1+7, s.server.dialCount())
}

// The case of the phone: the network is back, the tunnel is in a pause of a
// minute. The first connection opens the tunnel and goes through it.
func TestPauseCutByConnection(t *testing.T) {
	t.Parallel()
	for name, onDemand := range map[string]bool{"always on": false, "on demand": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runIdle(t, 0, onDemand, func(t *testing.T, s *idleStand) {
				failUntilLongPause(t, s)
				s.server.set(400*time.Millisecond, false)
				time.Sleep(10 * time.Second)
				start := time.Now()
				require.NoError(t, s.waitReadyTracedLx(t.Context()))
				require.Equal(t, 400*time.Millisecond, time.Since(start))
			})
		})
	}
}

// A server that stays dead: connections every 100 ms make an attempt every 5 s,
// and between them they are refused at once.
func TestPauseCutNotOftenerThanInterval(t *testing.T) {
	t.Parallel()
	runIdle(t, 0, false, func(t *testing.T, s *idleStand) {
		failUntilLongPause(t, s)
		before := s.server.dialCount()
		for range 300 {
			start := time.Now()
			require.EqualError(t, s.waitReadyTracedLx(t.Context()), "endpoint is not ready yet: server unreachable")
			require.Zero(t, time.Since(start))
			time.Sleep(100 * time.Millisecond)
		}
		attempts := s.server.dialCount() - before
		require.GreaterOrEqual(t, attempts, 5)
		require.LessOrEqual(t, attempts, 6)
	})
}

// Many connections at once make one attempt.
func TestPauseCutOnceByManyConnections(t *testing.T) {
	t.Parallel()
	runIdle(t, 0, false, func(t *testing.T, s *idleStand) {
		failUntilLongPause(t, s)
		before := s.server.dialCount()
		s.server.set(400*time.Millisecond, false)
		time.Sleep(10 * time.Second)
		results := make(chan error, 50)
		for range cap(results) {
			go func() { results <- s.waitReadyTracedLx(t.Context()) }()
		}
		for range cap(results) {
			require.NoError(t, <-results)
		}
		require.Equal(t, before+1, s.server.dialCount())
	})
}

// Without traffic the pause stays a minute; a delay measurement is no traffic.
func TestPauseKeptWithoutTraffic(t *testing.T) {
	t.Parallel()
	runIdle(t, 0, false, func(t *testing.T, s *idleStand) {
		failUntilLongPause(t, s)
		before := s.server.dialCount()
		for range 59 {
			time.Sleep(time.Second)
			require.Error(t, s.waitReadyTracedLx(urltest.WithMeasureLx(t.Context())))
		}
		synctest.Wait()
		require.Equal(t, before, s.server.dialCount())
		time.Sleep(time.Second)
		synctest.Wait()
		require.Equal(t, before+1, s.server.dialCount())
	})
}

// A packet of a forwarded flow cuts the pause too; it is dropped as before.
func TestPauseCutByForwardedPacket(t *testing.T) {
	t.Parallel()
	runIdle(t, 0, false, func(t *testing.T, s *idleStand) {
		failUntilLongPause(t, s)
		s.server.set(0, false)
		time.Sleep(10 * time.Second)
		require.Error(t, s.WritePackets([][]byte{make([]byte, 20)}))
		synctest.Wait()
		require.True(t, s.client.Ready())
	})
}

// A tunnel paused by an order stays paused.
func TestPauseCutNotForSuspended(t *testing.T) {
	t.Parallel()
	runIdle(t, 0, false, func(t *testing.T, s *idleStand) {
		failUntilLongPause(t, s)
		s.SetKeepIdleConnections(false)
		before := s.server.dialCount()
		time.Sleep(10 * time.Second)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		require.EqualError(t, s.waitReadyTracedLx(ctx), "endpoint is not ready yet")
		synctest.Wait()
		require.Equal(t, before, s.server.dialCount())
		s.SetKeepIdleConnections(true)
		synctest.Wait()
	})
}

// Every new connection looks whether the device has slept, a forwarded flow too.
// What follows is in transport/masque, client_wake_lx_test.go.
func TestSleepLookedForByConnections(t *testing.T) {
	t.Parallel()
	runIdle(t, 0, false, func(t *testing.T, s *idleStand) {
		looks := s.looks.Load()
		require.NoError(t, s.waitReadyTracedLx(t.Context()))
		require.Equal(t, looks+1, s.looks.Load())
		s.PreMatchFlow("tcp", netip.MustParseAddr("1.1.1.1"))
		require.Equal(t, looks+2, s.looks.Load())
	})
}
