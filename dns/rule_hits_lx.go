//go:build with_lx_command

package dns

import (
	"context"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxtrace"
)

// lx: SPEC 167 — per-rule match counters for GetRules. One counter per entry of
// dns.rules, allocated once in Initialize from the raw rules: Start rebuilds the
// rule objects but keeps their order, so the index stays valid. The hot path is a
// bounds check and an atomic add, no lock and no allocation.

func (r *Router) initRuleHits() {
	r.ruleHits = make([]atomic.Uint64, len(r.rawRules)+1)
}

// ruleMatched is called where the router logs a rule match — the legacy loop and
// logRuleMatch, which covers the walk and the armed rules of a race (rule П4). It
// records the match on a connection-test trace (SPEC 139) and counts it unless the
// query belongs to such a test (П5).
func (r *Router) ruleMatched(ctx context.Context, index int, rule adapter.DNSRule) {
	traceDNSRule(ctx, index, rule)
	if uint(index) >= uint(len(r.ruleHits)) || lxtrace.From(ctx) != nil {
		return
	}
	r.ruleHits[index].Add(1)
}

// countFinalHit counts a query that reached the default server, the final of
// dns.rules (П7), at the index after the rules.
func (r *Router) countFinalHit(ctx context.Context) {
	if len(r.ruleHits) == 0 || lxtrace.From(ctx) != nil {
		return
	}
	r.ruleHits[len(r.ruleHits)-1].Add(1)
}

// RuleHits returns a snapshot of the counters, one per entry of dns.rules in
// config order, then the final.
func (r *Router) RuleHits() []uint64 {
	hits := make([]uint64, len(r.ruleHits))
	for i := range r.ruleHits {
		hits[i] = r.ruleHits[i].Load()
	}
	return hits
}
