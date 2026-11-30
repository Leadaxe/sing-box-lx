package group

// lx:begin SPEC 168 mode policies
//
// A urltest group has one mode, and the mode is a policy: the common layer of the
// group (probes, delay history, the move of the selection, the join of the runs)
// asks it who is probed in a run, who is selected, who takes a connection and
// what an error of a connection means. The injection points of urltest.go and
// urltest_hooks_lx.go call the policy and do not branch on the mode themselves.
//
//   - fastestPolicy — upstream's choice of the fastest node with the SPEC 054
//     penalties;
//   - holdPolicy    — the fastest node held until it fails (SPEC 116);
//   - orderedPolicy — failover: the first live member in the order of the list
//     (urltest_ordered_lx.go);
//   - balancerPolicy — the pool of SPEC 019 with the self-heal of SPEC 138.
//
// The rules are SPECS/TASKS/168-URLTEST_MODE_POLICIES/ALGORITHM.md.

import (
	"context"
	"errors"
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

// fastestPolicy is upstream's mode: every member is probed on a tick and the
// selection follows the fastest one (S1–S6). s is nil in a group built without
// URLTest.
type fastestPolicy struct {
	g *URLTestGroup
	s *URLTest
}

func (p *fastestPolicy) mode() string { return C.URLTestModeFastest }

func (p *fastestPolicy) scheduledRun(ctx context.Context) (map[string]uint16, bool) {
	return nil, false
}

func (p *fastestPolicy) forcedRun(ctx context.Context) (map[string]uint16, bool) {
	return nil, false
}

func (p *fastestPolicy) afterFullRun(force bool) {
	p.g.performSelectionUpdate(force) // urlTest notifies after it, as upstream
}

func (p *fastestPolicy) selectFor(network string, reselect bool) (adapter.Outbound, bool) {
	return p.g.selectPenaltyAware(network)
}

func (p *fastestPolicy) selectedNow(network string) adapter.Outbound {
	selectedTCP, selectedUDP := p.g.selectedLx()
	if network == N.NetworkUDP {
		return selectedUDP
	}
	return selectedTCP
}

func (p *fastestPolicy) singleSelection() bool { return true }

// pick is the penalty-aware pick of SPEC 054: the emergency mode bypasses the
// cached selection, the normal one is upstream's cache, else Select.
func (p *fastestPolicy) pick(ctx context.Context, network string, destination M.Socksaddr) (adapter.Outbound, rrPick) {
	return p.g.pickForDial(ctx, N.NetworkName(network)), rrPick{}
}

// dialed: an opened connection is the proof of life of the node (SPEC 054, a
// probe excepted — SPEC 139).
func (p *fastestPolicy) dialed(ctx context.Context, network string, outbound adapter.Outbound, conn net.Conn, picked rrPick) net.Conn {
	p.g.penaltyResetOnDial(ctx, RealTag(outbound, N.NetworkTCP))
	return conn
}

// erasesOnDialError: a failed TCP open erases the history of the node, as
// upstream; a failed UDP open is a complaint and erases nothing (U1).
func (p *fastestPolicy) erasesOnDialError(ctx context.Context, network string) bool {
	return network != N.NetworkUDP
}

// dialFailed (SPEC 054): a dead path gives the node a penalty and the connection
// one more open through the best candidate; its success moves the selection of
// the group there, without Interrupt.
func (p *fastestPolicy) dialFailed(ctx context.Context, network string, destination M.Socksaddr, outbound adapter.Outbound, err error, picked rrPick) (net.Conn, bool) {
	if N.NetworkName(network) == N.NetworkUDP { // a connected UDP open: a complaint, as a listen (U1)
		_, ok := p.listenFailed(ctx, destination, outbound, err, picked)
		return nil, ok
	}
	conn, fallback, ok := p.g.penaltyFailoverDial(ctx, N.NetworkName(network), destination, outbound, err)
	if ok && p.s != nil {
		p.s.logger.InfoContext(ctx, "lx penalty: failover to ", fallback.Tag())
	}
	return conn, ok
}

// listenFailed: penalties count TCP only. An error of a UDP open is a complaint
// about the member the UDP selection holds (U1); there is no second attempt.
func (p *fastestPolicy) listenFailed(ctx context.Context, destination M.Socksaddr, outbound adapter.Outbound, err error, picked rrPick) (net.PacketConn, bool) {
	if errors.Is(err, context.Canceled) || ctx.Err() != nil {
		return nil, false // the client left
	}
	if _, member := p.g.selectedLx(); member != nil {
		p.g.complain(ctx, member, N.NetworkUDP)
	}
	return nil, false
}

// complaintRun probes the member and lets the selection follow the result.
func (p *fastestPolicy) complaintRun(ctx context.Context, member adapter.Outbound) {
	p.g.probeNow(withSingleRequestLx(ctx), member)
	if p.g.performSelectionUpdate(false) {
		p.g.history.NotifyUpdated()
	}
}

// --- hold ------------------------------------------------------------------------

// holdPolicy holds the fastest node until it fails (SPEC 116, H1–H6): the tick
// probes the held nodes only, and the connections are those of fastest.
type holdPolicy struct {
	fastestPolicy
}

func (p *holdPolicy) scheduledRun(ctx context.Context) (map[string]uint16, bool) {
	return p.g.holdCheck(ctx, true), true
}

// complaintRun is the run of the tick with the held nodes probed whatever the
// age of their history.
func (p *holdPolicy) complaintRun(ctx context.Context, member adapter.Outbound) {
	p.g.holdCheck(withSingleRequestLx(ctx), false)
}

func (p *holdPolicy) selectFor(network string, reselect bool) (adapter.Outbound, bool) {
	return p.g.holdSelect(network, reselect)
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
// than the pool needs.
func (p *balancerPolicy) scheduledRun(ctx context.Context) (map[string]uint16, bool) {
	return p.g.balancePool(ctx), true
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
	return p.g.selectPenaltyAware(network)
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
