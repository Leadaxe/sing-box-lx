//go:build with_lx_command

package route

import (
	"context"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxtrace"
	tun "github.com/sagernet/sing-tun"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 167 — per-rule match counters for GetRules. One counter per entry of
// route.rules, allocated once in Initialize; the hot path is a bounds check and an
// atomic add, no lock and no allocation. Counters live as long as the router, so a
// restart or a config reload starts from zero.

func (r *Router) initRuleHits() {
	r.ruleHits = make([]atomic.Uint64, len(r.rules)+1)
}

// countRuleHit counts a match of route.rules[index] in the main matching loop
// (rule П1), or of the final outbound at index len(route.rules) (П7).
// Connections of a connection test (SPEC 139) carry a trace and are not counted
// (П5): the match goes to the trace, which names it in the `route` stage.
func (r *Router) countRuleHit(ctx context.Context, index int) {
	if uint(index) >= uint(len(r.ruleHits)) {
		return
	}
	if trace := lxtrace.From(ctx); trace != nil {
		var rule adapter.Rule // nil for the final outbound
		if index < len(r.rules) {
			rule = r.rules[index]
		}
		trace.RuleMatched(index, rule)
		return
	}
	r.ruleHits[index].Add(1)
}

// ruleMatchedLx is the match hook of the main loop: countRuleHit for an entry of
// route.rules, plus the recorder of MatchRoute (SPEC 139 §3.7), which looks at the
// connection before the action of the rule is applied.
func (r *Router) ruleMatchedLx(ctx context.Context, metadata *adapter.InboundContext, index int) {
	if trace := lxtrace.From(ctx); trace != nil {
		trace.RuleMatched(index, r.rules[index])
		recordMatchLx(ctx, metadata, index)
		return
	}
	if uint(index) < uint(len(r.ruleHits)) {
		r.ruleHits[index].Add(1)
	}
}

// countPreMatchHit counts the rule, or the final outbound, that gave a TUN flow
// its verdict in PreMatch (П3): only a verdict that ends the flow before the
// stack counts, and only the rule that made it. Reject, drop and hijack-dns end
// it in every stack; flow and bypass end it only with a port to hand the packets
// to (sing-tun's dispatcher turns a portless one into accept, see
// adapter.JudgeFlow), so such a flow, like a continued one, is counted once later
// by matchRule.
//
// The auto_redirect queue judges the first packet before the TUN does (П3а): a
// packet the queue sends on into the TUN is judged and counted there again, so the
// queue counts only what never reaches it — drop, a TCP reject (answered with a
// reset) and bypass (routed around the TUN, port or not).
func (r *Router) countPreMatchHit(metadata *adapter.InboundContext, index int, result adapter.PreMatchResult) {
	if uint(index) >= uint(len(r.ruleHits)) {
		return
	}
	if metadata.PreMatchQueueLx {
		switch result.Action {
		case adapter.PreMatchDrop, adapter.PreMatchBypass:
		case adapter.PreMatchReject:
			if metadata.Network != N.NetworkTCP {
				return
			}
		default:
			return
		}
		r.ruleHits[index].Add(1)
		return
	}
	switch result.Action {
	case adapter.PreMatchReject, adapter.PreMatchDrop, adapter.PreMatchHijackDNS:
	case adapter.PreMatchFlow, adapter.PreMatchBypass:
		if _, isPort := result.Outbound.(tun.Port); !isPort {
			return
		}
	default:
		return
	}
	r.ruleHits[index].Add(1)
}

// RuleHits returns a snapshot of the counters, one per entry of route.rules in
// config order, then the final outbound.
func (r *Router) RuleHits() []uint64 {
	hits := make([]uint64, len(r.ruleHits))
	for i := range r.ruleHits {
		hits[i] = r.ruleHits[i].Load()
	}
	return hits
}
