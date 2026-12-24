package group

// lx: SPEC 168 — every change of the selection of fastest and of the hold leaves
// an INFO line: the end of a run (S2) and the move after a complaint (S5), which
// were silent, along with the urgent switch and the move off a bad member.

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/logger"
	N "github.com/sagernet/sing/common/network"
)

// infoRecorder keeps the INFO lines of a group.
type infoRecorder struct {
	logger.ContextLogger
	access sync.Mutex
	lines  []string
}

func newInfoRecorder() *infoRecorder {
	return &infoRecorder{ContextLogger: logger.NOP()}
}

func (r *infoRecorder) Info(args ...any) {
	r.access.Lock()
	r.lines = append(r.lines, fmt.Sprint(args...))
	r.access.Unlock()
}

func (r *infoRecorder) has(part string) bool {
	r.access.Lock()
	defer r.access.Unlock()
	for _, line := range r.lines {
		if strings.Contains(line, part) {
			return true
		}
	}
	return false
}

func (r *infoRecorder) all() string {
	r.access.Lock()
	defer r.access.Unlock()
	return strings.Join(r.lines, "\n")
}

// S2: the end of a run that moves the selection to a faster member says so.
func TestSwitchLog_endOfRun(t *testing.T) { onFakeClock(t, testSwitchLog_endOfRun) }

func testSwitchLog_endOfRun(t *testing.T) {
	g, nodes, _ := newUrgentGroup(t, 2, 150*time.Millisecond, func(index int, node *urgentNode) {
		if index == 1 {
			node.latency = 5 * time.Millisecond
		}
	})
	recorder := newInfoRecorder()
	g.logger = recorder
	g.groupTag = "auto"
	storeDelay(g, "m0", 150, 2*time.Minute)
	g.selectedOutboundTCP.Store(nodes[0])
	g.selectedOutboundUDP.Store(nodes[0])
	_, _ = g.urlTest(context.Background(), false)
	if g.selectedOutboundTCP.Load() != adapter.Outbound(nodes[1]) {
		t.Fatal("the end of the run: the fastest by S2")
	}
	for _, network := range []string{N.NetworkTCP, N.NetworkUDP} {
		if want := "urltest: auto switch (" + network + "): m0 ["; !recorder.has(want) || !recorder.has("-> m1 [") {
			t.Fatalf("no line of the switch of %s; the log:\n%s", network, recorder.all())
		}
	}
}

// S5: the member complained about did not answer, its record is erased and the
// selection moves — with a line.
func TestSwitchLog_afterComplaint(t *testing.T) { onFakeClock(t, testSwitchLog_afterComplaint) }

func testSwitchLog_afterComplaint(t *testing.T) {
	g, nodes, _ := newUrgentGroup(t, 2, 5*time.Millisecond, nil)
	recorder := newInfoRecorder()
	g.logger = recorder
	g.groupTag = "auto"
	storeDelay(g, "m0", 10, time.Second)
	storeDelay(g, "m1", 50, time.Second)
	g.selectedOutboundTCP.Store(nodes[0])
	g.selectedOutboundUDP.Store(nodes[0])
	nodes[0].dead.Store(true)
	g.complain(context.Background(), nodes[0], N.NetworkTCP)
	waitUntil(t, func() bool { return g.selectedOutboundTCP.Load() == adapter.Outbound(nodes[1]) })
	waitRunsIdle(t, g)
	if !recorder.has("urltest: auto switch (tcp): m0 [no record] -> m1 [50ms]") {
		t.Fatalf("no line of the switch; the log:\n%s", recorder.all())
	}
}
