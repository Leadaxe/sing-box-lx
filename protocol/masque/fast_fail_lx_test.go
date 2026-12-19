package masque

import (
	std_bufio "bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/transport/device"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 187 — the facts lx.fast_fail judges a masque-client endpoint by
// (ALGORITHM J2, J3, A7).

// ffDevice is the device of the endpoint under test: it takes the
// configuration of a session and nothing else.
type ffDevice struct {
	device.Device
	configurations atomic.Int32
}

func (d *ffDevice) UpdateConfiguration(configuration device.Configuration) error {
	d.configurations.Add(1)
	return nil
}

func (d *ffDevice) Start() error { return nil }

func (d *ffDevice) FrontHeadroom() int { return 0 }

// ffTunnelDialer serves one HTTP/1.1 Upgrade over a net.Pipe and hands the
// server end of the tunnel to the test; every later dial fails, so the client
// does not get a second session.
type ffTunnelDialer struct {
	dials   atomic.Int32
	tunnels chan net.Conn
}

func (d *ffTunnelDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if d.dials.Add(1) > 1 {
		return nil, net.ErrClosed
	}
	clientConn, serverConn := net.Pipe()
	go func() {
		request, err := http.ReadRequest(std_bufio.NewReader(serverConn))
		if err != nil {
			serverConn.Close()
			return
		}
		_, err = serverConn.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: " + request.Header.Get("Upgrade") + "\r\n\r\n"))
		if err != nil {
			serverConn.Close()
			return
		}
		d.tunnels <- serverConn
	}()
	return clientConn, nil
}

func (d *ffTunnelDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

// newFastFailClientLx is a masque-client endpoint over the dialer, with a
// stub device; static is the `address` of the config.
func newFastFailClientLx(t *testing.T, dialer *ffTunnelDialer, static []netip.Prefix) (*ClientEndpoint, *ffDevice) {
	t.Helper()
	httpClient, err := transportHTTP.NewClient(transportHTTP.ClientOptions{
		Dialer:  dialer,
		Server:  M.ParseSocksaddr("127.0.0.1:443"),
		Version: 1,
	})
	require.NoError(t, err)
	stubDevice := &ffDevice{}
	endpoint := &ClientEndpoint{
		endpointBase: endpointBase{logger: log.NewNOPFactory().NewLogger("masque")},
		ctx:          context.Background(),
		device:       stubDevice,
		mtu:          masque.DefaultMTU,
	}
	endpoint.state.Store(&clientState{})
	endpoint.client, err = masque.NewClient(masque.ClientOptions{
		Context:    context.Background(),
		Logger:     logger.NOP(),
		HTTPClient: httpClient,
		Path:       "/",
		Address:    static,
		Handler:    endpoint,
	})
	require.NoError(t, err)
	return endpoint, stubDevice
}

func ffAddressString(address netip.Addr) string {
	if !address.IsValid() {
		return ""
	}
	return address.String()
}

func requireFastFailFactsLx(t *testing.T, endpoint *ClientEndpoint, known bool, inet4 string, inet6 string) {
	t.Helper()
	gotInet4, gotInet6, mtu, gotKnown := endpoint.FastFailAddressesLx()
	require.Equal(t, known, gotKnown, "known")
	require.Equal(t, inet4, ffAddressString(gotInet4), "IPv4")
	require.Equal(t, inet6, ffAddressString(gotInet6), "IPv6")
	if known {
		require.Equal(t, uint32(masque.DefaultMTU), mtu, "MTU")
	}
}

// J2, J3: addresses from the config are known before any session and in any
// state, and reading them starts, resumes and dials nothing.
func TestFastFail_J3_MASQUEClientStaticAddresses(t *testing.T) {
	t.Parallel()
	dialer := &ffTunnelDialer{tunnels: make(chan net.Conn, 1)}
	endpoint, stubDevice := newFastFailClientLx(t, dialer, []netip.Prefix{netip.MustParsePrefix("172.16.0.2/32")})
	requireFastFailFactsLx(t, endpoint, true, "172.16.0.2", "")
	require.False(t, endpoint.client.Ready())
	require.Zero(t, dialer.dials.Load(), "the judgement dialed")
	require.Zero(t, stubDevice.configurations.Load(), "the judgement configured the device")

	endpoint, _ = newFastFailClientLx(t, dialer, []netip.Prefix{
		netip.MustParsePrefix("172.16.0.2/32"),
		netip.MustParsePrefix("2606:4700:110:8a1b::2/128"),
	})
	requireFastFailFactsLx(t, endpoint, true, "172.16.0.2", "2606:4700:110:8a1b::2")
}

// J3: addresses from the server are known only while the session is up. Here
// the server assigns IPv4 and refuses IPv6; after the session ends the
// endpoint still holds the old state, and the facts are unknown again.
func TestFastFail_J3_MASQUEClientAssignedAddresses(t *testing.T) {
	t.Parallel()
	dialer := &ffTunnelDialer{tunnels: make(chan net.Conn, 1)}
	endpoint, _ := newFastFailClientLx(t, dialer, nil)
	requireFastFailFactsLx(t, endpoint, false, "", "")
	require.Zero(t, dialer.dials.Load(), "the judgement dialed")

	endpoint.client.Start()
	defer endpoint.client.Close()
	tunnel := <-dialer.tunnels
	defer tunnel.Close()
	go func() {
		_, _ = io.Copy(io.Discard, tunnel)
	}()
	// ADDRESS_ASSIGN: request 1 → 10.0.0.2/32, request 2 → ::/128 (refused).
	assign := []byte{1, 4, 10, 0, 0, 2, 32, 2, 6}
	assign = append(assign, make([]byte, 16)...)
	assign = append(assign, 128)
	_, err := tunnel.Write(append([]byte{0x01, byte(len(assign))}, assign...))
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, endpoint.client.WaitReady(ctx))
	requireFastFailFactsLx(t, endpoint, true, "10.0.0.2", "")

	tunnel.Close()
	require.Eventually(t, func() bool { return !endpoint.client.Ready() }, 5*time.Second, 10*time.Millisecond)
	require.True(t, endpoint.state.Load().configured, "the state of an ended session stays")
	requireFastFailFactsLx(t, endpoint, false, "", "")
}
