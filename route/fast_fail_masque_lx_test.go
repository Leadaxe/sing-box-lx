package route

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/protocol/masque"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 187 — the masque-client endpoint in the early pass (ALGORITHM J2,
// J3). The endpoint answers flow to every destination; the judgement comes
// before that answer, for UDP, for TCP without a sniff line and in the TCP
// lookahead.

// The real types: masque-client has the ip_version facts and a packet port,
// no allowed_ips; masque-server and the masque outbound have no judgement.
func TestFastFail_J2_MASQUETypes(t *testing.T) {
	var client any = (*masque.ClientEndpoint)(nil)
	if _, isFacts := client.(fastFailAddressesLx); !isFacts {
		t.Fatal("masque-client must have the ip_version facts")
	}
	if _, isFlow := client.(adapter.FlowOutbound); !isFlow {
		t.Fatal("masque-client must be a flow outbound")
	}
	if _, isAllowed := client.(fastFailAllowedLx); isAllowed {
		t.Fatal("masque-client has no allowed_ips")
	}
	for _, other := range []any{(*masque.ServerEndpoint)(nil), (*masque.Outbound)(nil)} {
		if _, isFacts := other.(fastFailAddressesLx); isFacts {
			t.Fatalf("%T must not be judged", other)
		}
	}
}

// ffMASQUEClient is a masque-client endpoint: ip_version facts, no
// allowed_ips.
type ffMASQUEClient struct {
	ffFlow
	inet4, inet6 netip.Addr
	unknown      bool
}

func (o *ffMASQUEClient) FastFailAddressesLx() (netip.Addr, netip.Addr, uint32, bool) {
	if o.unknown {
		return netip.Addr{}, netip.Addr{}, 0, false
	}
	return o.inet4, o.inet6, 1280, true
}

// ffMASQUE adds warp-v4, a masque-client endpoint with only an IPv4 address
// (from the config, or assigned by a live session), and masque-down, one
// without a session and without `address`.
func ffMASQUE(router *Router) {
	manager := router.outbound.(*ffOutboundManager)
	manager.outbounds["warp-v4"] = &ffMASQUEClient{
		ffFlow: ffFlow{ffOutbound: ffOutbound{C.TypeMASQUEClient, "warp-v4"}, preMatch: adapter.PreMatchFlow},
		inet4:  netip.MustParseAddr("172.16.0.2"),
	}
	manager.outbounds["masque-down"] = &ffMASQUEClient{
		ffFlow:  ffFlow{ffOutbound: ffOutbound{C.TypeMASQUEClient, "masque-down"}, preMatch: adapter.PreMatchFlow},
		unknown: true,
	}
}

func TestFastFail_S21_MASQUEClientWithoutIPv6(t *testing.T) {
	router, logger := newFastFailRouterLx(t, ffOn, "warp-v4", `[{"action":"sniff","tcp_lookahead":{"ip_version":[6]}}]`)
	ffMASQUE(router)
	ffRun(t, router,
		ffCase{name: "UDP IPv6", network: N.NetworkUDP, destination: "[2001:db8::53]:53", firstPacket: ffDNSQuery, want: ffReject},
		ffCase{name: "UDP IPv4 flows", network: N.NetworkUDP, destination: "8.8.4.4:53", firstPacket: ffDNSQuery, want: ffFlowed},
		ffCase{name: "TCP IPv6 in the lookahead", destination: ffV6, want: ffReject},
		ffCase{name: "TCP IPv4 stops at sniff", destination: ffV4, want: ffContinue},
	)
	want := "outbound/masque-client[warp-v4] has no IPv6 address"
	lines := logger.fastFailLines()
	if len(lines) != 2 {
		t.Fatalf("G1 lines %q", lines)
	}
	for _, line := range lines {
		if !strings.HasSuffix(line, want) {
			t.Fatalf("G1 line %q", line)
		}
	}
	router, _ = newFastFailRouterLx(t, ffOn, "direct-out", `[{"outbound":"warp-v4"}]`)
	ffMASQUE(router)
	ffRun(t, router,
		ffCase{name: "TCP IPv6 without sniff", destination: ffV6, want: ffReject},
		ffCase{name: "TCP IPv4 flows", destination: ffV4, want: ffFlowed},
	)
}

func TestFastFail_S22_MASQUEClientWithoutSession(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "masque-down", `[{"action":"sniff","tcp_lookahead":true}]`)
	ffMASQUE(router)
	ffRun(t, router,
		ffCase{name: "UDP IPv6 flows as before", network: N.NetworkUDP, destination: ffV6, firstPacket: []byte{1, 2, 3}, want: ffFlowed},
		ffCase{name: "TCP IPv6 in the lookahead", destination: ffV6, want: ffContinue},
	)
}
