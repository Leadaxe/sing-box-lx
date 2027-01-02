package masque

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 110 §15 — a connection through masque-client without on_demand
// waits for a tunnel that is coming up. The server is in memory (idleServer),
// the clock is the fake one of testing/synctest.

// G3: right after the start a connection waits for the tunnel and passes.
// G6: a delay measurement in the same window is refused at once, and the sign
// the automatic group reads for its rechecks says "not ready".
func TestReadyWaitStart(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, 400*time.Millisecond, func(t *testing.T, endpoint *ClientEndpoint) {
		require.True(t, endpoint.EndpointNotReady())
		start := time.Now()
		require.EqualError(t, endpoint.waitReadyTracedLx(urltest.WithMeasureLx(t.Context())), "endpoint is not ready yet")
		require.Zero(t, time.Since(start))
		require.True(t, endpoint.EndpointNotReady())

		require.NoError(t, endpoint.waitReadyTracedLx(t.Context()))
		require.Equal(t, 400*time.Millisecond, time.Since(start))
		require.False(t, endpoint.EndpointNotReady())
		require.NoError(t, endpoint.waitReadyTracedLx(urltest.WithMeasureLx(t.Context())))
	})
}

// G4: between a failed attempt and the next one a connection is refused at
// once with the error of the attempt, and a connection that waited for the
// attempt gets the same refusal when it fails.
func TestReadyWaitFailedAttempt(t *testing.T) {
	t.Parallel()
	runIdle(t, 0, false, func(t *testing.T, s *idleStand) {
		s.server.set(400*time.Millisecond, true)
		s.InterfaceUpdated(t.Context())
		start := time.Now()
		require.EqualError(t, s.waitReadyTracedLx(t.Context()), "endpoint is not ready yet: server unreachable")
		require.Equal(t, 400*time.Millisecond, time.Since(start))
		synctest.Wait()

		// The pause before the next attempt.
		start = time.Now()
		require.EqualError(t, s.waitReadyTracedLx(t.Context()), "endpoint is not ready yet: server unreachable")
		require.Zero(t, time.Since(start))
		require.True(t, s.EndpointNotReady())
		require.EqualError(t, s.waitReadyTracedLx(urltest.WithMeasureLx(t.Context())), "endpoint is not ready yet")

		// The next attempt succeeds: a connection that meets it waits again.
		s.server.set(400*time.Millisecond, false)
		time.Sleep(1100 * time.Millisecond)
		start = time.Now()
		require.NoError(t, s.waitReadyTracedLx(t.Context()))
		require.Less(t, time.Since(start), 400*time.Millisecond)
		require.Positive(t, time.Since(start))
	})
}

// G3 after a network change: the session is replaced, a connection waits for
// the new one.
func TestReadyWaitNetworkChange(t *testing.T) {
	t.Parallel()
	runIdle(t, 0, false, func(t *testing.T, s *idleStand) {
		s.server.set(300*time.Millisecond, false)
		s.InterfaceUpdated(t.Context())
		start := time.Now()
		require.NoError(t, s.waitReadyTracedLx(t.Context()))
		require.Equal(t, 300*time.Millisecond, time.Since(start))
		require.Equal(t, 2, s.server.dialCount())
	})
}

// G3: the wait is bounded, and the bound ends it with the refusal; the
// deadline of the connection itself ends it with its own error. Not parallel:
// the bound is shortened so that it ends before the attempt does.
func TestReadyWaitBound(t *testing.T) {
	old := readyWaitTimeoutLx
	require.Equal(t, C.TCPTimeout, old)
	readyWaitTimeoutLx = 5 * time.Second
	t.Cleanup(func() { readyWaitTimeoutLx = old })
	runIdle(t, 0, false, func(t *testing.T, s *idleStand) {
		// An attempt that lasts longer than the bound.
		s.server.set(time.Hour, false)
		s.InterfaceUpdated(t.Context())
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		start := time.Now()
		require.ErrorIs(t, s.waitReadyTracedLx(ctx), context.DeadlineExceeded)
		cancel()
		require.Equal(t, 2*time.Second, time.Since(start))

		start = time.Now()
		require.EqualError(t, s.waitReadyTracedLx(t.Context()), "endpoint is not ready yet")
		require.Equal(t, 5*time.Second, time.Since(start))
	})
}

// G5: a tunnel paused by an order refuses at once, as before.
func TestReadyWaitPaused(t *testing.T) {
	t.Parallel()
	runIdle(t, 0, false, func(t *testing.T, s *idleStand) {
		s.SetKeepIdleConnections(false)
		synctest.Wait()
		start := time.Now()
		require.EqualError(t, s.waitReadyTracedLx(t.Context()), "endpoint is not ready yet")
		require.Zero(t, time.Since(start))
		s.SetKeepIdleConnections(true)
		synctest.Wait()
		require.NoError(t, s.waitReadyTracedLx(t.Context()))
	})
}

// G5 next to the idle sleep: a tunnel paused by an order and not asleep
// refuses at once too.
func TestReadyWaitPausedWithIdleSleep(t *testing.T) {
	t.Parallel()
	runIdle(t, time.Hour, false, func(t *testing.T, s *idleStand) {
		s.SetKeepIdleConnections(false)
		synctest.Wait()
		start := time.Now()
		require.EqualError(t, s.waitReadyTracedLx(t.Context()), "endpoint is not ready yet")
		require.Zero(t, time.Since(start))
		s.SetKeepIdleConnections(true)
		synctest.Wait()
		require.NoError(t, s.waitReadyTracedLx(t.Context()))
	})
}

// G5: a pause ordered while a connection waits ends the wait with the refusal.
func TestReadyWaitPausedDuringWait(t *testing.T) {
	t.Parallel()
	runIdle(t, 0, false, func(t *testing.T, s *idleStand) {
		s.server.set(10*time.Second, false)
		s.InterfaceUpdated(t.Context())
		done := make(chan error, 1)
		go func() { done <- s.waitReadyTracedLx(context.Background()) }()
		time.Sleep(time.Second)
		s.SetKeepIdleConnections(false)
		start := time.Now()
		require.EqualError(t, <-done, "endpoint is not ready yet")
		require.LessOrEqual(t, time.Since(start), 9*time.Second)
		s.server.set(0, false)
		s.SetKeepIdleConnections(true)
		synctest.Wait()
	})
}

// G5: before the loop of the tunnel client is started a connection is refused
// at once: nothing is coming up yet, and the start of the core must not wait
// for itself.
func TestReadyWaitBeforeStart(t *testing.T) {
	t.Parallel()
	runToolsReadyStage(t, false, 0, false, func(t *testing.T, endpoint *ClientEndpoint) {
		start := time.Now()
		require.EqualError(t, endpoint.waitReadyTracedLx(t.Context()), "endpoint is not ready yet")
		require.Zero(t, time.Since(start))
	})
}

// G7: while a connection waits for the tunnel, the idle timer does not put the
// tunnel to sleep. The timer fires at 5 s and at 10 s, and the tunnel comes up
// between two of its decisions: at the same instant of the fake clock the order
// of the two goroutines is not defined.
func TestReadyWaitHoldsIdleSleep(t *testing.T) {
	t.Parallel()
	runIdle(t, 5*time.Second, false, func(t *testing.T, s *idleStand) {
		s.server.set(12*time.Second, false)
		s.InterfaceUpdated(t.Context())
		start := time.Now()
		require.NoError(t, s.waitReadyTracedLx(t.Context()))
		require.Equal(t, 12*time.Second, time.Since(start))
		s.requireAwake(t)
	})
}

// G7: the window counts from the end of the wait. The timer fires at 10 s, a moment
// after the connection that began at 0 has got its tunnel.
func TestReadyWaitRestartsIdleWindow(t *testing.T) {
	t.Parallel()
	runIdle(t, 5*time.Second, false, func(t *testing.T, s *idleStand) {
		s.server.set(9900*time.Millisecond, false)
		s.InterfaceUpdated(t.Context())
		require.NoError(t, s.waitReadyTracedLx(t.Context()))
		time.Sleep(4900 * time.Millisecond)
		s.requireAwake(t)
		time.Sleep(200 * time.Millisecond)
		s.requireAsleep(t)

		// R5: the same for a wait for the wake.
		require.NoError(t, s.waitReadyTracedLx(t.Context()))
		time.Sleep(4900 * time.Millisecond)
		s.requireAwake(t)
		time.Sleep(200 * time.Millisecond)
		s.requireAsleep(t)
	})
}

// G8: closing the endpoint ends the wait.
func TestReadyWaitClose(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, time.Hour, func(t *testing.T, endpoint *ClientEndpoint) {
		done := make(chan error, 1)
		go func() { done <- endpoint.waitReadyTracedLx(context.Background()) }()
		synctest.Wait()
		go endpoint.client.Close()
		start := time.Now()
		require.Error(t, <-done)
		require.Zero(t, time.Since(start))
	})
}

// G1: an on_demand endpoint keeps upstream's path — resumed and waited for.
func TestReadyWaitOnDemandUnchanged(t *testing.T) {
	t.Parallel()
	runToolsReady(t, true, 400*time.Millisecond, func(t *testing.T, endpoint *ClientEndpoint) {
		require.Error(t, endpoint.waitReadyTracedLx(t.Context()), "suspended until the reference manager wakes it")
		endpoint.SetKeepIdleConnections(true)
		start := time.Now()
		require.NoError(t, endpoint.waitReadyTracedLx(t.Context()))
		require.Equal(t, 400*time.Millisecond, time.Since(start))
		require.False(t, endpoint.EndpointNotReady())
	})
}

// drop closes the current tunnel from the server side.
func (s *idleServer) drop() {
	s.access.Lock()
	tunnel := s.tunnels[len(s.tunnels)-1]
	s.access.Unlock()
	tunnel.Close()
}

// G10: after a working session dropped, a connection waits through the pause
// before the retry — the first pause only: once the retry has failed, the
// refusal is back (G4).
func TestReadyWaitAfterDrop(t *testing.T) {
	t.Parallel()
	runIdle(t, 0, false, func(t *testing.T, s *idleStand) {
		s.server.set(400*time.Millisecond, false)
		s.server.drop()
		synctest.Wait()
		require.False(t, s.client.UpLx())
		start := time.Now()
		require.NoError(t, s.waitReadyTracedLx(t.Context()))
		require.Equal(t, 1400*time.Millisecond, time.Since(start)) // the pause of 1 s and the attempt

		// The retry succeeded; a second drop is waited through again.
		synctest.Wait() // the server has recorded the new tunnel
		s.server.drop()
		synctest.Wait()
		start = time.Now()
		require.NoError(t, s.waitReadyTracedLx(t.Context()))
		require.Equal(t, 1400*time.Millisecond, time.Since(start))

		synctest.Wait()
		s.server.set(0, true)
		s.server.drop()
		synctest.Wait()
		start = time.Now()
		err := s.waitReadyTracedLx(t.Context())
		require.EqualError(t, err, "endpoint is not ready yet: server unreachable")
		require.Equal(t, time.Second, time.Since(start))
		synctest.Wait()
		start = time.Now()
		require.EqualError(t, s.waitReadyTracedLx(t.Context()), "endpoint is not ready yet: server unreachable")
		require.Zero(t, time.Since(start))
		s.server.set(0, false)
		time.Sleep(3 * time.Second)
		synctest.Wait()
	})
}
