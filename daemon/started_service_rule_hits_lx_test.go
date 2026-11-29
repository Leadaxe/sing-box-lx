//go:build with_lx_command

package daemon

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/certificate"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/adapter/outbound"
	boxservice "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport/local"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/direct"
	"github.com/sagernet/sing-box/protocol/group"
	"github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
)

// lx: SPECS/TASKS/167-RULE_MATCH_COUNTERS — per-rule match counters over a real
// box, read back through GetRules. Test names carry the rule numbers of SPEC §2.

const ruleHitsConfig = `{
  "log": {"disabled": true},
  "dns": {
    "servers": [{"type": "local", "tag": "local"}],
    "rules": [
      {"domain": ["never.dns.test"], "action": "reject"},
      {"domain": ["reject.dns.test"], "action": "reject"}
    ]
  },
  "outbounds": [
    {"type": "direct", "tag": "direct"},
    {"type": "selector", "tag": "sel", "outbounds": ["direct"]}
  ],
  "route": {
    "final": "sel",
    "rules": [
      {"ip_cidr": ["10.0.0.1/32"], "action": "reject"},
      {"network": "udp", "port": 53, "action": "hijack-dns"},
      {"ip_cidr": ["127.0.0.1/32"], "port": 1, "action": "route-options", "udp_timeout": "1m"},
      {"ip_cidr": ["127.0.0.1/32"], "port": 1, "action": "route", "outbound": "sel"},
      {"domain": ["never.test"], "action": "reject"}
    ]
  }
}`

func ruleHitsService(t *testing.T) (*StartedService, adapter.Router, adapter.DNSRouter) {
	t.Helper()
	outboundRegistry := outbound.NewRegistry()
	direct.RegisterOutbound(outboundRegistry)
	group.RegisterSelector(outboundRegistry)
	dnsRegistry := dns.NewTransportRegistry()
	local.RegisterTransport(dnsRegistry)
	ctx := box.Context(context.Background(), inbound.NewRegistry(), outboundRegistry, endpoint.NewRegistry(), dnsRegistry, boxservice.NewRegistry(), certificate.NewRegistry())
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(ruleHitsConfig))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	if err != nil {
		t.Fatalf("box.New: %v", err)
	}
	if err := instance.Start(); err != nil {
		t.Fatalf("box.Start: %v", err)
	}
	t.Cleanup(func() { instance.Close() })
	router := service.FromContext[adapter.Router](ctx)
	started := &StartedService{
		serviceStatus: &ServiceStatus{Status: ServiceStatus_STARTED},
		instance: &Instance{
			ctx:                   ctx,
			urlTestHistoryStorage: urltest.NewHistoryStorage(),
			outboundManager:       service.FromContext[adapter.OutboundManager](ctx),
			endpointManager:       service.FromContext[adapter.EndpointManager](ctx),
			router:                router,
		},
	}
	return started, router, service.FromContext[adapter.DNSRouter](ctx)
}

// counts reads GetRules and splits the counters into the route and DNS tables,
// checking that every entry carries its own index.
func counts(t *testing.T, s *StartedService) (route, dnsCounts []uint64) {
	t.Helper()
	list, err := s.GetRules(context.Background(), nil)
	if err != nil {
		t.Fatalf("GetRules: %v", err)
	}
	for _, rule := range list.Rules {
		table := &route
		if rule.IsDNS {
			table = &dnsCounts
		}
		if int(rule.Index) != len(*table) {
			t.Fatalf("rule %+v: index %d, want %d", rule, rule.Index, len(*table))
		}
		*table = append(*table, rule.MatchCount)
	}
	return
}

func equalCounts(a, b []uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func waitCounts(t *testing.T, s *StartedService, want []uint64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		route, _ := counts(t, s)
		if equalCounts(route, want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("route counts = %v, want %v", route, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func preMatch(router adapter.Router, network string, destination string) adapter.PreMatchAction {
	return router.PreMatch(adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: "tun",
		Network:     network,
		Source:      M.ParseSocksaddr("172.19.0.2:40000"),
		Destination: M.ParseSocksaddr(destination),
	}, nil).Action
}

// П7, контракт: a fresh core lists every rule with its index and a zero count —
// zeros are listed, the final outbound is no entry.
func TestRuleHits_P7_ZerosListed_LX(t *testing.T) {
	s, _, _ := ruleHitsService(t)
	route, dnsCounts := counts(t, s)
	if !equalCounts(route, []uint64{0, 0, 0, 0, 0}) || !equalCounts(dnsCounts, []uint64{0, 0}) {
		t.Fatalf("fresh counts: route %v, dns %v", route, dnsCounts)
	}
}

// П3: a final verdict of the TUN pre-match counts once, for the rule that made
// it; a flow without a verdict counts nothing there.
func TestRuleHits_P3_PreMatchVerdict_LX(t *testing.T) {
	s, router, _ := ruleHitsService(t)
	if action := preMatch(router, N.NetworkTCP, "10.0.0.1:443"); action != adapter.PreMatchReject {
		t.Fatalf("reject rule: action %v", action)
	}
	if action := preMatch(router, N.NetworkUDP, "10.0.0.53:53"); action != adapter.PreMatchHijackDNS {
		t.Fatalf("hijack-dns rule: action %v", action)
	}
	// route-options then route to a non-flow outbound: Continue, nothing counted.
	if action := preMatch(router, N.NetworkTCP, "127.0.0.1:1"); action != adapter.PreMatchContinue {
		t.Fatalf("route rule: action %v", action)
	}
	// No rule matches: the final outbound, Continue, nothing counted.
	if action := preMatch(router, N.NetworkTCP, "10.9.9.9:80"); action != adapter.PreMatchContinue {
		t.Fatalf("final: action %v", action)
	}
	waitCounts(t, s, []uint64{1, 1, 0, 0, 0})
}

// П1 + П3: a flow that continued past the pre-match is counted once by the main
// matching — the non-final route-options counts as well as the route rule.
func TestRuleHits_P1_MainMatchCountsOnce_LX(t *testing.T) {
	s, router, _ := ruleHitsService(t)
	metadata := adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: "tun",
		Network:     N.NetworkTCP,
		Source:      M.ParseSocksaddr("172.19.0.2:40001"),
		Destination: M.ParseSocksaddr("127.0.0.1:1"),
	}
	if action := router.PreMatch(metadata, nil).Action; action != adapter.PreMatchContinue {
		t.Fatalf("pre-match: action %v", action)
	}
	for i := 0; i < 3; i++ {
		client, server := net.Pipe()
		defer client.Close()
		done := make(chan struct{})
		router.RouteConnectionEx(context.Background(), server, metadata, func(error) { close(done) })
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("the connection to a closed port did not finish")
		}
	}
	waitCounts(t, s, []uint64{0, 0, 3, 3, 0})
}

// П5: a connection test through the router matches rules without counting them.
func TestRuleHits_P5_ConnectionTestNotCounted_LX(t *testing.T) {
	s, _, _ := ruleHitsService(t)
	stream := newRecordingStream(context.Background())
	err := s.StartConnectionTest(&ConnectionTestRequest{Link: "http://127.0.0.1:1/", Depth: ConnectionTestDepth_DEPTH_ROUTE}, stream)
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if route := findStage(stream.finalStages(), "route"); route == nil || attrOf(route, "rule") == "final" {
		t.Fatalf("the test did not match a rule: %v", route)
	}
	route, _ := counts(t, s)
	if !equalCounts(route, []uint64{0, 0, 0, 0, 0}) {
		t.Fatalf("a connection test was counted: %v", route)
	}
}

// П4: a DNS rule counts per query; a rule that never matched stays at zero.
func TestRuleHits_P4_DNSRule_LX(t *testing.T) {
	s, _, dnsRouter := ruleHitsService(t)
	for _, qtype := range []uint16{mDNS.TypeA, mDNS.TypeAAAA} {
		message := new(mDNS.Msg)
		message.SetQuestion("reject.dns.test.", qtype)
		ctx := adapter.WithContext(context.Background(), &adapter.InboundContext{})
		_, _ = dnsRouter.Exchange(ctx, message, adapter.DNSQueryOptions{})
	}
	_, dnsCounts := counts(t, s)
	if !equalCounts(dnsCounts, []uint64{0, 2}) {
		t.Fatalf("dns counts = %v, want [0 2] (A and AAAA are two matches)", dnsCounts)
	}
}
