// lx:begin SPEC 116 hold tests (fastest with tolerance: false)

package group

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/interrupt"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// failoverNode is an outbound with a controllable probe/dial outcome: err != nil
// fails the dial, otherwise it connects to the shared test server after latency.
// dials counts every DialContext call (probes included).
type failoverNode struct {
	adapter.Outbound
	tag      string
	networks []string
	latency  time.Duration
	err      atomic.Pointer[error]
	dials    atomic.Int32
	spike    atomic.Int64 // one-shot extra latency for the next dial, ns
	silent   atomic.Int64 // the dial keeps silent this long and then fails, ns
}

func newFailoverNode(tag string, latency time.Duration, networks ...string) *failoverNode {
	if len(networks) == 0 {
		networks = []string{N.NetworkTCP, N.NetworkUDP}
	}
	return &failoverNode{tag: tag, latency: latency, networks: networks}
}

func (n *failoverNode) Type() string           { return C.TypeDirect }
func (n *failoverNode) Tag() string            { return n.tag }
func (n *failoverNode) Network() []string      { return n.networks }
func (n *failoverNode) Dependencies() []string { return nil }
func (n *failoverNode) setErr(err error) {
	if err == nil {
		n.err.Store(nil)
		return
	}
	n.err.Store(&err)
}

func (n *failoverNode) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	n.dials.Add(1)
	if silent := n.silent.Load(); silent > 0 {
		select {
		case <-time.After(time.Duration(silent)):
		case <-ctx.Done():
		}
		return nil, context.DeadlineExceeded
	}
	if err := n.err.Load(); err != nil {
		return nil, *err
	}
	if n.latency > 0 {
		time.Sleep(n.latency)
	}
	if spike := n.spike.Swap(0); spike > 0 {
		time.Sleep(time.Duration(spike))
	}
	return fakeProbeConn(), nil
}

func newFailoverTestGroup(t *testing.T, nodes ...*failoverNode) *URLTestGroup {
	t.Helper()
	byTag := make(map[string]adapter.Outbound, len(nodes))
	outbounds := make([]adapter.Outbound, 0, len(nodes))
	for _, node := range nodes {
		byTag[node.tag] = node
		outbounds = append(outbounds, node)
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
	g.policy = &holdPolicy{fastestPolicy{g: g}}
	return g
}

// ageHistory makes every stored result older than interval, so the next
// non-forced run probes the nodes it is asked to (testNodes skips fresh history),
// and moves the previous tick run end back with it (SPEC 125 quiet pause).
func ageHistory(g *URLTestGroup) {
	if nanos := g.lastTickRunEnd.Load(); nanos != 0 {
		g.lastTickRunEnd.Store(nanos - int64(2*g.interval))
	}
	for _, detour := range g.outbounds {
		if history := g.history.LoadURLTestHistory(detour.Tag()); history != nil {
			g.history.StoreURLTestHistory(detour.Tag(), &adapter.URLTestHistory{Time: time.Now().Add(-2 * g.interval), Delay: history.Delay})
		}
	}
}

func resetDials(nodes ...*failoverNode) {
	for _, node := range nodes {
		node.dials.Store(0)
	}
}

func tick(t *testing.T, g *URLTestGroup) {
	t.Helper()
	ageHistory(g)
	if _, err := g.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
}

func assertSelected(t *testing.T, g *URLTestGroup, network string, want *failoverNode) {
	t.Helper()
	got := g.selectedOutboundTCP.Load()
	if network == N.NetworkUDP {
		got = g.selectedOutboundUDP.Load()
	}
	if got == nil || got.Tag() != want.tag {
		var gotTag string
		if got != nil {
			gotTag = got.Tag()
		}
		t.Fatalf("%s selection: want %s, got %q", network, want.tag, gotTag)
	}
}

func assertDials(t *testing.T, node *failoverNode, want int32) {
	t.Helper()
	if got := node.dials.Load(); got != want {
		t.Fatalf("node %s: want %d probes/dials, got %d", node.tag, want, got)
	}
}

// §4.7 cold start: before any result the first listed node; after the first run
// the fastest one, regardless of list order.
func TestHold_coldStart(t *testing.T) { onFakeClock(t, testHold_coldStart) }

func testHold_coldStart(t *testing.T) {
	slow := newFailoverNode("slow", 60*time.Millisecond)
	fast := newFailoverNode("fast", 0)
	g := newFailoverTestGroup(t, slow, fast)

	if first := g.pickForDial(context.Background(), N.NetworkTCP); first == nil || first.Tag() != "slow" {
		t.Fatal("before the first result the first listed node must be used")
	}
	if _, err := g.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	assertSelected(t, g, N.NetworkTCP, fast)
	assertSelected(t, g, N.NetworkUDP, fast)
}

// §4.1 hold + §4.2 one probe: the held node turned slower than another live node;
// the tick probes only the held node and keeps it.
func TestHold_holdProbesOnlyCurrent(t *testing.T) { onFakeClock(t, testHold_holdProbesOnlyCurrent) }

func testHold_holdProbesOnlyCurrent(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 100*time.Millisecond)
	c := newFailoverNode("c", 120*time.Millisecond)
	g := newFailoverTestGroup(t, a, b, c)
	if _, err := g.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	assertSelected(t, g, N.NetworkTCP, a)

	// slower than b now, but not 2× its last delay (SPEC 126 does not trigger)
	a.latency = 100 * time.Millisecond
	b.latency = 0
	resetDials(a, b, c)
	tick(t, g)

	assertSelected(t, g, N.NetworkTCP, a)
	assertSelected(t, g, N.NetworkUDP, a)
	assertDials(t, a, 1)
	assertDials(t, b, 0)
	assertDials(t, c, 0)
}

// §4.3 move on probe failure: the held node stops answering → full run, the
// fastest live node wins; interrupt_exist_connections is honoured.
func TestHold_moveOnProbeFailure(t *testing.T) { onFakeClock(t, testHold_moveOnProbeFailure) }

func testHold_moveOnProbeFailure(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 80*time.Millisecond)
	c := newFailoverNode("c", 20*time.Millisecond)
	g := newFailoverTestGroup(t, a, b, c)
	if _, err := g.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	assertSelected(t, g, N.NetworkTCP, a)

	internal := &trackConn{}
	external := &trackConn{}
	g.interruptGroup.NewConn(internal, false)
	g.interruptGroup.NewConn(external, true)

	a.setErr(context.DeadlineExceeded)
	resetDials(a, b, c)
	tick(t, g)

	assertSelected(t, g, N.NetworkTCP, c)
	assertSelected(t, g, N.NetworkUDP, c)
	assertDials(t, a, 1) // the failed held node is not re-probed in the escalation
	if b.dials.Load() == 0 || c.dials.Load() == 0 {
		t.Fatal("escalation must probe every other node")
	}
	if !internal.closed.Load() {
		t.Fatal("a selection change must interrupt internal connections")
	}
	if external.closed.Load() {
		t.Fatal("interrupt_exist_connections=false must keep external connections")
	}

	// interrupt_exist_connections=true: the next move closes external ones too.
	g.interruptExternalConnections = true
	external2 := &trackConn{}
	g.interruptGroup.NewConn(external2, true)
	c.setErr(context.DeadlineExceeded)
	tick(t, g)
	assertSelected(t, g, N.NetworkTCP, b)
	if !external2.closed.Load() {
		t.Fatal("interrupt_exist_connections=true must close external connections on a move")
	}
}

// H6, H7 — a dial failure in the hold is S5: the second attempt through the
// fastest other member gives the held node a penalty and keeps the selection; the
// third penalty makes it bad, the selection moves to the fastest good node without
// Interrupt, and the new held node is probed at once.
func TestHold_H6_H7_dialFailurePenaltiesThenMove(t *testing.T) {
	onFakeClock(t, testHold_H6_H7_dialFailurePenaltiesThenMove)
}

func testHold_H6_H7_dialFailurePenaltiesThenMove(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 80*time.Millisecond)
	c := newFailoverNode("c", 20*time.Millisecond)
	g := newFailoverTestGroup(t, a, b, c)
	if _, err := g.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	assertSelected(t, g, N.NetworkTCP, a)
	internal := &trackConn{}
	g.interruptGroup.NewConn(internal, false)
	s := &URLTest{outbound: g.outbound, logger: logger.NOP(), group: g}
	s.lxURLTest.hold = true

	resetDials(a, b, c)
	for i := 1; i <= penaltyBad; i++ {
		_, ok := g.dialSecond(context.Background(), N.NetworkTCP, M.Socksaddr{}, a, context.DeadlineExceeded)
		if !ok {
			t.Fatal("the second attempt opens through c")
		}
		if i < penaltyBad {
			assertSelected(t, g, N.NetworkTCP, a)
		}
	}
	if g.penaltyOf("a") != penaltyBad {
		t.Fatalf("three penalties, got %d", g.penaltyOf("a"))
	}
	assertSelected(t, g, N.NetworkTCP, c)
	assertSelected(t, g, N.NetworkUDP, c)
	if internal.closed.Load() {
		t.Fatal("the move off a bad node does not interrupt")
	}
	// H7: c is probed at once (its dials: three second attempts and the probe).
	waitUntil(t, func() bool { return c.dials.Load() >= penaltyBad+1 })
	waitRunsIdle(t, g)
	assertSelected(t, g, N.NetworkTCP, c)
}

// H7, scenario 35 — the new held node does not answer its probe: H3, the others
// are probed and the fastest good live one is held.
func TestHold_H7_newHeldSilentEscalates(t *testing.T) {
	onFakeClock(t, testHold_H7_newHeldSilentEscalates)
}

func testHold_H7_newHeldSilentEscalates(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 80*time.Millisecond)
	c := newFailoverNode("c", 20*time.Millisecond)
	g := newFailoverTestGroup(t, a, b, c)
	if _, err := g.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	assertSelected(t, g, N.NetworkTCP, a)
	// c's history is old: it died since. It fails after a while, not at once: the
	// probe of H7 runs beside the test, which looks at the choice of c first.
	c.silent.Store(int64(50 * time.Millisecond))
	for i := 0; i < penaltyBad; i++ {
		g.penaltyAddAt("a", time.Now())
	}
	g.leaveBad("a", penaltyBad)
	assertSelected(t, g, N.NetworkTCP, c)
	waitUntil(t, func() bool { return g.history.LoadURLTestHistory("c") == nil })
	waitRunsIdle(t, g)
	// a is bad, c dead: b is the only good live node.
	assertSelected(t, g, N.NetworkTCP, b)
	assertSelected(t, g, N.NetworkUDP, b)
}

// §4.5 no fallback to the former best: it revived, the held node is alive → no move.
func TestHold_noReturnToFormerBest(t *testing.T) { onFakeClock(t, testHold_noReturnToFormerBest) }

func testHold_noReturnToFormerBest(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 40*time.Millisecond)
	g := newFailoverTestGroup(t, a, b)
	if _, err := g.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	a.setErr(context.DeadlineExceeded)
	tick(t, g)
	assertSelected(t, g, N.NetworkTCP, b)

	a.setErr(nil)
	resetDials(a, b)
	tick(t, g)
	tick(t, g)
	assertSelected(t, g, N.NetworkTCP, b)
	assertDials(t, a, 0)
	assertDials(t, b, 2)
}

// §4.6 manual test: probes every node and re-selects the fastest even though
// the held node is alive.
func TestHold_manualTestReselects(t *testing.T) { onFakeClock(t, testHold_manualTestReselects) }

func testHold_manualTestReselects(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 40*time.Millisecond)
	g := newFailoverTestGroup(t, a, b)
	if _, err := g.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	a.setErr(context.DeadlineExceeded)
	tick(t, g)
	assertSelected(t, g, N.NetworkTCP, b)

	a.setErr(nil)
	resetDials(a, b)
	result, err := g.URLTest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 2 {
		t.Fatalf("manual test must report every node, got %v", result)
	}
	assertDials(t, a, 1)
	assertDials(t, b, 1)
	assertSelected(t, g, N.NetworkTCP, a)
	assertSelected(t, g, N.NetworkUDP, a)
}

// §4.8 UDP is held separately and moves on its own failure; TCP keeps its node.
func TestHold_udpHeldSeparately(t *testing.T) { onFakeClock(t, testHold_udpHeldSeparately) }

func testHold_udpHeldSeparately(t *testing.T) {
	tcp := newFailoverNode("t", 0, N.NetworkTCP)
	udp1 := newFailoverNode("u1", 0, N.NetworkUDP)
	udp2 := newFailoverNode("u2", 40*time.Millisecond, N.NetworkUDP)
	g := newFailoverTestGroup(t, tcp, udp1, udp2)
	if _, err := g.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	assertSelected(t, g, N.NetworkTCP, tcp)
	assertSelected(t, g, N.NetworkUDP, udp1)

	resetDials(tcp, udp1, udp2)
	tick(t, g)
	assertDials(t, tcp, 1)
	assertDials(t, udp1, 1)
	assertDials(t, udp2, 0)

	udp1.setErr(context.DeadlineExceeded)
	tick(t, g)
	assertSelected(t, g, N.NetworkTCP, tcp)
	assertSelected(t, g, N.NetworkUDP, udp2)

	resetDials(tcp, udp1, udp2)
	tick(t, g)
	assertDials(t, tcp, 1)
	assertDials(t, udp2, 1)
	assertDials(t, udp1, 0)
}

// H1 — tolerance: false in fastest is the hold; the mode the status reports stays
// fastest. balancer outside its mode fails to start; passive_check is an unknown
// field.
func TestHold_config(t *testing.T) {
	_, err := NewURLTest(context.Background(), nil, logger.NOP(), "g", option.URLTestOutboundOptions{
		Outbounds: []option.OutboundReference{{Tag: "a"}},
		Tolerance: &option.URLTestTolerance{Never: true},
		Balancer:  &option.URLTestBalancerOptions{Pool: 2},
	})
	if err == nil {
		t.Fatal("balancer outside mode: balancer must fail to start")
	}

	outbound, err := NewURLTest(context.Background(), nil, logger.NOP(), "g", option.URLTestOutboundOptions{
		Outbounds: []option.OutboundReference{{Tag: "a"}},
		Tolerance: &option.URLTestTolerance{Never: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	group := outbound.(*URLTest)
	if !group.hold || group.ordered || group.balancer != nil {
		t.Fatalf("tolerance: false must give the hold: hold=%v ordered=%v", group.hold, group.ordered)
	}
	if mode := group.Mode(); mode != C.URLTestModeFastest {
		t.Fatalf("Mode() must report fastest, got %s", mode)
	}

	outbound, err = NewURLTest(context.Background(), nil, logger.NOP(), "g", option.URLTestOutboundOptions{
		Outbounds: []option.OutboundReference{{Tag: "a"}},
		Tolerance: &option.URLTestTolerance{Value: 100},
	})
	if err != nil {
		t.Fatal(err)
	}
	if outbound.(*URLTest).hold {
		t.Fatal("a number in tolerance must not give the hold")
	}

	var decoded option.URLTestOutboundOptions
	if err := json.UnmarshalContextDisallowUnknownFields(context.Background(), []byte(`{"outbounds":["a"],"passive_check":true}`), &decoded); err == nil {
		t.Fatal("passive_check must be rejected as an unknown field")
	}
}

// trackConn records Close; enough for the interrupt group.
type trackConn struct {
	net.Conn
	closed atomic.Bool
}

func (c *trackConn) Close() error {
	c.closed.Store(true)
	return nil
}

// lx:end SPEC 116
