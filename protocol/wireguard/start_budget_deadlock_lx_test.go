package wireguard

// lx: SPEC 097 — the outbound manager's Started stage against a rebuild that
// waits on the build budget. The waiter holds its own resumeMu and ranks
// victims through the router's walk, which resolves tags in the manager that
// runs the stage: the stage must not wait for that endpoint.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"
)

// managerReporter stands in for the router: like the real walk, SelectionRefs
// resolves the tag through the outbound manager.
type managerReporter struct {
	manager *outbound.Manager
	once    sync.Once
	ranked  chan struct{}
}

func (r *managerReporter) OutboundReachable(tag string) bool { return true }

func (r *managerReporter) SelectionRefs(tag string) (int, int) {
	r.once.Do(func() { close(r.ranked) })
	r.manager.Outbound(tag)
	return 0, 0
}

// fixedRegistry hands the manager a prebuilt endpoint.
type fixedRegistry struct {
	option.EndpointOptionsRegistry
	endpoint adapter.Endpoint
}

func (r fixedRegistry) Create(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, endpointType string, options any) (adapter.Endpoint, error) {
	return r.endpoint, nil
}

func TestManagerStart_rebuildWaitingOnBudget(t *testing.T) {
	reporter := &managerReporter{ranked: make(chan struct{})}
	ctx := service.ContextWith[adapter.ReachabilityReporter](context.Background(), reporter)
	budget := NewBuildBudget(ctx, option.LXWGResolved{BuildMax: 1, BuildOverflow: option.LXBuildOverflowWait})

	// The only slot is taken by an endpoint with a dial in flight: no victim.
	busy := builtEndpoint(budget, "busy", time.Hour, true)
	busy.enterDial()

	waiter := requester(budget, "waiter")
	waiter.lazy = true
	manager := outbound.NewManager(log.NewNOPFactory().Logger(), nil, fixedRegistry{endpoint: waiter}, "waiter")
	reporter.manager = manager
	if err := manager.CreateEndpoint(context.Background(), nil, nil, "waiter", waiter.Type(), nil); err != nil {
		t.Fatal(err)
	}
	if err := manager.Initialize(nil); err != nil {
		t.Fatal(err)
	}
	scope := adapter.NewScope(context.Background(), logger.NOP())
	if err := manager.Start(adapter.StartStateInitialize, scope); err != nil {
		t.Fatal(err)
	}

	// The rebuild of resumeOnDial: budget wait under the waiter's resumeMu.
	acquired := make(chan error, 1)
	go func() {
		acquired <- acquireWithin(t, budget, waiter, 3*time.Second)
	}()
	select {
	case <-reporter.ranked:
	case <-time.After(2 * time.Second):
		t.Fatal("the waiter never ranked a victim")
	}

	// The waiter now sits in the budget wait, under its resumeMu, and ranks
	// again on every recheck. The Started stage must come back at once: not
	// deadlocked against the ranking, and not stalled for the rest of the wait.
	started := make(chan error, 1)
	go func() {
		started <- manager.Start(adapter.StartStateStarted, scope)
	}()
	select {
	case err := <-started:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("the Started stage waits for an endpoint that waits on the build budget")
	}
	select {
	case err := <-acquired:
		t.Fatal("the waiter must still be waiting when the stage returns: ", err)
	default:
	}
	if err := <-acquired; err == nil {
		t.Fatal("no slot was free: the waiter must time out")
	}
}
