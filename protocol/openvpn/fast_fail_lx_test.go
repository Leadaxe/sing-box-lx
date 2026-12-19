package openvpn

import (
	"net/netip"
	"testing"

	ovpntransport "github.com/sagernet/sing-box/transport/openvpn"
)

// lx: SPEC 187 — an OpenVPN client is judged by its session (ALGORITHM J2, J3).
func TestFastFail_J3_OpenVPNSession(t *testing.T) {
	t.Parallel()
	addresses := []netip.Prefix{netip.MustParsePrefix("10.8.0.2/24"), netip.MustParsePrefix("fd00::2/64")}
	for _, test := range []struct {
		name    string
		state   clientState
		known   bool
		inet4   string
		inet6   string
		wantMTU uint32
	}{
		{"not started", clientState{tunnelConfigured: true, localAddresses: addresses}, false, "", "", 0},
		{"reconnecting", clientState{started: true, localAddresses: addresses}, false, "", "", 0},
		{"session", clientState{started: true, tunnelConfigured: true, localAddresses: addresses, configuration: ovpntransport.Configuration{MTU: 1400}}, true, "10.8.0.2", "fd00::2", 1400},
		{"block-ipv6", clientState{started: true, tunnelConfigured: true, localAddresses: addresses, blockIPv6: true}, true, "10.8.0.2", "", 0},
		{"ipv4 only", clientState{started: true, tunnelConfigured: true, localAddresses: addresses[:1]}, true, "10.8.0.2", "", 0},
	} {
		client := &ClientEndpoint{}
		state := test.state
		client.state.Store(&state)
		inet4, inet6, mtu, known := client.FastFailAddressesLx()
		if known != test.known || inet4.String() != addressString(test.inet4) || inet6.String() != addressString(test.inet6) || mtu != test.wantMTU {
			t.Fatalf("%s: %v %v %d %v", test.name, inet4, inet6, mtu, known)
		}
	}
}

func addressString(address string) string {
	if address == "" {
		return netip.Addr{}.String()
	}
	return address
}
