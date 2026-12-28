// lx:begin SPEC 125 tick freshness tests

package group

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service/pause"
)

// shiftTime moves the previous tick run end and all history back by d, as if d
// had passed since the last run.
func shiftTime(g *URLTestGroup, d time.Duration) {
	if mark := g.lastTickRunEnd.Load(); mark != 0 {
		g.lastTickRunEnd.Store(mark - int64(d))
	}
	for _, detour := range g.outbounds {
		if history := g.history.LoadURLTestHistory(detour.Tag()); history != nil {
			g.history.StoreURLTestHistory(detour.Tag(), &adapter.URLTestHistory{Time: history.Time.Add(-d), Delay: history.Delay})
		}
	}
}

func runTick(t *testing.T, g *URLTestGroup) {
	t.Helper()
	if _, err := g.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
}

// least_test: history written by the previous tick run never skips the next tick,
// however little time has passed.
func TestTick_leastTestProbesEveryTick(t *testing.T) {
	onFakeClock(t, testTick_leastTestProbesEveryTick)
}

func testTick_leastTestProbesEveryTick(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 20*time.Millisecond)
	g := newFailoverTestGroup(t, a, b)
	g.policy = nil
	runTick(t, g)
	shiftTime(g, g.interval-time.Second)
	resetDials(a, b)
	runTick(t, g)
	assertDials(t, a, 1)
	assertDials(t, b, 1)
}

// failover: the held node is probed on every tick; the others are not.
func TestTick_failoverHeldProbedEveryTick(t *testing.T) {
	onFakeClock(t, testTick_failoverHeldProbedEveryTick)
}

func testTick_failoverHeldProbedEveryTick(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 60*time.Millisecond)
	g := newFailoverTestGroup(t, a, b)
	runTick(t, g)
	assertSelected(t, g, N.NetworkTCP, a)
	shiftTime(g, g.interval-time.Second)
	resetDials(a, b)
	runTick(t, g)
	assertDials(t, a, 1)
	assertDials(t, b, 0)
}

// The ticker itself, upstream's restart of it after a run included: whatever a
// probe takes, no scheduled probe is skipped in any mode.
func TestTick_noScheduledRunSkipped(t *testing.T) {
	const runs = 10
	for name, test := range map[string]struct {
		setup  func(g *URLTestGroup)
		second bool // the second node is probed on every tick too
	}{
		"fastest": {func(g *URLTestGroup) { g.policy = nil }, true},
		"hold":    {func(g *URLTestGroup) {}, false},
		"failover": {func(g *URLTestGroup) {
			g.policy = &orderedPolicy{g: g, confirm: 30 * time.Millisecond, wait: time.Second, step: time.Second}
		}, false},
		"round_robin": {func(g *URLTestGroup) { g.policy, g.balancer = nil, &balancer{poolSize: 2} }, true},
	} {
		t.Run(name, func(t *testing.T) {
			onFakeClock(t, func(t *testing.T) {
				a := newFailoverNode("a", time.Second)
				b := newFailoverNode("b", 2*time.Second)
				g := newFailoverTestGroup(t, a, b)
				test.setup(g)
				g.pause = pause.ManagerFromContext(pause.WithDefaultManager(context.Background()))
				g.idleTimeout = time.Hour
				g.close = make(chan struct{})
				g.PostStart()
				defer g.Close()
				g.Touch()
				time.Sleep(g.interval / 2) // the first run is over
				resetDials(a, b)
				time.Sleep(runs*(g.interval+3*time.Second) + g.interval/2)
				if got := a.dials.Load(); got < runs {
					t.Errorf("a: %d probes in %d intervals", got, runs)
				}
				if got := b.dials.Load(); test.second && got < runs {
					t.Errorf("b: %d probes in %d intervals", got, runs)
				}
			})
		})
	}
}

// A probe after the previous tick run (manual URLTest) stays fresh for the next tick.
func TestTick_manualRunStaysFresh(t *testing.T) { onFakeClock(t, testTick_manualRunStaysFresh) }

func testTick_manualRunStaysFresh(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 20*time.Millisecond)
	g := newFailoverTestGroup(t, a, b)
	g.policy = nil
	runTick(t, g)
	shiftTime(g, g.interval-time.Second)
	if _, err := g.urlTest(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	resetDials(a, b)
	runTick(t, g)
	assertDials(t, a, 0)
	assertDials(t, b, 0)
}

// Long after the previous tick run the window is capped at interval (upstream).
func TestTick_windowCappedAtInterval(t *testing.T) { onFakeClock(t, testTick_windowCappedAtInterval) }

func testTick_windowCappedAtInterval(t *testing.T) {
	a := newFailoverNode("a", 0)
	g := newFailoverTestGroup(t, a)
	g.policy = nil
	g.lastTickRunEnd.Store(rrClock(time.Now().Add(-3 * g.interval)))
	g.history.StoreURLTestHistory("a", &adapter.URLTestHistory{Time: time.Now().Add(-g.interval / 2), Delay: 10})
	resetDials(a)
	runTick(t, g)
	assertDials(t, a, 0)
}

// A tick less than interval/2 after the previous tick run ended (the tick the
// ticker buffered during a long run) is skipped; manual runs are not.
func TestTick_quietPauseAfterLongRun(t *testing.T) { onFakeClock(t, testTick_quietPauseAfterLongRun) }

func testTick_quietPauseAfterLongRun(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 20*time.Millisecond)
	g := newFailoverTestGroup(t, a, b)
	g.policy = nil
	runTick(t, g)
	resetDials(a, b)
	runTick(t, g)
	assertDials(t, a, 0)
	assertDials(t, b, 0)

	shiftTime(g, g.interval/2-time.Second)
	runTick(t, g)
	assertDials(t, a, 0)

	shiftTime(g, 2*time.Second)
	runTick(t, g)
	assertDials(t, a, 1)
	assertDials(t, b, 1)

	resetDials(a, b)
	if _, err := g.urlTest(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	assertDials(t, a, 1)
}

// The end of a tick run is a monotonic mark (rrClock), not wall-clock UnixNano:
// a wall clock set back does not stretch the pause.
func TestTick_runEndMonotonic(t *testing.T) { onFakeClock(t, testTick_runEndMonotonic) }

func testTick_runEndMonotonic(t *testing.T) {
	a := newFailoverNode("a", 0)
	g := newFailoverTestGroup(t, a)
	g.policy = nil
	before := time.Now()
	runTick(t, g)
	after := time.Now()
	mark := g.lastTickRunEnd.Load()
	if mark < rrClock(before) || mark > rrClock(after) {
		t.Fatalf("mark %d is not an rrClock reading in [%d, %d]", mark, rrClock(before), rrClock(after))
	}
	end := rrTime(mark)
	if !strings.Contains(end.String(), " m=") {
		t.Fatalf("end of the run %v has no monotonic reading", end)
	}
	if !g.tickTooSoon() {
		t.Fatal("a tick right after the run must be skipped")
	}
	g.lastTickRunEnd.Store(rrClock(time.Now().Add(-g.interval)))
	if g.tickTooSoon() {
		t.Fatal("a tick interval after the run must not be skipped")
	}
}

func TestTick_freshWindow(t *testing.T) {
	now := time.Now()
	interval := 3 * time.Minute
	for _, c := range []struct {
		lastEnd time.Time
		want    time.Duration
	}{
		{time.Time{}, interval},
		{now.Add(-interval + 5*time.Second), interval - 5*time.Second},
		{now.Add(-2 * interval), interval},
		{now.Add(time.Second), 0},
	} {
		if got := tickFreshWindow(interval, c.lastEnd, now); got != c.want {
			t.Fatalf("lastEnd %v: want %v, got %v", now.Sub(c.lastEnd), c.want, got)
		}
	}
}

// lx:end SPEC 125
