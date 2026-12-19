//go:build !with_lx_command

package dns

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
)

// lx: SPEC 167 — without with_lx_command nothing reads the counters, so nothing
// counts; the match still reaches the connection-test trace (SPEC 139).

func (r *Router) initRuleHits() {}

func (r *Router) ruleMatched(ctx context.Context, index int, rule adapter.DNSRule) {
	traceDNSRule(ctx, index, rule)
}

func (r *Router) recordRefusalLx(ctx context.Context, index int, rule adapter.DNSRule) {}

func (r *Router) countFinalHit(ctx context.Context) {}

func (r *Router) RuleHits() []uint64 { return nil }
