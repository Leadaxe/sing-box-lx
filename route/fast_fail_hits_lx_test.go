//go:build with_lx_command

package route

import (
	"reflect"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 187 — the SPEC 167 rule counters under lx.fast_fail (ALGORITHM
// H1–H4).

func TestFastFail_H1_H2_H3_Counters(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "wg-v4", `[
		{"action":"sniff","tcp_lookahead":true},
		{"action":"route-options","port":25,"override_port":2525},
		{"port":2525,"action":"reject"},
		{"port":8080,"outbound":"wg-v4"}]`)
	ffRun(t, router,
		ffCase{name: "H1 a reject rule in the lookahead", destination: ffV6Port25, want: ffReject},
		ffCase{name: "H1 a route refused in the lookahead", destination: "[2001:db8::1]:8080", want: ffReject},
		ffCase{name: "H1 the final outbound", destination: ffV6, want: ffReject},
		ffCase{name: "H2 an accept counts nothing", destination: ffV4, want: ffContinue},
	)
	// H3: the sniff and route-options lines the refused flows passed are not
	// counted.
	if hits, want := router.RuleHits(), []uint64{0, 0, 1, 1, 1}; !reflect.DeepEqual(hits, want) {
		t.Fatalf("hits %v, want %v", hits, want)
	}
	router, _ = newFastFailRouterLx(t, ffOn, "direct-out", `[{"action":"sniff"},{"outbound":"wg-v4"}]`)
	ffRun(t, router, ffCase{name: "H1 UDP at the route rule", network: N.NetworkUDP, destination: ffV6, firstPacket: []byte{1}, want: ffReject})
	if hits, want := router.RuleHits(), []uint64{0, 1, 0}; !reflect.DeepEqual(hits, want) {
		t.Fatalf("UDP hits %v, want %v", hits, want)
	}
}

// H4: in the auto_redirect queue a TCP reject is counted there, a UDP reject
// is left to the TUN.
func TestFastFail_H4_QueueCounters(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "wg-v4", `[{"action":"sniff","tcp_lookahead":true}]`)
	for _, network := range []string{N.NetworkTCP, N.NetworkUDP} {
		result := router.PreMatch(adapter.InboundContext{
			Inbound:         "tun-in",
			InboundType:     C.TypeTun,
			Network:         network,
			Source:          M.ParseSocksaddr("172.19.0.1:50000"),
			Destination:     M.ParseSocksaddr(ffV6),
			PreMatchQueueLx: true,
		}, []byte{1})
		if result.Action != ffReject {
			t.Fatalf("%s: verdict %d", network, result.Action)
		}
	}
	if hits, want := router.RuleHits(), []uint64{0, 1}; !reflect.DeepEqual(hits, want) {
		t.Fatalf("hits %v, want %v", hits, want)
	}
}
