//go:build with_quic

package masque

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 110 §15, G12 — the endpoint opens its tunnel by the first HTTP
// version that answers, with the real wait of 3 s.

// slowNetwork holds the dials of a bad network: UDP for udpDelay (for ever when
// negative), TCP for ever.
type slowNetwork struct {
	N.Dialer
	udpDelay time.Duration
	healthy  atomic.Bool
	tcpDials atomic.Int32
	tcpEnded atomic.Int32
}

func (d *slowNetwork) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	isTCP := N.NetworkName(network) == N.NetworkTCP
	if isTCP {
		d.tcpDials.Add(1)
	}
	if !d.healthy.Load() {
		var ready <-chan time.Time
		if !isTCP && d.udpDelay >= 0 {
			ready = time.After(d.udpDelay)
		}
		select {
		case <-ready:
		case <-ctx.Done():
			if isTCP {
				d.tcpEnded.Add(1)
			}
			return nil, ctx.Err()
		}
	}
	return d.Dialer.DialContext(ctx, network, destination)
}

func (d *slowNetwork) under(stand *mtuStand) {
	d.Dialer = stand.dialer.Dialer
	stand.dialer.Dialer = d
}

func TestTunnelRaceLateHTTP3(t *testing.T) {
	t.Parallel()
	network := &slowNetwork{udpDelay: 4 * time.Second}
	stand := newMTUStand(t, 1280, 3, network.under)
	start := time.Now()
	stand.requireSession(t, "h3", 1280)
	require.Less(t, time.Since(start), 5*time.Second)
	require.EqualValues(t, 1, network.tcpDials.Load(), "HTTP/2 has started next to HTTP/3")
	require.Eventually(t, func() bool { return network.tcpEnded.Load() == 1 }, time.Second, 5*time.Millisecond, "HTTP/2 is cancelled")
	status := stand.endpoint.client.StatusLx()
	require.Equal(t, "h3", status.Transport)
	require.Empty(t, status.HTTP3Error)
	require.Empty(t, status.LastError)
}

// A network change ends the attempt whose HTTP/3 still waits for the old
// network after its HTTP/2 has been closed.
func TestTunnelRaceNetworkChange(t *testing.T) {
	t.Parallel()
	network := &slowNetwork{udpDelay: -1}
	stand := newMTUStand(t, 1280, 3, network.under)
	require.Eventually(t, func() bool { return network.tcpDials.Load() == 1 }, 5*time.Second, 5*time.Millisecond)
	network.healthy.Store(true)
	start := time.Now()
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.requireSession(t, "h3", 1280)
	require.Less(t, time.Since(start), 2*time.Second)
	require.Empty(t, stand.endpoint.client.StatusLx().LastError, "a network change is not a failure")
}
