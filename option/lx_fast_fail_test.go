package option

import (
	"context"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/schema"
	"github.com/sagernet/sing/common/json"
)

// lx: SPEC 187 — lx.fast_fail and tcp_lookahead on the 1.15 line (ALGORITHM
// C1–C8 and §10, K1–K9).

func fastFailConfig(block string, lookahead string) string {
	content := `{`
	if block != "" {
		content += `"lx":{"fast_fail":` + block + `},`
	}
	sniff := `{"action":"sniff"}`
	if lookahead != "" {
		sniff = `{"action":"sniff","tcp_lookahead":` + lookahead + `}`
	}
	return content + `"route":{"rules":[{"ip_version":6,"action":"reject"},` + sniff + `]}}`
}

func sniffLookahead(t *testing.T, options Options, index int) *LXTCPLookahead {
	t.Helper()
	return lxRuleAction(&options.Route.Rules[index]).SniffOptions.TCPLookahead
}

// fastFailChecks drops the probe parameters, for comparing the set F.
func fastFailChecks(resolved LXFastFailResolved) LXFastFailResolved {
	resolved.Probe = nil
	return resolved
}

var fastFailAll = LXFastFailResolved{IPVersion: true, AllowedIPs: true, Network: true, IPv6Probe: true}

func TestFastFail_C1_K5_Off(t *testing.T) {
	t.Parallel()
	for _, block := range []string{"", `false`, `{"auto":false,"ipv6_probe":false}`, `{"auto":{"ip_version":false,"allowed_ips":false,"network":false},"ipv6_probe":false}`} {
		options, resolved := mustResolveLX(t, fastFailConfig(block, ""))
		if resolved.FastFailOrOff().Enabled() {
			t.Fatalf("%s: fast-fail must be off", block)
		}
		if options.LX != nil {
			t.Fatalf("%s: the off form must be dropped, got %+v", block, options.LX)
		}
	}
	if (*LXResolved)(nil).FastFailOrOff().Enabled() {
		t.Fatal("a nil resolved block is off")
	}
}

func TestFastFail_K1_TrueIsTheDefaults(t *testing.T) {
	t.Parallel()
	_, resolved := mustResolveLX(t, fastFailConfig(`true`, ""))
	got := resolved.FastFail
	if fastFailChecks(got) != fastFailAll {
		t.Fatalf("true: %+v", got)
	}
	probe := got.Probe
	if probe == nil || probe.TTL != 30*time.Minute || probe.Timeout != 5*time.Second {
		t.Fatalf("probe defaults: %+v", probe)
	}
	if !reflect.DeepEqual(probe.Exclude, map[string]bool{"wireguard": true, "openvpn-client": true, "openconnect": true, "masque-client": true}) {
		t.Fatalf("exclude defaults: %v", probe.Exclude)
	}
	want := []netip.Addr{
		netip.MustParseAddr("2606:4700:4700::1111"), netip.MustParseAddr("2001:4860:4860::8888"), netip.MustParseAddr("2400:3200::1"),
		netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("223.5.5.5"),
	}
	if !reflect.DeepEqual(probe.Addresses, want) {
		t.Fatalf("addresses defaults: %v", probe.Addresses)
	}
}

func TestFastFail_K2_K3_K4_Forms(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		block string
		want  LXFastFailResolved
	}{
		// K2: a key not named takes its default, at every level (S32).
		{`{}`, fastFailAll},
		{`{"auto":true}`, fastFailAll},
		{`{"ipv6_probe":true}`, fastFailAll},
		{`{"ipv6_probe":false}`, LXFastFailResolved{IPVersion: true, AllowedIPs: true, Network: true}},
		{`{"auto":false}`, LXFastFailResolved{IPv6Probe: true}},
		// K3: an auto key not named is true.
		{`{"auto":{}}`, fastFailAll},
		{`{"auto":{"network":false}}`, LXFastFailResolved{IPVersion: true, AllowedIPs: true, IPv6Probe: true}},
		{`{"auto":{"ip_version":false,"allowed_ips":false},"ipv6_probe":false}`, LXFastFailResolved{Network: true}},
		{`{"ipv6_probe":{"ttl":"1h"}}`, fastFailAll},
	} {
		options, resolved := mustResolveLX(t, fastFailConfig(test.block, ""))
		if got := fastFailChecks(resolved.FastFailOrOff()); got != test.want {
			t.Fatalf("%s: resolved %+v, want %+v", test.block, got, test.want)
		}
		if (resolved.FastFail.Probe != nil) != test.want.IPv6Probe {
			t.Fatalf("%s: probe parameters %+v", test.block, resolved.FastFail.Probe)
		}
		if options.LX == nil || options.LX.FastFail == nil {
			t.Fatalf("%s: an enabled block stays in the canonical options", test.block)
		}
	}
}

func TestFastFail_K4_ProbeLists(t *testing.T) {
	t.Parallel()
	// A list given replaces the default; exclude: [] probes every type.
	_, resolved := mustResolveLX(t, fastFailConfig(`{"ipv6_probe":{"exclude":[],"addresses":["2001:db8::1","192.0.2.1"],"ttl":"10m","timeout":"2s"}}`, ""))
	probe := resolved.FastFail.Probe
	if len(probe.Exclude) != 0 {
		t.Fatalf("exclude: [] must probe every type, got %v", probe.Exclude)
	}
	if !reflect.DeepEqual(probe.Addresses, []netip.Addr{netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("192.0.2.1")}) {
		t.Fatalf("addresses %v", probe.Addresses)
	}
	if probe.TTL != 10*time.Minute || probe.Timeout != 2*time.Second {
		t.Fatalf("durations %v %v", probe.TTL, probe.Timeout)
	}
	_, resolved = mustResolveLX(t, fastFailConfig(`{"ipv6_probe":{"exclude":["vless","sstp-client"]}}`, ""))
	if !reflect.DeepEqual(resolved.FastFail.Probe.Exclude, map[string]bool{"vless": true, "sstp-client": true}) {
		t.Fatalf("exclude %v", resolved.FastFail.Probe.Exclude)
	}
	if len(resolved.FastFail.Probe.Addresses) != 6 {
		t.Fatalf("addresses not named take the default: %v", resolved.FastFail.Probe.Addresses)
	}
}

func TestFastFail_K6_LoadErrors(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		block string
		want  string
	}{
		{`1`, "lx.fast_fail must be true, false or an object"},
		{`"true"`, "lx.fast_fail must be true, false or an object"},
		{`[]`, "lx.fast_fail must be true, false or an object"},
		{`{"ipv6":true}`, "lx.fast_fail: unknown key ipv6"},
		{`{"network":true}`, "lx.fast_fail: unknown key network"},
		// S31: the flat form of the 1.14 line does not load.
		{`{"ip_version":true,"allowed_ips":true}`, "lx.fast_fail.allowed_ips is the form of the 1.14 line; here it is lx.fast_fail.auto.allowed_ips"},
		{`{"ip_version":true}`, "lx.fast_fail.ip_version is the form of the 1.14 line; here it is lx.fast_fail.auto.ip_version"},
		{`{"auto":1}`, "lx.fast_fail.auto must be true, false or an object"},
		{`{"auto":[]}`, "lx.fast_fail.auto must be true, false or an object"},
		{`{"auto":{"ipv6":true}}`, "lx.fast_fail.auto: unknown key ipv6"},
		{`{"auto":{"network":"tcp"}}`, "lx.fast_fail.auto.network must be true or false"},
		{`{"auto":{"ip_version":1}}`, "lx.fast_fail.auto.ip_version must be true or false"},
		{`{"ipv6_probe":"on"}`, "lx.fast_fail.ipv6_probe must be true, false or an object"},
		{`{"ipv6_probe":{"port":443}}`, "lx.fast_fail.ipv6_probe: unknown key port"},
		{`{"ipv6_probe":{"exclude":"wireguard"}}`, "lx.fast_fail.ipv6_probe.exclude must be a list of outbound types"},
		{`{"ipv6_probe":{"exclude":[1]}}`, "lx.fast_fail.ipv6_probe.exclude must be a list of outbound types"},
		{`{"ipv6_probe":{"exclude":["awg"]}}`, "lx.fast_fail.ipv6_probe.exclude: unknown outbound type awg"},
		{`{"ipv6_probe":{"addresses":"2001:db8::1"}}`, "lx.fast_fail.ipv6_probe.addresses must be a list of IP addresses"},
		{`{"ipv6_probe":{"addresses":["one.one.one.one","1.1.1.1"]}}`, "lx.fast_fail.ipv6_probe.addresses must be a list of IP addresses"},
		{`{"ipv6_probe":{"addresses":["fe80::1%eth0","1.1.1.1"]}}`, "lx.fast_fail.ipv6_probe.addresses must be a list of IP addresses"},
		{`{"ipv6_probe":{"addresses":[]}}`, "lx.fast_fail.ipv6_probe.addresses: empty list; list the addresses, or leave the key out"},
		{`{"ipv6_probe":{"addresses":["2001:db8::1"]}}`, "lx.fast_fail.ipv6_probe.addresses needs at least one IPv6 address (the probe) and one IPv4 address (the control)"},
		{`{"ipv6_probe":{"addresses":["1.1.1.1"]}}`, "lx.fast_fail.ipv6_probe.addresses needs at least one IPv6 address (the probe) and one IPv4 address (the control)"},
		{`{"ipv6_probe":{"ttl":"0s"}}`, "lx.fast_fail.ipv6_probe.ttl must be a positive duration"},
		{`{"ipv6_probe":{"ttl":30}}`, "lx.fast_fail.ipv6_probe.ttl must be a positive duration"},
		{`{"ipv6_probe":{"timeout":"-1s"}}`, "lx.fast_fail.ipv6_probe.timeout must be a positive duration"},
		{`{"ipv6_probe":{"timeout":"soon"}}`, "lx.fast_fail.ipv6_probe.timeout must be a positive duration"},
	} {
		_, err := decodeLXConfig(t, fastFailConfig(test.block, ""))
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("%s: error %v, want %q", test.block, err, test.want)
		}
	}
}

func TestFastFail_K7_Lookahead(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		lookahead string
		admits4   bool
		admits6   bool
		checks    LXFastFailResolved
	}{
		{`true`, true, true, fastFailAll},
		// Q1: the list turns on auto.ip_version and the probe.
		{`{"ip_version":[6]}`, false, true, LXFastFailResolved{IPVersion: true, IPv6Probe: true}},
		{`{"ip_version":[4]}`, true, false, LXFastFailResolved{IPVersion: true, IPv6Probe: true}},
		{`{"ip_version":[6,4,6]}`, true, true, LXFastFailResolved{IPVersion: true, IPv6Probe: true}},
		{`{"ip_version":[6],"allowed_ips":true}`, false, true, LXFastFailResolved{IPVersion: true, IPv6Probe: true, AllowedIPs: true}},
		{`{"allowed_ips":true}`, true, true, LXFastFailResolved{AllowedIPs: true}},
		{`{"network":true}`, true, true, LXFastFailResolved{Network: true}},
		{`{"network":true,"allowed_ips":false}`, true, true, LXFastFailResolved{Network: true}},
	} {
		options, resolved := mustResolveLX(t, fastFailConfig(`true`, test.lookahead))
		lookahead := sniffLookahead(t, options, 1)
		if !lookahead.Enabled() {
			t.Fatalf("%s: must be on", test.lookahead)
		}
		if lookahead.Admits(4) != test.admits4 || lookahead.Admits(6) != test.admits6 {
			t.Fatalf("%s: admits 4=%v 6=%v", test.lookahead, lookahead.Admits(4), lookahead.Admits(6))
		}
		checks := lookahead.Checks(resolved.FastFail)
		if fastFailChecks(checks) != test.checks {
			t.Fatalf("%s: checks %+v, want %+v", test.lookahead, checks, test.checks)
		}
		if checks.Probe != resolved.FastFail.Probe {
			t.Fatalf("%s: a line keeps the probe parameters", test.lookahead)
		}
	}
	// true takes what F has; the list rides on what F has of the two.
	_, resolved := mustResolveLX(t, fastFailConfig(`{"auto":false}`, ""))
	lookahead := &LXTCPLookahead{IPVersion: []int{6}}
	if got := fastFailChecks(lookahead.Checks(resolved.FastFail)); got != (LXFastFailResolved{IPv6Probe: true}) {
		t.Fatalf("[6] under the probe alone: %+v", got)
	}
	if got := fastFailChecks((&LXTCPLookahead{Value: &[]bool{true}[0]}).Checks(resolved.FastFail)); got != (LXFastFailResolved{IPv6Probe: true}) {
		t.Fatalf("true under the probe alone: %+v", got)
	}
}

func TestFastFail_C5_LookaheadLoadErrors(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		lookahead string
		want      string
	}{
		{`1`, "tcp_lookahead must be true, false or an object"},
		{`"6"`, "tcp_lookahead must be true, false or an object"},
		{`[]`, "tcp_lookahead must be true, false or an object"},
		{`{"ipv6":true}`, "tcp_lookahead: unknown key ipv6"},
		{`{"ipv6_probe":true}`, "tcp_lookahead: unknown key ipv6_probe"},
		{`{"ip_version":6}`, "tcp_lookahead.ip_version must be a list of IP versions: 4, 6"},
		{`{"ip_version":[5]}`, "tcp_lookahead.ip_version must be a list of IP versions: 4, 6"},
		{`{"ip_version":["6"]}`, "tcp_lookahead.ip_version must be a list of IP versions: 4, 6"},
		{`{"ip_version":[]}`, "tcp_lookahead.ip_version: empty list; list the versions, or leave the key out"},
		{`{"allowed_ips":1}`, "tcp_lookahead.allowed_ips must be true or false"},
		{`{"network":"udp"}`, "tcp_lookahead.network must be true or false"},
		{`{"ip_version":[],"allowed_ips":true}`, "tcp_lookahead.ip_version: empty list; list the versions, or leave the key out"},
	} {
		_, err := decodeLXConfig(t, fastFailConfig(`true`, test.lookahead))
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("%s: error %v, want %q", test.lookahead, err, test.want)
		}
	}
}

func TestFastFail_K8_CrossCheck(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		block     string
		lookahead string
		want      string
	}{
		{"", `true`, "route.rules[1]: tcp_lookahead requires lx.fast_fail"},
		{`false`, `{"ip_version":[6]}`, "route.rules[1]: tcp_lookahead requires lx.fast_fail"},
		{`{"auto":false,"ipv6_probe":false}`, `{"network":true}`, "route.rules[1]: tcp_lookahead requires lx.fast_fail"},
		{`{"auto":{"ip_version":false},"ipv6_probe":false}`, `{"ip_version":[6]}`, "route.rules[1]: tcp_lookahead.ip_version requires lx.fast_fail.auto.ip_version or lx.fast_fail.ipv6_probe"},
		{`{"auto":{"allowed_ips":false}}`, `{"allowed_ips":true}`, "route.rules[1]: tcp_lookahead.allowed_ips requires lx.fast_fail.auto.allowed_ips"},
		{`{"auto":{"network":false}}`, `{"network":true}`, "route.rules[1]: tcp_lookahead.network requires lx.fast_fail.auto.network"},
	} {
		options := mustDecodeLXConfig(t, fastFailConfig(test.block, test.lookahead))
		before, _ := json.Marshal(options)
		_, err := ResolveLX(&options)
		if err == nil || err.Error() != test.want {
			t.Fatalf("%s / %s: error %v, want %q", test.block, test.lookahead, err, test.want)
		}
		after, _ := json.Marshal(options)
		if string(before) != string(after) {
			t.Fatalf("%s / %s: a failed resolve must leave the options untouched", test.block, test.lookahead)
		}
	}
	for _, test := range []struct{ block, lookahead string }{
		// The list needs one of the two IP-version judgements.
		{`{"auto":false}`, `{"ip_version":[6]}`},
		{`{"auto":{"allowed_ips":false},"ipv6_probe":false}`, `{"ip_version":[6]}`},
		{`{"auto":{"network":false}}`, `true`},
		{"", `false`},
		{"", `{"allowed_ips":false,"network":false}`},
	} {
		mustResolveLX(t, fastFailConfig(test.block, test.lookahead))
	}
	logical := mustDecodeLXConfig(t, `{"route":{"rules":[{"type":"logical","mode":"or","rules":[{"port":443},{"port":80}],"action":"sniff","tcp_lookahead":true}]}}`)
	_, err := ResolveLX(&logical)
	if err == nil || err.Error() != "route.rules[0]: tcp_lookahead requires lx.fast_fail" {
		t.Fatalf("logical rule: %v", err)
	}
}

func TestFastFail_C7_UDPOnlySniffIsNotAnError(t *testing.T) {
	t.Parallel()
	mustResolveLX(t, `{"lx":{"fast_fail":true},"route":{"rules":[{"network":"udp","action":"sniff","tcp_lookahead":true}]}}`)
}

func TestFastFail_K9_Canonical(t *testing.T) {
	t.Parallel()
	for _, lookahead := range []string{`false`, `{}`, `{"allowed_ips":false}`, `{"network":false}`} {
		options, _ := mustResolveLX(t, fastFailConfig("", lookahead))
		if got := sniffLookahead(t, options, 1); got != nil {
			t.Fatalf("%s: an off tcp_lookahead must be dropped, got %+v", lookahead, got)
		}
	}
	for _, test := range []struct{ block, want string }{
		{`true`, `{"fast_fail":true}`},
		{`{}`, `{"fast_fail":{}}`},
		{`{"auto":true}`, `{"fast_fail":{"auto":true}}`},
		{`{"auto":{"network":false},"ipv6_probe":false}`, `{"fast_fail":{"auto":{"network":false},"ipv6_probe":false}}`},
		{`{"ipv6_probe":{"exclude":[]}}`, `{"fast_fail":{"ipv6_probe":{"exclude":[]}}}`},
		{`{"ipv6_probe":{"addresses":["2001:db8::1","192.0.2.1"],"ttl":"1h"}}`, `{"fast_fail":{"ipv6_probe":{"addresses":["2001:db8::1","192.0.2.1"],"ttl":"1h0m0s"}}}`},
	} {
		options, resolved := mustResolveLX(t, fastFailConfig(test.block, ""))
		content, err := json.Marshal(options.LX)
		if err != nil {
			t.Fatal(err)
		}
		if string(content) != test.want {
			t.Fatalf("%s: canonical %s, want %s", test.block, content, test.want)
		}
		whole, _ := json.Marshal(options)
		_, again := mustResolveLX(t, string(whole))
		if fastFailChecks(again.FastFail) != fastFailChecks(resolved.FastFail) ||
			!reflect.DeepEqual(again.FastFail.Probe, resolved.FastFail.Probe) {
			t.Fatalf("%s: the round trip changed the values: %s", test.block, whole)
		}
	}
	for _, test := range []struct{ lookahead, want string }{
		{`true`, `"tcp_lookahead":true`},
		{`{"ip_version":[6]}`, `"tcp_lookahead":{"ip_version":[6]}`},
		{`{"ip_version":[4,6],"allowed_ips":false,"network":true}`, `"tcp_lookahead":{"ip_version":[4,6],"allowed_ips":false,"network":true}`},
	} {
		options, _ := mustResolveLX(t, fastFailConfig(`true`, test.lookahead))
		content, _ := json.Marshal(options)
		if !strings.Contains(string(content), test.want) {
			t.Fatalf("%s: canonical %s lacks %s", test.lookahead, content, test.want)
		}
		again, _ := mustResolveLX(t, string(content))
		if !reflect.DeepEqual(sniffLookahead(t, again, 1), sniffLookahead(t, options, 1)) {
			t.Fatalf("%s: the round trip changed the values: %s", test.lookahead, content)
		}
	}
}

func TestFastFail_Schema(t *testing.T) {
	t.Parallel()
	for _, root := range []reflect.Type{reflect.TypeFor[LXOptions](), reflect.TypeFor[RouteActionSniff]()} {
		content, err := schema.Generate(context.Background(), root)
		if err != nil {
			t.Fatal(err)
		}
		for _, fragment := range []string{`"allowed_ips"`, `"ip_version"`, `"network"`} {
			if !strings.Contains(string(content), fragment) {
				t.Fatalf("%s schema lacks %s", root, fragment)
			}
		}
	}
}
