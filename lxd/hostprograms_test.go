//go:build with_lxd

package lxd

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProgramsOnly(t *testing.T) {
	loopback := ListenAddress("127.0.0.1:9091")
	lan := ListenConfig{Address: []string{"127.0.0.1", "192.168.10.1", "fd00::1"}, Port: 9091}
	everywhere := ListenAddress("0.0.0.0:9091")
	named := ListenAddress("Router.lan:9091")
	for _, test := range []struct {
		name   string
		listen ListenConfig
		host   string
		origin []string
		want   int
	}{
		{"loopback", loopback, "127.0.0.1:9091", nil, http.StatusOK},
		{"loopback, another port of a forward", loopback, "127.0.0.1:18000", nil, http.StatusOK},
		{"another loopback address", loopback, "127.1.2.3:9091", nil, http.StatusOK},
		{"IPv6 loopback", loopback, "[::1]:9091", nil, http.StatusOK},
		{"IPv6 loopback without a port", loopback, "[::1]", nil, http.StatusOK},
		{"localhost", loopback, "localhost:9091", nil, http.StatusOK},
		{"localhost in capitals with a dot", loopback, "LOCALHOST.:9091", nil, http.StatusOK},
		{"no Host", loopback, "", nil, http.StatusOK},
		{"a name", loopback, "example.com:9091", nil, http.StatusForbidden},
		{"a name that starts with an address", loopback, "127.0.0.1.example.com:9091", nil, http.StatusForbidden},
		{"a name under localhost", loopback, "a.localhost:9091", nil, http.StatusForbidden},
		{"an address of a port forward", loopback, "192.168.10.1:18000", nil, http.StatusOK},
		{"an address without a port", loopback, "100.64.0.7", nil, http.StatusOK},
		{"an IPv6 address the daemon does not listen on", loopback, "[2001:db8::1]:9091", nil, http.StatusOK},
		{"an address with Origin", loopback, "192.168.10.1:9091", []string{"http://192.168.10.1:9091"}, http.StatusForbidden},
		{"a name of the LAN", lan, "router.lan:9091", nil, http.StatusForbidden},
		{"an address of api.listen", lan, "192.168.10.1:9091", nil, http.StatusOK},
		{"an IPv6 address of api.listen, another spelling", lan, "[FD00:0::1]:9091", nil, http.StatusOK},
		{"a name of api.listen", named, "router.LAN:9091", nil, http.StatusOK},
		{"all interfaces, an address", everywhere, "192.168.10.1:9091", nil, http.StatusOK},
		{"all interfaces, a name", everywhere, "example.com:9091", nil, http.StatusForbidden},
		{"no host in api.listen, an address", ListenAddress(":9091"), "10.0.0.1:9091", nil, http.StatusOK},
		{"Origin of a site", loopback, "127.0.0.1:9091", []string{"https://example.com"}, http.StatusForbidden},
		{"Origin null", loopback, "127.0.0.1:9091", []string{"null"}, http.StatusForbidden},
		{"empty Origin", loopback, "127.0.0.1:9091", []string{""}, http.StatusForbidden},
		{"Origin of the daemon itself", loopback, "127.0.0.1:9091", []string{"http://127.0.0.1:9091"}, http.StatusForbidden},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler := programsOnly(test.listen, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
			request := httptest.NewRequest(http.MethodPost, "/admin/apply", nil)
			request.Host = test.host
			for _, origin := range test.origin {
				request.Header.Add("Origin", origin)
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != test.want {
				t.Fatalf("status %d, want %d: %s", recorder.Code, test.want, recorder.Body)
			}
		})
	}
}
