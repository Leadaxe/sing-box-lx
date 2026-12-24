// lx:begin SPEC 168 the run over every member of fastest and the hold: tests (S1, S9, S10, H3, H5)

package group

import (
	"context"
	"fmt"
	"net"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/interrupt"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/route"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

// urgentNode is a member whose probe takes latency, or keeps silent for silent and
// then fails, or is refused at once (dead). start records the order in which the
// probes of a run start.
type urgentNode struct {
	adapter.Outbound
	tag      string
	latency  time.Duration
	silent   atomic.Int64 // ns
	dead     atomic.Bool
	dials    atomic.Int32
	order    *atomic.Int32
	firstSeq atomic.Int32 // the place of its first probe in the run; 0 — not probed
}

func (n *urgentNode) Type() string           { return C.TypeVLESS }
func (n *urgentNode) Tag() string            { return n.tag }
func (n *urgentNode) Network() []string      { return []string{N.NetworkTCP, N.NetworkUDP} }
func (n *urgentNode) Dependencies() []string { return nil }

func (n *urgentNode) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	n.dials.Add(1)
	if n.order != nil {
		n.firstSeq.CompareAndSwap(0, n.order.Add(1))
	}
	if n.dead.Load() {
		return nil, syscall.ECONNREFUSED
	}
	if silent := n.silent.Load(); silent > 0 {
		select {
		case <-time.After(time.Duration(silent)):
		case <-ctx.Done():
		}
		return nil, context.DeadlineExceeded
	}
	if n.latency > 0 {
		select {
		case <-time.After(n.latency):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return fakeProbeConn(), nil
}

// newUrgentGroup is a fastest group of count members whose probes take latency
// each; tune changes a member before the group is built.
func newUrgentGroup(t *testing.T, count int, latency time.Duration, tune func(index int, node *urgentNode)) (*URLTestGroup, []*urgentNode, *trackConn) {
	t.Helper()
	order := new(atomic.Int32)
	nodes := make([]*urgentNode, count)
	byTag := make(map[string]adapter.Outbound, count)
	outbounds := make([]adapter.Outbound, count)
	for i := range nodes {
		node := &urgentNode{tag: fmt.Sprintf("m%d", i), latency: latency, order: order}
		if tune != nil {
			tune(i, node)
		}
		nodes[i] = node
		byTag[node.tag] = node
		outbounds[i] = node
	}
	g := &URLTestGroup{
		ctx:            context.Background(),
		outbound:       &fakeManager{byTag: byTag},
		logger:         logger.NOP(),
		outbounds:      outbounds,
		link:           probeTestLink,
		interval:       time.Minute,
		tolerance:      50,
		history:        urltest.NewHistoryStorage(),
		interruptGroup: interrupt.NewGroup(),
	}
	g.policy = &fastestPolicy{g: g}
	connection := &trackConn{}
	g.interruptGroup.NewConn(connection, false)
	return g, nodes, connection
}

// runAsync starts fn and returns the channel closed at its end.
func runAsync(fn func()) chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	return done
}

func ended(done chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

// waitSelection waits until the TCP selection leaves from and returns it; it fails
// when the run ended first.
func waitSelection(t *testing.T, g *URLTestGroup, from adapter.Outbound, done chan struct{}) adapter.Outbound {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if selected := g.selectedOutboundTCP.Load(); selected != nil && selected != from {
			return selected
		}
		if ended(done) {
			t.Fatal("the run ended before the selection moved")
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("the selection did not move")
	return nil
}

// closedSoon waits a little for the Interrupt that follows a change of the
// selection: the move stores the selection first and interrupts after it, so a new
// connection of the application already goes through the new member.
func closedSoon(connection *trackConn) bool {
	deadline := time.Now().Add(time.Second)
	for !connection.closed.Load() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
	return true
}

func storeDelay(g *URLTestGroup, tag string, delay uint16, age time.Duration) {
	g.history.StoreURLTestHistory(tag, &adapter.URLTestHistory{Time: time.Now().Add(-age), Delay: delay})
}

// S1, S9, S10, scenario 25: a large group whose selected member in the middle of
// the list is dead and silent. It is probed first; its history goes at once when
// its probe fails, the selection moves to the fastest member that answered by then
// with Interrupt, long before the end of the run; the answers gathered so far are
// in the storage at once; at the end S2 takes the fastest member by the tolerance.
func TestUrgent_S1_S9_S10_deadSelectedInTheMiddle(t *testing.T) {
	onFakeClock(t, testUrgent_S1_S9_S10_deadSelectedInTheMiddle)
}

func testUrgent_S1_S9_S10_deadSelectedInTheMiddle(t *testing.T) {
	const count, middle, fastest = 300, 150, 260
	g, nodes, connection := newUrgentGroup(t, count, 100*time.Millisecond, func(index int, node *urgentNode) {
		if index == fastest {
			node.latency = 5 * time.Millisecond
		}
	})
	selected := nodes[middle]
	selected.silent.Store(int64(500 * time.Millisecond))
	storeDelay(g, selected.tag, 80, 2*time.Minute)
	g.selectedOutboundTCP.Store(selected)
	g.selectedOutboundUDP.Store(selected)

	start := time.Now()
	done := runAsync(func() { _, _ = g.urlTest(context.Background(), false) })
	moved := waitSelection(t, g, selected, done)
	movedAfter := time.Since(start)
	if ended(done) {
		t.Fatal("the urgent move comes before the end of the run")
	}
	if g.history.LoadURLTestHistory(selected.tag) != nil {
		t.Fatal("the history of the silent selected member is erased at once (S10)")
	}
	if g.memberRecord(moved) == nil {
		t.Fatal("the answers are written at once after the urgent state (S10)")
	}
	if !closedSoon(connection) {
		t.Fatal("the urgent move interrupts the connections (S9)")
	}
	if g.selectedOutboundUDP.Load() != moved {
		t.Fatal("UDP moves urgently too")
	}
	<-done
	runTime := time.Since(start)
	// S1: the selected member takes a place of the batch before the rest of the
	// list; the probes of the first places start at once, so its dial is among the
	// first urlTestProbeSlots, not first of them (in list order it would be ~151).
	if place := selected.firstSeq.Load(); place < 1 || place > urlTestProbeSlots {
		t.Fatalf("the selected member is probed first (S1), its place: %d", place)
	}
	if movedAfter*3 > runTime {
		t.Fatalf("the urgent move (%v) is long before the end of the run (%v)", movedAfter, runTime)
	}
	if got := g.selectedOutboundTCP.Load(); got != adapter.Outbound(nodes[fastest]) {
		t.Fatalf("the final choice is the fastest member by S2, got %s", got.Tag())
	}
}

// S9, scenario 24: the cold start of a large group with the first member dead and
// silent: the selection goes to the first member that answers long before the end
// of the run, with Interrupt although there was no selection before.
func TestUrgent_S9_coldStart(t *testing.T) { onFakeClock(t, testUrgent_S9_coldStart) }

func testUrgent_S9_coldStart(t *testing.T) {
	g, nodes, connection := newUrgentGroup(t, 200, 100*time.Millisecond, nil)
	nodes[0].silent.Store(int64(3 * time.Second))
	start := time.Now()
	done := runAsync(func() { _, _ = g.urlTest(context.Background(), false) })
	moved := waitSelection(t, g, nil, done)
	movedAfter := time.Since(start)
	if moved == adapter.Outbound(nodes[0]) {
		t.Fatal("the silent first member is never the urgent pick")
	}
	if !closedSoon(connection) {
		t.Fatal("the urgent move on the cold start interrupts the connections too")
	}
	<-done
	if movedAfter*4 > time.Since(start) {
		t.Fatalf("the first answer moves the selection (%v) long before the end of the run (%v)", movedAfter, time.Since(start))
	}
}

// S9, scenario 26: the selected member keeps silent while others answer; when its
// probe fails the selection goes to the fastest of those that answered.
func TestUrgent_S9_fastestOfAnswered(t *testing.T) { onFakeClock(t, testUrgent_S9_fastestOfAnswered) }

func testUrgent_S9_fastestOfAnswered(t *testing.T) {
	g, nodes, _ := newUrgentGroup(t, 4, 0, func(index int, node *urgentNode) {
		switch index {
		case 1:
			node.latency = 200 * time.Millisecond
		case 2:
			node.latency = 90 * time.Millisecond
		case 3:
			node.latency = 300 * time.Millisecond
		}
	})
	nodes[0].silent.Store(int64(700 * time.Millisecond))
	storeDelay(g, "m0", 50, 2*time.Minute)
	g.selectedOutboundTCP.Store(nodes[0])
	done := runAsync(func() { _, _ = g.urlTest(context.Background(), false) })
	moved := waitSelection(t, g, nodes[0], done)
	if moved != adapter.Outbound(nodes[2]) {
		t.Fatalf("the fastest of the answered (m2), got %s", moved.Tag())
	}
	<-done
}

// I11, S10: while the selected member answers, the selection does not move by
// speed before the end of the run, and the answers are written in one batch at
// its end.
func TestUrgent_I11_S10_aliveSelectionWaitsForTheEnd(t *testing.T) {
	onFakeClock(t, testUrgent_I11_S10_aliveSelectionWaitsForTheEnd)
}

func testUrgent_I11_S10_aliveSelectionWaitsForTheEnd(t *testing.T) {
	// Every probe starts at once: the order of the probes is not fixed.
	g, nodes, connection := newUrgentGroup(t, urlTestProbeSlots, 100*time.Millisecond, func(index int, node *urgentNode) {
		if index == 5 {
			node.latency = 5 * time.Millisecond
		}
	})
	storeDelay(g, "m0", 100, 2*time.Minute)
	g.selectedOutboundTCP.Store(nodes[0])
	g.selectedOutboundUDP.Store(nodes[0]) // no UDP selection would be urgent (the cold start of UDP)
	done := runAsync(func() { _, _ = g.urlTest(context.Background(), false) })
	waitUntil(t, func() bool {
		g.urgent.access.Lock()
		defer g.urgent.access.Unlock()
		_, answered := g.urgent.answered["m5"]
		return answered || ended(done)
	})
	if ended(done) {
		t.Fatal("the answer of m5 comes before the end of the run")
	}
	if g.selectedOutboundTCP.Load() != adapter.Outbound(nodes[0]) {
		t.Fatal("no move by speed before the end of the run (I11)")
	}
	if g.history.LoadURLTestHistory("m5") != nil || g.history.LoadURLTestHistory("m1") != nil {
		t.Fatal("without the urgent state the answers are written at the end (S10)")
	}
	if connection.closed.Load() {
		t.Fatal("nothing moved, nothing interrupted")
	}
	<-done
	if g.selectedOutboundTCP.Load() != adapter.Outbound(nodes[5]) {
		t.Fatal("the end of the run: the fastest by S2")
	}
}

// S9: a member the scheduled run skipped for its fresh history counts as answered.
func TestUrgent_S9_freshCountsAsAnswered(t *testing.T) {
	onFakeClock(t, testUrgent_S9_freshCountsAsAnswered)
}

func testUrgent_S9_freshCountsAsAnswered(t *testing.T) {
	g, nodes, _ := newUrgentGroup(t, 20, 200*time.Millisecond, nil)
	g.lastTickRunEnd.Store(rrClock(time.Now().Add(-30 * time.Second)))
	storeDelay(g, "m15", 40, 0) // fresh: written after the previous tick run
	nodes[0].dead.Store(true)
	storeDelay(g, "m0", 10, 2*time.Minute)
	g.selectedOutboundTCP.Store(nodes[0])
	done := runAsync(func() { _, _ = g.urlTest(context.Background(), false) })
	moved := waitSelection(t, g, nodes[0], done)
	if moved != adapter.Outbound(nodes[15]) {
		t.Fatalf("the fresh member is the answer of the urgent move, got %s", moved.Tag())
	}
	if nodes[15].dials.Load() != 0 {
		t.Fatal("the fresh member is not probed (C2)")
	}
	<-done
}

// S9: the third entry into the urgent state — the selection is set, but its
// history is gone before the run: the first answer moves it. The selected member
// answers slowly here: had it answered first, its own record would end the urgent
// state with nothing to move (S9).
func TestUrgent_S9_selectionWithoutHistoryAtStart(t *testing.T) {
	onFakeClock(t, testUrgent_S9_selectionWithoutHistoryAtStart)
}

func testUrgent_S9_selectionWithoutHistoryAtStart(t *testing.T) {
	g, nodes, _ := newUrgentGroup(t, 100, 100*time.Millisecond, func(index int, node *urgentNode) {
		if index == 50 {
			node.latency = 2 * time.Second
		}
	})
	g.selectedOutboundTCP.Store(nodes[50])
	g.selectedOutboundUDP.Store(nodes[50])
	start := time.Now()
	done := runAsync(func() { _, _ = g.urlTest(context.Background(), false) })
	waitSelection(t, g, nodes[50], done)
	movedAfter := time.Since(start)
	<-done
	if movedAfter*3 > time.Since(start) {
		t.Fatal("the first answer moves the selection, long before the end of the run")
	}
}

// S9: the good before the bad in the urgent pick; S10: after the urgent move every
// later answer is written as it comes.
func TestUrgent_S9_S10_goodBeforeBadAndLaterAnswers(t *testing.T) {
	onFakeClock(t, testUrgent_S9_S10_goodBeforeBadAndLaterAnswers)
}

func testUrgent_S9_S10_goodBeforeBadAndLaterAnswers(t *testing.T) {
	// As many members as probes in flight: every probe starts at once. The order of
	// the probes after the selected member is not fixed, in a larger group m2 may
	// still wait for its turn when m0 fails.
	g, nodes, _ := newUrgentGroup(t, urlTestProbeSlots, 200*time.Millisecond, func(index int, node *urgentNode) {
		switch index {
		case 1:
			node.latency = 5 * time.Millisecond
		case 2:
			node.latency = 20 * time.Millisecond
		case 8:
			node.latency = 700 * time.Millisecond
		case 9:
			node.latency = 900 * time.Millisecond
		}
	})
	for i := 0; i < penaltyBad; i++ {
		g.penaltyAddAt("m1", time.Now())
	}
	nodes[0].silent.Store(int64(500 * time.Millisecond))
	storeDelay(g, "m0", 10, 2*time.Minute)
	g.selectedOutboundTCP.Store(nodes[0])
	g.selectedOutboundUDP.Store(nodes[0])
	done := runAsync(func() { _, _ = g.urlTest(context.Background(), false) })
	moved := waitSelection(t, g, nodes[0], done)
	if moved != adapter.Outbound(nodes[2]) {
		t.Fatalf("the fastest answered member m1 is bad: the good m2 first, got %s", moved.Tag())
	}
	// m8 answers after the move and before m9: its answer is in the storage before the end.
	waitUntil(t, func() bool { return g.history.LoadURLTestHistory("m8") != nil || ended(done) })
	if ended(done) {
		t.Fatal("a later answer is written as it comes, before the end of the run")
	}
	<-done
}

// S4, S9: the two selections are urgent independently: the UDP member dies, TCP
// keeps its member.
func TestUrgent_S9_tcpAndUDPIndependent(t *testing.T) {
	onFakeClock(t, testUrgent_S9_tcpAndUDPIndependent)
}

func testUrgent_S9_tcpAndUDPIndependent(t *testing.T) {
	g, nodes, _ := newUrgentGroup(t, 40, 100*time.Millisecond, nil)
	storeDelay(g, "m10", 100, 2*time.Minute)
	storeDelay(g, "m20", 100, 2*time.Minute)
	g.selectedOutboundTCP.Store(nodes[10])
	g.selectedOutboundUDP.Store(nodes[20])
	nodes[20].dead.Store(true)
	done := runAsync(func() { _, _ = g.urlTest(context.Background(), false) })
	waitUntil(t, func() bool { return g.selectedOutboundUDP.Load() != adapter.Outbound(nodes[20]) })
	if ended(done) {
		t.Fatal("the UDP selection moves urgently, before the end of the run")
	}
	if g.selectedOutboundTCP.Load() != adapter.Outbound(nodes[10]) {
		t.Fatal("the TCP selection keeps its live member until the end of the run")
	}
	<-done
}

// R1, R2, S9, scenario 28: a manual test asked for while a run is in flight sees
// the urgent move before the end of that run and gets its result at the end.
func TestUrgent_R1_R2_manualTestDuringRun(t *testing.T) {
	onFakeClock(t, testUrgent_R1_R2_manualTestDuringRun)
}

func testUrgent_R1_R2_manualTestDuringRun(t *testing.T) {
	for _, forcedFirst := range []bool{false, true} {
		g, nodes, _ := newUrgentGroup(t, 100, 100*time.Millisecond, nil)
		nodes[0].dead.Store(true)
		storeDelay(g, "m0", 10, 2*time.Minute)
		g.selectedOutboundTCP.Store(nodes[0])
		running := runAsync(func() { _, _ = g.runLx(context.Background(), forcedFirst) })
		waitUntil(t, func() bool {
			g.runs.access.Lock()
			defer g.runs.access.Unlock()
			return g.runs.running
		})
		var result map[string]uint16
		manual := runAsync(func() { result, _ = g.URLTest(context.Background()) })
		moved := waitSelection(t, g, nodes[0], running)
		if ended(manual) {
			t.Fatalf("forced=%v: the manual test waits for the run", forcedFirst)
		}
		if moved == adapter.Outbound(nodes[0]) {
			t.Fatal("moved off the dead member")
		}
		<-running
		<-manual
		if len(result) == 0 {
			t.Fatalf("forced=%v: the manual test gets the result at the end", forcedFirst)
		}
	}
}

// --- the hold ----------------------------------------------------------------------

// H3: the held member stops answering — the others are probed with the urgent
// move to the first one that answers, and at the end of the run the fastest good
// live member is held (not the urgent pick).
func TestUrgent_H3_holdEscalationEndsOnFastest(t *testing.T) {
	onFakeClock(t, testUrgent_H3_holdEscalationEndsOnFastest)
}

func testUrgent_H3_holdEscalationEndsOnFastest(t *testing.T) {
	g, nodes, connection := newUrgentGroup(t, 50, 300*time.Millisecond, func(index int, node *urgentNode) {
		if index == 45 {
			node.latency = 5 * time.Millisecond
		}
	})
	g.policy = &holdPolicy{fastestPolicy{g: g}}
	nodes[0].dead.Store(true)
	storeDelay(g, "m0", 10, 2*time.Minute)
	g.selectedOutboundTCP.Store(nodes[0])
	g.selectedOutboundUDP.Store(nodes[0])
	done := runAsync(func() { _, _ = g.urlTest(context.Background(), false) })
	moved := waitSelection(t, g, nodes[0], done)
	// The urgent pick is a first answer: m45 starts its probe in the fifth wave of
	// the batch. Seen before that, the move did not wait for it; seen after it (a
	// starved test goroutine), the move itself is not observable any more.
	if nodes[45].dials.Load() == 0 && moved == adapter.Outbound(nodes[45]) {
		t.Fatal("the urgent pick is a first answer, m45 is probed later")
	}
	if !closedSoon(connection) {
		t.Fatal("the urgent move interrupts")
	}
	<-done
	if g.selectedOutboundTCP.Load() != adapter.Outbound(nodes[45]) || g.selectedOutboundUDP.Load() != adapter.Outbound(nodes[45]) {
		t.Fatal("the end of the run: the fastest good live member (H3)")
	}
}

// H4, I11: the held member answers, however slowly: the run is the held one only,
// the selection stays.
func TestUrgent_H4_holdKeepsSlowMember(t *testing.T) {
	onFakeClock(t, testUrgent_H4_holdKeepsSlowMember)
}

func testUrgent_H4_holdKeepsSlowMember(t *testing.T) {
	g, nodes, _ := newUrgentGroup(t, 5, 0, func(index int, node *urgentNode) {
		if index == 0 {
			node.latency = 150 * time.Millisecond
		}
	})
	g.policy = &holdPolicy{fastestPolicy{g: g}}
	for _, node := range nodes {
		storeDelay(g, node.tag, 5, 2*time.Minute)
	}
	g.selectedOutboundTCP.Store(nodes[0])
	if _, err := g.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if g.selectedOutboundTCP.Load() != adapter.Outbound(nodes[0]) || nodes[1].dials.Load() != 0 {
		t.Fatal("the held member is kept and the others are not probed (H2, H4)")
	}
}

// H5: the forced run of the hold probes every member, the held one first, with the
// urgent move, and selects the fastest.
func TestUrgent_H5_holdForcedRun(t *testing.T) { onFakeClock(t, testUrgent_H5_holdForcedRun) }

func testUrgent_H5_holdForcedRun(t *testing.T) {
	g, nodes, _ := newUrgentGroup(t, 40, 50*time.Millisecond, func(index int, node *urgentNode) {
		if index == 30 {
			node.latency = 2 * time.Millisecond
		}
	})
	g.policy = &holdPolicy{fastestPolicy{g: g}}
	storeDelay(g, "m20", 10, 0)
	g.selectedOutboundTCP.Store(nodes[20])
	if _, err := g.urlTest(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if place := nodes[20].firstSeq.Load(); place < 1 || place > urlTestProbeSlots {
		t.Fatalf("the held member is probed first, its place %d", place)
	}
	if g.selectedOutboundTCP.Load() != adapter.Outbound(nodes[30]) {
		t.Fatal("the forced run selects the fastest")
	}
}

// urlTestProbeSlots is the number of probes of a run in flight at once (upstream's
// batch concurrency).
const urlTestProbeSlots = 10

// --- the status --------------------------------------------------------------------

// §11 item 22: the penalties with the halving, the tolerance, the hold, the
// interval, the state of the run.
func TestUrgent_status(t *testing.T) { onFakeClock(t, testUrgent_status) }

func testUrgent_status(t *testing.T) {
	g, nodes, _ := newUrgentGroup(t, 30, 100*time.Millisecond, nil)
	s := &URLTest{outbound: g.outbound, logger: log.NewNOPFactory().NewLogger("test"), group: g}
	g.penaltyAddAt("m1", time.Now())
	g.penaltyAddAt("m2", time.Now().Add(-2*g.interval))
	if penalties := s.PenaltiesLx(); len(penalties) != 1 || penalties["m1"] != 1 {
		t.Fatalf("only the members with penalties now, halving applied: %v", penalties)
	}
	if ms, hold := s.ToleranceLx(); ms != 50 || hold {
		t.Fatal("the tolerance")
	}
	if s.IntervalLx() != time.Minute {
		t.Fatal("the interval")
	}
	if running, _, _, lastEnd := s.RunStateLx(); running || !lastEnd.IsZero() {
		t.Fatal("no run yet")
	}
	nodes[0].dead.Store(true)
	storeDelay(g, "m0", 10, 2*time.Minute)
	g.selectedOutboundTCP.Store(nodes[0])
	done := runAsync(func() { _, _ = g.runLx(context.Background(), true) })
	waitSelection(t, g, nodes[0], done)
	if running, forced, urgent, _ := s.RunStateLx(); !running || !forced || !urgent {
		t.Fatalf("a forced run with an urgent move in flight: %v %v %v", running, forced, urgent)
	}
	<-done
	if running, _, urgent, lastEnd := s.RunStateLx(); running || urgent || lastEnd.IsZero() {
		t.Fatal("the end of the run")
	}
	s.hold = true
	if ms, hold := s.ToleranceLx(); ms != 0 || !hold {
		t.Fatal("the hold")
	}
	s.hold, s.ordered = false, true
	if s.PenaltiesLx() != nil || s.KeepsSelectionOnOpenErrorLx() {
		t.Fatal("failover keeps no penalties and lets the router react as upstream")
	}
}

// --- the router ----------------------------------------------------------------------

// I8, S5 through the router: a routed connection whose both attempts fail neither
// erases a history nor re-selects (route/conn.go deleteURLTestHistory skipped for a
// fastest group).
func TestUrgent_I8_routedOpenErasesNothing(t *testing.T) {
	first := &penaltyDialNode{tag: "first", siteErr: syscall.EHOSTUNREACH, addr: "server"}
	second := &penaltyDialNode{tag: "second", siteErr: syscall.EHOSTUNREACH, addr: "server"}
	faster := &penaltyDialNode{tag: "faster", siteErr: syscall.EHOSTUNREACH, addr: "server"}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{first, second, faster}, map[string]uint16{"first": 200, "second": 50})
	g.checking.Store(true) // no complaint run
	s, closer := penaltyURLTest(g)
	g.selectedOutboundTCP.Store(first)
	// A record the router's re-select would follow, though no run ended.
	storeDelay(g, "faster", 5, 0)

	manager := route.NewConnectionManager(service.ContextWithPtr(context.Background(), g.history), log.NewNOPFactory().NewLogger("test"))
	client, server := net.Pipe()
	defer client.Close()
	manager.NewConnection(context.Background(), s, server, adapter.InboundContext{
		Destination:   exampleDestination,
		OutboundChain: []adapter.Outbound{s},
	}, nil)
	if g.selectedOutboundTCP.Load() != adapter.Outbound(first) || closer.closed.Load() {
		t.Fatal("a failed routed open re-selects nothing (S5, I11)")
	}
	for _, tag := range []string{"first", "second", "faster"} {
		if g.history.LoadURLTestHistory(tag) == nil {
			t.Fatalf("a failed routed open erases no history: %s", tag)
		}
	}
}

// lx:end SPEC 168
