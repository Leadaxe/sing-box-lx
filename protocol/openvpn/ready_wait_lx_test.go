package openvpn

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/lxready"
	"github.com/sagernet/sing-box/common/urltest"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 110 §15, H1–H6 — without on_demand a connection waits for the
// tunnel within the bring-up window of the endpoint. The stand is the one of
// tools_ready_lx_test.go; the window itself is tested in common/lxready.

// H1, H4: right after the start a connection waits for the tunnel and passes.
// A delay measurement in the same window is refused at once, and the sign the
// automatic group reads for its rechecks says "not ready".
func TestReadyWaitStart(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, 400*time.Millisecond, func(t *testing.T, endpoint *ClientEndpoint) {
		require.True(t, endpoint.EndpointNotReady())
		start := time.Now()
		require.ErrorContains(t, endpoint.waitReady(urltest.WithMeasureLx(t.Context())), "endpoint is not ready yet")
		require.Zero(t, time.Since(start))
		require.True(t, endpoint.EndpointNotReady())

		require.NoError(t, endpoint.waitReady(t.Context()))
		require.Equal(t, 400*time.Millisecond, time.Since(start))
		require.False(t, endpoint.EndpointNotReady())
		require.NoError(t, endpoint.waitReady(urltest.WithMeasureLx(t.Context())))
	})
}

// H1, H2: the window is the endpoint's. A connection inside it waits until its
// end and gets the refusal; a connection after it is refused at once. The
// deadline of the connection itself ends the wait with its own error.
func TestReadyWaitWindow(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, time.Hour, func(t *testing.T, endpoint *ClientEndpoint) {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		start := time.Now()
		require.ErrorIs(t, endpoint.waitReady(ctx), context.DeadlineExceeded)
		cancel()
		require.Equal(t, 2*time.Second, time.Since(start))

		require.ErrorContains(t, endpoint.waitReady(t.Context()), "endpoint is not ready yet")
		require.Equal(t, lxready.Timeout, time.Since(start))
		require.True(t, endpoint.EndpointNotReady())

		time.Sleep(time.Minute)
		start = time.Now()
		require.ErrorContains(t, endpoint.waitReady(t.Context()), "endpoint is not ready yet")
		require.Zero(t, time.Since(start))
	})
}

// H6: closing the client ends the wait.
func TestReadyWaitClose(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, time.Hour, func(t *testing.T, endpoint *ClientEndpoint) {
		time.AfterFunc(time.Second, func() { _ = endpoint.client.Close() })
		start := time.Now()
		require.Error(t, endpoint.waitReady(t.Context()))
		require.Equal(t, time.Second, time.Since(start))
	})
}

// H5: before post-start, when the client is not started, a connection is
// refused at once and opens no window: the start of the core must not wait
// for itself.
func TestReadyWaitBeforeStart(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, 20*time.Second, func(t *testing.T, endpoint *ClientEndpoint) {
		endpoint.stateAccess.Lock()
		endpoint.updateState(func(state *clientState) { state.started = false })
		endpoint.stateAccess.Unlock()
		start := time.Now()
		require.ErrorContains(t, endpoint.waitReady(t.Context()), "endpoint is not ready yet")
		require.Zero(t, time.Since(start))
		endpoint.stateAccess.Lock()
		endpoint.updateState(func(state *clientState) { state.started = true })
		endpoint.stateAccess.Unlock()
		// The window opens with the first connection after the start.
		time.Sleep(10 * time.Second)
		start = time.Now()
		require.NoError(t, endpoint.waitReady(t.Context()))
		require.Equal(t, 10*time.Second, time.Since(start))
	})
}
