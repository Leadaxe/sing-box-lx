package group

// lx:begin SPEC 116 hold: fastest with tolerance: false
//
// The group holds the working node until it fails (ALGORITHM of SPEC 168, H1–H7):
//   - the first selection, and every selection after a failure, is the fastest
//     good node with history (no tolerance; the order of the list does not
//     matter); no good node — the bad one with the fewest penalties (H1, S2);
//   - while the held node answers, the periodic tick probes only the held nodes
//     (TCP selection and, if different, UDP selection), so one node wakes per
//     interval instead of N (H2);
//   - a held node that stops answering escalates the tick to a run over the
//     other nodes with the urgent switch of S9 and S10; at its end the network
//     that was urgent moves to the fastest good node, the network whose held node
//     still answers keeps it (H3);
//   - a node that answers and is not bad is held however slowly it answers (H4);
//   - the connections are those of fastest: the second attempt and the penalties
//     (H6); a held node that becomes bad is left at once, and the new held node is
//     probed at once (H7, leaveBad);
//   - a forced run tests all nodes, the selected first, with the urgent switch,
//     and re-selects the fastest (H5, fullRun).

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	N "github.com/sagernet/sing/common/network"
)

// holdHeld returns the held nodes (TCP selection, then UDP selection if it
// differs). Empty before the first selection.
func (g *URLTestGroup) holdHeld() []adapter.Outbound {
	held := make([]adapter.Outbound, 0, 2)
	selectedTCP, selectedUDP := g.selectedLx()
	if selectedTCP != nil {
		held = append(held, selectedTCP)
	}
	if selectedUDP != nil && selectedUDP != selectedTCP {
		held = append(held, selectedUDP)
	}
	return held
}

// holdCheck is the run of a hold group that is not forced: probe the members of
// probe (nil: the held ones, H2); if none is held yet or a held one of them failed,
// probe the remaining nodes with the urgent switch and let the failed network move
// on (H3). fresh is false for the run of a complaint and of H7, which probe
// whatever the age of the history (C4).
func (g *URLTestGroup) holdCheck(ctx context.Context, fresh bool, probe []adapter.Outbound) map[string]uint16 {
	held := g.holdHeld()
	if probe == nil {
		probe = held
	}
	result := make(map[string]uint16)
	failed := make(map[string]bool, len(held))
	if len(held) > 0 {
		if len(probe) > 0 {
			result = g.testNodes(ctx, probe, !fresh)
		}
		if ctx.Err() != nil {
			return result
		}
		for _, node := range held {
			if containsOutbound(probe, node) && g.memberRecord(node) == nil {
				failed[node.Tag()] = true
			}
		}
		if len(failed) == 0 {
			return result
		}
	}
	// Escalation: the failed held node was just probed, skip it in the run.
	others := make([]adapter.Outbound, 0, len(g.outbounds))
	for _, detour := range g.outbounds {
		if !failed[detour.Tag()] {
			others = append(others, detour)
		}
	}
	seed := g.freshAnswers(false)
	for _, member := range g.outbounds {
		if delay, answered := result[RealTag(member, N.NetworkTCP)]; answered {
			seed[member.Tag()] = delay
		}
	}
	g.urgentBegin(false, nil, seed)
	for tag, delay := range g.testNodes(ctx, others, false) {
		result[tag] = delay
	}
	urgent := g.urgentEnd()
	// The network that was urgent takes the fastest good node (H3); the other
	// keeps its held node while it answers and is good.
	g.urgent.setReselect(urgent)
	if g.performSelectionUpdate(false) {
		g.history.NotifyUpdated()
	}
	g.urgent.setReselect([2]bool{})
	return result
}

// probeNow probes the given members whatever the age of their history. The hooks
// and the first probes of an outer group's run do not reach this batch.
func (g *URLTestGroup) probeNow(ctx context.Context, members ...adapter.Outbound) map[string]uint16 {
	ctx = withFirstProbesLx(withProbeFailed(withProbeAlive(ctx, nil), nil), nil)
	ctx = withRecheckGroupLx(ctx, g) // SPEC 019, K1
	return URLTestOutbounds(ctx, g.outbound, g.history, g.logger, members, g.link, 0, true)
}

// holdSelect is the selection of a hold group used by performSelectionUpdate:
// the held member while it is alive and good, else the fastest good member (H1,
// H7), else S2 without the tolerance.
func (g *URLTestGroup) holdSelect(network string, reselect bool) (adapter.Outbound, bool) {
	if !reselect {
		if current := g.selectedFor(network); current != nil && g.memberRecord(current) != nil && g.memberPenalty(current) < penaltyBad {
			return current, true
		}
	}
	return g.selectS2(network, nil, false)
}

// selectForUpdate asks the mode for the selection of performSelectionUpdate.
func (g *URLTestGroup) selectForUpdate(network string, reselect bool) (adapter.Outbound, bool) {
	return g.pol().selectFor(network, reselect)
}

// lx:end SPEC 116
