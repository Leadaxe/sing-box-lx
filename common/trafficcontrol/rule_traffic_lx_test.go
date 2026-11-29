//go:build with_lx_command

package trafficcontrol

import (
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

// lx: SPECS/TASKS/167-RULE_MATCH_COUNTERS П8 — the cost a closing connection
// pays to add its bytes to its rule's sum: a map lookup, no allocation once the
// rule has a sum.

type benchRule struct {
	adapter.Rule
	n int
}

func TestRuleTrafficAdd_NoAllocation_LX(t *testing.T) {
	var traffic ruleTrafficLx
	rule := &benchRule{}
	metadata := &TrackerMetadata{Rule: rule, Upload: new(atomic.Int64), Download: new(atomic.Int64)}
	metadata.Upload.Store(3)
	metadata.Download.Store(5)
	traffic.add(metadata)
	allocs := testing.AllocsPerRun(1000, func() { traffic.add(metadata) })
	if allocs != 0 {
		t.Fatalf("adding to an existing sum allocates: %v", allocs)
	}
	if sum := traffic.closed[rule]; sum[0] != 3*1002 || sum[1] != 5*1002 {
		t.Fatalf("sum = %v", *sum)
	}
}

func BenchmarkRuleTrafficAdd_LX(b *testing.B) {
	var traffic ruleTrafficLx
	rules := make([]adapter.Rule, 64)
	for i := range rules {
		rules[i] = &benchRule{n: i}
	}
	metadata := make([]*TrackerMetadata, len(rules)+1)
	for i := range metadata {
		var rule adapter.Rule
		if i < len(rules) {
			rule = rules[i]
		}
		metadata[i] = &TrackerMetadata{Rule: rule, Upload: new(atomic.Int64), Download: new(atomic.Int64)}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		traffic.add(metadata[i%len(metadata)])
	}
}
