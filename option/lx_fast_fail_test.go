package option

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/schema"
	"github.com/sagernet/sing/common/json"
)

// lx: SPEC 187 — lx.fast_fail and tcp_lookahead (ALGORITHM C1–C8).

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

func TestFastFail_C1_Off(t *testing.T) {
	t.Parallel()
	for _, block := range []string{"", `false`, `{}`, `{"ip_version":false,"allowed_ips":false}`} {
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

func TestFastFail_C2_C3_Forms(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		block string
		want  LXFastFailResolved
	}{
		{`true`, LXFastFailResolved{IPVersion: true, AllowedIPs: true}},
		{`{"ip_version":true}`, LXFastFailResolved{IPVersion: true}},
		{`{"allowed_ips":true}`, LXFastFailResolved{AllowedIPs: true}},
		{`{"ip_version":true,"allowed_ips":false}`, LXFastFailResolved{IPVersion: true}},
		{`{"ip_version":true,"allowed_ips":true}`, LXFastFailResolved{IPVersion: true, AllowedIPs: true}},
	} {
		options, resolved := mustResolveLX(t, fastFailConfig(test.block, ""))
		if got := resolved.FastFailOrOff(); got != test.want {
			t.Fatalf("%s: resolved %+v, want %+v", test.block, got, test.want)
		}
		if options.LX == nil || options.LX.FastFail == nil {
			t.Fatalf("%s: an enabled block stays in the canonical options", test.block)
		}
	}
}

func TestFastFail_C4_Lookahead(t *testing.T) {
	t.Parallel()
	both := LXFastFailResolved{IPVersion: true, AllowedIPs: true}
	for _, test := range []struct {
		lookahead string
		admits4   bool
		admits6   bool
		checks    LXFastFailResolved
	}{
		{`true`, true, true, both},
		{`{"ip_version":[6]}`, false, true, LXFastFailResolved{IPVersion: true}},
		{`{"ip_version":[4]}`, true, false, LXFastFailResolved{IPVersion: true}},
		{`{"ip_version":[6,4,6]}`, true, true, LXFastFailResolved{IPVersion: true}},
		{`{"ip_version":[6],"allowed_ips":true}`, false, true, both},
		{`{"allowed_ips":true}`, true, true, LXFastFailResolved{AllowedIPs: true}},
	} {
		options, _ := mustResolveLX(t, fastFailConfig(`true`, test.lookahead))
		lookahead := sniffLookahead(t, options, 1)
		if !lookahead.Enabled() {
			t.Fatalf("%s: must be on", test.lookahead)
		}
		if lookahead.Admits(4) != test.admits4 || lookahead.Admits(6) != test.admits6 {
			t.Fatalf("%s: admits 4=%v 6=%v", test.lookahead, lookahead.Admits(4), lookahead.Admits(6))
		}
		if got := lookahead.Checks(both); got != test.checks {
			t.Fatalf("%s: checks %+v, want %+v", test.lookahead, got, test.checks)
		}
	}
	// true takes what F has.
	options, _ := mustResolveLX(t, fastFailConfig(`{"allowed_ips":true}`, `true`))
	if got := sniffLookahead(t, options, 1).Checks(LXFastFailResolved{AllowedIPs: true}); got != (LXFastFailResolved{AllowedIPs: true}) {
		t.Fatalf("true under {allowed_ips}: %+v", got)
	}
}

func TestFastFail_C5_LoadErrors(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		block     string
		lookahead string
		want      string
	}{
		{`1`, "", "lx.fast_fail must be true, false or an object"},
		{`"true"`, "", "lx.fast_fail must be true, false or an object"},
		{`[]`, "", "lx.fast_fail must be true, false or an object"},
		{`{"ipv6":true}`, "", "lx.fast_fail: unknown key ipv6"},
		{`{"ip_version":1}`, "", "lx.fast_fail.ip_version must be true or false"},
		{`{"allowed_ips":"yes"}`, "", "lx.fast_fail.allowed_ips must be true or false"},
		{`true`, `1`, "tcp_lookahead must be true, false or an object"},
		{`true`, `"6"`, "tcp_lookahead must be true, false or an object"},
		{`true`, `{"ipv6":true}`, "tcp_lookahead: unknown key ipv6"},
		{`true`, `{"ip_version":6}`, "tcp_lookahead.ip_version must be a list of IP versions: 4, 6"},
		{`true`, `{"ip_version":[5]}`, "tcp_lookahead.ip_version must be a list of IP versions: 4, 6"},
		{`true`, `{"ip_version":["6"]}`, "tcp_lookahead.ip_version must be a list of IP versions: 4, 6"},
		{`true`, `{"ip_version":[]}`, "tcp_lookahead.ip_version: empty list; list the versions, or leave the key out"},
		{`true`, `{"allowed_ips":1}`, "tcp_lookahead.allowed_ips must be true or false"},
		{`true`, `{"ip_version":[],"allowed_ips":true}`, "tcp_lookahead.ip_version: empty list; list the versions, or leave the key out"},
		{`true`, `[]`, "tcp_lookahead must be true, false or an object"},
	} {
		_, err := decodeLXConfig(t, fastFailConfig(test.block, test.lookahead))
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("%s / %s: error %v, want %q", test.block, test.lookahead, err, test.want)
		}
	}
}

func TestFastFail_C6_CrossCheck(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		block     string
		lookahead string
		want      string
	}{
		// S16
		{"", `true`, "route.rules[1]: tcp_lookahead requires lx.fast_fail"},
		{`false`, `{"ip_version":[6]}`, "route.rules[1]: tcp_lookahead requires lx.fast_fail"},
		{`{}`, `{"allowed_ips":true}`, "route.rules[1]: tcp_lookahead requires lx.fast_fail"},
		{`{"allowed_ips":true}`, `{"ip_version":[6]}`, "route.rules[1]: tcp_lookahead.ip_version requires lx.fast_fail.ip_version"},
		// S17
		{`{"ip_version":true}`, `{"allowed_ips":true}`, "route.rules[1]: tcp_lookahead.allowed_ips requires lx.fast_fail.allowed_ips"},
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
	// true with fast-fail on never fails; an object without checks is off and
	// needs nothing (C4, C6).
	for _, test := range []struct{ block, lookahead string }{
		{`{"ip_version":true}`, `true`},
		{`{"allowed_ips":true}`, `true`},
		{"", `false`},
		{"", `{}`},
		{"", `{"allowed_ips":false}`},
	} {
		mustResolveLX(t, fastFailConfig(test.block, test.lookahead))
	}
	// A logical rule carries the key on its outer action (§7).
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

func TestFastFail_C8_Canonical(t *testing.T) {
	t.Parallel()
	for _, lookahead := range []string{`false`, `{}`, `{"allowed_ips":false}`} {
		original := mustDecodeLXConfig(t, fastFailConfig("", lookahead))
		options := original
		if _, err := ResolveLX(&options); err != nil {
			t.Fatal(err)
		}
		if got := sniffLookahead(t, options, 1); got != nil {
			t.Fatalf("%s: an off tcp_lookahead must be dropped, got %+v", lookahead, got)
		}
		// ResolveLX works on a copy: the caller's rules keep the key. An empty
		// object is gone already at decode (badjson), which is the same off.
		if lookahead != `{}` && sniffLookahead(t, original, 1) == nil {
			t.Fatalf("%s: the caller's route.rules were written through", lookahead)
		}
	}
	// The on forms stay as written and survive a round trip.
	for _, test := range []struct{ block, lookahead, want string }{
		{`true`, `true`, `"tcp_lookahead":true`},
		{`true`, `{"ip_version":[6]}`, `"tcp_lookahead":{"ip_version":[6]}`},
		{`true`, `{"ip_version":[6],"allowed_ips":true}`, `"tcp_lookahead":{"ip_version":[6],"allowed_ips":true}`},
		{`{"ip_version":true}`, `{"ip_version":[4,6],"allowed_ips":false}`, `"tcp_lookahead":{"ip_version":[4,6],"allowed_ips":false}`},
	} {
		options, resolved := mustResolveLX(t, fastFailConfig(test.block, test.lookahead))
		content, err := json.Marshal(options)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(content), test.want) {
			t.Fatalf("%s: canonical %s lacks %s", test.lookahead, content, test.want)
		}
		again, resolvedAgain := mustResolveLX(t, string(content))
		if resolvedAgain.FastFail != resolved.FastFail ||
			!reflect.DeepEqual(sniffLookahead(t, again, 1), sniffLookahead(t, options, 1)) {
			t.Fatalf("%s: the round trip changed the values: %s", test.lookahead, content)
		}
	}
	options, _ := mustResolveLX(t, fastFailConfig(`{"ip_version":true}`, ""))
	content, _ := json.Marshal(options.LX)
	if string(content) != `{"fast_fail":{"ip_version":true}}` {
		t.Fatalf("canonical block %s", content)
	}
}

func TestFastFail_Schema(t *testing.T) {
	t.Parallel()
	for _, root := range []reflect.Type{reflect.TypeFor[LXOptions](), reflect.TypeFor[RouteActionSniff]()} {
		content, err := schema.Generate(context.Background(), root)
		if err != nil {
			t.Fatal(err)
		}
		for _, fragment := range []string{`"allowed_ips"`, `"ip_version"`} {
			if !strings.Contains(string(content), fragment) {
				t.Fatalf("%s schema lacks %s", root, fragment)
			}
		}
	}
}
