//go:build with_lxd && darwin

package lxd

import "golang.org/x/sys/unix"

// renameNoReplace renames without replacing an existing entry.
func renameNoReplace(from string, to string) error {
	return unix.RenamexNp(from, to, unix.RENAME_EXCL)
}
