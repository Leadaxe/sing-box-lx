package route

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 187 — the early pass under lx.fast_fail, on the real
// Router.PreMatch with fake outbounds: the scenarios of ALGORITHM §6 and the
// rules of §4, each test named after its rule or scenario.

type ffOutbound struct {
	outboundType string
	tag          string
}

func (o *ffOutbound) Type() string           { return o.outboundType }
func (o *ffOutbound) Tag() string            { return o.tag }
func (o *ffOutbound) Network() []string      { return []string{N.NetworkTCP, N.NetworkUDP, N.NetworkICMP} }
func (o *ffOutbound) Dependencies() []string { return nil }
func (o *ffOutbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	return nil, io.EOF
}

func (o *ffOutbound) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, io.EOF
}

// ffFlow is an outbound with a packet port; preMatch is its own answer.
type ffFlow struct {
	ffOutbound
	tun.Port
	preMatch adapter.PreMatchAction
}

func (o *ffFlow) PreMatchFlow(network string, destination netip.Addr) adapter.PreMatchAction {
	return o.preMatch
}

// ffTunnel is a tunnel endpoint with the facts of J2.
type ffTunnel struct {
	ffFlow
	inet4, inet6 netip.Addr
	mtu          uint32
	unknown      bool
	allowed      []netip.Prefix
}

func (o *ffTunnel) FastFailAddressesLx() (netip.Addr, netip.Addr, uint32, bool) {
	if o.unknown {
		return netip.Addr{}, netip.Addr{}, 0, false
	}
	return o.inet4, o.inet6, o.mtu, true
}

func (o *ffTunnel) FastFailAllowedLx(address netip.Addr) bool {
	for _, prefix := range o.allowed {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

type ffSelector struct {
	ffOutbound
	members  []string
	selected adapter.Outbound
}

func (g *ffSelector) All() []string                                     { return g.members }
func (g *ffSelector) Selected(network string) adapter.Outbound          { return g.selected }
func (g *ffSelector) AttachConnection(closer io.Closer) (detach func()) { return func() {} }

type ffURLTest struct{ ffSelector }

func (g *ffURLTest) SelectsPerConnectionLx() {}

type ffOutboundManager struct {
	adapter.OutboundManager
	outbounds map[string]adapter.Outbound
	final     string
}

func (m *ffOutboundManager) Outbound(tag string) (adapter.Outbound, bool) {
	outbound, loaded := m.outbounds[tag]
	return outbound, loaded
}
func (m *ffOutboundManager) Default() adapter.Outbound { return m.outbounds[m.final] }

type ffDNSRouter struct{ adapter.DNSRouter }

func (ffDNSRouter) LookupReverseMapping(ip netip.Addr) (string, bool) { return "", false }
func (ffDNSRouter) LookupECHPublicName(domain string) string          { return "" }

type ffDNSTransports struct{ adapter.DNSTransportManager }

func (ffDNSTransports) FakeIP() adapter.FakeIPTransport { return nil }

// ffLogger keeps the debug lines of the router.
type ffLogger struct {
	log.ContextLogger
	access sync.Mutex
	lines  []string
}

func (l *ffLogger) DebugContext(ctx context.Context, args ...any) {
	l.access.Lock()
	defer l.access.Unlock()
	l.lines = append(l.lines, fmt.Sprint(args...))
}

func (l *ffLogger) fastFailLines() []string {
	l.access.Lock()
	defer l.access.Unlock()
	var lines []string
	for _, line := range l.lines {
		if strings.HasPrefix(line, "pre-match: fast-fail reject ") {
			lines = append(lines, line)
		}
	}
	return lines
}

var (
	ffAllowAll = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("::/0")}
	ffWGv4     = func() *ffTunnel {
		return &ffTunnel{ffFlow: ffFlow{ffOutbound: ffOutbound{C.TypeWireGuard, "wg-v4"}, preMatch: adapter.PreMatchFlow}, inet4: netip.MustParseAddr("10.0.0.2"), mtu: 1408, allowed: ffAllowAll}
	}
)

// ffOutbounds is the outbound set of the tests: wg-v4 and awg-v4 have only
// an IPv4 address; wg-10 has both and allowed_ips 10.0.0.0/8; wg-mtu has IPv6
// with MTU 1200; ovpn has no session.
func ffOutbounds() []adapter.Outbound {
	awg := ffWGv4()
	awg.tag = "awg-v4"
	wg10 := &ffTunnel{ffFlow: ffFlow{ffOutbound: ffOutbound{C.TypeWireGuard, "wg-10"}, preMatch: adapter.PreMatchFlow},
		inet4: netip.MustParseAddr("10.0.0.2"), inet6: netip.MustParseAddr("fd00::2"), mtu: 1408,
		allowed: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}
	wgMTU := &ffTunnel{ffFlow: ffFlow{ffOutbound: ffOutbound{C.TypeWireGuard, "wg-mtu"}, preMatch: adapter.PreMatchFlow},
		inet4: netip.MustParseAddr("10.0.0.2"), inet6: netip.MustParseAddr("fd00::2"), mtu: 1200, allowed: ffAllowAll}
	ovpn := &ffTunnel{ffFlow: ffFlow{ffOutbound: ffOutbound{C.TypeOpenVPNClient, "ovpn"}, preMatch: adapter.PreMatchFlow}, unknown: true}
	direct := &ffFlow{ffOutbound: ffOutbound{C.TypeDirect, "direct-out"}, preMatch: adapter.PreMatchContinue}
	bridge := &ffFlow{ffOutbound: ffOutbound{"bridge", "bridge-out"}, preMatch: adapter.PreMatchReject}
	vless := &ffOutbound{C.TypeVLESS, "vless-node"}
	wg := ffWGv4()
	return []adapter.Outbound{
		wg, awg, wg10, wgMTU, ovpn, direct, bridge, vless,
		&ffURLTest{ffSelector{ffOutbound: ffOutbound{C.TypeURLTest, "auto-mixed"}, members: []string{"wg-v4", "vless-node"}, selected: wg}},
		&ffURLTest{ffSelector{ffOutbound: ffOutbound{C.TypeURLTest, "auto-wg"}, members: []string{"wg-v4", "awg-v4"}, selected: wg}},
		&ffSelector{ffOutbound: ffOutbound{C.TypeSelector, "select-wg"}, members: []string{"wg-v4", "direct-out"}, selected: wg},
	}
}

func newFastFailRouterLx(t *testing.T, fastFail option.LXFastFailResolved, final string, rules string) (*Router, *ffLogger) {
	t.Helper()
	var routeOptions option.RouteOptions
	if err := json.UnmarshalContext(context.Background(), []byte(`{"rules":`+rules+`}`), &routeOptions); err != nil {
		t.Fatalf("decode rules: %v", err)
	}
	manager := &ffOutboundManager{outbounds: make(map[string]adapter.Outbound), final: final}
	for _, outbound := range ffOutbounds() {
		manager.outbounds[outbound.Tag()] = outbound
	}
	logger := &ffLogger{ContextLogger: log.NewNOPFactory().NewLogger("router")}
	router := &Router{
		ctx:          context.Background(),
		logger:       logger,
		outbound:     manager,
		dns:          ffDNSRouter{},
		dnsTransport: ffDNSTransports{},
		ruleSetMap:   make(map[string]adapter.RuleSet),
		fastFailLx:   fastFail,
	}
	if err := router.Initialize(routeOptions.Rules, nil); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	return router, logger
}

var ffOn = option.LXFastFailResolved{IPVersion: true, AllowedIPs: true}

func ffPreMatch(router *Router, network string, destination string, firstPacket []byte) adapter.PreMatchResult {
	return router.PreMatch(adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: C.TypeTun,
		Network:     network,
		Source:      M.ParseSocksaddr("172.19.0.1:50000"),
		Destination: M.ParseSocksaddr(destination),
	}, firstPacket)
}

// ffDNSQuery is a DNS query for example.com A.
var ffDNSQuery = []byte{
	0x12, 0x34, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	7, 'e', 'x', 'a', 'm', 'p', 'l', 'e', 3, 'c', 'o', 'm', 0,
	0x00, 0x01, 0x00, 0x01,
}

const (
	ffV6       = "[2001:db8::1]:443"
	ffV6Port25 = "[2001:db8::1]:25"
	ffV4       = "93.184.216.34:443"
	ffV4Port25 = "93.184.216.34:25"
	ffGoogle   = "8.8.8.8:443"
)

type ffCase struct {
	name        string
	network     string
	destination string
	firstPacket []byte
	want        adapter.PreMatchAction
}

func ffRun(t *testing.T, router *Router, cases ...ffCase) {
	t.Helper()
	for _, test := range cases {
		network := test.network
		if network == "" {
			network = N.NetworkTCP
		}
		if got := ffPreMatch(router, network, test.destination, test.firstPacket).Action; got != test.want {
			t.Errorf("%s: %s to %s: verdict %d, want %d", test.name, network, test.destination, got, test.want)
		}
	}
}

const (
	ffContinue = adapter.PreMatchContinue
	ffFlowed   = adapter.PreMatchFlow
	ffReject   = adapter.PreMatchReject
	ffDrop     = adapter.PreMatchDrop
	ffBypass   = adapter.PreMatchBypass
)

// The owner's first example: the lookahead only for IPv6, the rest is reject.
func TestFastFail_S1_RejectWithoutNameRefusesIPv6Only(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "direct-out", `[
		{"action":"sniff","tcp_lookahead":{"ip_version":[6]}},
		{"domain_suffix":[".ru"],"outbound":"direct-out"},
		{"action":"reject"}]`)
	ffRun(t, router,
		ffCase{name: "IPv6 refused before the name", destination: ffV6, want: ffReject},
		ffCase{name: "IPv4 stops at sniff (L1)", destination: ffV4, want: ffContinue},
	)
}

// The owner's second example: reject ip_version 6 below the sniff line.
func TestFastFail_S2_RejectIPv6AfterSniff(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "direct-out", `[
		{"action":"sniff","tcp_lookahead":true},
		{"ip_version":6,"action":"reject"},
		{"domain_suffix":[".ru"],"outbound":"direct-out"}]`)
	ffRun(t, router,
		ffCase{name: "IPv6", destination: ffV6, want: ffReject},
		ffCase{name: "IPv4 reaches the final direct: accept", destination: ffV4, want: ffContinue},
	)
}

func TestFastFail_S3_RejectAboveSniff(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "direct-out", `[
		{"ip_version":6,"action":"reject"},
		{"action":"sniff","tcp_lookahead":true},
		{"domain_suffix":[".ru"],"outbound":"direct-out"},
		{"action":"reject"}]`)
	ffRun(t, router,
		ffCase{name: "S3 IPv6: reject before sniff", destination: ffV6, want: ffReject},
		// S3a, S3b: without a name a Russian and another site look the same.
		ffCase{name: "S3a/S3b IPv4: refused before the name", destination: ffV4, want: ffReject},
	)
}

func TestFastFail_S4_S5_S6_FinalWithoutIPv6(t *testing.T) {
	router, logger := newFastFailRouterLx(t, ffOn, "wg-v4", `[{"action":"sniff","tcp_lookahead":true}]`)
	ffRun(t, router,
		ffCase{name: "S4 IPv6", destination: ffV6, want: ffReject},
		ffCase{name: "S4 IPv4 passes J: accept", destination: ffV4, want: ffContinue},
	)
	lines := logger.fastFailLines()
	want := "pre-match: fast-fail reject tcp connection from 172.19.0.1:50000 to [2001:db8::1]:443: outbound/wireguard[wg-v4] has no IPv6 address"
	if len(lines) != 1 || lines[0] != want {
		t.Fatalf("G1 lines %q, want %q", lines, want)
	}
	router, _ = newFastFailRouterLx(t, ffOn, "wg-v4", `[{"action":"sniff","tcp_lookahead":{"ip_version":[6]}}]`)
	ffRun(t, router, ffCase{name: "S5 IPv4 not in the list", destination: ffV4, want: ffContinue})
	router, _ = newFastFailRouterLx(t, ffOn, "wg-v4", `[{"action":"sniff"}]`)
	ffRun(t, router, ffCase{name: "S6 no key", destination: ffV6, want: ffContinue})
}

func TestFastFail_S7_T2_RouteWithoutSniff(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "direct-out", `[{"outbound":"wg-v4"}]`)
	ffRun(t, router,
		ffCase{name: "S7 TCP IPv6", destination: ffV6, want: ffReject},
		ffCase{name: "TCP IPv4 flows as before", destination: ffV4, want: ffFlowed},
	)
	// T2: a route reached before the first sniff line gets J with F.
	router, _ = newFastFailRouterLx(t, ffOn, "direct-out", `[{"port":443,"outbound":"wg-v4"},{"action":"sniff"}]`)
	ffRun(t, router, ffCase{name: "T2", destination: ffV6, want: ffReject})
}

func TestFastFail_S8_U2_UDPFinal(t *testing.T) {
	router, logger := newFastFailRouterLx(t, ffOn, "wg-v4", `[{"action":"sniff"}]`)
	ffRun(t, router,
		ffCase{name: "S8 DNS over IPv6", network: N.NetworkUDP, destination: "[2001:db8::53]:53", firstPacket: ffDNSQuery, want: ffReject},
		ffCase{name: "UDP over IPv4 flows", network: N.NetworkUDP, destination: "8.8.4.4:53", firstPacket: ffDNSQuery, want: ffFlowed},
	)
	if lines := logger.fastFailLines(); len(lines) != 1 || !strings.Contains(lines[0], "reject udp connection") {
		t.Fatalf("G1 lines %q", lines)
	}
}

// S9 / U3: the pass stops before the outbound — here an empty first datagram;
// a QUIC ClientHello in two Initial packets takes the same return.
func TestFastFail_S9_U3_StopWithoutOutbound(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "wg-v4", `[{"action":"sniff"}]`)
	ffRun(t, router, ffCase{name: "empty datagram", network: N.NetworkUDP, destination: "[2001:db8::1]:443", firstPacket: nil, want: ffContinue})
}

func TestFastFail_S11_J3_NoSessionPasses(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "ovpn", `[{"action":"sniff","tcp_lookahead":true}]`)
	ffRun(t, router,
		ffCase{name: "UDP IPv6", network: N.NetworkUDP, destination: ffV6, firstPacket: []byte{1, 2, 3}, want: ffFlowed},
		ffCase{name: "TCP IPv6 in the lookahead", destination: ffV6, want: ffContinue},
	)
}

func TestFastFail_S12_S13_J1_URLTest(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "auto-mixed", `[{"action":"sniff","tcp_lookahead":true}]`)
	ffRun(t, router, ffCase{name: "S12 a proxy member passes", destination: ffV6, want: ffContinue})
	router, logger := newFastFailRouterLx(t, ffOn, "auto-wg", `[{"action":"sniff","tcp_lookahead":true}]`)
	ffRun(t, router, ffCase{name: "S13 every member refuses", destination: ffV6, want: ffReject})
	if lines := logger.fastFailLines(); len(lines) != 1 || !strings.HasSuffix(lines[0], ": no member of outbound/urltest[auto-wg] can deliver it") {
		t.Fatalf("G1 lines %q", lines)
	}
}

func TestFastFail_J1_Selector(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "select-wg", `[]`)
	ffRun(t, router, ffCase{name: "the current choice is judged", destination: ffV6, want: ffReject})
}

func TestFastFail_S14_S15_AllowedIPs(t *testing.T) {
	router, logger := newFastFailRouterLx(t, ffOn, "wg-10", `[{"action":"sniff","tcp_lookahead":true}]`)
	ffRun(t, router,
		ffCase{name: "S14 outside allowed_ips", destination: ffGoogle, want: ffReject},
		ffCase{name: "inside allowed_ips", destination: "10.1.2.3:443", want: ffContinue},
	)
	if lines := logger.fastFailLines(); len(lines) != 1 || !strings.HasSuffix(lines[0], ": outside allowed_ips of outbound/wireguard[wg-10]") {
		t.Fatalf("G1 lines %q", lines)
	}
	router, _ = newFastFailRouterLx(t, ffOn, "wg-10", `[{"action":"sniff","tcp_lookahead":{"ip_version":[6]}}]`)
	ffRun(t, router, ffCase{name: "S15 IPv4 does not enter", destination: ffGoogle, want: ffContinue})
	router, _ = newFastFailRouterLx(t, ffOn, "wg-10", `[{"action":"sniff","tcp_lookahead":{"allowed_ips":true}}]`)
	ffRun(t, router, ffCase{name: "S15a both versions enter", destination: ffGoogle, want: ffReject})
	router, _ = newFastFailRouterLx(t, ffOn, "wg-v4", `[{"action":"sniff","tcp_lookahead":{"allowed_ips":true}}]`)
	ffRun(t, router, ffCase{name: "S15a ip_version is not checked", destination: ffV6, want: ffContinue})
}

// S18, I1: without lx.fast_fail the verdicts are upstream's.
func TestFastFail_S18_I1_Off(t *testing.T) {
	off := option.LXFastFailResolved{}
	router, logger := newFastFailRouterLx(t, off, "wg-v4", `[{"action":"sniff"}]`)
	ffRun(t, router,
		ffCase{name: "TCP stops at sniff", destination: ffV6, want: ffContinue},
		ffCase{name: "UDP flows to the port", network: N.NetworkUDP, destination: "[2001:db8::53]:53", firstPacket: ffDNSQuery, want: ffFlowed},
	)
	router, _ = newFastFailRouterLx(t, off, "direct-out", `[{"outbound":"wg-10"}]`)
	ffRun(t, router, ffCase{name: "outside allowed_ips flows", destination: ffGoogle, want: ffFlowed})
	if lines := logger.fastFailLines(); len(lines) != 0 {
		t.Fatalf("fast-fail lines while off: %q", lines)
	}
}

func TestFastFail_S19_FalseRefusalByName(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "wg-v4", `[
		{"action":"sniff","tcp_lookahead":true},
		{"domain_suffix":[".ru"],"outbound":"direct-out"}]`)
	ffRun(t, router, ffCase{name: "IPv6 refused by route.final", destination: ffV6, want: ffReject})
}

// S20: the owner's boundary — a sniff line without tcp_lookahead below stops
// the lookahead.
func TestFastFail_S20_Boundary(t *testing.T) {
	router, logger := newFastFailRouterLx(t, ffOn, "direct-out", `[
		{"action":"sniff","tcp_lookahead":{"ip_version":[6]}},
		{"domain_suffix":[".ru"],"outbound":"direct-out"},
		{"action":"reject","port":25},
		{"action":"sniff"},
		{"action":"reject"}]`)
	ffRun(t, router,
		ffCase{name: "S20 IPv6 to port 25", destination: ffV6Port25, want: ffReject},
		ffCase{name: "S20a/S20b IPv6 to 443 stops at the boundary", destination: ffV6, want: ffContinue},
		ffCase{name: "IPv4 to port 25 stops at the first sniff", destination: ffV4Port25, want: ffContinue},
	)
	if lines := logger.fastFailLines(); len(lines) != 1 || !strings.HasSuffix(lines[0], ": rule[2] matched without a name") {
		t.Fatalf("G1 lines %q", lines)
	}
}

func TestFastFail_L1_VersionOfThePacket(t *testing.T) {
	// The list admits by the packet's version even when route-options above
	// the sniff line moved the destination to the other version.
	router, _ := newFastFailRouterLx(t, ffOn, "wg-v4", `[
		{"action":"route-options","override_address":"2001:db8::9"},
		{"action":"sniff","tcp_lookahead":{"ip_version":[6]}}]`)
	ffRun(t, router, ffCase{name: "IPv4 packet, IPv6 override", destination: ffV4, want: ffContinue})
}

func TestFastFail_L3_Actions(t *testing.T) {
	head := `{"action":"sniff","tcp_lookahead":true},`
	for _, test := range []struct {
		name  string
		final string
		rules string
		dest  string
		want  adapter.PreMatchAction
	}{
		{"sniff without the key stops", "wg-v4", `{"action":"sniff"}`, ffV6, ffContinue},
		{"sniff narrowing the versions stops", "wg-v4", `{"action":"sniff","tcp_lookahead":{"ip_version":[6]}}`, ffV4, ffContinue},
		{"sniff narrowing the checks", "wg-v4", `{"action":"sniff","tcp_lookahead":{"allowed_ips":true}}`, ffV6, ffContinue},
		{"route-options then the final (D after override, §7)", "wg-v4", `{"action":"route-options","override_address":"2001:db8::9"}`, ffV4, ffReject},
		{"route refused by J with L", "direct-out", `{"outbound":"wg-v4"}`, ffV6, ffReject},
		{"route: flow of the outbound is accept (L5)", "direct-out", `{"outbound":"wg-v4"}`, ffV4, ffContinue},
		{"route: the outbound's own reject", "direct-out", `{"outbound":"bridge-out"}`, ffV4, ffReject},
		{"route: unknown outbound", "direct-out", `{"outbound":"missing"}`, ffV6, ffContinue},
		{"route to a group", "direct-out", `{"outbound":"auto-wg"}`, ffV6, ffReject},
		{"bypass with an outbound is not judged", "wg-v4", `{"action":"bypass","outbound":"wg-v4"}`, ffV6, ffContinue},
		{"bypass without an outbound", "wg-v4", `{"action":"bypass"}`, ffV6, ffContinue},
		{"reject drop", "direct-out", `{"action":"reject","method":"drop"}`, ffV6, ffDrop},
		{"hijack-dns stops", "wg-v4", `{"action":"hijack-dns"}`, ffV6, ffContinue},
		{"resolve is not run, the pass goes on", "wg-v4", `{"action":"resolve"}`, ffV6, ffReject},
		{"a rule by name does not match", "wg-v4", `{"domain_suffix":[".com"],"outbound":"direct-out"}`, ffV6, ffReject},
		{"L4 final passes", "direct-out", `{"port":80,"outbound":"wg-v4"}`, ffV6, ffContinue},
	} {
		router, _ := newFastFailRouterLx(t, ffOn, test.final, "["+head+test.rules+"]")
		ffRun(t, router, ffCase{name: test.name, destination: test.dest, want: test.want})
	}
}

func TestFastFail_U2_BypassNotJudged(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "direct-out", `[{"action":"bypass","outbound":"wg-v4"}]`)
	ffRun(t, router, ffCase{name: "UDP IPv6", network: N.NetworkUDP, destination: ffV6, firstPacket: []byte{1}, want: ffBypass})
}

func TestFastFail_J4_MTU(t *testing.T) {
	router, logger := newFastFailRouterLx(t, ffOn, "wg-mtu", `[]`)
	ffRun(t, router,
		ffCase{name: "IPv6 over MTU 1200", destination: ffV6, want: ffReject},
		ffCase{name: "IPv4 over MTU 1200", destination: ffV4, want: ffFlowed},
	)
	if lines := logger.fastFailLines(); len(lines) != 1 || !strings.HasSuffix(lines[0], ": outbound/wireguard[wg-mtu] has MTU 1200, below the IPv6 minimum 1280") {
		t.Fatalf("G1 lines %q", lines)
	}
}

func TestFastFail_J6_IPVersionBeforeAllowedIPs(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "direct-out", `[]`)
	wg10 := router.outbound.(*ffOutboundManager).outbounds["wg-10"].(*ffTunnel)
	wg10.inet6 = netip.Addr{}
	reason := router.fastFailJudgeLx(wg10, N.NetworkTCP, netip.MustParseAddr("2001:db8::1"), 6, ffOn, 0)
	if reason != "outbound/wireguard[wg-10] has no IPv6 address" {
		t.Fatalf("reason %q", reason)
	}
	only := option.LXFastFailResolved{IPVersion: true}
	if reason = router.fastFailJudgeLx(wg10, N.NetworkTCP, netip.MustParseAddr("8.8.8.8"), 4, only, 0); reason != "" {
		t.Fatalf("allowed_ips off: %q", reason)
	}
}

func TestFastFail_J8_ICMPNotJudged(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "wg-v4", `[]`)
	if got := ffPreMatch(router, N.NetworkICMP, ffV6, nil).Action; got == ffReject {
		t.Fatal("ICMP must not be judged")
	}
}

func TestFastFail_D_FakeIP(t *testing.T) {
	packet := M.ParseSocksaddr("[fc00::5]:443")
	metadata := &adapter.InboundContext{
		Destination:          M.Socksaddr{Fqdn: "example.com", Port: 443},
		FakeIP:               true,
		DestinationAddresses: []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("2001:db8::7")},
	}
	if address, version, judged := fastFailDestinationLx(metadata, packet); !judged || version != 6 || address != netip.MustParseAddr("2001:db8::7") {
		t.Fatalf("resolved: %v %d %v", address, version, judged)
	}
	metadata.DestinationAddresses = nil
	if address, version, judged := fastFailDestinationLx(metadata, packet); !judged || version != 6 || address.IsValid() {
		t.Fatalf("unresolved: %v %d %v", address, version, judged)
	}
	metadata.FakeIP = false
	if _, _, judged := fastFailDestinationLx(metadata, packet); judged {
		t.Fatal("a name that is not FakeIP is not judged")
	}
}

// O4: the refusal of an outbound is the reject verdict itself, outside the
// flood counter of a reject rule, so it stays a refusal however often it
// comes; a reject rule matched in the lookahead keeps that counter (L3).
func TestFastFail_O4_NoFloodDrop(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "wg-v4", `[{"action":"sniff","tcp_lookahead":true}]`)
	for i := 0; i < 120; i++ {
		if got := ffPreMatch(router, N.NetworkTCP, ffV6, nil).Action; got != ffReject {
			t.Fatalf("refusal %d: verdict %d", i, got)
		}
	}
	router, _ = newFastFailRouterLx(t, ffOn, "direct-out", `[{"action":"sniff","tcp_lookahead":true},{"action":"reject"}]`)
	var drops int
	for i := 0; i < 60; i++ {
		if ffPreMatch(router, N.NetworkTCP, ffV6, nil).Action == ffDrop {
			drops++
		}
	}
	if drops != 10 {
		t.Fatalf("a reject rule past 50 matches in 30 s drops: %d drops, want 10", drops)
	}
	router, _ = newFastFailRouterLx(t, ffOn, "direct-out", `[{"action":"sniff","tcp_lookahead":true},{"action":"reject","no_drop":true}]`)
	for i := 0; i < 60; i++ {
		if got := ffPreMatch(router, N.NetworkTCP, ffV6, nil).Action; got != ffReject {
			t.Fatalf("no_drop %d: verdict %d", i, got)
		}
	}
}

// The resolved block reaches the router the way box.New hands it over: decode,
// option.ResolveLX, the context, NewRouter.
func TestFastFail_C2_RouterFromConfig(t *testing.T) {
	router := routerFromConfig(t, `{"lx":{"fast_fail":{"auto":{"allowed_ips":false,"network":false},"ipv6_probe":false}}}`)
	if router.fastFailLx != (option.LXFastFailResolved{IPVersion: true}) {
		t.Fatalf("router fast-fail %+v", router.fastFailLx)
	}
	router = routerFromConfig(t, `{"lx":{"fast_fail":true}}`)
	if got := router.fastFailLx; !got.IPVersion || !got.AllowedIPs || !got.Network || !got.IPv6Probe || got.Probe == nil {
		t.Fatalf("true: %+v", got)
	}
	if routerFromConfig(t, `{}`).fastFailLx.Enabled() {
		t.Fatal("no block: off")
	}
}
