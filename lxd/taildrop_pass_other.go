//go:build with_lxd && !unix

package lxd

// shapeTaildropFolder: the key has no effect here (SPEC 181 §6).
func shapeTaildropFolder(path string, owner taildropOwner) {}
