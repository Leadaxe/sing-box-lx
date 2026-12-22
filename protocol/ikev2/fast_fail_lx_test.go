package ikev2

import (
	"net/netip"
	"testing"

	"github.com/sagernet/sing-ikev2"
)

// lx: SPEC 187 — an IKEv2 client is judged by its session (ALGORITHM J2, J3).
func TestFastFail_J3_IKEv2Session(t *testing.T) {
	t.Parallel()
	addresses := []netip.Prefix{netip.MustParsePrefix("10.8.0.2/32"), netip.MustParsePrefix("fd00::2/128")}
	for _, test := range []struct {
		name   string
		status ikev2.ClientStatus
		known  bool
		inet4  string
		inet6  string
		mtu    uint32
	}{
		{"no session", ikev2.ClientStatus{Configuration: ikev2.TunnelConfiguration{Addresses: addresses}}, false, "", "", 0},
		{"session", ikev2.ClientStatus{Ready: true, Configuration: ikev2.TunnelConfiguration{Addresses: addresses, MTU: 1400}}, true, "10.8.0.2", "fd00::2", 1400},
		{"ipv4 only", ikev2.ClientStatus{Ready: true, Configuration: ikev2.TunnelConfiguration{Addresses: addresses[:1]}}, true, "10.8.0.2", "", 0},
	} {
		inet4, inet6, mtu, known := fastFailSessionLx(test.status)
		if known != test.known || inet4 != testAddressLx(test.inet4) || inet6 != testAddressLx(test.inet6) || mtu != test.mtu {
			t.Fatalf("%s: %v %v %d %v", test.name, inet4, inet6, mtu, known)
		}
	}
	var _ interface {
		FastFailAddressesLx() (netip.Addr, netip.Addr, uint32, bool)
	} = (*ClientEndpoint)(nil)
}

func testAddressLx(address string) netip.Addr {
	parsed, _ := netip.ParseAddr(address)
	return parsed
}
