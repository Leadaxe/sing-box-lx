package wireguard

import (
	"context"
	"crypto/ecdh"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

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
		case source == b.server:
			b.socket.WriteToUDPAddrPort(buffer[:count], b.client)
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

// A session ends with the network it was made in, for a tunnel that is awake and
// for one that sleeps: the next connection starts a handshake and does not wait
// 15 seconds for an answer in the old session.
func TestNetworkReturn(t *testing.T) {
	for name, asleep := range map[string]bool{"awake": false, "asleep": true} {
		for _, paused := range []bool{true, false} {
			if !asleep && !paused {
				continue // the module goes on in the old session: SPEC 195 takes the refusal of WARP
			}
			if !paused {
				name += ", without a pause"
			}
			t.Run(name, func(t *testing.T) {
				listen := func() *net.UDPConn {
					socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
					require.NoError(t, err)
					return socket
				}
				placeholder := listen()
				serverPort := M.AddrPortFromNet(placeholder.LocalAddr()).Port()
				placeholder.Close()
				balancer := &balancedServer{socket: listen(), server: netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), serverPort)}
				defer balancer.socket.Close()
				go balancer.serve()
				public := func(private [32]byte) [32]byte {
					key, err := ecdh.X25519().NewPrivateKey(private[:])
					require.NoError(t, err)
					return [32]byte(key.PublicKey().Bytes())
				}
				handler := &acceptHandler{accepted: make(chan func(error), 8), conns: make(chan net.Conn, 8)}
				privates := [2][32]byte{{1, 1}, {2, 2}}
				newNode := func(index int) *Endpoint {
					addresses := [2]string{"10.0.0.1/32", "10.0.0.2/32"}
					w := newTunnelTestEndpoint("wg", addresses[index], addresses[1-index])
					w.privateKey = privates[index]
					w.peers[0].options.PublicKey = public(privates[1-index])
					w.peers[0].address = M.SocksaddrFromNet(balancer.socket.LocalAddr())
					w.deviceOptions.Handler = w.flows.wrapHandler(handler)
					w.deviceOptions.UDPTimeout = time.Minute
					return w
				}
				server, client := newNode(0), newNode(1)
				server.outboundDialer = fixedPortDialer{port: serverPort}
				server.peers[0].options.PersistentKeepalive = time.Second // opens its socket
				client.ctx = pause.WithDefaultManager(client.ctx)
				manager := service.FromContext[pause.Manager](client.ctx)
				for _, w := range []*Endpoint{server, client} {
					startLazy(t, w)
					t.Cleanup(func() { w.Close() })
				}
				dial := func(timeout time.Duration) {
					t.Helper()
					ctx, cancel := context.WithTimeout(t.Context(), timeout)
					defer cancel()
					conn, err := client.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("10.0.0.1:80"))
					require.NoError(t, err)
					conn.Close()
					(<-handler.conns).Close()
					(<-handler.accepted)(nil)
				}
				dial(15 * time.Second)

				if asleep {
					require.NoError(t, client.SetEnabled(false))
				}
				if paused {
					manager.NetworkPause()
				}
				before := balancer.networkChanged()
				if paused {
					time.Sleep(100 * time.Millisecond) // the pause is handled on a goroutine
					manager.NetworkWake()
				}
				client.InterfaceUpdated(t.Context())
				time.Sleep(100 * time.Millisecond)
				if asleep {
					require.NoError(t, client.SetEnabled(true))
				}
				dial(8 * time.Second)
				balancer.access.Lock()
				defer balancer.access.Unlock()
				require.Greater(t, balancer.handshakes, before)
			})
		}
	}
}
