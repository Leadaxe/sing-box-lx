package libbox

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"
)

// SPEC 189 — refusals in the client-side accumulator: kept past the age at which
// closed connections go, replaced by id, removed by the core, absent from Active
// and Closed.
func TestRefused_Accumulator_LX(t *testing.T) {
	refused := func(count int64) *daemon.ConnectionEvent {
		old := time.Now().Add(-time.Hour).UnixMilli()
		return &daemon.ConnectionEvent{
			Type: daemon.ConnectionEventType_CONNECTION_EVENT_REFUSED,
			Id:   "refused-1",
			Connection: &daemon.Connection{
				Id: "refused-1", CreatedAt: old, ClosedAt: old,
				Refused: &daemon.ConnectionRefusal{RuleIndex: 3, Method: "reject", Count: count, FirstAt: old, LastAt: old},
			},
		}
	}
	connections := NewConnections()
	apply := func(events *daemon.ConnectionEvents) { connections.ApplyEvents(&ConnectionEvents{batch: events}) }
	count := func(state int32) (total int32, last Connection) {
		page := connections.Query(state, ConnectionSortByDate, "", 0)
		if len(page.Items) > 0 {
			last = page.Items[0]
		}
		return page.Total, last
	}
	apply(&daemon.ConnectionEvents{Reset_: true, Events: []*daemon.ConnectionEvent{
		{Id: "open", Connection: &daemon.Connection{Id: "open"}},
		refused(1),
	}})
	apply(&daemon.ConnectionEvents{Events: []*daemon.ConnectionEvent{refused(36)}})
	if total, _ := count(ConnectionStateAll); total != 2 {
		t.Fatalf("all = %d, want 2", total)
	}
	if total, _ := count(ConnectionStateActive); total != 1 {
		t.Fatalf("active = %d, want 1", total)
	}
	if total, _ := count(ConnectionStateClosed); total != 0 {
		t.Fatalf("closed = %d, want 0", total)
	}
	if total, last := count(ConnectionStateRefused); total != 1 || last.Refused.Count != 36 || last.Refused.RuleIndex != 3 {
		t.Fatalf("refused = %d, %+v", total, last)
	}
	apply(&daemon.ConnectionEvents{Events: []*daemon.ConnectionEvent{{Type: daemon.ConnectionEventType_CONNECTION_EVENT_REFUSED_REMOVED, Id: "refused-1"}}})
	if total, _ := count(ConnectionStateAll); total != 1 {
		t.Fatalf("after the removal: %d, want 1", total)
	}
}
