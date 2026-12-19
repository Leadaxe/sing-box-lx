//go:build with_lx_command

package dns

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxtrace"
	"github.com/sagernet/sing-box/common/refusal"
	C "github.com/sagernet/sing-box/constant"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing/service"
)

// lx: SPEC 189 R4 — a query ended by a reject rule of dns.rules reaches no
// server, so the DNS query stream (SPEC 018) does not carry it.
// The routers call it where the query ends, not where the rule matches: a match
// behind a pending race may still lose to it. The store is looked up in the router's context: that of a query may lack it.
func (r *Router) recordRefusalLx(ctx context.Context, index int, rule adapter.DNSRule) {
	if lxtrace.From(ctx) != nil { // R6
		return
	}
	action, isReject := rule.Action().(*R.RuleActionReject)
	if !isReject {
		return
	}
	store := service.PtrFromContext[refusal.Store](r.ctx)
	metadata := adapter.ContextFrom(ctx)
	if store == nil || metadata == nil {
		return
	}
	method := refusal.MethodReject
	if action.Method == C.RuleActionRejectMethodDrop {
		method = refusal.MethodDrop
	}
	store.Record(refusal.Refusal{
		Network:     refusal.NetworkDNS,
		Inbound:     metadata.Inbound,
		InboundType: metadata.InboundType,
		Source:      metadata.Source,
		Domain:      metadata.Domain,
		User:        metadata.User,
		QueryType:   metadata.QueryType,
		ProcessInfo: metadata.ProcessInfo,
		RuleIndex:   index,
		Rule:        rule.String(),
		Method:      method,
	})
}
