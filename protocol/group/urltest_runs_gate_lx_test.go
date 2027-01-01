// lx:begin SPEC 019 tests of the gate of the runs: whose result answers a request,
// what ends a run, what a complaint spends, what a parent sends into a nested group

package group

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
)

// --- G1: the scheduled run of a balancer ------------------------------------------

// balancerOver builds a balancer group over members with the given pool; the
// members that are groups are registered in the manager of base.
func balancerOver(t *testing.T, base *URLTestGroup, pool []string, members ...adapter.Outbound) *URLTestGroup {
	t.Helper()
	g := groupOver(t, base, members...)
	g.balancer = &balancer{poolSize: len(pool)}
	g.balancer.setSlots(pool)
	manager := base.outbound.(*fakeManager)
	for _, member := range members {
		manager.byTag[member.Tag()] = member
	}
	return g
}

// G1, I6 — the scheduled run of a balancer sends one request through a urltest
// member: the hold inside keeps its node, its other nodes get no probe.
func TestRuns_G1_balancerScheduledKeepsNestedHold(t *testing.T) {
	onFakeClock(t, testRuns_G1_balancerScheduledKeepsNestedHold)
}

func testRuns_G1_balancerScheduledKeepsNestedHold(t *testing.T) {
	g1 := newFailoverNode("g1", 80*time.Millisecond)
	g2 := newFailoverNode("g2", 0)
	x := newFailoverNode("x", 0)
	base := newFailoverTestGroup(t, g1, g2, x)
	inner := groupOver(t, base, g1, g2)
	inner.policy = &holdPolicy{fastestPolicy{g: inner}}
	storeDelay(inner, "g1", 80, 10*time.Second)
	storeDelay(inner, "g2", 5, 10*time.Second)
	inner.selectedOutboundTCP.Store(g1)
	inner.selectedOutboundUDP.Store(g1)
	parent := balancerOver(t, base, []string{"inner"}, newNestedURLTest(base, "inner", inner), x)

	result, _ := parent.runLx(context.Background(), false)
	if _, live := result["inner"]; !live {
		t.Fatalf("the request through the member must count for the pool: %v", result)
	}
	assertSelected(t, inner, N.NetworkTCP, g1)
	assertDials(t, g1, 1)
	assertDials(t, g2, 0)
}

// newNestedBalancer wraps a balancer group as a urltest member.
func newNestedBalancer(base, inner *URLTestGroup, tag string) *URLTest {
	nested := newNestedURLTest(base, tag, inner)
	nested.balancer = inner.balancer
	nested.rrWire()
	inner.lastSelected.Store(inner.balancer.poolTags()[0])
	return nested
}

// G1, I6 — the same for a balancer inside a balancer: the scheduled run of the
// parent does not lift the quarantine of the member and probes none of its other
// nodes.
func TestRuns_G1_balancerScheduledKeepsNestedQuarantine(t *testing.T) {
	onFakeClock(t, testRuns_G1_balancerScheduledKeepsNestedQuarantine)
}

func testRuns_G1_balancerScheduledKeepsNestedQuarantine(t *testing.T) {
	g1 := newFailoverNode("g1", 0)
	g2 := newFailoverNode("g2", 0)
	x := newFailoverNode("x", 0)
	base := newFailoverTestGroup(t, g1, g2, x)
	inner := balancerOver(t, base, []string{"g1"}, g1, g2)
	storeDelay(inner, "g1", 5, 10*time.Second)
	storeDelay(inner, "g2", 5, 10*time.Second)
	inner.balancer.rrQuarantine("g2")
	parent := balancerOver(t, base, []string{"inner"}, newNestedBalancer(base, inner, "inner"), x)

	parent.runLx(context.Background(), false)
	if !inner.balancer.isQuarantined("g2") {
		t.Fatal("the scheduled run of the parent lifted the quarantine of the nested balancer")
	}
	assertDials(t, g1, 1)
	assertDials(t, g2, 0)
}

// ALGORITHM_BALANCER §5 — a run with no answer erases nothing, the record of the
// leaf of a urltest member included: the request through it is a probe of the run.
func TestRuns_G1_balancerNoAnswerKeepsNestedRecord(t *testing.T) {
	onFakeClock(t, testRuns_G1_balancerNoAnswerKeepsNestedRecord)
}

func testRuns_G1_balancerNoAnswerKeepsNestedRecord(t *testing.T) {
	g1 := newFailoverNode("g1", 0)
	x := newFailoverNode("x", 0)
	base := newFailoverTestGroup(t, g1, x)
	inner := balancerOver(t, base, []string{"g1"}, g1)
	storeDelay(inner, "g1", 5, 10*time.Second)
	storeDelay(inner, "x", 5, 10*time.Second)
	parent := balancerOver(t, base, []string{"inner"}, newNestedBalancer(base, inner, "inner"), x)
	g1.setErr(context.DeadlineExceeded)
	x.setErr(context.DeadlineExceeded)

	parent.runLx(context.Background(), false)
	if g1.dials.Load() == 0 || x.dials.Load() == 0 {
		t.Fatal("precondition: the run probes both members")
	}
	if base.history.LoadURLTestHistory("g1") == nil || base.history.LoadURLTestHistory("x") == nil {
		t.Fatal("a run with no answer erased a record")
	}
}

// --- F4: the confirmation of a member that is a group -------------------------------

// F4, I3 — in a forced run of failover the second answer of a urltest member above
// the current one is a probe, not the ready result of its forced run (R3).
func TestOrdered_F4_forcedConfirmsNestedWithProbe(t *testing.T) {
	onFakeClock(t, testOrdered_F4_forcedConfirmsNestedWithProbe)
}

func testOrdered_F4_forcedConfirmsNestedWithProbe(t *testing.T) {
	withForcedReuse(t, 5*time.Second)
	g1 := newFailoverNode("g1", 0)
	g2 := newFailoverNode("g2", 150*time.Millisecond)
	b := newFailoverNode("b", 0)
	base := newFailoverTestGroup(t, g1, g2, b)
	inner := groupOver(t, base, g1, g2)
	parent := groupOver(t, base, newNestedURLTest(base, "inner", inner), b)
	parent.policy = &orderedPolicy{g: parent, confirm: 30 * time.Millisecond}
	parent.selectedOutboundTCP.Store(b)
	parent.selectedOutboundUDP.Store(b)

	parent.runLx(context.Background(), true)
	if selected := parent.selectedOutboundTCP.Load(); selected.Tag() != "inner" {
		t.Fatalf("the member above answered twice, the group must return to it, got %s", selected.Tag())
	}
	assertDials(t, g1, 2) // its forced run (G2) and the confirming request
	assertDials(t, g2, 1)
}

// --- R5, 050: the end of a run -------------------------------------------------------

// 050 R3 — Close ends a run whatever context it was asked for on: the network
// change of libbox comes on context.Background().
func TestCloseCancelsRunOnForeignContext(t *testing.T) {
	group, node := newHangingGroup(t)
	done := make(chan struct{})
	go func() {
		group.runLx(context.Background(), true)
		close(done)
	}()
	select {
	case <-node.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the run never reached the node")
	}
	if err := group.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the run on a foreign context survived Close")
	}
}

// --- C4: a complaint during a run ----------------------------------------------------

// C4, F9 — a complaint that comes during a run starts nothing and spends nothing:
// the next one after the run starts its probe; the limit counts from that probe.
func TestComplaint_C4_duringRunSpendsNoLimit(t *testing.T) {
	onFakeClock(t, testComplaint_C4_duringRunSpendsNoLimit)
}

func testComplaint_C4_duringRunSpendsNoLimit(t *testing.T) {
	a := newFailoverNode("a", 150*time.Millisecond)
	g := newFailoverTestGroup(t, a)
	g.policy = nil
	run := make(chan struct{})
	go func() {
		g.runLx(context.Background(), true)
		close(run)
	}()
	waitUntil(t, func() bool { return a.dials.Load() == 1 })
	g.complain(context.Background(), a, N.NetworkTCP)
	<-run
	time.Sleep(30 * time.Millisecond)
	assertDials(t, a, 1)

	g.complain(context.Background(), a, N.NetworkTCP)
	waitUntil(t, func() bool { return a.dials.Load() == 2 })
	waitRunsIdle(t, g)
	g.complain(context.Background(), a, N.NetworkTCP)
	time.Sleep(50 * time.Millisecond)
	assertDials(t, a, 2) // F9: at most one probe per G_tcp
}

// --- R1, R3: a run cut short ----------------------------------------------------------

// cutRun starts a forced run over a (answers) and b (silent) whose request ends
// after 120 ms; b answers from then on. The channel closes at the end of the run.
func cutRun(t *testing.T) (*URLTestGroup, *failoverNode, <-chan struct{}) {
	t.Helper()
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	b.silent.Store(int64(10 * time.Second))
	g := newFailoverTestGroup(t, a, b)
	g.policy = nil
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	t.Cleanup(cancel)
	done := make(chan struct{})
	go func() {
		g.runLx(ctx, true)
		close(done)
	}()
	waitUntil(t, func() bool { return b.dials.Load() == 1 })
	b.silent.Store(0)
	return g, b, done
}

// R1 — a forced run cut short by the term of its request is no result for the
// requests that joined it: they get a run of their own.
func TestRuns_R1_cutRunIsNotShared(t *testing.T) {
	withForcedReuse(t, 5*time.Second)
	g, b, _ := cutRun(t)
	result, _ := g.runLx(context.Background(), true)
	if _, ok := result["b"]; !ok {
		t.Fatalf("the request got the result of a run cut short: %v", result)
	}
	assertDials(t, b, 2)
}

// R3 — nor is it a ready result for a request that comes after it.
func TestRuns_R3_cutRunIsNotReused(t *testing.T) {
	withForcedReuse(t, 5*time.Second)
	g, b, done := cutRun(t)
	<-done
	result, _ := g.runLx(context.Background(), true)
	if _, ok := result["b"]; !ok {
		t.Fatalf("the request got the result of a run cut short: %v", result)
	}
	assertDials(t, b, 2)
}

// countingPolicy counts the forced runs that started.
type countingPolicy struct {
	fastestPolicy
	runs atomic.Int32
}

func (p *countingPolicy) forcedRun(ctx context.Context) (map[string]uint16, bool) {
	p.runs.Add(1)
	return p.fastestPolicy.forcedRun(ctx)
}

// R5 — Close releases a request that waits for a run, and a request to a closed
// group starts no run.
func TestRuns_R5_closeStartsNoRun(t *testing.T) {
	group, node := newHangingGroup(t)
	policy := &countingPolicy{fastestPolicy: fastestPolicy{g: group}}
	group.policy = policy
	go group.runLx(context.Background(), true)
	<-node.entered
	done := make(chan struct{})
	go func() {
		group.runLx(context.Background(), true)
		close(done)
	}()
	time.Sleep(30 * time.Millisecond)
	group.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the waiting request survived Close")
	}
	waitRunsIdle(t, group)
	group.runLx(context.Background(), true)
	if runs := policy.runs.Load(); runs != 1 {
		t.Fatalf("a closed group started a run: %d runs", runs)
	}
}

// --- N1: network change signals ---------------------------------------------------------

func withPauseManager(groups ...*URLTestGroup) {
	manager := service.FromContext[pause.Manager](pause.WithDefaultManager(context.Background()))
	for _, g := range groups {
		g.pause = manager
		g.started.Store(true) // upstream skips a network change before the group has started
	}
}

// N1, R1 — signals that come while the run of an earlier signal is in flight get
// one more run after it: its first answers belong to the previous network.
//
// On the real clock: the signals that come during a run wait on a mutex, which holds
// the fake one.
func TestRuns_N1_signalDuringRunRepeatsOnce(t *testing.T) {
	withForcedReuse(t, 5*time.Second)
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 200*time.Millisecond)
	g := newFailoverTestGroup(t, a, b)
	g.policy = nil
	withPauseManager(g)
	s, _ := penaltyURLTest(g)
	s.InterfaceUpdated(context.Background())
	waitUntil(t, func() bool { return g.history.LoadURLTestHistory("a") != nil && b.dials.Load() == 1 })
	for range 3 {
		s.InterfaceUpdated(context.Background())
	}
	waitUntil(t, func() bool { return b.dials.Load() == 2 })
	time.Sleep(400 * time.Millisecond)
	waitRunsIdle(t, g)
	assertDials(t, a, 2)
	assertDials(t, b, 2)
}

// N1 — two signals at once may reach the group out of order: the greater count
// stays, or a run started before the later signal would answer it.
func TestRuns_N1_signalsOutOfOrder(t *testing.T) {
	var gate runGate
	gate.noteSignals(2)
	gate.noteSignals(1)
	if gate.signals != 2 {
		t.Fatalf("the group forgot a signal: %d", gate.signals)
	}
}

// N1, R3 — a signal that comes right after the run of the previous one does not
// take its result: that run went in the previous network.
func TestRuns_N1_signalAfterRunRunsAgain(t *testing.T) {
	onFakeClock(t, testRuns_N1_signalAfterRunRunsAgain)
}

func testRuns_N1_signalAfterRunRunsAgain(t *testing.T) {
	withForcedReuse(t, 5*time.Second)
	a := newFailoverNode("a", 0)
	g := newFailoverTestGroup(t, a)
	g.policy = nil
	withPauseManager(g)
	s, _ := penaltyURLTest(g)
	s.InterfaceUpdated(context.Background())
	waitUntil(t, func() bool { return a.dials.Load() == 1 })
	waitRunsIdle(t, g)
	s.InterfaceUpdated(context.Background())
	waitUntil(t, func() bool { return a.dials.Load() == 2 })
	waitRunsIdle(t, g)
	g.runLx(context.Background(), true) // R3 holds for a request with no new signal
	assertDials(t, a, 2)
}

// N1, R1, R3 — one signal reaches a parent and its nested group one after the
// other: the cascade of the parent and the signal of the group converge into one
// run, whether the signal finds it in flight or finished (scenario 17).
func TestRuns_N1_oneSignalConverges(t *testing.T) { onFakeClock(t, testRuns_N1_oneSignalConverges) }

func testRuns_N1_oneSignalConverges(t *testing.T) {
	withForcedReuse(t, 5*time.Second)
	for _, finished := range []bool{false, true} {
		g1 := newFailoverNode("g1", 150*time.Millisecond)
		base := newFailoverTestGroup(t, g1)
		inner := groupOver(t, base, g1)
		nested := newNestedURLTest(base, "inner", inner)
		parent := groupOver(t, base, nested)
		withPauseManager(inner, parent)
		outer := newNestedURLTest(base, "outer", parent)
		for signal := int32(1); signal <= 2; signal++ {
			outer.InterfaceUpdated(context.Background())
			waitUntil(t, func() bool { return g1.dials.Load() == signal })
			if finished {
				waitRunsIdle(t, parent)
			}
			nested.InterfaceUpdated(context.Background())
			time.Sleep(300 * time.Millisecond)
			waitRunsIdle(t, inner)
			assertDials(t, g1, signal)
		}
	}
}

// --- the write of a slot and the start of a run ---------------------------------------

// A run that starts while the self-heal writes a slot waits for the write: it does
// not end empty.
func TestRuns_startDuringSlotWrite(t *testing.T) {
	f := newHealFixture(t, []string{"a", "b"}, []string{"a", "b"}, 0)
	writing, release := make(chan struct{}), make(chan struct{})
	written := make(chan struct{})
	go func() {
		f.s.rrWriteSlot(f.g.ctx, func() bool {
			close(writing)
			<-release
			return true
		})
		close(written)
	}()
	<-writing
	time.AfterFunc(50*time.Millisecond, func() { close(release) })
	result, _ := f.g.runLx(context.Background(), true)
	<-written
	if len(result) != 2 {
		t.Fatalf("the run ended empty: %v", result)
	}
}

// lx:end SPEC 019
