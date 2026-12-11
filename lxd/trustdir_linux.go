//go:build with_lxd && linux

package lxd

import "golang.org/x/sys/unix"

// fileSystemName is " (vfat)" for the file systems that keep no owners, ""
// otherwise (SPEC 181 §8).
func fileSystemName(path string) string {
	var stat unix.Statfs_t
	if unix.Statfs(path, &stat) != nil {
		return ""
	}
	switch stat.Type {
	case unix.MSDOS_SUPER_MAGIC:
		return " (vfat)"
	case 0x2011BAB0:
		return " (exfat)"
	case 0x5346544E, 0x7366746E:
		return " (ntfs)"
	case unix.FUSE_SUPER_MAGIC:
		return " (fuse)"
	}
	return ""
}
