//go:build with_lxd && unix

package lxd

import (
	"io/fs"
	"os"
	"syscall"
)

// fileOwner is the uid that owns the file.
func fileOwner(info fs.FileInfo) (uint32, bool) {
	stat, isStat := info.Sys().(*syscall.Stat_t)
	if !isStat {
		return 0, false
	}
	return stat.Uid, true
}

func daemonUID() uint32 {
	return uint32(os.Geteuid())
}
