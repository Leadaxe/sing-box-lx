// lx:begin SPEC 019 round_robin: the base domain of a host name

package group

import (
	"strings"
	"testing"
)

func TestStickyBaseDomain(t *testing.T) {
	longLabel := strings.Repeat("x", 64) + ".example.com"
	longName := strings.Repeat("segment.", 150) + "example.com"
	for _, test := range []struct{ name, want string }{
		// SPEC §2
		{"example.com", "example.com"}, {"www.example.com", "example.com"}, {"auth.example.com", "example.com"},
		{"api.shop.example.co.uk", "example.co.uk"},
		{"user.github.io", "user.github.io"}, {"docs.user.github.io", "user.github.io"},
		{"localhost", "localhost"}, {"co.uk", "co.uk"}, {"github.io", "github.io"},
		{"bad..example.com", "bad..example.com"}, {".example.com", ".example.com"}, {longLabel, longLabel},
		{"", ""}, {"192.0.2.1", ""}, {"2001:db8::1", ""},
		// the private section keeps the tenants apart; wildcard and exception rules
		{"login.alice.github.io", "alice.github.io"}, {"login.bob.github.io", "bob.github.io"},
		{"a.b.ck", "a.b.ck"}, {"b.www.ck", "www.ck"},
		// a suffix the list does not know
		{"nas.home.lan", "home.lan"},
		// letter case, the trailing dot
		{"LOCALHOST.", "localhost"}, {"AUTH.Pay.Example.CO.UK.", "example.co.uk"},
		{"a.example.com..", "a.example.com.."}, {".", "."},
		// "_" and hyphens
		{"_dmarc.example.com", "example.com"}, {"a_b.Example.com", "example.com"}, {"_dmarc.bücher.de", "xn--bcher-kva.de"},
		{"r3---sn-4g5e6nsk.googlevideo.com", "googlevideo.com"}, {"-a-.example.com", "example.com"},
		// internationalized names
		{"www.BÜCHER.de.", "xn--bcher-kva.de"}, {"www.xn--bcher-kva.de", "xn--bcher-kva.de"}, {"www.XN--BCHER-KVA.de", "xn--bcher-kva.de"},
		{"www。BÜCHER。de。", "xn--bcher-kva.de"}, {"пример.испытание", "xn--e1afmkfd.xn--80akhbyknj4f"},
		{strings.Repeat("ü", 70) + ".de", strings.Repeat("ü", 70) + ".de"},
		// IP literals
		{"192.0.2.1.", ""}, {"[2001:db8::1]", ""}, {"[fe80::1%eth0]", ""}, {"::ffff:192.0.2.1", ""},
		// no host name
		{"a b.example.com", "a b.example.com"}, {"www.example.com:443", "www.example.com:443"}, {longName, longName},
		{strings.Repeat("ü", 2000), strings.Repeat("ü", 2000)},
		// bytes that are no UTF-8
		{"\xff.example.com", "\xff.example.com"}, {"www.\xc3.de", "www.\xc3.de"}, {"\xed\xa0\x80.example.com", "\xed\xa0\x80.example.com"},
		{"\xff", "\xff"}, {"example.com\x80", "example.com\x80"}, {strings.Repeat("\xff", 2000), strings.Repeat("\xff", 2000)},
	} {
		if got := stickyBaseDomain(test.name); got != test.want {
			t.Errorf("stickyBaseDomain(%q) = %q, want %q", test.name, got, test.want)
		}
	}
}

// lx:end SPEC 019
