package route

import (
	"context"
	"errors"
	"net"
	"os"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/refusal"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing-tun"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 188 — the pass over route.rules for a connection from a tunnel peer to
// the device itself. The rule numbers in the comments are those of
// SPECS/TASKS/188-HOST_INGRESS_RULES/ALGORITHM.md.
//
// PreMatch cannot answer here: it gives the same "continue" for a rule that leads
// to direct, for a stop at sniff and for no rule at all (A4).

var _ adapter.HostIngressRouterLx = (*Router)(nil)

// JudgeHostIngressLx takes the metadata the full pass would see: the endpoint as
// the inbound, loopback as the destination, the asked address as the origin one.
func (r *Router) JudgeHostIngressLx(metadata adapter.InboundContext) adapter.HostIngressVerdictLx {
	ctx := log.ContextWithNewID(r.ctx)
	if r.prepareMatchMetadata(ctx, &metadata) != nil {
		return r.hostIngressAcceptLx(ctx, &metadata, -1, "no metadata")
	}
	isICMP := metadata.Network == N.NetworkICMP
	blind := false      // a sniff rule matched: names exist, the pass does not know them
	remembered := false // an unknown route stands above (P12)
	for index, rule := range r.rules {
		metadata.ResetRuleCache()
		var matched R.MatchLx
		if blind {
			matched = R.MatchBlindLx(rule, &metadata)
		} else if rule.Match(&metadata) {
			matched = R.MatchYesLx
		}
		if matched == R.MatchNoLx {
			continue
		}
		unknown := matched == R.MatchUnknownLx
		if unknown {
			r.logger.DebugContext(ctx, "host-ingress[", index, "] ", rule, " => ", rule.Action(), " (needs a name)")
		} else {
			r.logger.DebugContext(ctx, "host-ingress[", index, "] ", rule, " => ", rule.Action())
		}
		switch action := rule.Action().(type) {
		case *R.RuleActionSniff: // P1
			if !isICMP && !unknown {
				blind = true
			}
		case *R.RuleActionReject: // P2
			if unknown || remembered {
				return r.hostIngressAcceptLx(ctx, &metadata, index, "needs a name")
			}
			return r.hostIngressRejectLx(ctx, &metadata, index, action)
		case *R.RuleActionRoute, *R.RuleActionBypass: // P3, P4, P5, P6
			outboundTag, options := hostIngressTargetLx(action)
			if outboundTag == "" {
				if _, isBypass := action.(*R.RuleActionBypass); isBypass {
					continue
				}
			}
			chain := r.hostIngressChainLx(outboundTag, metadata.Network)
			if unknown {
				if isBlockLx(chain) {
					return r.hostIngressAcceptLx(ctx, &metadata, index, "needs a name")
				}
				remembered = true
				continue
			}
			if hasOverrideLx(options) {
				return r.hostIngressAcceptLx(ctx, &metadata, index, "override")
			}
			if !isDirectLx(chain) {
				return r.hostIngressAcceptLx(ctx, &metadata, index, "other outbound")
			}
			r.countRuleHit(ctx, index)
			return r.hostIngressDeliverLx(metadata, rule, chain)
		case *R.RuleActionResolve: // P6
		case *R.RuleActionRouteOptions: // P7, P8
			if hasOverrideLx(action) {
				return r.hostIngressAcceptLx(ctx, &metadata, index, "override")
			}
		case *R.RuleActionHijackDNS: // P9
			if isICMP {
				continue
			}
			if unknown {
				if metadata.Destination.Port == 53 {
					return r.hostIngressAcceptLx(ctx, &metadata, index, "needs a name")
				}
				continue
			}
			if remembered {
				return r.hostIngressAcceptLx(ctx, &metadata, index, "needs a name")
			}
			if metadata.Network != N.NetworkUDP {
				return r.hostIngressAcceptLx(ctx, &metadata, index, "DNS over TCP")
			}
			r.countRuleHit(ctx, index)
			return adapter.HostIngressVerdictLx{Action: tun.ActionHijackDNS}
		default: // P10
			return r.hostIngressAcceptLx(ctx, &metadata, index, "other action")
		}
	}
	if isBlockLx(r.hostIngressChainLx("", metadata.Network)) { // F2
		return r.hostIngressAcceptLx(ctx, &metadata, len(r.rules), "final is block")
	}
	return r.hostIngressDeliverLx(metadata, hostNoRuleLx{}, nil) // F1
}

func (r *Router) hostIngressAcceptLx(ctx context.Context, metadata *adapter.InboundContext, index int, reason string) adapter.HostIngressVerdictLx {
	r.logger.DebugContext(ctx, "host-ingress: ", metadata.Network, " connection from ", metadata.Source, " to ", metadata.OriginDestination, " goes through the full pass: rule[", index, "] ", reason)
	return adapter.HostIngressVerdictLx{Action: tun.ActionAccept}
}

// hostIngressRejectLx asks the flood counter of the rule once per flow: the
// verdict holds for the repeats of the packet.
func (r *Router) hostIngressRejectLx(ctx context.Context, metadata *adapter.InboundContext, index int, action *R.RuleActionReject) adapter.HostIngressVerdictLx {
	rejectErr := action.Error(r.ctx)
	if rejectErr == nil && metadata.Network == N.NetworkICMP {
		return r.hostIngressAcceptLx(ctx, metadata, index, "the endpoint replies")
	}
	verdict, method := tun.ActionReject, refusal.MethodReject
	if errors.Is(rejectErr, R.ErrDrop) {
		verdict, method = tun.ActionDrop, refusal.MethodDrop
	}
	r.countRuleHit(ctx, index)
	refused := *metadata
	refused.Destination = metadata.OriginDestination
	r.recordRefusalLx(&refused, index, method) // SPEC 189 R3
	return adapter.HostIngressVerdictLx{Action: verdict}
}

// hostIngressDeliverLx puts a delivered flow into the connection list (D2) with
// the address the peer asked for. Without a chain no rule matched, and the flow
// is shown with the device in place of an outbound.
func (r *Router) hostIngressDeliverLx(metadata adapter.InboundContext, rule adapter.Rule, chain []adapter.Outbound) adapter.HostIngressVerdictLx {
	metadata.Destination = metadata.OriginDestination
	metadata.OutboundChain = chain
	var outbound adapter.Outbound = hostDeviceLx{}
	if len(chain) > 0 {
		outbound = chain[len(chain)-1]
	}
	return adapter.HostIngressVerdictLx{
		Action: tun.ActionFlow,
		WrapTracker: func(ctx context.Context, logger tun.FlowTracker) tun.FlowTracker {
			trackers := []tun.FlowTracker{logger}
			if interrupter := newFlowInterrupter(chain); interrupter != nil { // V2
				trackers = append(trackers, interrupter)
			}
			for _, tracker := range r.trackers {
				if flowTracker := tracker.RoutedFlow(ctx, metadata, rule, outbound); flowTracker != nil {
					trackers = append(trackers, flowTracker)
				}
			}
			if len(trackers) == 1 {
				return logger
			}
			return &multiFlowTracker{trackers: trackers}
		},
	}
}

func hostIngressTargetLx(action adapter.RuleAction) (string, *R.RuleActionRouteOptions) {
	switch it := action.(type) {
	case *R.RuleActionRoute:
		return it.Outbound, &it.RuleActionRouteOptions
	case *R.RuleActionBypass:
		return it.Outbound, &it.RuleActionRouteOptions
	default:
		return "", nil
	}
}

func hasOverrideLx(options *R.RuleActionRouteOptions) bool {
	return options.OverrideAddress.IsValid() || options.OverridePort > 0
}

// hostIngressChainLx follows selectors to their current choice (P11). Any other
// group picks a node per connection, so the chain ends at it. An empty tag is
// route.final; nil means there is no such outbound.
func (r *Router) hostIngressChainLx(outboundTag string, network string) []adapter.Outbound {
	var outbound adapter.Outbound
	if outboundTag == "" {
		outbound = r.outbound.Default()
	} else {
		outbound, _ = r.outbound.Outbound(outboundTag)
	}
	if outbound == nil {
		return nil
	}
	chain := []adapter.Outbound{outbound}
	for outbound.Type() == C.TypeSelector {
		group, isGroup := outbound.(adapter.OutboundGroup)
		if !isGroup {
			break
		}
		outbound = group.Selected(network)
		if outbound == nil {
			return nil
		}
		chain = append(chain, outbound)
	}
	return chain
}

func isDirectLx(chain []adapter.Outbound) bool {
	return len(chain) > 0 && chain[len(chain)-1].Type() == C.TypeDirect
}

func isBlockLx(chain []adapter.Outbound) bool {
	return len(chain) > 0 && chain[len(chain)-1].Type() == C.TypeBlock
}

// hostDeviceLx and hostNoRuleLx stand in the connection list for the outbound and
// the rule of a flow no rule matched (F1). The readers of the list take a missing
// rule for route.final, which did not carry the flow.
const hostDeviceNameLx = "device"

type hostDeviceLx struct{}

func (hostDeviceLx) Type() string           { return hostDeviceNameLx }
func (hostDeviceLx) Tag() string            { return hostDeviceNameLx }
func (hostDeviceLx) Network() []string      { return []string{N.NetworkTCP, N.NetworkUDP, N.NetworkICMP} }
func (hostDeviceLx) Dependencies() []string { return nil }

func (hostDeviceLx) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, os.ErrInvalid
}

func (hostDeviceLx) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, os.ErrInvalid
}

type hostNoRuleLx struct{}

func (hostNoRuleLx) Start() error                       { return nil }
func (hostNoRuleLx) Close() error                       { return nil }
func (hostNoRuleLx) Type() string                       { return hostDeviceNameLx }
func (hostNoRuleLx) String() string                     { return "no rule" }
func (hostNoRuleLx) Match(*adapter.InboundContext) bool { return false }
func (hostNoRuleLx) Action() adapter.RuleAction         { return hostDeliverActionLx{} }

type hostDeliverActionLx struct{}

func (hostDeliverActionLx) Type() string   { return hostDeviceNameLx }
func (hostDeliverActionLx) String() string { return hostDeviceNameLx }
