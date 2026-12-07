package group

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
)

// lx: SPEC 168 §6.1 — last_check_time of failover and balancer counts the
// scheduled runs; a tick skipped as too soon is not a check.

func TestLastCheckTime_scheduledRunSetsItSkippedTickDoesNot(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	g, _ := newOrderedTestGroup(t, a, b)
	s := &URLTest{outbound: g.outbound, logger: log.NewNOPFactory().NewLogger("test"), group: g}
	s.ordered = true
	if _, _, _, lastEnd := s.RunStateLx(); !lastEnd.IsZero() {
		t.Fatal("no run yet")
	}
	before := time.Now()
	if _, err := g.runLx(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	_, _, _, lastEnd := s.RunStateLx()
	if lastEnd.Before(before.Add(-time.Second)) {
		t.Fatalf("a scheduled failover run sets last_check_time: %v", lastEnd)
	}

	// A tick skipped as too soon is not a check.
	g.runs.access.Lock()
	g.runs.lastEnd = rrClock(time.Now().Add(-time.Hour))
	g.runs.access.Unlock()
	g.lastTickRunEnd.Store(rrClock(time.Now()))
	if _, err := g.runLx(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, _, _, skipped := s.RunStateLx(); time.Since(skipped) < 30*time.Minute {
		t.Fatalf("a skipped tick moved last_check_time to %v", skipped)
	}
}
