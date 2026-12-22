//go:build with_quic

package trusttunnel

import (
	"context"
	"io"
	"net"
	"testing"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
)

func TestHTTP3(t *testing.T) {
	runEndToEnd(t, ProtocolHTTP3)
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
