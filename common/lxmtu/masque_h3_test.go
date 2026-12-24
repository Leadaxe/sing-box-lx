package lxmtu

import (
	"strings"
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
)

// SPEC 196 R9: the mtu filled in by profile cloudflare is a default for the
// alignment: fill lowers it, while a written 1300 is kept with a warning.
func TestResolverMASQUEProfileMTU(t *testing.T) {
	t.Parallel()
	for _, byProfile := range []bool{true, false} {
		warp := masque("162.159.192.1", "wg-out", 1300)
		warp.MTUByProfile = byProfile
		node := hy2("1.2.3.4", "warp", 0)
		g := (&graph{}).ep("wg-out", C.TypeWireGuard, wg("5.6.7.8", "", 1370)).
			ep("warp", C.TypeMASQUEClient, warp).
			out("hy2", C.TypeHysteria2, node)
		decision := findDecision(g.align(t, Policy{Mode: ModeFill}), "warp", "mtu")
		want := uint32(1300)
		if byProfile {
			want = 1291 // 1370 − 79
		}
		if warp.MTU != want || node.InitialPacketSize != int(want)-28 || decision == nil || (decision.Warning == "") != byProfile {
			t.Fatalf("by profile %v: mtu %d hy2 %d %+v", byProfile, warp.MTU, node.InitialPacketSize, decision)
		}
	}
}

// SPEC 196 R7: nodes above a masque-client that may run over HTTP/3 are
// aligned to what the tunnel carries, not to the configured mtu.
func TestResolverOverMASQUEHTTP3Limit(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		version  int
		mtu      uint32
		server   string
		wantHY2  int
		wantWG   uint32
		capacity int
	}{
		{"version unset v4", 0, 1440, "1.2.3.4", 1380, 1348, 1408},
		{"version unset v6", 0, 1440, "2606:4700:104::2", 1360, 1328, 1408},
		{"version 3 v4", 3, 1440, "1.2.3.4", 1380, 1348, 1408},
		{"version 2 v4", 2, 1440, "1.2.3.4", 1412, 1380, 1440},
		{"version 1 v4", 1, 1440, "1.2.3.4", 1412, 1380, 1440},
		{"at the limit", 3, 1408, "1.2.3.4", 1380, 1348, 1408},
		{"below the limit", 3, 1400, "1.2.3.4", 1372, 1340, 1400},
		{"mtu unset", 0, 0, "1.2.3.4", 1252, 1220, 1280},
	}
	for _, tc := range cases {
		for _, detour := range []string{"warp", "sel"} {
			t.Run(tc.name+" via "+detour, func(t *testing.T) {
				warp := masque("162.159.192.1", "", tc.mtu)
				warp.Version = tc.version
				node := hy2(tc.server, detour, 0)
				exit := wg(tc.server, detour, 1420)
				g := (&graph{}).ep("warp", C.TypeMASQUEClient, warp).
					ep("exit", C.TypeWireGuard, exit).
					out("sel", C.TypeSelector, &option.SelectorOutboundOptions{Outbounds: []option.OutboundReference{{Tag: "warp"}}}).
					out("hy2", C.TypeHysteria2, node)
				decisions := g.align(t, Policy{})
				if node.InitialPacketSize != tc.wantHY2 || exit.MTU != tc.wantWG {
					t.Fatalf("hy2 %d wg %d, want %d %d", node.InitialPacketSize, exit.MTU, tc.wantHY2, tc.wantWG)
				}
				if warp.MTU != tc.mtu || findDecision(decisions, "warp", "mtu") != nil {
					t.Fatalf("the endpoint's own mtu changed: %d", warp.MTU)
				}
				if value, reason, _ := NewResolver(g.outbounds, g.endpoints, Policy{}).Capacity(detour); value != tc.capacity {
					t.Fatalf("capacity %d (%s), want %d", value, reason, tc.capacity)
				} else if limited := strings.Contains(reason, "mtu 1440, HTTP/3 limit 1408"); limited != (tc.mtu == 1440 && tc.capacity == 1408) {
					t.Fatalf("reason %q", reason)
				}
			})
		}
	}
}
