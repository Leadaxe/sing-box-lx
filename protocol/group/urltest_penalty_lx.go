package group

// lx:begin SPEC 168 penalties of fastest and the hold (S2, S5–S8, S11)
//
// The reaction of a fastest group (and of its hold, tolerance: false) to the
// connections that do not open (ALGORITHM of SPEC 168, §5.1, §5.2):
//
//   - an error of an open erases no history and moves no selection by itself (I8);
//     it gets one second attempt through the first other member in the order of
//     S2 (S5, S6). The second attempt names the culprit (A6): it opened — the first
//     member gets a penalty; it did not — nobody does. The selection does not
//     follow the second attempt (I9);
//   - the penalties of a member are counted per group under its leaf, 0..P_max.
//     Every full interval since the last penalty of the member halves them
//     (rounded down); a probe that answers and a connection that opens change
//     nothing (S7). The halving is read lazily from the monotonic clock;
//   - a member with P_bad penalties or more is bad: the selection takes it only
//     when no member with history is good (S2), and leaves it as soon as it
//     becomes bad, without Interrupt (S8, H7);
//   - every member with history bad: the penalties of the group are reset and a
//     forced run goes, at most once per G_valve from the end of the previous one
//     (S11).
//
// The balancer and failover take no part in this (§5.3, §5.4).

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxtrace"
	"github.com/sagernet/sing-box/common/urltest"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

const (
	// penaltyBad is P_bad: from this number of penalties a member is bad (S2, S7).
	penaltyBad = 3
	// penaltyMax is P_max: the ceiling of the penalties of a member (S7).
	penaltyMax = 12
	// penaltyForcedRetestGap is G_valve: the least time between two runs of the
	// valve, from the end of the previous one (S11).
	penaltyForcedRetestGap = 2 * time.Minute
)

// penaltyBook keeps the penalties of a group: leaf → count and the rrClock mark
// of the last penalty.
type penaltyBook struct {
	access  sync.Mutex
	entries map[string]*penaltyEntry
}

type penaltyEntry struct {
	count int32
	last  int64 // rrClock of the last penalty
}

// value is the count at now: halved for every full interval since the last
// penalty (S7).
func (e *penaltyEntry) value(now time.Time, interval time.Duration) int32 {
	if e == nil || e.count == 0 {
		return 0
	}
	if interval <= 0 {
		return e.count
	}
	periods := now.Sub(rrTime(e.last)) / interval
	if periods <= 0 {
		return e.count
	}
	if periods >= 31 {
		return 0
	}
	return e.count >> uint(periods)
}

// penaltyAt is the penalties of leaf at now.
func (g *URLTestGroup) penaltyAt(leaf string, now time.Time) int32 {
	book := &g.penalties
	book.access.Lock()
	defer book.access.Unlock()
	return book.entries[leaf].value(now, g.interval)
}

// penaltyOf is the penalties of leaf now.
func (g *URLTestGroup) penaltyOf(leaf string) int32 {
	return g.penaltyAt(leaf, time.Now())
}

// penaltyAddAt gives leaf one penalty at now and returns the count: the halved
// count plus one, at most P_max; the halving counts from now again (S7).
func (g *URLTestGroup) penaltyAddAt(leaf string, now time.Time) int32 {
	count := g.penaltyBookAdd(leaf, now)
	g.notifyRunStateLx() // the status carries the penalties of the members
	return count
}

func (g *URLTestGroup) penaltyBookAdd(leaf string, now time.Time) int32 {
	book := &g.penalties
	book.access.Lock()
	defer book.access.Unlock()
	if book.entries == nil {
		book.entries = make(map[string]*penaltyEntry)
	}
	entry := book.entries[leaf]
	if entry == nil {
		entry = &penaltyEntry{}
		book.entries[leaf] = entry
	}
	count := entry.value(now, g.interval) + 1
	if count > penaltyMax {
		count = penaltyMax
	}
	entry.count, entry.last = count, rrClock(now)
	return count
}

// penaltyResetAll resets the penalties of the group (S7): the start of a manual
// test of the group or of its parent, a network change (N3), the own valve (S11).
func (g *URLTestGroup) penaltyResetAll() {
	book := &g.penalties
	book.access.Lock()
	had := len(book.entries) > 0
	book.entries = nil
	book.access.Unlock()
	if had {
		g.notifyRunStateLx()
	}
}

// memberPenalty is the penalties of member: they are counted under its leaf (L14).
func (g *URLTestGroup) memberPenalty(member adapter.Outbound) int32 {
	return g.penaltyOf(RealTag(member, N.NetworkTCP))
}

// memberRecord is the history of member, read under its leaf.
func (g *URLTestGroup) memberRecord(member adapter.Outbound) *adapter.URLTestHistory {
	leaf := RealTag(member, N.NetworkTCP)
	if leaf == "" {
		return nil
	}
	return g.history.LoadURLTestHistory(leaf)
}

// memberOf is the member of the group an open went through: the open gets the
// leaf of the chain hook (dialStartLx), which carries the tag of the member.
func (g *URLTestGroup) memberOf(outbound adapter.Outbound) adapter.Outbound {
	for _, member := range g.outbounds {
		if member == outbound || member.Tag() == outbound.Tag() {
			return member
		}
	}
	for _, member := range g.outbounds {
		if RealTag(member, N.NetworkTCP) == outbound.Tag() {
			return member
		}
	}
	return outbound
}

// --- S2: the two-level choice ----------------------------------------------------

// rankedMember is a member with history in the order of S2.
type rankedMember struct {
	member  adapter.Outbound
	delay   uint16
	penalty int32
}

func (r rankedMember) good() bool { return r.penalty < penaltyBad }

// before is the order of S2: the good before the bad; among the good the faster
// first; among the bad the fewer penalties first, then the faster. A tie keeps the
// order of the list.
func (r rankedMember) before(other rankedMember) bool {
	if r.good() != other.good() {
		return r.good()
	}
	if !r.good() && r.penalty != other.penalty {
		return r.penalty < other.penalty
	}
	return r.delay < other.delay
}

// rankFirst is the first member in the order of S2 among the members with history
// that declare network, except those skip names. ok is false when there is none.
func (g *URLTestGroup) rankFirst(network string, skip func(adapter.Outbound) bool) (best rankedMember, ok bool) {
	now := time.Now()
	for _, member := range g.outbounds {
		if !supportsNetwork(member, network) || (skip != nil && skip(member)) {
			continue
		}
		record := g.memberRecord(member)
		if record == nil {
			continue
		}
		candidate := rankedMember{member: member, delay: record.Delay, penalty: g.penaltyAt(RealTag(member, N.NetworkTCP), now)}
		if !ok || candidate.before(best) {
			best, ok = candidate, true
		}
	}
	return best, ok
}

// firstDeclaring is the first member of the list that declares network: the
// choice before the first record (S2, H1).
func (g *URLTestGroup) firstDeclaring(network string) adapter.Outbound {
	for _, member := range g.outbounds {
		if supportsNetwork(member, network) {
			return member
		}
	}
	return nil
}

// selectS2 is the choice of S2 for network. With tolerance, a current member that
// is alive and good stays unless the fastest good one is faster by more than the
// tolerance. The bool is false when no member has history (the first declaring
// member).
func (g *URLTestGroup) selectS2(network string, current adapter.Outbound, tolerance bool) (adapter.Outbound, bool) {
	best, ok := g.rankFirst(network, nil)
	if !ok {
		return g.firstDeclaring(network), false
	}
	if tolerance && current != nil && supportsNetwork(current, network) {
		if record := g.memberRecord(current); record != nil && g.memberPenalty(current) < penaltyBad {
			if uint32(best.delay)+uint32(g.tolerance) >= uint32(record.Delay) {
				return current, true
			}
		}
	}
	return best.member, true
}

// selectedFor is the selection of network.
func (g *URLTestGroup) selectedFor(network string) adapter.Outbound {
	selectedTCP, selectedUDP := g.selectedLx()
	if network == N.NetworkUDP {
		return selectedUDP
	}
	return selectedTCP
}

// pickForDial is the member a connection of fastest or the hold takes: the
// selection, else the choice of S2 (no selection yet). A member that became bad
// has left the selection already (S8). lx: SPEC 139 — the pick is written to the
// connection test trace as a `group` stage.
func (g *URLTestGroup) pickForDial(ctx context.Context, network string) adapter.Outbound {
	outbound := g.pickForDialNode(network)
	g.traceGroup(ctx, network, outbound, "")
	return outbound
}

func (g *URLTestGroup) pickForDialNode(network string) adapter.Outbound {
	if selected := g.selectedFor(network); selected != nil {
		return selected
	}
	outbound, _ := g.selectS2(network, nil, false)
	return outbound
}

// --- S5, S6: the second attempt --------------------------------------------------

// secondAttempt is S5 and S6 for an open through outbound that failed with err.
// open opens the connection through the member it is given. It reports whether
// the second attempt opened.
//
// A delay measurement through the group gets no second attempt and gives no
// penalty, only the complaint (W4). A connection test gets the second attempt and
// changes nothing of the group (W4, SPEC 139 §5.7).
func (g *URLTestGroup) secondAttempt(ctx context.Context, network string, destination M.Socksaddr, outbound adapter.Outbound, err error, open func(context.Context, adapter.Outbound) error) bool {
	if clientLeft(ctx, err) {
		return false // the client left: no attempt, no penalty, no complaint
	}
	member := g.memberOf(outbound)
	if urltest.IsMeasureLx(ctx) {
		g.complainAll(ctx, network, member)
		return false
	}
	failedLeaf := RealTag(member, N.NetworkTCP)
	candidate, ok := g.rankFirst(network, func(other adapter.Outbound) bool {
		return other == member || (failedLeaf != "" && RealTag(other, N.NetworkTCP) == failedLeaf)
	})
	if !ok {
		g.complainAll(ctx, network, member)
		return false
	}
	second := candidate.member
	g.traceGroup(ctx, network, second, member.Tag())
	leafCtx, dialer, openErr := adapter.ResolveChainLeaf(ctx, second)
	if openErr == nil {
		openErr = open(leafCtx, dialer)
	}
	if openErr != nil {
		g.logger.Error("lx penalty: second attempt via ", second.Tag(), ": ", E.Cause(openErr, "open"))
		g.complainAll(ctx, network, member, second)
		return false
	}
	if !lxtrace.IsProbe(ctx) {
		g.penalize(member, second, destination)
	}
	g.complainAll(ctx, network, member)
	return true
}

// clientLeft reports an open that ended because the client left: its context is
// done, or the error is a cancellation or a close on our side. A reset, an EOF or a
// timeout is an error of the open, not the client leaving (S5).
func clientLeft(ctx context.Context, err error) bool {
	return ctx.Err() != nil || errors.Is(err, context.Canceled) ||
		errors.Is(err, net.ErrClosed) || errors.Is(err, io.ErrClosedPipe) || errors.Is(err, os.ErrClosed)
}

// dialSecond is the second attempt of a TCP or connected UDP open.
func (g *URLTestGroup) dialSecond(ctx context.Context, network string, destination M.Socksaddr, outbound adapter.Outbound, err error) (net.Conn, bool) {
	var conn net.Conn
	ok := g.secondAttempt(ctx, network, destination, outbound, err, func(ctx context.Context, dialer adapter.Outbound) error {
		var dialErr error
		conn, dialErr = dialer.DialContext(ctx, network, destination)
		return dialErr
	})
	return conn, ok
}

// listenSecond is the second attempt of a UDP listen.
func (g *URLTestGroup) listenSecond(ctx context.Context, destination M.Socksaddr, outbound adapter.Outbound, err error) (net.PacketConn, bool) {
	var conn net.PacketConn
	ok := g.secondAttempt(ctx, N.NetworkUDP, destination, outbound, err, func(ctx context.Context, dialer adapter.Outbound) error {
		var listenErr error
		conn, listenErr = dialer.ListenPacket(ctx, destination)
		return listenErr
	})
	return conn, ok
}

// --- S7, S8: the penalty and the move off a bad member ---------------------------

// penalize gives member the penalty of a second attempt that opened through via
// (S5), then the valve (S11) and the move off a member that became bad (S8, H7).
func (g *URLTestGroup) penalize(member, via adapter.Outbound, destination M.Socksaddr) {
	leaf := RealTag(member, N.NetworkTCP)
	if leaf == "" {
		return
	}
	count := g.penaltyAddAt(leaf, time.Now())
	g.logger.Debug("lx penalty: ", member.Tag(), " +1 = ", count, " for ", destination, ", opened via ", via.Tag())
	if g.maybeForceRetest() {
		return
	}
	if count >= penaltyBad {
		g.leaveBad(leaf, count)
	}
}

// leaveBad moves every selection that holds leaf, which became bad, by S2 at once
// and without Interrupt: the member is alive (S8). In the hold the new held member
// is probed at once when no run of the group is in flight (H7).
func (g *URLTestGroup) leaveBad(leaf string, count int32) {
	_, hold := g.pol().(*holdPolicy)
	var moved []adapter.Outbound
	g.updateAccess.Lock()
	for _, network := range []string{N.NetworkTCP, N.NetworkUDP} {
		selected := g.selectedFor(network)
		if selected == nil || RealTag(selected, N.NetworkTCP) != leaf {
			continue
		}
		var next adapter.Outbound
		if hold {
			next, _ = g.holdSelect(network, true)
		} else {
			next, _ = g.selectS2(network, nil, false)
		}
		if next == nil || next == selected {
			continue
		}
		if network == N.NetworkUDP {
			g.selectedOutboundUDP.Store(next)
		} else {
			g.selectedOutboundTCP.Store(next)
		}
		g.logger.Info("lx penalty: ", selected.Tag(), " is bad (", count, " penalties), selection moved to ", next.Tag(), " (", network, ")")
		if !containsOutbound(moved, next) {
			moved = append(moved, next)
		}
	}
	g.updateAccess.Unlock()
	if len(moved) == 0 {
		return
	}
	invalidateReachability(g.ctx)
	g.history.NotifyUpdated()
	if hold {
		go g.runGated(func() {
			g.holdCheck(withSingleRequestLx(g.ctx), false, moved)
		})
	}
}

// --- S11: the valve --------------------------------------------------------------

// maybeForceRetest is the valve (S11): every member with history is bad — the
// penalties of the group are reset and a forced run goes, at most once per
// G_valve from the end of the previous run of the valve. It reports whether the
// valve fired.
func (g *URLTestGroup) maybeForceRetest() bool {
	if !g.penaltyTotal() {
		return false
	}
	last := g.lastForcedRetest.Load()
	if !last.IsZero() && time.Since(last) < penaltyForcedRetestGap {
		return false
	}
	if !g.forcedRetestRunning.CompareAndSwap(false, true) {
		return false
	}
	g.logger.Warn("lx penalty: every member with history is bad, penalties reset, forcing a retest")
	g.penaltyResetAll()
	go func() {
		g.CheckOutbounds(g.ctx, true)
		// The gap counts from the end of the run, not its start: a long run over a
		// large dead group does not let the next one start right after it.
		g.lastForcedRetest.Store(time.Now())
		g.forcedRetestRunning.Store(false)
	}()
	return true
}

// penaltyTotal reports whether some member has history and every member with
// history is bad.
func (g *URLTestGroup) penaltyTotal() bool {
	var sawCandidate bool
	now := time.Now()
	for _, member := range g.outbounds {
		if g.memberRecord(member) == nil {
			continue
		}
		sawCandidate = true
		if g.penaltyAt(RealTag(member, N.NetworkTCP), now) < penaltyBad {
			return false
		}
	}
	return sawCandidate
}

func supportsNetwork(detour adapter.Outbound, network string) bool {
	for _, n := range detour.Network() {
		if n == network {
			return true
		}
	}
	return false
}

func containsOutbound(list []adapter.Outbound, outbound adapter.Outbound) bool {
	for _, item := range list {
		if item == outbound {
			return true
		}
	}
	return false
}

// lx:end SPEC 168
