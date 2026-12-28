package wireguard

// lx: SPEC 210 — an endpoint does not fall asleep under the socket of another
// node. The sleep state alone; the live chain is in endpoint_chain_lx_test.go.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
)

func longIdle(w *Endpoint) {
	w.lastActivity.Store(time.Now().Add(-time.Hour).UnixNano())
}

func dialNodeSocket(t *testing.T, w *Endpoint) *adapter.NodeSocket {
	t.Helper()
	ctx, socket := adapter.ContextWithNodeSocket(context.Background())
	if !w.resumeOnDial(ctx) {
		t.Fatal("the dial of a node socket was refused")
	}
	longIdle(w)
	return socket
}

func TestNodeSocket_putsOffIdleSleep(t *testing.T) {
	w := newIdleTestEndpoint()
	first, second := dialNodeSocket(t, w), dialNodeSocket(t, w)
	for range 3 {
		w.SuspendIfIdle(false, time.Second, 0)
		w.SuspendIfIdle(true, time.Second, time.Minute)
	}
	assertState(t, w, adapter.EndpointStateUp)
	first.Closed()
	first.Closed() // the second report must not end the count of the other socket
	w.SuspendIfIdle(false, time.Second, 0)
	assertState(t, w, adapter.EndpointStateUp)
	second.Closed()
	w.SuspendIfIdle(false, time.Second, 0)
	assertState(t, w, adapter.EndpointStateAsleep)
}

func TestNodeSocket_notABudgetVictim(t *testing.T) {
	budget := newTestBudget(t, 1, nil)
	w := builtEndpoint(budget, "lower", time.Hour, true)
	socket := dialNodeSocket(t, w)
	if verdict := w.TeardownForBudget(); verdict != evictionRefused {
		t.Fatal("torn down under the socket of another node: ", verdict)
	}
	assertState(t, w, adapter.EndpointStateUp)
	socket.Closed()
	if verdict := w.TeardownForBudget(); verdict != evictionDone {
		t.Fatal("not a victim after the socket has closed: ", verdict)
	}
}

// A node that is dialing its own socket is spared, and the asker does not wait for
// its lock: whoever holds the lock may be waiting for that very dial.
func TestNodeSocket_dialingNodeIsNoVictim(t *testing.T) {
	w := builtEndpoint(newTestBudget(t, 1, nil), "upper", time.Hour, true)
	if err := w.socketDials.Enter(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := w.TeardownForBudget(); got != evictionRefused {
		t.Fatal("torn down in the middle of its dial: ", got)
	}
	w.resumeMu.Lock()
	verdict := make(chan evictionVerdict, 1)
	go func() { verdict <- w.TeardownForBudget() }()
	select {
	case got := <-verdict:
		if got == evictionDone {
			t.Error("torn down under the lock of another")
		}
	case <-time.After(5 * time.Second):
		t.Error("waits for the lock of a dialing node")
	}
	w.resumeMu.Unlock()
	w.socketDials.Leave()

	// Spared for a dial of an application: its own dials go on.
	dial := w.enterDial()
	if got := w.TeardownForBudget(); got != evictionRefused {
		t.Fatal("torn down under a dial: ", got)
	}
	w.leaveDial(dial)
	if err := w.socketDials.Enter(context.Background()); err != nil {
		t.Fatal("the gate stayed shut: ", err)
	}
	w.socketDials.Leave()
	if got := w.TeardownForBudget(); got != evictionDone {
		t.Fatal("not a victim after the dial: ", got)
	}
}

// The switch is the user's word: the socket above does not outweigh it.
func TestNodeSocket_manualSwitchWins(t *testing.T) {
	w := newIdleTestEndpoint()
	socket := dialNodeSocket(t, w)
	if err := w.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	assertState(t, w, adapter.EndpointStateDisabled)
	if w.started.Load() {
		t.Fatal("a disabled endpoint stayed up")
	}
	socket.Closed()
	if open := w.nodeSockets.Load(); open != 0 {
		t.Fatal("sockets still counted: ", open)
	}
}

func TestNodeSocket_onlyTheSocketCounts(t *testing.T) {
	w := newIdleTestEndpoint()
	w.resumeOnDial(context.Background())
	w.resumeOnDial(nil) // a routed packet
	ctx, socket := adapter.ContextWithNodeSocket(context.Background())
	w.resumeOnDial(adapter.ContextWithDNSTransportTag(ctx, "dns")) // the address of a server on the way
	if open := w.nodeSockets.Load(); open != 0 {
		t.Fatal("counted as sockets of a node: ", open)
	}
	socket.Closed()
	w.resumeOnDial(ctx) // a dial its owner has given up on
	if open := w.nodeSockets.Load(); open != 0 {
		t.Fatal("a late dial counted for good: ", open)
	}
}

func TestNodeSocket_racesTheTick(t *testing.T) {
	w := newIdleTestEndpoint()
	stop := make(chan struct{})
	var ticks, dials sync.WaitGroup
	ticks.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				w.SuspendIfIdle(false, time.Nanosecond, 0)
			}
		}
	})
	for range 4 {
		dials.Go(func() {
			for range 500 {
				ctx, socket := adapter.ContextWithNodeSocket(context.Background())
				dial := w.enterDial()
				awake := w.resumeOnDial(ctx)
				w.leaveDial(dial)
				for range 10 {
					if awake && !w.started.Load() {
						t.Error("asleep under an open socket")
						awake = false
					}
				}
				socket.Closed()
			}
		})
	}
	dials.Wait()
	close(stop)
	ticks.Wait()
	if open := w.nodeSockets.Load(); open != 0 {
		t.Fatal("sockets still counted: ", open)
	}
}

// Upstream's on_demand asks for the sleep once; it comes when the socket closes.
func TestNodeSocket_putsOffOnDemand(t *testing.T) {
	shortOnDemandRetry(t)
	w := newIdleTestEndpoint()
	socket := dialNodeSocket(t, w)
	w.SetKeepIdleConnections(false)
	time.Sleep(3 * onDemandRetry)
	if !w.started.Load() {
		t.Fatal("on_demand suspended the endpoint under the socket of another node")
	}
	socket.Closed()
	requireOnDemandSleep(t, w)
}
