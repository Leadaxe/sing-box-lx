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

	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 110 — the journal line about the HTTP version of a tunnel, over
// real HTTP/3, HTTP/2 and HTTP/1.1 servers on loopback.

type infoLogger struct {
	logger.ContextLogger
	lines chan string
}

func (l *infoLogger) Info(args ...any) {
	l.lines <- F.ToString(args...)
}

type udpBlockedError struct{}

func (udpBlockedError) Error() string { return "udp blocked" }

// versionDialer is a network that may drop QUIC.
type versionDialer struct {
	N.Dialer
	udpBlocked bool
	udpDials   atomic.Int32
}

func (d *versionDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if N.NetworkName(network) == N.NetworkUDP {
		d.udpDials.Add(1)
		if d.udpBlocked {
			return nil, udpBlockedError{}
		}
	}
	return d.Dialer.DialContext(ctx, network, destination)
}

// startVersionServer serves the tunnel over TCP (HTTP/2 when http2 is set,
// else HTTP/1.1) and over HTTP/3 on the same port.
func startVersionServer(t *testing.T, http2 bool) M.Socksaddr {
	t.Helper()
	return startVersionServerWith(t, http2, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodConnect {
			writer.WriteHeader(http.StatusOK)
			writer.(http.Flusher).Flush()
			<-request.Context().Done()
			return
		}
		conn, _, err := writer.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: " + request.Header.Get("Upgrade") + "\r\n\r\n"))
		_, _ = conn.Read(make([]byte, 1))
	}))
}

func startVersionServerWith(t *testing.T, http2 bool, handler http.Handler) M.Socksaddr {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	// The port is free for TCP and may be taken for UDP.
	var packetConn net.PacketConn
	for range 20 {
		var err error
		packetConn, err = net.ListenPacket("udp", server.Listener.Addr().String())
		if err == nil {
			break
		}
		server.Listener.Close()
		server.Listener, err = net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
	}
	require.NotNil(t, packetConn)
	server.EnableHTTP2 = http2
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
	}
	go http3Server.Serve(packetConn)
	t.Cleanup(func() {
		http3Server.Close()
		packetConn.Close()
	})
	return address
}

func TestTunnelVersionLine(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name       string
		version    int
		http2      bool
		udpBlocked bool
		vhttp      string
		line       string
	}{
		{"h3", 3, true, false, "h3", "tunnel established over h3"},
		{"h2 after h3", 3, true, true, "h2", "tunnel established over h2 (h3 failed: HTTP/3 unavailable: udp blocked)"},
		{"h1 after h3 and h2", 3, false, true, "h1", "tunnel established over h1 (h3 failed: HTTP/3 unavailable: udp blocked; h2 failed: server does not support HTTP/2)"},
		{"h2 by the config", 2, true, true, "h2", "tunnel established over h2"},
		{"h1 by the config", 1, false, true, "h1", "tunnel established over h1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			address := startVersionServer(t, test.http2)
			dialer := &versionDialer{Dialer: N.SystemDialer, udpBlocked: test.udpBlocked}
			httpClient, err := transportHTTP.NewClientWithTLS(t.Context(), log.NewNOPFactory().Logger(), dialer,
				option.ServerOptions{Server: address.AddrString(), ServerPort: address.Port},
				option.OutboundTLSOptions{Enabled: true, ServerName: "example.com", Insecure: true},
				nil, transportHTTP.ClientOptions{Version: test.version})
			require.NoError(t, err)
			journal := &infoLogger{ContextLogger: logger.NOP(), lines: make(chan string, 16)}
			client, err := NewClient(ClientOptions{
				Context:          t.Context(),
				Logger:           journal,
				HTTPClient:       httpClient,
				Path:             "/",
				HTTP2ConnectMode: "plain",
				Address:          []netip.Prefix{netip.MustParsePrefix("172.16.0.2/32")},
				Handler:          newTestClientHandler(),
			})
			require.NoError(t, err)
			client.Start()
			defer client.Close()
			requireLine := func() {
				t.Helper()
				ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
				defer cancel()
				require.NoError(t, client.WaitSessionLx(ctx, true))
				require.Equal(t, test.line, <-journal.lines)
				_, vhttp, _ := client.TunnelInfoLx()
				require.Equal(t, test.vhttp, vhttp)
			}
			requireLine()
			// The next session has a line of its own. While HTTP/3 is
			// remembered as broken it is not tried, and the reason stays.
			dials := dialer.udpDials.Load()
			client.Suspend()
			client.ResumeLx()
			requireLine()
			if test.udpBlocked {
				require.Equal(t, dials, dialer.udpDials.Load())
			}
			require.Empty(t, journal.lines)
		})
	}
}
