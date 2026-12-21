//go:build with_quic

package masque

import (
	"context"
	stdtls "crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/device"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-box/transport/masque"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 196 — the MTU the device of a masque-client endpoint gets over
// each HTTP version, against real HTTP/3 and HTTP/2 servers on loopback.

const mtuWarnLx = "mtu 1440 exceeds the HTTP/3 limit, using 1412"

// mtuDevice records the MTU of every configuration it takes.
type mtuDevice struct {
	device.Device
	mtus chan uint32
}

func (d *mtuDevice) UpdateConfiguration(configuration device.Configuration) error {
	d.mtus <- configuration.MTU
	return nil
}

func (d *mtuDevice) Start() error { return nil }

func (d *mtuDevice) FrontHeadroom() int { return 0 }

// warnLogger records the WARN lines.
type warnLogger struct {
	logger.ContextLogger
	lines chan string
}

func (l *warnLogger) Warn(args ...any) {
	l.lines <- F.ToString(args...)
}

// mtuDialer is a network that may drop QUIC.
type mtuDialer struct {
	N.Dialer
	udpBlocked atomic.Bool
}

func (d *mtuDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if N.NetworkName(network) == N.NetworkUDP && d.udpBlocked.Load() {
		return nil, E.New("udp blocked")
	}
	return d.Dialer.DialContext(ctx, network, destination)
}

// startMTUServer accepts the tunnel over HTTP/2 and HTTP/3 on one port and
// keeps it open; the endpoint's addresses come from the config.
func startMTUServer(t *testing.T) M.Socksaddr {
	t.Helper()
	return startTunnelServer(t, func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		<-request.Context().Done()
	})
}

func startTunnelServer(t *testing.T, handler http.HandlerFunc) M.Socksaddr {
	t.Helper()
	// A port that is free for TCP may be taken for UDP: take another one.
	var (
		server     *httptest.Server
		packetConn net.PacketConn
		err        error
	)
	for range 20 {
		server = httptest.NewUnstartedServer(handler)
		packetConn, err = net.ListenPacket("udp", server.Listener.Addr().String())
		if err == nil {
			break
		}
		server.Listener.Close()
	}
	require.NoError(t, err)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(func() {
		server.CloseClientConnections()
		server.Close()
	})
	address := M.ParseSocksaddr(server.Listener.Addr().String())
	http3Server := &http3.Server{
		TLSConfig:       http3.ConfigureTLSConfig(&stdtls.Config{Certificates: server.TLS.Certificates}),
		Handler:         server.Config.Handler,
		EnableDatagrams: true,
		// The largest inner packet fits a datagram from the start (SPEC 197).
		QUICConfig: &quic.Config{EnableDatagrams: true, InitialPacketSize: 1452},
	}
	go http3Server.Serve(packetConn)
	t.Cleanup(func() {
		http3Server.Close()
		packetConn.Close()
	})
	return address
}

type mtuStand struct {
	endpoint *ClientEndpoint
	device   *mtuDevice
	journal  *warnLogger
	dialer   *mtuDialer
}

// newMTUStand is a started masque-client endpoint with the configured mtu
// and version against a loopback server. prepare runs before the start: what
// the first tunnel must see is set there.
func newMTUStand(t *testing.T, mtu uint32, version int, prepare ...func(*mtuStand)) *mtuStand {
	t.Helper()
	address := startMTUServer(t)
	dialer := &mtuDialer{Dialer: N.SystemDialer}
	httpClient, err := transportHTTP.NewClientWithTLS(t.Context(), log.NewNOPFactory().Logger(), dialer,
		option.ServerOptions{Server: address.AddrString(), ServerPort: address.Port},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.com", Insecure: true},
		nil, transportHTTP.ClientOptions{Version: version})
	require.NoError(t, err)
	stand := &mtuStand{
		device:  &mtuDevice{mtus: make(chan uint32, 16)},
		journal: &warnLogger{ContextLogger: logger.NOP(), lines: make(chan string, 16)},
		dialer:  dialer,
	}
	stand.endpoint = &ClientEndpoint{
		endpointBase: endpointBase{logger: stand.journal},
		ctx:          t.Context(),
		device:       stand.device,
		mtu:          mtu,
	}
	stand.endpoint.state.Store(&clientState{})
	stand.endpoint.client, err = masque.NewClient(masque.ClientOptions{
		Context:          t.Context(),
		Logger:           logger.NOP(),
		HTTPClient:       httpClient,
		Path:             "/",
		HTTP2ConnectMode: "plain",
		Address:          []netip.Prefix{netip.MustParsePrefix("172.16.0.2/32")},
		Handler:          stand.endpoint,
	})
	require.NoError(t, err)
	for _, f := range prepare {
		f(stand)
	}
	stand.endpoint.client.Start()
	t.Cleanup(func() { stand.endpoint.client.Close() })
	return stand
}

// requireSession waits for the next session and checks its HTTP version, the
// MTU the device got with its configuration and the WARN lines it wrote.
func (s *mtuStand) requireSession(t *testing.T, vhttp string, mtu uint32, warns ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	require.NoError(t, s.endpoint.client.WaitSessionLx(ctx, false))
	_, gotVHTTP, _ := s.endpoint.client.TunnelInfoLx()
	require.Equal(t, vhttp, gotVHTTP)
	select {
	case got := <-s.device.mtus:
		require.Equal(t, mtu, got, "device MTU")
	case <-ctx.Done():
		t.Fatal("no configuration reached the device")
	}
	require.Empty(t, s.device.mtus, "one configuration per session")
	for _, warn := range warns {
		require.Equal(t, warn, <-s.journal.lines)
	}
	require.Empty(t, s.journal.lines)
}

// blockUDP starts the stand on a network that drops QUIC.
func blockUDP(stand *mtuStand) { stand.dialer.udpBlocked.Store(true) }

// reopen ends the session and opens the next one.
func (s *mtuStand) reopen() {
	s.endpoint.client.Suspend()
	s.endpoint.client.ResumeLx()
}

// Acceptance 1, R1, R2: over HTTP/3 the device gets 1412 with the first
// configuration of every session, a fresh QUIC connection included, and each
// opening writes the WARN line once.
func TestMTULimitHTTP3(t *testing.T) {
	t.Parallel()
	stand := newMTUStand(t, 1440, 3)
	stand.requireSession(t, "h3", 1412, mtuWarnLx)
	stand.reopen()
	stand.requireSession(t, "h3", 1412, mtuWarnLx)
}

// Acceptance 2: over HTTP/2 the device gets the configured mtu, and nothing
// is logged.
func TestMTULimitHTTP2(t *testing.T) {
	t.Parallel()
	stand := newMTUStand(t, 1440, 2)
	stand.requireSession(t, "h2", 1440)
	stand.reopen()
	stand.requireSession(t, "h2", 1440)
}

// Acceptance 3, R3: the MTU follows the version when the endpoint reopens the
// tunnel: HTTP/3 refused, the fallback to HTTP/2 has the full mtu; HTTP/3
// back, 1412; refused again, 1440.
func TestMTULimitFollowsVersion(t *testing.T) {
	t.Parallel()
	stand := newMTUStand(t, 1440, 3, blockUDP)
	stand.requireSession(t, "h2", 1440)
	stand.dialer.udpBlocked.Store(false)
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.requireSession(t, "h3", 1412, mtuWarnLx)
	stand.dialer.udpBlocked.Store(true)
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.requireSession(t, "h2", 1440)
}

// Acceptance 4, R4: an mtu at or below the limit is kept over both versions,
// without a line. An unset mtu is the default 1280.
func TestMTULimitKeepsSmallMTU(t *testing.T) {
	t.Parallel()
	ctx := service.ContextWith[adapter.NetworkManager](context.Background(), keepAliveTestNetwork{})
	var options option.MASQUEClientEndpointOptions
	require.NoError(t, json.UnmarshalContext(ctx, []byte(`{"server": "127.0.0.1", "server_port": 1, "address": ["172.16.0.2/32"], "tls": {"enabled": true}}`), &options))
	created, err := NewClientEndpoint(ctx, nil, log.NewNOPFactory().Logger(), "masque", options)
	require.NoError(t, err)
	created.(*ClientEndpoint).client.Close()
	require.Equal(t, uint32(1280), created.(*ClientEndpoint).mtu)
	for _, mtu := range []uint32{masque.DefaultMTU, masque.HTTP3MTULx} {
		stand := newMTUStand(t, mtu, 3)
		stand.requireSession(t, "h3", mtu)
		stand = newMTUStand(t, mtu, 2)
		stand.requireSession(t, "h2", mtu)
	}
}
