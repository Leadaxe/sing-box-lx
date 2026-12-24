package lxready

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 110 §15, H1–H6 — the bring-up window of an endpoint. The clock is
// the fake one of testing/synctest.

// fakeTunnel is an endpoint whose tunnel the test brings up and down.
type fakeTunnel struct {
	access   sync.Mutex
	ready    bool
	terminal error
	updated  chan struct{}
}

func newFakeTunnel() *fakeTunnel {
	return &fakeTunnel{updated: make(chan struct{})}
}

func (f *fakeTunnel) set(ready bool, terminal error) {
	f.access.Lock()
	f.ready, f.terminal = ready, terminal
	close(f.updated)
	f.updated = make(chan struct{})
	f.access.Unlock()
}

func (f *fakeTunnel) WaitEndpointReady(ctx context.Context) error {
	for {
		f.access.Lock()
		ready, terminal, updated := f.ready, f.terminal, f.updated
		f.access.Unlock()
		if terminal != nil {
			return terminal
		}
		if ready {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-updated:
		}
	}
}

// dial is what an endpoint does with a dial: the window first, then its own
// judgement.
func (f *fakeTunnel) dial(ctx context.Context, window *Window) error {
	f.access.Lock()
	ready := f.ready
	f.access.Unlock()
	if ready {
		window.Ready()
		return nil
	}
	if err := window.Wait(ctx, f); err != nil {
		return err
	}
	f.access.Lock()
	defer f.access.Unlock()
	if f.terminal != nil {
		return f.terminal
	}
	if !f.ready {
		return errors.New("endpoint is not ready yet")
	}
	return nil
}

func TestWindowLength(t *testing.T) {
	require.Equal(t, C.TCPTimeout, Timeout)
	require.True(t, Held(context.Background()))
	require.False(t, Held(urltest.WithMeasureLx(context.Background())))
}

// H1: a dial inside the window waits for the tunnel and goes on.
func TestWindowWaitsForTunnel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tunnel, window := newFakeTunnel(), &Window{}
		time.AfterFunc(4*time.Second, func() { tunnel.set(true, nil) })
		start := time.Now()
		require.NoError(t, tunnel.dial(t.Context(), window))
		require.Equal(t, 4*time.Second, time.Since(start))
	})
}

// H1, H2: the window is the endpoint's, not the dial's. Every dial inside it
// waits until its end; a dial after it is refused at once, for as long as the
// tunnel stays down.
func TestWindowIsShared(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tunnel, window := newFakeTunnel(), &Window{}
		start := time.Now()
		type lateDial struct {
			err     error
			elapsed time.Duration
		}
		late := make(chan lateDial, 1)
		time.AfterFunc(10*time.Second, func() {
			begin := time.Now()
			err := tunnel.dial(context.Background(), window)
			late <- lateDial{err, time.Since(begin)}
		})
		require.EqualError(t, tunnel.dial(t.Context(), window), "endpoint is not ready yet")
		require.Equal(t, Timeout, time.Since(start))
		lateResult := <-late
		require.EqualError(t, lateResult.err, "endpoint is not ready yet")
		require.Equal(t, 5*time.Second, lateResult.elapsed)

		for range 3 {
			time.Sleep(time.Minute)
			begin := time.Now()
			require.EqualError(t, tunnel.dial(t.Context(), window), "endpoint is not ready yet")
			require.Zero(t, time.Since(begin))
		}
	})
}

// H2: once a dial has seen the tunnel ready, the next time it is down opens a
// new window. A tunnel that came up and went down unseen opens none.
func TestWindowReopensAfterReady(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tunnel, window := newFakeTunnel(), &Window{}
		require.Error(t, tunnel.dial(t.Context(), window)) // the first window, 15 s
		tunnel.set(true, nil)
		tunnel.set(false, nil) // up and down, no dial saw it
		start := time.Now()
		require.Error(t, tunnel.dial(t.Context(), window))
		require.Zero(t, time.Since(start))

		tunnel.set(true, nil)
		require.NoError(t, tunnel.dial(t.Context(), window)) // seen ready
		tunnel.set(false, nil)
		time.AfterFunc(3*time.Second, func() { tunnel.set(true, nil) })
		start = time.Now()
		require.NoError(t, tunnel.dial(t.Context(), window))
		require.Equal(t, 3*time.Second, time.Since(start))
	})
}

// H3: a terminal error ends the wait at once and closes the window.
func TestWindowTerminalError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tunnel, window := newFakeTunnel(), &Window{}
		rejected := errors.New("credentials rejected")
		time.AfterFunc(2*time.Second, func() { tunnel.set(false, rejected) })
		start := time.Now()
		require.ErrorIs(t, tunnel.dial(t.Context(), window), rejected)
		require.Equal(t, 2*time.Second, time.Since(start))
		tunnel.set(false, nil)
		start = time.Now()
		require.EqualError(t, tunnel.dial(t.Context(), window), "endpoint is not ready yet")
		require.Zero(t, time.Since(start))
	})
}

// The deadline of the dial itself ends the wait with its own error and leaves
// the window as it is.
func TestWindowDialDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tunnel, window := newFakeTunnel(), &Window{}
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		start := time.Now()
		require.ErrorIs(t, tunnel.dial(ctx, window), context.DeadlineExceeded)
		cancel()
		require.Equal(t, 2*time.Second, time.Since(start))
		require.EqualError(t, tunnel.dial(t.Context(), window), "endpoint is not ready yet")
		require.Equal(t, Timeout, time.Since(start))
	})
}

// One endpoint has one window.
func TestWindowOf(t *testing.T) {
	first, second := newFakeTunnel(), newFakeTunnel()
	require.Same(t, WindowOf(first), WindowOf(first))
	require.NotSame(t, WindowOf(first), WindowOf(second))
}
