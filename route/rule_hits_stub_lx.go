//go:build !with_lx_command

package route

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
)

// lx: SPEC 167 — without with_lx_command nothing reads the counters, so nothing
// counts: the hooks are empty and the router costs what upstream's does.

func (r *Router) initRuleHits() {}

func (r *Router) countRuleHit(ctx context.Context, index int) {}

func (r *Router) ruleMatchedLx(ctx context.Context, metadata *adapter.InboundContext, index int) {}

func (r *Router) countPreMatchHit(metadata *adapter.InboundContext, index int, result adapter.PreMatchResult) {
}

func (r *Router) RuleHits() []uint64 { return nil }

func (r *Router) recordRefusalLx(metadata *adapter.InboundContext, index int, method string) {}
