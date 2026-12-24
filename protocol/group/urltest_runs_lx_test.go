// lx:begin SPEC 168 tests of the runs and of the members that are groups

package group

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// The tests of the package ask for forced runs one after another and expect every
// one to probe: the reuse of R3 is off unless a test turns it on.
func TestMain(m *testing.M) {
	forcedReuse = 0
	os.Exit(m.Run())
}

func withForcedReuse(t *testing.T, reuse time.Duration) {
	t.Helper()
	previous := forcedReuse
	forcedReuse = reuse
	t.Cleanup(func() { forcedReuse = previous })
}

// fakeSelector is a group that is not a urltest: one request through it goes to
// its selected member.
type fakeSelector struct {
	adapter.Outbound
	tag      string
	members  []*failoverNode
	selected *failoverNode
}

func (s *fakeSelector) Type() string           { return C.TypeSelector }
func (s *fakeSelector) Tag() string            { return s.tag }
func (s *fakeSelector) Network() []string      { return []string{N.NetworkTCP, N.NetworkUDP} }
func (s *fakeSelector) Dependencies() []string { return nil }
func (s *fakeSelector) All() []string {
	tags := make([]string, 0, len(s.members))
	for _, member := range s.members {
		tags = append(tags, member.tag)
	}
	return tags
}
func (s *fakeSelector) Selected(network string) adapter.Outbound { return s.selected }
func (s *fakeSelector) AttachConnection(closer io.Closer) func() { return func() {} }
func (s *fakeSelector) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	return s.selected.DialContext(ctx, network, destination)
}

// groupOver builds a fastest group over members that share the test server of
// base; the members that are nodes are registered in its manager.
func groupOver(t *testing.T, base *URLTestGroup, members ...adapter.Outbound) *URLTestGroup {
	t.Helper()
	return &URLTestGroup{
		ctx:            base.ctx,
		outbound:       base.outbound,
		logger:         base.logger,
		outbounds:      members,
		link:           base.link,
		interval:       base.interval,
		tolerance:      base.tolerance,
		history:        base.history,
		interruptGroup: base.interruptGroup,
	}
}

// R3 — a forced run asked for within the reuse age of the previous one probes
// nothing and returns its result (scenario 20).
func TestRuns_R3_forcedResultReused(t *testing.T) { onFakeClock(t, testRuns_R3_forcedResultReused) }

func testRuns_R3_forcedResultReused(t *testing.T) {
	withForcedReuse(t, 5*time.Second)
	a := newFailoverNode("a", 0)
	g := newFailoverTestGroup(t, a)
	g.policy = nil
	first, _ := g.runLx(context.Background(), true)
	second, _ := g.runLx(context.Background(), true)
	assertDials(t, a, 1)
	if _, ok := first["a"]; !ok {
		t.Fatalf("the first forced run must probe a: %v", first)
	}
	if _, ok := second["a"]; !ok {
		t.Fatalf("the second forced run must return the result of the first: %v", second)
	}
}

// R1 — a forced run asked for while one is in flight joins it: one probe, the
// same result for both (scenario 17).
func TestRuns_R1_forcedJoinsForced(t *testing.T) { onFakeClock(t, testRuns_R1_forcedJoinsForced) }

func testRuns_R1_forcedJoinsForced(t *testing.T) {
	a := newFailoverNode("a", 150*time.Millisecond)
	g := newFailoverTestGroup(t, a)
	g.policy = nil
	var wait sync.WaitGroup
	results := make([]map[string]uint16, 3)
	for i := range results {
		wait.Add(1)
		go func() {
			defer wait.Done()
			results[i], _ = g.runLx(context.Background(), true)
		}()
		time.Sleep(20 * time.Millisecond)
	}
	wait.Wait()
	assertDials(t, a, 1)
	for i, result := range results {
		if _, ok := result["a"]; !ok {
			t.Fatalf("request %d did not get the result of the run: %v", i, result)
		}
	}
}

// R2, R4 — a forced run waits for a scheduled one and then runs; a tick that
// finds a run in flight is skipped.
func TestRuns_R2_R4_forcedAfterScheduled(t *testing.T) {
	onFakeClock(t, testRuns_R2_R4_forcedAfterScheduled)
}

func testRuns_R2_R4_forcedAfterScheduled(t *testing.T) {
	a := newFailoverNode("a", 150*time.Millisecond)
	g := newFailoverTestGroup(t, a)
	g.policy = nil
	scheduled := make(chan struct{})
	go func() {
		g.runLx(context.Background(), false)
		close(scheduled)
	}()
	time.Sleep(30 * time.Millisecond)
	if skipped, _ := g.runLx(context.Background(), false); len(skipped) != 0 {
		t.Fatalf("a tick during a run must be skipped: %v", skipped)
	}
	result, _ := g.runLx(context.Background(), true)
	<-scheduled
	assertDials(t, a, 2) // the scheduled run and the forced one after it
	if _, ok := result["a"]; !ok {
		t.Fatalf("the forced run after the scheduled one must probe a: %v", result)
	}
}

// R5 — the wait ends with the request.
func TestRuns_R5_waitEndsWithRequest(t *testing.T) { onFakeClock(t, testRuns_R5_waitEndsWithRequest) }

func testRuns_R5_waitEndsWithRequest(t *testing.T) {
	a := newFailoverNode("a", 300*time.Millisecond)
	g := newFailoverTestGroup(t, a)
	g.policy = nil
	go g.runLx(context.Background(), true)
	time.Sleep(30 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	started := time.Now()
	g.runLx(ctx, true)
	if waited := time.Since(started); waited > 200*time.Millisecond {
		t.Fatalf("the wait outlived its request: %v", waited)
	}
}

// G3 — a selector in the list is not expanded: one request through its selected
// member, in a scheduled run and in a forced one (scenario 18).
func TestRuns_G3_selectorNotExpanded(t *testing.T) { onFakeClock(t, testRuns_G3_selectorNotExpanded) }

func testRuns_G3_selectorNotExpanded(t *testing.T) {
	s1 := newFailoverNode("s1", 0)
	s2 := newFailoverNode("s2", 0)
	s3 := newFailoverNode("s3", 0)
	x := newFailoverNode("x", 0)
	base := newFailoverTestGroup(t, s1, s2, s3, x)
	selector := &fakeSelector{tag: "sel", members: []*failoverNode{s1, s2, s3}, selected: s2}
	g := groupOver(t, base, selector, x)

	if _, err := g.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	assertDials(t, s2, 1)
	assertDials(t, s1, 0)
	assertDials(t, s3, 0)
	assertDials(t, x, 1)
	if g.history.LoadURLTestHistory("s2") == nil {
		t.Fatal("the request through the selector must write the history of its selected member")
	}

	resetDials(s1, s2, s3, x)
	result, _ := g.urlTest(context.Background(), true)
	assertDials(t, s2, 1)
	assertDials(t, s1, 0)
	assertDials(t, s3, 0)
	if _, ok := result["sel"]; !ok {
		t.Fatalf("the result must carry the delay of the selector: %v", result)
	}
}

// G1, G2 — a urltest member gets one request through it in a scheduled run, and
// runs its own forced run when a forced run reaches it (scenarios 16, 19).
func TestRuns_G1_G2_nestedURLTest(t *testing.T) { onFakeClock(t, testRuns_G1_G2_nestedURLTest) }

func testRuns_G1_G2_nestedURLTest(t *testing.T) {
	g1 := newFailoverNode("g1", 5*time.Millisecond)
	g2 := newFailoverNode("g2", 120*time.Millisecond)
	x := newFailoverNode("x", 0)
	base := newFailoverTestGroup(t, g1, g2, x)
	inner := groupOver(t, base, g1, g2)
	nested := &URLTest{
		Adapter:  outbound.NewAdapter(C.TypeURLTest, "inner", []string{N.NetworkTCP, N.NetworkUDP}, nil),
		ctx:      context.Background(),
		outbound: base.outbound,
		logger:   log.NewNOPFactory().NewLogger("test"),
		group:    inner,
	}
	parent := groupOver(t, base, nested, x)

	// G1: the scheduled run of the parent sends one request through the member; the
	// member's own run does not start, its second node gets nothing.
	if _, err := parent.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	assertDials(t, g1, 1)
	assertDials(t, g2, 0)
	assertDials(t, x, 1)
	if base.history.LoadURLTestHistory("g1") == nil {
		t.Fatal("the request through the member must write the history of its leaf")
	}

	// G2: the forced run of the parent reaches the member — its own forced run
	// probes both of its nodes.
	resetDials(g1, g2, x)
	if _, err := parent.urlTest(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	assertDials(t, g1, 1)
	assertDials(t, g2, 1)
}

// G2 — a forced run of failover does not reach the urltest member below the
// first live one: its nodes get no probe (scenario 15, the parent's side).
func TestRuns_G2_cascadeOnlyWhereThePolicyReached(t *testing.T) {
	onFakeClock(t, testRuns_G2_cascadeOnlyWhereThePolicyReached)
}

func testRuns_G2_cascadeOnlyWhereThePolicyReached(t *testing.T) {
	a := newFailoverNode("a", 0)
	g1 := newFailoverNode("g1", 0)
	g2 := newFailoverNode("g2", 0)
	base := newFailoverTestGroup(t, a, g1, g2)
	inner := groupOver(t, base, g1, g2)
	nested := &URLTest{
		Adapter:  outbound.NewAdapter(C.TypeURLTest, "inner", []string{N.NetworkTCP, N.NetworkUDP}, nil),
		ctx:      context.Background(),
		outbound: base.outbound,
		logger:   log.NewNOPFactory().NewLogger("test"),
		group:    inner,
	}
	parent := groupOver(t, base, a, nested)
	parent.policy = &orderedPolicy{g: parent, confirm: 30 * time.Millisecond}
	if _, err := parent.urlTest(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	assertDials(t, a, 1)
	assertDials(t, g1, 0)
	assertDials(t, g2, 0)

	// The first member died: the walk reaches the urltest member, which runs its
	// own forced run, and the parent takes it (scenario 16).
	a.setErr(context.DeadlineExceeded)
	if _, err := parent.urlTest(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if selected := parent.selectedOutboundTCP.Load(); selected == nil || selected.Tag() != "inner" {
		t.Fatalf("the parent must move to the urltest member, got %v", selected)
	}
	if g1.dials.Load() == 0 || g2.dials.Load() == 0 {
		t.Fatal("the forced run that reached the member must run the member's own forced run")
	}
}

// newNestedURLTest wraps a group as a urltest member of another one.
func newNestedURLTest(base *URLTestGroup, tag string, inner *URLTestGroup) *URLTest {
	return &URLTest{
		Adapter:  outbound.NewAdapter(C.TypeURLTest, tag, []string{N.NetworkTCP, N.NetworkUDP}, nil),
		ctx:      context.Background(),
		outbound: base.outbound,
		logger:   log.NewNOPFactory().NewLogger("test"),
		group:    inner,
	}
}

// G1 — a request through a urltest member that failed erases the history of the
// node the member pointed at before the request, not of the node it re-selected
// meanwhile: the live second node keeps its record.
func TestRuns_G1_failedRequestErasesTheLeafBefore(t *testing.T) {
	onFakeClock(t, testRuns_G1_failedRequestErasesTheLeafBefore)
}

func testRuns_G1_failedRequestErasesTheLeafBefore(t *testing.T) {
	g1 := newFailoverNode("g1", 5*time.Millisecond)
	g2 := newFailoverNode("g2", 120*time.Millisecond)
	base := newFailoverTestGroup(t, g1, g2)
	inner := groupOver(t, base, g1, g2)
	if _, err := inner.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	assertSelected(t, inner, N.NetworkTCP, g1)
	parent := groupOver(t, base, newNestedURLTest(base, "inner", inner))

	// g1 now fails with an error that is not a dead path: the member erases its
	// record and re-selects g2 inside the very request of the parent.
	g1.setErr(errors.New("tls: handshake failure"))
	ageHistory(inner)
	if _, err := parent.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if base.history.LoadURLTestHistory("g2") == nil {
		t.Fatal("the failed request through the member erased the history of its live node")
	}
	if base.history.LoadURLTestHistory("g1") != nil {
		t.Fatal("the node the request failed through must lose its history")
	}
}

// G1 — the walk of a scheduled failover run that reaches a urltest member sends
// one request through it: the member's own forced run does not start.
func TestRuns_G1_scheduledWalkSendsOneRequest(t *testing.T) {
	onFakeClock(t, testRuns_G1_scheduledWalkSendsOneRequest)
}

func testRuns_G1_scheduledWalkSendsOneRequest(t *testing.T) {
	a := newFailoverNode("a", 0)
	g1 := newFailoverNode("g1", 0)
	g2 := newFailoverNode("g2", 0)
	base := newFailoverTestGroup(t, a, g1, g2)
	inner := groupOver(t, base, g1, g2)
	parent := groupOver(t, base, a, newNestedURLTest(base, "inner", inner))
	parent.policy = &orderedPolicy{g: parent, confirm: 30 * time.Millisecond}
	a.setErr(context.DeadlineExceeded)
	if _, err := parent.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if selected := parent.selectedOutboundTCP.Load(); selected == nil || selected.Tag() != "inner" {
		t.Fatalf("the walk must take the urltest member, got %v", selected)
	}
	assertDials(t, g1, 1)
	assertDials(t, g2, 0)
}

// lx:end SPEC 168
