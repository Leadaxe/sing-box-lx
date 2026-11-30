package group

// lx:begin SPEC 116 hold: fastest with tolerance: false
//
// The group holds the working node until it fails (ALGORITHM of SPEC 168, H1–H6):
//   - the first selection, and every selection after a failure, is the fastest
//     node with history (no tolerance; the order of the list does not matter);
//   - while the held node answers, the periodic tick probes only the held nodes
//     (TCP selection and, if different, UDP selection), so one node wakes per
//     interval instead of N;
//   - a held node that stops answering escalates the tick to a run over the
//     other nodes, and the failed network moves to the fastest live node; the
//     network whose held node still answers keeps it;
//   - a node that answers is held however slowly it answers (H4);
//   - a "path dead" dial failure moves the selection through the SPEC 054
//     machinery (penaltyFailoverDial → moveSelection), unchanged;
//   - a forced run (manual URLTest, SPEC 054 valve) tests all nodes and
//     re-selects the fastest.
//
// DialContext/ListenPacket are those of fastest: pickForDial reads the held
// selection from selectedOutbound*.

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

// holdCheck is the run of a hold group that is not forced: probe the held nodes
// only; if none is held yet or any of them failed, probe the remaining nodes
// and let the failed network move on. fresh is false for the run of a complaint,
// which probes the held nodes whatever the age of their history (C4).
func (g *URLTestGroup) holdCheck(ctx context.Context, fresh bool) map[string]uint16 {
	held := g.holdHeld()
	result := make(map[string]uint16)
	failed := make(map[string]bool, len(held))
	if len(held) > 0 {
		result = g.testNodes(ctx, held, !fresh)
		if ctx.Err() != nil {
			return result
		}
		for _, node := range held {
			if g.history.LoadURLTestHistory(RealTag(node, N.NetworkTCP)) == nil {
				failed[node.Tag()] = true
			}
		}
		if len(failed) == 0 {
			return result
		}
	}
	// Escalation: the failed held node was just probed, skip it in the full run.
	others := make([]adapter.Outbound, 0, len(g.outbounds))
	for _, detour := range g.outbounds {
		if !failed[detour.Tag()] {
			others = append(others, detour)
		}
	}
	for tag, delay := range g.testNodes(ctx, others, false) {
		result[tag] = delay
	}
	// reselect=false: the network whose held node still answers keeps it; the
	// failed one (no history any more) moves to the fastest live node.
	if g.performSelectionUpdate(false) {
		g.history.NotifyUpdated()
	}
	return result
}

// probeNow probes the given members whatever the age of their history.
func (g *URLTestGroup) probeNow(ctx context.Context, members ...adapter.Outbound) map[string]uint16 {
	return URLTestOutbounds(withProbeAlive(ctx, g.penaltyReset), g.outbound, g.history, g.logger, members, g.link, 0, true)
}

// holdSelect is the selection of a hold group used by performSelectionUpdate.
func (g *URLTestGroup) holdSelect(network string, reselect bool) (adapter.Outbound, bool) {
	// SPEC 054 emergency mode ranks by penalties first, as in fastest.
	if g.penaltyEmergency(network) {
		if best := g.penaltyBest(network, ""); best != nil {
			return best, true
		}
	}
	if !reselect {
		var current adapter.Outbound
		selectedTCP, selectedUDP := g.selectedLx()
		switch network {
		case N.NetworkTCP:
			current = selectedTCP
		case N.NetworkUDP:
			current = selectedUDP
		}
		if current != nil && g.history.LoadURLTestHistory(RealTag(current, N.NetworkTCP)) != nil {
			return current, true
		}
	}
	if fastest := g.fastestByDelay(network); fastest != nil {
		return fastest, true
	}
	// Nothing has history yet: upstream cold start (first node supporting the network).
	return g.Select(network)
}

// selectForUpdate asks the mode for the selection of performSelectionUpdate.
func (g *URLTestGroup) selectForUpdate(network string, reselect bool) (adapter.Outbound, bool) {
	return g.pol().selectFor(network, reselect)
}

// lx:end SPEC 116
