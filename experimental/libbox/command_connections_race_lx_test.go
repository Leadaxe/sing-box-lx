package libbox

import (
	"strconv"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/daemon"
)

// lx: SPEC 016 — one accumulator with a writer per subscriber and readers on other
// goroutines. Without the lock the runtime kills the process: "concurrent map iteration
// and map write". Run with -race.
func TestConnectionsConcurrentAccess(t *testing.T) {
	connections := NewConnections()
	const rounds = 2000
	var group sync.WaitGroup
	for range 2 {
		group.Go(func() {
			for i := range rounds {
				id := strconv.Itoa(i % 64)
				connections.ApplyEvents(&ConnectionEvents{batch: &daemon.ConnectionEvents{
					Reset_: i%500 == 0,
					Events: []*daemon.ConnectionEvent{
						{Type: daemon.ConnectionEventType_CONNECTION_EVENT_NEW, Id: id, Connection: &daemon.Connection{Id: id, CreatedAt: int64(i)}},
						{Type: daemon.ConnectionEventType_CONNECTION_EVENT_UPDATE, Id: id, UplinkDelta: 1, DownlinkDelta: 1},
					},
				}})
			}
		})
	}
	group.Go(func() {
		for i := range rounds {
			connections.Get(strconv.Itoa(i % 64))
		}
	})
	group.Go(func() {
		for range rounds {
			connections.Query(ConnectionStateAll, ConnectionSortByTraffic, "", 10)
		}
	})
	group.Wait()
	if page := connections.Query(ConnectionStateAll, ConnectionSortByDate, "", 0); page.Total == 0 {
		t.Fatal("the accumulator is empty")
	}
}
