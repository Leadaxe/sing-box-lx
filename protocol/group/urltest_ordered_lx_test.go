// lx:begin SPEC 168 ordered failover tests

package group

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// newOrderedTestGroup is a failover group over nodes with a short confirmation
// pause. Complaints are not limited by earlier tests: every group is new.
func newOrderedTestGroup(t *testing.T, nodes ...*failoverNode) (*URLTestGroup, *orderedPolicy) {
	t.Helper()
	g := newFailoverTestGroup(t, nodes...)
	policy := &orderedPolicy{g: g, confirm: 30 * time.Millisecond, wait: 300 * time.Millisecond, step: 100 * time.Millisecond}
	g.policy = policy
	return g, policy
}

func forced(t *testing.T, g *URLTestGroup) {
	t.Helper()
	if _, err := g.urlTest(context.Background(), true); err != nil {
		t.Fatal(err)
	}
}

func assertOrdered(t *testing.T, g *URLTestGroup, want *failoverNode) {
	t.Helper()
	assertSelected(t, g, N.NetworkTCP, want)
	assertSelected(t, g, N.NetworkUDP, want)
}

// muteComplaints spends the complaint limits of the members, so that a test of
// the retry does not race a run started by the complaint.
func muteComplaints(g *URLTestGroup) {
	for _, member := range g.outbounds {
		g.complaints.claim(member.Tag(), N.NetworkTCP, time.Now())
		g.complaints.claim(member.Tag(), N.NetworkUDP, time.Now())
	}
}

// F1 — before the first run a connection takes the first member of the list,
// whatever the delays (scenario 1).
func TestOrdered_F1_firstMemberBeforeFirstRun(t *testing.T) {
	onFakeClock(t, testOrdered_F1_firstMemberBeforeFirstRun)
}

func testOrdered_F1_firstMemberBeforeFirstRun(t *testing.T) {
	a := newFailoverNode("a", 60*time.Millisecond)
	b := newFailoverNode("b", 0)
	g, policy := newOrderedTestGroup(t, a, b)
	picked, _ := policy.pick(context.Background(), N.NetworkTCP, M.Socksaddr{})
	if picked.Tag() != "a" {
		t.Fatalf("before the first run the pick must be the first member, got %s", picked.Tag())
	}
	tick(t, g)
	assertOrdered(t, g, a) // slower than b, and still the selection: order, not speed
}

// F2, F3 — a run probes the selected member and the members above it; the members
// below get no probe while it lives (scenario 2).
func TestOrdered_F2_probesCurrentAndAboveOnly(t *testing.T) {
	onFakeClock(t, testOrdered_F2_probesCurrentAndAboveOnly)
}

func testOrdered_F2_probesCurrentAndAboveOnly(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	c := newFailoverNode("c", 0)
	g, _ := newOrderedTestGroup(t, a, b, c)
	tick(t, g)
	assertOrdered(t, g, a)
	assertDials(t, a, 1)
	assertDials(t, b, 0)
	assertDials(t, c, 0)
}

// F6 — the selected member is dead: the walk probes the members below one at a
// time and stops at the first answer (scenarios 3, 4).
func TestOrdered_F6_walkDownStopsAtFirstAnswer(t *testing.T) {
	onFakeClock(t, testOrdered_F6_walkDownStopsAtFirstAnswer)
}

func testOrdered_F6_walkDownStopsAtFirstAnswer(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	c := newFailoverNode("c", 0)
	d := newFailoverNode("d", 0)
	g, _ := newOrderedTestGroup(t, a, b, c, d)
	tick(t, g)
	a.setErr(errors.New("dead"))
	b.setErr(errors.New("dead"))
	resetDials(a, b, c, d)
	tick(t, g)
	assertOrdered(t, g, c)
	assertDials(t, a, 1)
	assertDials(t, b, 1)
	assertDials(t, c, 1)
	assertDials(t, d, 0)

	// The next run probes c and the members above it, d still gets nothing.
	resetDials(a, b, c, d)
	tick(t, g)
	assertOrdered(t, g, c)
	assertDials(t, a, 1)
	assertDials(t, b, 1)
	assertDials(t, c, 1)
	assertDials(t, d, 0)
}

// F4 — a member above answered: it is probed again after the pause, and the group
// moves to the topmost member that answered twice (scenario 5).
func TestOrdered_F4_returnAfterTwoAnswers(t *testing.T) {
	onFakeClock(t, testOrdered_F4_returnAfterTwoAnswers)
}

func testOrdered_F4_returnAfterTwoAnswers(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	c := newFailoverNode("c", 0)
	g, _ := newOrderedTestGroup(t, a, b, c)
	a.setErr(errors.New("dead"))
	b.setErr(errors.New("dead"))
	tick(t, g)
	assertOrdered(t, g, c)

	b.setErr(nil)
	resetDials(a, b, c)
	tick(t, g)
	assertOrdered(t, g, b)
	assertDials(t, b, 2) // the probe of the run and the confirmation
	assertDials(t, a, 1)
	assertDials(t, c, 1)

	a.setErr(nil)
	tick(t, g)
	assertOrdered(t, g, a)
}

// F4 — one answer of a member above is not enough: it fails the confirmation and
// the selection stays (scenario 6).
func TestOrdered_F4_singleAnswerDoesNotReturn(t *testing.T) {
	onFakeClock(t, testOrdered_F4_singleAnswerDoesNotReturn)
}

func testOrdered_F4_singleAnswerDoesNotReturn(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	g, policy := newOrderedTestGroup(t, a, b)
	policy.confirm = 300 * time.Millisecond
	a.setErr(errors.New("dead"))
	tick(t, g)
	assertOrdered(t, g, b)

	a.setErr(nil)
	timer := time.AfterFunc(100*time.Millisecond, func() { a.setErr(errors.New("dead again")) })
	defer timer.Stop()
	tick(t, g)
	assertOrdered(t, g, b)
}

// F5 — the selected member is dead and a member above answered: the group takes
// it without the confirmation (scenario 7).
func TestOrdered_F5_currentDeadTakesUpperAtOnce(t *testing.T) {
	onFakeClock(t, testOrdered_F5_currentDeadTakesUpperAtOnce)
}

func testOrdered_F5_currentDeadTakesUpperAtOnce(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	g, _ := newOrderedTestGroup(t, a, b)
	a.setErr(errors.New("dead"))
	tick(t, g)
	assertOrdered(t, g, b)

	a.setErr(nil)
	b.setErr(errors.New("dead"))
	resetDials(a, b)
	tick(t, g)
	assertOrdered(t, g, a)
	assertDials(t, a, 1)
}

// F7 — nobody answered: the selection is the first member; the next run walks the
// whole list again and finds the lower member that came back (scenario 8).
func TestOrdered_F7_nobodyThenLowerComesBack(t *testing.T) {
	onFakeClock(t, testOrdered_F7_nobodyThenLowerComesBack)
}

func testOrdered_F7_nobodyThenLowerComesBack(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	c := newFailoverNode("c", 0)
	g, _ := newOrderedTestGroup(t, a, b, c)
	for _, node := range []*failoverNode{a, b, c} {
		node.setErr(errors.New("dead"))
	}
	tick(t, g)
	assertOrdered(t, g, a)

	c.setErr(nil)
	tick(t, g)
	assertOrdered(t, g, c)
}

// F2 — a forced run is the same walk: the members below the first live one get no
// probe, fresh history or not.
func TestOrdered_F2_forcedRunDoesNotProbeBelow(t *testing.T) {
	onFakeClock(t, testOrdered_F2_forcedRunDoesNotProbeBelow)
}

func testOrdered_F2_forcedRunDoesNotProbeBelow(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	c := newFailoverNode("c", 0)
	g, _ := newOrderedTestGroup(t, a, b, c)
	tick(t, g)
	resetDials(a, b, c)
	forced(t, g)
	assertOrdered(t, g, a)
	assertDials(t, a, 1) // probed again although its history is fresh
	assertDials(t, b, 0)
	assertDials(t, c, 0)
}

// F8 — a TCP connection that did not open is opened once through the next member,
// whatever the error; the selection and the history of the selected member stay
// (scenarios 9, 10, 12).
func TestOrdered_F8_retryViaNextSelectionStays(t *testing.T) {
	onFakeClock(t, testOrdered_F8_retryViaNextSelectionStays)
}

func testOrdered_F8_retryViaNextSelectionStays(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	c := newFailoverNode("c", 0)
	g, policy := newOrderedTestGroup(t, a, b, c)
	tick(t, g)
	muteComplaints(g)
	resetDials(a, b, c)

	for _, err := range []error{context.DeadlineExceeded, errors.New("tls: handshake failure")} {
		conn, ok := policy.dialFailed(context.Background(), N.NetworkTCP, M.Socksaddr{}, a, err, rrPick{})
		if !ok {
			t.Fatalf("a connection that did not open must be retried through the next member (%v)", err)
		}
		conn.Close()
	}
	assertDials(t, b, 2)
	assertDials(t, c, 0)
	assertOrdered(t, g, a)
	if g.history.LoadURLTestHistory("a") == nil {
		t.Fatal("an error of a connection must not erase the history of the member")
	}
	if policy.erasesOnDialError(context.Background(), N.NetworkTCP) || policy.erasesOnDialError(context.Background(), N.NetworkUDP) {
		t.Fatal("failover erases no history on an error of a connection")
	}

	// The retry failed too: the error goes to the application, nothing moves.
	b.setErr(context.DeadlineExceeded)
	if _, ok := policy.dialFailed(context.Background(), N.NetworkTCP, M.Socksaddr{}, a, context.DeadlineExceeded, rrPick{}); ok {
		t.Fatal("a failed retry must return the first error")
	}
	assertOrdered(t, g, a)
}

// F8 — a cancel of the client and a UDP open get no retry.
func TestOrdered_F8_noRetryForCancelAndUDP(t *testing.T) {
	onFakeClock(t, testOrdered_F8_noRetryForCancelAndUDP)
}

func testOrdered_F8_noRetryForCancelAndUDP(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	g, policy := newOrderedTestGroup(t, a, b)
	tick(t, g)
	muteComplaints(g)
	resetDials(a, b)
	if _, ok := policy.dialFailed(context.Background(), N.NetworkTCP, M.Socksaddr{}, a, context.Canceled, rrPick{}); ok {
		t.Fatal("a cancel of the client must not be retried")
	}
	if _, ok := policy.dialFailed(context.Background(), N.NetworkUDP, M.Socksaddr{}, a, context.DeadlineExceeded, rrPick{}); ok {
		t.Fatal("a UDP open must not be retried")
	}
	assertDials(t, b, 0)
}

// F9 — a complaint about the selected member starts a run: a dead member is left
// by the walk (scenario 9), a live one stays (scenario 10).
func TestOrdered_F9_complaintStartsRun(t *testing.T) {
	onFakeClock(t, testOrdered_F9_complaintStartsRun)
}

func testOrdered_F9_complaintStartsRun(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	g, policy := newOrderedTestGroup(t, a, b)
	tick(t, g)
	assertOrdered(t, g, a)

	a.setErr(errors.New("dead"))
	policy.dialFailed(context.Background(), N.NetworkTCP, M.Socksaddr{}, a, errors.New("tls: handshake failure"), rrPick{})
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if selected := g.selectedOutboundTCP.Load(); selected != nil && selected.Tag() == "b" && !g.checking.Load() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	assertOrdered(t, g, b)
}

// F9, U3 — by complaints of one kind a member is probed once per gap; the kinds
// and the members are counted apart.
func TestComplaint_U3_F9_limits(t *testing.T) {
	var limits complaintLimits
	now := time.Now()
	if !limits.claim("a", N.NetworkTCP, now) {
		t.Fatal("the first complaint must start a probe")
	}
	if limits.claim("a", N.NetworkTCP, now.Add(complaintGapTCP-time.Second)) {
		t.Fatal("a TCP complaint inside the gap must start nothing")
	}
	if !limits.claim("a", N.NetworkTCP, now.Add(complaintGapTCP+time.Second)) {
		t.Fatal("a TCP complaint after the gap must start a probe")
	}
	if !limits.claim("a", N.NetworkUDP, now) || !limits.claim("b", N.NetworkTCP, now) {
		t.Fatal("another kind and another member have their own limit")
	}
	if limits.claim("a", N.NetworkUDP, now.Add(complaintGapUDP-time.Second)) {
		t.Fatal("a UDP complaint inside the gap must start nothing")
	}
	if !limits.claim("a", N.NetworkUDP, now.Add(complaintGapUDP+time.Second)) {
		t.Fatal("a UDP complaint after the gap must start a probe")
	}
}

// I1, F11 — one member for both networks, also when it cannot open UDP; the open
// is refused before the node is asked (U2, scenario 13).
func TestOrdered_F11_U2_memberWithoutUDP(t *testing.T) {
	onFakeClock(t, testOrdered_F11_U2_memberWithoutUDP)
}

func testOrdered_F11_U2_memberWithoutUDP(t *testing.T) {
	a := newFailoverNode("a", 0, N.NetworkTCP)
	b := newFailoverNode("b", 0)
	g, policy := newOrderedTestGroup(t, a, b)
	tick(t, g)
	assertOrdered(t, g, a)
	picked, _ := policy.pick(context.Background(), N.NetworkUDP, M.Socksaddr{})
	if picked.Tag() != "a" {
		t.Fatalf("UDP must take the selected member, got %s", picked.Tag())
	}
	s := &URLTest{logger: logger.NOP()}
	resetDials(a, b)
	if _, _, err := s.dialStartLx(context.Background(), N.NetworkUDP, picked, &rrPick{}); err == nil {
		t.Fatal("a UDP open through a member without UDP must be refused")
	}
	assertDials(t, a, 0)
	assertOrdered(t, g, a)
}

// U1, I8 — in fastest an error of an open, UDP or TCP, erases no history.
func TestFastest_U1_I8_openErrorErasesNothing(t *testing.T) {
	onFakeClock(t, testFastest_U1_I8_openErrorErasesNothing)
}

func testFastest_U1_I8_openErrorErasesNothing(t *testing.T) {
	g := newFailoverTestGroup(t, newFailoverNode("a", 0))
	g.policy = nil
	policy := g.pol()
	if policy.erasesOnDialError(context.Background(), N.NetworkUDP) {
		t.Fatal("an error of a UDP open must not erase the history")
	}
	if policy.erasesOnDialError(context.Background(), N.NetworkTCP) {
		t.Fatal("an error of a TCP open must not erase the history (I8)")
	}
	if _, ok := policy.(complainer); !ok {
		t.Fatal("fastest must answer a complaint")
	}
}

// U1 — the run of a complaint in fastest probes the member; a dead one loses its
// history and the selection (scenario 23).
func TestFastest_U1_complaintRunMovesSelection(t *testing.T) {
	onFakeClock(t, testFastest_U1_complaintRunMovesSelection)
}

func testFastest_U1_complaintRunMovesSelection(t *testing.T) {
	a := newFailoverNode("a", 5*time.Millisecond)
	b := newFailoverNode("b", 120*time.Millisecond)
	g := newFailoverTestGroup(t, a, b)
	g.policy = nil
	if _, err := g.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	assertSelected(t, g, N.NetworkUDP, a)
	a.setErr(errors.New("dead"))
	g.pol().(complainer).complaintRun(context.Background(), a)
	assertSelected(t, g, N.NetworkUDP, b)
}

// SPEC 168 §5 — the names of the modes: the former ones resolve to the current.
func TestMode_namesAndFormerNames(t *testing.T) {
	for _, tc := range []struct {
		option string
		mode   string
		former bool
	}{
		{"", C.URLTestModeFastest, false},
		{"fastest", C.URLTestModeFastest, false},
		{"balancer", C.URLTestModeBalancer, false},
		{"failover", C.URLTestModeFailover, false},
		{"least_test", C.URLTestModeFastest, true},
		{"round_robin", C.URLTestModeBalancer, true},
	} {
		mode, former, err := urltestMode(tc.option)
		if err != nil || mode != tc.mode || former != tc.former {
			t.Fatalf("mode %q: got %q former=%v err=%v", tc.option, mode, former, err)
		}
	}
	if _, _, err := urltestMode("bogus"); err == nil {
		t.Fatal("an unknown mode must fail")
	}
	outbound, err := NewURLTest(context.Background(), nil, logger.NOP(), "g", option.URLTestOutboundOptions{
		Outbounds: []option.OutboundReference{{Tag: "a"}, {Tag: "b"}},
		Mode:      C.URLTestModeFailover,
	})
	if err != nil {
		t.Fatal(err)
	}
	group := outbound.(*URLTest)
	if !group.ordered || group.hold || group.Mode() != C.URLTestModeFailover {
		t.Fatalf("mode: failover must be the ordered policy: ordered=%v hold=%v mode=%s", group.ordered, group.hold, group.Mode())
	}
	if _, isOrdered := group.newModePolicy(nil).(*orderedPolicy); !isOrdered {
		t.Fatal("mode: failover must build the ordered policy")
	}
}

// SPEC 168 §5 — tolerance is a number or false; true is an error; false survives
// a marshal and comes back as the hold.
func TestTolerance_numberOrFalse(t *testing.T) {
	decode := func(content string) (option.URLTestOutboundOptions, error) {
		var options option.URLTestOutboundOptions
		err := json.UnmarshalContextDisallowUnknownFields(context.Background(), []byte(content), &options)
		return options, err
	}
	options, err := decode(`{"outbounds":["a"],"tolerance":false}`)
	if err != nil || !options.Tolerance.Hold() || options.Tolerance.Milliseconds() != 0 {
		t.Fatalf("tolerance: false must be the hold: %+v, %v", options.Tolerance, err)
	}
	encoded, err := json.Marshal(options)
	if err != nil {
		t.Fatal(err)
	}
	again, err := decode(string(encoded))
	if err != nil || !again.Tolerance.Hold() {
		t.Fatalf("tolerance: false must survive a marshal: %s, %v", encoded, err)
	}
	options, err = decode(`{"outbounds":["a"],"tolerance":120}`)
	if err != nil || options.Tolerance.Hold() || options.Tolerance.Milliseconds() != 120 {
		t.Fatalf("tolerance: 120: %+v, %v", options.Tolerance, err)
	}
	options, err = decode(`{"outbounds":["a"]}`)
	if err != nil || options.Tolerance != nil || options.Tolerance.Hold() || options.Tolerance.Milliseconds() != 0 {
		t.Fatalf("an absent tolerance: %+v, %v", options.Tolerance, err)
	}
	if _, err = decode(`{"outbounds":["a"],"tolerance":true}`); err == nil {
		t.Fatal("tolerance: true must be rejected")
	}
}

// H4 — the held node is kept however slowly it answers (scenario 21).
func TestHold_H4_slowNodeIsKept(t *testing.T) { onFakeClock(t, testHold_H4_slowNodeIsKept) }

func testHold_H4_slowNodeIsKept(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 30*time.Millisecond)
	g := newFailoverTestGroup(t, a, b)
	if _, err := g.urlTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	assertSelected(t, g, N.NetworkTCP, a)
	// a now answers nine times slower than b's last delay.
	g.history.StoreURLTestHistory("b", &adapter.URLTestHistory{Time: time.Now(), Delay: 30})
	a.latency = 270 * time.Millisecond
	resetDials(a, b)
	tick(t, g)
	assertSelected(t, g, N.NetworkTCP, a)
	assertDials(t, a, 1)
	assertDials(t, b, 0)
}

// F6 — the selected member is waited for until its probe ends; meanwhile the ladder
// finds the alternative, and the group moves the moment the selected member
// fails: three silent members, the fourth alive. The member below the alternative
// gets no probe, and the cancelled probes write nothing.
func TestOrdered_F6_ladderFindsAlternativeWhileCurrentIsSilent(t *testing.T) {
	onFakeClock(t, testOrdered_F6_ladderFindsAlternativeWhileCurrentIsSilent)
}

func testOrdered_F6_ladderFindsAlternativeWhileCurrentIsSilent(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	c := newFailoverNode("c", 0)
	d := newFailoverNode("d", 0)
	e := newFailoverNode("e", 0)
	g, policy := newOrderedTestGroup(t, a, b, c, d, e)
	tick(t, g)
	g.history.StoreURLTestHistory("b", &adapter.URLTestHistory{Time: time.Now(), Delay: 1})
	policy.wait, policy.step = 100*time.Millisecond, 50*time.Millisecond
	a.silent.Store(int64(600 * time.Millisecond))
	b.silent.Store(int64(5 * time.Second))
	c.silent.Store(int64(5 * time.Second))
	resetDials(a, b, c, d, e)
	started := time.Now()
	tick(t, g)
	took := time.Since(started)
	assertOrdered(t, g, d)
	if took < 500*time.Millisecond || took > 1500*time.Millisecond {
		t.Fatalf("the group must move when the selected member fails (600 ms), took %v", took)
	}
	assertDials(t, e, 0)
	if g.history.LoadURLTestHistory("b") == nil {
		t.Fatal("a cancelled probe must not erase the history")
	}
}

// F6 — the selected member answers after the ladder began: it stays, whatever the
// ladder has found (its right to answer until its probe ends).
func TestOrdered_F6_slowCurrentStays(t *testing.T) { onFakeClock(t, testOrdered_F6_slowCurrentStays) }

func testOrdered_F6_slowCurrentStays(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	g, policy := newOrderedTestGroup(t, a, b)
	tick(t, g)
	policy.wait, policy.step = 50*time.Millisecond, 50*time.Millisecond
	a.latency = 300 * time.Millisecond
	resetDials(a, b)
	tick(t, g)
	assertOrdered(t, g, a)
	assertDials(t, b, 1) // the ladder did probe the alternative
}

// F6 — the order holds on the ladder: a member that answers later but inside its
// priority wins over a faster member below it.
func TestOrdered_F6_upperLadderMemberKeepsPriority(t *testing.T) {
	onFakeClock(t, testOrdered_F6_upperLadderMemberKeepsPriority)
}

func testOrdered_F6_upperLadderMemberKeepsPriority(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	c := newFailoverNode("c", 0)
	g, policy := newOrderedTestGroup(t, a, b, c)
	tick(t, g)
	policy.wait, policy.step = 600*time.Millisecond, 50*time.Millisecond
	a.setErr(errors.New("refused"))
	b.latency = 250 * time.Millisecond // slower than the step, inside the priority
	resetDials(a, b, c)
	tick(t, g)
	assertOrdered(t, g, b)
	assertDials(t, c, 1)
}

// F6 — a silent member loses its priority after the wait: the answered member
// below it is taken without waiting for its probe to time out.
func TestOrdered_F6_silentLadderMemberLosesPriority(t *testing.T) {
	onFakeClock(t, testOrdered_F6_silentLadderMemberLosesPriority)
}

func testOrdered_F6_silentLadderMemberLosesPriority(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	c := newFailoverNode("c", 0)
	g, policy := newOrderedTestGroup(t, a, b, c)
	tick(t, g)
	policy.wait, policy.step = 200*time.Millisecond, 50*time.Millisecond
	a.setErr(errors.New("refused"))
	b.silent.Store(int64(5 * time.Second))
	started := time.Now()
	tick(t, g)
	assertOrdered(t, g, c)
	if took := time.Since(started); took > time.Second {
		t.Fatalf("the silent member held the group for %v", took)
	}
}

// F8 — the retry of a connection goes through the alternative the ladder of the
// run in flight has found, not blindly through the next member.
func TestOrdered_F8_retryGoesThroughTheFoundAlternative(t *testing.T) {
	onFakeClock(t, testOrdered_F8_retryGoesThroughTheFoundAlternative)
}

func testOrdered_F8_retryGoesThroughTheFoundAlternative(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	c := newFailoverNode("c", 0)
	g, policy := newOrderedTestGroup(t, a, b, c)
	tick(t, g)
	muteComplaints(g)
	b.setErr(errors.New("dead"))
	policy.found.Store(c)
	resetDials(a, b, c)
	conn, ok := policy.dialFailed(context.Background(), N.NetworkTCP, M.Socksaddr{}, a, context.DeadlineExceeded, rrPick{})
	if !ok {
		t.Fatal("the retry must go through the found alternative")
	}
	conn.Close()
	assertDials(t, b, 0)
	assertDials(t, c, 1)
}

// F8 — a connection picked before the selection moved fails after it: the retry
// goes through the selection of now, not through the member below it, and the
// new selection gets no complaint (found on the NanoPi stand).
func TestOrdered_F8_staleConnectionRetriesThroughTheNewSelection(t *testing.T) {
	onFakeClock(t, testOrdered_F8_staleConnectionRetriesThroughTheNewSelection)
}

func testOrdered_F8_staleConnectionRetriesThroughTheNewSelection(t *testing.T) {
	a := newFailoverNode("a", 0)
	b := newFailoverNode("b", 0)
	c := newFailoverNode("c", 0)
	g, policy := newOrderedTestGroup(t, a, b, c)
	a.setErr(errors.New("dead"))
	tick(t, g)
	assertOrdered(t, g, b)
	resetDials(a, b, c)
	// The connection went out through a before the move and fails now.
	conn, ok := policy.dialFailed(context.Background(), N.NetworkTCP, M.Socksaddr{}, a, context.DeadlineExceeded, rrPick{})
	if !ok {
		t.Fatal("the stale connection must be retried through the new selection")
	}
	conn.Close()
	assertDials(t, b, 1)
	assertDials(t, c, 0)
	if !g.complaints.claim("b", N.NetworkTCP, time.Now()) {
		t.Fatal("the error of the member the group left must not be a complaint about the new selection")
	}
}

// lx:end SPEC 168
