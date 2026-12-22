package wireguard

import (
	"strconv"
	"strings"
)

// Suspended reports whether the protocol layer holds the device down (Suspend
// or Teardown without a Resume or Rebuild since). lx: SPEC 106 — lets the
// protocol-side tests see that a toggle reached the device.
func (e *Endpoint) Suspended() bool {
	return e.idle.Load()
}

// SetWakeHookLx hands a suspended device's wake to the protocol layer. Upstream
// brings a suspended device up from its own dial, listen and packet paths; the
// protocol layer keeps the sleep state (asleep, torn down, never built, switched
// off by hand — SPEC 020, 097, 106) and must be the one to decide and to record
// it, or a packet would wake an endpoint the state still calls asleep, or one a
// client switched off. Set once, before Start.
func (e *Endpoint) SetWakeHookLx(hook func()) {
	e.wakeHookLx = hook
}

// wakeLx runs the hook in place of upstream's own wake. False when no hook is
// set: upstream's behaviour stands.
func (e *Endpoint) wakeLx() bool {
	if e.wakeHookLx == nil {
		return false
	}
	e.wakeHookLx()
	return true
}

// Suspend brings the WireGuard device down without closing it, stopping the
// (junk) handshake machinery. The protocol layer calls it whenever it puts the
// endpoint to sleep: for the idle tick (SPEC 020), the build budget (SPEC
// 097), the manual switch (SPEC 106) and upstream's on_demand.
// Idempotent; with no device (torn down, never built, closed) only the flag is
// set.
//
// device.Down() closes the UDP socket, which makes RoutineReceiveIncoming exit
// and release its bufsArrs (the dominant per-endpoint heap / GC-scan holder,
// ~8 MB per recv-worker). The trade-off is that Down zeroes the crypto session,
// so Resume pays a fresh handshake.
func (e *Endpoint) Suspend() {
	e.stateAccess.Lock()
	defer e.stateAccess.Unlock()
	e.idle.Store(true)
	if wgDevice := e.device.Load(); wgDevice != nil {
		wgDevice.Down()
		e.markSessionDown() // lx: SPEC 145
	}
}

// Resume brings a Suspend'd device back up (device.Up()): re-opens the UDP
// socket, re-spawns the recv-workers (re-allocating bufsArrs), and initiates a
// fresh handshake on the next packet. Idempotent and nil-safe. Used by SPEC 020
// idle-suspend to wake an endpoint lazily on the next dial through it.
//
// The error is returned, not swallowed: device.Up() runs BindUpdate as its first
// step, so it fails whenever the UDP socket cannot be re-opened (a network
// transition racing the wake, a protect callback refusing the fd). wireguard-go
// then falls back to deviceStateDown, and a caller that assumed success would
// leave the endpoint marked live over a device that is down — silently
// black-holing every packet routed through it, with no path back up.
func (e *Endpoint) Resume() error {
	e.stateAccess.Lock()
	defer e.stateAccess.Unlock()
	e.idle.Store(false)
	if e.resumeErrHook != nil { // tests only: stand in for a device.Up() failure
		return e.resumeErrHook()
	}
	wgDevice := e.device.Load()
	if wgDevice == nil || e.pause != nil && e.pause.IsNetworkPaused() { // lx: as upstream resumeLocked
		return nil
	}
	e.markSessionUp() // lx: SPEC 145
	return wgDevice.Up()
}

// ActiveTCPFlows reports the number of TCP connections dialed through the
// device's userspace stack and not closed yet (0 for the system-interface
// device, which has no such count). lx: SPEC 020 — precise, keepalive-immune
// "live flows" gate for the idle tick.
func (e *Endpoint) ActiveTCPFlows() uint64 {
	if counter, ok := e.loadTunDevice().(interface{ CurrentEstablished() uint64 }); ok { // issue #75
		return counter.CurrentEstablished()
	}
	return 0
}

// TransferTotals reports the sum of rx+tx bytes across all peers, read from the
// device's IPC state. The SPEC 020 idle tick compares it between ticks to detect
// traffic on established flows, which never re-enters the protocol dial path.
// NOTE: WireGuard keepalive and rekey traffic moves these counters too — the
// caller must apply a byte threshold, not a bare "changed" check, or a
// persistent_keepalive peer would never be considered idle. Only called for
// suspend candidates (unreachable + dial-idle), so the IpcGet string round-trip
// is off the hot path. Returns 0 for a nil device.
func (e *Endpoint) TransferTotals() uint64 {
	dev := e.device.Load()
	if dev == nil {
		return 0
	}
	ipc, err := dev.IpcGet()
	if err != nil {
		return 0
	}
	var total uint64
	for _, line := range strings.Split(ipc, "\n") {
		if value, ok := strings.CutPrefix(line, "rx_bytes="); ok {
			if n, err := strconv.ParseUint(value, 10, 64); err == nil {
				total += n
			}
		} else if value, ok := strings.CutPrefix(line, "tx_bytes="); ok {
			if n, err := strconv.ParseUint(value, 10, 64); err == nil {
				total += n
			}
		}
	}
	return total
}

// SetResumeErrHookForTest injects a Resume failure. Test-only.
func (e *Endpoint) SetResumeErrHookForTest(hook func() error) {
	e.resumeErrHook = hook
}

// lx: SPEC 041 v2 — wake-nudge passthrough: rebind the device's socket now if
// its session is provably dead (see device.RebindIfSessionStale). Nil-safe
// over a torn-down endpoint (SPEC 020 level 3 releases the device). Like
// BindUpdate it leaves an idle or paused device alone.
func (e *Endpoint) RebindIfSessionStale() bool {
	e.stateAccess.Lock()
	defer e.stateAccess.Unlock()
	wgDevice := e.device.Load()
	if wgDevice == nil || e.idle.Load() || e.pause != nil && e.pause.IsNetworkPaused() {
		return false
	}
	return wgDevice.RebindIfSessionStale()
}
