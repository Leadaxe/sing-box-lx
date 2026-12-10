//go:build with_lxd && darwin

package lxd

import "golang.org/x/sys/unix"

// fileSystemName is " (msdos)" and the like, from the mount's type name.
func fileSystemName(path string) string {
	var stat unix.Statfs_t
	if unix.Statfs(path, &stat) != nil {
		return ""
	}
	name := unix.ByteSliceToString(stat.Fstypename[:])
	switch name {
	case "msdos", "exfat", "ntfs", "fusefs", "smbfs":
		return " (" + name + ")"
	}
	return ""
}
