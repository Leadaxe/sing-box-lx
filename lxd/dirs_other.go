//go:build with_lxd && !unix

package lxd

import "io/fs"

// fileOwner: owners are ACLs here, not uids; the Taildrop directory on
// Windows lies in the SYSTEM-only temporary directory (SPEC 180 §3.1).
func fileOwner(info fs.FileInfo) (uint32, bool) {
	return 0, false
}

func daemonUID() uint32 {
	return 0
}
