package http

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 161 — a proxy that accepts TCP and never answers CONNECT must not
// park DialContext for ever. The caller's context carries no deadline, as the
// connection manager's does not.
func TestLXConnectHandshakeBounded(t *testing.T) {
	old := handshakeTimeoutLx
	handshakeTimeoutLx = 300 * time.Millisecond
	t.Cleanup(func() { handshakeTimeoutLx = old })

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			// Reads the request, says nothing, keeps the socket open.
			go func() {
				defer conn.Close()
				_, _ = io.Copy(io.Discard, conn)
			}()
		}
	}()

	client, err := NewClient(ClientOptions{
		Server:  M.SocksaddrFromNet(listener.Addr()),
		Version: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		conn, dialErr := client.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddrHostPort("example.com", 443))
		if conn != nil {
			conn.Close()
		}
		done <- dialErr
	}()
	select {
	case dialErr := <-done:
		if dialErr == nil {
			t.Fatal("the dial through a silent proxy succeeded")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the dial through a silent proxy is not bounded")
	}
}
