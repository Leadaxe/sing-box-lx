//go:build !with_lx_idle_suspend

package wireguard

// lx: SPEC 098 §3 — a build without with_lx_idle_suspend ignores the whole
// lx.wg.idle block, lazy_build and build_max included: every endpoint is built
// at start and no build budget exists. The router logs the warning
// (route/idle_suspend_stub_lx.go).
const lazyBuildSupported = false
