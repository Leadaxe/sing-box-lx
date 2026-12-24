// lx:begin SPEC 168 penalties of fastest and the hold: tests (S2, S5–S8, S11)

package group

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/interrupt"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
)

// penaltyDialNode is an outbound with a controlled outcome of its opens: err != nil
// fails every open, siteErr only those to example.org (the probes of the group
// still answer), udpErr only the UDP ones; otherwise a TCP dial connects to addr
// and a UDP open opens a local socket.
type penaltyDialNode struct {
	adapter.Outbound
	tag     string
	addr    string
	err     error
	siteErr error
	udpErr  error
	dials   atomic.Int32
	typ     string // "" → direct
	// probeGate, when set, holds every dial that is not to exampleDestination
	// (a probe) until it is closed.
	probeGate chan struct{}
}

func (n *penaltyDialNode) Type() string {
	if n.typ != "" {
		return n.typ
	}
	return C.TypeDirect
}
func (n *penaltyDialNode) Tag() string            { return n.tag }
func (n *penaltyDialNode) Network() []string      { return []string{N.NetworkTCP, N.NetworkUDP} }
func (n *penaltyDialNode) Dependencies() []string { return nil }

func (n *penaltyDialNode) openErr(network string, destination M.Socksaddr) error {
	if n.err != nil {
		return n.err
	}
	if n.siteErr != nil && destination.Fqdn == exampleDestination.Fqdn {
		return n.siteErr
	}
	if n.udpErr != nil && network == N.NetworkUDP {
		return n.udpErr
	}
	return nil
}

func (n *penaltyDialNode) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if n.probeGate != nil && destination.Fqdn != exampleDestination.Fqdn {
		select {
		case <-n.probeGate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	n.dials.Add(1)
	if err := n.openErr(N.NetworkName(network), destination); err != nil {
		return nil, err
	}
	if N.NetworkName(network) == N.NetworkUDP {
		return net.Dial("udp", "127.0.0.1:9")
	}
	return net.Dial("tcp", n.addr)
}

func (n *penaltyDialNode) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	n.dials.Add(1)
	if err := n.openErr(N.NetworkUDP, destination); err != nil {
		return nil, err
	}
	return net.ListenPacket("udp", "127.0.0.1:0")
}

func newPenaltyTestGroup(t *testing.T, nodes []*penaltyDialNode, delays map[string]uint16) *URLTestGroup {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	byTag := make(map[string]adapter.Outbound, len(nodes))
	outbounds := make([]adapter.Outbound, 0, len(nodes))
	for _, node := range nodes {
		if node.addr == "server" {
			node.addr = server.Listener.Addr().String()
		}
		byTag[node.tag] = node
		outbounds = append(outbounds, node)
	}
	g := &URLTestGroup{
		ctx:            context.Background(),
		outbound:       &fakeManager{byTag: byTag},
		logger:         logger.NOP(),
		outbounds:      outbounds,
		link:           server.URL,
		interval:       time.Minute,
		tolerance:      50,
		history:        urltest.NewHistoryStorage(),
		interruptGroup: interrupt.NewGroup(),
	}
	for tag, delay := range delays {
		g.history.StoreURLTestHistory(tag, &adapter.URLTestHistory{Time: time.Now(), Delay: delay})
	}
	return g
}

// penaltyURLTest wraps g into a URLTest whose DialContext and ListenPacket the
// tests call; closer is a connection of the group, closed by an Interrupt.
func penaltyURLTest(g *URLTestGroup) (*URLTest, *reselectCloser) {
	closer := &reselectCloser{}
	g.interruptGroup.Add(closer, false)
	return &URLTest{outbound: g.outbound, logger: log.NewNOPFactory().NewLogger("test"), group: g}, closer
}

// fakeEndpoints is an EndpointManager that knows the listed tags.
type fakeEndpoints struct {
	adapter.EndpointManager
	tags map[string]bool
}

func (m *fakeEndpoints) Get(tag string) (adapter.Endpoint, bool) {
	return nil, m.tags[tag]
}

// siteOnOpenLx (kept for the self-heal of SPEC 138): direct and endpoint leaves go
// to the destination themselves on open; a proxy leaf does not; a group is
// resolved to its leaf.
func TestSiteOnOpen(t *testing.T) {
	direct := &penaltyDialNode{tag: "direct"}
	proxy := &penaltyDialNode{tag: "proxy", typ: C.TypeVLESS}
	wg := &penaltyDialNode{tag: "wg", typ: C.TypeWireGuard}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{direct, proxy, wg}, nil)
	g.ctx = service.ContextWith[adapter.EndpointManager](context.Background(), &fakeEndpoints{tags: map[string]bool{"wg": true}})
	for _, c := range []struct {
		node adapter.Outbound
		want bool
	}{
		{direct, true},
		{proxy, false},
		{wg, true},
		{&penaltyGroupNode{penaltyDialNode: penaltyDialNode{tag: "nested", typ: C.TypeURLTest}, selected: proxy}, false},
		{&penaltyGroupNode{penaltyDialNode: penaltyDialNode{tag: "nested", typ: C.TypeURLTest}, selected: direct}, true},
	} {
		if got := siteOnOpenLx(g.ctx, g.outbound, c.node); got != c.want {
			t.Fatalf("%s: got %v, want %v", c.node.Tag(), got, c.want)
		}
	}
}

// penaltyGroupNode is a nested group that has selected selected.
type penaltyGroupNode struct {
	penaltyDialNode
	selected adapter.Outbound
}

func (n *penaltyGroupNode) All() []string                                     { return []string{n.selected.Tag()} }
func (n *penaltyGroupNode) Selected(network string) adapter.Outbound          { return n.selected }
func (n *penaltyGroupNode) AttachConnection(closer io.Closer) (detach func()) { return func() {} }

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Minute) // past the last recheck (recheckSteps)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}

// waitRunsIdle waits until no run of the group is in flight (a complaint).
func waitRunsIdle(t *testing.T, g *URLTestGroup) {
	t.Helper()
	waitUntil(t, func() bool {
		g.runs.access.Lock()
		defer g.runs.access.Unlock()
		return !g.runs.running
	})
}

var exampleDestination = M.ParseSocksaddrHostPort("example.org", 443)

// --- S7 -----------------------------------------------------------------------------

// S7: one penalty per second attempt, the ceiling P_max, the halving for every full
// interval since the LAST penalty (12 → 6 → 3 → 1 → 0), a new penalty restarts it.
func TestPenalty_S7_ceilingAndHalving(t *testing.T) {
	g := newPenaltyTestGroup(t, nil, nil)
	start := time.Now()
	for i := 0; i < 20; i++ {
		g.penaltyAddAt("a", start)
	}
	if got := g.penaltyAt("a", start); got != penaltyMax {
		t.Fatalf("the ceiling is %d, got %d", penaltyMax, got)
	}
	for i, want := range []int32{12, 12, 6, 3, 1, 0, 0} {
		at := start.Add(time.Duration(i) * g.interval)
		if i == 1 {
			at = start.Add(g.interval - time.Second) // not a full interval yet
		} else if i > 1 {
			at = start.Add(time.Duration(i-1) * g.interval)
		}
		if got := g.penaltyAt("a", at); got != want {
			t.Fatalf("step %d: want %d, got %d", i, want, got)
		}
	}
	// A new penalty after two intervals: 3 + 1 = 4, counted from now again.
	later := start.Add(2 * g.interval)
	if got := g.penaltyAddAt("a", later); got != 4 {
		t.Fatalf("the halved count plus one: want 4, got %d", got)
	}
	if got := g.penaltyAt("a", later.Add(g.interval-time.Second)); got != 4 {
		t.Fatalf("the halving counts from the last penalty: want 4, got %d", got)
	}
	if got := g.penaltyAt("a", later.Add(g.interval)); got != 2 {
		t.Fatalf("one interval after the last penalty: want 2, got %d", got)
	}
}

// S7: a probe that answers and a connection that opens change no penalty.
func TestPenalty_S7_answerAndOpenDoNotReset(t *testing.T) {
	a := &penaltyDialNode{tag: "a", addr: "server"}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{a}, map[string]uint16{"a": 10})
	s, _ := penaltyURLTest(g)
	g.penaltyAddAt("a", time.Now())
	g.penaltyAddAt("a", time.Now())
	g.probeNow(context.Background(), a)
	if g.history.LoadURLTestHistory("a") == nil {
		t.Fatal("the probe answered")
	}
	conn, err := s.DialContext(context.Background(), N.NetworkTCP, exampleDestination)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	g.testNodes(context.Background(), g.outbounds, true)
	if got := g.penaltyOf("a"); got != 2 {
		t.Fatalf("an answer and an open keep the penalties, got %d", got)
	}
}

// S7: a manual test of the group (and of its parent: the mark rides into the
// cascade) resets the penalties at its start; a forced run that is not manual
// (the cascade of a parent's valve, G2) keeps them.
func TestPenalty_S7_resetByManualTestNotByCascade(t *testing.T) {
	g := newPenaltyTestGroup(t, nil, nil)
	g.checking.Store(true) // the run itself is a no-op
	g.penaltyAddAt("a", time.Now())
	if _, err := g.runLx(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if g.penaltyOf("a") != 1 {
		t.Fatal("a forced run that is not manual (a parent's valve, G2) keeps the penalties")
	}
	if _, err := g.runLx(withSingleRequestLx(withManualRunLx(context.Background())), true); err != nil {
		t.Fatal(err)
	}
	if g.penaltyOf("a") != 0 {
		t.Fatal("the manual test resets the penalties")
	}
}

// N3: a network change resets the penalties, also when the run is skipped (pause,
// out of the active tree).
func TestPenalty_N3_networkChangeResets(t *testing.T) {
	g := newPenaltyTestGroup(t, nil, nil)
	manager := service.FromContext[pause.Manager](pause.WithDefaultManager(context.Background()))
	g.pause = manager
	manager.DevicePause()
	s, _ := penaltyURLTest(g)
	g.penaltyAddAt("a", time.Now())
	s.InterfaceUpdated(context.Background())
	if g.penaltyOf("a") != 0 {
		t.Fatal("the network change resets the penalties though the run is skipped")
	}
}

// --- S2 -----------------------------------------------------------------------------

// S2: the fastest good member; the current alive good one kept within the
// tolerance; no good member — the bad one with the fewest penalties, then the
// faster; no history — the first member declaring the network.
func TestPenalty_S2_twoLevels(t *testing.T) {
	a := &penaltyDialNode{tag: "a"}
	b := &penaltyDialNode{tag: "b"}
	c := &penaltyDialNode{tag: "c"}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{a, b, c}, nil)
	if selected, ok := g.selectS2(N.NetworkTCP, nil, true); ok || selected != adapter.Outbound(a) {
		t.Fatal("no history: the first member")
	}
	for tag, delay := range map[string]uint16{"a": 10, "b": 50, "c": 100} {
		g.history.StoreURLTestHistory(tag, &adapter.URLTestHistory{Time: time.Now(), Delay: delay})
	}
	if selected, _ := g.selectS2(N.NetworkTCP, nil, true); selected != adapter.Outbound(a) {
		t.Fatal("the fastest")
	}
	if selected, _ := g.selectS2(N.NetworkTCP, b, true); selected != adapter.Outbound(b) {
		t.Fatal("b is within the tolerance of a: kept")
	}
	if selected, _ := g.selectS2(N.NetworkTCP, c, true); selected != adapter.Outbound(a) {
		t.Fatal("a is faster than c by more than the tolerance")
	}
	now := time.Now()
	for i := 0; i < penaltyBad; i++ {
		g.penaltyAddAt("a", now)
	}
	if selected, _ := g.selectS2(N.NetworkTCP, a, true); selected != adapter.Outbound(b) {
		t.Fatal("a bad current member is not kept; b is the fastest good one")
	}
	for i := 0; i < penaltyBad; i++ {
		g.penaltyAddAt("b", now)
		g.penaltyAddAt("c", now)
	}
	g.penaltyAddAt("b", now) // a=3, b=4, c=3
	if selected, _ := g.selectS2(N.NetworkTCP, nil, true); selected != adapter.Outbound(a) {
		t.Fatal("no good member: the fewest penalties, then the faster (a: 3, 10 ms)")
	}
	g.penaltyAddAt("a", now) // a=4, b=4, c=3
	if selected, _ := g.selectS2(N.NetworkTCP, nil, true); selected != adapter.Outbound(c) {
		t.Fatal("no good member: the fewest penalties first (c: 3)")
	}
}

// --- S5, S6 -------------------------------------------------------------------------

// S5, I8, I9: any error of an open — a refused open of a direct-like node, a reset,
// a timeout, a plain error — gets one second attempt through the first member of
// S2 without the tolerance; its success gives a penalty to the member, keeps the
// selection and the history, interrupts nothing; a complaint probes the member.
func TestPenalty_S5_secondAttemptAnyError(t *testing.T) {
	for _, dialErr := range []error{syscall.ECONNREFUSED, syscall.ECONNRESET, context.DeadlineExceeded, E.New("handshake")} {
		// The complaint probe of first waits until the selection is checked:
		// once it fails, the member legitimately loses the selection.
		first := &penaltyDialNode{tag: "first", err: dialErr, probeGate: make(chan struct{})}
		slow := &penaltyDialNode{tag: "slow", addr: "server"}
		second := &penaltyDialNode{tag: "second", addr: "server"}
		g := newPenaltyTestGroup(t, []*penaltyDialNode{first, slow, second}, map[string]uint16{"first": 10, "slow": 200, "second": 150})
		s, closer := penaltyURLTest(g)
		g.selectedOutboundTCP.Store(first)

		conn, err := s.DialContext(context.Background(), N.NetworkTCP, exampleDestination)
		if err != nil {
			t.Fatalf("%v: the second attempt carries the connection: %v", dialErr, err)
		}
		conn.Close()
		if second.dials.Load() != 1 || slow.dials.Load() != 0 {
			t.Fatalf("%v: one second attempt through the fastest other member: second=%d slow=%d", dialErr, second.dials.Load(), slow.dials.Load())
		}
		if g.penaltyOf("first") != 1 || g.penaltyOf("second") != 0 {
			t.Fatalf("%v: the penalty goes to the first member only", dialErr)
		}
		if g.selectedOutboundTCP.Load() != adapter.Outbound(first) || closer.closed.Load() {
			t.Fatalf("%v: the selection stays, nothing is interrupted", dialErr)
		}
		close(first.probeGate)
		// The complaint probes the first member: it fails its probe, its history goes.
		waitUntil(t, func() bool { return g.history.LoadURLTestHistory("first") == nil })
		waitRunsIdle(t, g)
		if g.history.LoadURLTestHistory("second") == nil {
			t.Fatalf("%v: the member of the second attempt keeps its history", dialErr)
		}
		if slow.dials.Load() != 0 || second.dials.Load() != 1 {
			t.Fatalf("%v: the complaint probes the member complained about only (C4)", dialErr)
		}
	}
}

// I8: the failed open itself erases nothing; only the probe of the complaint does
// (the member is alive here: its history stays).
func TestPenalty_I8_openErrorKeepsHistory(t *testing.T) {
	first := &penaltyDialNode{tag: "first", addr: "server", siteErr: E.New("site")}
	second := &penaltyDialNode{tag: "second", addr: "server"}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{first, second}, map[string]uint16{"first": 10, "second": 50})
	s, _ := penaltyURLTest(g)
	g.selectedOutboundTCP.Store(first)
	conn, err := s.DialContext(context.Background(), N.NetworkTCP, exampleDestination)
	if err != nil {
		t.Fatal("the second attempt opens: ", err)
	}
	conn.Close()
	waitUntil(t, func() bool { return first.dials.Load() >= 2 }) // the probe of the complaint
	waitRunsIdle(t, g)
	if g.history.LoadURLTestHistory("first") == nil || g.history.LoadURLTestHistory("second") == nil {
		t.Fatal("no history goes on an error of an open (I8)")
	}
	if g.penaltyOf("first") != 1 {
		t.Fatal("the penalty")
	}
}

// S5, А6, scenario 30, 38: the second attempt fails too — no penalty to anyone,
// the first error goes to the application, a complaint about both members is one
// run; a dead member of the second attempt with an old history loses it.
func TestPenalty_S5_doubleFailure(t *testing.T) {
	first := &penaltyDialNode{tag: "first", siteErr: E.New("site unreachable"), addr: "server"}
	second := &penaltyDialNode{tag: "second", err: E.New("dead")}
	third := &penaltyDialNode{tag: "third", addr: "server"}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{first, second, third}, map[string]uint16{"first": 10, "second": 20, "third": 90})
	g.history.StoreURLTestHistory("second", &adapter.URLTestHistory{Time: time.Now().Add(-7 * 24 * time.Hour), Delay: 20})
	s, _ := penaltyURLTest(g)
	g.selectedOutboundTCP.Store(first)

	_, err := s.DialContext(context.Background(), N.NetworkTCP, exampleDestination)
	if err == nil || err.Error() != "site unreachable" {
		t.Fatalf("the first error goes to the application, got %v", err)
	}
	if g.penaltyOf("first") != 0 || g.penaltyOf("second") != 0 {
		t.Fatal("no penalty to anyone")
	}
	if third.dials.Load() != 0 {
		t.Fatal("one second attempt only (I9)")
	}
	// The complaint about both: the dead second member loses its history.
	waitUntil(t, func() bool { return g.history.LoadURLTestHistory("second") == nil })
	waitRunsIdle(t, g)
	if g.history.LoadURLTestHistory("first") == nil {
		t.Fatal("the first member answered its probe")
	}
	// Connection 2: the next second attempt goes through third.
	conn, err := s.DialContext(context.Background(), N.NetworkTCP, exampleDestination)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if third.dials.Load() != 1 || g.penaltyOf("first") != 1 {
		t.Fatalf("connection 2 opens through third and gives a penalty: third=%d p=%d", third.dials.Load(), g.penaltyOf("first"))
	}
}

// S5: no other member with history — no second attempt, no penalty.
func TestPenalty_S5_noCandidate(t *testing.T) {
	first := &penaltyDialNode{tag: "first", err: E.New("x")}
	other := &penaltyDialNode{tag: "other", addr: "server"}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{first, other}, map[string]uint16{"first": 10})
	s, _ := penaltyURLTest(g)
	g.selectedOutboundTCP.Store(first)
	if _, err := s.DialContext(context.Background(), N.NetworkTCP, exampleDestination); err == nil {
		t.Fatal("no candidate: the error")
	}
	if other.dials.Load() != 0 || g.penaltyOf("first") != 0 {
		t.Fatal("no second attempt without a candidate with history")
	}
}

// S5: the client that left gets nothing: no attempt, no penalty, no complaint.
func TestPenalty_S5_clientLeft(t *testing.T) {
	for _, dialErr := range []error{context.Canceled, net.ErrClosed} {
		first := &penaltyDialNode{tag: "first", err: dialErr}
		second := &penaltyDialNode{tag: "second", addr: "server"}
		g := newPenaltyTestGroup(t, []*penaltyDialNode{first, second}, map[string]uint16{"first": 10, "second": 50})
		s, _ := penaltyURLTest(g)
		g.selectedOutboundTCP.Store(first)
		if _, err := s.DialContext(context.Background(), N.NetworkTCP, exampleDestination); err == nil {
			t.Fatal("the error")
		}
		if second.dials.Load() != 0 || g.penaltyOf("first") != 0 || g.complaints.last != nil {
			t.Fatalf("%v: the client left — nothing", dialErr)
		}
	}
}

// W4: a delay measurement through the group gets no second attempt and gives no
// penalty; it complains.
func TestPenalty_W4_measureNoSecondAttempt(t *testing.T) {
	first := &penaltyDialNode{tag: "first", err: E.New("x")}
	second := &penaltyDialNode{tag: "second", addr: "server"}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{first, second}, map[string]uint16{"first": 10, "second": 50})
	s, _ := penaltyURLTest(g)
	g.selectedOutboundTCP.Store(first)
	if _, err := s.DialContext(urltest.WithMeasureLx(context.Background()), N.NetworkTCP, exampleDestination); err == nil {
		t.Fatal("a measurement gets the error")
	}
	if second.dials.Load() != 0 || g.penaltyOf("first") != 0 {
		t.Fatal("no second attempt, no penalty")
	}
	waitUntil(t, func() bool { return g.history.LoadURLTestHistory("first") == nil })
	waitRunsIdle(t, g)
}

// S5, W4: a measurement whose own term ran out before the member answered is a
// client leaving — no second attempt, no penalty, no complaint.
func TestPenalty_W4_measureOutOfTime(t *testing.T) {
	first := &penaltyDialNode{tag: "first", err: context.DeadlineExceeded}
	second := &penaltyDialNode{tag: "second", addr: "server"}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{first, second}, map[string]uint16{"first": 10, "second": 50})
	s, _ := penaltyURLTest(g)
	g.selectedOutboundTCP.Store(first)
	ctx, cancel := context.WithDeadline(urltest.WithMeasureLx(context.Background()), time.Now().Add(-time.Second))
	defer cancel()
	if _, err := s.DialContext(ctx, N.NetworkTCP, exampleDestination); err == nil {
		t.Fatal("a measurement gets the error")
	}
	waitRunsIdle(t, g)
	if second.dials.Load() != 0 || g.penaltyOf("first") != 0 {
		t.Fatal("no second attempt, no penalty")
	}
	if g.history.LoadURLTestHistory("first") == nil || g.selectedOutboundTCP.Load() != adapter.Outbound(first) {
		t.Fatal("no complaint: the record and the selection stay")
	}
}

// S6: a UDP listen and a connected UDP open get the second attempt through a
// member declaring UDP, a penalty on success, a complaint.
func TestPenalty_S6_udpSecondAttempt(t *testing.T) {
	first := &penaltyDialNode{tag: "first", udpErr: E.New("udp"), addr: "server"}
	second := &penaltyDialNode{tag: "second", addr: "server"}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{first, second}, map[string]uint16{"first": 10, "second": 50})
	s, closer := penaltyURLTest(g)
	g.selectedOutboundUDP.Store(first)

	packetConn, err := s.ListenPacket(context.Background(), exampleDestination)
	if err != nil {
		t.Fatal("the second attempt carries the listen: ", err)
	}
	packetConn.Close()
	conn, err := s.DialContext(context.Background(), N.NetworkUDP, exampleDestination)
	if err != nil {
		t.Fatal("the second attempt carries the connected UDP open: ", err)
	}
	conn.Close()
	if second.dials.Load() != 2 || g.penaltyOf("first") != 2 {
		t.Fatalf("two second attempts, two penalties: dials=%d p=%d", second.dials.Load(), g.penaltyOf("first"))
	}
	if g.selectedOutboundUDP.Load() != adapter.Outbound(first) || closer.closed.Load() {
		t.Fatal("the UDP selection stays")
	}
	waitRunsIdle(t, g)
	if g.history.LoadURLTestHistory("first") == nil {
		t.Fatal("first answers its TCP probe: its history stays (U1)")
	}
}

// --- S8, S11 ------------------------------------------------------------------------

// S8, I13: the third penalty makes the selected member bad: the selection of every
// network that holds it moves by S2 at once, without Interrupt; the member comes
// back by the final choice of a run once its penalties melted.
func TestPenalty_S8_badMemberLeftWithoutInterrupt(t *testing.T) {
	a := &penaltyDialNode{tag: "a", siteErr: E.New("site"), addr: "server"}
	b := &penaltyDialNode{tag: "b", addr: "server"}
	c := &penaltyDialNode{tag: "c", addr: "server"}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{a, b, c}, map[string]uint16{"a": 10, "b": 50, "c": 90})
	s, closer := penaltyURLTest(g)
	g.selectedOutboundTCP.Store(a)
	g.selectedOutboundUDP.Store(a)
	for i := 1; i <= penaltyBad; i++ {
		conn, err := s.DialContext(context.Background(), N.NetworkTCP, exampleDestination)
		if err != nil {
			t.Fatal(err)
		}
		conn.Close()
		if i < penaltyBad && g.selectedOutboundTCP.Load() != adapter.Outbound(a) {
			t.Fatalf("penalty %d: a is still good, the selection stays", i)
		}
	}
	if g.selectedOutboundTCP.Load() != adapter.Outbound(b) || g.selectedOutboundUDP.Load() != adapter.Outbound(b) {
		t.Fatal("a bad: both selections move to b")
	}
	if closer.closed.Load() {
		t.Fatal("the move off a bad member does not interrupt (I13)")
	}
	waitRunsIdle(t, g)
	// The penalties melt: three intervals later a is good again and the final
	// choice of a run brings it back.
	g.penalties.access.Lock()
	g.penalties.entries["a"].last -= int64(3 * g.interval)
	g.penalties.access.Unlock()
	if g.penaltyOf("a") != 0 {
		t.Fatalf("melted: got %d", g.penaltyOf("a"))
	}
	for tag, delay := range map[string]uint16{"a": 10, "b": 80, "c": 90} {
		g.history.StoreURLTestHistory(tag, &adapter.URLTestHistory{Time: time.Now(), Delay: delay})
	}
	g.performSelectionUpdate(false)
	if g.selectedOutboundTCP.Load() != adapter.Outbound(a) {
		t.Fatal("a returns by S2 at the end of a run")
	}
}

// S11: every member with history bad — the penalties are reset and a forced run
// goes; the next one not before G_valve from the end of the previous one.
func TestPenalty_S11_valve(t *testing.T) {
	a := &penaltyDialNode{tag: "a"}
	b := &penaltyDialNode{tag: "b"}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{a, b}, map[string]uint16{"a": 10, "b": 50})
	g.checking.Store(true) // the forced run is a no-op
	now := time.Now()
	for i := 0; i < penaltyBad; i++ {
		g.penaltyAddAt("a", now)
	}
	if g.maybeForceRetest() {
		t.Fatal("b is good: no valve")
	}
	for i := 0; i < penaltyBad; i++ {
		g.penaltyAddAt("b", now)
	}
	if !g.maybeForceRetest() {
		t.Fatal("every member bad: the valve fires")
	}
	if g.penaltyOf("a") != 0 || g.penaltyOf("b") != 0 {
		t.Fatal("the valve resets the penalties of the group")
	}
	waitUntil(t, func() bool { return !g.forcedRetestRunning.Load() && !g.lastForcedRetest.Load().IsZero() })
	for i := 0; i < penaltyBad; i++ {
		g.penaltyAddAt("a", now)
		g.penaltyAddAt("b", now)
	}
	if g.maybeForceRetest() {
		t.Fatal("not before G_valve from the end of the previous run")
	}
	g.lastForcedRetest.Store(time.Now().Add(-penaltyForcedRetestGap - time.Second))
	if !g.maybeForceRetest() {
		t.Fatal("after G_valve the valve fires again")
	}
	waitUntil(t, func() bool { return !g.forcedRetestRunning.Load() })
}

// S11 through the connections, scenario 36: [A, B] both bad by their penalties.
func TestPenalty_S11_scenario36(t *testing.T) {
	a := &penaltyDialNode{tag: "a", err: E.New("site")}
	b := &penaltyDialNode{tag: "b", err: E.New("site")}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{a, b}, map[string]uint16{"a": 10, "b": 50})
	g.checking.Store(true)
	now := time.Now()
	for i := 0; i < penaltyBad; i++ {
		g.penaltyAddAt("b", now)
	}
	g.penaltyAddAt("a", now)
	g.penaltyAddAt("a", now)
	g.penalize(a, b, exampleDestination) // the third penalty of a
	if g.penaltyOf("a") != 0 || g.penaltyOf("b") != 0 {
		t.Fatal("the valve reset the penalties")
	}
	waitUntil(t, func() bool { return !g.forcedRetestRunning.Load() })
}

// The dial path picks while a selection update and S8 write the selection;
// meaningful under -race.
func TestSelectedOutboundConcurrentPickAndMove(t *testing.T) {
	a := &penaltyDialNode{tag: "a", addr: "server"}
	b := &penaltyDialNode{tag: "b", addr: "server"}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{a, b}, map[string]uint16{"a": 10, "b": 20})
	g.setSelectedTCPLx(a)

	var wg sync.WaitGroup
	var stop atomic.Bool
	wg.Add(4)
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			_ = g.pickForDialNode(N.NetworkTCP)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200 && !stop.Load(); i++ {
			g.penaltyAddAt("a", time.Now())
			g.leaveBad("a", penaltyBad)
			g.penaltyResetAll()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			g.setSelectedTCPLx(a)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			g.performSelectionUpdate(false)
			_ = g.holdHeld()
		}
	}()
	wg.Wait()
}

// lx:end SPEC 168
