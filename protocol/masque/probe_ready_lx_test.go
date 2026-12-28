package masque

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	adapterEndpoint "github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 015 §3.8 — the wait of a measurement of one node.

// Failed attempts do not end the wait: the tunnel comes up with a later one.
func TestProbeWaitOutlivesFailedAttempts(t *testing.T) {
	t.Parallel()
	runIdle(t, 0, false, func(t *testing.T, s *idleStand) {
		s.server.set(0, true)
		s.server.drop()
		time.Sleep(10 * time.Second)
		synctest.Wait()
		require.Equal(t, "server unreachable", s.MASQUEStatus().LastError)
		time.AfterFunc(5*time.Second, func() { s.server.set(0, false) })
		require.NoError(t, s.WaitEndpointUp(t.Context()))
		require.True(t, s.client.UpLx())
		require.Empty(t, s.EndpointProgress())
		synctest.Wait()
	})
}

// A server that stays dead ends it at the deadline of the caller.
func TestProbeWaitDeadline(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, time.Hour, func(t *testing.T, endpoint *ClientEndpoint) {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		start := time.Now()
		require.ErrorIs(t, endpoint.WaitEndpointUp(ctx), context.DeadlineExceeded)
		require.Equal(t, 3*time.Second, time.Since(start))

		// The attempt still runs: no error of it, only what it waits for.
		require.Empty(t, endpoint.MASQUEStatus().LastError)
		for server, want := range map[string]string{
			"162.159.198.2:443": "no answer from 162.159.198.2:443",
			"warp.example:443":  "still connecting to warp.example:443",
		} {
			endpoint.serverLx = M.ParseSocksaddr(server)
			require.Equal(t, want, endpoint.EndpointProgress())
		}
		endpoint.serverLx = M.ParseSocksaddr("162.159.198.2:443")
		endpoint.Adapter = adapterEndpoint.NewAdapter(C.TypeMASQUEClient, "warp", nil, []string{"nl"})
		require.Equal(t, "no answer from 162.159.198.2:443 through nl", endpoint.EndpointProgress())
		endpoint.handshakeDetour = &handshakeDetourLx{helper: "de"}
		require.Equal(t, "waiting for the handshake with 162.159.198.2:443 through de", endpoint.EndpointProgress())
		endpoint.handshakeDetour = nil
	})
}

// An on_demand tunnel is woken by the reference manager alone.
func TestProbeWaitLeavesOnDemandAsleep(t *testing.T) {
	t.Parallel()
	runToolsReady(t, true, 0, func(t *testing.T, endpoint *ClientEndpoint) {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		require.ErrorIs(t, endpoint.WaitEndpointUp(ctx), context.DeadlineExceeded)
		time.AfterFunc(time.Second, func() { endpoint.SetKeepIdleConnections(true) })
		require.NoError(t, endpoint.WaitEndpointUp(t.Context()))
	})
}

// A tunnel asleep by its own timer is woken, does not sleep during the wait and
// sleeps again when its window is over.
func TestProbeWaitWakesIdleTunnel(t *testing.T) {
	t.Parallel()
	runIdle(t, time.Minute, false, func(t *testing.T, s *idleStand) {
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		require.False(t, s.client.UpLx())
		require.NoError(t, s.WaitEndpointUp(t.Context()))
		require.NoError(t, s.waitReadyTracedLx(urltest.WithMeasureLx(t.Context())))
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		require.False(t, s.client.UpLx())
	})
}
