//go:build !with_lx_command

package route

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

// lx: SPECS/TASKS/167-RULE_MATCH_COUNTERS — without with_lx_command the router
// keeps no counters: nothing is allocated and nothing is counted.
func TestRuleHits_StubCountsNothing_LX(t *testing.T) {
	r := &Router{rules: make([]adapter.Rule, 3)}
	r.initRuleHits()
	r.countRuleHit(context.Background(), 1)
	r.countPreMatchHit(&adapter.InboundContext{}, 1, adapter.PreMatchResult{Action: adapter.PreMatchReject})
	if r.ruleHits != nil || r.RuleHits() != nil {
		t.Fatalf("stub build counted: %v", r.RuleHits())
	}
}
