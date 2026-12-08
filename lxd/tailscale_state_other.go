//go:build with_lxd && !unix

package lxd

import "io/fs"

// trustedSymlink: no symlink or junction in the path of a state root is
// trusted where the owner is not read (Windows).
func trustedSymlink(info fs.FileInfo) bool {
	return false
}
