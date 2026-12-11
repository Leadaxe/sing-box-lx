//go:build with_lxd && unix && !linux && !darwin

package lxd

func fileSystemName(path string) string {
	return ""
}
