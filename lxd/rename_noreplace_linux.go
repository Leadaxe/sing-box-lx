//go:build with_lxd && linux

package lxd

import "golang.org/x/sys/unix"

// renameNoReplace renames without replacing an existing entry.
func renameNoReplace(from string, to string) error {
	return unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
}
