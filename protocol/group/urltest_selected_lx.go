package group

import (
	"strconv"

	"github.com/sagernet/sing-box/adapter"
)

// lx: SPEC 139 — selectedOutboundTCP/UDP are written by performSelectionUpdate
// and by the moves of SPEC 168 (leaveBad, urgentMove, reselectLost), and read by Select, Selected and
// References. Upstream made both fields atomic in 37fffa325; these helpers stay
// as the lx spelling of the same reads and writes.

func (g *URLTestGroup) selectedLx() (tcp, udp adapter.Outbound) {
	return g.selectedOutboundTCP.Load(), g.selectedOutboundUDP.Load()
}

func (g *URLTestGroup) setSelectedTCPLx(outbound adapter.Outbound) {
	g.selectedOutboundTCP.Store(outbound)
}

func (g *URLTestGroup) setSelectedUDPLx(outbound adapter.Outbound) {
	g.selectedOutboundUDP.Store(outbound)
}

// SelectsPerConnectionLx tells the router to hand a routed connection to this
// group instead of the node Selected reports (route/group_resolve_lx.go): the
// pick, penalties and the second attempt run in DialContext.
func (s *URLTest) SelectsPerConnectionLx() {}

// lx: SPEC 168 — logSwitchLx is the INFO line of a change of the selection at the
// end of a run (S2, H3) and after a complaint (S5): from and to with what the
// group knows of each — the delay of the record, the penalties, or no record. The
// urgent switch, the move off a bad member and failover have their own lines.
func (g *URLTestGroup) logSwitchLx(network string, from, to adapter.Outbound) {
	previous := "none"
	if from != nil {
		previous = from.Tag() + " [" + g.memberStateLx(from) + "]"
	}
	g.logger.Info("urltest: ", g.groupTag, " switch (", network, "): ", previous, " -> ", to.Tag(), " [", g.memberStateLx(to), "]")
}

// memberStateLx is what the group knows of member: "no record", or the delay of
// its record with the penalties, if any.
func (g *URLTestGroup) memberStateLx(member adapter.Outbound) string {
	record := g.memberRecord(member)
	if record == nil {
		return "no record"
	}
	state := strconv.Itoa(int(record.Delay)) + "ms"
	if penalty := g.memberPenalty(member); penalty > 0 {
		state += ", " + strconv.Itoa(int(penalty)) + " penalties"
	}
	return state
}
