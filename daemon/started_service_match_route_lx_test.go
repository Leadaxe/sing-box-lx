//go:build with_lx_command

package daemon

import (
	"context"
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
	boxDNS "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport/fakeip"
	"github.com/sagernet/sing-box/dns/transport/hosts"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/direct"
	"github.com/sagernet/sing-box/protocol/group"
	"github.com/sagernet/sing-box/protocol/mixed"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// lx: SPEC 139 §3.7 — MatchRoute over a real box: the rule, the rule set inside
// it, the other sets that hold the target, the node behind the groups.

func matchRouteService(t *testing.T, config string) *StartedService {
	t.Helper()
	inboundRegistry := inbound.NewRegistry()
	mixed.RegisterInbound(inboundRegistry)
	outboundRegistry := outbound.NewRegistry()
	direct.RegisterOutbound(outboundRegistry)
	group.RegisterSelector(outboundRegistry)
	dnsRegistry := boxDNS.NewTransportRegistry()
	hosts.RegisterTransport(dnsRegistry)
	fakeip.RegisterTransport(dnsRegistry)
	ctx := box.Context(context.Background(), inboundRegistry, outboundRegistry, endpoint.NewRegistry(), dnsRegistry, boxservice.NewRegistry(), certificate.NewRegistry())
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	require.NoError(t, err)
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err)
	require.NoError(t, instance.Start())
	t.Cleanup(func() { instance.Close() })
	return &StartedService{
		serviceStatus: &ServiceStatus{Status: ServiceStatus_STARTED},
		instance: &Instance{
			ctx:                   ctx,
			urlTestHistoryStorage: urltest.NewHistoryStorage(),
			outboundManager:       service.FromContext[adapter.OutboundManager](ctx),
			endpointManager:       service.FromContext[adapter.EndpointManager](ctx),
			router:                service.FromContext[adapter.Router](ctx),
		},
	}
}

func matchRoute(t *testing.T, service *StartedService, request *MatchRouteRequest) *MatchRouteResponse {
	t.Helper()
	response, err := service.MatchRoute(context.Background(), request)
	require.NoError(t, err)
	return response
}

func notEvaluatedRules(response *MatchRouteResponse) []int32 {
	var rules []int32
	for _, it := range response.NotEvaluated {
		rules = append(rules, it.RuleIndex)
	}
	return rules
}

const matchRouteOutbounds = `
  "outbounds": [
    {"type": "direct", "tag": "direct"},
    {"type": "direct", "tag": "node"},
    {"type": "selector", "tag": "inner", "outbounds": ["direct", "node"], "default": "node"},
    {"type": "selector", "tag": "proxy", "outbounds": ["direct", "inner"], "default": "inner"}
  ]`

const matchRouteConfig = `{
  "log": {"disabled": true},
  "dns": {
    "servers": [{"type": "hosts", "tag": "hosts", "predefined": {"known.test": "192.0.2.1"}}],
    "rules": [{"rule_set": ["dns-only"], "action": "reject"}]
  },` + matchRouteOutbounds + `,
  "route": {
    "final": "direct",
    "rule_set": [
      {"type": "inline", "tag": "ads", "rules": [{"domain_suffix": "ads.test"}]},
      {"type": "inline", "tag": "video", "rules": [{"domain_suffix": ["video.test", "xn--e1afmkfd.xn--p1ai"]}]},
      {"type": "inline", "tag": "wide", "rules": [{"domain_suffix": ["video.test", "wide.test"]}]},
      {"type": "inline", "tag": "nets", "rules": [{"ip_cidr": "10.1.0.0/16"}]},
      {"type": "inline", "tag": "lan", "rules": [{"ip_cidr": "192.168.0.0/16"}]},
      {"type": "inline", "tag": "logic", "rules": [{"domain_suffix": "logic.test"}]},
      {"type": "inline", "tag": "dns-only", "rules": [{"domain_suffix": "video.test"}]},
      {"type": "inline", "tag": "unused", "rules": [{"domain_suffix": "video.test"}]}
    ],
    "rules": [
      {"rule_set": ["ads", "video"], "outbound": "proxy"},
      {"rule_set": ["wide"], "outbound": "node"},
      {"domain": ["own.test"], "rule_set": ["ads"], "outbound": "node"},
      {"rule_set": ["nets"], "action": "reject"},
      {"rule_set": ["lan"], "rule_set_ip_cidr_match_source": true, "outbound": "node"},
      {"type": "logical", "mode": "and", "rules": [{"port": 1000}, {"rule_set": ["ads", "logic"]}], "outbound": "node"},
      {"type": "logical", "mode": "or", "rules": [{"domain": "first.logic.test"}, {"rule_set": ["logic"]}], "outbound": "node"},
      {"type": "logical", "mode": "and", "rules": [{"domain": "inverted.test"}, {"rule_set": ["ads"], "invert": true}], "outbound": "node"},
      {"network": "udp", "port": 53, "action": "hijack-dns"}
    ]
  }
}`

func TestMatchRoute_LX(t *testing.T) {
	service := matchRouteService(t, matchRouteConfig)
	for _, testCase := range []struct {
		name    string
		request *MatchRouteRequest
		index   int32
		action  string
		chain   []string
		ruleSet string
		sets    []string
		open    []int32 // rules left open: rule 3 wants the address of a domain
	}{
		{
			"the second set of the first rule; the set of the next rule holds it too",
			&MatchRouteRequest{Target: " https://Sub.VIDEO.test./watch?v=1 "},
			0, "route",
			[]string{"proxy", "inner", "node"},
			"video",
			[]string{"video", "wide", "dns-only"},
			nil,
		},
		{"the next rule", &MatchRouteRequest{Target: "wide.test"}, 1, "route", []string{"node"}, "wide", []string{"wide"}, nil},
		{"national letters", &MatchRouteRequest{Target: "Пример.РФ"}, 0, "route", []string{"proxy", "inner", "node"}, "video", []string{"video"}, nil},
		{"by the domain of the rule", &MatchRouteRequest{Target: "own.test"}, 2, "route", []string{"node"}, "", nil, nil},
		{"reject, a set of addresses", &MatchRouteRequest{Target: "10.1.2.3"}, 3, "reject", nil, "nets", []string{"nets"}, nil},
		{
			"a set for the source",
			&MatchRouteRequest{Target: "free.test", Source: &ConnectionTestSource{SourceIP: "192.168.1.5"}},
			4, "route",
			[]string{"node"},
			"lan", nil,
			[]int32{3},
		},
		{"and", &MatchRouteRequest{Target: "a.logic.test:1000"}, 5, "route", []string{"node"}, "logic", []string{"logic"}, []int32{3}},
		{"or, the branch with a set", &MatchRouteRequest{Target: "a.logic.test"}, 6, "route", []string{"node"}, "logic", []string{"logic"}, []int32{3}},
		{"or, the branch without", &MatchRouteRequest{Target: "first.logic.test"}, 6, "route", []string{"node"}, "", []string{"logic"}, []int32{3}},
		{"invert", &MatchRouteRequest{Target: "inverted.test"}, 7, "route", []string{"node"}, "", nil, []int32{3}},
		{"hijack-dns", &MatchRouteRequest{Target: "free.test", Network: "udp", Port: 53}, 8, "hijack-dns", nil, "", nil, []int32{3}},
		{"final", &MatchRouteRequest{Target: "free.test"}, -1, "route", []string{"direct"}, "", nil, []int32{3}},
		{"final, an address", &MatchRouteRequest{Target: "[2001:db8::1]:8443"}, -1, "route", []string{"direct"}, "", nil, nil},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			response := matchRoute(t, service, testCase.request)
			require.Empty(t, response.Error)
			require.Equal(t, testCase.index, response.RuleIndex, response)
			require.Equal(t, testCase.action, response.Action)
			require.Equal(t, testCase.chain, response.Chain)
			if testCase.chain == nil {
				require.Empty(t, response.Outbound)
			} else {
				require.Equal(t, testCase.chain[0], response.Outbound)
			}
			require.Equal(t, testCase.ruleSet, response.RuleSet)
			require.Equal(t, testCase.sets, response.RuleSets)
			require.Equal(t, testCase.open, notEvaluatedRules(response))
			require.Empty(t, response.Addresses)
			require.Empty(t, response.DnsServer+response.DnsRule+response.DnsError)
			if testCase.index < 0 {
				require.Equal(t, "final", response.Rule)
			} else {
				require.NotEmpty(t, response.Rule)
			}
		})
	}

	// None of this counts as traffic of the rules.
	routeCounts, dnsCounts := counts(t, service)
	require.Equal(t, make([]uint64, len(routeCounts)), routeCounts)
	require.Equal(t, make([]uint64, len(dnsCounts)), dnsCounts)
}

// The whole answer as a client gets it; the example in SPEC §3.7 is this text.
func TestMatchRoute_Example_LX(t *testing.T) {
	service := matchRouteService(t, matchRouteConfig)
	want := new(MatchRouteResponse)
	require.NoError(t, protojson.Unmarshal([]byte(`{
  "rule": "rule_set=[ads video]",
  "action": "route",
  "outbound": "proxy",
  "chain": ["proxy", "inner", "node"],
  "ruleSet": "video",
  "ruleSets": ["video", "wide", "dns-only"]
}`), want))
	got := matchRoute(t, service, &MatchRouteRequest{Target: "video.test"})
	require.True(t, proto.Equal(want, got), got)
}

func TestMatchRoute_SelectorFollowsChoice_LX(t *testing.T) {
	service := matchRouteService(t, matchRouteConfig)
	proxy, loaded := service.instance.outboundManager.Outbound("proxy")
	require.True(t, loaded)
	require.True(t, proxy.(*group.Selector).SelectOutbound("direct"))
	require.Equal(t, []string{"proxy", "direct"}, matchRoute(t, service, &MatchRouteRequest{Target: "video.test"}).Chain)
}

func TestMatchRoute_InvalidRequest_LX(t *testing.T) {
	service := matchRouteService(t, matchRouteConfig)
	for _, testCase := range []struct {
		request *MatchRouteRequest
		want    string
	}{
		{&MatchRouteRequest{}, "empty target"},
		{&MatchRouteRequest{Target: "  "}, "empty target"},
		{&MatchRouteRequest{Target: "two words"}, "invalid target"},
		{&MatchRouteRequest{Target: "https://"}, "invalid target"},
		{&MatchRouteRequest{Target: "."}, "invalid target"},
		{&MatchRouteRequest{Target: "a..test"}, "invalid target"},
		{&MatchRouteRequest{Target: "a.test:70000"}, "invalid port"},
		{&MatchRouteRequest{Target: "a.test", Port: 70000}, "invalid port"},
		{&MatchRouteRequest{Target: "a.test", SourcePort: 70000}, "invalid source port"},
		{&MatchRouteRequest{Target: "a.test", Network: "icmp"}, "invalid network"},
		{&MatchRouteRequest{Target: "192.0.2.1", Domain: "a..test"}, "invalid domain"},
		{&MatchRouteRequest{Target: "a.test", Source: &ConnectionTestSource{SourceIP: "x"}}, "invalid sourceIP"},
		{&MatchRouteRequest{Target: "a.test", Source: &ConnectionTestSource{Inbound: "absent"}}, "inbound not found"},
	} {
		response := matchRoute(t, service, testCase.request)
		require.Contains(t, response.Error, testCase.want, testCase.request)
		require.Equal(t, int32(-1), response.RuleIndex)
		require.Empty(t, response.Rule)
	}

	service.serviceStatus = &ServiceStatus{Status: ServiceStatus_STOPPING}
	_, err := service.MatchRoute(context.Background(), &MatchRouteRequest{Target: "a.test"})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
}

func TestMatchRouteTarget_LX(t *testing.T) {
	for _, testCase := range []struct {
		target string
		port   uint32
		want   matchRouteTarget
	}{
		{"example.org", 0, matchRouteTarget{"https", "example.org", "", 443}},
		{"Example.ORG.", 0, matchRouteTarget{"https", "example.org", "", 443}},
		{"example.org:80", 0, matchRouteTarget{"http", "example.org", "", 80}},
		{"example.org:8443/path", 0, matchRouteTarget{"", "example.org", "", 8443}},
		{"http://example.org/", 0, matchRouteTarget{"http", "example.org", "", 80}},
		{"HTTPS://example.org:8443/", 0, matchRouteTarget{"https", "example.org", "", 8443}},
		{"example.org:80", 443, matchRouteTarget{"https", "example.org", "", 443}},
		{"r3---sn-abc.example", 0, matchRouteTarget{"https", "r3---sn-abc.example", "", 443}},
		{"_dmarc.example.org", 0, matchRouteTarget{"https", "_dmarc.example.org", "", 443}},
		{"http://ПРИМЕР.рф/страница", 0, matchRouteTarget{"http", "xn--e1afmkfd.xn--p1ai", "", 80}},
		{"router", 0, matchRouteTarget{"https", "router", "", 443}},
		{"192.0.2.1", 0, matchRouteTarget{"https", "192.0.2.1", "", 443}},
		{"192.0.2.1:22", 0, matchRouteTarget{"", "192.0.2.1", "", 22}},
		{"2001:db8::1", 0, matchRouteTarget{"https", "2001:db8::1", "", 443}},
		{"https://[2001:db8::1]:8443", 0, matchRouteTarget{"https", "2001:db8::1", "", 8443}},
		{"::ffff:192.0.2.1", 0, matchRouteTarget{"https", "192.0.2.1", "", 443}},
	} {
		got, err := parseMatchRouteTarget(&MatchRouteRequest{Target: testCase.target, Port: testCase.port})
		require.NoError(t, err, testCase.target)
		require.Equal(t, testCase.want, got, testCase.target)
	}
}

// Every value a rule takes from the connection itself can be given in the
// request, and each one changes the rule that matches.
func TestMatchRoute_EveryField_LX(t *testing.T) {
	service := matchRouteService(t, `{
  "log": {"disabled": true},
  "dns": {"servers": [{"type": "hosts", "tag": "hosts"}]},
  "inbounds": [{"type": "mixed", "tag": "app-in", "listen": "127.0.0.1", "listen_port": 0}],`+matchRouteOutbounds+`,
  "route": {
    "final": "direct",
    "rules": [
      {"action": "sniff", "timeout": "1m"},
      {"inbound": "app-in", "outbound": "node"},
      {"auth_user": "alice", "outbound": "node"},
      {"protocol": "quic", "outbound": "node"},
      {"client": "chromium", "outbound": "node"},
      {"domain": "named.test", "outbound": "node"},
      {"port": 8443, "outbound": "node"},
      {"source_ip_cidr": "192.168.1.0/24", "outbound": "node"},
      {"source_port": 5000, "outbound": "node"},
      {"source_mac_address": "00:11:22:33:44:55", "outbound": "node"},
      {"source_hostname": "tv", "outbound": "node"},
      {"process_name": "app", "outbound": "node"},
      {"process_path": "/usr/bin/path", "outbound": "node"},
      {"package_name": "com.example", "outbound": "node"},
      {"user_id": 1000, "outbound": "node"},
      {"user": "bob", "outbound": "node"},
      {"network": "udp", "outbound": "node"},
      {"ip_cidr": "198.51.100.0/24", "outbound": "node"},
      {"domain": "target.test", "outbound": "node"},
      {"user_id": 0, "outbound": "node"},
      {"ip_version": 6, "outbound": "node"}
    ]
  }
}`)
	for _, testCase := range []struct {
		name  string
		index int32
		set   func(request *MatchRouteRequest)
	}{
		{"nothing", -1, func(*MatchRouteRequest) {}},
		{"inbound", 1, func(it *MatchRouteRequest) { it.Source.Inbound = "app-in" }},
		{"auth_user", 2, func(it *MatchRouteRequest) { it.Source.AuthUser = "alice" }},
		{"protocol", 3, func(it *MatchRouteRequest) { it.Protocol = "quic" }},
		{"client", 4, func(it *MatchRouteRequest) { it.Client = "chromium" }},
		{"domain", 5, func(it *MatchRouteRequest) { it.Domain = "Named.test." }},
		{"port", 6, func(it *MatchRouteRequest) { it.Port = 8443 }},
		{"source_ip", 7, func(it *MatchRouteRequest) { it.Source.SourceIP = "192.168.1.20" }},
		{"source_port", 8, func(it *MatchRouteRequest) { it.SourcePort = 5000 }},
		{"source_mac_address", 9, func(it *MatchRouteRequest) { it.Source.SourceMAC = "00:11:22:33:44:55" }},
		{"source_hostname", 10, func(it *MatchRouteRequest) { it.SourceHostname = "tv" }},
		{"process_name", 11, func(it *MatchRouteRequest) { it.Source.ProcessPath = "/opt/app" }},
		{"process_path", 12, func(it *MatchRouteRequest) { it.Source.ProcessPath = "/usr/bin/path" }},
		{"package_name", 13, func(it *MatchRouteRequest) { it.Source.PackageName = "com.example" }},
		{"user_id", 14, func(it *MatchRouteRequest) { it.Source.Uid = 1000 }},
		{"user", 15, func(it *MatchRouteRequest) { it.User = "bob" }},
		{"network", 16, func(it *MatchRouteRequest) { it.Network = "udp" }},
		{"address", 17, func(it *MatchRouteRequest) { it.Target = "198.51.100.7" }},
		{"target domain", 18, func(it *MatchRouteRequest) { it.Target = "target.test" }},
		{"root", 19, func(it *MatchRouteRequest) { it.User = "root" }},
		{"ip_version", 20, func(it *MatchRouteRequest) { it.Target = "2001:db8::1" }},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			request := &MatchRouteRequest{Target: "192.0.2.1", Source: &ConnectionTestSource{}}
			testCase.set(request)
			response := matchRoute(t, service, request)
			require.Empty(t, response.Error)
			require.Equal(t, testCase.index, response.RuleIndex, response)
		})
	}
}

const matchRouteDNSConfig = `{
  "log": {"disabled": true},
  "dns": {
    "servers": [
      {"type": "hosts", "tag": "hosts", "predefined": {
        "ip.test": "10.1.2.3", "resolved.test": "10.1.9.9", "plain.test": "192.0.2.1", "named.test": "192.0.2.2"
      }},
      {"type": "fakeip", "tag": "fake", "inet4_range": "198.18.0.0/15"}
    ],
    "rules": [
      {"domain": ["blocked.test", "unresolved.test"], "action": "reject"},
      {"domain": "ip.test", "server": "hosts"},
      {"domain": "fake.test", "query_type": ["A", "AAAA"], "server": "fake"}
    ],
    "final": "hosts"
  },` + matchRouteOutbounds + `,
  "route": {
    "final": "direct",
    "rule_set": [{"type": "inline", "tag": "nets", "rules": [{"ip_cidr": "10.1.0.0/16"}]}],
    "rules": [
      {"action": "sniff", "timeout": "1m"},
      {"domain": ["resolved.test", "unresolved.test"], "action": "resolve"},
      {"protocol": "quic", "domain": "named.test", "action": "reject"},
      {"rule_set": "nets", "outbound": "node"},
      {"domain_suffix": "test", "outbound": "proxy"}
    ]
  }
}`

// A connection through TUN comes with the address DNS gave, not with the domain:
// the same site then matches another rule.
func TestMatchRoute_AppDNS_LX(t *testing.T) {
	service := matchRouteService(t, matchRouteDNSConfig)

	byName := matchRoute(t, service, &MatchRouteRequest{Target: "ip.test"})
	require.Equal(t, int32(4), byName.RuleIndex, byName)
	require.Empty(t, byName.RuleSets)
	require.Empty(t, byName.Addresses)
	require.Len(t, byName.NotEvaluated, 1)
	require.Equal(t, int32(3), byName.NotEvaluated[0].RuleIndex)
	require.Equal(t, "rule_set=nets", byName.NotEvaluated[0].Rule)
	require.Equal(t, "the address of the domain is unknown", byName.NotEvaluated[0].Reason)

	byAddress := matchRoute(t, service, &MatchRouteRequest{Target: "ip.test", AppDNS: true})
	require.Empty(t, byAddress.DnsError)
	require.Equal(t, int32(3), byAddress.RuleIndex, byAddress)
	require.Equal(t, "nets", byAddress.RuleSet)
	require.Equal(t, []string{"nets"}, byAddress.RuleSets)
	require.Equal(t, []string{"10.1.2.3"}, byAddress.Addresses)
	require.Equal(t, "hosts", byAddress.DnsServer)
	require.Equal(t, "dns[1] domain=ip.test => route(hosts)", byAddress.DnsRule)
	require.Empty(t, byAddress.NotEvaluated)

	// The sniffer gives the name back, so the domain rules still work.
	named := matchRoute(t, service, &MatchRouteRequest{Target: "plain.test", AppDNS: true})
	require.Equal(t, int32(4), named.RuleIndex, named)
	require.Equal(t, "final", named.DnsRule)

	// A fake address is mapped back to the domain by the router.
	fake := matchRoute(t, service, &MatchRouteRequest{Target: "fake.test", AppDNS: true})
	require.Equal(t, int32(4), fake.RuleIndex, fake)
	require.Equal(t, "fake", fake.DnsServer)
	require.Len(t, fake.Addresses, 1)

	// An address in target: there is nothing to ask.
	literal := matchRoute(t, service, &MatchRouteRequest{Target: "10.1.2.3", AppDNS: true})
	require.Equal(t, int32(3), literal.RuleIndex, literal)
	require.Empty(t, literal.DnsServer+literal.DnsRule+literal.DnsError)
}

func TestMatchRoute_DNSError_LX(t *testing.T) {
	service := matchRouteService(t, matchRouteDNSConfig)
	blocked := matchRoute(t, service, &MatchRouteRequest{Target: "blocked.test", AppDNS: true})
	require.Empty(t, blocked.Error)
	require.NotEmpty(t, blocked.DnsError)
	require.Contains(t, blocked.DnsRule, "dns[0] ")
	require.Empty(t, blocked.DnsServer)
	require.Empty(t, blocked.Addresses)
	require.Equal(t, int32(4), blocked.RuleIndex, blocked)
	require.Equal(t, []int32{3}, notEvaluatedRules(blocked))

	absent := matchRoute(t, service, &MatchRouteRequest{Target: "absent.test", AppDNS: true})
	require.NotEmpty(t, absent.DnsError)
	require.Equal(t, int32(4), absent.RuleIndex, absent)
}

// A `resolve` rule asks DNS itself; its failure refuses the connection there.
func TestMatchRoute_ResolveRule_LX(t *testing.T) {
	service := matchRouteService(t, matchRouteDNSConfig)
	resolved := matchRoute(t, service, &MatchRouteRequest{Target: "resolved.test"})
	require.Equal(t, int32(3), resolved.RuleIndex, resolved)
	require.Equal(t, []string{"10.1.9.9"}, resolved.Addresses)
	require.Equal(t, []string{"nets"}, resolved.RuleSets)
	require.Empty(t, resolved.NotEvaluated)

	failed := matchRoute(t, service, &MatchRouteRequest{Target: "unresolved.test"})
	require.NotEmpty(t, failed.Error)
	require.Equal(t, int32(1), failed.RuleIndex, failed)
	require.Equal(t, "resolve", failed.Action)
	require.Empty(t, failed.Outbound)
}

// UDP: nothing is sent, so the sniffer has nothing to read. It must not wait its
// timeout out, and a rule on what it would have found is named as open.
func TestMatchRoute_UDPSniff_LX(t *testing.T) {
	service := matchRouteService(t, matchRouteDNSConfig)
	started := time.Now()
	silent := matchRoute(t, service, &MatchRouteRequest{Target: "named.test", Network: "udp", AppDNS: true})
	require.Less(t, time.Since(started), 30*time.Second)
	require.Equal(t, int32(-1), silent.RuleIndex, silent)
	require.Equal(t, []int32{1, 2, 4}, notEvaluatedRules(silent))
	require.Equal(t, "the domain of the connection is unknown; the protocol of the connection is unknown", silent.NotEvaluated[1].Reason)

	quic := matchRoute(t, service, &MatchRouteRequest{Target: "named.test", Network: "udp", AppDNS: true, Protocol: "quic"})
	require.Equal(t, int32(2), quic.RuleIndex, quic)
	require.Equal(t, "reject", quic.Action)
	require.Empty(t, quic.NotEvaluated)
}
