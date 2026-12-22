package group

// lx:begin SPEC 168 the run over every member of fastest and the hold (S1, S9, S10)
//
// A run over every member of a large group lasts minutes (N/10 probes of up to
// 15 s). The selection does not wait for its end when the selected member has no
// history (ALGORITHM of SPEC 168, §5.1):
//
//   - the selected members are probed first: the TCP selection, then the UDP
//     selection if it differs, then the rest in the order of the list (S1);
//   - a network is urgent while its selected member has no history: there is no
//     selection yet (the cold start), its probe in this run did not answer, or its
//     history was erased before. An urgent network moves at once to the fastest
//     member that answered in this run and declares the network, the good before
//     the bad; with no answer yet, to the first one that answers. A member the
//     scheduled run skipped for its fresh history counts as answered. The move
//     interrupts the connections as any move does, on the cold start too (S9);
//   - the history of a selected member whose probe did not answer is erased at
//     once. From the first urgent state of the run the answers gathered so far go
//     to the storage at once, and every later answer as it comes; a run with no
//     urgent state writes its history in one batch at its end, as upstream (S10);
//   - while the selected member has history the selection does not move by speed
//     before the end of the run (I11); at the end the mode makes its final choice
//     (S2; in the hold — the fastest for the network that was urgent, H3, H5).
//
// The batch is upstream's: the run reaches it through the probe hooks of the
// batch (probeAliveLx, probeFailedLx) and starts its first members itself
// (testGroupMemberLx), so the first probes take the first places of the batch.

import (
	"context"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	N "github.com/sagernet/sing/common/network"
)

// urgentNetworks are the two selections of a group (S4).
var urgentNetworks = [2]string{N.NetworkTCP, N.NetworkUDP}

// urgentRun is the state of the run over every member in flight.
type urgentRun struct {
	access   sync.Mutex
	active   bool
	forced   bool
	flushing bool                               // S10: the answers go to the storage as they come
	first    []string                           // S1: the members the run starts first
	leaves   map[string][]adapter.Outbound      // leaf → the members that resolve to it
	answered map[string]uint16                  // member tag → its delay in this run
	pending  map[string]*adapter.URLTestHistory // leaf → an answer not written yet
	urgent   [2]bool                            // the network was urgent in this run
	moved    [2]bool                            // the network moved urgently in this run
	reselect [2]bool                            // the hold: the final choice of the network is the fastest (H3)
	lastEnd  int64                              // rrClock of the end of the last run over every member
}

// urgentIndex is the index of network in urgentNetworks.
func urgentIndex(network string) int {
	if network == N.NetworkUDP {
		return 1
	}
	return 0
}

// orderS1 is the order of the probes of a run over every member (S1).
func (g *URLTestGroup) orderS1() (ordered []adapter.Outbound, first []string) {
	selectedTCP, selectedUDP := g.selectedLx()
	ordered = make([]adapter.Outbound, 0, len(g.outbounds))
	for _, selected := range []adapter.Outbound{selectedTCP, selectedUDP} {
		if selected == nil || containsOutbound(ordered, selected) || !containsOutbound(g.outbounds, selected) {
			continue
		}
		ordered = append(ordered, selected)
		first = append(first, selected.Tag())
	}
	for _, member := range g.outbounds {
		if !containsOutbound(ordered, member) {
			ordered = append(ordered, member)
		}
	}
	return ordered, first
}

// freshAnswers is the members the scheduled run skips for their fresh history,
// with their delay: they count as answered (S9, C2). The window is the one
// testNodesTick takes. A forced run skips nobody.
func (g *URLTestGroup) freshAnswers(force bool) map[string]uint16 {
	answered := make(map[string]uint16)
	if force {
		return answered
	}
	var lastEnd time.Time
	if mark := g.lastTickRunEnd.Load(); mark != 0 {
		lastEnd = rrTime(mark)
	}
	window := tickFreshWindow(g.interval, lastEnd, time.Now())
	for _, member := range g.outbounds {
		if record := g.memberRecord(member); record != nil && time.Since(record.Time) < window {
			answered[member.Tag()] = record.Delay
		}
	}
	return answered
}

// fullRun is the run over every member of fastest (S1, S3) and the forced run of
// the hold (H5): the selected members first, the urgent switch while it runs, then
// finish, the final choice of the mode.
func (g *URLTestGroup) fullRun(ctx context.Context, force bool, finish func()) map[string]uint16 {
	ordered, first := g.orderS1()
	g.urgentBegin(force, first, g.freshAnswers(force))
	result := g.testNodes(ctx, ordered, force)
	g.urgentEnd()
	finish()
	g.history.NotifyUpdated()
	return result
}

// urgentBegin begins a run over every member; seed is member tag → delay of the
// members that count as answered from its start. A network urgent at the start
// (no selection, no history of the selection) moves at once if a seed declares it.
func (g *URLTestGroup) urgentBegin(force bool, first []string, seed map[string]uint16) {
	u := &g.urgent
	leaves := make(map[string][]adapter.Outbound, len(g.outbounds))
	for _, member := range g.outbounds {
		if leaf := RealTag(member, N.NetworkTCP); leaf != "" {
			leaves[leaf] = append(leaves[leaf], member)
		}
	}
	if seed == nil {
		seed = make(map[string]uint16)
	}
	u.access.Lock()
	u.active, u.forced, u.flushing = true, force, false
	u.first, u.leaves, u.answered = first, leaves, seed
	u.pending = make(map[string]*adapter.URLTestHistory)
	u.urgent, u.moved = [2]bool{}, [2]bool{}
	u.access.Unlock()
	g.urgentStep()
}

// urgentEnd ends the run and returns the networks that were urgent in it.
func (g *URLTestGroup) urgentEnd() [2]bool {
	u := &g.urgent
	u.access.Lock()
	defer u.access.Unlock()
	u.active, u.flushing = false, false
	u.first, u.leaves, u.answered, u.pending = nil, nil, nil, nil
	u.lastEnd = rrClock(time.Now())
	return u.urgent
}

// urgentAnswer takes an answer of a probe of the run (S9, S10).
func (g *URLTestGroup) urgentAnswer(leaf string, delay uint16) {
	u := &g.urgent
	u.access.Lock()
	if !u.active {
		u.access.Unlock()
		return
	}
	for _, member := range u.leaves[leaf] {
		u.answered[member.Tag()] = delay
	}
	history := &adapter.URLTestHistory{Time: time.Now(), Delay: delay}
	flushing := u.flushing
	if !flushing {
		u.pending[leaf] = history
	}
	u.access.Unlock()
	if flushing {
		g.history.StoreURLTestHistory(leaf, history)
	}
	g.urgentStep()
}

// urgentFailed takes a failed probe of the run: the history of a selected member
// is erased at once (S10), and its network becomes urgent (S9).
func (g *URLTestGroup) urgentFailed(leaf string) {
	u := &g.urgent
	u.access.Lock()
	active := u.active
	u.access.Unlock()
	if !active || leaf == "" {
		return
	}
	selected := false
	for _, network := range urgentNetworks {
		if member := g.selectedFor(network); member != nil && RealTag(member, N.NetworkTCP) == leaf {
			selected = true
		}
	}
	if !selected {
		return
	}
	g.history.DeleteURLTestHistory(leaf)
	g.urgentStep()
}

type urgentMove struct {
	network  string
	from, to adapter.Outbound
}

// urgentStep moves every urgent network to the fastest member that answered in
// the run (S9); the first urgent state of the run writes the answers gathered so
// far (S10).
func (g *URLTestGroup) urgentStep() {
	u := &g.urgent
	var (
		flush map[string]*adapter.URLTestHistory
		moves []urgentMove
	)
	u.access.Lock()
	if !u.active {
		u.access.Unlock()
		return
	}
	for index, network := range urgentNetworks {
		if g.firstDeclaring(network) == nil {
			continue
		}
		selected := g.selectedFor(network)
		if selected != nil && g.memberRecord(selected) != nil {
			continue
		}
		u.urgent[index] = true
		if !u.flushing {
			u.flushing = true
			flush, u.pending = u.pending, make(map[string]*adapter.URLTestHistory)
		}
		if next := u.fastestAnswered(g, network); next != nil && next != selected {
			moves = append(moves, urgentMove{network: network, from: selected, to: next})
		}
	}
	u.access.Unlock()
	for leaf, history := range flush {
		g.history.StoreURLTestHistory(leaf, history)
	}
	if len(moves) > 0 {
		g.urgentMove(moves)
	}
}

// fastestAnswered is the first member in the order of S2 among those that
// answered in the run and declare network.
func (u *urgentRun) fastestAnswered(g *URLTestGroup, network string) adapter.Outbound {
	var (
		best rankedMember
		ok   bool
	)
	now := time.Now()
	for _, member := range g.outbounds {
		delay, answered := u.answered[member.Tag()]
		if !answered || !supportsNetwork(member, network) {
			continue
		}
		candidate := rankedMember{member: member, delay: delay, penalty: g.penaltyAt(RealTag(member, N.NetworkTCP), now)}
		if !ok || candidate.before(best) {
			best, ok = candidate, true
		}
	}
	if !ok {
		return nil
	}
	return best.member
}

// urgentMove applies the urgent moves: an ordinary change of the selection, which
// interrupts the connections by interrupt_exist_connections, on the cold start too
// (S9, I13).
func (g *URLTestGroup) urgentMove(moves []urgentMove) {
	var moved bool
	g.updateAccess.Lock()
	for _, move := range moves {
		var swapped bool
		if move.network == N.NetworkUDP {
			swapped = g.selectedOutboundUDP.CompareAndSwap(move.from, move.to)
		} else {
			swapped = g.selectedOutboundTCP.CompareAndSwap(move.from, move.to)
		}
		if !swapped {
			continue // the selection moved meanwhile
		}
		moved = true
		from := "none"
		if move.from != nil {
			from = move.from.Tag()
		}
		g.logger.Info("urltest: ", g.groupTag, " urgent switch (", move.network, "): ", from, " -> ", move.to.Tag())
		u := &g.urgent
		u.access.Lock()
		u.moved[urgentIndex(move.network)] = true
		u.access.Unlock()
	}
	g.updateAccess.Unlock()
	if !moved {
		return
	}
	g.interruptGroup.Interrupt(g.interruptExternalConnections)
	invalidateReachability(g.ctx)
	g.history.NotifyUpdated()
}

// reselectFor reports whether the final choice of the hold for network is the
// fastest member: the network was urgent in the run that ends (H3).
func (u *urgentRun) reselectFor(network string) bool {
	u.access.Lock()
	defer u.access.Unlock()
	return u.reselect[urgentIndex(network)]
}

func (u *urgentRun) setReselect(reselect [2]bool) {
	u.access.Lock()
	defer u.access.Unlock()
	u.reselect = reselect
}

// state is the state of the run for the status: an urgent move in the run in
// flight, the end of the last run over every member.
func (u *urgentRun) state() (active bool, moved bool, lastEnd int64) {
	u.access.Lock()
	defer u.access.Unlock()
	return u.active, u.active && (u.moved[0] || u.moved[1]), u.lastEnd
}

// --- the selection off a lost member -----------------------------------------------

// reselectLost moves every selection whose member lost its history or became bad
// (a run that is not over every member: a complaint, C4); a member alive and good
// stays — the move by speed belongs to the end of a run over every member (I11).
// A move off a member without history interrupts the connections, a move off a
// bad one does not (I13).
func (g *URLTestGroup) reselectLost() {
	g.leaveSelected(func(selected adapter.Outbound) (leave, interrupt bool) {
		dead := g.memberRecord(selected) == nil
		return dead || g.memberPenalty(selected) >= penaltyBad, dead
	}, g.logSwitchLx)
}

// leaveSelected moves every selection leave names to the next member of the mode
// (H1, H7 in the hold, S2 without the tolerance in fastest) at once, outside the end
// of a run; logMove writes the line of a move. The connections are interrupted when
// leave asked for it for a selection that moved. It returns the members the
// selections moved to.
func (g *URLTestGroup) leaveSelected(leave func(selected adapter.Outbound) (leave, interrupt bool), logMove func(network string, from, to adapter.Outbound)) (moved []adapter.Outbound) {
	_, hold := g.pol().(*holdPolicy)
	var interrupt bool
	g.updateAccess.Lock()
	for _, network := range urgentNetworks {
		selected := g.selectedFor(network)
		if selected == nil {
			continue
		}
		leaves, interrupts := leave(selected)
		if !leaves {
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
		logMove(network, selected, next)
		interrupt = interrupt || interrupts
		if !containsOutbound(moved, next) {
			moved = append(moved, next)
		}
	}
	g.updateAccess.Unlock()
	if interrupt {
		g.interruptGroup.Interrupt(g.interruptExternalConnections)
	}
	if len(moved) > 0 {
		invalidateReachability(g.ctx)
		g.history.NotifyUpdated()
	}
	return moved
}

// --- the first probes of the batch (S1) --------------------------------------------

type runProbesKey struct{}

// firstProbes are the members a run over every member starts before the others:
// the batch starts every probe at once and they race for its places, so the rest
// of the batch is held back until every first probe has its place.
type firstProbes struct {
	access  sync.Mutex
	pending map[string]bool
	done    chan struct{}
}

// firstProbes returns the first probes of the run in flight among outbounds; nil
// outside a run over every member.
func (u *urgentRun) firstProbes(outbounds []adapter.Outbound) *firstProbes {
	u.access.Lock()
	defer u.access.Unlock()
	if !u.active || len(u.first) == 0 {
		return nil
	}
	first := &firstProbes{pending: make(map[string]bool), done: make(chan struct{})}
	for _, tag := range u.first {
		for _, outbound := range outbounds {
			if outbound.Tag() == tag {
				first.pending[tag] = true
			}
		}
	}
	if len(first.pending) == 0 {
		return nil
	}
	return first
}

// withFirstProbesLx attaches the first probes of the batch of ctx; nil detaches
// those of an outer group.
func withFirstProbesLx(ctx context.Context, first *firstProbes) context.Context {
	return context.WithValue(ctx, runProbesKey{}, first)
}

func firstProbesLx(ctx context.Context) *firstProbes {
	first, _ := ctx.Value(runProbesKey{}).(*firstProbes)
	return first
}

// has reports whether tag is a first probe.
func (f *firstProbes) has(tag string) bool {
	if f == nil {
		return false
	}
	f.access.Lock()
	defer f.access.Unlock()
	_, first := f.pending[tag]
	return first
}

// started marks the probe of tag started (or skipped).
func (f *firstProbes) started(tag string) {
	if f == nil {
		return
	}
	f.access.Lock()
	defer f.access.Unlock()
	if !f.pending[tag] {
		return
	}
	f.pending[tag] = false
	for _, waiting := range f.pending {
		if waiting {
			return
		}
	}
	close(f.done)
}

// wait holds the caller until every first probe started.
func (f *firstProbes) wait(ctx context.Context) {
	if f == nil {
		return
	}
	select {
	case <-f.done:
	case <-ctx.Done():
	}
}

// --- the network change ------------------------------------------------------------

// networkChangedLx is the part of a network change that does not depend on the
// run: the self-heal of the balancer freezes (SPEC 138), the penalties of the group
// are reset, also when the run is skipped (SPEC 168, N3), and the forced runs
// started before the signal answer no request any more (N1).
func (s *URLTest) networkChangedLx() {
	s.rrNetworkChanged()
	signals := s.networkSignals.Add(1)
	if group := s.group; group != nil {
		group.penaltyResetAll()
		group.runs.noteSignals(signals)
		group.rechecks.clear(signals) // SPEC 019, K6 — the run of the signal starts the series anew
	}
}

// lx:end SPEC 168
