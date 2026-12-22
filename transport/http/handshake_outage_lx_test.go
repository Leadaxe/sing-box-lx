package http

import (
	std_bufio "bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/net/http2"
)

// lx: SPEC 161 — the failure modes of the CONNECT exchange the 1.14 line
// covered (protocol/http/handshake_lx_test.go there), in the 1.15 form: the
// bound is a context deadline, so its expiry is context.DeadlineExceeded, and a
// failed HTTP/1.1 exchange closes the socket to the proxy.

const outageTarget = "198.51.100.42:443"

// startOutageProxy serves one HTTP/1.1 CONNECT per accepted socket with answer
// and reports, per socket, how the socket ended: nil once the client closed it.
func startOutageProxy(t *testing.T, answer func(conn net.Conn, reader *std_bufio.Reader) error) (M.Socksaddr, <-chan struct{}, <-chan error) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	requested := make(chan struct{}, 64)
	peerDone := make(chan error, 64)
	var access sync.Mutex
	var peers []net.Conn
	t.Cleanup(func() {
		listener.Close()
		access.Lock()
		for _, peer := range peers {
			peer.Close()
		}
		access.Unlock()
	})
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			access.Lock()
			peers = append(peers, conn)
			access.Unlock()
			go func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
				reader := std_bufio.NewReader(conn)
				request, readErr := http.ReadRequest(reader)
				if readErr != nil {
					peerDone <- readErr
					return
				}
				if request.Method != http.MethodConnect || request.Host != outageTarget {
					peerDone <- errors.New("invalid CONNECT request")
					return
				}
				requested <- struct{}{}
				peerDone <- answer(conn, reader)
			}()
		}
	}()
	return M.SocksaddrFromNet(listener.Addr()), requested, peerDone
}

// discardUntilClosed answers with prefix and then waits for the client to
// close the socket; a socket held open past the read deadline is an error.
func discardUntilClosed(prefix string) func(conn net.Conn, reader *std_bufio.Reader) error {
	return func(conn net.Conn, reader *std_bufio.Reader) error {
		if prefix != "" {
			if _, err := io.WriteString(conn, prefix); err != nil {
				return err
			}
		}
		_, err := io.Copy(io.Discard, reader)
		return err
	}
}

func newOutageClient(t *testing.T, server M.Socksaddr) *Client {
	t.Helper()
	client, err := NewClient(ClientOptions{Server: server, Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

type outageResult struct {
	conn    net.Conn
	err     error
	elapsed time.Duration
}

func dialOutage(ctx context.Context, client *Client) <-chan outageResult {
	result := make(chan outageResult, 1)
	go func() {
		start := time.Now()
		conn, err := client.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr(outageTarget))
		result <- outageResult{conn, err, time.Since(start)}
	}()
	return result
}

func awaitOutage(t *testing.T, requested <-chan struct{}, result <-chan outageResult, limit time.Duration) outageResult {
	t.Helper()
	select {
	case <-requested:
	case <-time.After(5 * time.Second):
		t.Fatal("the proxy did not receive CONNECT")
	}
	select {
	case response := <-result:
		return response
	case <-time.After(limit):
		t.Fatal("CONNECT did not finish within ", limit)
		return outageResult{}
	}
}

func requireFailedAndReleased(t *testing.T, response outageResult, peerDone <-chan error) {
	t.Helper()
	if response.conn != nil {
		response.conn.Close()
		t.Fatal("a failed exchange returned a connection")
	}
	if response.err == nil {
		t.Fatal("a failed exchange returned no error")
	}
	select {
	case err := <-peerDone:
		if err != nil {
			t.Fatal("the socket to the proxy was not closed cleanly: ", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the socket to the proxy was kept after the exchange failed")
	}
}

func shortenHandshakeBound(t *testing.T, bound time.Duration) {
	old := handshakeTimeoutLx
	handshakeTimeoutLx = bound
	t.Cleanup(func() { handshakeTimeoutLx = old })
}

// A proxy that starts the response and stops in the middle of the header: the
// bound ends the exchange, and the error is the deadline, not a parse error.
func TestLXConnectOutagePartialResponse(t *testing.T) {
	shortenHandshakeBound(t, 300*time.Millisecond)
	server, requested, peerDone := startOutageProxy(t, discardUntilClosed("HTTP/1.1 200 Connection Established\r\nX-Incomplete:"))
	response := awaitOutage(t, requested, dialOutage(context.Background(), newOutageClient(t, server)), 5*time.Second)
	if !errors.Is(response.err, context.DeadlineExceeded) {
		t.Fatal("expected the bound's deadline, got: ", response.err)
	}
	requireFailedAndReleased(t, response, peerDone)
}

// A 503 from the proxy comes back at once with its status, not as a timeout.
func TestLXConnectOutage503(t *testing.T) {
	shortenHandshakeBound(t, 5*time.Second)
	server, requested, peerDone := startOutageProxy(t, discardUntilClosed("HTTP/1.1 503 Service Unavailable\r\nContent-Length: 0\r\n\r\n"))
	response := awaitOutage(t, requested, dialOutage(context.Background(), newOutageClient(t, server)), 3*time.Second)
	if errors.Is(response.err, context.DeadlineExceeded) || response.err == nil || !strings.Contains(response.err.Error(), "503 Service Unavailable") {
		t.Fatal("expected the proxy's 503, got: ", response.err)
	}
	requireFailedAndReleased(t, response, peerDone)
}

// The caller cancels while the proxy is silent: the dial returns at once with
// the caller's cancellation.
func TestLXConnectOutageCallerCancel(t *testing.T) {
	shortenHandshakeBound(t, 5*time.Second)
	server, requested, peerDone := startOutageProxy(t, discardUntilClosed(""))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := dialOutage(ctx, newOutageClient(t, server))
	select {
	case <-requested:
	case <-time.After(5 * time.Second):
		t.Fatal("the proxy did not receive CONNECT")
	}
	cancel()
	var response outageResult
	select {
	case response = <-result:
	case <-time.After(2 * time.Second):
		t.Fatal("the dial did not return after the caller cancelled")
	}
	if !errors.Is(response.err, context.Canceled) {
		t.Fatal("the caller's cancellation was lost: ", response.err)
	}
	requireFailedAndReleased(t, response, peerDone)
}

// A caller deadline earlier than the bound wins.
func TestLXConnectOutageCallerDeadlineFirst(t *testing.T) {
	shortenHandshakeBound(t, 5*time.Second)
	server, requested, peerDone := startOutageProxy(t, discardUntilClosed(""))
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	response := awaitOutage(t, requested, dialOutage(ctx, newOutageClient(t, server)), 3*time.Second)
	if !errors.Is(response.err, context.DeadlineExceeded) || response.elapsed >= 2*time.Second {
		t.Fatal("the caller's deadline did not end the exchange: ", response.err, " after ", response.elapsed)
	}
	requireFailedAndReleased(t, response, peerDone)
}

// Tunnel bytes that came together with the 200 survive the bound, and the
// tunnel keeps working after it.
func TestLXConnectOutageBufferedBytesSurvive(t *testing.T) {
	shortenHandshakeBound(t, 300*time.Millisecond)
	server, requested, _ := startOutageProxy(t, func(conn net.Conn, reader *std_bufio.Reader) error {
		if _, err := io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\nhello"); err != nil {
			return err
		}
		_, err := io.Copy(conn, reader)
		return err
	})
	response := awaitOutage(t, requested, dialOutage(context.Background(), newOutageClient(t, server)), 5*time.Second)
	if response.err != nil {
		t.Fatal(response.err)
	}
	conn := response.conn
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	greeting := make([]byte, 5)
	if _, err := io.ReadFull(conn, greeting); err != nil || string(greeting) != "hello" {
		t.Fatalf("buffered tunnel bytes: %q, %v", greeting, err)
	}
	time.Sleep(2 * handshakeTimeoutLx)
	if _, err := io.WriteString(conn, "alive"); err != nil {
		t.Fatal("the tunnel was closed after the handshake: ", err)
	}
	if _, err := io.ReadFull(conn, greeting); err != nil || string(greeting) != "alive" {
		t.Fatalf("tunnel echo after the bound: %q, %v", greeting, err)
	}
}

// The proxy answers right around the expiry of the bound. Whichever side
// wins, the caller gets a working tunnel with its buffered bytes or the
// deadline and no connection, never a closed tunnel.
func TestLXConnectOutageBoundRace(t *testing.T) {
	const bound = 20 * time.Millisecond
	shortenHandshakeBound(t, bound)
	var delay atomic.Int64
	delay.Store(int64(bound - 4*time.Millisecond))
	server, _, _ := startOutageProxy(t, func(conn net.Conn, reader *std_bufio.Reader) error {
		time.Sleep(time.Duration(delay.Add(int64(125 * time.Microsecond))))
		if _, err := io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\nhello"); err != nil {
			return nil
		}
		_, _ = io.Copy(conn, reader)
		return nil
	})
	client := newOutageClient(t, server)
	var (
		group    sync.WaitGroup
		tunnels  atomic.Int32
		timeouts atomic.Int32
		failures = make(chan string, 64)
	)
	report := func(message string) {
		select {
		case failures <- message:
		default:
		}
	}
	for range 64 {
		group.Add(1)
		go func() {
			defer group.Done()
			conn, err := client.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr(outageTarget))
			if err != nil {
				if conn != nil {
					report("an error returned together with a connection")
				}
				if !errors.Is(err, context.DeadlineExceeded) {
					report("unexpected error: " + err.Error())
				}
				timeouts.Add(1)
				return
			}
			defer conn.Close()
			tunnels.Add(1)
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			greeting := make([]byte, 5)
			if _, err = io.ReadFull(conn, greeting); err != nil || string(greeting) != "hello" {
				report("a returned tunnel lost its buffered bytes or was closed by the bound")
				return
			}
			time.Sleep(2 * bound)
			if _, err = io.WriteString(conn, "alive"); err != nil {
				report("a returned tunnel was closed after the handshake: " + err.Error())
				return
			}
			if _, err = io.ReadFull(conn, greeting); err != nil || string(greeting) != "alive" {
				report("a returned tunnel stopped echoing after the bound")
			}
		}()
	}
	group.Wait()
	close(failures)
	for message := range failures {
		t.Error(message)
	}
	if tunnels.Load()+timeouts.Load() != 64 {
		t.Fatalf("tunnels %d + timeouts %d != 64", tunnels.Load(), timeouts.Load())
	}
}

// --- HTTP/2 ---------------------------------------------------------------------

// startHTTP2ConnectProxy is an HTTP/2 proxy over TLS on loopback (net/http
// serves plain CONNECT on HTTP/2) and a client that negotiates h2 with it.
func startHTTP2ConnectProxy(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	return startHTTP2ConnectProxyVia(t, N.SystemDialer, handler)
}

func startHTTP2ConnectProxyVia(t *testing.T, dialer N.Dialer, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)
	return newHTTP2Client(t, dialer, M.ParseSocksaddr(server.Listener.Addr().String()))
}

func newHTTP2Client(t *testing.T, dialer N.Dialer, address M.Socksaddr) *Client {
	t.Helper()
	client, err := NewClientWithTLS(context.Background(), log.NewNOPFactory().Logger(), dialer,
		option.ServerOptions{Server: address.AddrString(), ServerPort: address.Port},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.com", Insecure: true, ALPN: []string{http2.NextProtoTLS}},
		nil, ClientOptions{Version: 2, DisableVersionFallback: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

// A proxy that takes the HTTP/2 CONNECT stream and never answers: the bound
// ends the dial with its deadline; the stream is cancelled (the session stays).
func TestLXConnectHandshakeBoundedHTTP2(t *testing.T) {
	shortenHandshakeBound(t, 300*time.Millisecond)
	requested := make(chan struct{}, 1)
	streamGone := make(chan struct{}, 1)
	client := startHTTP2ConnectProxy(t, func(writer http.ResponseWriter, request *http.Request) {
		requested <- struct{}{}
		<-request.Context().Done()
		streamGone <- struct{}{}
	})
	response := awaitOutage(t, requested, dialOutage(context.Background(), client), 5*time.Second)
	if response.conn != nil {
		response.conn.Close()
		t.Fatal("a failed exchange returned a connection")
	}
	if !errors.Is(response.err, context.DeadlineExceeded) {
		t.Fatal("expected the bound's deadline, got: ", response.err)
	}
	select {
	case <-streamGone:
	case <-time.After(2 * time.Second):
		t.Fatal("the CONNECT stream was kept after the exchange failed")
	}
}

// An HTTP/2 tunnel outlives the bound.
func TestLXConnectHandshakeBoundLeavesTunnelHTTP2(t *testing.T) {
	shortenHandshakeBound(t, 300*time.Millisecond)
	client := startHTTP2ConnectProxy(t, func(writer http.ResponseWriter, request *http.Request) {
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
	conn, err := client.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr(outageTarget))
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

// deadlineRecordingDialer records whether the context of each dial to the
// proxy carries a deadline.
type deadlineRecordingDialer struct {
	N.Dialer
	sawDeadline atomic.Bool
	dials       atomic.Int32
	// shortest remaining time of a dial deadline, in nanoseconds; 0 = none
	shortest atomic.Int64
}

func (d *deadlineRecordingDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	d.dials.Add(1)
	if deadline, hasDeadline := ctx.Deadline(); hasDeadline {
		d.sawDeadline.Store(true)
		remaining := int64(time.Until(deadline))
		if current := d.shortest.Load(); current == 0 || remaining < current {
			d.shortest.Store(remaining)
		}
	}
	return d.Dialer.DialContext(ctx, network, destination)
}

// The bound covers the exchange only: the dial to the proxy (a detour) gets
// the caller's context without a deadline of ours.
func TestLXConnectHandshakeBoundSparesDial(t *testing.T) {
	shortenHandshakeBound(t, 300*time.Millisecond)
	server, requested, _ := startOutageProxy(t, func(conn net.Conn, reader *std_bufio.Reader) error {
		if _, err := io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			return err
		}
		_, err := io.Copy(conn, reader)
		return err
	})
	dialer := &deadlineRecordingDialer{Dialer: N.SystemDialer}
	client, err := NewClient(ClientOptions{Server: server, Version: 1, Dialer: dialer})
	if err != nil {
		t.Fatal(err)
	}
	response := awaitOutage(t, requested, dialOutage(context.Background(), client), 5*time.Second)
	if response.err != nil {
		t.Fatal(response.err)
	}
	response.conn.Close()
	if dialer.dials.Load() == 0 || dialer.sawDeadline.Load() {
		t.Fatalf("dials %d, a deadline on the dial context: %v", dialer.dials.Load(), dialer.sawDeadline.Load())
	}
}

// Over HTTP/2 too the bound starts once the connection to the proxy is there: a
// dial slower than the bound is not cut by it.
func TestLXConnectHandshakeBoundSparesDialHTTP2(t *testing.T) {
	shortenHandshakeBound(t, 300*time.Millisecond)
	client := startHTTP2ConnectProxyVia(t, slowDialer{N.SystemDialer, 3 * handshakeTimeoutLx}, func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		<-request.Context().Done()
	})
	conn, err := client.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr(outageTarget))
	if err != nil {
		t.Fatal("the bound of the exchange cut the dial: ", err)
	}
	conn.Close()
}

type slowDialer struct {
	N.Dialer
	delay time.Duration
}

func (d slowDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	select {
	case <-time.After(d.delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return d.Dialer.DialContext(ctx, network, destination)
}

// A proxy that finishes TLS and then never sends its HTTP/2 SETTINGS: the first
// CONNECT ends at the bound, and so does the next one, which waits for SETTINGS.
func TestLXConnectOutageHTTP2NoSettings(t *testing.T) {
	shortenHandshakeBound(t, 300*time.Millisecond)
	template := httptest.NewUnstartedServer(nil)
	template.EnableHTTP2 = true
	template.StartTLS()
	certificates := template.TLS.Certificates
	template.Close()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: certificates, NextProtos: []string{http2.NextProtoTLS}})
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
				_, _ = io.Copy(io.Discard, conn)
			}()
		}
	}()
	client := newHTTP2Client(t, N.SystemDialer, M.SocksaddrFromNet(listener.Addr()))
	for i := range 2 {
		select {
		case response := <-dialOutage(context.Background(), client):
			if !errors.Is(response.err, context.DeadlineExceeded) {
				t.Fatalf("CONNECT %d: expected the bound's deadline, got: %v", i, response.err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("CONNECT %d through a proxy without SETTINGS is not bounded", i)
		}
	}
}
