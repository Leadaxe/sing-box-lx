//go:build with_quic

package http

import (
	"context"
	stdtls "crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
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

// startTunnelServers serves tunnels over HTTP/2 and over HTTP/3, and returns a
// client of them and the QUIC connections the server accepts. A nil
// http3Handler is a server that completes the QUIC handshake and says nothing
// after it, not even SETTINGS.
func startTunnelServers(t *testing.T, http3Handler http.HandlerFunc, disableFallback bool) (*Client, <-chan *quic.Conn) {
	t.Helper()
	return startTunnelServersVia(t, http3Handler, answerTunnel, disableFallback, N.SystemDialer)
}

func startTunnelServersVia(t *testing.T, http3Handler, http2Handler http.HandlerFunc, disableFallback bool, base N.Dialer) (*Client, <-chan *quic.Conn) {
	t.Helper()
	server := httptest.NewUnstartedServer(http2Handler)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(func() {
		server.CloseClientConnections()
		server.Close()
	})
	address := M.ParseSocksaddr(server.Listener.Addr().String())
	listener, err := quic.ListenAddr("127.0.0.1:0", http3.ConfigureTLSConfig(&stdtls.Config{Certificates: server.TLS.Certificates}), &quic.Config{EnableDatagrams: true})
	if err != nil {
		t.Fatal(err)
	}
	http3Server := &http3.Server{Handler: http3Handler, EnableDatagrams: true}
	accepted := make(chan *quic.Conn, 8)
	go func() {
		for {
			conn, acceptErr := listener.Accept(context.Background())
			if acceptErr != nil {
				return
			}
			accepted <- conn
			if http3Handler != nil {
				go http3Server.ServeQUICConn(conn)
			}
		}
	}()
	t.Cleanup(func() {
		http3Server.Close()
		listener.Close()
	})
	dialer := udpPortDialer{base, M.SocksaddrFromNet(listener.Addr())}
	client, err := NewClientWithTLS(t.Context(), log.NewNOPFactory().Logger(), dialer,
		option.ServerOptions{Server: address.AddrString(), ServerPort: address.Port},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.com", Insecure: true},
		nil, ClientOptions{Version: 3, DisableVersionFallback: disableFallback})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client, accepted
}

func requireConnClosed(t *testing.T, conn *quic.Conn) {
	t.Helper()
	select {
	case <-conn.Context().Done():
	case <-time.After(3 * time.Second):
		t.Fatal("the QUIC connection stays open")
	}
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

// openTunnelLate opens a tunnel HTTP/3 does not open within wait.
func openTunnelLate(t *testing.T, client *Client, wait time.Duration) io.Closer {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	start := time.Now()
	stream, err := client.OpenTunnel(client.WithHTTP3FallbackTimeoutLx(ctx, wait), testTunnelRequest(t))
	if err != nil {
		t.Fatalf("no tunnel after %v: %v", time.Since(start), err)
	}
	if elapsed := time.Since(start); elapsed < wait || elapsed > 4*time.Second {
		t.Fatalf("the tunnel opened in %v", elapsed)
	}
	version, fallbacks := client.TunnelVersionLx(stream)
	if version != "h2" || len(fallbacks) != 1 || !errors.Is(fallbacks[0].Err, ErrHTTP3Unavailable) {
		t.Fatalf("version %s, fallbacks %v", version, fallbacks)
	}
	if client.http3Available() {
		t.Fatal("HTTP/3 is not remembered as broken")
	}
	return stream
}

func TestLXTunnelSilentAfterHandshakeFallsBack(t *testing.T) {
	for _, test := range []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"no answer to CONNECT", func(writer http.ResponseWriter, request *http.Request) {
			<-request.Context().Done()
		}},
		{"no SETTINGS", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			client, accepted := startTunnelServers(t, test.handler, false)
			// The second HTTP/3 attempt does not take the connection of the first.
			for attempt := range 2 {
				client.clearHTTP3Broken()
				openTunnelLate(t, client, 500*time.Millisecond).Close()
				select {
				case conn := <-accepted:
					requireConnClosed(t, conn)
				case <-time.After(3 * time.Second):
					t.Fatalf("attempt %d opened no QUIC connection of its own", attempt+1)
				}
			}
		})
	}
}

// A tunnel that shares the connection with a late one goes on; the connection
// closes with it.
func TestLXTunnelSurvivesLateNeighbour(t *testing.T) {
	var requests atomic.Int32
	client, accepted := startTunnelServers(t, func(writer http.ResponseWriter, request *http.Request) {
		if requests.Add(1) == 1 {
			writer.WriteHeader(http.StatusOK)
			writer.(http.Flusher).Flush()
			io.Copy(flushingWriter{writer}, request.Body)
			return
		}
		<-request.Context().Done()
	}, false)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	tunnel, err := client.OpenTunnel(ctx, testTunnelRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	defer tunnel.Close()
	conn := <-accepted
	defer openTunnelLate(t, client, 500*time.Millisecond).Close()
	if requests.Load() != 2 || len(accepted) != 0 {
		t.Fatal("the tunnels did not share the connection")
	}
	payload := []byte("still here")
	if _, err = tunnel.Write(payload); err != nil {
		t.Fatal(err)
	}
	echo := make([]byte, len(payload))
	if _, err = io.ReadFull(tunnel, echo); err != nil || string(echo) != string(payload) {
		t.Fatalf("echo %q: %v", echo, err)
	}
	if conn.Context().Err() != nil {
		t.Fatal("the connection closed under a tunnel")
	}
	tunnel.Close()
	requireConnClosed(t, conn)
}

type flushingWriter struct{ http.ResponseWriter }

func (w flushingWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.ResponseWriter.(http.Flusher).Flush()
	return n, err
}

// The end of the caller's own context is no verdict on the connection.
func TestLXTunnelCallerCancelKeepsConnection(t *testing.T) {
	client, accepted := startTunnelServers(t, func(writer http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
	}, false)
	for range 2 {
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(300*time.Millisecond, cancel)
		_, err := client.OpenTunnel(ctx, testTunnelRequest(t))
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
	if conn := <-accepted; len(accepted) != 0 || conn.Context().Err() != nil {
		t.Fatal("the connection was dropped")
	}
}

// Without a fallback the answer is waited for as long as the caller waits.
func TestLXTunnelLateAnswerWithoutFallback(t *testing.T) {
	const wait = 200 * time.Millisecond
	client, _ := startTunnelServers(t, func(writer http.ResponseWriter, request *http.Request) {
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
	client, _ := startTunnelServers(t, answerTunnel, false)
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

// An answer that has been read when the wait ends is good: the end of the wait
// breaks a read, not the stream.
func TestLXTunnelAnswerAtTheEndOfTheWait(t *testing.T) {
	client, _ := startTunnelServers(t, func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		io.Copy(flushingWriter{writer}, request.Body)
	}, false)
	impl := client.http3.(*http3ClientImpl)
	openCtx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	conn, stream, err := impl.openRequestStream(openCtx, true, false)
	if err != nil {
		t.Fatal(err)
	}
	defer impl.release(conn, false)
	defer stream.Close()
	release := impl.limitTunnelAnswerLx(openCtx, stream, true)
	err = stream.SendRequestHeader(&http.Request{
		Method: http.MethodConnect,
		Proto:  "connect-ip",
		URL:    &url.URL{Scheme: "https", Host: "example.com", Path: "/"},
		Host:   "example.com",
		Header: make(http.Header),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = stream.ReadResponse(); err != nil {
		t.Fatal(err)
	}
	<-openCtx.Done()
	if _, err = stream.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("the wait does not bound the stream: %v", err)
	}
	release()
	if _, err = stream.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err = io.ReadFull(stream, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
}
