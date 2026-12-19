package route_test

import (
	"context"
	"net"
	"net/netip"
	"testing"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// SPEC 188: one case per rule of ALGORITHM.md, with the number of the rule or of
// the scenario in its name. The rules are asked directly; the same verdicts over a
// real tunnel are in lx-test/hostingress.

const (
	accept  = tun.ActionAccept
	deliver = tun.ActionFlow
	reject  = tun.ActionReject
	drop    = tun.ActionDrop
	hijack  = tun.ActionHijackDNS
)

const (
	ruleClosed     = `{"inbound":"wg","action":"reject"}`
	ruleDevice     = `{"inbound":"wg","ip_cidr":["127.0.0.0/8","::1/128"],"outbound":"direct"}`
	ruleLocal      = `{"inbound":"wg","ip_is_private":true,"outbound":"direct"}`
	ruleGateway    = `{"inbound":"wg","outbound":"vpn"}`
	ruleSniff      = `{"action":"sniff"}`
	ruleDNS        = `{"type":"logical","mode":"or","rules":[{"protocol":"dns"},{"port":53}],"action":"hijack-dns"}`
	ruleSSHReject  = `{"protocol":"ssh","action":"reject"}`
	ruleSSHDirect  = `{"protocol":"ssh","outbound":"direct"}`
	ruleSiteProxy  = `{"rule_set":"sites","outbound":"vpn"}`
	ruleAdsReject  = `{"rule_set":"sites","action":"reject"}`
	ruleDirectTail = `{"inbound":"wg","outbound":"direct"}`
)

func TestHostIngressLx(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		rules   string
		final   string
		network string
		port    uint16
		want    tun.FlowAction
	}{
		{name: "S1 P2 closed", rules: ruleClosed, want: reject},
		{name: "S1 P2 closed, UDP", rules: ruleClosed, network: "udp", want: reject},
		{name: "P2 drop", rules: `{"inbound":"wg","action":"reject","method":"drop"}`, want: drop},
		{name: "P2 ping reply", rules: `{"inbound":"wg","network":"icmp","action":"reject","method":"reply"}`, network: "icmp", want: accept},
		{name: "S2 P3 access to the device", rules: ruleDevice + "," + ruleClosed, want: deliver},
		{name: "S3 P3 local network", rules: ruleLocal + "," + ruleClosed, want: deliver},
		{name: "S4 S5 P4 gateway", rules: ruleGateway, want: accept},
		{name: "P4 block", rules: `{"inbound":"wg","outbound":"block"}`, want: accept},
		{name: "P4 unknown block", rules: ruleSniff + `,{"protocol":"ssh","outbound":"block"}`, want: accept},
		{name: "S15 P4 override port", rules: `{"inbound":"wg","outbound":"direct","override_port":80}`, want: accept},
		{name: "P4 override address", rules: `{"inbound":"wg","outbound":"direct","override_address":"192.0.2.1"}`, want: accept},
		{name: "P5 bypass to direct", rules: `{"inbound":"wg","action":"bypass","outbound":"direct"}`, want: deliver},
		{name: "P5 bypass elsewhere", rules: `{"inbound":"wg","action":"bypass","outbound":"vpn"}`, want: accept},
		{name: "P6 bypass", rules: `{"inbound":"wg","action":"bypass"},` + ruleClosed, want: reject},
		{name: "P6 resolve", rules: `{"inbound":"wg","action":"resolve"},` + ruleClosed, want: reject},
		{name: "P7 options with an override", rules: `{"inbound":"wg","action":"route-options","override_port":80},` + ruleClosed, want: accept},
		{name: "P7 unknown options with an override", rules: ruleSniff + `,{"protocol":"ssh","action":"route-options","override_port":80},` + ruleClosed, want: accept},
		{name: "P8 options", rules: `{"inbound":"wg","action":"route-options","udp_connect":true},` + ruleClosed, want: reject},
		{name: "S6 P1 P9 launcher, closed", rules: ruleSniff + "," + ruleDNS + "," + ruleClosed, want: reject},
		{name: "S7 P1 P9 launcher, access to the device", rules: ruleSniff + "," + ruleDNS + "," + ruleDevice + "," + ruleClosed, want: deliver},
		{name: "S8 P9 DNS over TCP", rules: ruleSniff + "," + ruleDNS + "," + ruleClosed, port: 53, want: accept},
		{name: "S9 P9 DNS over UDP", rules: ruleDNS + "," + ruleClosed, network: "udp", port: 53, want: hijack},
		{name: "P9 DNS over UDP by port under sniff", rules: ruleSniff + "," + ruleDNS + "," + ruleClosed, network: "udp", port: 53, want: hijack},
		{name: "P9 unknown DNS on port 53", rules: ruleSniff + `,{"protocol":"dns","action":"hijack-dns"},` + ruleClosed, network: "udp", port: 53, want: accept},
		{name: "P9 ping", rules: `{"inbound":"wg","action":"hijack-dns"},` + ruleClosed, network: "icmp", want: reject},
		{name: "S10 S11 unknown reject", rules: ruleSniff + "," + ruleSSHReject + "," + ruleLocal, want: accept},
		{name: "P1 ping under sniff", rules: ruleSniff + "," + ruleSSHReject + "," + ruleLocal, network: "icmp", want: deliver},
		{name: "P1 a name rule above sniff is a plain no", rules: ruleSSHReject + "," + ruleSniff + "," + ruleLocal, want: deliver},
		{name: "S17 E2 asked with loopback, not with the tunnel address", rules: `{"ip_cidr":["10.99.0.0/24","fd99::/64"],"outbound":"vpn"},` + ruleLocal, want: deliver},
		{name: "P11 selector on direct", rules: `{"inbound":"wg","outbound":"select-direct"}`, want: deliver},
		{name: "P11 selector on a tunnel", rules: `{"inbound":"wg","outbound":"select-vpn"}`, want: accept},
		{name: "P11 urltest", rules: `{"inbound":"wg","outbound":"auto"}`, want: accept},
		{name: "S12 F1 no rule", rules: `{"inbound":"wg","network":"udp","port":1716,"outbound":"direct"}`, port: 1716, want: deliver},
		{name: "S12 P3 KDE Connect", rules: `{"inbound":"wg","network":"udp","port":1716,"outbound":"direct"}`, network: "udp", port: 1716, want: deliver},
		{name: "S13 F1 final is a tunnel", rules: ``, want: deliver},
		{name: "S14 F2 final is block", rules: ``, final: "block", want: accept},
		{name: "F2 final is a selector on block", rules: ``, final: "select-block", want: accept},
		{name: "S16 P2 ping", rules: ruleClosed, network: "icmp", want: reject},
		{name: "S18 P12 F1 site list to a tunnel", rules: ruleSniff + "," + ruleSiteProxy, want: deliver},
		{name: "P12 site list to a tunnel, then direct", rules: ruleSniff + "," + ruleSiteProxy + "," + ruleDirectTail, want: deliver},
		{name: "S19 unknown reject by a list", rules: ruleSniff + "," + ruleAdsReject, want: accept},
		{name: "S20 P12 remembered, then reject", rules: ruleSniff + "," + ruleSSHDirect + "," + ruleClosed, want: accept},
		{name: "P12 remembered, then hijack", rules: ruleSniff + "," + ruleSSHDirect + `,{"port":53,"action":"hijack-dns"}`, network: "udp", port: 53, want: accept},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if testCase.final == "" {
				testCase.final = "vpn"
			}
			router := newHostIngressRouter(t, testCase.rules, testCase.final)
			for _, address := range []string{"10.99.0.1", "fd99::1"} {
				verdict := router.(adapter.HostIngressRouterLx).JudgeHostIngressLx(hostIngressMetadata(testCase.network, address, testCase.port))
				require.Equal(t, testCase.want, verdict.Action, address)
				require.Equal(t, testCase.want == deliver, verdict.WrapTracker != nil)
			}
		})
	}
}

// §9.3: the flood counter of a reject rule is asked once per refused flow and not
// at all when the verdict is left to the full pass.
func TestHostIngressFloodCounterLx(t *testing.T) {
	router := newHostIngressRouter(t, ruleClosed, "vpn").(adapter.HostIngressRouterLx)
	for range 50 {
		require.Equal(t, reject, router.JudgeHostIngressLx(hostIngressMetadata("", "10.99.0.1", 0)).Action)
	}
	require.Equal(t, drop, router.JudgeHostIngressLx(hostIngressMetadata("", "10.99.0.1", 0)).Action)

	router = newHostIngressRouter(t, ruleSniff+","+ruleSSHDirect+","+ruleClosed, "vpn").(adapter.HostIngressRouterLx)
	for range 60 {
		require.Equal(t, accept, router.JudgeHostIngressLx(hostIngressMetadata("", "10.99.0.1", 0)).Action)
	}
	require.Equal(t, reject, router.JudgeHostIngressLx(hostIngressMetadata("icmp", "10.99.0.1", 0)).Action)
}

// D2: a delivered flow reaches the trackers with the asked address, its rule and
// its outbound; without a rule, with "no rule" and the device.
func TestHostIngressTrackersLx(t *testing.T) {
	for _, testCase := range []struct {
		name, rules, rule, outbound string
		chain                       int
	}{
		{"P3", ruleDevice, "inbound=wg ip_cidr=[127.0.0.0/8 ::1/128]", "direct", 1},
		{"P11", `{"inbound":"wg","outbound":"select-direct"}`, "inbound=wg", "direct", 2},
		{"F1", ``, "no rule", "device", 0},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			router := newHostIngressRouter(t, testCase.rules, "vpn")
			tracker := new(recordingTracker)
			router.AppendTracker(tracker)
			verdict := router.(adapter.HostIngressRouterLx).JudgeHostIngressLx(hostIngressMetadata("", "10.99.0.1", 0))
			require.Equal(t, deliver, verdict.Action)
			require.Nil(t, tracker.rule, "nothing is listed before the flow exists")
			verdict.WrapTracker(context.Background(), new(nopFlowTracker))
			require.Equal(t, testCase.rule, tracker.rule.String())
			require.Equal(t, testCase.outbound, tracker.outbound.Tag())
			require.Equal(t, "10.99.0.1:8080", tracker.metadata.Destination.String())
			require.Equal(t, "10.99.0.2:40000", tracker.metadata.Source.String())
			require.Equal(t, "wg", tracker.metadata.Inbound)
			require.Len(t, tracker.metadata.OutboundChain, testCase.chain)
		})
	}
}

// V2: a selector change closes a flow that its rule led through the selector.
func TestHostIngressSelectorInterruptLx(t *testing.T) {
	instance := newHostIngressBox(t, `{"inbound":"wg","outbound":"select-direct"}`, "vpn")
	verdict := instance.Router().(adapter.HostIngressRouterLx).JudgeHostIngressLx(hostIngressMetadata("", "10.99.0.1", 0))
	tracker := verdict.WrapTracker(context.Background(), new(nopFlowTracker))
	handle := &closedHandle{closed: make(chan struct{}, 1)}
	tracker.AttachFlow(handle)
	defer tracker.CloseFlow(tun.FlowCloseReset)
	outbound, _ := instance.Outbound().Outbound("select-direct")
	require.True(t, outbound.(interface{ SelectOutbound(tag string) bool }).SelectOutbound("vpn"))
	<-handle.closed
}

type closedHandle struct{ closed chan struct{} }

func (h *closedHandle) CloseFlow() {
	select {
	case h.closed <- struct{}{}:
	default:
	}
}

type nopFlowTracker struct{}

func (*nopFlowTracker) AttachFlow(tun.FlowHandle)     {}
func (*nopFlowTracker) CountForward(int)              {}
func (*nopFlowTracker) CountReverse(int)              {}
func (*nopFlowTracker) FlowEstablished()              {}
func (*nopFlowTracker) CloseFlow(tun.FlowCloseReason) {}

type recordingTracker struct {
	metadata adapter.InboundContext
	rule     adapter.Rule
	outbound adapter.Outbound
}

func (r *recordingTracker) RoutedConnection(_ context.Context, conn net.Conn, _ adapter.InboundContext, _ adapter.Rule, _ adapter.Outbound) net.Conn {
	return conn
}

func (r *recordingTracker) RoutedPacketConnection(_ context.Context, conn N.PacketConn, _ adapter.InboundContext, _ adapter.Rule, _ adapter.Outbound) N.PacketConn {
	return conn
}

func (r *recordingTracker) RoutedFlow(_ context.Context, metadata adapter.InboundContext, rule adapter.Rule, outbound adapter.Outbound) tun.FlowTracker {
	r.metadata, r.rule, r.outbound = metadata, rule, outbound
	return new(nopFlowTracker)
}

func hostIngressMetadata(network string, address string, port uint16) adapter.InboundContext {
	if network == "" {
		network = "tcp"
	}
	if port == 0 {
		port = 8080
	}
	source, loopback := netip.MustParseAddr("10.99.0.2"), netip.MustParseAddr("127.0.0.1")
	asked := netip.MustParseAddr(address)
	if asked.Is6() {
		source, loopback = netip.MustParseAddr("fd99::2"), netip.IPv6Loopback()
	}
	sourcePort := uint16(40000)
	if network == "icmp" {
		port, sourcePort = 0, 0
	}
	return adapter.InboundContext{
		Inbound:           "wg",
		InboundType:       C.TypeWireGuard,
		Network:           network,
		Source:            M.SocksaddrFrom(source, sourcePort),
		Destination:       M.SocksaddrFrom(loopback, port),
		OriginDestination: M.SocksaddrFrom(asked, port),
	}
}

func newHostIngressRouter(t *testing.T, rules string, final string) adapter.Router {
	return newHostIngressBox(t, rules, final).Router()
}

func newHostIngressBox(t *testing.T, rules string, final string) *box.Box {
	ctx := include.Context(context.Background())
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(`{
"log":{"disabled":true},
"outbounds":[
{"type":"direct","tag":"direct"},
{"type":"block","tag":"block"},
{"type":"socks","tag":"vpn","server":"127.0.0.1","server_port":9},
{"type":"selector","tag":"select-direct","outbounds":["direct","vpn"],"interrupt_exist_connections":true},
{"type":"selector","tag":"select-vpn","outbounds":["vpn","direct"]},
{"type":"selector","tag":"select-block","outbounds":["block"]},
{"type":"urltest","tag":"auto","outbounds":["direct"]}],
"route":{"final":"`+final+`",
"rule_set":[{"type":"inline","tag":"sites","rules":[{"domain_suffix":"a.test"}]}],
"rules":[`+rules+`]}}`))
	require.NoError(t, err)
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err)
	t.Cleanup(func() { instance.Close() })
	require.NoError(t, instance.Start())
	return instance
}
