//go:build with_quic

package http

import (
	"context"
	stdtls "crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 110 §15, G11 — the wait for HTTP/3 covers the answer to the
// CONNECT that opens a tunnel, not the QUIC handshake alone.

// udpPortDialer sends the QUIC of the client to a server on a port of its own.
type udpPortDialer struct {
	N.Dialer
	udpServer M.Socksaddr
}

func (d udpPortDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if N.NetworkName(network) == N.NetworkUDP {
		destination = d.udpServer
	}
	return d.Dialer.DialContext(ctx, network, destination)
}

// startTunnelServers serves tunnels over HTTP/2 and, with a handler of its
// own, over HTTP/3, and returns a client of them.
func startTunnelServers(t *testing.T, http3Handler http.HandlerFunc, disableFallback bool) *Client {
	t.Helper()
	server := httptest.NewUnstartedServer(http.HandlerFunc(answerTunnel))
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(func() {
		server.CloseClientConnections()
		server.Close()
	})
	address := M.ParseSocksaddr(server.Listener.Addr().String())
	packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	http3Server := &http3.Server{
		TLSConfig:       http3.ConfigureTLSConfig(&stdtls.Config{Certificates: server.TLS.Certificates}),
		Handler:         http3Handler,
		EnableDatagrams: true,
	}
	go http3Server.Serve(packetConn)
	t.Cleanup(func() {
		http3Server.Close()
		packetConn.Close()
	})
	dialer := udpPortDialer{N.SystemDialer, M.SocksaddrFromNet(packetConn.LocalAddr())}
	client, err := NewClientWithTLS(t.Context(), log.NewNOPFactory().Logger(), dialer,
		option.ServerOptions{Server: address.AddrString(), ServerPort: address.Port},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.com", Insecure: true},
		nil, ClientOptions{Version: 3, DisableVersionFallback: disableFallback})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

func answerTunnel(writer http.ResponseWriter, request *http.Request) {
	writer.WriteHeader(http.StatusOK)
	writer.(http.Flusher).Flush()
	<-request.Context().Done()
}

func testTunnelRequest(t *testing.T) *ClientTunnelRequest {
	t.Helper()
	request, err := NewClientTunnelRequest("connect-ip", "/", "plain")
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func TestLXTunnelSilentAfterHandshakeFallsBack(t *testing.T) {
	connects := make(chan string, 8)
	client := startTunnelServers(t, func(writer http.ResponseWriter, request *http.Request) {
		// Completes the handshake, takes the CONNECT and says nothing.
		connects <- request.RemoteAddr
		<-request.Context().Done()
	}, false)
	request := testTunnelRequest(t)
	const wait = 500 * time.Millisecond
	open := func() string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		start := time.Now()
		stream, err := client.OpenTunnel(client.WithHTTP3FallbackTimeoutLx(ctx, wait), request)
		if err != nil {
			t.Fatalf("no tunnel after %v: %v", time.Since(start), err)
		}
		defer stream.Close()
		if elapsed := time.Since(start); elapsed < wait || elapsed > 4*time.Second {
			t.Fatalf("the tunnel opened in %v", elapsed)
		}
		version, fallbacks := client.TunnelVersionLx(stream)
		if version != "h2" || len(fallbacks) != 1 || !errors.Is(fallbacks[0].Err, ErrHTTP3Unavailable) {
			t.Fatalf("version %s, fallbacks %v", version, fallbacks)
		}
		return <-connects
	}
	first := open()
	if client.http3Available() {
		t.Fatal("HTTP/3 is not remembered as broken")
	}
	// The next HTTP/3 attempt does not take the silent connection.
	client.clearHTTP3Broken()
	if second := open(); second == first {
		t.Fatal("the silent QUIC connection was reused")
	}
}

// Without a fallback the answer is waited for as long as the caller waits.
func TestLXTunnelLateAnswerWithoutFallback(t *testing.T) {
	const wait = 200 * time.Millisecond
	client := startTunnelServers(t, func(writer http.ResponseWriter, request *http.Request) {
		time.Sleep(3 * wait)
		answerTunnel(writer, request)
	}, true)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	stream, err := client.OpenTunnel(client.WithHTTP3FallbackTimeoutLx(ctx, wait), testTunnelRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if version, _ := client.TunnelVersionLx(stream); version != "h3" {
		t.Fatalf("version %s", version)
	}
}

// The end of the wait does not reach a tunnel that has opened.
func TestLXTunnelOutlivesHTTP3Wait(t *testing.T) {
	const wait = time.Second
	client := startTunnelServers(t, answerTunnel, false)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	stream, err := client.OpenTunnel(client.WithHTTP3FallbackTimeoutLx(ctx, wait), testTunnelRequest(t))
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if version, _ := client.TunnelVersionLx(stream); version != "h3" {
		t.Fatalf("version %s", version)
	}
	ended := make(chan error, 1)
	go func() {
		_, readErr := stream.Read(make([]byte, 1))
		ended <- readErr
	}()
	select {
	case readErr := <-ended:
		t.Fatal("the tunnel ended: ", readErr)
	case <-time.After(wait + 500*time.Millisecond):
	}
}
