//go:build with_lx_command

package route

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	tun "github.com/sagernet/sing-tun"
)

// lx: SPECS/TASKS/167-RULE_MATCH_COUNTERS — the cost of a counted match on the
// hot path: a bounds check, the trace lookup in a connection-sized context and
// an atomic add, with no allocation.

type benchKey struct{ n int }

func benchContext() context.Context {
	// A context about as deep as a routed connection's: log ID, inbound
	// metadata and a few service values.
	ctx := log.ContextWithNewID(context.Background())
	ctx = adapter.WithContext(ctx, &adapter.InboundContext{})
	for i := 0; i < 6; i++ {
		ctx = context.WithValue(ctx, benchKey{i}, i)
	}
	return ctx
}

func TestRuleHits_NoAllocation_LX(t *testing.T) {
	r := &Router{rules: make([]adapter.Rule, 8)}
	r.initRuleHits()
	ctx := benchContext()
	allocs := testing.AllocsPerRun(1000, func() {
		r.countRuleHit(ctx, 3)
		r.countPreMatchHit(4, adapter.PreMatchResult{Action: adapter.PreMatchReject})
	})
	if allocs != 0 {
		t.Fatalf("a counted match allocates: %v", allocs)
	}
	if hits := r.RuleHits(); hits[3] != 1001 || hits[4] != 1001 {
		t.Fatalf("hits = %v", hits)
	}
}

type portOutbound struct {
	adapter.Outbound
	tun.Port
}

// П3: which pre-match verdicts end the flow before the stack. Flow and bypass
// count only with a port; without one sing-tun accepts the flow into the stack
// and matchRule counts it.
func TestRuleHits_P3_PreMatchVerdicts_LX(t *testing.T) {
	cases := []struct {
		name   string
		result adapter.PreMatchResult
		want   uint64
	}{
		{"continue", adapter.PreMatchResult{Action: adapter.PreMatchContinue}, 0},
		{"reject", adapter.PreMatchResult{Action: adapter.PreMatchReject}, 1},
		{"drop", adapter.PreMatchResult{Action: adapter.PreMatchDrop}, 1},
		{"hijack-dns", adapter.PreMatchResult{Action: adapter.PreMatchHijackDNS}, 1},
		{"flow with a port", adapter.PreMatchResult{Action: adapter.PreMatchFlow, Outbound: portOutbound{}}, 1},
		{"flow without a port", adapter.PreMatchResult{Action: adapter.PreMatchFlow, Outbound: stubOutbound{}}, 0},
		{"bypass with a port", adapter.PreMatchResult{Action: adapter.PreMatchBypass, Outbound: portOutbound{}}, 1},
		{"bypass without a port", adapter.PreMatchResult{Action: adapter.PreMatchBypass}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := &Router{rules: make([]adapter.Rule, 2)}
			r.initRuleHits()
			r.countPreMatchHit(1, tc.result)
			r.countPreMatchHit(-1, tc.result)
			if hits := r.RuleHits(); hits[0] != 0 || hits[1] != tc.want {
				t.Fatalf("hits = %v, want [0 %d]", hits, tc.want)
			}
		})
	}
}

type stubOutbound struct{ adapter.Outbound }

func BenchmarkRuleHit_LX(b *testing.B) {
	r := &Router{rules: make([]adapter.Rule, 8)}
	r.initRuleHits()
	ctx := benchContext()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.countRuleHit(ctx, i&7)
	}
}

// All cores hit the same rule — the worst case for the shared cache line.
func BenchmarkRuleHitParallel_LX(b *testing.B) {
	r := &Router{rules: make([]adapter.Rule, 8)}
	r.initRuleHits()
	ctx := benchContext()
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			r.countRuleHit(ctx, 0)
		}
	})
}
