//go:build with_lxd && unix

package lxd

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// fakeEntry is one component of a table file system.
type fakeEntry struct {
	uid    uint32
	mode   fs.FileMode
	target string
	nlink  uint64
}

func fakeTrustFS(entries map[string]fakeEntry) trustFS {
	return trustFS{
		lstat: func(path string) (trustStat, error) {
			entry, found := entries[path]
			if !found {
				return trustStat{}, &os.PathError{Op: "lstat", Path: path, Err: fs.ErrNotExist}
			}
			nlink := entry.nlink
			if nlink == 0 {
				nlink = 1
			}
			return trustStat{mode: entry.mode, known: true, uid: entry.uid, nlink: nlink}, nil
		},
		readlink: func(path string) (string, error) {
			return entries[path].target, nil
		},
	}
}

func dir(uid uint32, perm fs.FileMode) fakeEntry {
	return fakeEntry{uid: uid, mode: fs.ModeDir | perm}
}

func link(uid uint32, target string) fakeEntry {
	return fakeEntry{uid: uid, mode: fs.ModeSymlink | 0o777, target: target}
}

func TestTrustWalk(t *testing.T) {
	base := map[string]fakeEntry{
		"/":                  dir(0, 0o755),
		"/srv":               dir(0, 0o755),
		"/srv/ok":            dir(0, 0o750),
		"/srv/alice":         dir(1000, 0o755),
		"/srv/alice/inbox":   dir(0, 0o750),
		"/srv/group":         dir(0, 0o775),
		"/srv/others":        dir(0, 0o757),
		"/srv/file":          {uid: 0, mode: 0o644},
		"/tmp":               dir(0, fs.ModeSticky|0o777),
		"/tmp/root":          dir(0, 0o700),
		"/tmp/alice":         dir(1000, 0o700),
		"/tmp/x":             link(1000, "/etc"),
		"/var":               link(0, "private/var"),
		"/private":           dir(0, 0o755),
		"/private/var":       dir(0, 0o755),
		"/private/var/state": dir(0, 0o700),
		"/srv/rootlink":      link(0, "/tmp/x"),
		"/etc":               dir(0, 0o755),
		"/home":              dir(0, 0o755),
		"/home/daemon":       dir(501, 0o750),
		"/home/daemon/state": dir(501, 0o700),
		"/home/daemon/grp":   dir(501, 0o770),
	}
	// A chain of 41 root's links.
	for index := 0; index < 41; index++ {
		base["/srv/l"+strconv.Itoa(index)] = link(0, "/srv/l"+strconv.Itoa(index+1))
	}
	base["/srv/l41"] = dir(0, 0o755)
	for index := 0; index < 40; index++ {
		base["/srv/m"+strconv.Itoa(index)] = link(0, "/srv/m"+strconv.Itoa(index+1))
	}
	base["/srv/m40"] = dir(0, 0o755)
	tableFS := fakeTrustFS(base)
	root := rootTrustRule()
	daemonUser := trustRule{owners: []uint32{0, 501}, ownerName: "daemon"}
	tests := []struct {
		name     string
		path     string
		rule     trustRule
		resolved string
		missing  int
		problem  string
	}{
		{"root's folder", "/srv/ok", root, "/srv/ok", 0, ""},
		{"missing tail", "/srv/ok/a/b", root, "/srv/ok/a/b", 2, ""},
		{"another user on the way", "/srv/alice/inbox", root, "", 0, "/srv/alice belongs to uid 1000"},
		{"group-writable", "/srv/group", root, "", 0, "/srv/group is root's, mode 0775, writable by its group"},
		{"others-writable", "/srv/others", root, "", 0, "/srv/others is root's, mode 0757, writable by others"},
		{"file in place", "/srv/file", root, "", 0, "/srv/file is not a directory"},
		{"file on the way", "/srv/file/x", root, "", 0, "/srv/file is not a directory"},
		{"sticky above, root's below", "/tmp/root", root, "/tmp/root", 0, ""},
		{"sticky above, missing below", "/tmp/new", root, "/tmp/new", 1, ""},
		{"sticky as the folder", "/tmp", root, "", 0, "/tmp is root's, mode 1777, writable by others"},
		{"sticky above, another user's below", "/tmp/alice", root, "", 0, "/tmp/alice belongs to uid 1000"},
		{"root's link followed", "/var/state", root, "/private/var/state", 0, ""},
		{"another user's link", "/tmp/x/passwd", root, "", 0, "/tmp/x is a symbolic link owned by uid 1000"},
		{"another user's link inside a root's link", "/srv/rootlink", root, "", 0, "/tmp/x is a symbolic link owned by uid 1000"},
		{"40 links", "/srv/m0", root, "/srv/m40", 0, ""},
		{"41 links", "/srv/l0", root, "", 0, "more than 40 symbolic links"},
		{"daemon user's folder", "/home/daemon/state", daemonUser, "/home/daemon/state", 0, ""},
		{"daemon user's folder, root only", "/home/daemon/state", root, "", 0, "/home/daemon belongs to uid 501"},
		{"daemon user's group-writable", "/home/daemon/grp", daemonUser, "", 0, "writable by its group"},
		{"file in a sticky folder", "/tmp/core.log", trustRule{owners: []uint32{0}, ownerName: "root", file: true}, "/tmp/core.log", 1, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, problem := tableFS.walk(test.path, test.rule)
			if test.problem != "" {
				if problem == nil || !strings.Contains(problem.text, test.problem) {
					t.Fatalf("problem %v, want %q", problem, test.problem)
				}
				return
			}
			if problem != nil {
				t.Fatalf("problem %v", problem)
			}
			if result.resolved != test.resolved || len(result.missing) != test.missing {
				t.Fatalf("resolved %q missing %v", result.resolved, result.missing)
			}
		})
	}
}

func TestTrustProblemAdvice(t *testing.T) {
	tableFS := fakeTrustFS(map[string]fakeEntry{
		"/":      dir(0, 0o755),
		"/srv":   dir(1000, 0o755),
		"/grp":   dir(0, 0o775),
		"/tmp":   dir(0, fs.ModeSticky|0o777),
		"/tmp/x": link(1000, "/etc"),
	})
	for path, want := range map[string]string{
		"/srv/x":   "Give /srv to root (chown root /srv) or set another core.dir",
		"/grp/x":   "Remove the write bit (chmod go-w /grp) or set another core.dir",
		"/tmp/x/y": "Replace the link /tmp/x with a folder of root or set another core.dir",
	} {
		_, problem := tableFS.walk(path, rootTrustRule())
		if problem == nil {
			t.Fatalf("%s: no problem", path)
		}
		if advice := problem.advice("set another core.dir"); advice != want {
			t.Fatalf("%s: %q", path, advice)
		}
	}
}

func TestMakeTrustedDirCreatesTail(t *testing.T) {
	base := t.TempDir()
	// The test's own temporary folders belong to the test's user.
	rule := trustRule{owners: []uint32{0, uint32(os.Geteuid())}, ownerName: "root"}
	resolvedBase, problem := trustedDir(base, rule)
	if problem != nil {
		t.Skipf("the temporary folder is not trusted here: %v", problem)
	}
	path := filepath.Join(base, "a", "b")
	resolved, problem := makeTrustedDir(path, rule, 0o750, -1, -1)
	if problem != nil {
		t.Fatal(problem)
	}
	if resolved != filepath.Join(resolvedBase.resolved, "a", "b") {
		t.Fatalf("resolved %q", resolved)
	}
	for _, component := range []string{filepath.Join(base, "a"), path} {
		info, err := os.Lstat(component)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o750 {
			t.Fatalf("%s: mode %v", component, info.Mode().Perm())
		}
	}
	// Existing: nothing changes.
	if _, problem = makeTrustedDir(path, rule, 0o750, -1, -1); problem != nil {
		t.Fatal(problem)
	}
}

func TestMakeTrustedDirCreatesNothingBelowAFailure(t *testing.T) {
	base := t.TempDir()
	if err := os.Chmod(base, 0o777); err != nil {
		t.Fatal(err)
	}
	rule := trustRule{owners: []uint32{0, uint32(os.Geteuid())}, ownerName: "root"}
	if _, problem := makeTrustedDir(filepath.Join(base, "a"), rule, 0o700, -1, -1); problem == nil {
		t.Fatal("a world-writable folder passed")
	}
	if _, err := os.Lstat(filepath.Join(base, "a")); !os.IsNotExist(err) {
		t.Fatalf("created below a failure: %v", err)
	}
}
