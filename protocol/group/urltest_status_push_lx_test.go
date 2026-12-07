package group

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/observable"
)

// lx: SPEC 168 §6 — the status of a group reaches the subscribers of the groups
// at the start and the end of a run and on a change of the penalties, and
// last_check_time of failover and balancer counts the scheduled runs.

// statusFrames counts the pushes of the history storage, the signal
// SubscribeGroups sends a frame on, and samples the run state at each one.
type statusFrames struct {
	pushes  atomic.Int32
	running atomic.Int32
	idle    atomic.Int32
}

func watchStatusFrames(t *testing.T, g *URLTestGroup, s *URLTest) *statusFrames {
	t.Helper()
	frames := &statusFrames{}
	subscriber := observable.NewSubscriber[struct{}](1)
	t.Cleanup(func() { _ = subscriber.Close() })
	g.history.AddUpdateHook(subscriber)
	subscription, done := subscriber.Subscription()
	go func() {
		for {
			select {
			case <-subscription:
			case <-done:
				return
			}
			frames.pushes.Add(1)
			if running, _, _, _ := s.RunStateLx(); running {
				frames.running.Add(1)
			} else {
				frames.idle.Add(1)
			}
		}
	}()
	return frames
}

func TestStatusPush_runStartAndEnd(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	g, _ := newOrderedTestGroup(t, a, b)
	s := &URLTest{outbound: g.outbound, logger: log.NewNOPFactory().NewLogger("test"), group: g}
	s.ordered = true
	if _, _, _, lastEnd := s.RunStateLx(); !lastEnd.IsZero() {
		t.Fatal("no run yet")
	}
	frames := watchStatusFrames(t, g, s)
	before := time.Now()
	if _, err := g.runLx(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool { return frames.idle.Load() > 0 })
	if frames.running.Load() == 0 {
		t.Fatal("no frame while the run was in flight")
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

func TestStatusPush_penalties(t *testing.T) {
	a := newFailoverNode("a", 0)
	g := newFailoverTestGroup(t, a)
	s := &URLTest{outbound: g.outbound, logger: log.NewNOPFactory().NewLogger("test"), group: g}
	frames := watchStatusFrames(t, g, s)
	g.penaltyAddAt("a", time.Now())
	waitUntil(t, func() bool { return frames.pushes.Load() >= 1 })
	pushed := frames.pushes.Load()
	g.penaltyResetAll()
	waitUntil(t, func() bool { return frames.pushes.Load() > pushed })
	pushed = frames.pushes.Load()
	g.penaltyResetAll() // nothing to reset: no frame
	time.Sleep(50 * time.Millisecond)
	if frames.pushes.Load() != pushed {
		t.Fatal("a reset of no penalties pushed a frame")
	}
}
