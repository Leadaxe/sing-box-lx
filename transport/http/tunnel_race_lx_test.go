//go:build with_quic

package http

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 110 §15, G12 — HTTP/2 starts next to an HTTP/3 that is late, and
// the first answer wins.

const raceWaitLx = 400 * time.Millisecond

// tcpWatchDialer keeps the TCP connections of the client. With mute set they
// lead to a server that accepts and says nothing.
type tcpWatchDialer struct {
	N.Dialer
	mute   M.Socksaddr
	access sync.Mutex
	conns  []*watchedConn
}

type watchedConn struct {
	net.Conn
	closeOnce sync.Once
	closed    chan struct{}
}

func (c *watchedConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return c.Conn.Close()
}

func (d *tcpWatchDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if N.NetworkName(network) != N.NetworkTCP {
		return d.Dialer.DialContext(ctx, network, destination)
	}
	if d.mute.IsValid() {
		destination = d.mute
	}
	conn, err := d.Dialer.DialContext(ctx, network, destination)
	if err != nil {
		return nil, err
	}
	watched := &watchedConn{Conn: conn, closed: make(chan struct{})}
	d.access.Lock()
	d.conns = append(d.conns, watched)
	d.access.Unlock()
	return watched, nil
}

func (d *tcpWatchDialer) dialed() []*watchedConn {
	d.access.Lock()
	defer d.access.Unlock()
	return append([]*watchedConn(nil), d.conns...)
}

func (d *tcpWatchDialer) requireClosed(t *testing.T, count int) {
	t.Helper()
	conns := d.dialed()
	if len(conns) != count {
		t.Fatalf("%d TCP connections, want %d", len(conns), count)
	}
	for _, conn := range conns {
		select {
		case <-conn.closed:
		case <-time.After(3 * time.Second):
			t.Fatal("the TCP connection of HTTP/2 stays open")
		}
	}
}

func muteTCPServer(t *testing.T) M.Socksaddr {
	t.Helper()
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
			t.Cleanup(func() { conn.Close() })
		}
	}()
	return M.SocksaddrFromNet(listener.Addr())
}

func answerTunnelAfter(delay time.Duration) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		select {
		case <-time.After(delay):
			answerTunnel(writer, request)
		case <-request.Context().Done():
		}
	}
}

func neverAnswerTunnel(writer http.ResponseWriter, request *http.Request) {
	<-request.Context().Done()
}

func openTunnelRacing(t *testing.T, client *Client, limit time.Duration) (io.ReadWriteCloser, time.Duration, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	start := time.Now()
	stream, err := client.OpenTunnel(client.WithTunnelRaceLx(ctx, raceWaitLx, nil), testTunnelRequest(t))
	return stream, time.Since(start), err
}

func requireVersion(t *testing.T, client *Client, stream io.ReadWriteCloser, want string) {
	t.Helper()
	if version, _ := client.TunnelVersionLx(stream); version != want {
		t.Fatalf("version %s, want %s", version, want)
	}
}

func requireNoHTTP3State(t *testing.T, client *Client) {
	t.Helper()
	impl := client.http3.(*http3ClientImpl)
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		impl.access.Lock()
		clean := impl.conn == nil && impl.dial == nil && len(impl.draining) == 0
		impl.access.Unlock()
		if clean {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the HTTP/3 client still holds a connection")
		}
	}
}

func requireOpen(t *testing.T, conn *quic.Conn) {
	t.Helper()
	select {
	case <-conn.Context().Done():
		t.Fatal("the QUIC connection of the tunnel closed")
	case <-time.After(300 * time.Millisecond):
	}
}

// HTTP/3 answers after the wait while HTTP/2 is still in its handshake.
func TestLXTunnelRaceLateHTTP3Wins(t *testing.T) {
	dialer := &tcpWatchDialer{Dialer: N.SystemDialer, mute: muteTCPServer(t)}
	client, accepted := startTunnelServersVia(t, answerTunnelAfter(2*raceWaitLx), answerTunnel, false, dialer)
	stream, elapsed, err := openTunnelRacing(t, client, 5*time.Second)
	if err != nil {
		t.Fatalf("no tunnel in %v: %v", elapsed, err)
	}
	defer stream.Close()
	requireVersion(t, client, stream, "h3")
	dialer.requireClosed(t, 1)
	requireOpen(t, <-accepted)
	if !client.http3Available() || client.HTTP3FailureLx() != nil {
		t.Fatal("a victory of HTTP/3 left a failure behind")
	}
}

// HTTP/3 answers after the wait while HTTP/2 waits for the answer to its
// request: the pooled connection of HTTP/2 closes too.
func TestLXTunnelRaceClosesOpenHTTP2(t *testing.T) {
	dialer := &tcpWatchDialer{Dialer: N.SystemDialer}
	client, _ := startTunnelServersVia(t, answerTunnelAfter(2*raceWaitLx), neverAnswerTunnel, false, dialer)
	stream, _, err := openTunnelRacing(t, client, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	requireVersion(t, client, stream, "h3")
	dialer.requireClosed(t, 1)
}

// HTTP/3 stays silent, HTTP/2 answers.
func TestLXTunnelRaceHTTP2Wins(t *testing.T) {
	for _, test := range []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"no answer to CONNECT", neverAnswerTunnel},
		{"no SETTINGS", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			client, accepted := startTunnelServers(t, test.handler, false)
			stream, elapsed, err := openTunnelRacing(t, client, 5*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			requireVersion(t, client, stream, "h2")
			if elapsed < raceWaitLx || elapsed > raceWaitLx+time.Second {
				t.Fatalf("the tunnel opened in %v", elapsed)
			}
			requireConnClosed(t, <-accepted)
			requireNoHTTP3State(t, client)
			failure := client.HTTP3FailureLx()
			if failure == nil || !errors.Is(failure.Err, ErrHTTP3Unavailable) || !strings.Contains(failure.Err.Error(), "no answer in 400ms") {
				t.Fatalf("HTTP/3 failure %v", failure)
			}
			if client.http3Available() {
				t.Fatal("HTTP/3 is not remembered as broken")
			}
		})
	}
}

// Neither version answers: the attempt ends in time and leaves nothing.
func TestLXTunnelRaceBothSilent(t *testing.T) {
	const limit = 3 * raceWaitLx
	dialer := &tcpWatchDialer{Dialer: N.SystemDialer, mute: muteTCPServer(t)}
	client, accepted := startTunnelServersVia(t, neverAnswerTunnel, answerTunnel, false, dialer)
	stream, elapsed, err := openTunnelRacing(t, client, limit)
	if err == nil {
		stream.Close()
		t.Fatal("a tunnel through silent servers")
	}
	if !errors.Is(err, context.DeadlineExceeded) || elapsed < limit || elapsed > limit+time.Second {
		t.Fatalf("%v after %v", err, elapsed)
	}
	requireConnClosed(t, <-accepted)
	requireNoHTTP3State(t, client)
	dialer.requireClosed(t, 1)
	if client.HTTP3FailureLx() == nil {
		t.Fatal("no HTTP/3 failure for the status")
	}
}

// A failure of HTTP/2 does not end the attempt while HTTP/3 is running.
func TestLXTunnelRaceOutlivesHTTP2Failure(t *testing.T) {
	refused, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	refused.Close()
	dialer := &tcpWatchDialer{Dialer: N.SystemDialer, mute: M.SocksaddrFromNet(refused.Addr())}
	client, _ := startTunnelServersVia(t, answerTunnelAfter(2*raceWaitLx), answerTunnel, false, dialer)
	stream, _, err := openTunnelRacing(t, client, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	requireVersion(t, client, stream, "h3")
}

// The lower versions run inside the caller's func while HTTP/3 is running: it
// may open them again, and HTTP/3 goes on meanwhile.
func TestLXTunnelRaceLowerFunc(t *testing.T) {
	client, accepted := startTunnelServers(t, neverAnswerTunnel, false)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	calls := 0
	stream, err := client.OpenTunnel(client.WithTunnelRaceLx(ctx, raceWaitLx, func(ctx context.Context, open func(ctx context.Context) error) error {
		calls++
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if open(cancelled) == nil {
			t.Error("a tunnel from a cancelled opening")
		}
		return open(ctx)
	}), testTunnelRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	requireVersion(t, client, stream, "h2")
	if calls != 1 || len(accepted) != 1 {
		t.Fatalf("%d calls, %d QUIC connections", calls, len(accepted))
	}
}

// On a working network HTTP/2 is not started.
func TestLXTunnelRaceHealthyHTTP3Alone(t *testing.T) {
	dialer := &tcpWatchDialer{Dialer: N.SystemDialer}
	client, _ := startTunnelServersVia(t, answerTunnelAfter(raceWaitLx/2), answerTunnel, false, dialer)
	stream, _, err := openTunnelRacing(t, client, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	requireVersion(t, client, stream, "h3")
	time.Sleep(raceWaitLx)
	dialer.requireClosed(t, 0)
}

// Without a fallback HTTP/3 is waited for alone, as before.
func TestLXTunnelRaceNotWithoutFallback(t *testing.T) {
	dialer := &tcpWatchDialer{Dialer: N.SystemDialer}
	client, _ := startTunnelServersVia(t, answerTunnelAfter(2*raceWaitLx), answerTunnel, true, dialer)
	stream, _, err := openTunnelRacing(t, client, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	requireVersion(t, client, stream, "h3")
	dialer.requireClosed(t, 0)
}

// A cancel by the caller within the wait is no verdict on the connection.
func TestLXTunnelRaceCallerCancel(t *testing.T) {
	client, accepted := startTunnelServers(t, neverAnswerTunnel, false)
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(raceWaitLx/2, cancel)
	_, err := client.OpenTunnel(client.WithTunnelRaceLx(ctx, raceWaitLx, nil), testTunnelRequest(t))
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	requireOpen(t, <-accepted)
	if client.HTTP3FailureLx() != nil || !client.http3Available() {
		t.Fatal("a cancel is remembered as a failure of HTTP/3")
	}
}

// A network change cancels the opening and then resets the client: the failure
// of an HTTP/3 whose connection the reset has closed is not remembered.
func TestLXTunnelRaceCancelledFailureForgotten(t *testing.T) {
	for _, isWARP := range []bool{false, true} { // G13 changes nothing here
		t.Run(strconv.FormatBool(isWARP), func(t *testing.T) { testCancelledFailureForgotten(t, isWARP) })
	}
}

func testCancelledFailureForgotten(t *testing.T, isWARP bool) {
	client, accepted := startTunnelServers(t, nil, false)
	client.SetWARPLx(isWARP)
	for range 20 {
		ctx, cancel := context.WithCancel(t.Context())
		opened := make(chan error, 1)
		go func() {
			_, err := client.OpenTunnel(client.WithTunnelRaceLx(ctx, 5*time.Second, nil), testTunnelRequest(t))
			opened <- err
		}()
		<-accepted
		time.Sleep(20 * time.Millisecond)
		cancel()
		client.ResetConnections()
		if err := <-opened; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if !client.http3Available() || client.HTTP3FailureLx() != nil {
			t.Fatal("the failure of the old network is remembered")
		}
	}
}

// An opening whose time is up says nothing about HTTP/3.
func TestLXTunnelRaceExpired(t *testing.T) {
	dialer := &tcpWatchDialer{Dialer: N.SystemDialer}
	client, accepted := startTunnelServersVia(t, answerTunnel, answerTunnel, false, dialer)
	for range 20 {
		_, _, err := openTunnelRacing(t, client, -time.Second)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
		if !client.http3Available() || client.HTTP3FailureLx() != nil {
			t.Fatal("an expired opening is remembered as a failure of HTTP/3")
		}
	}
	if len(accepted) != 0 || len(dialer.dialed()) != 0 {
		t.Fatal("an expired opening has dialed")
	}
}

// A connection the wait has ended on is retired before its stream is released:
// an opening that comes at that moment does not take it.
func TestLXLateConnectionNotTakenAgain(t *testing.T) {
	client, accepted := startTunnelServers(t, neverAnswerTunnel, false)
	impl := client.http3.(*http3ClientImpl)
	opened := make(chan error, 1)
	go func() {
		ctx := client.WithHTTP3FallbackTimeoutLx(t.Context(), raceWaitLx)
		_, err := impl.OpenTunnel(ctx, testTunnelRequest(t))
		opened <- err
	}()
	<-accepted
	time.Sleep(raceWaitLx / 2)
	impl.access.Lock()
	late := impl.conn
	time.Sleep(raceWaitLx) // the late opening waits for the lock first
	acquired := make(chan *http3Conn, 1)
	go func() {
		conn, err := impl.acquire(t.Context())
		if err != nil {
			t.Error(err)
		}
		acquired <- conn
	}()
	time.Sleep(100 * time.Millisecond)
	// Taken again at once, the lock goes over to its waiters strictly in turn.
	impl.access.Unlock()
	impl.access.Lock()
	time.Sleep(100 * time.Millisecond)
	impl.access.Unlock()
	if err := <-opened; !errors.Is(err, ErrHTTP3Unavailable) {
		t.Fatal(err)
	}
	conn := <-acquired
	defer impl.release(conn, false)
	if conn == late {
		t.Fatal("the late connection took another request")
	}
}
