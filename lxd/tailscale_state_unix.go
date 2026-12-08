//go:build with_lxd && unix

package lxd

import (
	"io/fs"
	"syscall"
)

// trustedSymlink: a symlink owned by root sits where only root could have put
// it (/var → /private/var on macOS); one owned by a user may have been planted.
func trustedSymlink(info fs.FileInfo) bool {
	stat, isStat := info.Sys().(*syscall.Stat_t)
	return isStat && stat.Uid == 0
}
