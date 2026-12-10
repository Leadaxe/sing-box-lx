//go:build with_lxd

package lxd

// The trusted folder (SPEC 183 §2, SPEC 181 §4.2/§4.4). The daemon writes,
// truncates and deletes only in folders no one else can change: every
// directory from the root of the file system down to the folder is a real
// directory, belongs to an accepted owner and has no write bit for group and
// others. A sticky directory (/tmp) is allowed above the folder: others create
// entries there but cannot remove or replace ours.
//
// The walk resolves links itself, component by component, and follows a link
// only when the link belongs to an accepted owner: filepath.EvalSymlinks
// follows every link without showing who owns it. One walk serves both tasks;
// the accepted owners are its parameter (Taildrop: root only; the daemon's
// other folders: root and the daemon's user).

import (
	"errors"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	E "github.com/sagernet/sing/common/exceptions"
)

// trustMaxLinks caps the links followed on one path, as the kernel does.
const trustMaxLinks = 40

// trustStat is what the walk reads of one component.
type trustStat struct {
	mode fs.FileMode
	// known: uid, gid and nlink are read (unix); Windows has none of them.
	known bool
	uid   uint32
	gid   uint32
	nlink uint64
}

// trustFS is the file system the walk reads. Tests feed it a table.
type trustFS struct {
	lstat    func(path string) (trustStat, error)
	readlink func(path string) (string, error)
}

var osTrustFS = trustFS{lstat: trustLstat, readlink: os.Readlink}

// trustRule says whom the walk trusts.
type trustRule struct {
	// owners are the accepted uids of directories and links.
	owners []uint32
	// ownerName names the accepted owner in the advice ("root", or the
	// daemon's user).
	ownerName string
	// file: the path names a file, not a folder. Its folder may be sticky
	// and writable by others (SPEC 183 §2.3); the file itself is checked
	// by the caller.
	file bool
	// anyOwner: resolve links only, check nothing (comparisons of paths).
	anyOwner bool
}

// accepts reports an accepted owner.
func (r trustRule) accepts(uid uint32) bool {
	for _, owner := range r.owners {
		if owner == uid {
			return true
		}
	}
	return false
}

// rootTrustRule: root only (the Taildrop folders, SPEC 181 §4.2).
func rootTrustRule() trustRule {
	return trustRule{owners: []uint32{0}, ownerName: "root"}
}

// daemonTrustRule: root and the user the daemon runs as (SPEC 183 §2.1).
func daemonTrustRule() trustRule {
	uid := daemonUID()
	if uid == 0 {
		return rootTrustRule()
	}
	return trustRule{owners: []uint32{0, uid}, ownerName: userName(uid)}
}

// The kinds of a failed walk; each has its own advice (SPEC 183 §3.1).
const (
	problemOwner = iota
	problemGroupWritable
	problemOthersWritable
	problemLink
	problemLinkCount
	problemNotDirectory
	problemNotRegular
	problemHardLinks
	problemUnreadable
	problemNoOwners
	problemReparse
	problemTaken
)

// pathProblem is why a path is not trusted: the component and what failed.
type pathProblem struct {
	kind int
	path string
	// text is "<path> <what failed>", the part of the WARN after the key.
	text  string
	owner string
}

func (p *pathProblem) Error() string {
	return p.text
}

// advice is what the operator does about it; key names the setting the
// WARN is about ("set another <key>"), set is that advice's own wording.
func (p *pathProblem) advice(set string) string {
	switch p.kind {
	case problemOwner:
		return "Give " + p.path + " to " + p.owner + " (chown " + p.owner + " " + p.path + ") or " + set
	case problemGroupWritable, problemOthersWritable:
		return "Remove the write bit (chmod go-w " + p.path + ") or " + set
	case problemLink, problemLinkCount:
		return "Replace the link " + p.path + " with a folder of " + p.owner + " or " + set
	case problemNotRegular, problemHardLinks:
		return "Remove " + p.path + " or " + set
	case problemNoOwners:
		return "Use a file system with owners, or " + set
	default:
		return "Fix " + p.path + " or " + set
	}
}

// walkResult is a path after the walk.
type walkResult struct {
	// resolved is the path with every link resolved; the missing tail is
	// appended as given.
	resolved string
	// missing are the components that do not exist, in order, absolute.
	missing []string
	// final is the last component when it exists.
	final trustStat
}

// userName is "alice" for uid 1000, the number when there is no such user.
func userName(uid uint32) string {
	if uid == 0 {
		return "root"
	}
	if found, err := user.LookupId(strconv.FormatUint(uint64(uid), 10)); err == nil && found.Username != "" {
		return found.Username
	}
	return strconv.FormatUint(uint64(uid), 10)
}

// userLabel is "uid 1000 (alice)", "uid 1000" without a name.
func userLabel(uid uint32) string {
	label := "uid " + strconv.FormatUint(uint64(uid), 10)
	if name := userName(uid); name != strconv.FormatUint(uint64(uid), 10) {
		label += " (" + name + ")"
	}
	return label
}

// splitAbs splits an absolute clean path into its root ("/", "C:\") and
// its elements.
func splitAbs(path string) (string, []string) {
	volume := filepath.VolumeName(path)
	root := volume + string(filepath.Separator)
	rest := strings.TrimPrefix(path[len(volume):], string(filepath.Separator))
	if rest == "" {
		return root, nil
	}
	return root, strings.Split(rest, string(filepath.Separator))
}

// walk resolves path and checks every directory on the way against rule.
// path must be absolute. A problem is the first component that fails; the
// missing tail is not created here.
func (t trustFS) walk(path string, rule trustRule) (walkResult, *pathProblem) {
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) {
		return walkResult{}, &pathProblem{kind: problemUnreadable, path: path, text: path + " is not an absolute path"}
	}
	root, pending := splitAbs(path)
	current := root
	links := 0
	// stickyWritable: the last directory checked is sticky and writable by
	// others; it may not be the folder itself.
	stickyWritable := false
	var stickyProblem *pathProblem
	info, err := t.lstat(root)
	if err != nil {
		return walkResult{}, &pathProblem{kind: problemUnreadable, path: root, text: root + " cannot be read: " + err.Error()}
	}
	if problem := checkTrustedDirectory(root, info, rule); problem != nil {
		if !isStickyProblem(info, problem) {
			return walkResult{}, problem
		}
		stickyWritable, stickyProblem = true, problem
	}
	final := info
	for len(pending) > 0 {
		name := pending[0]
		pending = pending[1:]
		if name == "" || name == "." {
			continue
		}
		if name == ".." {
			current = filepath.Dir(current)
			continue
		}
		next := filepath.Join(current, name)
		info, err = t.lstat(next)
		if errors.Is(err, fs.ErrNotExist) {
			result := walkResult{resolved: next}
			result.missing = append(result.missing, next)
			for _, rest := range pending {
				if rest == "" || rest == "." {
					continue
				}
				result.resolved = filepath.Join(result.resolved, rest)
				result.missing = append(result.missing, result.resolved)
			}
			return result, nil
		}
		if err != nil {
			return walkResult{}, &pathProblem{kind: problemUnreadable, path: next, text: next + " cannot be read: " + err.Error()}
		}
		if info.mode&fs.ModeSymlink != 0 || info.mode&fs.ModeIrregular != 0 {
			if !info.known && !rule.anyOwner {
				return walkResult{}, &pathProblem{kind: problemReparse, path: next, text: next + " is a reparse point"}
			}
			if !rule.anyOwner && !rule.accepts(info.uid) {
				kind := problemLink
				if rule.file && len(pending) == 0 {
					// A link in the place of the file: removed, not replaced
					// by a folder (SPEC 183 §3.1).
					kind = problemNotRegular
				}
				return walkResult{}, &pathProblem{kind: kind, path: next, owner: rule.ownerName, text: next + " is a symbolic link owned by " + userLabel(info.uid)}
			}
			links++
			if links > trustMaxLinks {
				return walkResult{}, &pathProblem{kind: problemLinkCount, path: next, owner: rule.ownerName, text: next + " leads through more than " + strconv.Itoa(trustMaxLinks) + " symbolic links"}
			}
			target, readErr := t.readlink(next)
			if readErr != nil {
				return walkResult{}, &pathProblem{kind: problemUnreadable, path: next, text: next + " cannot be read: " + readErr.Error()}
			}
			if filepath.IsAbs(target) {
				var targetRoot string
				var parts []string
				targetRoot, parts = splitAbs(filepath.Clean(target))
				current = targetRoot
				pending = append(parts, pending...)
			} else {
				pending = append(strings.Split(filepath.Clean(target), string(filepath.Separator)), pending...)
			}
			continue
		}
		if !info.mode.IsDir() {
			if len(pending) == 0 && rule.file {
				// The file itself: the caller checks it.
				return walkResult{resolved: next, final: info}, nil
			}
			return walkResult{}, &pathProblem{kind: problemNotDirectory, path: next, text: next + " is not a directory"}
		}
		problem := checkTrustedDirectory(next, info, rule)
		stickyWritable, stickyProblem = false, nil
		if problem != nil {
			if !isStickyProblem(info, problem) {
				return walkResult{}, problem
			}
			stickyWritable, stickyProblem = true, problem
		}
		current = next
		final = info
	}
	if stickyWritable {
		// The folder itself may not be sticky-writable: others could
		// create the daemon's names in it first.
		return walkResult{}, stickyProblem
	}
	return walkResult{resolved: current, final: final}, nil
}

// checkTrustedDirectory checks one existing directory: owner and write bits.
// Without owners (Windows) only the reparse check of the walk applies.
func checkTrustedDirectory(path string, info trustStat, rule trustRule) *pathProblem {
	if rule.anyOwner {
		return nil
	}
	if !info.mode.IsDir() {
		return &pathProblem{kind: problemNotDirectory, path: path, text: path + " is not a directory"}
	}
	if !info.known {
		return nil
	}
	mode := formatMode(info.mode)
	if !rule.accepts(info.uid) {
		return &pathProblem{kind: problemOwner, path: path, owner: rule.ownerName, text: path + " belongs to " + userLabel(info.uid) + ", mode " + mode}
	}
	if info.mode.Perm()&0o002 != 0 {
		return &pathProblem{kind: problemOthersWritable, path: path, text: path + " is " + userName(info.uid) + "'s, mode " + mode + ", writable by others"}
	}
	if info.mode.Perm()&0o020 != 0 {
		return &pathProblem{kind: problemGroupWritable, path: path, text: path + " is " + userName(info.uid) + "'s, mode " + mode + ", writable by its group"}
	}
	return nil
}

// isStickyProblem: the only problem of a directory is a write bit, and the
// directory is sticky: allowed above the folder.
func isStickyProblem(info trustStat, problem *pathProblem) bool {
	return info.mode&fs.ModeSticky != 0 && (problem.kind == problemOthersWritable || problem.kind == problemGroupWritable)
}

// trustedDir walks path; nil problem = every existing directory on the way
// passed. Missing components are reported in the result, not created.
func trustedDir(path string, rule trustRule) (walkResult, *pathProblem) {
	return osTrustFS.walk(path, rule)
}

// makeTrustedDir walks path and creates what is missing, one directory at a
// time, with perm and, where owners exist and uid is not negative, the owner
// uid:gid set on the descriptor. Nothing is created before every existing
// component passed. EEXIST (another process was first) is checked by the
// walk that follows. The result is the resolved path.
func makeTrustedDir(path string, rule trustRule, perm fs.FileMode, uid int, gid int) (string, *pathProblem) {
	result, problem := trustedDir(path, rule)
	if problem != nil {
		return "", problem
	}
	if len(result.missing) == 0 {
		return result.resolved, nil
	}
	for _, component := range result.missing {
		err := os.Mkdir(component, 0o700)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", &pathProblem{kind: problemUnreadable, path: component, text: component + " cannot be created: " + err.Error()}
		}
		if problem = setDirectoryOwner(component, perm, uid, gid); problem != nil {
			return "", problem
		}
	}
	result, problem = trustedDir(path, rule)
	if problem != nil {
		return "", problem
	}
	if len(result.missing) > 0 {
		return "", &pathProblem{kind: problemUnreadable, path: result.missing[0], text: result.missing[0] + " cannot be created"}
	}
	return result.resolved, nil
}

// setDirectoryOwner gives a directory the daemon just created its mode and
// owner, by descriptor (the directory is opened without following a link),
// and reads back that the file system kept them.
func setDirectoryOwner(path string, perm fs.FileMode, uid int, gid int) *pathProblem {
	directory, err := openDirectoryNoFollow(path)
	if err != nil {
		return &pathProblem{kind: problemUnreadable, path: path, text: path + " cannot be opened: " + err.Error()}
	}
	defer directory.Close()
	if uid >= 0 && trustOwnersExist() {
		if err = directory.Chown(uid, gid); err != nil {
			return &pathProblem{kind: problemNoOwners, path: path, text: path + " cannot be given to " + userLabel(uint32(uid)) + ": " + err.Error()}
		}
	}
	if err = directory.Chmod(perm); err != nil {
		return &pathProblem{kind: problemUnreadable, path: path, text: path + " cannot get mode " + formatMode(perm) + ": " + err.Error()}
	}
	stat, err := statFile(directory)
	if err != nil {
		return &pathProblem{kind: problemUnreadable, path: path, text: path + " cannot be read: " + err.Error()}
	}
	if stat.known && (uid >= 0 && (stat.uid != uint32(uid) || stat.gid != uint32(gid)) || stat.mode.Perm() != perm.Perm()) {
		return &pathProblem{kind: problemNoOwners, path: path, text: path + ": the file system does not keep owners" + fileSystemName(path)}
	}
	return nil
}

// statFile is trustStat of an open file.
func statFile(file *os.File) (trustStat, error) {
	info, err := file.Stat()
	if err != nil {
		return trustStat{}, err
	}
	return trustStatOf(info), nil
}

// errTrust wraps a problem for callers that return errors.
func errTrust(key string, path string, problem *pathProblem) error {
	return E.New(key, " ", path, ": ", problem.text)
}
