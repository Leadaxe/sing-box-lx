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
