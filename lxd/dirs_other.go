//go:build with_lxd && !unix

package lxd

import (
	"io/fs"
	"os"
)

// fileOwner: owners are ACLs here, not uids; the Taildrop directory on
// Windows lies in the SYSTEM-only temporary directory (SPEC 180 §3.1).
func fileOwner(info fs.FileInfo) (uint32, bool) {
	return 0, false
}

// keepOwner: the access of a new file comes from its directory here, as for
// every file the daemon writes.
func keepOwner(file *os.File, replaced fs.FileInfo) error {
	return nil
}

func daemonUID() uint32 {
	return 0
}
