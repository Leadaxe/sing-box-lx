//go:build with_quic

package http

import (
	"context"
	stdtls "crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 161 — CONNECT over HTTP/3. The QUIC handshake has a bound of its
// own; the CONNECT exchange on the stream had none, so a proxy that completes
// the handshake and never answers parked DialContext for ever.

func startHTTP3ConnectProxy(t *testing.T, handler http.HandlerFunc) http3Client {
	return startHTTP3ConnectProxyVia(t, handler, nil)
}

func startHTTP3ConnectProxyVia(t *testing.T, handler http.HandlerFunc, dialer N.Dialer) http3Client {
	t.Helper()
	// httptest only lends its certificate.
	certSource := httptest.NewTLSServer(http.NotFoundHandler())
	certificates := certSource.TLS.Certificates
	certSource.Close()
	packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http3.Server{
		TLSConfig: http3.ConfigureTLSConfig(&stdtls.Config{Certificates: certificates}),
		Handler:   handler,
	}
	go server.Serve(packetConn)
	t.Cleanup(func() {
		server.Close()
		packetConn.Close()
	})
	address := packetConn.LocalAddr().String()
	tlsConfig, err := tls.NewSTDClient(context.Background(), log.NewNOPFactory().Logger(), address, option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "example.com", // in the httptest certificate
		Insecure:   true,
		ALPN:       []string{http3.NextProtoH3},
	})
	if err != nil {
		t.Fatal(err)
	}
	client, err := newHTTP3Client(ClientOptions{
		Server:    M.ParseSocksaddr(address),
		TLSConfig: tlsConfig,
		RawDialer: dialer,
	}, "", &atomic.Bool{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

func TestLXConnectHandshakeBoundedHTTP3(t *testing.T) {
	old := handshakeTimeoutLx
	handshakeTimeoutLx = 300 * time.Millisecond
	t.Cleanup(func() { handshakeTimeoutLx = old })

	requested := make(chan struct{}, 1)
	client := startHTTP3ConnectProxy(t, func(writer http.ResponseWriter, request *http.Request) {
		// Takes the CONNECT and says nothing.
		requested <- struct{}{}
		<-request.Context().Done()
	})
	done := make(chan error, 1)
	go func() {
		conn, dialErr := client.DialContext(context.Background(), M.ParseSocksaddrHostPort("example.com", 443))
		if conn != nil {
			conn.Close()
		}
		done <- dialErr
	}()
	select {
	case <-requested:
	case <-time.After(10 * time.Second):
		t.Fatal("the proxy did not receive CONNECT")
	}
	select {
	case dialErr := <-done:
		if dialErr == nil {
			t.Fatal("the dial through a silent proxy succeeded")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the dial through a silent HTTP/3 proxy is not bounded")
	}
}

func TestLXConnectHandshakeBoundLeavesTunnelHTTP3(t *testing.T) {
	old := handshakeTimeoutLx
	handshakeTimeoutLx = 300 * time.Millisecond
	t.Cleanup(func() { handshakeTimeoutLx = old })

	client := startHTTP3ConnectProxy(t, func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodConnect {
			writer.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		buffer := make([]byte, 1024)
		for {
			n, readErr := request.Body.Read(buffer)
			if n > 0 {
				if _, writeErr := writer.Write(buffer[:n]); writeErr != nil {
					return
				}
				writer.(http.Flusher).Flush()
			}
			if readErr != nil {
				return
			}
		}
	})
	conn, err := client.DialContext(context.Background(), M.ParseSocksaddrHostPort("example.com", 443))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	time.Sleep(3 * handshakeTimeoutLx)
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	payload := []byte("after the bound")
	if _, err = conn.Write(payload); err != nil {
		t.Fatal("write through the tunnel after the bound: ", err)
	}
	echo := make([]byte, len(payload))
	if _, err = io.ReadFull(conn, echo); err != nil {
		t.Fatal("read through the tunnel after the bound: ", err)
	}
	if string(echo) != string(payload) {
		t.Fatalf("echo mismatch: %q", echo)
	}
}

// The bound starts once the QUIC connection is there: the dial of the shared
// session (a detour) gets no deadline of ours. Upstream bounds the open by
// C.TCPConnectTimeout itself when it may fall back to HTTP/2; that one is
// longer than the bound set here.
func TestLXConnectHandshakeBoundSparesDialHTTP3(t *testing.T) {
	old := handshakeTimeoutLx
	handshakeTimeoutLx = 300 * time.Millisecond
	t.Cleanup(func() { handshakeTimeoutLx = old })

	dialer := &deadlineRecordingDialer{Dialer: N.SystemDialer}
	client := startHTTP3ConnectProxyVia(t, func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		<-request.Context().Done()
	}, dialer)
	conn, err := client.DialContext(context.Background(), M.ParseSocksaddrHostPort("example.com", 443))
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if shortest := time.Duration(dialer.shortest.Load()); dialer.dials.Load() == 0 || dialer.sawDeadline.Load() && shortest <= handshakeTimeoutLx {
		t.Fatalf("dials %d, the bound on the dial context: %v", dialer.dials.Load(), shortest)
	}
}
