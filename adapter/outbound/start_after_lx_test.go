package outbound

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
)

// stageNode records what the manager does with it.
type stageNode struct {
	Adapter
	after   []string
	failAt  adapter.StartStage
	failing bool
	events  *[]string
}

var stageAccess sync.Mutex // the endpoints close at the same time

func (n *stageNode) note(event string) {
	stageAccess.Lock()
	defer stageAccess.Unlock()
	*n.events = append(*n.events, event+" "+n.Tag())
}

func (n *stageNode) StartAfterLx() []string { return n.after }

func (n *stageNode) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	n.note(stage.String())
	if stage == adapter.StartStateInitialize {
		scope.Add(func() error {
			n.note("close")
			return nil
		})
	}
	if n.failing && stage == n.failAt {
		return context.DeadlineExceeded
	}
	return nil
}

type stageOutbound struct {
	adapter.Outbound
	*stageNode
}

func (o stageOutbound) Type() string           { return o.stageNode.Type() }
func (o stageOutbound) Tag() string            { return o.stageNode.Tag() }
func (o stageOutbound) Network() []string      { return nil }
func (o stageOutbound) Dependencies() []string { return o.stageNode.Dependencies() }

type stageEndpoint struct{ stageOutbound }

func (stageEndpoint) IsEndpoint() {}

func newStageNode(events *[]string, tag string, dependencies []string, after ...string) stageOutbound {
	return stageOutbound{stageNode: &stageNode{Adapter: NewAdapter("fake", tag, nil, dependencies), after: after, events: events}}
}

func stageManager(t *testing.T, nodes ...adapter.Outbound) (*Manager, error) {
	t.Helper()
	manager := NewManager(log.NewNOPFactory().Logger(), nil, nil, option.OutboundReference{})
	for _, node := range nodes {
		_, isEndpoint := node.(adapter.Endpoint)
		if err := manager.add(node.Tag(), node, isEndpoint); err != nil {
			t.Fatal(err)
		}
	}
	return manager, manager.Initialize(nil)
}

// Every node sees every stage once, in the order of the graph, and is closed
// once, the endpoints ahead of the outbounds.
func TestManagerStagesOnce(t *testing.T) {
	var events []string
	manager, err := stageManager(t,
		newStageNode(&events, "out", nil),
		stageEndpoint{newStageNode(&events, "late", nil, "early")},
		stageEndpoint{newStageNode(&events, "early", []string{"out"})},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err = manager.StartEndpointStage(stageEndpoint{newStageNode(&events, "early", nil)}, adapter.StartStatePostStart); err == nil {
		t.Fatal("a stage before initialize")
	}
	scope := adapter.NewScope(t.Context(), log.NewNOPFactory().Logger())
	var want []string
	for _, stage := range adapter.ListStartStages {
		if err = manager.Start(stage, scope); err != nil {
			t.Fatal(err)
		}
		for _, tag := range []string{"out", "early", "late"} {
			want = append(want, stage.String()+" "+tag)
		}
	}
	if !slices.Equal(events, want) {
		t.Fatalf("stages %q, want %q", events, want)
	}
	events = nil
	if err = scope.Close(); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[2] != "close out" {
		t.Fatalf("closed %q", events)
	}
}

// A failed initialize closes what it has begun.
func TestManagerFailedInitializeCloses(t *testing.T) {
	var events []string
	failing := newStageNode(&events, "failing", []string{"first"})
	failing.failing, failing.failAt = true, adapter.StartStateInitialize
	manager, err := stageManager(t, newStageNode(&events, "out", nil), stageEndpoint{newStageNode(&events, "first", nil)}, stageEndpoint{failing})
	if err != nil {
		t.Fatal(err)
	}
	scope := adapter.NewScope(t.Context(), log.NewNOPFactory().Logger())
	if manager.Start(adapter.StartStateInitialize, scope) == nil {
		t.Fatal("started")
	}
	events = nil
	_ = scope.Close()
	slices.Sort(events)
	if !slices.Equal(events, []string{"close failing", "close first", "close out"}) {
		t.Fatalf("closed %q", events)
	}
}

// A missing detour and a loop of adapter.StartAfterLx do not stop the box; those
// of Dependencies do.
func TestStartAfterSkipsMissingAndLoop(t *testing.T) {
	var events []string
	manager, err := stageManager(t,
		newStageNode(&events, "group", []string{"ts"}),
		stageEndpoint{newStageNode(&events, "ts", nil, "group", "absent", "other")},
		stageEndpoint{newStageNode(&events, "other", nil, "ts")},
	)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, node := range manager.sortedOutbounds {
		order = append(order, node.Tag())
	}
	if !slices.Equal(order, []string{"other", "ts", "group"}) {
		t.Fatalf("order %q", order)
	}
	warnings := strings.Join(manager.warnings, "\n")
	for _, problem := range []string{"fake[ts]: the detour group leads back", "fake[ts]: the detour absent is not found", "fake[other]: the detour ts leads back"} {
		if !strings.Contains(warnings, problem) {
			t.Errorf("no %q in %q", problem, warnings)
		}
	}
	if _, err = stageManager(t, newStageNode(&events, "strict", []string{"absent"})); err == nil {
		t.Error("a missing dependency is accepted")
	}
}

// meetingEndpoint closes only once every other one is closing too.
type meetingEndpoint struct {
	stageEndpoint
	arrived *sync.WaitGroup
	missed  *atomic.Bool
}

func (e meetingEndpoint) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage == adapter.StartStateInitialize {
		scope.Add(func() error {
			e.arrived.Done()
			met := make(chan struct{})
			go func() { e.arrived.Wait(); close(met) }()
			select {
			case <-met:
			case <-time.After(10 * time.Second):
				e.missed.Store(true)
			}
			return nil
		})
	}
	return nil
}

func TestManagerClosesEndpointsTogether(t *testing.T) {
	var (
		events  []string
		arrived sync.WaitGroup
		missed  atomic.Bool
	)
	arrived.Add(3)
	var nodes []adapter.Outbound
	for _, tag := range []string{"a", "b", "c"} {
		nodes = append(nodes, meetingEndpoint{stageEndpoint{newStageNode(&events, tag, nil)}, &arrived, &missed})
	}
	manager, err := stageManager(t, append(nodes, newStageNode(&events, "out", nil))...)
	if err != nil {
		t.Fatal(err)
	}
	scope := adapter.NewScope(t.Context(), log.NewNOPFactory().Logger())
	if err = manager.Start(adapter.StartStateInitialize, scope); err != nil {
		t.Fatal(err)
	}
	if err = scope.Close(); err != nil {
		t.Fatal(err)
	}
	if missed.Load() {
		t.Fatal("the endpoints close one after another")
	}
}
