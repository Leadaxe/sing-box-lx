package wireguard

import (
	"context"
	"crypto/ecdh"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-tun"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// fixedPortDialer opens its sockets on one port of the loopback, so that both
// ends of a tunnel over detour sockets know where the other one is.
type fixedPortDialer struct {
	N.Dialer
	port uint16
}

func (d fixedPortDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(d.port)})
}

// acceptHandler takes the TCP connections a peer opens into the stack.
type acceptHandler struct {
	tun.Handler
	accepted chan func(error)
	conns    chan net.Conn
}

func (h *acceptHandler) JudgeFlow(uint8, netip.AddrPort, netip.AddrPort, []byte) tun.FlowVerdict {
	return tun.FlowVerdict{Action: tun.ActionAccept}
}

func (h *acceptHandler) NewConnectionEx(_ context.Context, conn net.Conn, _ M.Socksaddr, _ M.Socksaddr, onClose N.CloseHandlerFunc) {
	N.ReportConnHandshakeSuccess(conn, nil) // the stack holds the SYN-ACK back until then
	h.conns <- conn
	h.accepted <- onClose
}

// Two endpoints with real stacks and a real WireGuard between them: the flow
// count of both sides, a sleep that keeps the session, a teardown and rebuild.
func TestLiveTunnel(t *testing.T) {
	ports := [2]uint16{}
	for i := range ports {
		socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		require.NoError(t, err)
		ports[i] = M.AddrPortFromNet(socket.LocalAddr()).Port()
		socket.Close()
	}
	public := func(private [32]byte) [32]byte {
		key, err := ecdh.X25519().NewPrivateKey(private[:])
		require.NoError(t, err)
		return [32]byte(key.PublicKey().Bytes())
	}
	privates := [2][32]byte{{1, 1}, {2, 2}}
	handler := &acceptHandler{accepted: make(chan func(error), 8), conns: make(chan net.Conn, 8)}
	addresses := [2]string{"10.0.0.1/32", "10.0.0.2/32"}
	var nodes [2]*Endpoint
	for i := range nodes {
		w := newTunnelTestEndpoint("wg", addresses[i], addresses[1-i])
		w.outboundDialer = fixedPortDialer{port: ports[i]}
		w.privateKey = privates[i]
		w.peers[0].options.PublicKey = public(privates[1-i])
		w.peers[0].address = M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), ports[1-i])
		w.deviceOptions.Handler = w.flows.wrapHandler(handler)
		w.deviceOptions.UDPTimeout = time.Minute
		if i == 0 {
			// The server: its socket opens with its first datagram.
			w.peers[0].options.PersistentKeepalive = time.Second
		}
		startLazy(t, w)
		t.Cleanup(func() { w.Close() })
		nodes[i] = w
	}
	server, client := nodes[0], nodes[1]
	dial := func() (net.Conn, net.Conn, func(error)) {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		conn, err := client.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("10.0.0.1:80"))
		require.NoError(t, err)
		_, err = conn.Write([]byte("ping"))
		require.NoError(t, err)
		accepted := <-handler.conns
		buffer := make([]byte, 4)
		_, err = io.ReadFull(accepted, buffer)
		require.NoError(t, err)
		require.Equal(t, "ping", string(buffer))
		return conn, accepted, <-handler.accepted
	}
	conn, accepted, onClose := dial()
	require.EqualValues(t, 1, client.tunnel.ActiveTCPFlows())
	require.EqualValues(t, 1, server.tunnel.ActiveTCPFlows())
	conn.Close()
	conn.Close()
	accepted.Close()
	onClose(nil)
	require.Zero(t, client.tunnel.ActiveTCPFlows())
	require.Zero(t, server.tunnel.ActiveTCPFlows())

	// A sleep within the life of the session: no handshake on the wake.
	handshake := client.PeerStatuses()[0].LastHandshake
	require.False(t, handshake.IsZero())
	require.NoError(t, client.SetEnabled(false))
	require.NoError(t, client.SetEnabled(true))
	conn, accepted, onClose = dial()
	require.Equal(t, handshake, client.PeerStatuses()[0].LastHandshake)
	conn.Close()
	accepted.Close()
	onClose(nil)

	// A teardown frees the keys: the rebuilt tunnel starts with a handshake.
	require.NoError(t, client.SetEnabled(false))
	client.tunnel.Teardown()
	client.torndown.Store(true)
	require.NoError(t, client.SetEnabled(true))
	conn, accepted, onClose = dial()
	require.True(t, client.PeerStatuses()[0].LastHandshake.After(handshake))
	conn.Close()
	accepted.Close()
	onClose(nil)
}
