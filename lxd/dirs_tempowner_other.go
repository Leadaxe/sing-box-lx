//go:build with_lxd && !windows

package lxd

// foreignTempDirectory: the owner of a component under <temp> is a uid here,
// and untrustedDirectory has compared it already.
func foreignTempDirectory(path string) string {
	return ""
}
