package group

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 168 §6.1 — last_check_time of failover and balancer counts the
// scheduled runs; a tick skipped as too soon is not a check.

func TestLastCheckTime_scheduledRunSetsItSkippedTickDoesNot(t *testing.T) {
	onFakeClock(t, testLastCheckTime_scheduledRunSetsItSkippedTickDoesNot)
}

func testLastCheckTime_scheduledRunSetsItSkippedTickDoesNot(t *testing.T) {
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

// lx: SPEC 019 §6.2 — in the hold the scheduled check of the held members is a
// check: last_check_time moves while the held node answers, though the run over
// every member is never reached. A tick skipped as too soon is not a check.
func TestLastCheckTime_holdCountsTheCheckOfTheHeldNode(t *testing.T) {
	onFakeClock(t, testLastCheckTime_holdCountsTheCheckOfTheHeldNode)
}

func testLastCheckTime_holdCountsTheCheckOfTheHeldNode(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 100*time.Millisecond)
	g := newFailoverTestGroup(t, a, b)
	s := &URLTest{outbound: g.outbound, logger: log.NewNOPFactory().NewLogger("test"), group: g}
	s.hold = true
	if _, _, _, lastEnd := s.RunStateLx(); !lastEnd.IsZero() {
		t.Fatal("no run yet")
	}
	// Cold start: nothing is held, the run goes over every member.
	if _, err := g.runLx(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	assertSelected(t, g, N.NetworkTCP, a)
	if _, _, _, lastEnd := s.RunStateLx(); time.Since(lastEnd) > time.Minute {
		t.Fatalf("the run over every member sets last_check_time: %v", lastEnd)
	}

	hourAgo := func() {
		mark := rrClock(time.Now().Add(-time.Hour))
		g.runs.access.Lock()
		g.runs.lastEnd = mark
		g.runs.access.Unlock()
		g.urgent.access.Lock()
		g.urgent.lastEnd = mark
		g.urgent.access.Unlock()
	}

	// The held node answers: only it is probed, and that is a check.
	hourAgo()
	ageHistory(g)
	resetDials(a, b)
	if _, err := g.runLx(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	assertDials(t, a, 1)
	assertDials(t, b, 0)
	if _, _, _, lastEnd := s.RunStateLx(); time.Since(lastEnd) > time.Minute {
		t.Fatalf("the scheduled check of the held node did not move last_check_time: %v", lastEnd)
	}

	// A tick skipped as too soon is not a check.
	hourAgo()
	g.lastTickRunEnd.Store(rrClock(time.Now()))
	if _, err := g.runLx(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, _, _, skipped := s.RunStateLx(); time.Since(skipped) < 30*time.Minute {
		t.Fatalf("a skipped tick moved last_check_time to %v", skipped)
	}

	// fastest without the hold keeps the run over every member as its mark.
	s.hold = false
	g.runs.access.Lock()
	g.runs.lastEnd = rrClock(time.Now())
	g.runs.access.Unlock()
	if _, _, _, lastEnd := s.RunStateLx(); time.Since(lastEnd) < 30*time.Minute {
		t.Fatalf("fastest took the mark of the gate: %v", lastEnd)
	}
}
