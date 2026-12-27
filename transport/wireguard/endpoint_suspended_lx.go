package wireguard

import (
	"strconv"
	"strings"
)

// Suspended reports whether the protocol layer holds the device down (Suspend
// or Teardown without a Resume or Rebuild since). lx: SPEC 106 — lets the
// protocol-side tests see that a toggle reached the device.
func (e *Endpoint) Suspended() bool {
	return e.suspended.Load()
}

// Suspend brings the WireGuard device down without closing it, stopping the
// (junk) handshake machinery. The protocol layer calls it whenever it puts the
// endpoint to sleep: for the idle tick (SPEC 020), the build budget (SPEC
// 097) and the manual switch (SPEC 106).
// Idempotent; with no device (torn down, never built, closed) only the flag is
// set.
//
// device.Down() closes the UDP socket, which makes RoutineReceiveIncoming exit
// and release its bufsArrs (the dominant per-endpoint heap / GC-scan holder,
// ~8 MB per recv-worker). The trade-off is that Down zeroes the crypto session,
// so Resume pays a fresh handshake.
//
// The flag and the Down go under stateAccess together, as the pause handler
// reads the flag and brings the device Up under it: a network wake that had read
// suspended == false would otherwise raise a device that is being put to sleep.
func (e *Endpoint) Suspend() {
	e.stateAccess.Lock()
	defer e.stateAccess.Unlock()
	e.suspended.Store(true)
	if wgDevice := e.loadDevice(); wgDevice != nil { // issue #75
		e.stopDetourDial() // SPEC 210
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
	e.suspended.Store(false)
	if e.resumeErrHook != nil { // tests only: stand in for a device.Up() failure
		return e.resumeErrHook()
	}
	if wgDevice := e.loadDevice(); wgDevice != nil { // issue #75
		e.markSessionUp() // lx: SPEC 145
		return wgDevice.Up()
	}
	return nil
}

// ActiveTCPFlows reports the number of ESTABLISHED TCP connections inside the
// device's gVisor stack (0 for the system-interface device, which has no
// stack). lx: SPEC 020 — precise, keepalive-immune "live flows" gate for the
// idle tick.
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
	dev := e.loadDevice() // issue #75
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
// over a torn-down endpoint (SPEC 020 level 3 releases the device).
func (e *Endpoint) RebindIfSessionStale() bool {
	wgDevice := e.loadDevice() // issue #75
	if wgDevice == nil {
		return false
	}
	return wgDevice.RebindIfSessionStale()
}
