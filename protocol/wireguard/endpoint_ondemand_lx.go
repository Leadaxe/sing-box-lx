package wireguard

import "time"

// lx: SPEC 020 on the 1.15 line — one owner for a WG/AWG device's sleep.
//
// Upstream puts an `on_demand` endpoint to sleep when nothing in the routing
// tree references it or the device is paused (ReferenceManager →
// SetKeepIdleConnections), and wakes a suspended device from the transport's
// dial, listen and packet paths. The fork keeps a sleep state on the same
// device: asleep, torn down, never built, switched off by hand. Upstream's
// calls used to act on the device directly, past that state. Both now go
// through it, so the idle tick, the build budget, the manual switch and
// upstream's on_demand see one device with one state.

// onDemandRetry is how soon a sleep on_demand asked for is tried again when a
// live connection, a dial or a build has put it off. A var for the tests.
var onDemandRetry = 30 * time.Second

// setOnDemandKeepLx is the body of SetKeepIdleConnections.
//
// keep == false suspends without the idle window, but not under a live
// connection, as the idle tick: the reference manager asks as soon as nothing
// references the endpoint, or the screen is off, whatever runs through it. It
// asks again only with the next change of its own, so a sleep that was put off
// is tried again from here. The state gates stay — a listening endpoint has
// inbound peers nothing would wake it for, a disabled one is already down.
//
// keep == true wakes only what on_demand itself put to sleep. A lazily built or
// idle-suspended endpoint keeps sleeping until traffic reaches it, and a
// disabled one until it is enabled.
func (w *Endpoint) setOnDemandKeepLx(keep bool) {
	w.onDemandWanted.Store(!keep)
	if !keep {
		w.suspendOnDemand()
		return
	}
	if w.building.Load() {
		return
	}
	w.resumeMu.Lock()
	defer w.resumeMu.Unlock()
	if w.closing.Load() || !w.onDemandAsleep.CompareAndSwap(true, false) {
		return
	}
	w.wakeLocked("on_demand")
}

// suspendOnDemand carries out the sleep on_demand asked for, now or later. It
// does not wait for a build: that one may wait for its budget, and the caller is
// the single loop of the reference manager.
func (w *Endpoint) suspendOnDemand() {
	if w.building.Load() || !w.resumeMu.TryLock() {
		w.retryOnDemand()
		return
	}
	defer w.resumeMu.Unlock()
	if w.closing.Load() || !w.onDemandWanted.Load() || w.listenMode || w.disabled.Load() || !w.started.Load() {
		return
	}
	busy := func() bool { return w.dialsInFlight.Load() > 0 }
	if w.tunnel.ActiveTCPFlows() > 0 || w.transferMovedLocked() || !w.fallAsleepLocked(busy) {
		w.retryOnDemand()
		return
	}
	w.onDemandAsleep.Store(true)
	w.logger.Info("lx idle: suspend ", w.Tag(), " by=on_demand")
	w.budget.Notify()
}

func (w *Endpoint) retryOnDemand() {
	if w.closing.Load() || !w.onDemandRetrying.CompareAndSwap(false, true) {
		return
	}
	time.AfterFunc(onDemandRetry, func() {
		w.onDemandRetrying.Store(false)
		if w.onDemandWanted.Load() && !w.closing.Load() {
			w.suspendOnDemand()
		}
	})
}

// retryWantedOnDemand: a dial has woken an endpoint on_demand wants asleep. The
// reference manager tells a decision once, so the sleep after the dial is ours to
// bring back.
func (w *Endpoint) retryWantedOnDemand() {
	if w.onDemandWanted.Load() {
		w.retryOnDemand()
	}
}

// transferMovedLocked reports live traffic past TCP: at least
// idleSuspendTransferThreshold bytes since the previous decision, by the idle
// tick or by on_demand. Caller holds resumeMu.
func (w *Endpoint) transferMovedLocked() bool {
	sum := w.tunnel.TransferTotals()
	delta := sum - w.lastTransferSum // uint64 wrap on anomaly → huge delta → harmless
	w.lastTransferSum = sum
	return delta >= idleSuspendTransferThreshold
}

// wakeLocked brings an asleep device up and records it. It does nothing for a
// disabled endpoint or one without a device (torn down, never built): those are
// rebuilt by a dial, through the build budget. Caller holds resumeMu.
func (w *Endpoint) wakeLocked(by string) {
	if w.disabled.Load() || !w.idleAsleep.Load() || w.torndown.Load() || w.neverBuilt.Load() {
		return
	}
	if err := w.tunnel.Resume(); err != nil {
		w.logger.Error("lx idle: wake ", w.Tag(), " failed: ", err)
		return
	}
	w.started.Store(true)
	w.idleAsleep.Store(false)
	w.sleepSince.Store(0)
	w.onDemandAsleep.Store(false)
	w.logger.Info("lx idle: wake ", w.Tag(), " by=", by)
}
