package group

// lx:begin SPEC 019 rechecks of a member that was not ready ("re-probes" in the ALGORITHM)
//
// A tunnel node brings its tunnel up in the background after the start, after a
// network change and after a wake of the device, and refuses a dial at once until
// it is up. A run that falls into that window erased the record of the member,
// and the member waited for the next scheduled run (ALGORITHM of SPEC 019, §4.7):
//
//   - a probe that was refused while a tunnel node on its path reports that its
//     tunnel is not up found the member not ready (K1). The sign is the state of
//     the node (adapter.EndpointNotReadyReporter), read right after the refusal;
//   - such a probe of any run starts a series for the member: rechecks
//     recheckSteps after that probe. A member has one series, and a recheck
//     starts none (K2). No run waits for the member;
//   - a recheck is a run of the group out of schedule that probes the members
//     due at that moment. It waits for the run in flight; the rechecks that
//     became overdue meanwhile are one recheck (K3);
//   - the member answered: the series ends and the mode revises the selection by
//     its own rules. Not ready again: the series goes on, the third recheck ends
//     it. Any other failure of a probe of the member ends it (K4, K5);
//   - a network change signal and the closing of the group end every series (K6).

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	N "github.com/sagernet/sing/common/network"
)

// recheckSteps are κ1…κ3: when a member that was not ready is probed again,
// counted from the probe that found it not ready. A variable for the tests of the
// package.
var recheckSteps = []time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second}

// recheckSeries is the series of one member.
type recheckSeries struct {
	member adapter.Outbound
	// start is the probe that found the member not ready, step the index of the
	// next recheck in recheckSteps.
	start time.Time
	step  int
	// signals is the count of the network change signals the probe knew of: a
	// signal ends the series started before it (K6).
	signals uint64
}

// due is when the next recheck of the series falls due.
func (s *recheckSeries) due() time.Time {
	return s.start.Add(recheckSteps[s.step])
}

// recheckBook keeps the series of a group, by member tag, and its one worker.
type recheckBook struct {
	access  sync.Mutex
	series  map[string]*recheckSeries
	working bool
	// changed wakes the worker when a series is added or removed.
	changed chan struct{}
}

type recheckGroupKey struct{}

// withRecheckGroupLx attaches the group whose probes these are: a refused probe
// reaches its series through the context of the batch.
func withRecheckGroupLx(ctx context.Context, g *URLTestGroup) context.Context {
	return context.WithValue(ctx, recheckGroupKey{}, g)
}

type recheckRunKey struct{}

// withRecheckRunLx marks the probes of a recheck: they start no series (K2).
func withRecheckRunLx(ctx context.Context) context.Context {
	return context.WithValue(ctx, recheckRunKey{}, true)
}

func recheckRunLx(ctx context.Context) bool {
	inRecheck, _ := ctx.Value(recheckRunKey{}).(bool)
	return inRecheck
}

// probeRefusedLx takes a failed probe of member, whose leaf was leaf, for the
// group of ctx, if any.
func probeRefusedLx(ctx context.Context, member string, leaf string, err error) {
	if g, _ := ctx.Value(recheckGroupKey{}).(*URLTestGroup); g != nil {
		g.recheckFailed(ctx, member, leaf, err)
	}
}

// notReadyLx is K1 for a probe through leaf that failed with err: the probe was
// refused, not silent until its deadline, and a tunnel node on its path — the
// leaf or a node it dials through — reports that its tunnel is not up.
func (g *URLTestGroup) notReadyLx(leaf string, err error) bool {
	if g.outbound == nil || leaf == "" || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return false
	}
	visited := make(map[string]bool)
	var visit func(tag string) bool
	visit = func(tag string) bool {
		if visited[tag] {
			return false
		}
		visited[tag] = true
		node, loaded := g.outbound.Outbound(tag) // endpoints included
		if !loaded {
			return false
		}
		if _, isGroup := node.(adapter.OutboundGroup); isGroup {
			return false
		}
		if reporter, isReporter := node.(adapter.EndpointNotReadyReporter); isReporter && reporter.EndpointNotReady() {
			return true
		}
		for _, dependency := range node.Dependencies() {
			if visit(dependency) {
				return true
			}
		}
		return false
	}
	return visit(leaf)
}

// recheckFailed takes a failed probe of the member tagged member. Not ready: the
// member gets a series, unless it has one or the probe is a recheck (K2). Any
// other failure ends the series of the member: an ordinary death (K4).
func (g *URLTestGroup) recheckFailed(ctx context.Context, member string, leaf string, err error) {
	var target adapter.Outbound
	for _, candidate := range g.outbounds {
		if candidate.Tag() == member {
			target = candidate
			break
		}
	}
	if target == nil {
		return
	}
	notReady := g.notReadyLx(leaf, err)
	signals := max(runSignalsLx(ctx), g.runs.knownSignals())
	book := &g.rechecks
	book.access.Lock()
	_, has := book.series[member]
	switch {
	case has && !notReady:
		delete(book.series, member)
		book.signalLocked()
	case !has && notReady && !recheckRunLx(ctx) && g.ctx.Err() == nil:
		if book.series == nil {
			book.series = make(map[string]*recheckSeries)
		}
		book.series[member] = &recheckSeries{member: target, start: time.Now(), signals: signals}
		g.logger.Info("urltest: ", g.groupTag, " ", member, " is not ready, rechecks follow")
		if !book.working {
			book.working = true
			book.changed = make(chan struct{}, 1)
			go g.recheckLoop()
		} else {
			book.signalLocked()
		}
	}
	book.access.Unlock()
}

// signalLocked wakes the worker; the caller holds access.
func (book *recheckBook) signalLocked() {
	if book.changed == nil {
		return
	}
	select {
	case book.changed <- struct{}{}:
	default:
	}
}

// clear ends the series started before the network change signal numbered
// signals (K6). A series of the run that answers the signal stays: the run of a
// parent may reach the group before the signal does.
func (book *recheckBook) clear(signals uint64) {
	book.access.Lock()
	defer book.access.Unlock()
	for tag, series := range book.series {
		if series.signals < signals {
			delete(book.series, tag)
		}
	}
	book.signalLocked()
}

// count is the number of the series in flight.
func (book *recheckBook) count() int {
	book.access.Lock()
	defer book.access.Unlock()
	return len(book.series)
}

// recheckLoop is the worker of the series of the group: it sleeps until the
// earliest recheck falls due and ends with the last series or with the group.
func (g *URLTestGroup) recheckLoop() {
	book := &g.rechecks
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		book.access.Lock()
		if len(book.series) == 0 || g.ctx.Err() != nil {
			book.series = nil
			book.working, book.changed = false, nil
			book.access.Unlock()
			return
		}
		var next time.Time
		for _, series := range book.series {
			if due := series.due(); next.IsZero() || due.Before(next) {
				next = due
			}
		}
		changed := book.changed
		book.access.Unlock()
		if wait := time.Until(next); wait > 0 {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(wait)
			select {
			case <-timer.C:
			case <-changed:
				continue
			case <-g.ctx.Done():
				continue
			}
		}
		if !g.runRecheck(g.recheckDue) {
			continue // the group closed while the recheck waited for its turn
		}
	}
}

// runRecheck runs fn as a run of the group that is not forced, after the run in
// flight, if any (K3). It reports false when the group closed first.
func (g *URLTestGroup) runRecheck(fn func()) bool {
	gate := &g.runs
	for {
		gate.access.Lock()
		if !gate.running {
			if g.ctx.Err() != nil {
				gate.access.Unlock()
				return false
			}
			gate.begin(false, gate.signals).recheck = true
			gate.access.Unlock()
			break
		}
		run := gate.run
		gate.access.Unlock()
		select {
		case <-run.done:
		case <-g.ctx.Done():
			return false
		}
	}
	defer func() {
		gate.access.Lock()
		gate.end()
		gate.access.Unlock()
	}()
	gate.slotWrite.Lock() // as runLx: a write of a slot in progress ends first
	gate.slotWrite.Unlock()
	if !g.checking.Swap(true) {
		defer g.checking.Store(false)
	}
	fn()
	return true
}

// recheckDue is the body of a recheck: the members whose recheck is due are
// probed by the mode, and their series end or move on (K3, K4).
func (g *URLTestGroup) recheckDue() {
	book := &g.rechecks
	mode, _ := g.pol().(rechecker)
	skipAll := mode == nil || g.pause != nil && g.pause.IsDevicePaused() || g.probeGatedLx()
	now := time.Now()
	var members []adapter.Outbound
	book.access.Lock()
	for tag, series := range book.series {
		if series.due().After(now) {
			continue
		}
		if skipAll || g.memberRecord(series.member) != nil || mode.recheckSkip(series.member) {
			delete(book.series, tag) // answered meanwhile, or no recheck here (K3, K5)
			continue
		}
		members = append(members, series.member)
	}
	book.access.Unlock()
	if len(members) == 0 {
		return
	}
	// The order of the list, not of the map.
	ordered := make([]adapter.Outbound, 0, len(members))
	for _, member := range g.outbounds {
		if containsOutbound(members, member) {
			ordered = append(ordered, member)
		}
	}
	g.logger.Debug("urltest: ", g.groupTag, " recheck of ", len(ordered), " member(s) that were not ready")
	mode.recheckRun(withRecheckRunLx(g.ctx), ordered)
	if g.ctx.Err() != nil {
		return // cut short by the closing of the group: it says nothing (K4)
	}
	now = time.Now()
	book.access.Lock()
	for _, member := range ordered {
		tag := member.Tag()
		series, has := book.series[tag]
		if !has {
			continue // ended by its probe: an ordinary death
		}
		if g.memberRecord(member) != nil {
			delete(book.series, tag)
			g.logger.Info("urltest: ", g.groupTag, " ", tag, " is ready: ", g.memberStateLx(member))
			continue
		}
		// Not ready again: the first step still ahead; the overdue ones merged
		// into this recheck.
		for series.step < len(recheckSteps) && !series.due().After(now) {
			series.step++
		}
		if series.step >= len(recheckSteps) {
			delete(book.series, tag)
			g.logger.Info("urltest: ", g.groupTag, " ", tag, " is still not ready, it waits for the next run")
		}
	}
	book.access.Unlock()
}

// rechecker is the part of a mode that rechecks the members that were not ready
// (K5).
type rechecker interface {
	// recheckSkip tells that member gets no recheck now: its series ends.
	recheckSkip(member adapter.Outbound) bool
	// recheckRun probes members and revises the selection by the rules of the
	// mode.
	recheckRun(ctx context.Context, members []adapter.Outbound)
}

// --- fastest ---------------------------------------------------------------------

func (p *fastestPolicy) recheckSkip(member adapter.Outbound) bool { return false }

// recheckRun probes the members only. A selection without history or bad moves by
// S2; a selection alive and good moves only to a rechecked member that is faster
// than it by more than the tolerance (K5, I16).
func (p *fastestPolicy) recheckRun(ctx context.Context, members []adapter.Outbound) {
	p.g.probeNow(withSingleRequestLx(ctx), members...)
	p.g.reselectLost()
	p.g.recheckSelect(members)
}

// recheckSelect moves the selection of a network that is alive and good to the
// fastest of members that answered, is good, declares the network and is faster
// than the selection by more than the tolerance. No other member is compared.
func (g *URLTestGroup) recheckSelect(members []adapter.Outbound) {
	var moved bool
	now := time.Now()
	g.updateAccess.Lock()
	for _, network := range urgentNetworks {
		selected := g.selectedFor(network)
		if selected == nil {
			continue
		}
		current := g.memberRecord(selected)
		if current == nil || g.memberPenalty(selected) >= penaltyBad {
			continue // reselectLost found nobody to move to
		}
		var (
			best  adapter.Outbound
			delay uint16
		)
		for _, member := range members {
			if member == selected || !supportsNetwork(member, network) {
				continue
			}
			record := g.memberRecord(member)
			if record == nil || g.penaltyAt(RealTag(member, N.NetworkTCP), now) >= penaltyBad {
				continue
			}
			if uint32(record.Delay)+uint32(g.tolerance) >= uint32(current.Delay) {
				continue
			}
			if best == nil || record.Delay < delay {
				best, delay = member, record.Delay
			}
		}
		if best == nil {
			continue
		}
		if network == N.NetworkUDP {
			g.selectedOutboundUDP.Store(best)
		} else {
			g.selectedOutboundTCP.Store(best)
		}
		g.logSwitchLx(network, selected, best)
		moved = true
	}
	g.updateAccess.Unlock()
	if !moved {
		return
	}
	g.interruptGroup.Interrupt(g.interruptExternalConnections)
	invalidateReachability(g.ctx)
	g.history.NotifyUpdated()
}

// --- hold ------------------------------------------------------------------------

// recheckRun probes the members only: a held member that is alive and good stays
// (H4), a network whose held member has no history or is bad moves to the fastest
// good one (H1).
func (p *holdPolicy) recheckRun(ctx context.Context, members []adapter.Outbound) {
	p.g.probeNow(withSingleRequestLx(ctx), members...)
	p.g.reselectLost()
}

// --- failover --------------------------------------------------------------------

// recheckSkip: a member below a selected one that is alive gets no probe (A5).
func (p *orderedPolicy) recheckSkip(member adapter.Outbound) bool {
	current := p.current()
	if current == nil || !p.alive(current) {
		return false
	}
	for _, candidate := range p.g.outbounds {
		switch candidate {
		case member:
			return false // at or above the selected one
		case current:
			return true
		}
	}
	return false
}

// recheckRun is the walk of the mode with every probe made whatever the age of
// the history: the selected member and those above it, the return upwards by two
// answers (F4), the ladder under a silent selected member (F6).
func (p *orderedPolicy) recheckRun(ctx context.Context, members []adapter.Outbound) {
	p.run(withSingleRequestLx(ctx), true)
}

// --- balancer --------------------------------------------------------------------

func (p *balancerPolicy) recheckSkip(member adapter.Outbound) bool { return false }

// recheckRun probes the members one request each. An answer writes the history,
// and the member takes an empty slot or the slot of a dead node by the fill of
// SPEC 019; a live slot stays. A failure erases nothing and changes no mark of the
// balancer.
func (p *balancerPolicy) recheckRun(ctx context.Context, members []adapter.Outbound) {
	g := p.g
	var wait sync.WaitGroup
	slots := make(chan struct{}, 10) // as many probes at once as a batch makes
	for _, member := range members {
		wait.Add(1)
		go func() {
			defer wait.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			before := RealTag(member, N.NetworkTCP)
			result := probeOnceLx(ctx, C.TCPTimeout, g.link, member)
			if result.err != nil {
				if ctx.Err() == nil {
					g.logger.Debug("outbound ", member.Tag(), " unavailable: ", result.err)
					g.recheckFailed(ctx, member.Tag(), before, result.err)
				}
				return
			}
			leaf := RealTag(member, N.NetworkTCP)
			if leaf == "" {
				return
			}
			g.logger.Debug("outbound ", member.Tag(), " available: ", result.delay, "ms")
			g.history.StoreURLTestHistory(leaf, &adapter.URLTestHistory{Time: time.Now(), Delay: result.delay})
			g.rrFillOnAlive(nil, member.Tag())
		}()
	}
	wait.Wait()
}

// lx:end SPEC 019
