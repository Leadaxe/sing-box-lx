package wireguard

import (
	"context"
	"crypto/ecdh"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	lxwireguard "github.com/sagernet/sing-box/transport/wireguard"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"

	"github.com/stretchr/testify/require"
)

// balancedServer stands ahead of a WireGuard server as the balancer of WARP
// does: it passes the data of a session only where the handshake came from, and
// says nothing about the rest.
type balancedServer struct {
	socket     *net.UDPConn
	server     netip.AddrPort
	access     sync.Mutex
	client     netip.AddrPort
	known      bool
	delay      time.Duration // of the answers
	handshakes int
}

func (b *balancedServer) serve() {
	buffer := make([]byte, 65536)
	for {
		count, source, err := b.socket.ReadFromUDPAddrPort(buffer)
		if err != nil {
			return
		}
		b.access.Lock()
		switch {
		case source == b.server && !b.known: // to an address the client has left
		case source == b.server:
			packet, client := append([]byte(nil), buffer[:count]...), b.client
			time.AfterFunc(b.delay, func() { b.socket.WriteToUDPAddrPort(packet, client) })
		case buffer[0] == 1:
			b.client, b.known = source, true
			b.handshakes++
			b.socket.WriteToUDPAddrPort(buffer[:count], b.server)
		case b.known && b.client == source:
			b.socket.WriteToUDPAddrPort(buffer[:count], b.server)
		}
		b.access.Unlock()
	}
}

// networkChanged: the client comes back from another address.
func (b *balancedServer) networkChanged() (handshakes int) {
	b.access.Lock()
	defer b.access.Unlock()
	b.known = false
	return b.handshakes
}

func (b *balancedServer) count() int {
	b.access.Lock()
	defer b.access.Unlock()
	return b.handshakes
}

// openSocketDialer hands out a socket that is open already: a port that is
// reserved and closed may go to a test that runs in parallel.
type openSocketDialer struct {
	N.Dialer
	socket net.PacketConn
}

func (d openSocketDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return d.socket, nil
}

// returnStand is a client with a session on a balanced server.
type returnStand struct {
	network   oneInterface
	opened    atomic.Int32 // sockets
	balancer  *balancedServer
	client    *Endpoint
	pause     pause.Manager
	handler   *acceptHandler
	connected bool
}

// oneInterface is a network manager that knows the default interface only.
type oneInterface struct {
	adapter.NetworkManager
	monitor oneInterfaceMonitor
}

type oneInterfaceMonitor struct {
	tun.DefaultInterfaceMonitor
	current atomic.Pointer[control.Interface]
}

func (n *oneInterface) InterfaceMonitor() tun.DefaultInterfaceMonitor { return &n.monitor }
func (m *oneInterfaceMonitor) DefaultInterface() *control.Interface   { return m.current.Load() }

// openCounter counts the sockets of a link by its log.
type openCounter struct {
	log.ContextLogger
	opened *atomic.Int32
}

func (l *openCounter) Debug(args ...any) {
	if line := fmt.Sprint(args...); strings.HasPrefix(line, "listening on UDP port") || line == "using connected UDP transport" {
		l.opened.Add(1)
	}
}

// newReturnStand is a phone: there the loss of the network closes the link.
func newReturnStand(t *testing.T, connected bool, amneziaWG *lxwireguard.AmneziaWG) *returnStand {
	return newReturnStandOn(t, phonePlatform{}, connected, amneziaWG)
}

func newReturnStandOn(t *testing.T, platform adapter.PlatformInterface, connected bool, amneziaWG *lxwireguard.AmneziaWG) *returnStand {
	listen := func() *net.UDPConn {
		socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		require.NoError(t, err)
		return socket
	}
	serverSocket := listen()
	s := &returnStand{
		connected: connected,
		balancer:  &balancedServer{socket: listen(), server: M.AddrPortFromNet(serverSocket.LocalAddr())},
		handler:   &acceptHandler{accepted: make(chan func(error), 8), conns: make(chan net.Conn, 8)},
	}
	t.Cleanup(func() { s.balancer.socket.Close() })
	go s.balancer.serve()
	privates := [2][32]byte{{1, 1}, {2, 2}}
	newNode := func(index int) *Endpoint {
		addresses := [2]string{"10.0.0.1/32", "10.0.0.2/32"}
		w := newTunnelTestEndpoint("wg", addresses[index], addresses[1-index])
		w.privateKey = privates[index]
		key, err := ecdh.X25519().NewPrivateKey(privates[1-index][:])
		require.NoError(t, err)
		w.peers[0].options.PublicKey = [32]byte(key.PublicKey().Bytes())
		w.peers[0].address = M.SocksaddrFromNet(s.balancer.socket.LocalAddr())
		w.deviceOptions.Handler = w.flows.wrapHandler(s.handler)
		w.deviceOptions.UDPTimeout = time.Minute
		return w
	}
	server := newNode(0)
	server.outboundDialer = openSocketDialer{socket: serverSocket}
	server.peers[0].options.PersistentKeepalive = time.Second // opens its socket
	s.client = newNode(1)
	s.client.amneziaWG = amneziaWG
	s.client.network = &s.network
	s.client.logger = &openCounter{ContextLogger: s.client.logger, opened: &s.opened}
	s.client.ctx = pause.WithDefaultManager(s.client.ctx)
	if platform != nil {
		s.client.ctx = service.ContextWith[adapter.PlatformInterface](s.client.ctx, platform)
	}
	s.pause = service.FromContext[pause.Manager](s.client.ctx)
	s.client.ctx = service.ContextWithPtr(s.client.ctx, &option.LXResolved{WG: option.LXWGResolved{ConnectedSocket: connected}})
	if !connected {
		// A second peer: macOS connects the socket of a single one by itself.
		second := peerConfig{address: M.ParseSocksaddr("127.0.0.1:9")}
		second.options.PublicKey = [32]byte{9}
		second.options.AllowedIPs = []netip.Prefix{netip.MustParsePrefix("10.0.0.3/32")}
		s.client.peers = append(s.client.peers, second)
	}
	var err error
	s.client.udpDialer, err = dialer.NewDefault(s.client.ctx, option.DialerOptions{})
	require.NoError(t, err)
	for _, w := range []*Endpoint{server, s.client} {
		startLazy(t, w)
		t.Cleanup(func() { w.Close() })
	}
	require.NoError(t, s.dial(t.Context(), 15*time.Second))
	return s
}

func (s *returnStand) dial(ctx context.Context, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := s.client.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("10.0.0.1:80"))
	if err != nil {
		return err
	}
	conn.Close()
	(<-s.handler.conns).Close()
	(<-s.handler.accepted)(nil)
	return nil
}

func eachSocket(t *testing.T, run func(t *testing.T, s *returnStand)) {
	for name, connected := range map[string]bool{"listening": false, "connected": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run(t, newReturnStand(t, connected, nil))
		})
	}
}

// settle lets the goroutines of an event finish.
func settle() { time.Sleep(100 * time.Millisecond) }

// The time a dial may take where the old session would be silent for 15
// seconds, and a lost answer to a handshake for 5; a lost SYN is
// repeated after 1.
const (
	beforeSilenceEnds = 8 * time.Second
	beforeRetry       = 3500 * time.Millisecond
	beforeSYNRepeats  = 900 * time.Millisecond
)

// A session ends with the network it was made in: the next connection starts a
// handshake and does not wait for an answer in the old session.
func TestNetworkReturn(t *testing.T) {
	events := map[string]func(t *testing.T, s *returnStand){
		"awake": func(t *testing.T, s *returnStand) {
			s.pause.NetworkPause()
			settle()
			s.pause.NetworkWake()
			s.client.InterfaceUpdated(t.Context())
			settle()
		},
		"asleep": func(t *testing.T, s *returnStand) {
			require.NoError(t, s.client.SetEnabled(false))
			s.pause.NetworkPause()
			settle()
			s.pause.NetworkWake()
			settle()
			require.NoError(t, s.client.SetEnabled(true))
		},
		"asleep, woken right after the interface update": func(t *testing.T, s *returnStand) {
			require.NoError(t, s.client.SetEnabled(false))
			s.client.InterfaceUpdated(t.Context())
			require.NoError(t, s.client.SetEnabled(true))
		},
		"asleep since the interface update": func(t *testing.T, s *returnStand) {
			s.client.bindAccess.Lock() // the update waits
			s.client.InterfaceUpdated(t.Context())
			require.NoError(t, s.client.SetEnabled(false))
			s.client.bindAccess.Unlock()
			settle()
			require.NoError(t, s.client.SetEnabled(true))
		},
		"a pause shorter than its goroutine": func(t *testing.T, s *returnStand) {
			s.client.stateAccess.Lock()
			s.pause.NetworkPause()
			s.pause.NetworkWake()
			s.client.stateAccess.Unlock()
			settle()
		},
	}
	for name, event := range events {
		t.Run(name, func(t *testing.T) {
			eachSocket(t, func(t *testing.T, s *returnStand) {
				before := s.balancer.networkChanged()
				event(t, s)
				require.NoError(t, s.dial(t.Context(), beforeSilenceEnds))
				require.Greater(t, s.balancer.count(), before)
			})
		})
	}
}

// Another socket on the same network has the port of the last one: the session
// goes on where the server knows it. The keys are not dropped, and the handshake
// that goes along is not waited for.
func TestReboundSocketKeepsSession(t *testing.T) {
	eachSocket(t, func(t *testing.T, s *returnStand) {
		s.client.InterfaceUpdated(t.Context())
		s.client.InterfaceUpdated(t.Context())
		settle()
		require.NoError(t, s.dial(t.Context(), beforeSYNRepeats))
	})
}

// The interface updates that follow the return of the network close the socket
// while the answer to the handshake is under way. The handshake is repeated at
// once, and a series of updates does not make a series of handshakes.
func TestInterfaceUpdateDuringHandshake(t *testing.T) {
	eachSocket(t, func(t *testing.T, s *returnStand) {
		s.pause.NetworkPause()
		settle()
		before := s.balancer.networkChanged()
		s.balancer.access.Lock()
		s.balancer.delay = 150 * time.Millisecond
		s.balancer.access.Unlock()
		s.pause.NetworkWake()
		time.Sleep(sameReturn + 100*time.Millisecond) // these updates are not of the return itself
		dialed := make(chan error, 1)
		go func() { dialed <- s.dial(t.Context(), beforeRetry) }()
		require.Eventually(t, func() bool { return s.balancer.count() > before }, 2*time.Second, time.Millisecond)
		for range 5 {
			s.client.InterfaceUpdated(t.Context())
			time.Sleep(5 * time.Millisecond)
		}
		require.NoError(t, <-dialed)
		if repeated := s.balancer.count() - before - 1; !s.connected {
			require.Zero(t, repeated, "the answer finds the new socket on the port of the last one")
		} else {
			require.LessOrEqual(t, repeated, 2, "one repetition and one to spare for a slow machine")
		}
	})
}

// A packet sent when the network is back and the socket is not yet open is not
// lost: the dial opens the socket itself.
func TestDialAheadOfLink(t *testing.T) {
	eachSocket(t, func(t *testing.T, s *returnStand) {
		s.pause.NetworkPause()
		settle()
		s.balancer.networkChanged()
		s.client.stateAccess.Lock() // the goroutine of the pause is late
		s.pause.NetworkWake()
		dialed := make(chan error, 1)
		go func() { dialed <- s.dial(t.Context(), beforeSYNRepeats) }()
		settle()
		s.client.stateAccess.Unlock()
		require.NoError(t, <-dialed)
	})
}

// The end of the pause and the interface update of one return come a millisecond
// apart, and a handshake leaves in between. The socket is opened once for both;
// a later update opens it anew.
func TestReturnOpensSocketOnce(t *testing.T) {
	eachSocket(t, func(t *testing.T, s *returnStand) {
		for range 5 {
			s.pause.NetworkPause()
			settle()
			s.balancer.networkChanged()
			before := s.opened.Load()
			s.pause.NetworkWake()
			dialed := make(chan error, 1)
			go func() { dialed <- s.dial(t.Context(), beforeRetry) }()
			time.Sleep(time.Millisecond)
			s.client.InterfaceUpdated(t.Context())
			require.NoError(t, <-dialed)
			require.EqualValues(t, 1, s.opened.Load()-before)
			time.Sleep(sameReturn)
			s.client.InterfaceUpdated(t.Context())
			settle()
			require.EqualValues(t, 2, s.opened.Load()-before)
		}
	})
}

// The interface changes without a pause, and the server says nothing to the old
// session, no refusal either: WARP did so behind AmneziaWG. The keys stay, and a
// handshake goes along with the first data. The second update of the same
// change comes 1.5 seconds later, as on Android: the box closes the connections,
// the client dials anew at once, and that packet is not lost with the socket.
func TestInterfaceChangeSilentServer(t *testing.T) {
	check := func(t *testing.T, s *returnStand) {
		s.balancer.access.Lock()
		s.balancer.delay = 20 * time.Millisecond // an answer comes later than the socket is replaced
		s.balancer.access.Unlock()
		for range 2 {
			before := s.balancer.networkChanged()
			s.client.InterfaceUpdated(t.Context())
			settle()
			require.True(t, s.client.wgDevice.Lookup(netip.MustParseAddr("10.0.0.1")).Active(), "the session was dropped")
			started := time.Now()
			require.NoError(t, s.dial(t.Context(), beforeRetry))
			require.Less(t, time.Since(started), 2*time.Second, "the handshake is there before the SYN is repeated")
			require.Greater(t, s.balancer.count(), before)
			time.Sleep(1500 * time.Millisecond)
			for range 5 {
				dialed := make(chan error, 1)
				go func() { dialed <- s.dial(t.Context(), beforeSYNRepeats) }()
				time.Sleep(200 * time.Microsecond)
				s.client.InterfaceUpdated(t.Context())
				require.NoError(t, <-dialed)
			}
			time.Sleep(1500 * time.Millisecond)
		}
	}
	eachSocket(t, check)
	t.Run("amneziawg", func(t *testing.T) {
		t.Parallel()
		layer, err := lxwireguard.NewAmneziaWG(option.AmneziaWGOptions{I1: "<b 0xc0000000010811>"}, log.NewNOPFactory().Logger())
		if err != nil {
			t.Skip(err) // built without with_awg
		}
		check(t, newReturnStand(t, false, layer))
	})
}

// The second update of a change finds the same interface: the session made on
// the first one goes on, with no second handshake and no second burst of
// AmneziaWG. The next change of the interface has one of its own.
func TestSameInterfaceUpdate(t *testing.T) {
	eachSocket(t, func(t *testing.T, s *returnStand) {
		for index := range 2 {
			s.network.monitor.current.Store(&control.Interface{Index: index + 1})
			before := s.balancer.networkChanged()
			s.client.InterfaceUpdated(t.Context())
			settle()
			require.NoError(t, s.dial(t.Context(), beforeRetry))
			require.Equal(t, before+1, s.balancer.count())
			time.Sleep(1500 * time.Millisecond)
			s.client.InterfaceUpdated(t.Context())
			settle()
			require.NoError(t, s.dial(t.Context(), beforeSYNRepeats))
			time.Sleep(1300 * time.Millisecond)
			require.Equal(t, before+1, s.balancer.count())
		}
	})
}
