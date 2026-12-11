//go:build with_lxd && windows

package lxd

import (
	"io/fs"
	"os"
)

// Windows has no uids: the walk checks reparse points only (SPEC 183 §2.4).
func trustLstat(path string) (trustStat, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return trustStat{}, err
	}
	return trustStatOf(info), nil
}

func trustStatOf(info fs.FileInfo) trustStat {
	return trustStat{mode: info.Mode()}
}

func openDirectoryNoFollow(path string) (*os.File, error) {
	return os.Open(path)
}

func trustOwnersExist() bool {
	return false
}

func fileSystemName(path string) string {
	return ""
}

// fileNoFollow: Windows has no O_NOFOLLOW; the walk refused reparse points.
const fileNoFollow = 0
