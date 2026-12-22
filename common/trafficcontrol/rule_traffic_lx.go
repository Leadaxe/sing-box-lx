//go:build with_lx_command

package trafficcontrol

import (
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxtrace"

	"github.com/gofrs/uuid/v5"
)

// lx: SPEC 167 — traffic per routing rule (П8). Every tracked connection already
// counts its bytes and records the rule that chose its route (nil for the final
// outbound); a closing connection adds its bytes to its rule's sum, and a snapshot
// adds the open connections on top. Nothing runs per packet. The connections of the
// core's own tests (SPEC 139) are left out, as they are of the match counters (П5).

type ruleTrafficLx struct {
	closed map[adapter.Rule]*[2]int64
}

// add runs in leave under closedConnectionsAccess, once per connection.
func (t *ruleTrafficLx) add(metadata *TrackerMetadata) {
	if lxtrace.IsProbeInbound(metadata.Metadata.InboundType) {
		return
	}
	if t.closed == nil {
		t.closed = make(map[adapter.Rule]*[2]int64)
	}
	sum := t.closed[metadata.Rule]
	if sum == nil {
		sum = new([2]int64)
		t.closed[metadata.Rule] = sum
	}
	sum[0] += metadata.Upload.Load()
	sum[1] += metadata.Download.Load()
}

// RuleTrafficLx returns the bytes of the connections each of rules chose the
// route for, closed and open, then those of the final outbound: len(rules)+1
// entries. Rules are matched by identity, so rules must be the router's own
// rule objects (adapter.Router.Rules).
func (m *Manager) RuleTrafficLx(rules []adapter.Rule) (upload []int64, download []int64) {
	upload = make([]int64, len(rules)+1)
	download = make([]int64, len(rules)+1)
	index := make(map[adapter.Rule]int, len(rules)+1)
	for i, rule := range rules {
		index[rule] = i
	}
	index[nil] = len(rules)
	m.closedConnectionsAccess.Lock()
	defer m.closedConnectionsAccess.Unlock()
	for rule, sum := range m.ruleTrafficLx.closed {
		if i, ok := index[rule]; ok {
			upload[i] += sum[0]
			download[i] += sum[1]
		}
	}
	m.connections.Range(func(_ uuid.UUID, tracker Tracker) bool {
		metadata := tracker.Metadata()
		if lxtrace.IsProbeInbound(metadata.Metadata.InboundType) {
			return true
		}
		if i, ok := index[metadata.Rule]; ok {
			upload[i] += metadata.Upload.Load()
			download[i] += metadata.Download.Load()
		}
		return true
	})
	return
}
