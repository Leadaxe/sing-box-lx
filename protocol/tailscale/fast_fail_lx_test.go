//go:build with_tailscale

package tailscale

import (
	"net/netip"
	"testing"
)

// lx: SPEC 187 — before the endpoint has its network map the routes are not
// known, and lx.fast_fail.auto.allowed_ips passes (ALGORITHM §10.3, AU2, J3).
func TestFastFailRoutesLx_NotStarted(t *testing.T) {
	inside, known := (&Endpoint{}).FastFailRoutesLx(netip.MustParseAddr("100.64.0.1"))
	if inside || known {
		t.Fatalf("not started: inside %v known %v", inside, known)
	}
}
