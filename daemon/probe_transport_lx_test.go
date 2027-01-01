//go:build with_lx_command

package daemon

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The probe transport refuses a response whose headers outgrow its bound, and
// takes one that stays under it.
func TestProbeTransportBoundsResponseHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		size := 1 << 10
		if request.URL.Path == "/huge" {
			size = 2 * probeMaxResponseHeaderBytes
		}
		writer.Header().Set("Location", "http://example.invalid/"+strings.Repeat("a", size))
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	var dialer net.Dialer
	transport, release, err := newProbeTransport(context.Background(), dialer.DialContext)
	defer release()
	if err != nil {
		t.Fatal(err)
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
	if length := len(response.Header.Get("Location")); length < 1<<10 {
		t.Fatalf("Location of %d bytes", length)
	}

	response, err = client.Get(server.URL + "/huge")
	if err == nil {
		response.Body.Close()
		t.Fatalf("accepted %d bytes of Location", len(response.Header.Get("Location")))
	}
}
