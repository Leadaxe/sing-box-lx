//go:build with_lx_command

package daemon

import (
	"context"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The probe transport refuses a response whose headers outgrow its bound, and
// takes one that stays under it, over HTTP/1.1 and HTTP/2.
func TestProbeTransportBoundsResponseHeaders(t *testing.T) {
	for _, http2 := range []bool{false, true} {
		t.Run(map[bool]string{false: "HTTP/1.1", true: "HTTP/2"}[http2], func(t *testing.T) {
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				size := 32 << 10
				if request.URL.Path == "/huge" {
					size = 2 * probeMaxResponseHeaderBytes
				}
				writer.Header().Set("Location", "http://example.invalid/"+strings.Repeat("a", size))
				writer.WriteHeader(http.StatusNoContent)
			}))
			server.EnableHTTP2 = http2
			if http2 {
				server.StartTLS()
			} else {
				server.Start()
			}
			defer server.Close()

			var dialer net.Dialer
			transport, release, err := newProbeTransport(context.Background(), dialer.DialContext)
			defer release()
			if err != nil {
				t.Fatal(err)
			}
			if http2 {
				transport.TLSClientConfig.RootCAs = x509.NewCertPool()
				transport.TLSClientConfig.RootCAs.AddCert(server.Certificate())
			}
			client := &http.Client{
				Transport: transport,
				CheckRedirect: func(*http.Request, []*http.Request) error {
					return http.ErrUseLastResponse
				},
			}

			response, err := client.Get(server.URL + "/fits")
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			if length := len(response.Header.Get("Location")); length < 32<<10 {
				t.Fatalf("Location of %d bytes", length)
			}
			if (response.ProtoMajor == 2) != http2 {
				t.Fatalf("answered over %s", response.Proto)
			}

			response, err = client.Get(server.URL + "/huge")
			if err == nil {
				response.Body.Close()
				t.Fatalf("accepted %d bytes of Location", len(response.Header.Get("Location")))
			}
		})
	}
}
