// lx:begin SPEC 019 tests of the rechecks of a member that was not ready (ALGORITHM §4.7)

package group

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// tunnelNode is a node that refuses a dial at once while its tunnel is not up and
// reports that state, as the tunnel endpoints do (adapter.EndpointNotReadyReporter).
type tunnelNode struct {
	*failoverNode
	notReady atomic.Bool
	detour   []string
}

func newTunnelNode(tag string, latency time.Duration) *tunnelNode {
	node := &tunnelNode{failoverNode: newFailoverNode(tag, latency)}
	node.notReady.Store(true)
	return node
}

func (n *tunnelNode) EndpointNotReady() bool { return n.notReady.Load() }

func (n *tunnelNode) Dependencies() []string { return n.detour }

func (n *tunnelNode) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if n.notReady.Load() {
		n.dials.Add(1)
		return nil, E.New("endpoint is not ready yet")
	}
	return n.failoverNode.DialContext(ctx, network, destination)
}

// behindNode is an outbound that dials through another node (detour) and has no
// state of its own.
type behindNode struct {
	*failoverNode
	via *tunnelNode
}

func (n *behindNode) Dependencies() []string { return []string{n.via.tag} }

func (n *behindNode) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if n.via.notReady.Load() {
		n.dials.Add(1)
		return nil, E.New("endpoint is not ready yet")
	}
	return n.failoverNode.DialContext(ctx, network, destination)
}

// baseOf is the failoverNode inside a node of these tests.
func baseOf(node adapter.Outbound) *failoverNode {
	switch typed := node.(type) {
	case *tunnelNode:
		return typed.failoverNode
	case *behindNode:
		return typed.failoverNode
	case *failoverNode:
		return typed
	}
	return nil
}

// newRecheckGroup is a fastest group over nodes. The rechecks take their real
// steps, so the group belongs on the fake clock (onFakeClock). extra are nodes the manager knows that are not
// members.
func newRecheckGroup(t *testing.T, nodes []adapter.Outbound, extra ...adapter.Outbound) *URLTestGroup {
	t.Helper()
	bases := make([]*failoverNode, 0, len(nodes)+len(extra))
	for _, node := range append(append([]adapter.Outbound{}, nodes...), extra...) {
		bases = append(bases, baseOf(node))
	}
	g := newFailoverTestGroup(t, bases...)
	manager := g.outbound.(*fakeManager)
	g.outbounds = nodes
	for _, node := range append(append([]adapter.Outbound{}, nodes...), extra...) {
		manager.byTag[node.Tag()] = node
	}
	ctx, cancel := context.WithCancel(context.Background())
	g.ctx = ctx
	g.policy = &fastestPolicy{g: g}
	t.Cleanup(func() {
		cancel()
		waitUntil(t, func() bool {
			g.rechecks.access.Lock()
			defer g.rechecks.access.Unlock()
			return !g.rechecks.working
		})
	})
	return g
}

func scheduled(t *testing.T, g *URLTestGroup) {
	t.Helper()
	if _, err := g.runLx(context.Background(), false); err != nil {
		t.Fatal(err)
	}
}

func selectedTag(g *URLTestGroup) string {
	if selected := g.selectedOutboundTCP.Load(); selected != nil {
		return selected.Tag()
	}
	return ""
}

// K1, K2, K5 — scenario 39: the tunnel node is not ready at the first run, the
// group selects the other member and ends its run at once; the recheck finds the
// node up and the selection moves to it by the tolerance. The other member is
// not probed again.
func TestRecheck_K2_fastestMovesToMemberThatCameUp(t *testing.T) {
	onFakeClock(t, testRecheck_K2_fastestMovesToMemberThatCameUp)
}

func testRecheck_K2_fastestMovesToMemberThatCameUp(t *testing.T) {
	w := newTunnelNode("w", 0)
	b := newFailoverNode("b", 120*time.Millisecond)
	g := newRecheckGroup(t, []adapter.Outbound{w, b})

	started := time.Now()
	scheduled(t, g)
	if waited := time.Since(started); waited > time.Second {
		t.Fatalf("the run must not wait for the member that is not ready, took %s", waited)
	}
	assertSelected(t, g, N.NetworkTCP, b)
	if g.rechecks.count() != 1 {
		t.Fatalf("the member that was not ready must have a series, got %d", g.rechecks.count())
	}
	probesOfB := b.dials.Load()

	w.notReady.Store(false)
	waitUntil(t, func() bool { return selectedTag(g) == "w" })
	assertSelected(t, g, N.NetworkUDP, w.failoverNode)
	waitUntil(t, func() bool { return g.rechecks.count() == 0 })
	time.Sleep(recheckSteps[2])
	if got := b.dials.Load(); got != probesOfB {
		t.Fatalf("a recheck probes its member only: b got %d more probe(s)", got-probesOfB)
	}
	if got := w.dials.Load(); got != 2 {
		t.Fatalf("the first recheck that answered ends the series: w was dialed %d times, want 2", got)
	}
}

// K4 — scenario 41: a tunnel that never comes up is rechecked three times and
// then waits for the next run.
func TestRecheck_K4_threeRechecksThenTheNextRun(t *testing.T) {
	onFakeClock(t, testRecheck_K4_threeRechecksThenTheNextRun)
}

func testRecheck_K4_threeRechecksThenTheNextRun(t *testing.T) {
	w := newTunnelNode("w", 0)
	b := newFailoverNode("b", 0)
	g := newRecheckGroup(t, []adapter.Outbound{w, b})

	scheduled(t, g)
	waitUntil(t, func() bool { return g.rechecks.count() == 0 })
	time.Sleep(recheckSteps[0])
	if got := w.dials.Load(); got != 4 {
		t.Fatalf("one probe of the run and three rechecks, got %d dials", got)
	}
	assertSelected(t, g, N.NetworkTCP, b)
}

// K4 — a recheck that fails with the tunnel up is an ordinary death: the series
// ends.
func TestRecheck_K4_ordinaryDeathEndsTheSeries(t *testing.T) {
	onFakeClock(t, testRecheck_K4_ordinaryDeathEndsTheSeries)
}

func testRecheck_K4_ordinaryDeathEndsTheSeries(t *testing.T) {
	w := newTunnelNode("w", 0)
	b := newFailoverNode("b", 0)
	g := newRecheckGroup(t, []adapter.Outbound{w, b})

	scheduled(t, g)
	w.setErr(E.New("connection refused"))
	w.notReady.Store(false)
	waitUntil(t, func() bool { return g.rechecks.count() == 0 })
	time.Sleep(recheckSteps[2])
	if got := w.dials.Load(); got != 2 {
		t.Fatalf("the series must end at the first ordinary failure, got %d dials", got)
	}
}

// K1 — a refusal of a node that reports no such state, and silence until the
// deadline of a node that does, start no series.
func TestRecheck_K1_onlyRefusalOfTunnelNotUp(t *testing.T) {
	onFakeClock(t, testRecheck_K1_onlyRefusalOfTunnelNotUp)
}

func testRecheck_K1_onlyRefusalOfTunnelNotUp(t *testing.T) {
	dead := newFailoverNode("dead", 0)
	dead.setErr(E.New("connection refused"))
	silent := newTunnelNode("silent", 0)
	silent.notReady.Store(false)
	silent.silent.Store(int64(20 * time.Millisecond))
	b := newFailoverNode("b", 0)
	g := newRecheckGroup(t, []adapter.Outbound{dead, silent, b})

	scheduled(t, g)
	silent.notReady.Store(true) // the state is read after the failure: a timeout is still not K1
	if g.notReadyLx("silent", context.DeadlineExceeded) {
		t.Fatal("silence until the deadline is not a refusal")
	}
	if g.rechecks.count() != 0 {
		t.Fatalf("no member was not ready, got %d series", g.rechecks.count())
	}
}

// K1 — scenario 47: an outbound that dials through a tunnel node that is not ready
// gets the series.
func TestRecheck_K1_memberBehindTunnelNode(t *testing.T) {
	onFakeClock(t, testRecheck_K1_memberBehindTunnelNode)
}

func testRecheck_K1_memberBehindTunnelNode(t *testing.T) {
	w := newTunnelNode("w", 0)
	m := &behindNode{failoverNode: newFailoverNode("m", 0), via: w}
	b := newFailoverNode("b", 120*time.Millisecond)
	g := newRecheckGroup(t, []adapter.Outbound{m, b}, w)

	scheduled(t, g)
	assertSelected(t, g, N.NetworkTCP, b)
	w.notReady.Store(false)
	waitUntil(t, func() bool { return selectedTag(g) == "m" })
}

// K5, I16 — scenario 48: a recheck compares its member with the selection only;
// a third member with a better record is not selected by it.
func TestRecheck_K5_noThirdMemberSelected(t *testing.T) {
	onFakeClock(t, testRecheck_K5_noThirdMemberSelected)
}

func testRecheck_K5_noThirdMemberSelected(t *testing.T) {
	w := newTunnelNode("w", 120*time.Millisecond)
	b := newFailoverNode("b", 120*time.Millisecond)
	c := newFailoverNode("c", 200*time.Millisecond)
	g := newRecheckGroup(t, []adapter.Outbound{w, b, c})

	scheduled(t, g)
	assertSelected(t, g, N.NetworkTCP, b)
	// Another group measured c as much faster meanwhile.
	g.history.StoreURLTestHistory("c", &adapter.URLTestHistory{Time: time.Now(), Delay: 1})
	w.notReady.Store(false)
	waitUntil(t, func() bool { return g.rechecks.count() == 0 })
	if g.history.LoadURLTestHistory("w") == nil {
		t.Fatal("the recheck must write the record of the member")
	}
	assertSelected(t, g, N.NetworkTCP, b)
}

// K5 — scenario 40: every member was not ready; one recheck probes them all, and
// the selection, which has no record, moves by S2.
func TestRecheck_K5_allMembersWereNotReady(t *testing.T) {
	onFakeClock(t, testRecheck_K5_allMembersWereNotReady)
}

func testRecheck_K5_allMembersWereNotReady(t *testing.T) {
	w1 := newTunnelNode("w1", 150*time.Millisecond)
	w2 := newTunnelNode("w2", 0)
	g := newRecheckGroup(t, []adapter.Outbound{w1, w2})

	scheduled(t, g)
	assertSelected(t, g, N.NetworkTCP, w1.failoverNode)
	if g.rechecks.count() != 2 {
		t.Fatalf("both members must have a series, got %d", g.rechecks.count())
	}
	w1.notReady.Store(false)
	w2.notReady.Store(false)
	waitUntil(t, func() bool { return selectedTag(g) == "w2" })
}

// K5, L16 — scenario 44: the hold keeps the member it holds; the recheck only
// writes the record.
func TestRecheck_K5_holdKeepsItsMember(t *testing.T) {
	onFakeClock(t, testRecheck_K5_holdKeepsItsMember)
}

func testRecheck_K5_holdKeepsItsMember(t *testing.T) {
	w := newTunnelNode("w", 0)
	b := newFailoverNode("b", 120*time.Millisecond)
	g := newRecheckGroup(t, []adapter.Outbound{w, b})
	g.policy = &holdPolicy{fastestPolicy{g: g}}

	scheduled(t, g)
	assertSelected(t, g, N.NetworkTCP, b)
	w.notReady.Store(false)
	waitUntil(t, func() bool { return g.history.LoadURLTestHistory("w") != nil })
	waitUntil(t, func() bool { return g.rechecks.count() == 0 })
	assertSelected(t, g, N.NetworkTCP, b)
}

// K5 — scenario 42: failover leaves the first member that is not ready by its
// ladder, and the recheck is a run of the mode: the return upwards by two answers.
func TestRecheck_K5_failoverReturnsUpwards(t *testing.T) {
	onFakeClock(t, testRecheck_K5_failoverReturnsUpwards)
}

func testRecheck_K5_failoverReturnsUpwards(t *testing.T) {
	w := newTunnelNode("w", 0)
	b := newFailoverNode("b", 0)
	g := newRecheckGroup(t, []adapter.Outbound{w, b})
	g.policy = &orderedPolicy{g: g, confirm: 30 * time.Millisecond, wait: 300 * time.Millisecond, step: 100 * time.Millisecond}

	scheduled(t, g)
	assertOrdered(t, g, b)
	w.notReady.Store(false)
	waitUntil(t, func() bool { return selectedTag(g) == "w" })
	assertOrdered(t, g, w.failoverNode)
	if got := w.dials.Load(); got != 3 {
		t.Fatalf("the refused probe, the probe of the recheck run and its confirmation: want 3 dials of w, got %d", got)
	}
}

// K5, A5 — scenario 43: a member below a selected one that is alive gets no
// recheck.
func TestRecheck_K5_failoverSkipsMemberBelowLiveSelection(t *testing.T) {
	onFakeClock(t, testRecheck_K5_failoverSkipsMemberBelowLiveSelection)
}

func testRecheck_K5_failoverSkipsMemberBelowLiveSelection(t *testing.T) {
	a := newFailoverNode("a", 0)
	w := newTunnelNode("w", 0)
	g := newRecheckGroup(t, []adapter.Outbound{a, w})
	policy := &orderedPolicy{g: g, confirm: 30 * time.Millisecond, wait: 300 * time.Millisecond, step: 100 * time.Millisecond}
	g.policy = policy

	scheduled(t, g)
	assertOrdered(t, g, a)
	if !policy.recheckSkip(w) || policy.recheckSkip(a) {
		t.Fatal("only the member below the live selection is skipped")
	}
	// The ladder found w not ready, then the selected member answered.
	g.recheckFailed(g.ctx, "w", "w", E.New("endpoint is not ready yet"))
	if g.rechecks.count() != 1 {
		t.Fatal("the refused probe starts the series")
	}
	waitUntil(t, func() bool { return g.rechecks.count() == 0 })
	if got := w.dials.Load(); got != 0 {
		t.Fatalf("a member below a live selection must get no probe, got %d", got)
	}
}

// K5 — the balancer: the recheck writes the record; the member takes the slot of
// a dead node and leaves a live slot alone.
func TestRecheck_K5_balancerFillsDeadSlotOnly(t *testing.T) {
	onFakeClock(t, testRecheck_K5_balancerFillsDeadSlotOnly)
}

func testRecheck_K5_balancerFillsDeadSlotOnly(t *testing.T) {
	w := newTunnelNode("w", 0)
	b := newFailoverNode("b", 0)
	g := newRecheckGroup(t, []adapter.Outbound{w, b})
	g.balancer = &balancer{poolSize: 1}
	policy := &balancerPolicy{g: g}
	g.policy = policy
	w.notReady.Store(false)

	g.history.StoreURLTestHistory("b", &adapter.URLTestHistory{Time: time.Now(), Delay: 10})
	g.balancer.setSlots([]string{"b"})
	policy.recheckRun(withRecheckRunLx(g.ctx), []adapter.Outbound{w})
	if g.history.LoadURLTestHistory("w") == nil {
		t.Fatal("the recheck must write the record of the member")
	}
	if tags := g.balancer.poolTags(); len(tags) != 1 || tags[0] != "b" {
		t.Fatalf("a live slot stays as it is, got %v", tags)
	}

	g.history.DeleteURLTestHistory("b")
	g.history.DeleteURLTestHistory("w")
	policy.recheckRun(withRecheckRunLx(g.ctx), []adapter.Outbound{w})
	if tags := g.balancer.poolTags(); len(tags) != 1 || tags[0] != "w" {
		t.Fatalf("the member must take the slot of the dead node, got %v", tags)
	}

	// A recheck that fails erases nothing.
	w.setErr(E.New("connection refused"))
	policy.recheckRun(withRecheckRunLx(g.ctx), []adapter.Outbound{w})
	if g.history.LoadURLTestHistory("w") == nil {
		t.Fatal("a failed recheck of the balancer must erase nothing")
	}
}

// K2 — a recheck starts no series, and a member has one series.
func TestRecheck_K2_oneSeriesAndNoneFromARecheck(t *testing.T) {
	onFakeClock(t, testRecheck_K2_oneSeriesAndNoneFromARecheck)
}

func testRecheck_K2_oneSeriesAndNoneFromARecheck(t *testing.T) {
	w := newTunnelNode("w", 0)
	g := newRecheckGroup(t, []adapter.Outbound{w})
	refused := E.New("endpoint is not ready yet")

	g.recheckFailed(withRecheckRunLx(g.ctx), "w", "w", refused)
	if g.rechecks.count() != 0 {
		t.Fatal("a probe of a recheck must start no series")
	}
	g.recheckFailed(g.ctx, "w", "w", refused)
	g.rechecks.access.Lock()
	first := g.rechecks.series["w"]
	g.rechecks.access.Unlock()
	g.recheckFailed(g.ctx, "w", "w", refused)
	g.rechecks.access.Lock()
	second := g.rechecks.series["w"]
	g.rechecks.access.Unlock()
	if first == nil || first != second {
		t.Fatal("a member that is not ready again keeps its series")
	}
}

// K6 — a network change signal ends every series.
func TestRecheck_K6_networkChangeEndsTheSeries(t *testing.T) {
	onFakeClock(t, testRecheck_K6_networkChangeEndsTheSeries)
}

func testRecheck_K6_networkChangeEndsTheSeries(t *testing.T) {
	w := newTunnelNode("w", 0)
	b := newFailoverNode("b", 0)
	g := newRecheckGroup(t, []adapter.Outbound{w, b})

	// The run of a parent reached the group before the signal did: the series it
	// started answers that signal and stays.
	g.recheckFailed(withRunSignalsLx(g.ctx, 1), "w", "w", E.New("endpoint is not ready yet"))
	g.rechecks.clear(1)
	if g.rechecks.count() != 1 {
		t.Fatal("a series of the run that answers the signal must stay")
	}
	g.rechecks.clear(2)
	if g.rechecks.count() != 0 {
		t.Fatal("a signal ends the series started before it")
	}

	scheduled(t, g)
	(&URLTest{group: g}).networkChangedLx()
	time.Sleep(recheckSteps[2] + recheckSteps[0])
	if got := w.dials.Load(); got != 1 {
		t.Fatalf("no recheck after the series ended, got %d dials", got)
	}
}

// K3 — a recheck that falls due during a run waits for its end, the overdue
// rechecks are one recheck; a tick that comes during a recheck waits for it
// instead of being skipped.
func TestRecheck_K3_waitsForTheRunAndHoldsTheTick(t *testing.T) {
	onFakeClock(t, testRecheck_K3_waitsForTheRunAndHoldsTheTick)
}

func testRecheck_K3_waitsForTheRunAndHoldsTheTick(t *testing.T) {
	w := newTunnelNode("w", 0)
	b := newFailoverNode("b", 0)
	g := newRecheckGroup(t, []adapter.Outbound{w, b})
	refused := E.New("endpoint is not ready yet")

	// A run in flight for longer than the first two steps.
	release := make(chan struct{})
	held := make(chan struct{})
	go g.runGated(nil, func() {
		close(held)
		<-release
	})
	<-held
	g.recheckFailed(g.ctx, "w", "w", refused)
	time.Sleep(recheckSteps[1] + 40*time.Millisecond)
	if got := w.dials.Load(); got != 0 {
		t.Fatalf("a recheck must wait for the run in flight, got %d dials", got)
	}
	close(release)
	waitUntil(t, func() bool { return w.dials.Load() == 1 })
	waitUntil(t, func() bool { return g.rechecks.count() == 0 })
	time.Sleep(recheckSteps[0])
	if got := w.dials.Load(); got != 2 {
		t.Fatalf("two overdue rechecks are one, then the third: want 2 dials, got %d", got)
	}

	// A tick during a recheck waits and runs.
	ageHistory(g)
	release = make(chan struct{})
	held = make(chan struct{})
	go g.runRecheck(func() {
		close(held)
		<-release
	})
	<-held
	ticked := make(chan struct{})
	go func() {
		g.runLx(context.Background(), false)
		close(ticked)
	}()
	select {
	case <-ticked:
		t.Fatal("a tick during a recheck must wait for its end")
	case <-time.After(60 * time.Millisecond):
	}
	probes := b.dials.Load()
	close(release)
	<-ticked
	if b.dials.Load() == probes {
		t.Fatal("the tick that waited must run")
	}
}

// A4 — the batch of a run erases, when it ends, the record of a member whose
// probe failed in it, but not a record made after that probe failed: another
// group measured the node meanwhile.
func TestBatch_A4_keepsRecordNewerThanItsFailure(t *testing.T) {
	onFakeClock(t, testBatch_A4_keepsRecordNewerThanItsFailure)
}

func testBatch_A4_keepsRecordNewerThanItsFailure(t *testing.T) {
	dead := newFailoverNode("dead", 0)
	dead.setErr(E.New("connection refused"))
	stale := newFailoverNode("stale", 0)
	stale.setErr(E.New("connection refused"))
	slow := newFailoverNode("slow", 200*time.Millisecond)
	g := newRecheckGroup(t, []adapter.Outbound{dead, stale, slow})
	g.history.StoreURLTestHistory("stale", &adapter.URLTestHistory{Time: time.Now().Add(-time.Hour), Delay: 10})

	done := make(chan struct{})
	go func() {
		g.probeNow(g.ctx, dead, stale, slow)
		close(done)
	}()
	waitUntil(t, func() bool { return dead.dials.Load() == 1 && stale.dials.Load() == 1 })
	time.Sleep(20 * time.Millisecond)
	g.history.StoreURLTestHistory("dead", &adapter.URLTestHistory{Time: time.Now(), Delay: 30})
	<-done
	if g.history.LoadURLTestHistory("dead") == nil {
		t.Fatal("a record made after the probe failed must stay")
	}
	if g.history.LoadURLTestHistory("stale") != nil {
		t.Fatal("a record older than the failed probe must be erased")
	}
}

// lx:end SPEC 019
