//go:build with_lx_command

package route

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxtrace"
	"github.com/sagernet/sing-box/common/refusal"
	C "github.com/sagernet/sing-box/constant"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing/service"
)

// lx: SPEC 189 — a connection ended by a reject rule gets no outbound and no
// tracker, so it is recorded here. Nothing runs for the other actions.

// ruleMatchedLx is the match hook of the main loop: the counter (SPEC 167) and
// the refusal of a reject rule (SPEC 189 R1). A connection test is neither
// counted nor recorded (R6).
func (r *Router) ruleMatchedLx(ctx context.Context, metadata *adapter.InboundContext, index int) {
	if trace := lxtrace.From(ctx); trace != nil {
		trace.RuleMatched(index, r.rules[index])
		recordMatchLx(ctx, metadata, index) // SPEC 139 §3.7
		return
	}
	if uint(index) < uint(len(r.ruleHits)) {
		r.ruleHits[index].Add(1)
	}
	action, isReject := r.rules[index].Action().(*R.RuleActionReject)
	if !isReject {
		return
	}
	method := refusal.MethodReject
	if action.Method == C.RuleActionRejectMethodDrop {
		method = refusal.MethodDrop
	}
	r.recordRefusalLx(metadata, index, method)
}

// preMatchRefusedLx records a refusal of the early pass (R2); countPreMatchHit
// calls it where the verdict is final. A reject verdict of another action — a
// failed resolve, a lost fake address — is not a refusal (R5).
func (r *Router) preMatchRefusedLx(metadata *adapter.InboundContext, index int, result adapter.PreMatchResult) {
	var method string
	switch result.Action {
	case adapter.PreMatchReject:
		method = refusal.MethodReject
	case adapter.PreMatchDrop:
		method = refusal.MethodDrop
	default:
		return
	}
	if index >= len(r.rules) || r.rules[index] == nil {
		return
	}
	if _, isReject := r.rules[index].Action().(*R.RuleActionReject); !isReject {
		return
	}
	r.recordRefusalLx(metadata, index, method)
}

func (r *Router) recordRefusalLx(metadata *adapter.InboundContext, index int, method string) {
	store := service.PtrFromContext[refusal.Store](r.ctx)
	if store == nil {
		return
	}
	store.Record(refusal.Refusal{
		Network:     metadata.Network,
		Inbound:     metadata.Inbound,
		InboundType: metadata.InboundType,
		Source:      metadata.Source,
		Destination: metadata.Destination,
		Domain:      metadata.Domain,
		Protocol:    metadata.Protocol,
		User:        metadata.User,
		ProcessInfo: metadata.ProcessInfo,
		RuleIndex:   index,
		Rule:        r.rules[index].String(),
		Method:      method,
	})
}
