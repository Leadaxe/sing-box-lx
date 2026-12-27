package wireguard

// lx: SPEC 020 — idle suspend and teardown of the endpoint, and the wake on
// the next dial. The state fields stay in the Endpoint struct (endpoint.go).
// No build tag, as before the move: the dial entries of endpoint.go call
// resumeOnDial in every build, only the tick is gated.

import (
	"context"
	"time"

	"github.com/sagernet/sing-box/adapter"
)

// idleSuspendTransferThreshold is the minimum rx+tx byte delta between two
// suspend decisions that counts as live (non-TCP) traffic. WireGuard keepalive
// (32 B / keepalive-interval) plus a periodic rekey (~240 B / ~2 min) stay far
// below it over a tick window; any real QUIC/UDP flow clears it instantly.
const idleSuspendTransferThreshold = 4096

// stampActivity records the current time as the last dial through this endpoint.
func (w *Endpoint) stampActivity() {
	w.lastActivity.Store(time.Now().UnixNano())
}

// IdleSince reports how long it has been since the last dial through this
// endpoint. A never-stamped endpoint (lastActivity == 0) reports a very large
// duration; PostStart stamps a baseline so this never happens for a live one.
func (w *Endpoint) IdleSince() time.Duration {
	last := w.lastActivity.Load()
	if last == 0 {
		return time.Duration(1<<63 - 1)
	}
	return time.Since(time.Unix(0, last))
}

// SuspendIfIdle is the idle tick's per-endpoint decision (SPEC 020). It brings
// the endpoint Down — freeing the recv-worker bufsArrs, the dominant GC-scan
// holder — when it is unreachable from the active routing tree AND has been idle
// past the threshold. Silent on every non-transition (edge-triggered logging).
//
// It never touches a deliberately-stopped endpoint: that one already has
// started==false but idleAsleep==false, and the `!started` check below short-
// circuits before the CAS. resumeMu mutually excludes this against resumeOnDial.
func (w *Endpoint) SuspendIfIdle(reachable bool, threshold time.Duration, reachableThreshold time.Duration) {
	if w.disabled.Load() {
		// SPEC 106 — already held down by the manual switch.
		return
	}
	if w.building.Load() {
		// SPEC 097 — a rebuild may be waiting on the build budget under resumeMu;
		// the endpoint is torn down anyway, so do not stall the tick behind it.
		return
	}
	w.resumeMu.Lock()
	defer w.resumeMu.Unlock()
	if w.listenMode {
		// Inbound peers may connect at any time and nothing dials to wake us.
		return
	}
	effective := threshold
	if reachable {
		// Reachable endpoints stay up by default; lx.wg.idle.suspend_reachable opts
		// them into a second, longer idle window (first dial after it pays ~1 RTT).
		if reachableThreshold <= 0 {
			return
		}
		effective = reachableThreshold
	}
	if w.IdleSince() < effective {
		return
	}
	if !w.started.Load() {
		// Already down some other way (deliberately stopped, closed).
		return
	}
	// Established flows never re-enter the dial path (app→conn→netstack→device),
	// so the dial clock alone would suspend an endpoint mid-transfer and blackhole
	// the connection. Two live-traffic gates, both off the hot path (suspend
	// candidates only):
	// 1. Established TCP flows in the device's gVisor stack — precise and immune
	//    to WireGuard keepalive/rekey noise. No activity stamp: the moment the
	//    last flow closes, the endpoint is idle again.
	if w.endpoint.ActiveTCPFlows() > 0 {
		return
	}
	// 2. Transfer-counter delta for non-TCP traffic (QUIC/UDP flows). A bare
	//    "counters moved" check would never suspend a persistent_keepalive peer
	//    (keepalive + periodic rekey move rx/tx forever), so require a real byte
	//    volume since the last decision; keepalive/rekey noise stays well under
	//    the threshold and the endpoint still suspends.
	sum := w.endpoint.TransferTotals()
	delta := sum - w.lastTransferSum // uint64 wrap on anomaly → huge delta → harmless stamp
	w.lastTransferSum = sum
	if delta >= idleSuspendTransferThreshold {
		w.stampActivity()
		return
	}
	// A dial may have entered since the clock was read above.
	if w.fallAsleepLocked(func() bool {
		return w.dialsInFlight.Load() > 0 || w.IdleSince() < effective
	}) {
		w.logger.Info("lx idle: suspend ", w.Tag(), " idle=", w.IdleSince().Truncate(time.Second))
		w.budget.Notify() // SPEC 097 — a sleeper may be the victim a waiting build needs
	}
}

// SleepSince reports how long the endpoint has been idle-asleep, or 0 when it is
// not asleep. lx: SPEC 020 level 3 — the clock lx.wg.idle.teardown counts from.
func (w *Endpoint) SleepSince() time.Duration {
	since := w.sleepSince.Load()
	if since == 0 || !w.idleAsleep.Load() {
		return 0
	}
	return time.Since(time.Unix(0, since))
}

// TeardownIfSlept is the idle tick's level-3 decision (SPEC 020): an endpoint
// that has been ASLEEP longer than threshold is torn down completely — device
// Closed, gVisor netstack (~5.9 MB) freed — leaving only its config. The next
// dial rebuilds it (~0.5-1 s) instead of the ~1 RTT a merely-suspended endpoint
// pays; that trade is the whole point of the level.
//
// Only ever touches an endpoint that is already idle-asleep, so every gate that
// blocked the suspend (reachability, live flows, listen-mode) has already been
// honoured: a deliberately-stopped endpoint has idleAsleep=false and is skipped
// here, and a woken endpoint clears idleAsleep under the same mutex.
func (w *Endpoint) TeardownIfSlept(threshold time.Duration) {
	if threshold <= 0 || w.building.Load() { // SPEC 097 — see SuspendIfIdle
		return
	}
	w.resumeMu.Lock()
	defer w.resumeMu.Unlock()
	if !w.idleAsleep.Load() || w.torndown.Load() {
		return
	}
	if w.SleepSince() < threshold {
		return
	}
	if w.torndown.CompareAndSwap(false, true) {
		slept := w.SleepSince().Truncate(time.Second)
		w.endpoint.Teardown() // device.Close(): netstack, peers, queues all freed
		w.logger.Info("lx idle: teardown ", w.Tag(), " slept=", slept)
		w.budget.Release(w) // SPEC 097 — the slot is free
	}
}

// resumeOnDial is called at the top of every dial entry. It stamps activity
// (always; see fallAsleepLocked for the race with the idle tick) and, if the
// endpoint was idle-suspended, wakes it (device.Up()) before the dial proceeds — so the first
// write lands on a live device. Wake pays a fresh handshake (Down zeroed the
// session); that cost is on the first packet, as for any cold WG dial.
//
// Returns true if the endpoint is dialable (awake), false if it must stay down
// (deliberately stopped / closed — not an idle-suspend, so we do not resurrect it).
//
// SPEC 097: ctx bounds the build-budget wait of a rebuild. The L3-forward path
// has no dial context and passes nil; its wait is bounded by buildWaitMax.
func (w *Endpoint) resumeOnDial(ctx context.Context) bool {
	w.stampActivity()
	adapter.CarryNodeSocket(ctx, &w.nodeSockets) // SPEC 210 — before idleAsleep is read, see fallAsleepLocked
	// lx: SPEC 106 — a disabled endpoint stays down; checked again under the lock.
	if w.disabled.Load() {
		return false
	}
	// lx: SPEC 030 — a close is pending: do not resurrect. Refusing here (and
	// again under the lock) keeps Close from blocking on a fresh rebuild we would
	// only tear straight back down.
	if w.closing.Load() {
		return false
	}
	if !w.idleAsleep.Load() {
		// Fast path: either fully awake, or down for a non-idle reason we must not wake.
		return w.started.Load()
	}
	w.resumeMu.Lock()
	defer w.resumeMu.Unlock()
	if w.closing.Load() || w.disabled.Load() {
		return false
	}
	if !w.idleAsleep.Load() {
		return w.started.Load()
	}
	defer w.wakeLx(ctx)() // lx: SPEC 139 — `wake` stage around the wake below
	// lx: SPEC 020 level 3 — a torn-down endpoint needs a full rebuild (new tun
	// device + netstack) and both Start stages, not just device.Up(). Concurrent
	// dials serialise on resumeMu, so only the first one rebuilds.
	if w.torndown.Load() {
		// SPEC 207 — the device would refuse the config: no build, so no slot of
		// the budget and no victim for it. The start has said why.
		if w.endpoint.ConfigError() != nil {
			return false
		}
		// SPEC 097 — a rebuild adds a device, so it first takes a slot from the
		// build budget (possibly tearing down a victim, possibly waiting).
		// building stays set for the whole wait + rebuild.
		w.building.Store(true)
		defer w.building.Store(false)
		if err := w.budgetAcquire(ctx); err != nil {
			w.logger.Error("lx idle: build budget: ", err)
			return false
		}
		// Any failure below rolls back to a CLEAN torn-down state via Teardown()
		// (idempotent). Leaving a half-rebuilt endpoint would be worse than the
		// error itself: the tun device's events channel holds one buffered EventUp,
		// so re-running Start over a device that already sent it would block
		// forever on that channel — under resumeMu, hanging every dial.
		rebuildFailed := func(stage string, err error) bool {
			w.logger.Error("lx idle: rebuild ", w.Tag(), " ", stage, " failed: ", err)
			w.endpoint.Teardown()
			w.budget.Release(w) // SPEC 097 — give the slot back
			return false        // flags untouched — the next dial retries from scratch
		}
		if err := w.endpoint.Rebuild(); err != nil {
			return rebuildFailed("device", err)
		}
		// Stage 1 wires the bind/device, stage 2 resolves peer domains and brings
		// the device up. Both are what a cold start runs.
		if err := w.endpoint.Start(false); err != nil {
			return rebuildFailed("start", err)
		}
		if err := w.endpoint.Start(true); err != nil {
			return rebuildFailed("post-start", err)
		}
		w.torndown.Store(false)
		w.started.Store(true)
		w.idleAsleep.Store(false)
		w.sleepSince.Store(0)
		w.neverBuilt.Store(false)
		w.budgetRegister()
		w.logger.Info("lx idle: rebuild ", w.Tag(), " by=dial")
		return true
	}
	// A failed Up() leaves wireguard-go in deviceStateDown with the bind closed
	// and every peer stopped. Keeping the idle-asleep flags in that case is what
	// makes the next dial retry the wake: clearing them would mark the endpoint
	// live over a down device, and nothing would ever call Up() again — the fast
	// path above returns started, InterfaceUpdated's BindUpdate is a close-only
	// no-op while down, and the handshake timers that drive the SPEC 041 self-heal
	// are stopped along with the peers.
	if err := w.endpoint.Resume(); err != nil {
		w.logger.Error("lx idle: wake ", w.Tag(), " failed: ", err)
		return false
	}
	w.started.Store(true)
	w.idleAsleep.Store(false)
	w.sleepSince.Store(0)
	w.logger.Info("lx idle: wake ", w.Tag(), " by=dial")
	return true
}
