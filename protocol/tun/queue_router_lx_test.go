//go:build with_lx_command

package tun

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

type recordingRouter struct {
	adapter.Router
	queued []bool
}

func (r *recordingRouter) PreMatch(metadata adapter.InboundContext, firstPacket []byte) adapter.PreMatchResult {
	r.queued = append(r.queued, metadata.PreMatchQueueLx)
	return adapter.PreMatchResult{}
}

// lx: SPECS/TASKS/167-RULE_MATCH_COUNTERS П3а — the queue judges through a
// wrapper that marks its pre-match; the TUN judges through the router itself.
func TestQueueRouterMarksPreMatch_LX(t *testing.T) {
	router := &recordingRouter{}
	queueRouterLx(router).PreMatch(adapter.InboundContext{}, nil)
	router.PreMatch(adapter.InboundContext{}, nil)
	if len(router.queued) != 2 || !router.queued[0] || router.queued[1] {
		t.Fatalf("queued = %v, want [true false]", router.queued)
	}
}

// The wrapper is built per judged first packet of the queue. Called directly
// it stays on the stack; on the real path it reaches adapter.JudgeFlow as an
// interface and costs one 16-byte allocation, next to the metadata PreMatch
// already moves to the heap.
func BenchmarkQueueRouter_LX(b *testing.B) {
	router := &recordingRouter{}
	metadata := adapter.InboundContext{}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		router.queued = router.queued[:0]
		queueRouterLx(router).PreMatch(metadata, nil)
	}
}
