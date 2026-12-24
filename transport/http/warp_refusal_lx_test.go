//go:build with_quic

package http

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxdatagram"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/lx-test/warprefusal"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 110 §15, G13 — a refusal of WARP. The waits are either far longer
// than a test may last or as good as none: what runs when is set by
// events of the servers, not by the speed of the machine.

const (
	refusalText  = "WARP refused the registration: it is deleted, or the key is not its own: "
	neverLx      = time.Hour
	atOnceLx     = time.Millisecond
	registration = quic.ApplicationErrorCode(registrationStaleLx)
)

func openWARPTunnel(t *testing.T, client *Client, wait time.Duration) (io.ReadWriteCloser, error) {
	t.Helper()
	client.SetWARPLx(true)
	return openTunnelWaiting(t, client, wait)
}

func openTunnelWaiting(t *testing.T, client *Client, wait time.Duration) (io.ReadWriteCloser, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*neverLx)
	defer cancel()
	stream, err := client.OpenTunnel(client.WithTunnelRaceLx(ctx, wait, nil), testTunnelRequest(t))
	if err == nil {
		t.Cleanup(func() { stream.Close() })
	}
	return stream, err
}

// refusingHTTP2 sends the TCP of the client to a server that refuses its
// certificate.
func refusingHTTP2(t *testing.T, onAccept func()) *tcpWatchDialer {
	t.Helper()
	source := httptest.NewTLSServer(http.NotFoundHandler()) // lends its certificate
	certificate := source.TLS.Certificates[0]
	source.Close()
	listener, err := warprefusal.ListenAlert(certificate, warprefusal.CertificateUnknown, onAccept)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	return &tcpWatchDialer{Dialer: N.SystemDialer, mute: M.SocksaddrFromNet(listener.Addr())}
}

func requireRefused(t *testing.T, err error, cause string) {
	t.Helper()
	if !errors.Is(err, ErrRegistrationRefusedLx) || !strings.HasPrefix(err.Error(), refusalText) ||
		!strings.Contains(err.Error(), cause) || strings.Contains(err.Error(), "HTTP/3 unavailable") {
		t.Fatalf("error %v", err)
	}
}

func requireBroken(t *testing.T, client *Client, want bool) {
	t.Helper()
	if broken := client.http3Broken.Load() != 0; broken != want {
		t.Fatalf("HTTP/3 remembered as broken: %v", broken)
	}
}

// closeOnRequest is a handler whose connection the test closes once CONNECT has
// come. The connections are taken from accepted in the order they were made.
func closeOnRequest(code quic.ApplicationErrorCode, reason string) (http.HandlerFunc, func(accepted <-chan *quic.Conn)) {
	requested := make(chan struct{}, 8)
	return func(writer http.ResponseWriter, request *http.Request) {
			requested <- struct{}{}
			<-request.Context().Done()
		}, func(accepted <-chan *quic.Conn) {
			for range requested {
				(<-accepted).CloseWithError(code, reason)
			}
		}
}

func closeOnAccept(code quic.ApplicationErrorCode, reason string) (http.HandlerFunc, func(accepted <-chan *quic.Conn)) {
	return nil, func(accepted <-chan *quic.Conn) {
		for conn := range accepted {
			conn.CloseWithError(code, reason)
		}
	}
}

// A refused registration over HTTP/3 ends the attempt, whatever moment it comes
// at: HTTP/2 is not dialed, and HTTP/3 is not to blame.
func TestLXWARPRefusedOverHTTP3(t *testing.T) {
	for _, form := range []struct {
		name  string
		build func(code quic.ApplicationErrorCode, reason string) (http.HandlerFunc, func(<-chan *quic.Conn))
	}{{"before CONNECT", closeOnAccept}, {"after CONNECT", closeOnRequest}} {
		for _, disableFallback := range []bool{false, true} {
			t.Run(fmt.Sprint(form.name, ", no fallback ", disableFallback), func(t *testing.T) {
				handler, serve := form.build(registration, "registration-stale")
				dialer := &tcpWatchDialer{Dialer: N.SystemDialer}
				client, accepted := startTunnelServersVia(t, handler, answerTunnel, disableFallback, dialer)
				go serve(accepted)
				client.http3Backoff.Store(int64(time.Minute)) // of older failures
				for range 3 {
					_, err := openWARPTunnel(t, client, neverLx)
					requireRefused(t, err, "registration-stale")
				}
				dialer.requireClosed(t, 0)
				requireBroken(t, client, false)
				if client.HTTP3FailureLx() != nil {
					t.Fatal("the refusal is written as a failure of HTTP/3")
				}
			})
		}
	}
}

// HTTP/2 alone: version 2, or HTTP/3 remembered as broken.
func TestLXWARPRefusedOverHTTP2(t *testing.T) {
	client, accepted := startTunnelServersVia(t, answerTunnel, answerTunnel, false, refusingHTTP2(t, nil))
	client.http3Broken.Store(time.Now().Add(neverLx).UnixNano())
	_, err := openWARPTunnel(t, client, neverLx)
	requireRefused(t, err, "remote error: tls: unknown certificate")
	requireBroken(t, client, true)
	if len(accepted) != 0 {
		t.Fatal("HTTP/3 was tried")
	}
}

// Both versions are running, HTTP/2 brings the refusal: a silent HTTP/3 is not
// waited for.
func TestLXWARPRefusedOverHTTP2NextToHTTP3(t *testing.T) {
	client, accepted := startTunnelServersVia(t, neverAnswerTunnel, answerTunnel, false, refusingHTTP2(t, nil))
	_, err := openWARPTunnel(t, client, 300*time.Millisecond)
	requireRefused(t, err, "remote error: tls: unknown certificate")
	requireBroken(t, client, true) // by its silence
	requireNoHTTP3State(t, client)
	for len(accepted) > 0 {
		requireConnClosed(t, <-accepted)
	}
	if failure := client.HTTP3FailureLx(); failure == nil || !strings.Contains(failure.Err.Error(), "no answer in 300ms") {
		t.Fatalf("HTTP/3 failure %v", failure)
	}
}

// Both versions are running, HTTP/3 brings the refusal.
func TestLXWARPRefusedOverHTTP3NextToHTTP2(t *testing.T) {
	requested := make(chan struct{})
	dialer := &tcpWatchDialer{Dialer: N.SystemDialer}
	client, accepted := startTunnelServersVia(t, neverAnswerTunnel, func(writer http.ResponseWriter, request *http.Request) {
		close(requested)
		<-request.Context().Done()
	}, false, dialer)
	go func() {
		<-requested
		(<-accepted).CloseWithError(registration, "registration-stale")
	}()
	_, err := openWARPTunnel(t, client, atOnceLx)
	requireRefused(t, err, "registration-stale")
	requireBroken(t, client, false)
	dialer.requireClosed(t, 1)
}

// Any other answer of the server over HTTP/3 leads to HTTP/2 at once, and the
// next attempt begins with HTTP/3 again.
func TestLXWARPAnswerLeadsToHTTP2(t *testing.T) {
	status := func(code int) func() (http.HandlerFunc, func(<-chan *quic.Conn)) {
		return func() (http.HandlerFunc, func(<-chan *quic.Conn)) {
			return func(writer http.ResponseWriter, request *http.Request) { writer.WriteHeader(code) }, nil
		}
	}
	for _, test := range []struct {
		name   string
		server func() (http.HandlerFunc, func(<-chan *quic.Conn))
		cause  string
	}{
		{"403", status(http.StatusForbidden), "unexpected status: 403 Forbidden"},
		{"407", status(http.StatusProxyAuthRequired), "authentication required"},
		{"503", status(http.StatusServiceUnavailable), "unexpected status: 503 Service Unavailable"},
		{"closed before CONNECT", func() (http.HandlerFunc, func(<-chan *quic.Conn)) { return closeOnAccept(0x42, "overloaded") }, "overloaded"},
		{"closed after CONNECT", func() (http.HandlerFunc, func(<-chan *quic.Conn)) { return closeOnRequest(0x42, "overloaded") }, "overloaded"},
		{"stream reset", func() (http.HandlerFunc, func(<-chan *quic.Conn)) {
			return func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, nil
		}, "HTTP/3 CONNECT: "},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler, serve := test.server()
			client, accepted := startTunnelServers(t, handler, false)
			conns := make(chan *quic.Conn, 8)
			seen := make(chan *quic.Conn, 8)
			go func() {
				for conn := range accepted {
					seen <- conn
					conns <- conn
				}
			}()
			if serve != nil {
				go serve(conns)
			}
			for range 2 {
				stream, err := openWARPTunnel(t, client, neverLx)
				if err != nil {
					t.Fatal(err)
				}
				requireVersion(t, client, stream, "h2")
				requireBroken(t, client, false)
				if failure := client.HTTP3FailureLx(); failure == nil || !strings.Contains(failure.Err.Error(), test.cause) {
					t.Fatalf("HTTP/3 failure %v", failure)
				}
				requireConnClosed(t, <-seen) // a connection of its own for each attempt
				requireNoHTTP3State(t, client)
			}
		})
	}
}

// Both versions answer with an error: the one of HTTP/2 goes up.
func TestLXWARPBothAnswer(t *testing.T) {
	client, _ := startTunnelServersVia(t,
		func(writer http.ResponseWriter, request *http.Request) { writer.WriteHeader(http.StatusForbidden) },
		func(writer http.ResponseWriter, request *http.Request) { writer.WriteHeader(http.StatusNotFound) },
		false, N.SystemDialer)
	_, err := openWARPTunnel(t, client, neverLx)
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatal(err)
	}
	requireBroken(t, client, false)
}

type noUDPDialer struct{ N.Dialer }

func (d noUDPDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if N.NetworkName(network) == N.NetworkUDP {
		return nil, E.New("network is unreachable")
	}
	return d.Dialer.DialContext(ctx, network, destination)
}

// Without an answer HTTP/3 is remembered as before.
func TestLXWARPNoAnswerIsRemembered(t *testing.T) {
	for _, test := range []struct {
		name   string
		dialer N.Dialer
		wait   time.Duration
	}{
		{"network failure", noUDPDialer{N.SystemDialer}, neverLx},
		{"silence", N.SystemDialer, atOnceLx},
	} {
		t.Run(test.name, func(t *testing.T) {
			client, _ := startTunnelServersVia(t, neverAnswerTunnel, answerTunnel, false, test.dialer)
			stream, err := openWARPTunnel(t, client, test.wait)
			if err != nil {
				t.Fatal(err)
			}
			requireVersion(t, client, stream, "h2")
			requireBroken(t, client, true)
		})
	}
}

// Without a fallback an answer over HTTP/3 stays the end of the attempt.
func TestLXWARPAnswerWithoutFallback(t *testing.T) {
	dialer := &tcpWatchDialer{Dialer: N.SystemDialer}
	client, _ := startTunnelServersVia(t, func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusForbidden)
	}, answerTunnel, true, dialer)
	_, err := openWARPTunnel(t, client, neverLx)
	if err == nil || err.Error() != "unexpected status: 403 Forbidden" {
		t.Fatal(err)
	}
	dialer.requireClosed(t, 0)
}

// A server that is not WARP: everything as before G13.
func TestLXRefusalOfOtherServers(t *testing.T) {
	t.Run("status", func(t *testing.T) {
		dialer := &tcpWatchDialer{Dialer: N.SystemDialer}
		client, _ := startTunnelServersVia(t, func(writer http.ResponseWriter, request *http.Request) {
			writer.WriteHeader(http.StatusForbidden)
		}, answerTunnel, false, dialer)
		_, err := openTunnelWaiting(t, client, neverLx)
		if err == nil || err.Error() != "unexpected status: 403 Forbidden" {
			t.Fatal(err)
		}
		dialer.requireClosed(t, 0)
	})
	t.Run("the code of WARP", func(t *testing.T) {
		handler, serve := closeOnAccept(registration, "registration-stale")
		client, accepted := startTunnelServers(t, handler, false)
		go serve(accepted)
		stream, err := openTunnelWaiting(t, client, neverLx)
		if err != nil {
			t.Fatal(err)
		}
		requireVersion(t, client, stream, "h2")
		requireBroken(t, client, true)
	})
	t.Run("the alert of WARP", func(t *testing.T) {
		client, _ := startTunnelServersVia(t, answerTunnel, answerTunnel, false, refusingHTTP2(t, nil))
		client.http3Broken.Store(time.Now().Add(neverLx).UnixNano())
		_, err := openTunnelWaiting(t, client, neverLx)
		if err == nil || err.Error() != "remote error: tls: unknown certificate" {
			t.Fatal(err)
		}
	})
}

type testAlert uint8

func (a testAlert) Error() string { return fmt.Sprint("tls: alert ", uint8(a)) }

func TestLXWARPRefusalForms(t *testing.T) {
	client := &Client{warpLx: true}
	stale := &quic.ApplicationError{Remote: true, ErrorCode: registration, ErrorMessage: "registration-stale"}
	alert := func(code uint8) error { return &net.OpError{Op: "remote error", Err: testAlert(code)} }
	for _, test := range []struct {
		name string
		err  error
		want bool
	}{
		{"QUIC", E.Cause1(ErrHTTP3Unavailable, stale), true},
		{"a frame cut", E.Cause(fmt.Errorf("http3: parsing frame failed: %w", stale), "HTTP/3 CONNECT"), true},
		{"another code", &quic.ApplicationError{Remote: true, ErrorCode: 0x100, ErrorMessage: "registration-stale"}, false},
		{"our own close", &quic.ApplicationError{ErrorCode: registration}, false},
		{"alert 46", alert(46), true},
		{"alert 42", alert(42), false},
		{"alert 46 in the handshake", client.tlsHandshakeFailedLx(alert(46)), false},
		{"alert 46 of ours", &net.OpError{Op: "local error", Err: testAlert(46)}, false},
		{"the text alone", errors.New("remote error: tls: unknown certificate"), false},
	} {
		err := client.RefusalLx(test.err)
		if errors.Is(err, ErrRegistrationRefusedLx) != test.want {
			t.Errorf("%s: %v", test.name, err)
		}
		if test.want {
			requireRefused(t, err, "")
		} else if err != test.err {
			t.Errorf("%s: the error is replaced", test.name)
		}
		if again := client.RefusalLx(err); again != err {
			t.Errorf("%s: named twice: %v", test.name, again)
		}
	}
	closed := func(err error) error { return errors.Join(quic.ErrTransportClosed, err) }
	for _, test := range []struct {
		name     string
		err      error
		answered bool
	}{
		{"idle", &quic.IdleTimeoutError{}, false},
		{"handshake timeout", &quic.HandshakeTimeoutError{}, false},
		{"refused in the handshake", E.Cause1(ErrHTTP3Unavailable, dialFailedLx(&quic.TransportError{Remote: true})), false},
		{"refused right after the handshake", E.Cause1(ErrHTTP3Unavailable, dialFailedLx(stale)), true},
		{"closed by the transport", E.Cause1(ErrHTTP3Unavailable, &quic.TransportError{Remote: true}), true},
		{"our transport error", &quic.TransportError{}, false},
		{"end of the stream", E.Cause(io.EOF, "HTTP/3 CONNECT"), true},
		{"end of the socket", E.Cause(closed(io.EOF), "HTTP/3 CONNECT"), false},
		{"the QUIC under the socket", closed(stale), false},
		{"no answer to CONNECT", E.Cause1(ErrHTTP3Unavailable, errNoTunnelAnswerLx), false},
	} {
		if answered := http3AnsweredLx(test.err); answered != test.answered {
			t.Errorf("%s: answered %v", test.name, answered)
		}
	}
	if err := client.RefusalLx(closed(stale)); errors.Is(err, ErrRegistrationRefusedLx) {
		t.Error("the refusal of the QUIC under the socket is taken for ours")
	}
}

// socketDialer opens the UDP sockets of the client through a carrier, as a detour
// does. A socket ends once ended is closed.
type socketDialer struct {
	N.Dialer
	udpServer M.Socksaddr   // when set, instead of the one that was asked for
	ended     chan struct{} // nil: never
	sockets   []*carriedSocket
}

func (d *socketDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	isUDP := N.NetworkName(network) == N.NetworkUDP
	if isUDP && d.udpServer.IsValid() {
		destination = d.udpServer
	}
	conn, err := d.Dialer.DialContext(ctx, network, destination)
	if err != nil || !isUDP {
		return conn, err
	}
	if record := adapter.CarrierRecordFromContext(ctx); record != nil {
		record.Type, record.Tag = "socks", "carrier"
	}
	socket := &carriedSocket{conn: conn, packets: make(chan []byte), closed: make(chan struct{}), ended: d.ended}
	go socket.receive()
	d.sockets = append(d.sockets, socket)
	return socket, nil
}

// carriedSocket gives io.EOF at its end, as a datagram conn in a stream does.
type carriedSocket struct {
	conn      net.Conn // not embedded: the guard would see a kernel socket
	packets   chan []byte
	closed    chan struct{}
	closeOnce sync.Once
	ended     chan struct{}
	firstSize atomic.Int64 // of what was written first
}

func (c *carriedSocket) receive() {
	for {
		packet := make([]byte, 2048)
		n, err := c.conn.Read(packet)
		if err != nil {
			return
		}
		select {
		case c.packets <- packet[:n]:
		case <-c.closed:
			return
		}
	}
}

func (c *carriedSocket) Read(p []byte) (int, error) {
	select {
	case packet := <-c.packets:
		return copy(p, packet), nil
	case <-c.ended:
		return 0, io.EOF
	case <-c.closed:
		return 0, net.ErrClosed
	}
}

func (c *carriedSocket) Write(p []byte) (int, error) {
	c.firstSize.CompareAndSwap(0, int64(len(p)))
	return c.conn.Write(p)
}

func (c *carriedSocket) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return c.conn.Close()
}

func (c *carriedSocket) LocalAddr() net.Addr              { return c.conn.LocalAddr() }
func (c *carriedSocket) RemoteAddr() net.Addr             { return c.conn.RemoteAddr() }
func (c *carriedSocket) SetDeadline(time.Time) error      { return nil }
func (c *carriedSocket) SetReadDeadline(time.Time) error  { return nil }
func (c *carriedSocket) SetWriteDeadline(time.Time) error { return nil }
func (c *carriedSocket) NeedAdditionalReadDeadline() bool { return true }

func sniffGuardDialer(base N.Dialer) N.Dialer {
	guard := lxsniffguard.New(lxsniffguard.Config{
		Policy: option.LXSniffGuardResolved{QUIC: option.LXSniffGuardSectionResolved{
			Method:      option.LXSniffGuardQUICDecoy,
			DetourTypes: map[string]string{"socks": option.LXSniffGuardClean},
		}},
		Nodes:    map[string]lxsniffguard.NodeInfo{"warp": {Type: "masque-client", SNIMismatch: true}},
		Carriers: map[string]lxsniffguard.CarrierInfo{"carrier": {Type: "socks"}},
	})
	// As the endpoint wraps its dialer.
	return lxdatagram.ReadDeadlineDialer(lxdatagram.Dialer(lxsniffguard.ContextWith(context.Background(), guard), "warp", base, nil))
}

// What may come from somebody else than the server is no answer: the end of the
// socket before and after the handshake, a close in the middle of it. HTTP/3 is
// remembered as broken, and lx.sniff_guard counts a failure of the path: its next
// handshake begins with the decoy byte. An answer of the server gives neither.
func TestLXWARPOnlyServerAnswers(t *testing.T) {
	forbidden := func(writer http.ResponseWriter, request *http.Request) { writer.WriteHeader(http.StatusForbidden) }
	for _, test := range []struct {
		name     string
		prepare  func(t *testing.T, dialer *socketDialer) http.HandlerFunc
		answered bool
	}{
		{"the socket ends before the handshake", func(t *testing.T, dialer *socketDialer) http.HandlerFunc {
			dialer.ended = make(chan struct{})
			close(dialer.ended)
			return forbidden
		}, false},
		{"the socket ends after CONNECT", func(t *testing.T, dialer *socketDialer) http.HandlerFunc {
			dialer.ended = make(chan struct{})
			var once sync.Once
			return func(writer http.ResponseWriter, request *http.Request) {
				once.Do(func() { close(dialer.ended) })
				<-request.Context().Done()
			}
		}, false},
		{"closed in the handshake", func(t *testing.T, dialer *socketDialer) http.HandlerFunc {
			source := httptest.NewTLSServer(http.NotFoundHandler()) // lends its certificate
			certificates := source.TLS.Certificates
			source.Close()
			listener, err := quic.ListenAddr("127.0.0.1:0", &tls.Config{Certificates: certificates, NextProtos: []string{"other"}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { listener.Close() })
			dialer.udpServer = M.SocksaddrFromNet(listener.Addr())
			return forbidden
		}, false},
		{"403", func(t *testing.T, dialer *socketDialer) http.HandlerFunc { return forbidden }, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			dialer := &socketDialer{Dialer: N.SystemDialer}
			handler := test.prepare(t, dialer)
			client, _ := startTunnelServersVia(t, handler, answerTunnel, false, sniffGuardDialer(dialer))
			for range 2 {
				client.clearHTTP3Broken()
				stream, err := openWARPTunnel(t, client, neverLx)
				if err != nil {
					t.Fatal(err)
				}
				requireVersion(t, client, stream, "h2")
				requireBroken(t, client, !test.answered)
			}
			if len(dialer.sockets) != 2 {
				t.Fatalf("%d sockets", len(dialer.sockets))
			}
			if protected := dialer.sockets[1].firstSize.Load() < 1200; protected == test.answered {
				t.Fatalf("the second handshake goes with protection: %v", protected)
			}
		})
	}
}

type refusingDetour struct{ N.Dialer }

func (refusingDetour) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, E.Cause1(ErrRegistrationRefusedLx, errors.New("remote error: tls: unknown certificate"))
}

// The registration of a WARP node in the detour is not ours.
func TestLXWARPRefusalOfDetour(t *testing.T) {
	client, _ := startTunnelServersVia(t, answerTunnel, answerTunnel, false, refusingDetour{})
	for _, wait := range []time.Duration{neverLx, atOnceLx} {
		client.clearHTTP3Broken()
		_, err := openWARPTunnel(t, client, wait)
		if err == nil || errors.Is(err, ErrRegistrationRefusedLx) || !strings.Contains(err.Error(), refusalText) {
			t.Fatal(err)
		}
		requireBroken(t, client, true)
	}
}
