//go:build with_lx_idle_suspend

package wireguard

// lx: SPEC 098 §3 — lazy build and the build budget (SPEC 097) belong to the
// lx.wg.idle block and act only in a build with with_lx_idle_suspend.
const lazyBuildSupported = true
