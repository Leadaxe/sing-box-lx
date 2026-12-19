package openconnect

import (
	"net/netip"
	"testing"

	openconnecttransport "github.com/sagernet/sing-box/transport/openconnect"
)

// lx: SPEC 187 — an OpenConnect endpoint is judged by its session (ALGORITHM
// J2, J3).
func TestFastFail_J3_OpenConnectSession(t *testing.T) {
	t.Parallel()
	endpoint := &Endpoint{}
	endpoint.state.Store(&clientState{started: true, localAddresses: []netip.Prefix{netip.MustParsePrefix("192.168.10.5/32")}})
	if _, _, _, known := endpoint.FastFailAddressesLx(); known {
		t.Fatal("no configured session: the addresses are unknown")
	}
	endpoint.state.Store(&clientState{
		started:          true,
		tunnelConfigured: true,
		localAddresses:   []netip.Prefix{netip.MustParsePrefix("192.168.10.5/32")},
		configuration:    openconnecttransport.Configuration{MTU: 1200},
	})
	inet4, inet6, mtu, known := endpoint.FastFailAddressesLx()
	if !known || inet4 != netip.MustParseAddr("192.168.10.5") || inet6.IsValid() || mtu != 1200 {
		t.Fatalf("session: %v %v %d %v", inet4, inet6, mtu, known)
	}
}
