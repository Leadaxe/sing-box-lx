package wireguard

import (
	"net/netip"
	"testing"

	"go4.org/netipx"
)

// lx: SPEC 187 — the allowed_ips lookup of lx.fast_fail (ALGORITHM J5).

func TestFastFail_J5_AllowedContains(t *testing.T) {
	t.Parallel()
	var builder netipx.IPSetBuilder
	for _, prefix := range []string{"10.0.0.0/8", "192.168.1.0/24", "192.168.3.0/24", "2001:db8::/32", "fd00::/64"} {
		builder.AddPrefix(netip.MustParsePrefix(prefix))
	}
	set, err := builder.IPSet()
	if err != nil {
		t.Fatal(err)
	}
	endpoint := &Endpoint{allowedAddress: set.Prefixes()}
	for address, want := range map[string]bool{
		"10.0.0.1":           true,
		"10.255.255.255":     true,
		"9.255.255.255":      false,
		"11.0.0.0":           false,
		"192.168.1.7":        true,
		"192.168.2.7":        false,
		"192.168.3.255":      true,
		"8.8.8.8":            false,
		"::ffff:10.1.2.3":    true,
		"2001:db8::1":        true,
		"2001:db9::1":        false,
		"fd00::1":            true,
		"fd00:0:0:1::1":      false,
		"::1":                false,
		"255.255.255.255":    false,
		"ffff:ffff:ffff::ff": false,
	} {
		if got := endpoint.AllowedContainsLx(netip.MustParseAddr(address)); got != want {
			t.Errorf("%s: got %v, want %v", address, got, want)
		}
	}
	if (&Endpoint{}).AllowedContainsLx(netip.MustParseAddr("10.0.0.1")) {
		t.Error("an empty allowed set contains nothing")
	}
	full := &Endpoint{allowedAddress: []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("::/0")}}
	for _, address := range []string{"0.0.0.0", "8.8.8.8", "::", "2606:4700::1111"} {
		if !full.AllowedContainsLx(netip.MustParseAddr(address)) {
			t.Errorf("%s must be inside 0.0.0.0/0, ::/0", address)
		}
	}
}
