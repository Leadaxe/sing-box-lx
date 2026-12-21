package route

import (
	"context"
	"errors"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	R "github.com/sagernet/sing-box/route/rule"
	F "github.com/sagernet/sing/common/format"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

// lx: SPEC 187 — lx.fast_fail in the early pass. The rules are
// SPECS/TASKS/187-FAST_FAIL/ALGORITHM.md; the numbers in the comments are
// theirs. The early pass refuses a flow the outbound cannot carry by its
// settings, so the application gets "connection refused" before the
// handshake instead of "connected, then dropped"; sing-tun's flow dispatcher
// turns the reject verdict into RST or ICMP on every stack.

// fastFailAddressesLx is an outbound with an ip_version judgement (J2): the
// addresses and the MTU of the tunnel. known is false while they are unknown
// (an OpenVPN or OpenConnect endpoint without a session, J3).
type fastFailAddressesLx interface {
	FastFailAddressesLx() (inet4 netip.Addr, inet6 netip.Addr, mtu uint32, known bool)
}

// fastFailAllowedLx is an outbound with an allowed_ips judgement (J2, J5).
type fastFailAllowedLx interface {
	FastFailAllowedLx(address netip.Addr) bool
}

// fastFailIPv6MinimumMTULx is the IPv6 minimum link MTU (RFC 8200), below
// which the packet path of sing-tun refuses an IPv6 flow to a port (J4).
const fastFailIPv6MinimumMTULx = 1280

// fastFailGroupDepthLx bounds the group walk of J1 against a ring of groups
// assembled at run time (SPEC 024); past it the outbound passes.
const fastFailGroupDepthLx = 16

// fastFailLookaheadLx is the lookahead state of one TCP flow (§4.5): active
// once the flow passed a sniff line with tcp_lookahead, and the set L of
// checks.
type fastFailLookaheadLx struct {
	active bool
	checks option.LXFastFailResolved
}

// fastFailFromContextLx reads the resolved lx.fast_fail once, at router
// construction.
func fastFailFromContextLx(ctx context.Context) option.LXFastFailResolved {
	return service.PtrFromContext[option.LXResolved](ctx).FastFailOrOff()
}

// fastFailPacketVersionLx is the IP version of the packet: the one the stack
// answers on, and the one tcp_lookahead.ip_version admits (L1, §7).
func fastFailPacketVersionLx(packetDestination M.Socksaddr) int {
	address := packetDestination.Addr.Unmap()
	if address.Is4() {
		return 4
	}
	if address.Is6() {
		return 6
	}
	return 0
}

// fastFailDestinationLx is D (§3): the destination after route-options. A
// FakeIP name gives the resolved address of the packet's IP version, if there
// is one, otherwise only that version. judged is false for a name that is not
// FakeIP (an override_address with a name): its version is decided by the
// resolution of the main pass, so there is nothing to judge.
func fastFailDestinationLx(metadata *adapter.InboundContext, packetDestination M.Socksaddr) (address netip.Addr, version int, judged bool) {
	if metadata.Destination.IsIP() {
		address = metadata.Destination.Addr.Unmap()
		if address.Is4() {
			return address, 4, true
		}
		return address, 6, true
	}
	if !metadata.FakeIP {
		return netip.Addr{}, 0, false
	}
	version = fastFailPacketVersionLx(packetDestination)
	for _, resolved := range metadata.DestinationAddresses {
		if resolved.Is4() == (version == 4) {
			return resolved.Unmap(), version, true
		}
	}
	return netip.Addr{}, version, version != 0
}

// fastFailJudgeLx is J(o, D, S) (§4.2, §10.5 W1): the reason of a refusal, or
// "" for pass. probe is true where the judgement may start an IPv6 probe: the
// flow is judged at this node (PR5, Q5).
func (r *Router) fastFailJudgeLx(outbound adapter.Outbound, network string, address netip.Addr, version int, checks option.LXFastFailResolved, depth int) string {
	return r.fastFailJudgeNodeLx(outbound, network, address, version, checks, depth, true)
}

func (r *Router) fastFailJudgeNodeLx(outbound adapter.Outbound, network string, address netip.Addr, version int, checks option.LXFastFailResolved, depth int, probe bool) string {
	if depth > fastFailGroupDepthLx {
		return ""
	}
	if group, isGroup := outbound.(adapter.OutboundGroup); isGroup {
		// J1, AU4: urltest picks a node per connection, so it is refused only
		// if every member refuses; a selector is its current choice. Of the
		// members of a urltest only the one it selects now is probed (Q5).
		if _, isPerConnection := outbound.(perConnectionGroupLx); isPerConnection {
			members := group.All()
			if len(members) == 0 {
				return ""
			}
			selected := group.Selected(network)
			for _, tag := range members {
				member, loaded := r.outbound.Outbound(tag)
				if !loaded {
					return ""
				}
				memberProbe := probe && selected != nil && selected.Tag() == tag
				if r.fastFailJudgeNodeLx(member, network, address, version, checks, depth+1, memberProbe) == "" {
					return ""
				}
			}
			return F.ToString("no member of outbound/", outbound.Type(), "[", outbound.Tag(), "] can deliver it")
		}
		selected := group.Selected(network)
		if selected == nil {
			return ""
		}
		return r.fastFailJudgeNodeLx(selected, network, address, version, checks, depth+1, probe)
	}
	// AU5: network, then ip_version, then allowed_ips, then the probe (P3).
	if checks.Network {
		if reason := fastFailNetworkLx(outbound, network); reason != "" {
			return reason
		}
	}
	if reason := r.fastFailAutoLx(outbound, address, version, checks); reason != "" {
		return reason
	}
	if checks.IPv6Probe && version == 6 && fastFailGlobalIPv6Lx(address) {
		return r.fastFailProbeLx.judge(outbound, probe)
	}
	return ""
}

// fastFailAutoLx is ip_version and allowed_ips of auto (AU1, AU2) for a node:
// two cached reads, no network (J7).
func (r *Router) fastFailAutoLx(outbound adapter.Outbound, address netip.Addr, version int, checks option.LXFastFailResolved) string {
	if facts, hasFacts := outbound.(fastFailAddressesLx); hasFacts {
		// J3: unknown is not "no".
		inet4, inet6, mtu, known := facts.FastFailAddressesLx()
		if !known {
			return ""
		}
		if checks.IPVersion {
			tunnelAddress := inet4
			if version == 6 {
				tunnelAddress = inet6
			}
			if !tunnelAddress.IsValid() {
				return F.ToString("outbound/", outbound.Type(), "[", outbound.Tag(), "] has no IPv", version, " address")
			}
			if version == 6 && mtu != 0 && mtu < fastFailIPv6MinimumMTULx {
				return F.ToString("outbound/", outbound.Type(), "[", outbound.Tag(), "] has MTU ", mtu, ", below the IPv6 minimum 1280")
			}
		}
		if checks.AllowedIPs && address.IsValid() {
			allowed, hasAllowed := outbound.(fastFailAllowedLx)
			if hasAllowed && !allowed.FastFailAllowedLx(address) {
				return F.ToString("outside allowed_ips of outbound/", outbound.Type(), "[", outbound.Tag(), "]")
			}
		}
		return ""
	}
	if checks.IPVersion && address.IsValid() {
		if socks, isSOCKS := outbound.(fastFailSOCKSLx); isSOCKS && version == 6 && socks.FastFailSOCKS4Lx() {
			return F.ToString("outbound/socks[", outbound.Tag(), "] is SOCKS4, without IPv6")
		}
		if direct, isDirect := outbound.(fastFailDirectLx); isDirect {
			if reason := r.fastFailDirectLx(outbound, direct.FastFailInterfaceLx(), address); reason != "" {
				return reason
			}
		}
	}
	if checks.AllowedIPs && address.IsValid() {
		if routes, hasRoutes := outbound.(fastFailRoutesLx); hasRoutes {
			inside, known := routes.FastFailRoutesLx(address)
			if known && !inside {
				return F.ToString("outside the routes of outbound/", outbound.Type(), "[", outbound.Tag(), "]")
			}
		}
	}
	return ""
}

// fastFailOutboundLx is the outbound a route action names, or route.final.
func (r *Router) fastFailOutboundLx(outboundTag string) adapter.Outbound {
	if outboundTag == "" {
		return r.outbound.Default()
	}
	outbound, loaded := r.outbound.Outbound(outboundTag)
	if !loaded {
		return nil
	}
	return outbound
}

// fastFailRefuseLx judges the outbound of a route action or of route.final
// for D with the checks; ok is true on a refusal, with the reject verdict
// logged (G1).
func (r *Router) fastFailRefuseLx(ctx context.Context, metadata *adapter.InboundContext, packetDestination M.Socksaddr, outbound adapter.Outbound, checks option.LXFastFailResolved) (adapter.PreMatchResult, bool) {
	if outbound == nil || !checks.Enabled() {
		return adapter.PreMatchResult{}, false
	}
	address, version, judged := fastFailDestinationLx(metadata, packetDestination)
	if !judged {
		return adapter.PreMatchResult{}, false
	}
	reason := r.fastFailJudgeLx(outbound, metadata.Network, address, version, checks, 0)
	if reason == "" {
		return adapter.PreMatchResult{}, false
	}
	r.fastFailLogLx(ctx, metadata, reason)
	return adapter.PreMatchResult{Action: adapter.PreMatchReject}, true
}

func (r *Router) fastFailLogLx(ctx context.Context, metadata *adapter.InboundContext, reason string) {
	r.logger.DebugContext(ctx, "pre-match: fast-fail reject ", metadata.Network, " connection from ", metadata.Source, " to ", metadata.Destination, ": ", reason)
}

// preMatchFlowLx is preMatchFlow behind the judgement with F (U2, T2): the
// route action and route.final, for UDP and for TCP before any sniff line.
// The bypass branch calls preMatchFlow directly and stays unjudged (U2); ICMP
// is never judged (J8).
func (r *Router) preMatchFlowLx(ctx context.Context, metadata *adapter.InboundContext, packetDestination M.Socksaddr, matchedRule adapter.Rule, outboundTag string) adapter.PreMatchResult {
	if r.fastFailLx.Enabled() && metadata.Network != N.NetworkICMP {
		result, refused := r.fastFailRefuseLx(ctx, metadata, packetDestination, r.fastFailOutboundLx(outboundTag), r.fastFailLx)
		if refused {
			return result
		}
	}
	return r.preMatchFlow(ctx, metadata, packetDestination, matchedRule, outboundTag)
}

// fastFailEnterLx is L1: a TCP flow matched a sniff line; it enters the
// lookahead if the line has tcp_lookahead turned on and admits the packet's IP
// version. Otherwise the flow stops at the line, as upstream.
func (r *Router) fastFailEnterLx(metadata *adapter.InboundContext, packetDestination M.Socksaddr, action *R.RuleActionSniff) fastFailLookaheadLx {
	if metadata.Network != N.NetworkTCP || !r.fastFailLx.Enabled() ||
		!action.TCPLookaheadLx.Admits(fastFailPacketVersionLx(packetDestination)) {
		return fastFailLookaheadLx{}
	}
	return fastFailLookaheadLx{active: true, checks: action.TCPLookaheadLx.Checks(r.fastFailLx)}
}

// fastFailStepLx is one rule of the lookahead (L3), in place of the upstream
// action switch. done is true when the pass ends with result; otherwise it goes
// on to the next rule. The lookahead never gives flow or bypass (L5): its
// accept is PreMatchContinue, so the main pass sniffs the stream.
func (r *Router) fastFailStepLx(ctx context.Context, metadata *adapter.InboundContext, packetDestination M.Socksaddr, ruleIndex int, rule adapter.Rule, lookahead *fastFailLookaheadLx) (result adapter.PreMatchResult, done bool) {
	accept := adapter.PreMatchResult{Action: adapter.PreMatchContinue}
	switch action := rule.Action().(type) {
	case *R.RuleActionSniff:
		if !action.TCPLookaheadLx.Admits(fastFailPacketVersionLx(packetDestination)) {
			return accept, true
		}
		checks := action.TCPLookaheadLx.Checks(r.fastFailLx)
		lookahead.checks.IPVersion = lookahead.checks.IPVersion && checks.IPVersion
		lookahead.checks.AllowedIPs = lookahead.checks.AllowedIPs && checks.AllowedIPs
		lookahead.checks.Network = lookahead.checks.Network && checks.Network
		lookahead.checks.IPv6Probe = lookahead.checks.IPv6Probe && checks.IPv6Probe
		return result, false
	case *R.RuleActionRouteOptions:
		applyRouteOptionsOverride(metadata, action)
		return result, false
	case *R.RuleActionRoute:
		applyRouteOptionsOverride(metadata, &action.RuleActionRouteOptions)
		return r.fastFailRouteLx(ctx, metadata, packetDestination, action.Outbound, lookahead.checks), true
	case *R.RuleActionReject:
		// Executed as in the early pass: a rule that matched without a name
		// refuses; the application goes on by itself.
		r.fastFailLogLx(ctx, metadata, F.ToString("rule[", ruleIndex, "] matched without a name"))
		if errors.Is(action.Error(r.ctx), R.ErrDrop) {
			return adapter.PreMatchResult{Action: adapter.PreMatchDrop}, true
		}
		return adapter.PreMatchResult{Action: adapter.PreMatchReject}, true
	case *R.RuleActionResolve:
		// Not run: no DNS query in the packet path; D of a FakeIP name keeps
		// only its version.
		return result, false
	default:
		// sniff without tcp_lookahead (Admits is false for it), bypass,
		// hijack-dns and any other action stop the pass with accept.
		return accept, true
	}
}

// fastFailRouteLx is the route action in the lookahead (L3): J with L, then
// the outbound's own answer, of which only reject and drop are executed; the
// router's own refusal of a FakeIP destination without a resolved address does
// not apply.
func (r *Router) fastFailRouteLx(ctx context.Context, metadata *adapter.InboundContext, packetDestination M.Socksaddr, outboundTag string, checks option.LXFastFailResolved) adapter.PreMatchResult {
	accept := adapter.PreMatchResult{Action: adapter.PreMatchContinue}
	outbound := r.fastFailOutboundLx(outboundTag)
	if outbound == nil {
		return accept
	}
	if result, refused := r.fastFailRefuseLx(ctx, metadata, packetDestination, outbound, checks); refused {
		return result
	}
	// A copy: resolveOutbound drops the addresses of a route-only
	// resolution for an outbound that does not need them, and the judgement
	// below still reads them.
	lookup := *metadata
	chain, err := resolveOutbound(outbound, &lookup)
	if err != nil {
		return accept
	}
	flowOutbound, isFlowOutbound := chain[len(chain)-1].(adapter.FlowOutbound)
	if !isFlowOutbound {
		return accept
	}
	flowAction := flowOutbound.PreMatchFlow(metadata.Network, metadata.Destination.Addr)
	if flowAction == adapter.PreMatchFlow && metadata.FakeIP {
		address, _, _ := fastFailDestinationLx(metadata, packetDestination)
		if address.IsValid() {
			flowAction = flowOutbound.PreMatchFlow(metadata.Network, address)
		}
	}
	switch flowAction {
	case adapter.PreMatchReject, adapter.PreMatchDrop:
		return adapter.PreMatchResult{Action: flowAction, Outbound: flowOutbound}
	}
	return accept
}

// fastFailFinalLx is L4: the end of the rules in the lookahead; route.final
// is judged with L, and anything but a refusal is accept.
func (r *Router) fastFailFinalLx(ctx context.Context, metadata *adapter.InboundContext, packetDestination M.Socksaddr, lookahead fastFailLookaheadLx) adapter.PreMatchResult {
	if result, refused := r.fastFailRefuseLx(ctx, metadata, packetDestination, r.outbound.Default(), lookahead.checks); refused {
		return result
	}
	return adapter.PreMatchResult{Action: adapter.PreMatchContinue}
}
