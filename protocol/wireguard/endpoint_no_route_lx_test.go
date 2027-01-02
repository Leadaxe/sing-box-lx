package wireguard

// lx: SPEC 226, SPEC 227 — endpoints without a default route.

import (
	"context"
	"crypto/ecdh"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"

	"github.com/stretchr/testify/require"
)

// phonePlatform reports the default interface itself, as an application does.
type phonePlatform struct{ adapter.PlatformInterface }

func (phonePlatform) UsePlatformDefaultInterfaceMonitor() bool { return true }

// noRouteStand is a listening endpoint and its client, both started on a paused
// network. The port of the server is held by busy if holdPort is set.
type noRouteStand struct {
	returnStand
	server *Endpoint
}

func newNoRouteStand(t *testing.T, platform adapter.PlatformInterface, holdPort bool) (stand *noRouteStand, busy net.PacketConn) {
	busy, err := net.ListenPacket("udp", ":0")
	require.NoError(t, err)
	port := M.AddrPortFromNet(busy.LocalAddr()).Port()
	if holdPort {
		t.Cleanup(func() { busy.Close() })
	} else {
		busy.Close()
	}
	s := &noRouteStand{returnStand: returnStand{
		handler: &acceptHandler{accepted: make(chan func(error), 8), conns: make(chan net.Conn, 8)},
	}}
	ctx := pause.WithDefaultManager(context.Background())
	if platform != nil {
		ctx = service.ContextWith[adapter.PlatformInterface](ctx, platform)
	}
	s.pause = service.FromContext[pause.Manager](ctx)
	s.pause.NetworkPause()
	endpointDialer, err := dialer.NewDefault(ctx, option.DialerOptions{})
	require.NoError(t, err)
	privates := [2][32]byte{{1, 1}, {2, 2}}
	newNode := func(index int) *Endpoint {
		addresses := [2]string{"10.0.0.1/32", "10.0.0.2/32"}
		w := newTunnelTestEndpoint("wg", addresses[index], addresses[1-index])
		w.ctx = ctx
		w.udpDialer = endpointDialer
		w.privateKey = privates[index]
		key, keyErr := ecdh.X25519().NewPrivateKey(privates[1-index][:])
		require.NoError(t, keyErr)
		w.peers[0].options.PublicKey = [32]byte(key.PublicKey().Bytes())
		w.deviceOptions.Handler = w.flows.wrapHandler(s.handler)
		w.deviceOptions.UDPTimeout = time.Minute
		return w
	}
	s.server = newNode(0)
	s.server.listenPort = port
	s.server.listenMode = true
	s.client = newNode(1)
	s.client.peers[0].address = M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), port)
	for _, w := range []*Endpoint{s.server, s.client} {
		startLazy(t, w) // the start itself never fails
		t.Cleanup(func() { w.Close() })
	}
	return s, busy
}

// A server and a client of a local network work with no default route: after the
// start, after a sleep of the client, after a rebuild and after the route has come
// and gone again.
func TestStartWithoutDefaultRoute(t *testing.T) {
	s, _ := newNoRouteStand(t, nil, false)
	require.NoError(t, s.dial(t.Context(), beforeSilenceEnds))

	require.NoError(t, s.client.SetEnabled(false))
	require.NoError(t, s.client.SetEnabled(true))
	require.NoError(t, s.dial(t.Context(), beforeSilenceEnds), "after a sleep")

	s.client.tunnel.Teardown()
	require.NoError(t, s.client.tunnel.Rebuild())
	require.NoError(t, s.dial(t.Context(), beforeSilenceEnds), "after a rebuild")

	s.pause.NetworkWake()
	s.server.InterfaceUpdated(t.Context())
	s.client.InterfaceUpdated(t.Context())
	settle()
	require.NoError(t, s.dial(t.Context(), beforeSilenceEnds), "the route has come")

	s.pause.NetworkPause()
	settle()
	require.NoError(t, s.dial(t.Context(), beforeSYNRepeats), "the route is gone")
	s.pause.NetworkWake()
	settle()
	require.NoError(t, s.dial(t.Context(), beforeSYNRepeats), "the route is back")
}

// The loss of the default route does not touch a session in the local network.
// With the route comes a handshake: the server may not know the session at the
// address the node comes back from.
func TestRouteLost(t *testing.T) {
	for name, connected := range map[string]bool{"listening": false, "connected": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newReturnStandOn(t, nil, connected, nil)
			opened, handshakes := s.opened.Load(), s.balancer.count()
			s.pause.NetworkPause()
			settle()
			require.NoError(t, s.dial(t.Context(), beforeSYNRepeats), "the route is gone")
			require.Equal(t, opened, s.opened.Load())
			require.Equal(t, handshakes, s.balancer.count())

			handshakes = s.balancer.networkChanged()
			s.pause.NetworkWake()
			s.client.InterfaceUpdated(t.Context())
			settle()
			require.NoError(t, s.dial(t.Context(), beforeRetry), "the route is back")
			require.Greater(t, s.balancer.count(), handshakes)
		})
	}
}

// A handshake lost without a route is repeated with its return, not by its timer
// 5 seconds later.
func TestRouteLostDuringHandshake(t *testing.T) {
	s := newReturnStandOn(t, nil, false, nil)
	s.pause.NetworkPause()
	s.client.link.DropSessions()
	s.balancer.access.Lock()
	s.balancer.delay = time.Hour // no answer comes back
	s.balancer.access.Unlock()
	before := s.balancer.count()
	dialed := make(chan error, 1)
	go func() { dialed <- s.dial(t.Context(), beforeRetry) }()
	require.Eventually(t, func() bool { return s.balancer.count() > before }, 2*time.Second, time.Millisecond)
	settle()
	s.balancer.access.Lock()
	s.balancer.delay = 0
	s.balancer.access.Unlock()
	s.pause.NetworkWake()
	s.client.InterfaceUpdated(t.Context())
	require.NoError(t, <-dialed)
}

// An endpoint that sleeps while the route is gone forgets its sessions with the
// wake, as it does on a phone.
func TestRouteLostAsleep(t *testing.T) {
	s := newReturnStandOn(t, nil, false, nil)
	require.NoError(t, s.client.SetEnabled(false))
	before := s.balancer.networkChanged()
	s.pause.NetworkPause()
	s.pause.NetworkWake()
	settle()
	require.NoError(t, s.client.SetEnabled(true))
	require.NoError(t, s.dial(t.Context(), beforeRetry))
	require.Greater(t, s.balancer.count(), before)
}

// Where the platform reports the default interface, no interface is no network.
func TestStartWithoutNetworkOnPhone(t *testing.T) {
	s, _ := newNoRouteStand(t, phonePlatform{}, false)
	require.Error(t, s.dial(t.Context(), time.Second))
	s.pause.NetworkWake()
	settle()
	require.NoError(t, s.dial(t.Context(), beforeSilenceEnds))
}

// A socket that cannot be opened without a route does not stop the box, and the
// return of the network opens it.
func TestStartWithoutDefaultRoute_socketRefused(t *testing.T) {
	s, busy := newNoRouteStand(t, nil, true)
	require.Error(t, s.dial(t.Context(), time.Second))
	busy.Close()
	s.pause.NetworkWake()
	settle()
	require.NoError(t, s.dial(t.Context(), beforeSilenceEnds))
}

// Up without a default route, an endpoint heals a dead session and acts on a
// reset of the network like any other. One that waits for its network does not.
func TestRebindWithoutDefaultRoute(t *testing.T) {
	for name, platform := range map[string]adapter.PlatformInterface{"router": nil, "phone": phonePlatform{}} {
		t.Run(name, func(t *testing.T) {
			up := platform == nil
			s, _ := newNoRouteStand(t, platform, false)
			require.Equal(t, up, s.client.tunnel.RebindIfSessionStale(), "no session yet")

			s.client.sleeperNetworkChangedLx() // a reset that found it waking up
			settle()
			require.Equal(t, up, s.client.networkLosses.Load() == s.client.lossesSeen.Load())
			if up {
				require.NoError(t, s.dial(t.Context(), beforeSilenceEnds))
			}
		})
	}
}
