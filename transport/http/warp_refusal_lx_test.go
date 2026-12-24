//go:build with_quic

package http

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/lx-test/warprefusal"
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
	for _, test := range []struct {
		name             string
		err              error
		answered, passed bool
	}{
		{"idle", &quic.IdleTimeoutError{}, false, false},
		{"handshake timeout", &quic.HandshakeTimeoutError{}, false, false},
		{"closed by the transport", &quic.TransportError{Remote: true}, true, false},
		{"our transport error", &quic.TransportError{}, false, false},
		{"end of the stream", E.Cause(io.EOF, "HTTP/3 CONNECT"), true, true},
		{"no answer to CONNECT", E.Cause1(ErrHTTP3Unavailable, errNoTunnelAnswerLx), false, false},
	} {
		if answered, passed := http3AnsweredLx(test.err); answered != test.answered || passed != test.passed {
			t.Errorf("%s: answered %v, passed %v", test.name, answered, passed)
		}
	}
}
