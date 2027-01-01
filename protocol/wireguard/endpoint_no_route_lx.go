package wireguard

// lx: SPEC 226 — a start without a default route.
//
// The network manager pauses the network when there is no default route, and
// upstream keeps the link of an endpoint closed meanwhile. A router or a server
// that serves a local network has no default route and needs none: its peers are
// reachable all the same. So a pause that was there before the start does not
// hold the link; the next event of the network puts upstream's rules back. Where
// the platform reports the default interface (the applications of a phone) no
// default interface means no network, and the link waits for one.

import (
	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/service"
)

// noteStartPauseLx runs ahead of the registration of the pause callback, which
// clears the mark. Under stateAccess.
func (w *Endpoint) noteStartPauseLx() {
	platform := service.FromContext[adapter.PlatformInterface](w.ctx)
	w.startedPaused.Store(w.pause != nil && w.pause.IsNetworkPaused() &&
		(platform == nil || !platform.UsePlatformDefaultInterfaceMonitor()))
}

// heldByPauseLx reports whether a pause of the network keeps the link closed.
func (w *Endpoint) heldByPauseLx() bool {
	return w.pause != nil && w.pause.IsNetworkPaused() && !w.startedPaused.Load()
}

// startLinkLx is the first opening of the link. Without a default route its
// failure does not stop the box: the return of the network opens the link again.
func (w *Endpoint) startLinkLx() error {
	err := w.link.Start()
	if err != nil && w.startedPaused.Load() {
		w.logger.Error(E.Cause(err, "start WireGuard without a default route"))
		return nil
	}
	return err
}
