package group

// lx:begin SPEC 168 ordered failover
//
// mode: failover is the first live member in the order of the list (ALGORITHM of
// SPEC 168, F1–F11). One member is selected, the same for TCP and UDP.
//
//   - a run probes the selected member and every member above it (F2); the
//     members below get no probe while the selected one answers;
//   - the selected member answered and a member above answered too: the answered
//     ones are probed again orderedConfirm later, and the group moves to the
//     topmost that answered twice (F4);
//   - the selected member is waited for until its probe ends: it answers and
//     stays, or it fails. While it keeps silent, the ladder looks for the
//     alternative (F6): orderedWait after the start the next member below is
//     probed, and every orderedStep without an answer, or at once when the lowest
//     probed member failed, one more member below joins, the earlier probes still
//     running. A member that answers stops the ladder from going lower;
//   - the selected member failed: the group moves to the topmost member that
//     answered, above (F5) or below (F6). A member above the answered one that is
//     still silent keeps its priority for orderedWait from the start of its probe.
//     The probes left are cancelled, and a cancelled probe writes nothing. Nobody
//     answered — back to the first member (F7);
//   - a group runs one ladder at a time: it is a run, and one run of a group is
//     in flight;
//   - an error of an open is a complaint: a run out of schedule, limited per
//     member (F9). A TCP connection that did not open is opened once more through
//     the alternative the ladder has found, else through the next member of the
//     list; the selection does not move by it, only a run moves it (F8);
//   - a forced run is the same walk.
//
// The penalties of SPEC 168 (S7, S8, S11) take no part in this mode.

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

const (
	// orderedConfirm is δ: the pause before the second probe of a member above the
	// selected one (F4).
	orderedConfirm = 2 * time.Second
	// orderedWait is ω: how long the selected member may keep silent before the
	// ladder starts, and how long a silent member keeps its priority over an
	// answered one below it (F6).
	orderedWait = 5 * time.Second
	// orderedStep is σ: how long the ladder waits for an answer before one more
	// member below joins (F6).
	orderedStep = time.Second
)

// orderedPolicy is mode: failover.
type orderedPolicy struct {
	g *URLTestGroup
	s *URLTest
	// confirm, wait and step are orderedConfirm, orderedWait and orderedStep;
	// tests shorten them.
	confirm time.Duration
	wait    time.Duration
	step    time.Duration
	// found is the alternative the ladder of the run in flight has found: the
	// retry of a connection goes through it (F8).
	found common.TypedValue[adapter.Outbound]
}

func (p *orderedPolicy) mode() string { return C.URLTestModeFailover }

// current is the selected member: the first of the list before the first run (F1).
func (p *orderedPolicy) current() adapter.Outbound {
	if selected, _ := p.g.selectedLx(); selected != nil {
		return selected
	}
	if len(p.g.outbounds) == 0 {
		return nil
	}
	return p.g.outbounds[0]
}

func (p *orderedPolicy) alive(member adapter.Outbound) bool {
	return p.g.history.LoadURLTestHistory(RealTag(member, N.NetworkTCP)) != nil
}

func (p *orderedPolicy) scheduledRun(ctx context.Context) (map[string]uint16, bool) {
	return p.run(withSingleRequestLx(ctx), false), true
}

func (p *orderedPolicy) forcedRun(ctx context.Context) (map[string]uint16, bool) {
	return p.run(ctx, true), true
}

// afterFullRun is not reached: both runs are the walk of this mode.
func (p *orderedPolicy) afterFullRun(force bool) {}

// complaintRun is the walk with every probe made whatever the age of the history
// (C4); it is not a forced run, so a urltest member gets one request (G1).
func (p *orderedPolicy) complaintRun(ctx context.Context, members ...adapter.Outbound) {
	p.run(withSingleRequestLx(ctx), true)
}

// run is the walk F2–F7. force probes whatever the age of the history; a run of
// the ticker keeps the freshness of SPEC 125.
func (p *orderedPolicy) run(ctx context.Context, force bool) map[string]uint16 {
	g := p.g
	current := p.current()
	if current == nil {
		return make(map[string]uint16)
	}
	count := len(g.outbounds)
	position := 0
	for i, member := range g.outbounds {
		if member == current {
			position = i
			break
		}
	}
	wait, step := p.wait, p.step
	if wait == 0 {
		wait = orderedWait
	}
	if step == 0 {
		step = orderedStep
	}
	defer p.found.Store(nil)

	// Every probe of the run is one goroutine. The probes of the ladder run on
	// their own context: the answer of the selected member cancels them, and a
	// cancelled probe writes nothing.
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ladderCtx, cancelLadder := context.WithCancel(runCtx)
	defer cancelLadder()
	var (
		access sync.Mutex
		result = make(map[string]uint16)
		closed bool
	)
	finish := func() map[string]uint16 {
		access.Lock()
		defer access.Unlock()
		closed = true
		return result
	}
	type answer struct {
		index int
		alive bool
	}
	const (
		probing = iota
		answered
		failed
	)
	answers := make(chan answer, count)
	state := make([]int, count)
	startedAt := make([]time.Time, count)
	inFlight := 0
	launch := func(index int, onLadder bool, now time.Time) {
		member := g.outbounds[index]
		startedAt[index] = now
		inFlight++
		go func() {
			probeCtx := runCtx
			var probed map[string]uint16
			if onLadder {
				probeCtx = ladderCtx
				probed = g.probeNow(probeCtx, member)
			} else {
				probed = g.testNodes(probeCtx, []adapter.Outbound{member}, force)
			}
			access.Lock()
			if !closed {
				for tag, delay := range probed {
					result[tag] = delay
				}
			}
			access.Unlock()
			answers <- answer{index, probeCtx.Err() == nil && p.alive(member)}
		}()
	}

	// F2: the selected member and every member above it, at once.
	start := time.Now()
	for index := 0; index <= position; index++ {
		launch(index, false, start)
	}
	lowest := position // the lowest member probed so far
	// nextStep is when one more member below joins; zero when none will.
	var nextStep time.Time
	if position+1 < count {
		nextStep = start.Add(wait)
	}
	stepDown := func(now time.Time) {
		if lowest+1 >= count {
			nextStep = time.Time{}
			return
		}
		lowest++
		launch(lowest, true, now)
		if lowest+1 < count {
			nextStep = now.Add(step)
		} else {
			nextStep = time.Time{}
		}
	}
	// alternative is the topmost member other than the selected one that answered.
	alternative := func() int {
		for index := 0; index <= lowest; index++ {
			if index != position && state[index] == answered {
				return index
			}
		}
		return -1
	}
	// decide moves the selection once the selected member has failed; blocked is
	// when the silent members above the alternative lose their priority.
	decide := func(now time.Time) (done bool, blocked time.Time) {
		found := alternative()
		if found >= 0 {
			for index := 0; index < found; index++ {
				if index == position || state[index] != probing {
					continue
				}
				if until := startedAt[index].Add(wait); now.Before(until) {
					if blocked.IsZero() || until.Before(blocked) {
						blocked = until
					}
				}
			}
			if !blocked.IsZero() {
				return false, blocked
			}
			p.moveTo(g.outbounds[found]) // F5, F6
			return true, blocked
		}
		if inFlight == 0 && lowest+1 >= count {
			p.moveTo(g.outbounds[0]) // F7: nobody answered
			return true, blocked
		}
		return false, blocked
	}

	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		now := time.Now()
		var deadline time.Time
		switch state[position] {
		case answered:
			if headProbing(state[:position]) == 0 {
				return p.settle(ctx, current, position, state, &access, result, finish)
			}
		case failed:
			done, blocked := decide(now)
			if done {
				return finish()
			}
			deadline = blocked
		}
		if state[position] != answered && alternative() < 0 && !nextStep.IsZero() {
			if !now.Before(nextStep) {
				stepDown(now) // F6: one more member below joins
				continue
			}
			if deadline.IsZero() || nextStep.Before(deadline) {
				deadline = nextStep
			}
		}
		var fire <-chan time.Time
		if !deadline.IsZero() {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(deadline.Sub(now))
			fire = timer.C
		}
		select {
		case <-ctx.Done():
			return finish()
		case <-fire:
		case got := <-answers:
			inFlight--
			if state[position] == answered && got.index > position {
				continue // a probe of the cancelled ladder
			}
			if got.alive {
				state[got.index] = answered
			} else {
				state[got.index] = failed
			}
			switch {
			case got.index == position && got.alive:
				cancelLadder() // the selected member answered: it stays, F3 or F4
			case got.index == position:
				if lowest == position && alternative() < 0 {
					stepDown(time.Now()) // the selected member failed before the ladder began
				}
			case got.alive:
				p.found.Store(g.outbounds[alternative()])
			case got.index == lowest && got.index > position && alternative() < 0:
				stepDown(time.Now()) // the lowest probed member failed: the next one at once
			}
		}
	}
}

// headProbing counts the members above the selected one whose probe has not ended.
func headProbing(states []int) int {
	probing := 0
	for _, state := range states {
		if state == 0 {
			probing++
		}
	}
	return probing
}

// settle ends a run whose selected member answered: nothing changes (F3), or the
// members above that answered are probed again after orderedConfirm and the
// group moves to the topmost that answered twice (F4).
func (p *orderedPolicy) settle(ctx context.Context, current adapter.Outbound, position int, state []int, access *sync.Mutex, result map[string]uint16, finish func() map[string]uint16) map[string]uint16 {
	g := p.g
	var above []adapter.Outbound
	for index := 0; index < position; index++ {
		if state[index] == 1 {
			above = append(above, g.outbounds[index])
		}
	}
	if len(above) == 0 {
		p.moveTo(current) // F3; the first run records the selection
		return finish()
	}
	confirm := p.confirm
	if confirm == 0 {
		confirm = orderedConfirm
	}
	select {
	case <-ctx.Done():
		return finish()
	case <-time.After(confirm):
	}
	// One request through a member that is a group, in a forced run too: its own
	// forced run would hand back the result of the first answer (R3).
	confirmed := g.probeNow(withSingleRequestLx(ctx), above...)
	access.Lock()
	for tag, delay := range confirmed {
		result[tag] = delay
	}
	access.Unlock()
	if ctx.Err() != nil {
		return finish()
	}
	for _, member := range above {
		if p.alive(member) {
			p.moveTo(member)
			return finish()
		}
	}
	p.moveTo(current)
	return finish()
}

// moveTo makes member the selection of both networks (I1, F10).
func (p *orderedPolicy) moveTo(member adapter.Outbound) {
	g := p.g
	g.updateAccess.Lock()
	defer g.updateAccess.Unlock()
	previousTCP := g.selectedOutboundTCP.Swap(member)
	previousUDP := g.selectedOutboundUDP.Swap(member)
	if previousTCP == member && previousUDP == member {
		return
	}
	if previousTCP != nil || previousUDP != nil {
		g.logger.Info("urltest failover: selection moved to ", member.Tag())
		g.interruptGroup.Interrupt(g.interruptExternalConnections)
	}
	invalidateReachability(g.ctx)
	g.history.NotifyUpdated()
}

// selectFor keeps the selection: only a run moves it.
func (p *orderedPolicy) selectFor(network string, reselect bool) (adapter.Outbound, bool) {
	current := p.current()
	return current, current != nil
}

func (p *orderedPolicy) selectedNow(network string) adapter.Outbound {
	return p.current()
}

func (p *orderedPolicy) singleSelection() bool { return true }

func (p *orderedPolicy) pick(ctx context.Context, network string, destination M.Socksaddr) (adapter.Outbound, rrPick) {
	current := p.current()
	p.g.traceGroup(ctx, network, current, "")
	return current, rrPick{}
}

func (p *orderedPolicy) dialed(ctx context.Context, network string, outbound adapter.Outbound, conn net.Conn, picked rrPick) net.Conn {
	return conn
}

// erasesOnDialError: an error of a connection is a complaint, not a verdict.
func (p *orderedPolicy) erasesOnDialError(ctx context.Context, network string) bool {
	return false
}

// dialFailed is F8 and F9: the error is a complaint about the selected member, and
// a TCP connection that did not open is opened once through the next member of
// the list — a site that does not open through the selected member may open
// through the next one, and the connections of the moment a member dies are not
// lost. The selection stays where it is whatever the outcome; only the run the
// complaint starts moves it. The client that left gets nothing.
func (p *orderedPolicy) dialFailed(ctx context.Context, network string, destination M.Socksaddr, outbound adapter.Outbound, err error, picked rrPick) (net.Conn, bool) {
	if errors.Is(err, context.Canceled) || ctx.Err() != nil {
		return nil, false // the client left: no complaint, no retry
	}
	g := p.g
	current := p.current()
	if current == nil {
		return nil, false
	}
	// The connection may have been picked before the selection moved: its error
	// is then about the member the group has already left. Nothing to complain
	// about, and the retry goes through the selection of now.
	stale := outbound != current && outbound.Tag() != RealTag(current, N.NetworkTCP)
	if N.NetworkName(network) == N.NetworkUDP { // a connected UDP open: a complaint, no retry (U1)
		if !stale {
			g.complain(ctx, current, N.NetworkUDP)
		}
		return nil, false
	}
	next := current
	if !stale {
		g.complain(ctx, current, N.NetworkTCP)
		next = p.found.Load() // the alternative of the ladder in flight, if it has one
		if next == nil || next == current {
			next = p.below(current)
		}
	}
	if next == nil {
		return nil, false
	}
	g.traceGroup(ctx, network, next, outbound.Tag())
	leafCtx, dialer, leafErr := adapter.ResolveChainLeaf(ctx, next)
	if leafErr != nil {
		return nil, false
	}
	conn, dialErr := dialer.DialContext(leafCtx, network, destination)
	if dialErr != nil {
		g.logger.Error("urltest failover: retry via ", next.Tag(), ": ", E.Cause(dialErr, "dial"))
		return nil, false
	}
	if p.s != nil {
		p.s.logger.InfoContext(ctx, "urltest failover: connection retried via ", next.Tag())
	}
	return conn, true
}

// below is the member after member in the list.
func (p *orderedPolicy) below(member adapter.Outbound) adapter.Outbound {
	for i, candidate := range p.g.outbounds {
		if candidate == member && i+1 < len(p.g.outbounds) {
			return p.g.outbounds[i+1]
		}
	}
	return nil
}

// listenFailed: an error of a UDP open is a complaint (U1); no retry.
func (p *orderedPolicy) listenFailed(ctx context.Context, destination M.Socksaddr, outbound adapter.Outbound, err error, picked rrPick) (net.PacketConn, bool) {
	if current := p.current(); current != nil {
		p.g.complain(ctx, current, N.NetworkUDP)
	}
	return nil, false
}

// warnOrderedUDP tells at the start which members of a failover group cannot open
// UDP: while such a member is selected, UDP through the group fails (F11).
func (s *URLTest) warnOrderedUDP(group *URLTestGroup) {
	if !s.ordered {
		return
	}
	for _, member := range group.outbounds {
		if !supportsNetwork(member, N.NetworkUDP) {
			s.logger.Warn("urltest failover: ", member.Tag(), " does not support UDP: while it is selected, UDP through ", s.Tag(), " fails")
		}
	}
}

// lx:end SPEC 168
