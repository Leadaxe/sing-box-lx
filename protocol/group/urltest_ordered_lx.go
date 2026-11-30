package group

// lx:begin SPEC 168 ordered failover
//
// mode: failover is the first live member in the order of the list (ALGORITHM of
// SPEC 168, F1–F11). One member is selected, the same for TCP and UDP.
//
//   - a run probes the selected member and every member above it (F2); the
//     members below get no probe while the selected one lives;
//   - the selected member answered and a member above answered too: the answered
//     ones are probed again orderedConfirm later, and the group moves to the
//     topmost that answered twice (F4);
//   - the selected member did not answer: the group moves to the topmost answered
//     member above (F5), else walks the members below one at a time and stops at
//     the first answer (F6); nobody answered — back to the first member (F7);
//   - an error of an open is a complaint: a run out of schedule, limited per
//     member (F9). The connection is not opened through another member: a member
//     below gets no traffic while the selected one is not found dead (F8, I2);
//   - a forced run is the same walk.
//
// The penalties of SPEC 054 take no part in this mode.

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// orderedConfirm is δ: the pause before the second probe of a member above the
// selected one (F4).
const orderedConfirm = 2 * time.Second

// orderedPolicy is mode: failover.
type orderedPolicy struct {
	g *URLTestGroup
	s *URLTest
	// confirm is orderedConfirm; tests shorten it.
	confirm time.Duration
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
func (p *orderedPolicy) complaintRun(ctx context.Context, member adapter.Outbound) {
	p.run(withSingleRequestLx(ctx), true)
}

// run is the walk F2–F7. force probes whatever the age of the history; a run of
// the ticker keeps the freshness of SPEC 125.
func (p *orderedPolicy) run(ctx context.Context, force bool) map[string]uint16 {
	g := p.g
	result := make(map[string]uint16)
	current := p.current()
	if current == nil {
		return result
	}
	position := 0
	for i, member := range g.outbounds {
		if member == current {
			position = i
			break
		}
	}
	merge := func(probed map[string]uint16) {
		for tag, delay := range probed {
			result[tag] = delay
		}
	}
	// F2: the selected member and every member above it.
	merge(g.testNodes(ctx, g.outbounds[:position+1], force))
	if ctx.Err() != nil {
		return result
	}
	var above []adapter.Outbound
	for _, member := range g.outbounds[:position] {
		if p.alive(member) {
			above = append(above, member)
		}
	}
	if p.alive(current) {
		if len(above) == 0 {
			p.moveTo(current) // F3; the first run records the selection
			return result
		}
		// F4: the second probe of the members above that answered.
		confirm := p.confirm
		if confirm == 0 {
			confirm = orderedConfirm
		}
		select {
		case <-ctx.Done():
			return result
		case <-time.After(confirm):
		}
		merge(g.probeNow(ctx, above...))
		if ctx.Err() != nil {
			return result
		}
		for _, member := range above {
			if p.alive(member) {
				p.moveTo(member)
				return result
			}
		}
		p.moveTo(current)
		return result
	}
	// F5: the selected member is dead, a member above answered.
	if len(above) > 0 {
		p.moveTo(above[0])
		return result
	}
	// F6: the walk down, one member at a time.
	for _, member := range g.outbounds[position+1:] {
		merge(g.probeNow(ctx, member))
		if ctx.Err() != nil {
			return result
		}
		if p.alive(member) {
			p.moveTo(member)
			return result
		}
	}
	// F7: nobody answered.
	p.moveTo(g.outbounds[0])
	return result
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
	p.g.traceGroup(ctx, current, "")
	return current, rrPick{}
}

func (p *orderedPolicy) dialed(ctx context.Context, network string, outbound adapter.Outbound, conn net.Conn, picked rrPick) net.Conn {
	return conn
}

// erasesOnDialError: an error of a connection is a complaint, not a verdict.
func (p *orderedPolicy) erasesOnDialError(ctx context.Context, network string) bool {
	return false
}

// dialFailed is F8 and F9: the error is a complaint about the selected member and
// nothing else. The connection is not opened through another member, and the
// selection moves only by the run the complaint starts.
func (p *orderedPolicy) dialFailed(ctx context.Context, network string, destination M.Socksaddr, outbound adapter.Outbound, err error, picked rrPick) (net.Conn, bool) {
	if errors.Is(err, context.Canceled) || ctx.Err() != nil {
		return nil, false // the client left: no complaint
	}
	if current := p.current(); current != nil {
		p.g.complain(ctx, current, N.NetworkName(network))
	}
	return nil, false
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
