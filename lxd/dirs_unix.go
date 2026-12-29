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

// keepOwner gives file the owner and the group of the file it replaces.
func keepOwner(file *os.File, replaced fs.FileInfo) error {
	want, isStat := replaced.Sys().(*syscall.Stat_t)
	if !isStat {
		return nil
	}
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if have, _ := info.Sys().(*syscall.Stat_t); have != nil && have.Uid == want.Uid && have.Gid == want.Gid {
		return nil
	}
	return file.Chown(int(want.Uid), int(want.Gid))
}

func daemonUID() uint32 {
	return uint32(os.Geteuid())
}
