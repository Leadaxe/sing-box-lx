package route

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 187 — lx.fast_fail on the 1.15 line: auto (ALGORITHM §10.3) and
// the IPv6 probe (§10.4), on the real Router.PreMatch with fake outbounds, a
// fake network and a fake handshake; no network is used.

// ffNetwork is the host network: one default interface.
type ffNetwork struct {
	adapter.NetworkManager
	access  sync.Mutex
	current *adapter.NetworkInterface
}

func (n *ffNetwork) set(name string, index int, addresses ...string) {
	n.access.Lock()
	defer n.access.Unlock()
	if name == "" {
		n.current = nil
		return
	}
	networkInterface := &adapter.NetworkInterface{Interface: control.Interface{Name: name, Index: index}}
	for _, address := range addresses {
		networkInterface.Addresses = append(networkInterface.Addresses, netip.MustParsePrefix(address))
	}
	n.current = networkInterface
}

func (n *ffNetwork) DefaultNetworkInterface() *adapter.NetworkInterface {
	n.access.Lock()
	defer n.access.Unlock()
	if n.current == nil {
		return nil
	}
	copied := *n.current
	return &copied
}

func (n *ffNetwork) NetworkInterfaces() []adapter.NetworkInterface {
	n.access.Lock()
	defer n.access.Unlock()
	if n.current == nil {
		return nil
	}
	return []adapter.NetworkInterface{*n.current}
}

func (n *ffNetwork) InterfaceFinder() control.InterfaceFinder { return nil }

// ffDirect is a direct outbound judged by its interface.
type ffDirect struct {
	ffFlow
	bind string
}

func (o *ffDirect) FastFailInterfaceLx() string { return o.bind }

// ffSOCKS is a SOCKS outbound.
type ffSOCKS struct {
	ffOutbound
	socks4 bool
	uot    bool
}

func (o *ffSOCKS) FastFailSOCKS4Lx() bool { return o.socks4 }
func (o *ffSOCKS) FastFailNetworksLx() []string {
	if o.socks4 && !o.uot {
		return []string{N.NetworkTCP}
	}
	return o.Network()
}

// ffTCPOnly is a protocol without UDP (ssh, tor, shadowtls).
type ffTCPOnly struct{ ffOutbound }

func (o *ffTCPOnly) Network() []string { return []string{N.NetworkTCP} }

// ffTailscale is an endpoint judged by the routes of its tailnet.
type ffTailscale struct {
	ffFlow
	routes []netip.Prefix
	known  bool
}

func (o *ffTailscale) IsEndpoint()                                    {}
func (o *ffTailscale) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (o *ffTailscale) FastFailRoutesLx(address netip.Addr) (bool, bool) {
	return ffContains(o.routes, address), o.known
}

// ffEndpoint is a tunnel endpoint taken out of exclude, with a detour.
type ffEndpoint struct {
	ffTunnel
	detour string
}

func (o *ffEndpoint) IsEndpoint()                                    {}
func (o *ffEndpoint) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (o *ffEndpoint) Dependencies() []string                         { return []string{o.detour} }

func ffContains(prefixes []netip.Prefix, address netip.Addr) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

// ffAll is `lx.fast_fail: true`: auto whole and the probe with its defaults.
func ffAll(t *testing.T) option.LXFastFailResolved {
	t.Helper()
	var fastFail option.LXFastFail
	if err := json.Unmarshal([]byte(`true`), &fastFail); err != nil {
		t.Fatal(err)
	}
	return fastFail.Resolve()
}

var ffAuto = option.LXFastFailResolved{IPVersion: true, AllowedIPs: true, Network: true}

// ffHandshake is the fake TLS handshake: an address answers or not.
type ffHandshake struct {
	access  sync.Mutex
	answers map[netip.Addr]bool
	calls   atomic.Int32
	hold    chan struct{}
	dialed  []string
	// addresses are the addresses dialed, in the order of the calls.
	addresses []netip.Addr
}

func (h *ffHandshake) answer(addresses ...string) {
	h.access.Lock()
	defer h.access.Unlock()
	h.answers = make(map[netip.Addr]bool)
	for _, address := range addresses {
		h.answers[netip.MustParseAddr(address)] = true
	}
}

// setHold makes the handshakes wait for release.
func (h *ffHandshake) setHold() {
	h.access.Lock()
	defer h.access.Unlock()
	h.hold = make(chan struct{})
}

func (h *ffHandshake) release() {
	h.access.Lock()
	defer h.access.Unlock()
	close(h.hold)
	h.hold = nil
}

// since is the set of addresses dialed after the call number from.
func (h *ffHandshake) since(from int32) map[string]bool {
	h.access.Lock()
	defer h.access.Unlock()
	dialed := make(map[string]bool)
	for _, address := range h.addresses[from:] {
		dialed[address.String()] = true
	}
	return dialed
}

func (h *ffHandshake) handshake(ctx context.Context, outbound adapter.Outbound, address netip.Addr) error {
	h.calls.Add(1)
	h.access.Lock()
	h.dialed = append(h.dialed, outbound.Tag())
	h.addresses = append(h.addresses, address)
	answered := h.answers[address]
	hold := h.hold
	h.access.Unlock()
	if hold != nil {
		<-hold
	}
	if !answered {
		return errors.New("no answer")
	}
	return nil
}

// ffProbeRouter is a router with the probe on, a network and a fake
// handshake; the clock is moved by hand.
type ffProbeRouter struct {
	*Router
	logger    *ffLogger
	network   *ffNetwork
	handshake *ffHandshake
	clock     *atomic.Int64
	manager   *ffOutboundManager
}

func newFastFailProbeRouterLx(t *testing.T, fastFail option.LXFastFailResolved, final string, rules string, extra ...adapter.Outbound) *ffProbeRouter {
	t.Helper()
	network := &ffNetwork{}
	network.set("en0", 1, "192.168.1.2/24", "2a00:1::2/64", "fe80::2/64")
	router, logger := newFastFailRouterLx(t, fastFail, final, rules)
	router.network = network
	manager := router.outbound.(*ffOutboundManager)
	for _, outbound := range extra {
		manager.outbounds[outbound.Tag()] = outbound
	}
	handshake := &ffHandshake{}
	handshake.answer("2606:4700:4700::1111", "2001:4860:4860::8888", "2400:3200::1", "1.1.1.1", "8.8.8.8", "223.5.5.5")
	clock := new(atomic.Int64)
	clock.Store(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC).UnixNano())
	if router.fastFailProbeLx != nil {
		router.fastFailProbeLx.handshake = handshake.handshake
		router.fastFailProbeLx.now = func() time.Time { return time.Unix(0, clock.Load()) }
	}
	return &ffProbeRouter{Router: router, logger: logger, network: network, handshake: handshake, clock: clock, manager: manager}
}

func (r *ffProbeRouter) advance(duration time.Duration) {
	r.clock.Add(int64(duration))
}

// wait returns once no probe of the outbound is in flight.
func (r *ffProbeRouter) wait(t *testing.T, tag string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r.fastFailProbeLx.access.Lock()
		mark := r.fastFailProbeLx.marks[tag]
		probing := mark != nil && mark.probing
		r.fastFailProbeLx.access.Unlock()
		if !probing {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("the probe of %s does not end", tag)
}

func (r *ffProbeRouter) state(tag string) fastFailMarkStateLx {
	r.fastFailProbeLx.access.Lock()
	defer r.fastFailProbeLx.access.Unlock()
	mark := r.fastFailProbeLx.marks[tag]
	if mark == nil {
		return fastFailMarkUnknownLx
	}
	return mark.state
}

func (r *ffProbeRouter) hasLine(fragment string) bool {
	r.logger.access.Lock()
	defer r.logger.access.Unlock()
	for _, line := range r.logger.lines {
		if strings.Contains(line, fragment) {
			return true
		}
	}
	return false
}

func (r *ffProbeRouter) expectLine(t *testing.T, fragment string) {
	t.Helper()
	if !r.hasLine(fragment) {
		r.logger.access.Lock()
		defer r.logger.access.Unlock()
		t.Fatalf("no log line with %q in %q", fragment, r.logger.lines)
	}
}

func ffDirectIf() *ffDirect {
	return &ffDirect{ffFlow: ffFlow{ffOutbound: ffOutbound{C.TypeDirect, "direct-if"}, preMatch: adapter.PreMatchContinue}}
}

const ffGlobalV6 = "[2a00:1450::1]:443"

// AU1, S23, S23a, S24, S36: direct by the scopes of its interface.
func TestFastFail_AU1_DirectScopes(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAuto, "direct-if", `[]`, ffDirectIf())
	router.network.set("en0", 1, "192.168.1.2/24", "fe80::2/64")
	ffRun(t, router.Router,
		ffCase{name: "S23 global without a global address", destination: ffGlobalV6, want: ffReject},
		ffCase{name: "S23a link-local", destination: "[fe80::1]:443", want: ffContinue},
		ffCase{name: "S36 ::1", destination: "[::1]:443", want: ffContinue},
		ffCase{name: "IPv4", destination: ffV4, want: ffContinue},
	)
	router.expectLine(t, "outbound/direct[direct-if] has no IPv6 address for global destinations on en0")
	router.network.set("en0", 1, "192.168.1.2/24", "fd00::2/64")
	ffRun(t, router.Router,
		ffCase{name: "S24 ULA", destination: "[fd00::1]:443", want: ffContinue},
		ffCase{name: "S24 global", destination: ffGlobalV6, want: ffReject},
	)
	router.network.set("en0", 1, "192.168.1.2/24")
	ffRun(t, router.Router,
		ffCase{name: "ULA without IPv6", destination: "[fd00::1]:443", want: ffReject},
		ffCase{name: "link-local without IPv6", destination: "[fe80::1]:443", want: ffReject},
		ffCase{name: "S36 ::1 with IPv4 only", destination: "[::1]:443", want: ffContinue},
	)
	router.expectLine(t, "outbound/direct[direct-if] has no IPv6 address for ULA destinations on en0")
	router.expectLine(t, "outbound/direct[direct-if] has no IPv6 address for link-local destinations on en0")
	router.network.set("wlan0", 2, "2a00:1::2/64")
	ffRun(t, router.Router,
		ffCase{name: "IPv4 without IPv4", destination: ffV4, want: ffReject},
		ffCase{name: "IPv6 with a global address", destination: ffGlobalV6, want: ffContinue},
	)
	router.expectLine(t, "outbound/direct[direct-if] has no IPv4 address on wlan0")
	router.network.set("", 0)
	ffRun(t, router.Router, ffCase{name: "J3 the interface is not known", destination: ffGlobalV6, want: ffContinue})
}

// AU1: bind_interface names the interface judged.
func TestFastFail_AU1_DirectBindInterface(t *testing.T) {
	direct := ffDirectIf()
	direct.bind = "en0"
	router := newFastFailProbeRouterLx(t, ffAuto, "direct-if", `[]`, direct)
	router.network.set("en0", 1, "192.168.1.2/24")
	ffRun(t, router.Router, ffCase{name: "bound interface without IPv6", destination: ffGlobalV6, want: ffReject})
	direct.bind = "utun9"
	ffRun(t, router.Router, ffCase{name: "bound interface not found", destination: ffGlobalV6, want: ffContinue})
}

// AU1, S25: SOCKS 4 and 4a carry no IPv6 address.
func TestFastFail_S25_SOCKS4(t *testing.T) {
	socks4 := &ffSOCKS{ffOutbound: ffOutbound{C.TypeSOCKS, "socks4"}, socks4: true}
	socks5 := &ffSOCKS{ffOutbound: ffOutbound{C.TypeSOCKS, "socks5"}}
	router := newFastFailProbeRouterLx(t, ffAuto, "socks4", `[]`, socks4, socks5)
	ffRun(t, router.Router,
		ffCase{name: "SOCKS4 IPv6", destination: ffV6, want: ffReject},
		ffCase{name: "SOCKS4 IPv4", destination: ffV4, want: ffContinue},
	)
	router.expectLine(t, "outbound/socks[socks4] is SOCKS4, without IPv6")
	router.manager.final = "socks5"
	ffRun(t, router.Router, ffCase{name: "SOCKS5 IPv6", destination: ffV6, want: ffContinue})
}

// AU3, S26: the outbound does not carry the network of the flow.
func TestFastFail_S26_Network(t *testing.T) {
	ssh := &ffTCPOnly{ffOutbound{C.TypeSSH, "ssh-node"}}
	socks4 := &ffSOCKS{ffOutbound: ffOutbound{C.TypeSOCKS, "socks4"}, socks4: true}
	socks4UoT := &ffSOCKS{ffOutbound: ffOutbound{C.TypeSOCKS, "socks4-uot"}, socks4: true, uot: true}
	router := newFastFailProbeRouterLx(t, ffAuto, "ssh-node", `[]`, ssh, socks4, socks4UoT)
	ffRun(t, router.Router,
		ffCase{name: "ssh UDP", network: N.NetworkUDP, destination: ffV4, want: ffReject},
		ffCase{name: "ssh TCP", destination: ffV4, want: ffContinue},
	)
	router.expectLine(t, "outbound/ssh[ssh-node] does not carry UDP")
	router.manager.final = "socks4"
	ffRun(t, router.Router, ffCase{name: "SOCKS4 UDP", network: N.NetworkUDP, destination: ffV4, want: ffReject})
	router.manager.final = "socks4-uot"
	ffRun(t, router.Router, ffCase{name: "SOCKS4 UDP over TCP", network: N.NetworkUDP, destination: ffV4, want: ffContinue})

	off := newFastFailProbeRouterLx(t, option.LXFastFailResolved{IPVersion: true}, "ssh-node", `[]`, ssh)
	ffRun(t, off.Router, ffCase{name: "network off", network: N.NetworkUDP, destination: ffV4, want: ffContinue})
}

// AU5: network is judged before ip_version.
func TestFastFail_AU5_Order(t *testing.T) {
	socks4 := &ffSOCKS{ffOutbound: ffOutbound{C.TypeSOCKS, "socks4"}, socks4: true}
	router := newFastFailProbeRouterLx(t, ffAuto, "socks4", `[]`, socks4)
	ffRun(t, router.Router, ffCase{name: "UDP over IPv6", network: N.NetworkUDP, destination: ffV6, want: ffReject})
	router.expectLine(t, "outbound/socks[socks4] does not carry UDP")
	if router.hasLine("is SOCKS4") {
		t.Fatal("the first refusal gives the reason")
	}
}

// AU2: Tailscale by the routes of its tailnet; pass before the network map.
func TestFastFail_AU2_Tailscale(t *testing.T) {
	tailscale := &ffTailscale{
		ffFlow: ffFlow{ffOutbound: ffOutbound{C.TypeTailscale, "ts"}, preMatch: adapter.PreMatchFlow},
		routes: []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.168.50.0/24")},
		known:  true,
	}
	router := newFastFailProbeRouterLx(t, ffAuto, "ts", `[]`, tailscale)
	ffRun(t, router.Router,
		ffCase{name: "a device", network: N.NetworkUDP, destination: "100.100.1.1:53", want: ffFlowed},
		ffCase{name: "a subnet", destination: "192.168.50.10:22", want: ffFlowed},
		ffCase{name: "outside", destination: ffV4, want: ffReject},
	)
	router.expectLine(t, "outside the routes of outbound/tailscale[ts]")
	tailscale.routes = append(tailscale.routes, netip.MustParsePrefix("0.0.0.0/0"))
	ffRun(t, router.Router, ffCase{name: "exit node", destination: ffV4, want: ffFlowed})
	tailscale.known = false
	ffRun(t, router.Router, ffCase{name: "no network map", destination: ffV6, want: ffFlowed})
}

// PR3, Q7: the probe judges only global IPv6 destinations.
func TestFastFail_PR3_GlobalOnly(t *testing.T) {
	for address, global := range map[string]bool{
		"2a00:1450::1": true, "2606:4700:4700::1111": true,
		"::1": false, "fe80::1": false, "fd00::1": false, "fc00::1": false, "ff02::1": false, "ff05::2": false,
		"::": false, "::ffff:1.2.3.4": false, "1.2.3.4": false,
	} {
		if got := fastFailGlobalIPv6Lx(netip.MustParseAddr(address)); got != global {
			t.Errorf("%s: global %v, want %v", address, got, global)
		}
	}
	router := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[]`)
	ffRun(t, router.Router,
		ffCase{name: "::1", destination: "[::1]:443", want: ffContinue},
		ffCase{name: "link-local", destination: "[fe80::1]:443", want: ffContinue},
		ffCase{name: "ULA", destination: "[fd00::1]:443", want: ffContinue},
		ffCase{name: "multicast", network: N.NetworkUDP, destination: "[ff02::fb]:5353", want: ffContinue},
	)
	if calls := router.handshake.calls.Load(); calls != 0 {
		t.Fatalf("no probe for destinations it does not judge: %d handshakes", calls)
	}
}

// S27: a fresh node is unknown; the first IPv6 flow is refused and starts the
// probe; once it works the next IPv6 flow passes.
func TestFastFail_S27_ProbeWorks(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[]`)
	ffRun(t, router.Router, ffCase{name: "unknown", destination: ffGlobalV6, want: ffReject})
	router.expectLine(t, "outbound/vless[vless-node] IPv6 is not probed yet")
	router.wait(t, "vless-node")
	if router.state("vless-node") != fastFailMarkWorksLx {
		t.Fatalf("mark %d, want works", router.state("vless-node"))
	}
	router.expectLine(t, "fast-fail: ipv6 probe through outbound/vless[vless-node]: works (")
	ffRun(t, router.Router, ffCase{name: "works", destination: ffGlobalV6, want: ffContinue})
}

// S28, PR4: an IPv4 answer and no IPv6 one is fails.
func TestFastFail_S28_ProbeFails(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[]`)
	router.handshake.answer("1.1.1.1")
	ffRun(t, router.Router, ffCase{name: "unknown", destination: ffGlobalV6, want: ffReject})
	router.wait(t, "vless-node")
	if router.state("vless-node") != fastFailMarkFailsLx {
		t.Fatalf("mark %d, want fails", router.state("vless-node"))
	}
	router.expectLine(t, "fast-fail: ipv6 probe through outbound/vless[vless-node]: fails, no TLS answer in 5s")
	ffRun(t, router.Router, ffCase{name: "fails", destination: ffGlobalV6, want: ffReject})
	router.expectLine(t, "outbound/vless[vless-node] does not carry IPv6: no TLS answer through it")
	ffRun(t, router.Router, ffCase{name: "IPv4 is not judged by the probe", destination: ffV4, want: ffContinue})
}

// PR4: any IPv6 answer is works, whatever the other IPv6 address does.
func TestFastFail_PR4_AnyIPv6Answer(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[]`)
	router.handshake.answer("2001:4860:4860::8888")
	ffRun(t, router.Router, ffCase{name: "unknown", destination: ffGlobalV6, want: ffReject})
	router.wait(t, "vless-node")
	if router.state("vless-node") != fastFailMarkWorksLx {
		t.Fatalf("mark %d, want works", router.state("vless-node"))
	}
	router.expectLine(t, "works (2001:4860:4860::8888, ")
}

// S37, Q4: a node that answers over neither family sets no mark; the next
// ffSilent runs the first probe of final with no answer at all.
func ffSilent(t *testing.T, router *ffProbeRouter, final string, first adapter.PreMatchAction) {
	t.Helper()
	router.handshake.answer()
	ffRun(t, router.Router, ffCase{name: "not probed yet", destination: ffGlobalV6, want: ffReject})
	router.wait(t, final)
	if router.state(final) != fastFailMarkUnknownLx {
		t.Fatalf("mark %d, want unknown", router.state(final))
	}
	ffRun(t, router.Router, ffCase{name: "after no answer", destination: ffGlobalV6, want: first})
	router.wait(t, final)
}

// ffPair runs one flow after the pause and checks that it dialed the pair
// alone.
func ffPair(t *testing.T, router *ffProbeRouter, final string, want adapter.PreMatchAction, ipv6, ipv4 string) {
	t.Helper()
	calls := router.handshake.calls.Load()
	router.advance(fastFailRetryLx)
	ffRun(t, router.Router, ffCase{name: "pair " + ipv6, destination: ffGlobalV6, want: want})
	router.wait(t, final)
	dialed := router.handshake.since(calls)
	if len(dialed) != 2 || !dialed[ipv6] || !dialed[ipv4] {
		t.Fatalf("the retry dialed %v, want %s and %s", dialed, ipv6, ipv4)
	}
	router.expectLine(t, "pair "+ipv6+", "+ipv4+" does not answer, next in 5m")
}

// S37, PR4, PR5: a node that answers over neither family gets no mark and
// stays refused; the traffic retries one pair at most once in 5 minutes,
// provider by provider in turn.
func TestFastFail_S37_NodeDown(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[]`)
	ffSilent(t, router, "vless-node", ffReject)
	router.expectLine(t, "fast-fail: ipv6 probe through outbound/vless[vless-node]: node does not answer over IPv4 or IPv6 in 5s, no mark")
	calls := router.handshake.calls.Load()
	router.advance(fastFailRetryLx - time.Second)
	ffRun(t, router.Router, ffCase{name: "within the pause", destination: ffGlobalV6, want: ffReject})
	if router.handshake.calls.Load() != calls {
		t.Fatal("a probe within the pause")
	}
	router.advance(-(fastFailRetryLx - time.Second))
	ffPair(t, router, "vless-node", ffReject, "2606:4700:4700::1111", "1.1.1.1")
	ffPair(t, router, "vless-node", ffReject, "2001:4860:4860::8888", "8.8.8.8")
	ffPair(t, router, "vless-node", ffReject, "2400:3200::1", "223.5.5.5")
	ffPair(t, router, "vless-node", ffReject, "2606:4700:4700::1111", "1.1.1.1")
}

// PR5: pair k is the k-th address of each family, each wrapped by its own
// length.
func TestFastFail_PR5_PairsWrapByFamily(t *testing.T) {
	fastFail := ffAll(t)
	fastFail.Probe.Addresses = []netip.Addr{
		netip.MustParseAddr("2606:4700:4700::1111"), netip.MustParseAddr("1.1.1.1"),
		netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("223.5.5.5"),
	}
	router := newFastFailProbeRouterLx(t, fastFail, "vless-node", `[]`)
	ffSilent(t, router, "vless-node", ffReject)
	ffPair(t, router, "vless-node", ffReject, "2606:4700:4700::1111", "1.1.1.1")
	ffPair(t, router, "vless-node", ffReject, "2606:4700:4700::1111", "8.8.8.8")
	ffPair(t, router, "vless-node", ffReject, "2606:4700:4700::1111", "223.5.5.5")
	ffPair(t, router, "vless-node", ffReject, "2606:4700:4700::1111", "1.1.1.1")
}

// S38, PR4: direct that answers over neither family is "no answer": its IPv6
// goes as if there were no probe; the pair retry goes on in turn.
func TestFastFail_S38_DirectNoAnswer(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "direct-if", `[]`, ffDirectIf())
	ffSilent(t, router, "direct-if", ffContinue)
	router.expectLine(t, "fast-fail: ipv6 probe through outbound/direct[direct-if]: node does not answer over IPv4 or IPv6 in 5s, no mark")
	ffPair(t, router, "direct-if", ffContinue, "2606:4700:4700::1111", "1.1.1.1")
	ffPair(t, router, "direct-if", ffContinue, "2001:4860:4860::8888", "8.8.8.8")
	// The pair answers over IPv4: the full probe at once, and it decides.
	router.handshake.answer("2400:3200::1", "223.5.5.5", "1.1.1.1")
	calls := router.handshake.calls.Load()
	router.advance(fastFailRetryLx)
	ffRun(t, router.Router, ffCase{name: "the pair answers", destination: ffGlobalV6, want: ffContinue})
	router.wait(t, "direct-if")
	if dialed := router.handshake.since(calls); len(dialed) != 6 {
		t.Fatalf("a pair that answered did not start the full probe: %v", dialed)
	}
	if router.state("direct-if") != fastFailMarkWorksLx {
		t.Fatalf("mark %d, want works", router.state("direct-if"))
	}
}

// PR4: an endpoint out of exclude is judged like direct on silence.
func TestFastFail_PR4_EndpointNoAnswer(t *testing.T) {
	endpoint := &ffEndpoint{ffTunnel: ffTunnel{ffFlow: ffFlow{ffOutbound: ffOutbound{C.TypeWireGuard, "wg-silent"}, preMatch: adapter.PreMatchFlow},
		inet4: netip.MustParseAddr("10.0.0.2"), inet6: netip.MustParseAddr("fd00::2"), mtu: 1408, allowed: ffAllowAll}, detour: "detour-a"}
	fastFail := ffAll(t)
	fastFail.Probe.Exclude = map[string]bool{}
	router := newFastFailProbeRouterLx(t, fastFail, "wg-silent", `[]`, endpoint, &ffOutbound{C.TypeVLESS, "detour-a"})
	ffSilent(t, router, "wg-silent", ffFlowed)
}

// PR5, PR6: an aged mark whose probe got no answer keeps acting, and the
// retry goes by pairs after the pause, not with every flow.
func TestFastFail_PR5_AgedNoAnswer(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[]`)
	ffRun(t, router.Router, ffCase{name: "unknown", destination: ffGlobalV6, want: ffReject})
	router.wait(t, "vless-node")
	router.handshake.answer()
	router.advance(31 * time.Minute)
	ffRun(t, router.Router, ffCase{name: "aged works", destination: ffGlobalV6, want: ffContinue})
	router.wait(t, "vless-node")
	calls := router.handshake.calls.Load()
	ffRun(t, router.Router, ffCase{name: "no answer, the aged mark acts", destination: ffGlobalV6, want: ffContinue})
	if router.handshake.calls.Load() != calls {
		t.Fatal("a full probe with every flow after no answer")
	}
	ffPair(t, router, "vless-node", ffContinue, "2606:4700:4700::1111", "1.1.1.1")
}

// S39, PR5: the server comes back during the pause: refused until the next
// retry; the pair answers over IPv4 and the full probe sets the mark.
func TestFastFail_S39_NodeBack(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[]`)
	ffSilent(t, router, "vless-node", ffReject)
	router.handshake.answer("1.1.1.1", "2001:4860:4860::8888")
	router.advance(time.Minute)
	ffRun(t, router.Router, ffCase{name: "back, within the pause", destination: ffGlobalV6, want: ffReject})
	calls := router.handshake.calls.Load()
	router.advance(fastFailRetryLx)
	ffRun(t, router.Router, ffCase{name: "the retry", destination: ffGlobalV6, want: ffReject})
	router.wait(t, "vless-node")
	if dialed := router.handshake.since(calls); len(dialed) != 6 {
		t.Fatalf("the full probe did not follow the pair: %v", dialed)
	}
	if router.hasLine("does not answer, next in") {
		t.Fatal("a pair that answered is logged as silent")
	}
	router.expectLine(t, "works (2001:4860:4860::8888, ")
	ffRun(t, router.Router, ffCase{name: "works", destination: ffGlobalV6, want: ffContinue})
}

// S40, PR7: a network change during the pause drops it: the next probe is
// full and goes at once.
func TestFastFail_S40_ResetDropsThePause(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "direct-if", `[]`, ffDirectIf())
	ffSilent(t, router, "direct-if", ffContinue)
	ffPair(t, router, "direct-if", ffContinue, "2606:4700:4700::1111", "1.1.1.1")
	calls := router.handshake.calls.Load()
	router.network.set("rmnet0", 7, "10.20.30.40/32", "2a00:2::5/64")
	ffRun(t, router.Router, ffCase{name: "reset: unknown", destination: ffGlobalV6, want: ffReject})
	router.wait(t, "direct-if")
	if dialed := router.handshake.since(calls); len(dialed) != 6 {
		t.Fatalf("the reset did not start the full probe at once: %v", dialed)
	}
}

// S35, PR6: an aged mark acts as it is, and the flow starts a probe.
func TestFastFail_S35_TTL(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[]`)
	ffRun(t, router.Router, ffCase{name: "unknown", destination: ffGlobalV6, want: ffReject})
	router.wait(t, "vless-node")
	calls := router.handshake.calls.Load()
	router.advance(20 * time.Minute)
	ffRun(t, router.Router, ffCase{name: "fresh works", destination: ffGlobalV6, want: ffContinue})
	router.wait(t, "vless-node")
	if router.handshake.calls.Load() != calls {
		t.Fatal("a fresh mark is not probed again")
	}
	router.advance(20 * time.Minute)
	router.handshake.answer("1.1.1.1")
	ffRun(t, router.Router, ffCase{name: "aged works acts", destination: ffGlobalV6, want: ffContinue})
	router.wait(t, "vless-node")
	if router.handshake.calls.Load() == calls {
		t.Fatal("an aged mark is not probed again")
	}
	ffRun(t, router.Router, ffCase{name: "the new probe changed it", destination: ffGlobalV6, want: ffReject})
}

// §10.9: at most one probe per outbound at a time; the judgement does not
// wait for it.
func TestFastFail_PR5_OneProbeAtATime(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[]`)
	router.handshake.setHold()
	for i := 0; i < 5; i++ {
		ffRun(t, router.Router, ffCase{name: "unknown", destination: ffGlobalV6, want: ffReject})
	}
	deadline := time.Now().Add(5 * time.Second)
	for router.handshake.calls.Load() < 6 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	if calls := router.handshake.calls.Load(); calls != 6 {
		t.Fatalf("%d handshakes, want 6 (one probe of six addresses)", calls)
	}
	router.handshake.release()
	router.wait(t, "vless-node")
}

// PR1: excluded types, groups, block and dns are not probed.
func TestFastFail_PR1_WhatIsProbed(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "wg-10", `[]`)
	ffRun(t, router.Router, ffCase{name: "wireguard is excluded by default", destination: "[2a00:1450::1]:443", want: ffReject})
	if router.hasLine("not probed yet") {
		t.Fatal("an excluded type is judged by the probe")
	}
	probes := router.fastFailProbeLx
	for _, outbound := range []adapter.Outbound{
		&ffOutbound{C.TypeBlock, "block"}, &ffOutbound{C.TypeDNS, "dns"},
		&ffSelector{ffOutbound: ffOutbound{C.TypeSelector, "select"}},
	} {
		if probes.eligible(outbound) {
			t.Errorf("%s is probed", outbound.Type())
		}
	}
	if !probes.eligible(&ffOutbound{C.TypeDirect, "direct"}) || !probes.eligible(&ffOutbound{C.TypeTailscale, "ts"}) {
		t.Error("direct and tailscale are probed")
	}
}

// ffUDPOnly is a node declared with `network: udp`.
type ffUDPOnly struct{ ffOutbound }

func (o *ffUDPOnly) Network() []string { return []string{N.NetworkUDP} }

// PR1: the probe is TCP, so a node that carries no TCP is not judged by it:
// its IPv6 goes by auto alone, and traffic through it starts no probe.
func TestFastFail_PR1_NodeWithoutTCP(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "udp-only", `[]`, &ffUDPOnly{ffOutbound{C.TypeHysteria2, "udp-only"}})
	ffRun(t, router.Router, ffCase{name: "udp over IPv6", network: N.NetworkUDP, destination: ffGlobalV6, want: ffContinue})
	router.fastFailProbeLx.traffic(router.manager.outbounds["udp-only"])
	router.wait(t, "udp-only")
	if calls := router.handshake.calls.Load(); calls != 0 {
		t.Fatalf("%d handshakes through a node without TCP", calls)
	}
}

// ffPipe is a node whose far end is a TLS server on a pipe.
type ffPipe struct {
	ffOutbound
	server *tls.Config
}

func (o *ffPipe) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		_ = tls.Server(server, o.server).HandshakeContext(ctx)
	}()
	return client, nil
}

// PR4: a server without X25519MLKEM768 or TLS 1.3 refuses the handshake. The
// verdict is that of silence, the log names the refusal.
func TestFastFail_PR4_HandshakeRefused(t *testing.T) {
	certServer := httptest.NewUnstartedServer(nil)
	certServer.StartTLS()
	certificates := certServer.TLS.Certificates
	certServer.Close()
	for name, server := range map[string]*tls.Config{
		"no group":   {Certificates: certificates, CurvePreferences: []tls.CurveID{tls.X25519}},
		"no TLS 1.3": {Certificates: certificates, MaxVersion: tls.VersionTLS12},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			err := fastFailHandshakeLx(ctx, &ffPipe{ffOutbound{C.TypeVLESS, "pipe"}, server}, netip.MustParseAddr("1.1.1.1"))
			if err == nil || !fastFailHandshakeRefusedLx(err) {
				t.Fatalf("not a refused handshake: %v", err)
			}
		})
	}
	for _, err := range []error{errors.New("no answer"), io.EOF, context.DeadlineExceeded, &net.OpError{Op: "dial", Err: errors.New("refused")}} {
		if fastFailHandshakeRefusedLx(err) {
			t.Errorf("%v is taken for a refused handshake", err)
		}
	}

	router := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[]`)
	router.handshake.answer()
	router.fastFailProbeLx.handshake = func(ctx context.Context, outbound adapter.Outbound, address netip.Addr) error {
		router.handshake.calls.Add(1)
		if address == netip.MustParseAddr("8.8.8.8") {
			return &net.OpError{Op: "remote error", Err: errors.New("tls: handshake failure")}
		}
		return errors.New("no answer")
	}
	ffRun(t, router.Router, ffCase{name: "first", destination: ffGlobalV6, want: ffReject})
	router.wait(t, "vless-node")
	router.expectLine(t, "fast-fail: ipv6 probe through outbound/vless[vless-node]: no TLS answer over IPv4 or IPv6 in 5s, no mark; 8.8.8.8 refused the handshake: remote error: tls: handshake failure")
	if router.state("vless-node") != fastFailMarkUnknownLx {
		t.Fatalf("mark %d, want unknown", router.state("vless-node"))
	}
	ffRun(t, router.Router, ffCase{name: "after the refusal", destination: ffGlobalV6, want: ffReject})
}

// Q5: an IPv6 flow at a urltest probes only the node it selects now.
func TestFastFail_Q5_URLTestProbesTheSelectedNode(t *testing.T) {
	selected := &ffOutbound{C.TypeVLESS, "node-a"}
	other := &ffOutbound{C.TypeTrojan, "node-b"}
	group := &ffURLTest{ffSelector{ffOutbound: ffOutbound{C.TypeURLTest, "auto-proxies"}, members: []string{"node-a", "node-b"}, selected: selected}}
	router := newFastFailProbeRouterLx(t, ffAll(t), "auto-proxies", `[]`, selected, other, group)
	ffRun(t, router.Router, ffCase{name: "every member unknown", destination: ffGlobalV6, want: ffReject})
	router.expectLine(t, "no member of outbound/urltest[auto-proxies] can deliver it")
	router.wait(t, "node-a")
	router.handshake.access.Lock()
	dialed := append([]string(nil), router.handshake.dialed...)
	router.handshake.access.Unlock()
	for _, tag := range dialed {
		if tag != "node-a" {
			t.Fatalf("probed %s, only the selected node-a is", tag)
		}
	}
	ffRun(t, router.Router, ffCase{name: "the selected member works", destination: ffGlobalV6, want: ffContinue})
}

// S33, PR7: a proxy node keeps its mark when the client's network changes.
func TestFastFail_S33_ProxyKeepsMark(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[]`)
	ffRun(t, router.Router, ffCase{name: "unknown", destination: ffGlobalV6, want: ffReject})
	router.wait(t, "vless-node")
	router.network.set("rmnet0", 7, "10.20.30.40/32")
	ffRun(t, router.Router, ffCase{name: "the mark stays", destination: ffGlobalV6, want: ffContinue})
}

// S34, PR7: direct resets its mark when the network changes.
func TestFastFail_S34_DirectResetsOnNetworkChange(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "direct-if", `[]`, ffDirectIf())
	ffRun(t, router.Router, ffCase{name: "unknown", destination: ffGlobalV6, want: ffReject})
	router.wait(t, "direct-if")
	ffRun(t, router.Router, ffCase{name: "works", destination: ffGlobalV6, want: ffContinue})
	router.handshake.setHold()
	router.network.set("rmnet0", 7, "10.20.30.40/32", "2a00:2::5/64")
	ffRun(t, router.Router, ffCase{name: "reset to unknown", destination: ffGlobalV6, want: ffReject})
	router.handshake.release()
	router.wait(t, "direct-if")
	ffRun(t, router.Router, ffCase{name: "probed on the new network", destination: ffGlobalV6, want: ffContinue})
	router.network.set("rmnet0", 7, "10.20.30.40/32")
	ffRun(t, router.Router, ffCase{name: "auto judges the new interface", destination: ffGlobalV6, want: ffReject})
	router.expectLine(t, "outbound/direct[direct-if] has no IPv6 address for global destinations on rmnet0")
}

// PR7: an endpoint taken out of exclude resets when the node under its detour
// changes; a result for the old path is dropped.
func TestFastFail_PR7_EndpointDetour(t *testing.T) {
	endpoint := &ffEndpoint{ffTunnel: ffTunnel{ffFlow: ffFlow{ffOutbound: ffOutbound{C.TypeWireGuard, "wg-detour"}, preMatch: adapter.PreMatchFlow},
		inet4: netip.MustParseAddr("10.0.0.2"), inet6: netip.MustParseAddr("fd00::2"), mtu: 1408, allowed: ffAllowAll}, detour: "detour-select"}
	nodeA := &ffOutbound{C.TypeVLESS, "detour-a"}
	nodeB := &ffOutbound{C.TypeVLESS, "detour-b"}
	selector := &ffSelector{ffOutbound: ffOutbound{C.TypeSelector, "detour-select"}, members: []string{"detour-a", "detour-b"}, selected: nodeA}
	fastFail := ffAll(t)
	fastFail.Probe.Exclude = map[string]bool{}
	router := newFastFailProbeRouterLx(t, fastFail, "wg-detour", `[]`, endpoint, nodeA, nodeB, selector)
	ffRun(t, router.Router, ffCase{name: "unknown", destination: ffGlobalV6, want: ffReject})
	router.expectLine(t, "outbound/wireguard[wg-detour] IPv6 is not probed yet")
	router.wait(t, "wg-detour")
	ffRun(t, router.Router, ffCase{name: "works", destination: ffGlobalV6, want: ffFlowed})
	selector.selected = nodeB
	ffRun(t, router.Router, ffCase{name: "another node under the detour", destination: ffGlobalV6, want: ffReject})
	router.wait(t, "wg-detour")

	router.handshake.setHold()
	router.handshake.answer("1.1.1.1")
	selector.selected = nodeA
	ffRun(t, router.Router, ffCase{name: "reset again", destination: ffGlobalV6, want: ffReject})
	selector.selected = nodeB
	ffRun(t, router.Router, ffCase{name: "reset during the probe", destination: ffGlobalV6, want: ffReject})
	router.handshake.release()
	router.wait(t, "wg-detour")
	if router.state("wg-detour") != fastFailMarkUnknownLx {
		t.Fatalf("the probe for the old path set the mark: %d", router.state("wg-detour"))
	}
}

// PR2, PR7: an outbound created again starts unknown.
func TestFastFail_PR7_NewObjectStartsUnknown(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[]`)
	ffRun(t, router.Router, ffCase{name: "unknown", destination: ffGlobalV6, want: ffReject})
	router.wait(t, "vless-node")
	ffRun(t, router.Router, ffCase{name: "works", destination: ffGlobalV6, want: ffContinue})
	router.handshake.setHold()
	router.manager.outbounds["vless-node"] = &ffOutbound{C.TypeVLESS, "vless-node"}
	ffRun(t, router.Router, ffCase{name: "a new object", destination: ffGlobalV6, want: ffReject})
	router.handshake.release()
	router.wait(t, "vless-node")
}

// P3, S30: what auto passes, the probe still judges.
func TestFastFail_S30_AutoThenProbe(t *testing.T) {
	fastFail := ffAll(t)
	fastFail.Probe.Exclude = map[string]bool{}
	ula := &ffTunnel{ffFlow: ffFlow{ffOutbound: ffOutbound{C.TypeWireGuard, "wg-ula"}, preMatch: adapter.PreMatchFlow},
		inet4: netip.MustParseAddr("10.0.0.2"), inet6: netip.MustParseAddr("fd00::2"), mtu: 1408, allowed: ffAllowAll}
	router := newFastFailProbeRouterLx(t, fastFail, "wg-ula", `[]`, ula)
	router.handshake.answer("1.1.1.1", "8.8.8.8")
	ffRun(t, router.Router, ffCase{name: "auto passes, unknown", destination: ffGlobalV6, want: ffReject})
	router.wait(t, "wg-ula")
	ffRun(t, router.Router, ffCase{name: "the probe fails", destination: ffGlobalV6, want: ffReject})
	router.expectLine(t, "outbound/wireguard[wg-ula] does not carry IPv6: no TLS answer through it")
	ffRun(t, router.Router, ffCase{name: "IPv4 flows", destination: ffV4, want: ffFlowed})
}

// K7: the lookahead with an ip_version list takes the probe; one with only
// allowed_ips does not.
func TestFastFail_K7_LookaheadProbe(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[{"action":"sniff","tcp_lookahead":{"ip_version":[6]}}]`)
	ffRun(t, router.Router, ffCase{name: "lookahead probe", destination: ffGlobalV6, want: ffReject})
	router.expectLine(t, "IPv6 is not probed yet")
	router.wait(t, "vless-node")
	other := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[{"action":"sniff","tcp_lookahead":{"allowed_ips":true}}]`)
	ffRun(t, other.Router, ffCase{name: "no ip_version, no probe", destination: ffGlobalV6, want: ffContinue})
}

// fastFailConn is a connection whose writes reach the client.
type ffConn struct {
	net.Conn
}

func (c *ffConn) Write(b []byte) (int, error) { return len(b), nil }

// PR5: the first bytes received through the node on a connection that is not
// over IPv6 start the probe; a connection over IPv6 is not wrapped.
func TestFastFail_PR5_TrafficTrigger(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAll(t), "vless-node", `[]`)
	var tracker *fastFailTrackerLx
	for _, candidate := range router.trackers {
		if found, isFastFail := candidate.(*fastFailTrackerLx); isFastFail {
			tracker = found
		}
	}
	if tracker == nil {
		t.Fatal("no trigger tracker with the probe on")
	}
	node := router.manager.outbounds["vless-node"]
	conn := &ffConn{}
	v6 := adapter.InboundContext{Network: N.NetworkTCP, Destination: M.ParseSocksaddr(ffGlobalV6), OutboundChain: []adapter.Outbound{node}}
	if tracker.RoutedConnection(context.Background(), conn, v6, nil, node) != net.Conn(conn) {
		t.Fatal("a connection over IPv6 is wrapped")
	}
	v4 := adapter.InboundContext{Network: N.NetworkTCP, Destination: M.ParseSocksaddr(ffV4), OutboundChain: []adapter.Outbound{node}}
	wrapped := tracker.RoutedConnection(context.Background(), conn, v4, nil, node)
	if wrapped == net.Conn(conn) {
		t.Fatal("a connection over IPv4 through an unknown node is not wrapped")
	}
	if router.handshake.calls.Load() != 0 {
		t.Fatal("probed before any traffic")
	}
	wrapped.Write([]byte("answer"))
	router.wait(t, "vless-node")
	if router.state("vless-node") != fastFailMarkWorksLx {
		t.Fatalf("mark %d, want works", router.state("vless-node"))
	}
	if tracker.RoutedConnection(context.Background(), conn, v4, nil, node) != net.Conn(conn) {
		t.Fatal("a node with a fresh mark is wrapped")
	}
	flow := tracker.RoutedFlow(context.Background(), v4, nil, node)
	if flow != nil {
		t.Fatal("a flow through a node with a fresh mark is tracked")
	}

	direct := ffDirectIf()
	router.manager.outbounds[direct.Tag()] = direct
	flowMetadata := adapter.InboundContext{Network: N.NetworkUDP, Destination: M.ParseSocksaddr(ffV4), OutboundChain: []adapter.Outbound{direct}}
	flow = tracker.RoutedFlow(context.Background(), flowMetadata, nil, direct)
	if flow == nil {
		t.Fatal("a flow through an unknown node is not tracked")
	}
	flow.CountForward(100)
	if router.handshake.calls.Load() != 6 {
		t.Fatal("bytes towards the server start a probe")
	}
	flow.CountReverse(100)
	router.wait(t, "direct-if")
	if router.state("direct-if") != fastFailMarkWorksLx {
		t.Fatalf("mark %d, want works", router.state("direct-if"))
	}
}

// The probe off: no tracker, no marks.
func TestFastFail_ProbeOff(t *testing.T) {
	router := newFastFailProbeRouterLx(t, ffAuto, "vless-node", `[]`)
	if router.fastFailProbeLx != nil || len(router.trackers) != 0 {
		t.Fatal("the probe is off")
	}
	ffRun(t, router.Router, ffCase{name: "auto only", destination: ffGlobalV6, want: ffContinue})
}
