//go:build with_lx_command

package route

import (
	"context"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxtrace"
	tun "github.com/sagernet/sing-tun"
)

// lx: SPEC 167 — per-rule match counters for GetRules. One counter per entry of
// route.rules, allocated once in Initialize; the hot path is a bounds check and an
// atomic add, no lock and no allocation. Counters live as long as the router, so a
// restart or a config reload starts from zero.

func (r *Router) initRuleHits() {
	r.ruleHits = make([]atomic.Uint64, len(r.rules))
}

// countRuleHit counts a match of route.rules[index] in the main matching loop
// (rule П1). Connections of a connection test (SPEC 139) carry a trace and are
// not counted (П5).
func (r *Router) countRuleHit(ctx context.Context, index int) {
	if uint(index) >= uint(len(r.ruleHits)) || lxtrace.From(ctx) != nil {
		return
	}
	r.ruleHits[index].Add(1)
}

// countPreMatchHit counts the rule that gave a TUN flow its verdict in PreMatch
// (П3): only a verdict that ends the flow before the stack counts, and only the
// rule that made it. Reject, drop and hijack-dns end it in every stack; flow and
// bypass end it only with a port to hand the packets to (sing-tun's dispatcher
// turns a portless one into accept, see adapter.JudgeFlow), so such a flow, like
// a continued one, is counted once later by matchRule.
func (r *Router) countPreMatchHit(index int, result adapter.PreMatchResult) {
	if uint(index) >= uint(len(r.ruleHits)) {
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
// config order.
func (r *Router) RuleHits() []uint64 {
	hits := make([]uint64, len(r.ruleHits))
	for i := range r.ruleHits {
		hits[i] = r.ruleHits[i].Load()
	}
	return hits
}
