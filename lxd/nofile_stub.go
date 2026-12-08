//go:build with_lxd && !linux

package lxd

// raiseServiceNofile is linux-only: launchd and the Windows SCM start the
// daemon without a descriptor ceiling this low (SPEC 057).
func raiseServiceNofile() {}
