//go:build !with_lx_idle_suspend

// lx:begin idle-suspend
package route

import (
	"github.com/sagernet/sing-box/option"
)

// idleSuspendIgnoredWarning is logged once at start by a build without
// `with_lx_idle_suspend` when the config carries an effective lx.wg.idle key.
const idleSuspendIgnoredWarning = "lx.wg.idle.* is ignored: this build lacks idle-suspend support (mobile-only feature), WireGuard endpoints stay up"

// idleSuspendRequested reports whether any lx.wg.idle key is in effect: the
// idle windows, an explicit teardown including "0", lazy_build, build_max,
// build_overflow "build". lx.wg.buffers and lx.wg.connected_socket act in every
// build and are not part of it (SPEC 098 §2.1).
func (r *Router) idleSuspendRequested() bool {
	wg := lxWG(r.ctx)
	return r.idleSuspend > 0 || r.idleSuspendReachable > 0 || r.idleTeardownSet ||
		wg.LazyBuild || wg.BuildMax > 0 || wg.BuildOverflow != option.LXBuildOverflowWait
}

// startIdleSuspend is the no-`with_lx_idle_suspend` stub. The idle-suspend tick
// (SPEC 020) is a mobile-only power/RAM feature — it pays off where many idle
// endpoints keep their recv-worker bufsArrs (phones; BatchSize=128 on Android
// and Linux), so it is gated behind the build tag and included only in mobile
// builds.
//
// A config made for a phone carries lx.wg.idle by default, and the same config
// is often run on a desktop. Without the tag such keys are ignored with one
// warning (SPEC 098 §3): the endpoints are built at start and never suspended,
// which is what a desktop build does anyway. When nothing is set the stub is a
// clean no-op and the endpoint idle machinery (stampActivity / resumeOnDial)
// stays dormant: idleAsleep is never set, so resumeOnDial always takes its fast
// path and the hot dial path is unaffected.
func (r *Router) startIdleSuspend() error {
	if r.idleSuspendRequested() {
		r.logger.Warn(idleSuspendIgnoredWarning)
	}
	return nil
}

// stopIdleSuspend is a no-op without the tag (no tick goroutine was ever started).
func (r *Router) stopIdleSuspend() {}

// OutboundReachable implements adapter.ReachabilityReporter. Without the tag no
// endpoint is ever idle-suspended, so probe gating must never engage: everything
// reports reachable.
func (r *Router) OutboundReachable(tag string) bool { return true }

// SelectionRefs implements adapter.ReachabilityReporter. Without the tag there
// is no build budget to rank victims for (SPEC 097).
func (r *Router) SelectionRefs(tag string) (manual int, auto int) { return 0, 0 }

// lx:end idle-suspend
