package wireguard

// lx: SPEC 226 — a start without a default route.
//
// The network manager pauses the network when there is no default route, and
// since v1.14.13 upstream keeps the device of an endpoint down meanwhile. Until
// then the device came up whatever the network was. A router or a server that
// serves a local network has no default route and needs none: its peers are
// reachable all the same. So a pause that was there before the start does not
// hold the device; the next event of the network puts upstream's rules back.
// Where the platform reports the default interface (the applications of a phone)
// no default interface means no network, and the device waits for one.

import (
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/service"
)

// noteStartPause runs ahead of the registration of the pause callback, which
// clears the mark.
func (e *Endpoint) noteStartPause() {
	platform := service.FromContext[adapter.PlatformInterface](e.options.Context)
	e.startedPaused.Store(e.pause != nil && e.pause.IsNetworkPaused() &&
		(platform == nil || !platform.UsePlatformDefaultInterfaceMonitor()))
}

// heldByPause reports whether a pause of the network keeps the device down.
func (e *Endpoint) heldByPause() bool {
	return e.pause != nil && e.pause.IsNetworkPaused() && !e.startedPaused.Load()
}
