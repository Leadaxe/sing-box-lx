package http

import (
	std_bufio "bufio"
	"context"
	"io"
	"net"
	"net/http"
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

// lx: SPEC 161 — the bound covers the CONNECT exchange only. An established
// tunnel must outlive it: the handshake context is cancelled on return and
// expires later, and neither may reach the connection.
func TestLXConnectHandshakeBoundLeavesTunnel(t *testing.T) {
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
			go func() {
				defer conn.Close()
				reader := std_bufio.NewReader(conn)
				request, readErr := http.ReadRequest(reader)
				if readErr != nil || request.Method != http.MethodConnect {
					return
				}
				_, _ = conn.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\n"))
				_, _ = io.Copy(conn, reader)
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
	conn, err := client.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddrHostPort("example.com", 443))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	time.Sleep(3 * handshakeTimeoutLx)
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	payload := []byte("after the bound")
	_, err = conn.Write(payload)
	if err != nil {
		t.Fatal("write through the tunnel after the bound: ", err)
	}
	echo := make([]byte, len(payload))
	_, err = io.ReadFull(conn, echo)
	if err != nil {
		t.Fatal("read through the tunnel after the bound: ", err)
	}
	if string(echo) != string(payload) {
		t.Fatalf("echo mismatch: %q", echo)
	}
}
