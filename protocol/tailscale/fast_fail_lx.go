//go:build with_tailscale

package tailscale

import (
	"net/netip"
)

// lx: SPEC 187 — the routes lx.fast_fail.auto.allowed_ips judges a Tailscale
// endpoint by (ALGORITHM §10, AU2): the addresses of the devices, the subnets
// behind subnet routers the endpoint accepts, and 0.0.0.0/0, ::/0 while an exit
// node is in use. The lookup is the one of PreferredAddress, against the route
// table of the current network map; it never dials.

// FastFailRoutesLx reports whether the destination lies inside the routes of
// the tailnet; known is false before the endpoint has its network map (J3).
func (t *Endpoint) FastFailRoutesLx(address netip.Addr) (inside bool, known bool) {
	if !t.started.Load() {
		return false, false
	}
	localBackend := t.server.ExportLocalBackend()
	if localBackend == nil || localBackend.NetMap() == nil {
		return false, false
	}
	_, found := localBackend.PeerForIP(address)
	return found, true
}
