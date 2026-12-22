package group

// lx:begin urltest hooks: the lx side of the injection points of the upstream urltest.go
//
// The upstream file keeps the lx state as one embedded field per struct and a
// one-line call (or a three-line "if handled") at each injection point; the
// logic behind those calls lives here and in the files of the specs:
// SPEC 019/138 round_robin (urltest_pool_lx.go, urltest_balance_lx.go, urltest_rr_*_lx.go),
// SPEC 020 probe gating, 050 cancellation, SPEC 168 penalties and the second
// attempt (urltest_penalty_lx.go), the urgent switch (urltest_urgent_lx.go), SPEC 073 chain, SPEC 116 hold (urltest_hold_lx.go),
// SPEC 125 tick (urltest_tick_lx.go), SPEC 139 guarded selection (urltest_selected_lx.go).

import (
	"context"
	"net"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

// lxURLTest is the lx state of URLTest, embedded by value: a zero URLTest (tests)
// is a least_test group with no nil checks needed.
type lxURLTest struct {
	balancer *balancer // SPEC 019 — nil outside the balancer mode
	hold     bool      // SPEC 116 — the fastest node is held until it fails (tolerance: false)
	ordered  bool      // SPEC 168 — failover: the first live member in the order of the list
	// networkSignals counts the network change signals, those before the start of
	// the group too: the counts of all groups of the core agree (N1).
	networkSignals atomic.Uint64
}

// lxURLTestGroup is the lx state of URLTestGroup, embedded by value for the same reason.
type lxURLTestGroup struct {
	cancel         context.CancelFunc        // 050 — Close cancels an in-flight run
	lastSelected   common.TypedValue[string] // SPEC 019 — Now() in balanced modes
	balancer       *balancer                 // SPEC 019 — round_robin pool; nil for least_test
	groupTag       string                    // SPEC 020 — set by URLTest.Start (probe gating)
	policy         modePolicy                // SPEC 168 — the mode of the group, set by URLTest.Start; nil is fastest
	lastTickRunEnd atomic.Int64              // SPEC 125 — end of the last non-forced probe run, a monotonic rrClock reading
	complaints     complaintLimits           // SPEC 168 — the last probe of a member by a complaint
	runs           runGate                   // SPEC 168 — the run in flight and the last forced one
	reachability   adapter.ReachabilityReporter
	// SPEC 168, S7 — the penalties of fastest and the hold, per leaf of a member.
	// forcedRetestRunning and lastForcedRetest are the valve (S11), with its gap
	// from the end of the previous run of the valve.
	penalties           penaltyBook
	forcedRetestRunning atomic.Bool
	lastForcedRetest    common.TypedValue[time.Time]
	urgent              urgentRun   // SPEC 168, S9, S10 — the run over every member in flight
	rechecks            recheckBook // SPEC 019, K2 — the series of the members that were not ready
}

// --- URLTest ---------------------------------------------------------------------

// initLx reads the mode of the group from the options (NewURLTest, SPEC 168):
// the balancer of SPEC 019, the hold of SPEC 116 (fastest with tolerance: false)
// and the ordered failover.
func (s *URLTest) initLx(logger log.ContextLogger, options option.URLTestOutboundOptions) error {
	mode, former, err := urltestMode(options.Mode)
	if err != nil {
		return err
	}
	if former {
		logger.Warn("urltest: mode ", options.Mode, " is the former name of ", mode, "; write mode: ", mode)
	}
	balancer, err := newBalancer(options)
	if err != nil {
		return err
	}
	if warnLegacyTolerance(balancer, options) {
		logger.Warn("urltest: tolerance is not used in balancer mode; use balancer.pool_tolerance")
	}
	if balancer == nil && options.Balancer != nil {
		return E.New("urltest: balancer is only valid with mode: balancer")
	}
	if mode == C.URLTestModeFailover && options.Tolerance != nil {
		logger.Warn("urltest: tolerance is not used in failover mode")
	}
	if mode == C.URLTestModeBalancer && options.Tolerance.Hold() {
		logger.Warn("urltest: tolerance: false is not used in balancer mode")
	}
	s.balancer = balancer
	s.hold = mode == C.URLTestModeFastest && options.Tolerance.Hold()
	s.ordered = mode == C.URLTestModeFailover
	return nil
}

// startLx wires the lx state of a group being started (URLTest.Start, the only
// caller of NewURLTestGroup).
func (s *URLTest) startLx(group *URLTestGroup) {
	// 050 — own the group's context so Close can cancel a run that is already in
	// flight. Without it a test blocked on a half-alive node kept its goroutine
	// and the whole outbound slice alive across box shutdown, piling up one
	// generation of zombies per restart.
	group.ctx, group.cancel = context.WithCancel(group.ctx)
	group.reachability = service.FromContext[adapter.ReachabilityReporter](group.ctx) // SPEC 020 — probe gating
	group.balancer = s.balancer                                                       // SPEC 019 — the health-check drives the pool through it
	group.groupTag = s.Tag()                                                          // SPEC 020 — probe gating needs the group's own tag
	group.policy = s.newModePolicy(group)                                             // SPEC 168 — the mode of the group
	group.runs.signals = s.networkSignals.Load()                                      // SPEC 168, N1 — the signals before the start
	s.rrStart(group)                                                                  // SPEC 019, SPEC 138 — the pool and its self-heal
	s.warnOrderedUDP(group)                                                           // SPEC 168 — a failover member that cannot open UDP
}

// selectedNowLx is the node Selected reports before the upstream Select fallback:
// in round_robin the last pick (SPEC 019 — no single selected node), otherwise
// the cached selection read under its guard (SPEC 139).
func (s *URLTest) selectedNowLx(network string) adapter.Outbound {
	return s.pol().selectedNow(network)
}

// pickLx is the pick of a dial or a listen: round_robin picks per connection and
// hands the dial its key (SPEC 019, SPEC 138); fastest and its hold take the
// selection, else S2 (SPEC 168); failover its current member; the pick is traced
// as the group stage (SPEC 139). network is passed as the caller got it.
func (s *URLTest) pickLx(ctx context.Context, network string, destination M.Socksaddr) (adapter.Outbound, rrPick) {
	return s.pol().pick(ctx, network, destination)
}

// dialStartLx resolves the pick through the chain hook (SPEC 165: the
// carrier record and a picked direct under a chain hop) and
// returns the context of the open: a round_robin open in flight is tracked and the
// dead verdict cancels it (SPEC 138). Only the open gets that context.
//
// SPEC 168, U2 — a UDP open through a member that does not declare UDP is refused
// here, before the node is asked: nothing is probed and nothing is erased. A
// routed flow does not get this far — the router checks the network of the node
// the group points at and refuses with its own error.
func (s *URLTest) dialStartLx(ctx context.Context, network string, outbound adapter.Outbound, picked *rrPick) (adapter.Outbound, context.Context, error) {
	if N.NetworkName(network) == N.NetworkUDP && !supportsNetwork(outbound, N.NetworkUDP) {
		s.logger.InfoContext(ctx, "urltest: ", outbound.Tag(), " does not support UDP")
		return nil, nil, E.New("UDP is not supported by outbound: ", outbound.Tag())
	}
	leafCtx, leaf, err := adapter.ResolveChainLeaf(ctx, outbound)
	if err != nil {
		return nil, nil, err
	}
	return leaf, s.rrDialStart(leafCtx, leaf, picked), nil
}

// dialedLx takes a dial that opened: no mode changes a penalty on it (SPEC 168,
// S7); round_robin watches for the first byte (SPEC 138).
func (s *URLTest) dialedLx(ctx context.Context, network string, outbound adapter.Outbound, conn net.Conn, picked rrPick) net.Conn {
	conn = s.pol().dialed(ctx, network, outbound, conn, picked)
	return s.rrWatchConn(ctx, network, outbound, conn, picked)
}

// dialFailedLx takes a dial that failed, after the history step
// (deleteHistoryOnDialError); ok returns the connection of a second attempt.
//
// fastest and its hold (SPEC 168, S5, S6): one second attempt through the first
// other member of S2; its success gives the member a penalty and keeps the
// selection; the member is complained about.
//
// failover (SPEC 168, F8): one retry through the member the ladder found, else
// the next one; the selection stays.
//
// round_robin (SPEC 019 v2 / SPEC 138): a dial error by itself does not touch the
// pool or the history: the cause is unknown (dead node vs. dead destination vs.
// local network drop). It is retried once through the next live slot and starts a
// background check of the node; only the check's verdict and the health-check
// change history and pool membership.
func (s *URLTest) dialFailedLx(ctx context.Context, network string, destination M.Socksaddr, outbound adapter.Outbound, err error, picked rrPick) (net.Conn, bool) {
	return s.pol().dialFailed(ctx, network, destination, outbound, err, picked)
}

// listenFailedLx takes a UDP open that failed: round_robin retries it once through
// the next live slot that takes UDP and starts a background check of the node
// (SPEC 138 §3.8); fastest gives it the second attempt of S6; failover complains.
func (s *URLTest) listenFailedLx(ctx context.Context, destination M.Socksaddr, outbound adapter.Outbound, err error, picked rrPick) (net.PacketConn, bool) {
	return s.pol().listenFailed(ctx, destination, outbound, err, picked)
}

// --- URLTestGroup ----------------------------------------------------------------

// closeLx runs under g.access at Close: the group's context is cancelled before
// the ticker early-return (050): a run started by PostStart can be in flight with
// no ticker armed, and that is exactly the run that used to survive shutdown. A
// dial racing Close cannot restart the ticker: upstream's closed flag, read by
// Touch under the lock, covers it since 37fffa325.
func (g *URLTestGroup) closeLx() {
	if g.cancel != nil {
		g.cancel()
	}
}

// probeGatedLx (SPEC 020): while the group itself is unreachable from the active
// routing tree (a selector switched away), probing would only wake idle-suspended
// members for nothing: the tick skips the cycle. idle_timeout still retires the
// ticker, and the next Touch (traffic returned) or the group becoming reachable
// again resumes probing.
func (g *URLTestGroup) probeGatedLx() bool {
	return g.reachability != nil && g.groupTag != "" && !g.reachability.OutboundReachable(g.groupTag)
}

// urlTestLx is the lx run of urlTest where it differs from upstream; handled is
// false for the upstream full run (testNodes + afterTestLx).
//
// A manual test (force) always tests everything (upstream force semantics since
// e4a4e8c79); for round_robin that also rebuilds the pool from the fresh results.
// The scheduled run:
//   - SPEC 125 — a quiet pause after a long tick run;
//   - SPEC 019 v2 — round_robin uses a lazy, pool-bounded health-check that tests no
//     more nodes than needed;
//   - SPEC 116 — the hold probes only the held nodes; a failure escalates to a full run;
//   - SPEC 168 — failover probes the selected member and those above it.
func (g *URLTestGroup) urlTestLx(ctx context.Context, force bool) (map[string]uint16, bool) {
	if force {
		return g.pol().forcedRun(ctx)
	}
	if g.tickTooSoon() {
		g.runs.tickSkipped.Store(true)
		return make(map[string]uint16), true
	}
	return g.pol().scheduledRun(ctx)
}

// afterTestLx follows the full run of urlTest: round_robin rebuilds the pool from
// the fresh results when a probe of the run answered; the other modes update the selection, a forced run
// re-selecting in failover (SPEC 116).
func (g *URLTestGroup) afterTestLx(force bool) {
	g.pol().afterFullRun(force)
}

// testNodes runs the URL test over the given outbounds (skipping fresh history unless
// force), stores/deletes history when the batch ends, and returns tag->delay for the live ones: upstream's
// nested-group-aware batch with the probe hooks (SPEC 019: a node that answers fills a
// dead slot during the run; SPEC 168, S9, S10: the run over every member of fastest
// and the hold switches a network urgently and writes its answers early). Shared by
// every mode. A round_robin batch with no answer erases no history, except in the
// manual test (SPEC 019, urltest_rr_run_lx.go). The members the run over every
// member probes first (S1) are started before the others (testGroupMemberLx).
func (g *URLTestGroup) testNodes(ctx context.Context, outbounds []adapter.Outbound, force bool) map[string]uint16 {
	batch := g.rrBatchBegin(ctx, outbounds)
	defer g.rrBatchEnd(batch)
	ctx = withProbeAlive(ctx, g.probeHook(batch))
	ctx = withProbeFailed(ctx, g.probeFailedHook(batch))
	ctx = withFirstProbesLx(ctx, g.urgent.firstProbes(outbounds))
	ctx = withRecheckGroupLx(ctx, g) // SPEC 019, K1 — a refused probe reaches the series of its member
	if !force {                      // SPEC 125 — freshness from the previous tick run, not a fixed interval
		return g.testNodesTick(ctx, outbounds)
	}
	return URLTestOutbounds(ctx, g.outbound, g.history, g.logger, outbounds, g.link, g.interval, force)
}

// --- the probe hook of the batch -------------------------------------------------

type probeAliveKey struct{}

// probeAliveFunc is the hook of a probe that answered: the leaf and its delay.
type probeAliveFunc func(leaf string, delay uint16)

// withProbeAlive attaches the hook the URL test batch calls for every leaf that
// answered its probe, as soon as it answers; the batch writes the history only
// when it ends (upstream 37fffa325). It rides the context so the
// upstream URLTestOutbounds keeps its signature; a nested URLTest group's own run
// attaches its own hook.
func withProbeAlive(ctx context.Context, onAlive probeAliveFunc) context.Context {
	return context.WithValue(ctx, probeAliveKey{}, onAlive)
}

// probeAliveLx calls the hook of ctx, if any (SPEC 019, SPEC 168).
func probeAliveLx(ctx context.Context, leaf string, delay uint16) {
	if onAlive, _ := ctx.Value(probeAliveKey{}).(probeAliveFunc); onAlive != nil {
		onAlive(leaf, delay)
	}
}

// lx:end urltest hooks
