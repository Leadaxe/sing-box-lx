//go:build with_lxd

package lxd

// The daemon's directories (SPEC 180 §3): the core's working directory, the
// resources, the Tailscale zone and the received Taildrop files. Paths come
// from daemon.json, a relative one from the state dir; all of them are
// resolved, checked and created before the control listener comes up.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	E "github.com/sagernet/sing/common/exceptions"
)

const (
	defaultCoreDirName      = "core"
	defaultResourcesDirName = "resources"
	defaultTaildropDirName  = "taildrop"
	// The directory the daemon owns under the system temporary directory.
	tempDirName = "sing-box-lxd"
)

// DefaultTaildropDir is tailscale.taildrop_dir when daemon.json has none:
// <temp>/sing-box-lxd/taildrop (SPEC 180 §3.1).
func DefaultTaildropDir() string {
	return filepath.Join(os.TempDir(), tempDirName, defaultTaildropDirName)
}

// resolveDaemonDir: empty = the default, relative = from the state dir.
func resolveDaemonDir(stateDir string, value string, fallback string) string {
	if value == "" {
		return filepath.Clean(fallback)
	}
	if !filepath.IsAbs(value) {
		return filepath.Join(stateDir, value)
	}
	return filepath.Clean(value)
}

type daemonDirectory struct {
	key  string
	path string
}

// PrepareDaemonDirs resolves the directories of daemon.json into options,
// checks them against each other and the state dir (a failure refuses the
// start), walks each as a trusted folder and creates what is missing with
// 0700 (a failure turns its function off, SPEC 183). The Taildrop directory never refuses it: a directory
// that cannot be used turns Taildrop off on the nodes without their own
// taildrop_directory, with a warning in options.StartWarnings (SPEC 181
// §4.1-§4.2). The state dir must be absolute.
func PrepareDaemonDirs(options *Options, config DaemonConfig) error {
	stateDir := options.StateDir
	if err := CheckStateDir(stateDir); err != nil {
		return err
	}
	directories := []daemonDirectory{
		{"core.dir", resolveDaemonDir(stateDir, config.CoreDir, filepath.Join(stateDir, defaultCoreDirName))},
		{"resources.dir", resolveDaemonDir(stateDir, config.ResourcesDir, filepath.Join(stateDir, defaultResourcesDirName))},
		{"tailscale.dir", resolveDaemonDir(stateDir, config.TailscaleDir, filepath.Join(stateDir, tailscaleStateRootName))},
	}
	if err := checkDaemonDirs(stateDir, directories); err != nil {
		return err
	}
	// A folder that fails its walk (another user's, writable by others, a
	// file in its place, one that cannot be created) does not refuse the
	// start: its function is off (SPEC 183 §4.3, §4.4, §4.6).
	for _, directory := range directories {
		if problem := checkDaemonFolder(directory.path); problem != nil {
			options.folderProblems = append(options.folderProblems, daemonFolderProblem{key: directory.key, path: directory.path, problem: problem})
		}
	}
	options.CoreDir = directories[0].path
	options.ResourcesDir = directories[1].path
	options.TailscaleDir = directories[2].path
	owner := resolveTaildropOwner(config.TaildropOwner)
	options.StartWarnings = append(options.StartWarnings, owner.warnings...)
	if owner.off != "" {
		options.StartWarnings = append(options.StartWarnings, owner.off)
	}
	taildrop := prepareTaildropRoot(stateDir, directories, resolveDaemonDir(stateDir, config.TaildropDir, DefaultTaildropDir()), config.TaildropDir == "", owner)
	options.StartWarnings = append(options.StartWarnings, taildrop.warnings...)
	options.TaildropDir = taildrop.path
	options.taildrop = taildrop
	if warning := staleTailscaleZone(stateDir, options.TailscaleDir); warning != "" {
		options.StartWarnings = append(options.StartWarnings, warning)
	}
	return nil
}

// checkDaemonDirs: no directory is the state dir or contains it, none lies in
// <state_dir>/hooks, and no two are equal or nested (SPEC 180 §3.2).
func checkDaemonDirs(stateDir string, directories []daemonDirectory) error {
	hooksDir := filepath.Join(stateDir, "hooks")
	for _, directory := range directories {
		if pathWithin(stateDir, directory.path) {
			return E.New("lxd: daemon.json: ", directory.key, " ", directory.path, " must not be the state directory or contain it")
		}
		if pathWithin(directory.path, hooksDir) {
			return E.New("lxd: daemon.json: ", directory.key, " ", directory.path, " must not lie inside ", hooksDir)
		}
	}
	for index, directory := range directories {
		for _, other := range directories[index+1:] {
			if pathWithin(directory.path, other.path) || pathWithin(other.path, directory.path) {
				return E.New("lxd: daemon.json: ", directory.key, " ", directory.path, " and ", other.key, " ", other.path,
					" must not be the same directory or lie inside each other")
			}
		}
	}
	return nil
}

// mkdirPrivate creates path and its missing parents, each with 0700 set
// explicitly rather than left to the umask (SPEC 180 §7.4). An existing path
// must be a directory; its mode is not touched.
func mkdirPrivate(path string) error {
	info, err := os.Stat(path)
	if err == nil {
		if !info.IsDir() {
			return E.New(path, " is not a directory")
		}
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	parent := filepath.Dir(path)
	if parent != path {
		if err = mkdirPrivate(parent); err != nil {
			return err
		}
	}
	if err = os.Mkdir(path, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return os.Chmod(path, 0o700)
}

// prepareTaildropDir creates the Taildrop directory and says what is wrong
// with it and at which path, "" when nothing is. Under the system temporary
// directory, which every user can write to, every component from <temp> down
// is checked before anything is created in it: a directory, not a symlink (or
// a Windows reparse point), owned by the daemon's user (on Windows by the
// daemon's account or an administrative one). Elsewhere only the directory
// itself is checked (SPEC 180 §3.2 step 5).
func prepareTaildropDir(path string) (at string, problem string) {
	components, underTemp := taildropComponents(path)
	if !underTemp {
		if err := mkdirPrivate(filepath.Dir(path)); err != nil {
			return path, path + " cannot be created: " + err.Error()
		}
	}
	for _, component := range components {
		info, err := os.Lstat(component)
		if errors.Is(err, fs.ErrNotExist) {
			if err = os.Mkdir(component, 0o700); err != nil {
				return component, component + " cannot be created: " + err.Error()
			}
			if err = os.Chmod(component, 0o700); err != nil {
				return component, component + " cannot be created: " + err.Error()
			}
			continue
		}
		if err != nil {
			return component, component + " cannot be read: " + err.Error()
		}
		if problem = taildropComponentProblem(component, info, underTemp); problem != "" {
			return component, problem
		}
	}
	return "", ""
}

// taildropComponents are the directories a Taildrop folder is checked at:
// every one below <temp> when it lies there, the folder alone elsewhere.
func taildropComponents(path string) (components []string, underTemp bool) {
	temp := filepath.Clean(os.TempDir())
	relative, err := filepath.Rel(temp, path)
	if err != nil || relative == "." || !filepath.IsLocal(relative) {
		return []string{path}, false
	}
	current := temp
	for _, part := range splitPath(relative) {
		current = filepath.Join(current, part)
		components = append(components, current)
	}
	return components, true
}

func taildropComponentProblem(component string, info fs.FileInfo, underTemp bool) string {
	problem := untrustedDirectory(component, info)
	if problem == "" && underTemp {
		problem = foreignTempDirectory(component)
	}
	return problem
}

// untrustedDirectory says why an existing component must not receive the
// daemon's files, "" when it may.
func untrustedDirectory(path string, info fs.FileInfo) string {
	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		if err != nil {
			return path + " is a symlink"
		}
		return path + " is a symlink to " + target + "; the daemon does not write through it"
	}
	if info.Mode()&fs.ModeIrregular != 0 {
		return path + " is a reparse point; the daemon does not write through it"
	}
	if !info.IsDir() {
		return path + " is not a directory"
	}
	if owner, known := fileOwner(info); known && owner != daemonUID() {
		return path + " belongs to uid " + strconv.Itoa(int(owner)) + ", the daemon runs as uid " + strconv.Itoa(int(daemonUID()))
	}
	return ""
}

// splitPath splits a relative, clean path into its elements.
func splitPath(relative string) []string {
	var parts []string
	for relative != "" && relative != "." {
		directory, file := filepath.Split(relative)
		parts = append([]string{file}, parts...)
		relative = filepath.Clean(directory)
		if directory == "" {
			break
		}
	}
	return parts
}

// staleTailscaleZone warns when tailscale.dir moved away from the default
// while the default still holds node directories (SPEC 180 §3.3).
func staleTailscaleZone(stateDir string, zone string) string {
	defaultZone := filepath.Join(stateDir, tailscaleStateRootName)
	if sameDirectory(zone, defaultZone) {
		return ""
	}
	entries, err := os.ReadDir(defaultZone)
	if err != nil {
		return ""
	}
	nodes := 0
	for _, entry := range entries {
		if entry.IsDir() {
			nodes++
		}
	}
	if nodes == 0 {
		return ""
	}
	return "lxd: " + defaultZone + " holds Tailscale state of " + strconv.Itoa(nodes) + " nodes, tailscale.dir is " + zone + "; the state is not moved"
}
