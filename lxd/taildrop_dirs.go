//go:build with_lxd

package lxd

// Where Taildrop may lie (SPEC 181 §4). Under a root daemon on unix every
// Taildrop folder is root's, group the group of taildrop_owner, mode 0750,
// and every directory from / down to it is root's and writable only by root
// (§4.2). A folder that cannot be used is not replaced by another one:
// Taildrop is off on its nodes (disable_taildrop in the core's copy of the
// config) and the daemon starts anyway.

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

// taildropRoot is tailscale.taildrop_dir after the start checks.
type taildropRoot struct {
	// path is the folder, links resolved (§4.4).
	path string
	// off is the WARN of the start when the folder cannot be used: Taildrop
	// is off on the nodes without their own taildrop_directory.
	off string
	// ownLayout: the default <temp>/sing-box-lxd/taildrop, the daemon's own
	// folder, which it shapes on every start (§3, §5.2).
	ownLayout bool
	owner     taildropOwner
	// warnings are the start's warnings, off included.
	warnings []string
}

// allOff is the reason Taildrop is off on every node, "" when it is not.
func (r taildropRoot) allOff() string {
	return r.owner.off
}

// rootShaped: the folders are root's with the owner's group (§3, §4.2).
func (r taildropRoot) rootShaped() bool {
	return r.owner.active
}

// taildropDirKey names the key in the texts.
const taildropDirKey = "tailscale.taildrop_dir"

// taildropOffTail ends a start WARN about taildrop_dir.
const taildropOffTail = "Taildrop is off on the nodes without taildrop_directory"

// taildropAllOffTail: an unusable taildrop_owner turns Taildrop off on
// every node (§2).
const taildropAllOffTail = "Taildrop is off on all nodes"

// prepareTaildropRoot checks and creates tailscale.taildrop_dir. directories
// are core.dir, resources.dir and tailscale.dir, absolute.
func prepareTaildropRoot(stateDir string, directories []daemonDirectory, path string, ownLayout bool, owner taildropOwner) taildropRoot {
	root := taildropRoot{path: path, ownLayout: ownLayout, owner: owner}
	turnOff := func(text string) taildropRoot {
		root.off = text
		root.warnings = append(root.warnings, text)
		return root
	}
	if text := taildropDirOverlap(stateDir, directories, path); text != "" {
		return turnOff(text)
	}
	if !owner.active && runtime.GOOS != "windows" {
		// A daemon of another user: the folder and the chain above by the
		// rule of SPEC 183 §2.1 (SPEC 181 §6), made by the same walk.
		if _, problem := makeTrustedDir(path, daemonTrustRule(), 0o700, -1, -1); problem != nil {
			return turnOff("lxd: " + taildropDirKey + " " + path + ": " + problem.text + "; " + taildropOffTail + ". " + problem.advice("set another "+taildropDirKey))
		}
		return root
	}
	if !owner.active {
		// Windows: the check of SPEC 180 §3.2 step 5.
		if problem := prepareTaildropDir(path); problem != "" {
			return turnOff("lxd: " + taildropDirKey + " " + path + ": " + problem + "; " + taildropOffTail + ". Remove " + problemPath(problem) + " or set another " + taildropDirKey)
		}
		return root
	}
	if ownLayout {
		resolved, warnings, problem := prepareOwnTaildropRoot(path, owner)
		root.warnings = append(root.warnings, warnings...)
		if problem != nil {
			return turnOff(taildropDirWarning(path, problem, owner))
		}
		root.path = resolved
		return root
	}
	resolved, problem := prepareTaildropFolder(path, owner)
	if problem != nil {
		return turnOff(taildropDirWarning(path, problem, owner))
	}
	root.path = resolved
	return root
}

// taildropDirOverlap is the WARN when taildrop_dir is or contains one of the
// daemon's directories or lies inside one of them (§4.1), "" when it does
// not. The paths are compared with links resolved.
func taildropDirOverlap(stateDir string, directories []daemonDirectory, path string) string {
	resolved := resolveLinks(path)
	hooks := daemonDirectory{"<state_dir>/hooks", filepath.Join(stateDir, "hooks")}
	contain := []daemonDirectory{{"the state directory", stateDir}}
	contain = append(contain, directories...)
	contain = append(contain, hooks)
	if executable, err := os.Executable(); err == nil {
		contain = append(contain, daemonDirectory{"the directory of sing-box", filepath.Dir(executable)})
	}
	inside := []daemonDirectory{hooks}
	for _, directory := range directories {
		inside = append(inside, directory)
	}
	for _, other := range contain {
		if pathWithin(resolveLinks(other.path), resolved) {
			return "lxd: " + taildropDirKey + " " + path + " must not contain " + other.key + " " + other.path +
				": received files would land among the daemon's own; " + taildropOffTail
		}
	}
	for _, other := range inside {
		if pathWithin(resolved, resolveLinks(other.path)) {
			return "lxd: " + taildropDirKey + " " + path + " must not lie inside " + other.key + " " + other.path +
				": received files would land among the daemon's own; " + taildropOffTail
		}
	}
	return ""
}

// resolveLinks resolves every link of path, whoever owns it; a path the walk
// cannot read stays as given. For comparisons only, never for access.
func resolveLinks(path string) string {
	if path == "" {
		return ""
	}
	result, problem := osTrustFS.walk(filepath.Clean(path), trustRule{anyOwner: true, file: true})
	if problem != nil || result.resolved == "" {
		return filepath.Clean(path)
	}
	return result.resolved
}

// taildropDirWarning is the start WARN for a taildrop_dir that failed §4.2.
func taildropDirWarning(path string, problem *taildropFolderProblem, owner taildropOwner) string {
	text := "lxd: " + taildropDirKey + " " + path + ": "
	switch {
	case problem.shape:
		return text + problem.text + "; an existing Taildrop folder must have the group of taildrop_owner (" + owner.groupName +
			") and no write for group and others. " + taildropOffTail + ". Run chgrp " + owner.groupName + " " + problem.path +
			" and chmod 0750 " + problem.path + " only if the folder is made for Taildrop; otherwise set another " + taildropDirKey
	case problem.kind == problemTaken:
		return text + problem.text + "; " + taildropOffTail + ". Find who creates " + problem.path
	case problem.kind == problemNoOwners:
		return text + problem.text + "; received files cannot belong to " + userName(owner.uid) + ". " + taildropOffTail +
			". Use a file system with owners, or set another " + taildropDirKey
	case problem.kind == problemUnreadable:
		return text + problem.text + "; " + taildropOffTail + ". Set another " + taildropDirKey
	default:
		return text + problem.text + "; every directory down to the Taildrop folder must be root's and writable only by root. " +
			taildropOffTail + ". " + problem.advice("set another "+taildropDirKey)
	}
}

// taildropNodeWarning is the WARN of a node whose explicit folder failed.
func taildropNodeWarning(tag string, path string, problem *taildropFolderProblem, owner taildropOwner) string {
	text := "lxd: tailscale " + strconv.Quote(tag) + ": taildrop_directory " + path + ": "
	const off = "Taildrop is off on this node (no receiving, no sending)"
	switch {
	case problem.shape:
		return text + problem.text + "; an existing Taildrop folder must have the group of taildrop_owner (" + owner.groupName +
			") and no write for group and others. " + off + ". Run chgrp " + owner.groupName + " " + problem.path +
			" and chmod 0750 " + problem.path + " only if the folder is made for Taildrop; otherwise set another taildrop_directory"
	case problem.kind == problemNoOwners:
		return text + problem.text + "; received files cannot belong to " + userName(owner.uid) + ". " + off +
			". Use a file system with owners, or set another taildrop_directory"
	case problem.kind == problemUnreadable:
		return text + problem.text + "; " + off + ". Set another taildrop_directory"
	default:
		return text + problem.text + "; every directory down to the Taildrop folder must be root's and writable only by root. " +
			off + ". " + problem.advice("set another taildrop_directory")
	}
}

// taildropFolderProblem is why a Taildrop folder cannot be used.
type taildropFolderProblem struct {
	*pathProblem
	// shape: an existing folder of root with the wrong group or mode.
	shape bool
}

// checkTaildropFolder checks a Taildrop folder by §4.2 without creating
// anything: the chain is root's, an existing folder has the daemon's shape.
// A missing folder passes; the daemon creates it before the core starts.
func checkTaildropFolder(path string, owner taildropOwner) *taildropFolderProblem {
	result, problem := trustedDir(path, rootTrustRule())
	if problem != nil {
		return &taildropFolderProblem{pathProblem: problem}
	}
	if len(result.missing) > 0 {
		return nil
	}
	return taildropShapeProblem(result.resolved, result.final, owner)
}

// taildropShapeProblem: an existing folder must be root's with the group of
// taildrop_owner and no write for group and others.
func taildropShapeProblem(path string, info trustStat, owner taildropOwner) *taildropFolderProblem {
	if !info.known || info.uid == 0 && info.gid == owner.gid && info.mode.Perm()&0o022 == 0 {
		return nil
	}
	return &taildropFolderProblem{
		pathProblem: &pathProblem{kind: problemOwner, path: path, owner: "root", text: "group " + groupLabel(info.gid) + ", mode " + formatMode(info.mode)},
		shape:       true,
	}
}

// groupLabel is the group's name, the number without one.
func groupLabel(gid uint32) string {
	for _, id := range idSpellings(gid) {
		if found, err := lookupGroupID(id); err == nil && found != "" {
			return found
		}
	}
	return strconv.FormatUint(uint64(gid), 10)
}

// prepareTaildropFolder checks a Taildrop folder by §4.2 and creates it,
// with its missing parents, root's with the owner's group and 0750.
func prepareTaildropFolder(path string, owner taildropOwner) (string, *taildropFolderProblem) {
	result, problem := trustedDir(path, rootTrustRule())
	if problem != nil {
		return "", &taildropFolderProblem{pathProblem: problem}
	}
	if len(result.missing) == 0 {
		if shape := taildropShapeProblem(result.resolved, result.final, owner); shape != nil {
			return "", shape
		}
		return result.resolved, nil
	}
	resolved, problem := makeTrustedDir(path, rootTrustRule(), 0o750, 0, int(owner.gid))
	if problem != nil {
		return "", &taildropFolderProblem{pathProblem: problem}
	}
	return resolved, nil
}

// prepareOwnTaildropRoot makes the daemon's own <temp>/sing-box-lxd/taildrop:
// <temp>/sing-box-lxd is claimed in its sticky parent (§4.2 "taken before
// the daemon"), both folders get root, the owner's group and 0750.
func prepareOwnTaildropRoot(path string, owner taildropOwner) (string, []string, *taildropFolderProblem) {
	parent := filepath.Join(resolveLinks(filepath.Dir(filepath.Dir(path))), filepath.Base(filepath.Dir(path)))
	path = filepath.Join(parent, filepath.Base(path))
	// The parent walked as an entry of its sticky folder: a problem on the
	// parent itself (another user's folder, link or file) may be claimed,
	// a problem above it may not.
	result, problem := trustedDir(parent, trustRule{owners: []uint32{0}, ownerName: "root", file: true})
	var warnings []string
	if problem != nil && problem.path != parent {
		return "", nil, &taildropFolderProblem{pathProblem: problem}
	}
	if problem != nil || len(result.missing) > 0 || !result.final.mode.IsDir() {
		var warning string
		warning, problem = claimOwnDirectory(parent, owner.gid)
		if warning != "" {
			warnings = append(warnings, warning)
		}
		if problem != nil {
			return "", warnings, &taildropFolderProblem{pathProblem: problem}
		}
	} else if problem = setDirectoryOwner(parent, 0o750, 0, int(owner.gid)); problem != nil {
		return "", warnings, &taildropFolderProblem{pathProblem: problem}
	}
	resolved, problem := makeTrustedDir(path, rootTrustRule(), 0o750, 0, int(owner.gid))
	if problem != nil {
		return "", warnings, &taildropFolderProblem{pathProblem: problem}
	}
	if problem = setDirectoryOwner(resolved, 0o750, 0, int(owner.gid)); problem != nil {
		return "", warnings, &taildropFolderProblem{pathProblem: problem}
	}
	return resolved, warnings, nil
}

// claimTestHook runs between moving a foreign entry aside and creating the
// folder anew; tests take the name in between.
var claimTestHook func()

// claimOwnDirectory creates path, root's with gid and 0750, in a sticky
// parent. An entry of another user in its place (a folder, a link, a file)
// is moved aside once to <name>.foreign-<unix time>, never deleted and never
// entered; taken again — a problem.
func claimOwnDirectory(path string, gid uint32) (string, *pathProblem) {
	var warning string
	for attempt := 0; ; attempt++ {
		err := os.Mkdir(path, 0o700)
		if err == nil {
			return warning, setDirectoryOwner(path, 0o750, 0, int(gid))
		}
		if !os.IsExist(err) {
			return warning, &pathProblem{kind: problemUnreadable, path: path, text: path + " cannot be created: " + err.Error()}
		}
		if directory, openErr := openDirectoryNoFollow(path); openErr == nil {
			stat, statErr := statFile(directory)
			directory.Close()
			if statErr == nil && stat.known && stat.uid == 0 {
				return warning, setDirectoryOwner(path, 0o750, 0, int(gid))
			}
		}
		info, statErr := trustLstat(path)
		if statErr != nil {
			if os.IsNotExist(statErr) && attempt == 0 {
				continue
			}
			return warning, &pathProblem{kind: problemUnreadable, path: path, text: path + " cannot be read: " + statErr.Error()}
		}
		taker := "another user"
		if info.known {
			taker = userLabel(info.uid)
		}
		if attempt > 0 {
			return warning, &pathProblem{kind: problemTaken, path: path, text: path + " belongs to " + taker + " again after it was moved aside"}
		}
		aside := path + ".foreign-" + strconv.FormatInt(time.Now().Unix(), 10)
		if err = renameNoReplace(path, aside); err != nil {
			return warning, &pathProblem{kind: problemTaken, path: path, text: path + " belongs to " + taker + " and cannot be moved aside: " + err.Error()}
		}
		warning = "lxd: " + path + " belonged to " + taker + "; moved to " + aside + " and created anew"
		if claimTestHook != nil {
			claimTestHook()
		}
	}
}
