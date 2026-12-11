//go:build with_lxd && unix

package lxd

import (
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func trustLstat(path string) (trustStat, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return trustStat{}, err
	}
	return trustStatOf(info), nil
}

func trustStatOf(info fs.FileInfo) trustStat {
	result := trustStat{mode: info.Mode()}
	if stat, isStat := info.Sys().(*syscall.Stat_t); isStat {
		result.known = true
		result.uid = stat.Uid
		result.gid = stat.Gid
		result.nlink = uint64(stat.Nlink)
	}
	return result
}

// openDirectoryNoFollow opens a directory for fchown/fchmod; a link or a
// file in its place fails the open.
func openDirectoryNoFollow(path string) (*os.File, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(fd), path), nil
}

// trustOwnersExist: uids and chown exist here, and the daemon may give a
// directory away only as root.
func trustOwnersExist() bool {
	return os.Geteuid() == 0
}

// fileNoFollow refuses a link in the last component of an open.
const fileNoFollow = unix.O_NOFOLLOW
