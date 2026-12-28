package route

import (
	"context"
	"os"
	"sync"

	"github.com/sagernet/sing-box/adapter"
)

// lx: SPEC 015 — a measurement of one node needs its on_demand endpoints awake
// for the time of the call. The reference manager stays the one owner of their
// sleep: a call only adds the endpoints to what the manager counts as needed, and
// every order still comes from its loop. Whatever the routing or a pause of the
// device asks for meanwhile is what the pass after the last release carries out.

var _ adapter.EndpointHolder = (*ReferenceManager)(nil)

type referenceHoldsLx struct {
	access sync.Mutex
	counts map[string]int
	// waiting are the holds no pass has seen yet.
	waiting []chan struct{}
}

// take returns the endpoints held now and the holds waiting for this pass.
func (h *referenceHoldsLx) take() (held map[string]bool, waiting []chan struct{}) {
	h.access.Lock()
	defer h.access.Unlock()
	held = make(map[string]bool, len(h.counts))
	for tag := range h.counts {
		held[tag] = true
	}
	waiting, h.waiting = h.waiting, nil
	return held, waiting
}

// HoldEndpoints implements adapter.EndpointHolder. A WireGuard endpoint is left
// out, as in probedMembersLx: it wakes for a dial by itself, through the build
// budget, and puts itself back to sleep.
func (m *ReferenceManager) HoldEndpoints(ctx context.Context, endpoints []adapter.Endpoint) (release func(), err error) {
	var tags []string
	for _, endpoint := range endpoints {
		onDemandEndpoint, isOnDemandEndpoint := endpoint.(adapter.OnDemandEndpoint)
		if !isOnDemandEndpoint || !onDemandEndpoint.OnDemand() {
			continue
		}
		if _, wakesItself := endpoint.(adapter.IdleSuspendable); wakesItself {
			continue
		}
		tags = append(tags, endpoint.Tag())
	}
	if len(tags) == 0 {
		return func() {}, nil
	}
	holds := &m.holdsLx
	woken := make(chan struct{})
	holds.access.Lock()
	if holds.counts == nil {
		holds.counts = make(map[string]int)
	}
	for _, tag := range tags {
		holds.counts[tag]++
	}
	holds.waiting = append(holds.waiting, woken)
	holds.access.Unlock()
	m.subscriber.Emit(struct{}{})
	release = sync.OnceFunc(func() {
		holds.access.Lock()
		for _, tag := range tags {
			holds.counts[tag]--
			if holds.counts[tag] == 0 {
				delete(holds.counts, tag)
			}
		}
		holds.access.Unlock()
		m.subscriber.Emit(struct{}{})
	})
	_, closed := m.subscriber.Subscription()
	select {
	case <-woken:
		return release, nil
	case <-ctx.Done():
		err = ctx.Err()
	case <-closed:
		err = os.ErrClosed
	}
	release()
	return release, err
}

// releaseWaitingLx tells the holds of a pass that their endpoints have the order
// to wake.
func releaseWaitingLx(waiting []chan struct{}) {
	for _, woken := range waiting {
		close(woken)
	}
}

// runSleepsLx runs the closes a pass has put off: one of them may wait out a
// handshake with a remote (SPEC 136), and no wake is to wait for it.
func (m *ReferenceManager) runSleepsLx() {
	sleeps := m.sleepsLx
	m.sleepsLx = nil
	for _, sleep := range sleeps {
		sleep()
	}
}
