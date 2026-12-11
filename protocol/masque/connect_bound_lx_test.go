package masque

// lx: SPEC 108 — the CONNECT-IP exchange has a bound of its own. The QUIC
// handshake had one; the wait for the answer to CONNECT-IP had none, so a
// server that completed the handshake and never answered held the dial of the
// node for ever.
//
// These tests change connectExchangeTimeoutLx and so do not run in parallel:
// Go runs the parallel tests of the package only after them.

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/quic-go/quicvarint"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/masque"
	M "github.com/sagernet/sing/common/metadata"
)

const connectBoundTestURI = "https://example.com/.well-known/masque/ip/*/*/"

func setConnectExchangeTimeout(t *testing.T, timeout time.Duration) {
	t.Helper()
	old := connectExchangeTimeoutLx
	connectExchangeTimeoutLx = timeout
	t.Cleanup(func() { connectExchangeTimeoutLx = old })
}

func testServerCertificates(t *testing.T) []tls.Certificate {
	t.Helper()
	// httptest only lends its certificate.
	source := httptest.NewTLSServer(http.NotFoundHandler())
	certificates := source.TLS.Certificates
	source.Close()
	return certificates
}

// startH3ConnectIPServer serves HTTP/3 with datagrams on loopback UDP.
func startH3ConnectIPServer(t *testing.T, handler http.HandlerFunc) M.Socksaddr {
	t.Helper()
	packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http3.Server{
		TLSConfig:       http3.ConfigureTLSConfig(&tls.Config{Certificates: testServerCertificates(t)}),
		Handler:         handler,
		EnableDatagrams: true,
	}
	go server.Serve(packetConn)
	t.Cleanup(func() {
		_ = server.Close()
		_ = packetConn.Close()
	})
	return M.SocksaddrFromNet(packetConn.LocalAddr())
}

func newH3BoundTestOutbound(t *testing.T, server M.Socksaddr) *Outbound {
	t.Helper()
	outboundDialer, err := dialer.NewDefault(context.Background(), option.DialerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return &Outbound{
		logger:  discardLogger{},
		dialer:  outboundDialer,
		server:  server,
		profile: masque.ProfileStandard(),
		uri:     connectBoundTestURI,
		tlsConfig: &tls.Config{
			InsecureSkipVerify: true,
			NextProtos:         []string{http3.NextProtoH3},
			ServerName:         "example.com",
		},
		quicConfig: &quic.Config{EnableDatagrams: true, KeepAlivePeriod: 100 * time.Millisecond},
	}
}

// silentConnectHandler takes CONNECT-IP and says nothing until the client
// gives up.
func silentConnectHandler(requested chan<- struct{}) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		select {
		case requested <- struct{}{}:
		default:
		}
		<-request.Context().Done()
	}
}

func dialH3InBackground(ctx context.Context, o *Outbound) <-chan error {
	done := make(chan error, 1)
	go func() {
		closer, _, err := o.connectH3Once(ctx, 0)
		if closer != nil {
			_ = closer.Close()
		}
		done <- err
	}()
	return done
}

func TestH3ConnectExchangeBounded(t *testing.T) {
	setConnectExchangeTimeout(t, 300*time.Millisecond)
	requested := make(chan struct{}, 1)
	o := newH3BoundTestOutbound(t, startH3ConnectIPServer(t, silentConnectHandler(requested)))

	start := time.Now()
	done := dialH3InBackground(context.Background(), o)
	select {
	case <-requested:
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not receive CONNECT-IP")
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("the dial through a silent server succeeded")
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("want a deadline error, got %v", err)
		}
		if !strings.HasPrefix(err.Error(), "masque: no answer to CONNECT-IP within 300ms") {
			t.Fatalf("the error does not name the bound: %v", err)
		}
		if elapsed := time.Since(start); elapsed > 5*time.Second {
			t.Fatalf("the dial ended after %v, want about the bound", elapsed)
		}
		t.Log("error: ", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the CONNECT-IP exchange with a silent server is not bounded")
	}
}

// The caller's cancellation and an earlier deadline of the caller win, and
// their errors are not relabelled as the bound.
func TestH3ConnectExchangeHonoursCaller(t *testing.T) {
	setConnectExchangeTimeout(t, time.Minute)

	t.Run("earlier deadline", func(t *testing.T) {
		requested := make(chan struct{}, 1)
		o := newH3BoundTestOutbound(t, startH3ConnectIPServer(t, silentConnectHandler(requested)))
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		done := dialH3InBackground(ctx, o)
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("the dial through a silent server succeeded")
			}
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("want the caller's deadline, got %v", err)
			}
			if strings.Contains(err.Error(), "no answer to CONNECT-IP within") {
				t.Fatalf("the caller's deadline is reported as the bound: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the caller's deadline is not honoured")
		}
	})

	t.Run("cancel", func(t *testing.T) {
		requested := make(chan struct{}, 1)
		o := newH3BoundTestOutbound(t, startH3ConnectIPServer(t, silentConnectHandler(requested)))
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := dialH3InBackground(ctx, o)
		select {
		case <-requested:
		case <-time.After(10 * time.Second):
			t.Fatal("the server did not receive CONNECT-IP")
		}
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("want a cancellation, got %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the caller's cancellation is not honoured")
		}
	})
}

// A tunnel that came up within the bound outlives it: datagrams still flow
// once the bound would have fired several times over.
func TestH3ConnectExchangeBoundLeavesTunnel(t *testing.T) {
	bound := 300 * time.Millisecond
	setConnectExchangeTimeout(t, bound)
	sendNow := make(chan struct{})
	serverErr := make(chan error, 1)
	o := newH3BoundTestOutbound(t, startH3ConnectIPServer(t, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(http3.CapsuleProtocolHeader, "?1")
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		stream := writer.(http3.HTTPStreamer).HTTPStream()
		select {
		case <-sendNow:
		case <-request.Context().Done():
			serverErr <- errors.New("the server stream ended before the send")
			return
		}
		serverErr <- stream.SendDatagram(append(quicvarint.Append(nil, 0), testIPv4Packet()...))
		<-request.Context().Done()
	}))

	closer, ipConn, err := o.connectH3Once(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer closer.Close()
	time.Sleep(3 * bound)
	close(sendNow)
	if err = <-serverErr; err != nil {
		t.Fatal("server: ", err)
	}
	received := make(chan error, 1)
	go func() {
		_, readErr := ipConn.ReadPacket()
		received <- readErr
	}()
	select {
	case err = <-received:
		if err != nil {
			t.Fatal("read through the tunnel after the bound: ", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no datagram through the tunnel after the bound")
	}
}

// testIPv4Packet is a bare IPv4 header with a valid checksum.
func testIPv4Packet() []byte {
	packet := []byte{
		0x45, 0, 0, 20, 0, 0, 0, 0, 64, 17, 0, 0,
		10, 0, 0, 1, 172, 16, 0, 2,
	}
	var sum uint32
	for i := 0; i < len(packet); i += 2 {
		sum += uint32(packet[i])<<8 | uint32(packet[i+1])
	}
	for sum > 0xffff {
		sum = sum&0xffff + sum>>16
	}
	checksum := ^uint16(sum)
	packet[10], packet[11] = byte(checksum>>8), byte(checksum)
	return packet
}

// h2: the same exchange over TCP+TLS. A server that completes the TLS
// handshake and never answers CONNECT held the dial the same way.
func TestH2ConnectExchangeBounded(t *testing.T) {
	setConnectExchangeTimeout(t, 300*time.Millisecond)
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: testServerCertificates(t),
		NextProtos:   []string{"h2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	requested := make(chan struct{}, 1)
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer conn.Close()
				// Takes the preface, SETTINGS and CONNECT and says nothing.
				buffer := make([]byte, 4096)
				for {
					if _, readErr := conn.Read(buffer); readErr != nil {
						return
					}
					select {
					case requested <- struct{}{}:
					default:
					}
				}
			}()
		}
	}()

	prepared, _ := prepared(t, true)
	h2TLSClient, err := buildH2TLSClient(context.Background(), discardLogger{}, option.MASQUEOutboundOptions{}, prepared.ServerName, prepared)
	if err != nil {
		t.Fatal(err)
	}
	outboundDialer, err := dialer.NewDefault(context.Background(), option.DialerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	o := &Outbound{
		logger:      discardLogger{},
		dialer:      outboundDialer,
		server:      M.SocksaddrFromNet(listener.Addr()),
		profile:     masque.ProfileCloudflare(),
		uri:         connectBoundTestURI,
		tlsConfig:   prepared,
		h2TLSClient: h2TLSClient,
	}

	start := time.Now()
	done := make(chan error, 1)
	go func() {
		closer, _, dialErr := o.connectH2Once(context.Background())
		if closer != nil {
			_ = closer.Close()
		}
		done <- dialErr
	}()
	select {
	case <-requested:
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not receive CONNECT")
	}
	select {
	case err = <-done:
		if err == nil {
			t.Fatal("the dial through a silent server succeeded")
		}
		if !strings.HasPrefix(err.Error(), "masque: no answer to CONNECT-IP within 300ms") {
			t.Fatalf("the error does not name the bound: %v", err)
		}
		if elapsed := time.Since(start); elapsed > 5*time.Second {
			t.Fatalf("the dial ended after %v, want about the bound", elapsed)
		}
		t.Log("error: ", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the h2 CONNECT-IP exchange with a silent server is not bounded")
	}
}

// cloudflare + auto with h2 remembered: h2 is refused (no TCP listener on the
// port), so h3 is tried with the fallback timer off (there is nothing left to
// fall back to). h3 is silent after the handshake; the bound ends the leg and
// the error carries both causes. On the first attempt (h3 first) the 3 s
// fallback timer already cancels a silent h3 leg.
func TestAutoConnectExchangeBoundedWhenH2Fails(t *testing.T) {
	setConnectExchangeTimeout(t, 500*time.Millisecond)
	requested := make(chan struct{}, 1)
	o := newH3BoundTestOutbound(t, startH3ConnectIPServer(t, silentConnectHandler(requested)))
	o.profile = masque.ProfileCloudflare()
	o.autoMode = true
	o.autoH3Delay = 100 * time.Millisecond
	prepared, _ := prepared(t, true)
	h2TLSClient, err := buildH2TLSClient(context.Background(), discardLogger{}, option.MASQUEOutboundOptions{}, prepared.ServerName, prepared)
	if err != nil {
		t.Fatal(err)
	}
	o.h2TLSClient = h2TLSClient

	done := make(chan error, 1)
	go func() {
		closer, _, network, connectErr := o.connect(context.Background(), "h2")
		if closer != nil {
			_ = closer.Close()
		}
		if connectErr == nil {
			connectErr = errors.New("came up on " + network)
		}
		done <- connectErr
	}()
	select {
	case err = <-done:
		if !strings.Contains(err.Error(), "no answer to CONNECT-IP within 500ms") {
			t.Fatalf("want the h3 leg ended by the bound, got %v", err)
		}
		t.Log("error: ", err)
	case <-time.After(10 * time.Second):
		t.Fatal("auto waits for a silent h3 leg without a bound")
	}
}
