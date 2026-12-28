package wireguard

// lx: SPEC 020 on the 1.15 line — upstream's on_demand suspend and the
// wake by packets go through the endpoint's sleep state.

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
)

func TestOnDemand_suspendAndWakeAreAccounted(t *testing.T) {
	w := newIdleTestEndpoint()
	w.SetKeepIdleConnections(false)
	if w.started.Load() || !w.idleAsleep.Load() || w.sleepSince.Load() == 0 || !w.tunnel.Suspended() {
		t.Fatal("on_demand suspend: device down, idleAsleep, sleep clock stamped")
	}
	assertState(t, w, adapter.EndpointStateAsleep)

	w.SetKeepIdleConnections(true)
	if !w.started.Load() || w.idleAsleep.Load() || w.sleepSince.Load() != 0 || w.tunnel.Suspended() {
		t.Fatal("on_demand wake: device up, state cleared")
	}
	assertState(t, w, adapter.EndpointStateUp)
}

// The reference manager's "keep" must not wake what something else put to
// sleep: an idle-suspended endpoint waits for traffic, a disabled one for the
// switch.
func TestOnDemand_keepWakesOnlyItsOwnSleep(t *testing.T) {
	idle := newIdleTestEndpoint()
	idle.lastActivity.Store(time.Now().Add(-time.Hour).UnixNano())
	idle.SuspendIfIdle(false, time.Minute, 0)
	idle.SetKeepIdleConnections(true)
	assertState(t, idle, adapter.EndpointStateAsleep)

	disabled := newIdleTestEndpoint()
	disabled.SetKeepIdleConnections(false)
	if err := disabled.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	disabled.SetKeepIdleConnections(true)
	assertState(t, disabled, adapter.EndpointStateDisabled)
	if !disabled.tunnel.Suspended() {
		t.Fatal("a disabled endpoint must stay down through an on_demand wake")
	}
}

func TestOnDemand_stateGates(t *testing.T) {
	listening := newIdleTestEndpoint()
	listening.listenMode = true
	listening.SetKeepIdleConnections(false)
	assertState(t, listening, adapter.EndpointStateUp)

	disabled := newIdleTestEndpoint()
	if err := disabled.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	disabled.SetKeepIdleConnections(false)
	if disabled.onDemandAsleep.Load() {
		t.Fatal("on_demand does not claim an endpoint that is already down")
	}
}

// Routed packets never dial: WritePackets wakes through the same state, and does
// not wake a disabled endpoint.
func TestPacketWake_goesThroughState(t *testing.T) {
	w := newIdleTestEndpoint()
	w.lastActivity.Store(time.Now().Add(-time.Hour).UnixNano())
	w.SuspendIfIdle(false, time.Minute, 0)
	assertState(t, w, adapter.EndpointStateAsleep)
	if err := w.WritePackets(nil); err != nil {
		t.Fatal(err)
	}
	if !w.started.Load() || w.idleAsleep.Load() || w.tunnel.Suspended() {
		t.Fatal("a packet wake must clear the sleep state with the tunnel")
	}
	if w.IdleSince() > time.Minute {
		t.Fatal("a packet wake stamps activity: the next tick must not suspend at once")
	}
}

func shortOnDemandRetry(t *testing.T) {
	previous := onDemandRetry
	onDemandRetry = 20 * time.Millisecond
	t.Cleanup(func() { onDemandRetry = previous })
}

func requireOnDemandSleep(t *testing.T, w *Endpoint) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !w.idleAsleep.Load(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the sleep that was put off never came")
		}
	}
}

// The reference manager asks for the sleep with a selector moved away or the
// screen off, whatever runs through the endpoint: a live connection and a dial
// in flight put it off, and it comes when they are gone.
func TestOnDemand_waitsForLiveConnections(t *testing.T) {
	shortOnDemandRetry(t)
	for name, hold := range map[string]func(w *Endpoint) (release func()){
		"tcp": func(w *Endpoint) func() {
			w.flows.established.Add(1)
			return func() { w.flows.established.Add(-1) }
		},
		"dial": func(w *Endpoint) func() {
			dial := w.enterDial()
			return func() { w.leaveDial(dial) }
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newIdleTestEndpoint()
			release := hold(w)
			w.SetKeepIdleConnections(false)
			time.Sleep(3 * onDemandRetry)
			w.resumeMu.Lock() // every retry marks the endpoint asleep for a moment, see fallAsleepLocked
			suspended := w.idleAsleep.Load() || !w.started.Load()
			w.resumeMu.Unlock()
			if suspended {
				t.Fatal("suspended under a live connection")
			}
			release()
			requireOnDemandSleep(t, w)
		})
	}

	kept := newIdleTestEndpoint()
	kept.flows.established.Add(1)
	kept.SetKeepIdleConnections(false)
	kept.SetKeepIdleConnections(true)
	kept.flows.established.Add(-1)
	time.Sleep(3 * onDemandRetry)
	assertState(t, kept, adapter.EndpointStateUp)
}

// The request is not lost while the endpoint is being built.
func TestOnDemand_duringBuild(t *testing.T) {
	shortOnDemandRetry(t)
	w := newIdleTestEndpoint()
	w.building.Store(true)
	w.SetKeepIdleConnections(false)
	if w.idleAsleep.Load() {
		t.Fatal("suspended under a build")
	}
	w.building.Store(false)
	requireOnDemandSleep(t, w)
}

// A dial takes the endpoint out of the sleep of on_demand. The next sleep is the
// idle tick's, and a "keep" must not end it.
func TestOnDemand_dialEndsItsSleep(t *testing.T) {
	w := newIdleTestEndpoint()
	w.SetKeepIdleConnections(false)
	if !w.resumeOnDial(t.Context()) {
		t.Fatal("the dial must wake")
	}
	w.lastActivity.Store(time.Now().Add(-time.Hour).UnixNano())
	w.SuspendIfIdle(false, time.Minute, 0)
	w.SetKeepIdleConnections(true)
	assertState(t, w, adapter.EndpointStateAsleep)
}

// The reference manager asks for the sleep once: an endpoint switched off and on
// after it, or asked while it was off, still sleeps, and "keep" wakes it.
func TestOnDemand_sleepOutlivesTheSwitch(t *testing.T) {
	for name, before := range map[string]func(w *Endpoint) error{
		"asked before": func(w *Endpoint) error {
			w.SetKeepIdleConnections(false)
			return w.SetEnabled(false)
		},
		"asked while off": func(w *Endpoint) error {
			err := w.SetEnabled(false)
			w.SetKeepIdleConnections(false)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newIdleTestEndpoint()
			if err := before(w); err != nil {
				t.Fatal(err)
			}
			if err := w.SetEnabled(true); err != nil {
				t.Fatal(err)
			}
			assertState(t, w, adapter.EndpointStateAsleep)
			if !w.tunnel.Suspended() {
				t.Fatal("asleep with the device up")
			}
			w.SetKeepIdleConnections(true)
			assertState(t, w, adapter.EndpointStateUp)
		})
	}

	// Switched off before its start had finished: the device is up.
	shortOnDemandRetry(t)
	early := newIdleTestEndpoint()
	early.disabled.Store(true)
	early.SetKeepIdleConnections(false)
	if err := early.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	requireOnDemandSleep(t, early)

	listening := newIdleTestEndpoint()
	listening.listenMode = true
	listening.SetKeepIdleConnections(false)
	if err := listening.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	if err := listening.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	assertState(t, listening, adapter.EndpointStateUp)
}

// Off, ordered to sleep, on: asleep; the next order wakes it.
func TestOnDemand_orderWhileDisabled(t *testing.T) {
	w := newIdleTestEndpoint()
	if err := w.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	w.SetKeepIdleConnections(false)
	if err := w.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	assertState(t, w, adapter.EndpointStateAsleep)
	w.SetKeepIdleConnections(true)
	assertState(t, w, adapter.EndpointStateUp)
}
