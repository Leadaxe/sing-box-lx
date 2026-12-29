//go:build with_lxd

package lxd

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// programsOnly is the gate of a daemon without a secret and without mTLS
// (SPEC 218 §3): it serves programs and refuses requests of web pages. A page
// is told by the Origin header, which a browser adds to its requests and
// programs do not, and by a Host that is not an address of this daemon.
//
// Host may be a loopback address, localhost or a host of api.listen. A daemon
// on all interfaces (0.0.0.0, ::) does not know which of its addresses the
// client used, perhaps through a port forward, so any IP address passes there;
// a name does not.
func programsOnly(listen ListenConfig, next http.Handler) http.Handler {
	names := map[string]bool{"localhost": true, "": true} // "": HTTP/1.0 without Host
	anyAddress := false
	for _, address := range listen.Addresses() {
		name, ip := requestHost(address)
		if ip.IsUnspecified() || name == "" {
			anyAddress = true
		}
		names[name] = true
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if len(request.Header.Values("Origin")) > 0 {
			writeJSON(writer, http.StatusForbidden, map[string]any{"error": "requests of web pages (an Origin header) are not served without api.secret"})
			return
		}
		name, ip := requestHost(request.Host)
		if !names[name] && !ip.IsLoopback() && !(anyAddress && ip.IsValid()) {
			writeJSON(writer, http.StatusForbidden, map[string]any{"error": "Host " + name + " is not an address of this daemon: use the address from api.listen, or set api.secret in daemon.json"})
			return
		}
		next.ServeHTTP(writer, request)
	})
}

// requestHost is the host of a "host[:port]" in one spelling, and its address
// when it is one.
func requestHost(hostPort string) (string, netip.Addr) {
	host := hostPort
	if split, _, err := net.SplitHostPort(hostPort); err == nil {
		host = split
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.WithZone("").Unmap()
		return ip.String(), ip
	}
	return strings.ToLower(strings.TrimSuffix(host, ".")), netip.Addr{}
}
