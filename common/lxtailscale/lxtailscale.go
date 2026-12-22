// Package lxtailscale carries the daemon's hook into the start of the
// Tailscale endpoint (lx: SPEC 183 §4.3). Outside the daemon (libbox, the
// CLI) the hook is nil and the endpoint creates its state directory itself.
package lxtailscale

import "sync/atomic"

// checkStateDirectory is called with the absolute state directory of an
// endpoint before the endpoint creates or reads anything in it.
var checkStateDirectory atomic.Pointer[func(dir string) error]

// SetCheckStateDirectory sets the hook, nil removes it. An error of the hook
// fails the start of that endpoint; the rest of the core keeps running.
func SetCheckStateDirectory(check func(dir string) error) {
	if check == nil {
		checkStateDirectory.Store(nil)
		return
	}
	checkStateDirectory.Store(&check)
}

// CheckStateDirectory calls the hook; without one every directory passes.
func CheckStateDirectory(dir string) error {
	if check := checkStateDirectory.Load(); check != nil {
		return (*check)(dir)
	}
	return nil
}
