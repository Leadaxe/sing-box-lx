//go:build with_xhttp && with_quic

package v2rayxhttp

import (
	stdTLS "crypto/tls"
	"net"
	"testing"

	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/tls"
)

// SPEC 213 over HTTP/3, see checkStrictPadding.
func TestStrictPaddingServerHTTP3(t *testing.T) {
	certificate, _ := testCertificate(t)
	packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer packetConn.Close()
	handler := new(strictPaddingHandler)
	server := &http3.Server{
		TLSConfig: http3.ConfigureTLSConfig(&stdTLS.Config{Certificates: []stdTLS.Certificate{*certificate}}),
		Handler:   handler,
	}
	go server.Serve(packetConn)
	defer server.Close()
	checkStrictPadding(t, handler, packetConn.LocalAddr(), httpVersion3, func() tls.Config { return strictPaddingTLS(t, "h3") })
}
