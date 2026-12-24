//go:build with_quic

package masque

import (
	"context"
	stdtls "crypto/tls"
	"io"
	"net"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// quicTrap is a network whose QUIC ends at a server that completes the
// handshake and never sends SETTINGS.
type quicTrap struct {
	N.Dialer
	server  M.Socksaddr
	healthy atomic.Bool
}

func (d *quicTrap) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if N.NetworkName(network) == N.NetworkUDP && !d.healthy.Load() {
		destination = d.server
	}
	return d.Dialer.DialContext(ctx, network, destination)
}

// lx: SPEC 110 §15, G12 — a network change while the opening still waits for
// HTTP/3 alone. The reset closes its QUIC connection; the opening must not take
// that for a failure of HTTP/3 and remember it after the memory was cleared.
func TestNetworkChangeForgetsOpeningHTTP3(t *testing.T) {
	t.Parallel()
	address := startVersionServer(t, true)
	certificates := httptest.NewUnstartedServer(nil)
	certificates.StartTLS()
	t.Cleanup(certificates.Close)
	listener, err := quic.ListenAddr("127.0.0.1:0", http3.ConfigureTLSConfig(&stdtls.Config{Certificates: certificates.TLS.Certificates}), &quic.Config{EnableDatagrams: true})
	require.NoError(t, err)
	t.Cleanup(func() { listener.Close() })
	trap := &quicTrap{Dialer: N.SystemDialer, server: M.SocksaddrFromNet(listener.Addr())}
	httpClient, err := transportHTTP.NewClientWithTLS(t.Context(), log.NewNOPFactory().Logger(), trap,
		option.ServerOptions{Server: address.AddrString(), ServerPort: address.Port},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.com", Insecure: true},
		nil, transportHTTP.ClientOptions{Version: 3})
	require.NoError(t, err)
	client, err := NewClient(ClientOptions{
		Context:          t.Context(),
		Logger:           logger.NOP(),
		HTTPClient:       httpClient,
		Path:             "/",
		HTTP2ConnectMode: "plain",
		Address:          []netip.Prefix{netip.MustParsePrefix("172.16.0.2/32")},
		Handler:          newTestClientHandler(),
	})
	require.NoError(t, err)
	defer client.Close()

	type result struct {
		stream io.ReadWriteCloser
		err    error
	}
	opened := make(chan result, 1)
	go func() {
		stream, openErr := client.openTunnelLx(t.Context())
		opened <- result{stream, openErr}
	}()
	_, err = listener.Accept(t.Context())
	require.NoError(t, err)
	time.Sleep(100 * time.Millisecond)
	trap.healthy.Store(true)

	// RestartSession, with its goroutine held up between the reset and the end.
	release := client.holdReconnectLx()
	client.httpClient.ResetConnections()
	time.Sleep(100 * time.Millisecond)
	release()

	old := <-opened
	if old.stream != nil {
		old.stream.Close()
	}
	require.ErrorIs(t, old.err, context.Canceled, "the network change ends the opening")
	require.Nil(t, httpClient.HTTP3FailureLx())
	client.access.Lock()
	client.restarting = false // the next turn of the loop
	client.access.Unlock()
	stream, err := client.openTunnelLx(t.Context())
	require.NoError(t, err)
	defer stream.Close()
	version, _ := httpClient.TunnelVersionLx(stream)
	require.Equal(t, "h3", version)
}
