package wireguard

// lx: SPEC 226, SPEC 227 — a network without a default route.
//
// The network manager pauses the network when there is no default route, and
// upstream keeps the link of an endpoint closed meanwhile. A router or a server
// that serves a local network needs no default route: its peers are reachable all
// the same. So the pause does not touch the link, neither at the start nor later.
// Where the platform reports the default interface (the applications of a phone)
// no default interface means no network, and upstream's rules hold: the link is
// closed and waits for one.
//
// The return of the route brings an interface update, and for the sessions that
// is a change of the interface: they go on, a handshake goes along with the first
// data, and one that is running is repeated at once.

import (
	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
)

// noteNoRouteLx settles whether the endpoint works without a default route. It
// runs ahead of the registration of the pause callback. Under stateAccess.
func (w *Endpoint) noteNoRouteLx() {
	platform := service.FromContext[adapter.PlatformInterface](w.ctx)
	w.needsNoRoute.Store(platform == nil || !platform.UsePlatformDefaultInterfaceMonitor())
}

// heldByPauseLx reports whether a pause of the network keeps the link closed.
func (w *Endpoint) heldByPauseLx() bool {
	return w.pause != nil && w.pause.IsNetworkPaused() && !w.needsNoRoute.Load()
}

// staysUpLx takes a pause event of an endpoint that works without a default
// route. A sleeper forgets its sessions with the wake, as it does after any loss
// of the network. The end of the pause goes on to upstream's handler: a socket
// that could not be opened without a route is opened by it.
func (w *Endpoint) staysUpLx(event int) bool {
	if event != pause.EventNetworkPause || !w.needsNoRoute.Load() {
		return false
	}
	if w.suspended.Load() {
		w.networkLosses.Add(1)
	}
	return true
}

// startLinkLx is the first opening of the link. Without a default route its
// failure does not stop the box: the return of the network opens the link again.
func (w *Endpoint) startLinkLx() error {
	err := w.link.Start()
	if err != nil && w.pause != nil && w.pause.IsNetworkPaused() {
		w.logger.Error(E.Cause(err, "start WireGuard without a default route"))
		return nil
	}
	return err
}
