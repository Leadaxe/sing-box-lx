package masque

import (
	"context"
	"net/netip"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 198 — the `tools` commands wait for the tunnel of masque-client
// after post-start. The server is in memory (idleServer), the clock is the
// fake one of testing/synctest.

func runToolsReady(t *testing.T, onDemand bool, delay time.Duration, test func(t *testing.T, endpoint *ClientEndpoint)) {
	t.Helper()
	runToolsReadyStage(t, onDemand, delay, true, test)
}

// runToolsReadyStage is runToolsReady with the post-start stage left out when
// started is unset.
func runToolsReadyStage(t *testing.T, onDemand bool, delay time.Duration, started bool, test func(t *testing.T, endpoint *ClientEndpoint)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		server := &idleServer{}
		server.set(delay, false)
		httpClient, err := transportHTTP.NewClient(transportHTTP.ClientOptions{
			Dialer:  server,
			Server:  M.ParseSocksaddr("127.0.0.1:443"),
			Version: 1,
		})
		require.NoError(t, err)
		ctx := service.ContextWithPtr(context.Background(), &option.LXResolved{})
		endpoint := &ClientEndpoint{
			endpointBase: endpointBase{logger: log.NewNOPFactory().NewLogger("masque")},
			ctx:          ctx,
			device:       &idleDevice{},
			mtu:          masque.DefaultMTU,
			onDemand:     onDemand,
		}
		endpoint.state.Store(&clientState{})
		endpoint.client, err = masque.NewClient(masque.ClientOptions{
			Context:    ctx,
			Logger:     logger.NOP(),
			HTTPClient: httpClient,
			Path:       "/",
			Address:    []netip.Prefix{netip.MustParsePrefix("172.16.0.2/32")},
			Handler:    endpoint,
		})
		require.NoError(t, err)
		endpoint.idleLx = newIdleLx(ctx, endpoint.logger, endpoint.client)
		scope := adapter.NewScope(ctx, endpoint.logger)
		scope.Add(endpoint.client.Close)
		if started {
			require.NoError(t, endpoint.Start(adapter.StartStatePostStart, scope))
		}
		test(t, endpoint)
		require.NoError(t, scope.Close())
		synctest.Wait()
	})
}

// Right after post-start a delay measurement is refused (SPEC 110 §15, G6);
// the wait returns once the tunnel is up, and the measurement then passes.
func TestToolsWaitEndpointReady(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, 400*time.Millisecond, func(t *testing.T, endpoint *ClientEndpoint) {
		measure := urltest.WithMeasureLx(t.Context())
		require.EqualError(t, endpoint.waitReadyTracedLx(measure), "endpoint is not ready yet")
		start := time.Now()
		require.NoError(t, endpoint.WaitEndpointReady(t.Context()))
		require.Equal(t, 400*time.Millisecond, time.Since(start))
		require.NoError(t, endpoint.waitReadyTracedLx(measure))
	})
}

// An on_demand endpoint is resumed by the wait.
func TestToolsWaitEndpointReadyOnDemand(t *testing.T) {
	t.Parallel()
	runToolsReady(t, true, 400*time.Millisecond, func(t *testing.T, endpoint *ClientEndpoint) {
		require.True(t, endpoint.EndpointNotReady(), "asleep by the order of the reference manager (SPEC 019, K1)")
		require.NoError(t, endpoint.WaitEndpointReady(t.Context()))
		require.False(t, endpoint.EndpointNotReady())
		require.True(t, endpoint.client.Ready())
	})
}

// A tunnel that does not come up ends the wait at the caller's deadline.
func TestToolsWaitEndpointReadyTimeout(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, time.Hour, func(t *testing.T, endpoint *ClientEndpoint) {
		ctx, cancel := context.WithTimeout(t.Context(), C.TCPTimeout)
		defer cancel()
		start := time.Now()
		require.ErrorIs(t, endpoint.WaitEndpointReady(ctx), context.DeadlineExceeded)
		require.Equal(t, C.TCPTimeout, time.Since(start))
	})
}
