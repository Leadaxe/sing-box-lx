package outbound

// lx: the outbound manager starts and closes outbounds and endpoints alike
// since v1.14.13. These tests hold what a merge can take away without a build
// error: every stage reaches every node once, every node is closed once, the
// endpoints go before the outbounds and side by side (SPEC 030), and a broken
// detour of a Tailscale endpoint does not stop the box (SPEC 175).

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"

	"github.com/stretchr/testify/require"
)

type lifecycleJournal struct {
	access sync.Mutex
	events []string
}

func (j *lifecycleJournal) add(event string) {
	j.access.Lock()
	defer j.access.Unlock()
	j.events = append(j.events, event)
}

func (j *lifecycleJournal) count(event string) int {
	j.access.Lock()
	defer j.access.Unlock()
	var count int
	for _, it := range j.events {
		if it == event {
			count++
		}
	}
	return count
}

func (j *lifecycleJournal) index(event string) int {
	j.access.Lock()
	defer j.access.Unlock()
	return slices.Index(j.events, event)
}

type lifecycleNode struct {
	adapter.Outbound
	tag          string
	dependencies []string
	journal      *lifecycleJournal
	failAt       string
	onClose      func()
}

func (n *lifecycleNode) Type() string           { return "fake" }
func (n *lifecycleNode) Tag() string            { return n.tag }
func (n *lifecycleNode) Dependencies() []string { return n.dependencies }

func (n *lifecycleNode) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	n.journal.add(stage.String() + " " + n.tag)
	if stage == adapter.StartStateInitialize {
		scope.Add(func() error {
			if n.onClose != nil {
				n.onClose()
			}
			n.journal.add("close " + n.tag)
			return nil
		})
	}
	if n.failAt == stage.String() {
		return errors.New("refused")
	}
	return nil
}

type lifecycleEndpoint struct{ lifecycleNode }

func (e *lifecycleEndpoint) IsEndpoint() {}

type softEndpoint struct {
	lifecycleEndpoint
	dropped error
}

func (e *softEndpoint) Dependencies() []string {
	if e.dropped != nil {
		return nil
	}
	return e.dependencies
}

func (e *softEndpoint) DropDependenciesLx(reason error) { e.dropped = reason }

func lifecycleManager(t *testing.T, nodes ...adapter.Outbound) (*Manager, error) {
	t.Helper()
	manager := NewManager(log.NewNOPFactory().Logger(), nil, nil, "")
	for _, node := range nodes {
		_, isEndpoint := node.(adapter.Endpoint)
		require.NoError(t, manager.add(node.Tag(), node, isEndpoint))
	}
	return manager, manager.Initialize(func() (adapter.Outbound, error) {
		return &lifecycleNode{tag: "default-direct", journal: new(lifecycleJournal)}, nil
	})
}

func TestManagerLifecycle(t *testing.T) {
	journal := new(lifecycleJournal)
	// Two endpoints that close only together: closed one by one they would hang.
	var together sync.WaitGroup
	together.Add(2)
	meet := func() {
		together.Done()
		together.Wait()
	}
	proxy := &lifecycleNode{tag: "proxy", dependencies: []string{"wg-1"}, journal: journal}
	first := &lifecycleEndpoint{lifecycleNode{tag: "wg-1", journal: journal, onClose: meet}}
	second := &lifecycleEndpoint{lifecycleNode{tag: "wg-2", dependencies: []string{"proxy"}, journal: journal, onClose: meet}}
	manager, err := lifecycleManager(t, proxy, second, first)
	require.NoError(t, err)
	root := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	tags := []string{"proxy", "wg-1", "wg-2"}
	for _, stage := range adapter.ListStartStages {
		require.NoError(t, root.Start("outbound", manager, stage))
		for _, tag := range tags {
			require.Equal(t, 1, journal.count(stage.String()+" "+tag), "%s of %s", stage, tag)
		}
		require.Less(t, journal.index(stage.String()+" wg-1"), journal.index(stage.String()+" proxy"))
		require.Less(t, journal.index(stage.String()+" proxy"), journal.index(stage.String()+" wg-2"))
	}
	closed := make(chan error, 1)
	go func() { closed <- root.Close() }()
	select {
	case err = <-closed:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the endpoints are closed one at a time")
	}
	require.NoError(t, root.Close())
	for _, tag := range tags {
		require.Equal(t, 1, journal.count("close "+tag), "close of %s", tag)
	}
	require.Less(t, journal.index("close wg-1"), journal.index("close proxy"))
	require.Less(t, journal.index("close wg-2"), journal.index("close proxy"))
}

// A failed start closes what it has reached.
func TestManagerLifecycle_failedStart(t *testing.T) {
	for _, stage := range []string{"initialize", "post-start"} {
		journal := new(lifecycleJournal)
		manager, err := lifecycleManager(
			t,
			&lifecycleEndpoint{lifecycleNode{tag: "wg", journal: journal}},
			&lifecycleNode{tag: "bad", journal: journal, failAt: stage},
		)
		require.NoError(t, err)
		root := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
		for _, startStage := range adapter.ListStartStages {
			err = root.Start("outbound", manager, startStage)
			if err != nil {
				break
			}
		}
		require.ErrorContains(t, err, "refused")
		require.NoError(t, root.Close())
		require.Equal(t, 1, journal.count("close wg"), stage)
		require.Equal(t, 1, journal.count("close bad"), stage)
	}
}

func TestManagerSoftDependencies(t *testing.T) {
	journal := new(lifecycleJournal)
	node := func(tag string, dependencies ...string) lifecycleNode {
		return lifecycleNode{tag: tag, dependencies: dependencies, journal: journal}
	}
	soft := func(tag string, dependencies ...string) *softEndpoint {
		return &softEndpoint{lifecycleEndpoint: lifecycleEndpoint{node(tag, dependencies...)}}
	}
	hard := func(tag string, dependencies ...string) *lifecycleNode {
		created := node(tag, dependencies...)
		return &created
	}

	good := soft("ts", "proxy")
	manager, err := lifecycleManager(t, good, hard("proxy"))
	require.NoError(t, err)
	require.NoError(t, good.dropped)
	require.Equal(t, "proxy", manager.sortedOutbounds[0].Tag(), "the detour starts first")

	missing := soft("ts", "nobody")
	_, err = lifecycleManager(t, missing, hard("proxy"))
	require.NoError(t, err)
	require.ErrorContains(t, missing.dropped, "nobody")

	ring := soft("ts", "select")
	_, err = lifecycleManager(t, ring, hard("select", "proxy", "ts"), hard("proxy"))
	require.NoError(t, err)
	require.ErrorContains(t, ring.dropped, "ts -> select -> ts")

	// Everything else is refused as upstream has it.
	_, err = lifecycleManager(t, hard("a", "nobody"))
	require.Error(t, err)
	_, err = lifecycleManager(t, hard("a", "b"), hard("b", "a"))
	require.Error(t, err)
}
