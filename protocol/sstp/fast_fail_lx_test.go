package sstp

import (
	"net/netip"
	"testing"

	"github.com/sagernet/sing-sstp"
)

// lx: SPEC 187 — an SSTP client is judged by its session (ALGORITHM J2, J3).
func TestFastFail_J3_SSTPSession(t *testing.T) {
	t.Parallel()
	addresses := []netip.Prefix{netip.MustParsePrefix("10.8.0.2/32"), netip.MustParsePrefix("fd00::2/128")}
	for _, test := range []struct {
		name   string
		status sstp.ClientStatus
		known  bool
		inet4  string
		inet6  string
		mtu    uint32
	}{
		{"no session", sstp.ClientStatus{Configuration: sstp.TunnelConfiguration{Addresses: addresses}}, false, "", "", 0},
		{"session", sstp.ClientStatus{Ready: true, Configuration: sstp.TunnelConfiguration{Addresses: addresses, MTU: 1400}}, true, "10.8.0.2", "fd00::2", 1400},
		{"ipv4 only", sstp.ClientStatus{Ready: true, Configuration: sstp.TunnelConfiguration{Addresses: addresses[:1]}}, true, "10.8.0.2", "", 0},
		{"ipv6 pending", sstp.ClientStatus{Ready: true, Configuration: sstp.TunnelConfiguration{Addresses: addresses[:1], IPv6Pending: true}}, false, "", "", 0},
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
