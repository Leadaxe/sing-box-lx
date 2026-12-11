//go:build with_lxd && unix

package lxd

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/sagernet/sing-box/log"

	"golang.org/x/sys/unix"
)

// shapeTaildropFolder gives one of the daemon's Taildrop folders root, the
// owner's group and 0750, and every regular file directly in it the owner
// and 0600, all by descriptor. A folder that is missing or fails its walk is
// skipped: root does not act in a foreign folder.
func shapeTaildropFolder(path string, owner taildropOwner) {
	if _, problem := trustedDir(filepath.Dir(path), rootTrustRule()); problem != nil {
		return
	}
	directory, err := openDirectoryNoFollow(path)
	if err != nil {
		return
	}
	defer directory.Close()
	stat, err := statFile(directory)
	if err != nil || !stat.known || stat.uid != 0 {
		return
	}
	if stat.gid != owner.gid || stat.mode.Perm() != 0o750 {
		if err = directory.Chown(0, int(owner.gid)); err == nil {
			err = directory.Chmod(0o750)
		}
		if err != nil {
			log.Warn("lxd: Taildrop: ", path, ": ", err)
			return
		}
	}
	names, err := directory.Readdirnames(-1)
	if err != nil {
		log.Warn("lxd: Taildrop: read ", path, ": ", err)
		return
	}
	fd := int(directory.Fd())
	given := 0
	for _, name := range names {
		changed, warning := shapeTaildropFile(fd, path, name, owner)
		if warning != "" {
			log.Warn(warning)
		}
		if changed {
			given++
		}
	}
	if given > 0 {
		log.Info("lxd: Taildrop: ", given, " received files in ", path, " given to ", userName(owner.uid))
	}
}

// shapeTaildropFile gives one entry of a Taildrop folder its owner and mode
// when it is a regular file; anything else only root could have made, and it
// is left as it is with a warning.
func shapeTaildropFile(directory int, folder string, name string, owner taildropOwner) (bool, string) {
	path := filepath.Join(folder, name)
	var before unix.Stat_t
	if err := unix.Fstatat(directory, name, &before, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return false, "lxd: Taildrop: " + path + ": " + err.Error()
	}
	if before.Mode&unix.S_IFMT != unix.S_IFREG {
		return false, "lxd: Taildrop: " + path + " is not a regular file; left as it is"
	}
	fd, err := unix.Openat(directory, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return false, "lxd: Taildrop: " + path + ": " + err.Error()
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return false, "lxd: Taildrop: " + path + ": " + err.Error()
	}
	if !info.Mode().IsRegular() {
		return false, "lxd: Taildrop: " + path + " is not a regular file; left as it is"
	}
	current := trustStatOf(info)
	mode := info.Mode() & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)
	if current.uid == owner.uid && current.gid == owner.gid && mode == 0o600 {
		return false, ""
	}
	if err = file.Chown(int(owner.uid), int(owner.gid)); err == nil {
		err = file.Chmod(0o600)
	}
	if err != nil {
		return false, "lxd: Taildrop: " + path + " not given to uid " + strconv.FormatUint(uint64(owner.uid), 10) + ": " + err.Error()
	}
	return true, ""
}
