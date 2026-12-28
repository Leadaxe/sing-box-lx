package route

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
)

// lx: SPEC 015 — holds of on_demand endpoints for the time of a measurement.

type holdStand struct {
	manager  *ReferenceManager
	managers *refManagers
	node     *refOnDemand
	pause    pause.Manager
}

// awake is the last order the node got; every caller waits for the loop first.
func (s *holdStand) awake(t *testing.T) bool {
	t.Helper()
	synctest.Wait()
	if len(s.node.orders) == 0 {
		t.Fatal("no order")
	}
	return s.node.orders[len(s.node.orders)-1]
}

func (s *holdStand) hold(t *testing.T) (release func()) {
	t.Helper()
	release, err := s.manager.HoldEndpoints(t.Context(), s.managers.endpoints)
	if err != nil {
		t.Fatal(err)
	}
	return release
}

func runHold(t *testing.T, test func(t *testing.T, s *holdStand)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		s := &holdStand{node: &refOnDemand{refEndpoint: refEndpoint{tag: "node"}}}
		s.managers = &refManagers{endpoints: []adapter.Endpoint{s.node}}
		ctx := pause.WithDefaultManager(newReferenceTestContext())
		ctx = service.ContextWith[adapter.OutboundManager](ctx, refOutboundManager{managers: s.managers})
		ctx = service.ContextWith[adapter.EndpointManager](ctx, refEndpointManager{managers: s.managers})
		s.pause = service.FromContext[pause.Manager](ctx)
		logger := log.NewNOPFactory().NewLogger("test")
		s.manager = NewReferenceManager(ctx, logger, option.Options{})
		scope := adapter.NewScope(ctx, logger)
		if err := s.manager.Start(adapter.StartStateStarted, scope); err != nil {
			t.Fatal(err)
		}
		if s.awake(t) {
			t.Fatal("nothing refers to the node: it has to sleep")
		}
		test(t, s)
		scope.Close()
		synctest.Wait()
	})
}

// Asleep, held, asleep again.
func TestHold_wakesAndReturns(t *testing.T) {
	runHold(t, func(t *testing.T, s *holdStand) {
		release := s.hold(t)
		if last := s.node.orders[len(s.node.orders)-1]; !last {
			t.Fatal("the hold returned before the order to wake")
		}
		release()
		release()
		if s.awake(t) {
			t.Fatal("the node stays awake after the call")
		}
	})
}

// Two calls at once: the first release leaves the node awake.
func TestHold_counts(t *testing.T) {
	runHold(t, func(t *testing.T, s *holdStand) {
		first, second := s.hold(t), s.hold(t)
		first()
		first()
		if !s.awake(t) {
			t.Fatal("asleep under the second call")
		}
		second()
		if s.awake(t) {
			t.Fatal("the node stays awake after both calls")
		}
	})
}

// An order that comes during a hold is carried out by its end, whichever way it goes.
func TestHold_keepsOrders(t *testing.T) {
	runHold(t, func(t *testing.T, s *holdStand) {
		// The routing comes to need the node.
		release := s.hold(t)
		synctest.Wait() // the hold returns in the middle of the pass
		s.managers.outbounds = []adapter.Outbound{&refOutbound{tag: "final", deps: []string{"node"}}}
		s.managers.defaultOutbond = "final"
		s.manager.subscriber.Emit(struct{}{})
		synctest.Wait()
		release()
		if !s.awake(t) {
			t.Fatal("the order to stay awake was lost")
		}
		// The screen goes off.
		release = s.hold(t)
		s.pause.DevicePause()
		if !s.awake(t) {
			t.Fatal("asleep in the middle of the call")
		}
		release()
		if s.awake(t) {
			t.Fatal("the pause of the device was lost")
		}
		s.pause.DeviceWake()
		if !s.awake(t) {
			t.Fatal("the node does not come back with the device")
		}
	})
}

// A call that is over before the manager got to it leaves no hold behind.
func TestHold_canceled(t *testing.T) {
	node := &refOnDemand{refEndpoint: refEndpoint{tag: "node"}}
	managers := &refManagers{endpoints: []adapter.Endpoint{node}}
	ctx := service.ContextWith[adapter.OutboundManager](newReferenceTestContext(), refOutboundManager{managers: managers})
	ctx = service.ContextWith[adapter.EndpointManager](ctx, refEndpointManager{managers: managers})
	manager := NewReferenceManager(ctx, log.NewNOPFactory().NewLogger("test"), option.Options{}) // no loop yet
	call, cancel := context.WithCancel(t.Context())
	cancel()
	release, err := manager.HoldEndpoints(call, managers.endpoints)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	release()
	manager.update()
	if !slices.Equal(node.orders, []bool{false}) {
		t.Fatalf("orders %v: the hold of a canceled call stays", node.orders)
	}
}

// A WireGuard endpoint wakes for the dial itself, through the build budget: the
// manager gives it no order.
func TestHold_leavesWireGuard(t *testing.T) {
	runHold(t, func(t *testing.T, s *holdStand) {
		orders := len(s.node.orders)
		release, err := s.manager.HoldEndpoints(t.Context(), []adapter.Endpoint{&refOnDemandSuspendable{refOnDemand{refEndpoint: refEndpoint{tag: "node"}}}})
		if err != nil {
			t.Fatal(err)
		}
		release()
		synctest.Wait()
		if len(s.node.orders) != orders {
			t.Fatalf("orders %v", s.node.orders)
		}
	})
}

type refOnDemandSuspendable struct{ refOnDemand }

func (e *refOnDemandSuspendable) SuspendIfIdle(bool, time.Duration, time.Duration) {}
func (e *refOnDemandSuspendable) TeardownIfSlept(time.Duration)                    {}
