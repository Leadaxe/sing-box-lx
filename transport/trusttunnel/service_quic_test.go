//go:build with_quic

package trusttunnel

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
)

func TestHTTP3(t *testing.T) {
	runEndToEnd(t, ProtocolHTTP3)
}

// An answer whose headers outgrow the bound of the session is refused before
// they are kept; one under it still tells what the server said.
func TestHTTP3ResponseHeaderBound(t *testing.T) {
	serverTLS, clientTLS := newTestTLS(t)
	packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer packetConn.Close()
	server := &http3.Server{
		TLSConfig: http3.ConfigureTLSConfig(serverTLS.config),
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			size := chromeMaxHeaderListSize / 2
			if strings.HasPrefix(request.Host, "huge.") {
				size = 2 * chromeMaxHeaderListSize
			}
			writer.Header().Set("X-Warning", "301 - "+strings.Repeat("w", size))
			writer.WriteHeader(http.StatusBadGateway)
		}),
	}
	go server.Serve(packetConn)
	defer server.Close()

	target := &testServer{address: M.SocksaddrFromNet(packetConn.LocalAddr()), client: clientTLS}
	client := target.newClient(t, ProtocolHTTP3, testPassword, &testDialer{}, nil)
	for host, answered := range map[string]bool{"fits.example": true, "huge.example": false} {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		conn, err := client.DialContext(ctx, M.ParseSocksaddrHostPort(host, 80))
		cancel()
		if err == nil {
			conn.Close()
			t.Fatalf("%s: connected", host)
		}
		var statusError *StatusError
		if errors.As(err, &statusError) != answered {
			t.Errorf("%s: %d bytes of error, a server answer: %v", host, len(err.Error()), !answered)
		}
		if errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s: %v", host, err)
		}
	}
}

func TestStreamClosedErrorHTTP3(t *testing.T) {
	for _, testCase := range []struct {
		err      error
		expected error
	}{
		{&http3.Error{Remote: true, ErrorCode: http3.ErrCodeNoError}, io.EOF},
		{E.Cause(&http3.Error{ErrorCode: http3.ErrCodeRequestCanceled}, "read"), net.ErrClosed},
		{&quic.StreamError{ErrorCode: quic.StreamErrorCode(http3.ErrCodeRequestCanceled)}, net.ErrClosed},
		{&http3.Error{Remote: true, ErrorCode: http3.ErrCodeFrameError}, nil},
		{&http3.Error{Remote: true, ErrorCode: errorCodeAuthenticationRequired}, nil},
	} {
		if got := streamClosedError(testCase.err); got != testCase.expected {
			t.Errorf("%v: got %v, want %v", testCase.err, got, testCase.expected)
		}
	}
}

// A refusal of the credentials closes the session even when it comes as a
// stream error on a live connection; a plain stream reset does not.
func TestAuthenticationRefusalClosesSession(t *testing.T) {
	for _, testCase := range []struct {
		code    http3.ErrCode
		refused bool
	}{
		{errorCodeAuthenticationRequired, true},
		{http3.ErrCodeInternalError, false},
	} {
		client, conn := newScriptedClient(t, func(context.Context) error {
			return &http3.Error{Remote: true, ErrorCode: testCase.code}
		})
		_, err := client.DialContext(context.Background(), M.ParseSocksaddr("192.0.2.2:80"))
		if err == nil || IsAuthenticationRequired(err) != testCase.refused || conn.alive() == testCase.refused {
			t.Errorf("code %#x: %v, session alive: %v", uint64(testCase.code), err, conn.alive())
		}
	}
}
