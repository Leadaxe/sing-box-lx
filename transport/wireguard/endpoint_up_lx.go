package wireguard

// lx: SPEC 030, SPEC 210 — the first Up of a device runs off the start path.
//
// Until v1.14.13 the tun device reported EventUp and the event worker of the
// wireguard device brought it up. Upstream now calls Up inside Start and fails
// the start with its error. Up opens the sockets and, with a
// persistent_keepalive, sends the first handshake on the same goroutine: a
// peer given by name waits for DNS there, a detour for its dial. Inside Start
// that would hold the start of the box for every such endpoint in turn, and a
// busy listen_port would stop the box instead of leaving one node down. So Up
// stays in the background, and its error stays a log line (wireguard-go
// reports it itself: "unable to update bind").

import "github.com/sagernet/wireguard-go/device"

// startBringUp runs bringUp in the background. Close and Teardown end a detour
// dial in progress, close the device and wait for it (e.up).
func (e *Endpoint) startBringUp(wgDevice *device.Device) {
	e.up.Add(1)
	go func() {
		defer e.up.Done()
		e.bringUp(wgDevice)
	}()
}

// bringUp raises the freshly started device unless something has put it down
// meanwhile. Up runs outside stateAccess: it can sit in a detour dial, and
// Close, Suspend and the pre-pass take stateAccess to end that dial
// (stopDetourDial). One that got in between the check and the Up found the
// device still down, so the state is checked again after it.
func (e *Endpoint) bringUp(wgDevice *device.Device) {
	if !e.mayBeUp(wgDevice) {
		return
	}
	_ = wgDevice.Up()
	e.stateAccess.Lock()
	defer e.stateAccess.Unlock()
	if e.loadDevice() == wgDevice && !e.mayBeUpLocked(wgDevice) {
		e.stopDetourDial()
		wgDevice.Down()
		e.markSessionDown()
	}
}

func (e *Endpoint) mayBeUp(wgDevice *device.Device) bool {
	e.stateAccess.Lock()
	defer e.stateAccess.Unlock()
	return e.mayBeUpLocked(wgDevice)
}

// mayBeUpLocked reports whether wgDevice is still the device of the endpoint
// and nothing holds it down: a paused network (the wake brings it up), the idle
// sleep (SPEC 020), the shutdown pre-pass (SPEC 030).
func (e *Endpoint) mayBeUpLocked(wgDevice *device.Device) bool {
	return e.loadDevice() == wgDevice &&
		(e.pause == nil || !e.pause.IsNetworkPaused()) &&
		!e.suspended.Load() && !e.quiesced.Load()
}
