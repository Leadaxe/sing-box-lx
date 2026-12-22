package group

// lx:begin SPEC 168 mode policies
//
// A urltest group has one mode, and the mode is a policy: the common layer of the
// group (probes, delay history, the move of the selection, the join of the runs)
// asks it who is probed in a run, who is selected, who takes a connection and
// what an error of a connection means. The injection points of urltest.go and
// urltest_hooks_lx.go call the policy and do not branch on the mode themselves.
//
//   - fastestPolicy — upstream's choice of the fastest node with the penalties,
//     the second attempt and the urgent switch of SPEC 168 (§5.1);
//   - holdPolicy    — the fastest node held until it fails (SPEC 116, §5.2);
//   - orderedPolicy — failover: the first live member in the order of the list
//     (urltest_ordered_lx.go);
//   - balancerPolicy — the pool of SPEC 019 with the self-heal of SPEC 138.
//
// The rules are SPECS/TASKS/019-URLTEST/ALGORITHM.md.

import (
	"context"
	"net"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// modePolicy is the mode of a urltest group.
type modePolicy interface {
	// mode is the name the group status reports.
	mode() string

	// scheduledRun is the run of the ticker. handled is false for the upstream
	// run over every member followed by afterFullRun.
	scheduledRun(ctx context.Context) (result map[string]uint16, handled bool)
	// forcedRun is the forced run, with the same meaning of handled.
	forcedRun(ctx context.Context) (result map[string]uint16, handled bool)
	// afterFullRun follows the upstream run over every member.
	afterFullRun(force bool)

	// selectFor is the member the selection of network moves to; reselect is set
	// by a forced run.
	selectFor(network string, reselect bool) (adapter.Outbound, bool)
	// selectedNow is the member Selected reports before the upstream fallback.
	selectedNow(network string) adapter.Outbound
	// singleSelection is false for a mode with no selected member (balancer).
	singleSelection() bool

	// pick is the member a new connection takes.
	pick(ctx context.Context, network string, destination M.Socksaddr) (adapter.Outbound, rrPick)
	// dialed takes a connection that opened.
	dialed(ctx context.Context, network string, outbound adapter.Outbound, conn net.Conn, picked rrPick) net.Conn
	// erasesOnDialError tells whether a failed open erases the history of the
	// member, as upstream does.
	erasesOnDialError(ctx context.Context, network string) bool
	// dialFailed takes a TCP open that failed; ok returns the connection of a
	// second attempt.
	dialFailed(ctx context.Context, network string, destination M.Socksaddr, outbound adapter.Outbound, err error, picked rrPick) (net.Conn, bool)
	// listenFailed takes a UDP open that failed, with the same meaning of ok.
	listenFailed(ctx context.Context, destination M.Socksaddr, outbound adapter.Outbound, err error, picked rrPick) (net.PacketConn, bool)
}

// pol is the policy of the group. A group built without URLTest.Start (tests)
// takes it from its balancer: a pool is the balancer mode, no pool is fastest.
func (g *URLTestGroup) pol() modePolicy {
	if g.policy != nil {
		return g.policy
	}
	if g.balancer != nil {
		return &balancerPolicy{g: g}
	}
	return &fastestPolicy{g: g}
}

// pol is the policy of the group with URLTest at hand, which the picks and the
// errors of the connections need.
func (s *URLTest) pol() modePolicy {
	if s.group.policy != nil {
		return s.group.policy
	}
	return s.newModePolicy(s.group)
}

// newModePolicy builds the policy of a started group from the mode URLTest read
// from the options.
func (s *URLTest) newModePolicy(group *URLTestGroup) modePolicy {
	switch {
	case s.balancer != nil:
		return &balancerPolicy{g: group, s: s}
	case s.ordered:
		return &orderedPolicy{g: group, s: s}
	case s.hold:
		return &holdPolicy{fastestPolicy{g: group, s: s}}
	default:
		return &fastestPolicy{g: group, s: s}
	}
}

// SelectedUDPLx is the node UDP goes through when it is not the selected one: only
// fastest (and its hold) select the node for UDP apart. The group status carries
// it (Group.selected_udp).
func (s *URLTest) SelectedUDPLx() string {
	if s.group == nil || s.balancer != nil || s.ordered {
		return ""
	}
	selectedTCP, selectedUDP := s.group.selectedLx()
	if selectedUDP == nil || selectedUDP == selectedTCP {
		return ""
	}
	return selectedUDP.Tag()
}

// --- fastest ---------------------------------------------------------------------

// fastestPolicy is upstream's mode — the fastest member with history — with the
// reaction to the connections that do not open (S1–S11): every member is probed
// on a tick, the selected ones first; the selection leaves a member without
// history at once (S9) and a bad member at once (S8); an open that fails gets a
// second attempt and its success a penalty (S5–S7). s is nil in a group built
// without URLTest.
type fastestPolicy struct {
	g *URLTestGroup
	s *URLTest
}

func (p *fastestPolicy) mode() string { return C.URLTestModeFastest }

// scheduledRun is the run over every member (S1), ended by S2 with the tolerance.
func (p *fastestPolicy) scheduledRun(ctx context.Context) (map[string]uint16, bool) {
	return p.g.fullRun(ctx, false, func() { p.g.performSelectionUpdate(false) }), true
}

// forcedRun is the same run with every member probed whatever its history (S3).
func (p *fastestPolicy) forcedRun(ctx context.Context) (map[string]uint16, bool) {
	return p.g.fullRun(ctx, true, func() { p.g.performSelectionUpdate(true) }), true
}

// afterFullRun is not reached: both runs are fullRun.
func (p *fastestPolicy) afterFullRun(force bool) {
	p.g.performSelectionUpdate(force)
}

// selectFor is S2: the fastest good member, the current one kept within the
// tolerance; no good member — the bad one with the fewest penalties.
func (p *fastestPolicy) selectFor(network string, reselect bool) (adapter.Outbound, bool) {
	return p.g.selectS2(network, p.g.selectedFor(network), true)
}

func (p *fastestPolicy) selectedNow(network string) adapter.Outbound {
	return p.g.selectedFor(network)
}

func (p *fastestPolicy) singleSelection() bool { return true }

// pick is the selection, else S2 (pickForDial).
func (p *fastestPolicy) pick(ctx context.Context, network string, destination M.Socksaddr) (adapter.Outbound, rrPick) {
	return p.g.pickForDial(ctx, N.NetworkName(network)), rrPick{}
}

// dialed: an opened connection changes no penalty (S7).
func (p *fastestPolicy) dialed(ctx context.Context, network string, outbound adapter.Outbound, conn net.Conn, picked rrPick) net.Conn {
	return conn
}

// erasesOnDialError: only a probe erases the history of a member (I8).
func (p *fastestPolicy) erasesOnDialError(ctx context.Context, network string) bool {
	return false
}

// dialFailed is S5 for a TCP open and S6 for a connected UDP open: one second
// attempt; its success gives the member a penalty and keeps the selection.
func (p *fastestPolicy) dialFailed(ctx context.Context, network string, destination M.Socksaddr, outbound adapter.Outbound, err error, picked rrPick) (net.Conn, bool) {
	return p.g.dialSecond(ctx, N.NetworkName(network), destination, outbound, err)
}

// listenFailed is S6 for a UDP listen.
func (p *fastestPolicy) listenFailed(ctx context.Context, destination M.Socksaddr, outbound adapter.Outbound, err error, picked rrPick) (net.PacketConn, bool) {
	return p.g.listenSecond(ctx, destination, outbound, err)
}

// complaintRun probes the members complained about only (C4); a selection whose
// member lost its history moves by S2.
func (p *fastestPolicy) complaintRun(ctx context.Context, members ...adapter.Outbound) {
	p.g.probeNow(withSingleRequestLx(ctx), members...)
	p.g.reselectLost()
}

// --- hold ------------------------------------------------------------------------

// holdPolicy holds the fastest member until it fails or becomes bad (H1–H7): the
// tick probes the held members only, and the connections are those of fastest.
type holdPolicy struct {
	fastestPolicy
}

func (p *holdPolicy) scheduledRun(ctx context.Context) (map[string]uint16, bool) {
	return p.g.holdCheck(ctx, true, nil), true
}

// forcedRun is the run over every member with the urgent switch, then the fastest
// (H5).
func (p *holdPolicy) forcedRun(ctx context.Context) (map[string]uint16, bool) {
	return p.g.fullRun(ctx, true, func() { p.g.performSelectionUpdate(true) }), true
}

// complaintRun is the run of the tick with the held members probed whatever the
// age of their history, and with the members complained about (C4).
func (p *holdPolicy) complaintRun(ctx context.Context, members ...adapter.Outbound) {
	probe := p.g.holdHeld()
	for _, member := range members {
		if !containsOutbound(probe, member) {
			probe = append(probe, member)
		}
	}
	p.g.holdCheck(withSingleRequestLx(ctx), false, probe)
}

func (p *holdPolicy) selectFor(network string, reselect bool) (adapter.Outbound, bool) {
	return p.g.holdSelect(network, reselect || p.g.urgent.reselectFor(network))
}

// --- balancer --------------------------------------------------------------------

// balancerPolicy is the pool of SPEC 019: a connection takes a slot, and the
// self-heal of SPEC 138 answers its errors.
type balancerPolicy struct {
	g *URLTestGroup
	s *URLTest
}

func (p *balancerPolicy) mode() string { return C.URLTestModeBalancer }

// scheduledRun is the lazy, pool-bounded health-check: it tests no more nodes
// than the pool needs. Its probes ignore the age of the history but the run is not
// forced: a urltest member gets one request through it (G1).
func (p *balancerPolicy) scheduledRun(ctx context.Context) (map[string]uint16, bool) {
	return p.g.balancePool(withSingleRequestLx(ctx)), true
}

// forcedRun: a forced run with no answer lays out nothing (afterFullRun); the
// manual test erases history.
func (p *balancerPolicy) forcedRun(ctx context.Context) (map[string]uint16, bool) {
	p.g.balancer.rrRunBegin(false, manualRunLx(ctx))
	return nil, false
}

// afterFullRun rebuilds the pool from the fresh results when a probe of the run
// answered: a run with no answer lays out nothing and lifts nothing.
func (p *balancerPolicy) afterFullRun(force bool) {
	if p.g.balancer.rrRunEnd() {
		p.g.balancer.unverified.clear() // the run probed every node with its answer as the control
		p.g.rebuildPool()
	}
}

// selectFor is not asked in this mode (singleSelection); the upstream Select
// covers the cold start of the pool.
func (p *balancerPolicy) selectFor(network string, reselect bool) (adapter.Outbound, bool) {
	return p.g.Select(network)
}

// selectedNow is the last pick: the mode has no single selected member.
func (p *balancerPolicy) selectedNow(network string) adapter.Outbound {
	if selected, loaded := p.s.outbound.Outbound(p.g.lastSelected.Load()); loaded {
		return selected
	}
	selectedTCP, selectedUDP := p.g.selectedLx()
	if network == N.NetworkUDP {
		return selectedUDP
	}
	return selectedTCP
}

func (p *balancerPolicy) singleSelection() bool { return false }

func (p *balancerPolicy) pick(ctx context.Context, network string, destination M.Socksaddr) (adapter.Outbound, rrPick) {
	return p.s.selectBalanced(ctx, network, destination)
}

// dialed: the watch for the first byte is set by the caller for every mode.
func (p *balancerPolicy) dialed(ctx context.Context, network string, outbound adapter.Outbound, conn net.Conn, picked rrPick) net.Conn {
	return conn
}

// erasesOnDialError: an error of an open does not touch the pool or the history —
// the cause is unknown; only the check's verdict and the health-check do.
func (p *balancerPolicy) erasesOnDialError(ctx context.Context, network string) bool {
	return false
}

func (p *balancerPolicy) dialFailed(ctx context.Context, network string, destination M.Socksaddr, outbound adapter.Outbound, err error, picked rrPick) (net.Conn, bool) {
	return p.s.rrHealDial(ctx, network, destination, outbound, err, picked)
}

func (p *balancerPolicy) listenFailed(ctx context.Context, destination M.Socksaddr, outbound adapter.Outbound, err error, picked rrPick) (net.PacketConn, bool) {
	return p.s.rrHealListen(ctx, destination, outbound, err, picked)
}

// lx:end SPEC 168
