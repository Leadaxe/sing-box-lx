//go:build with_lxd && unix

package lxd

// SPEC 181 with real owners: these tests run as root (the sudo step of
// lx-ci) and are skipped otherwise.

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/lxtaildrop"
)

const (
	testOwnerUID = 4242
	testOwnerGID = 4243
	testOtherUID = 4244
)

func testTaildropOwner() taildropOwner {
	return taildropOwner{active: true, uid: testOwnerUID, gid: testOwnerGID, groupName: strconv.Itoa(testOwnerGID)}
}

func needRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
}

func assertOwner(t *testing.T, path string, uid uint32, gid uint32, perm fs.FileMode) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	stat := info.Sys().(*syscall.Stat_t)
	if stat.Uid != uid || stat.Gid != gid || info.Mode().Perm() != perm {
		t.Fatalf("%s: %d:%d %s, want %d:%d %s", path, stat.Uid, stat.Gid, info.Mode().Perm(), uid, gid, perm)
	}
}

// stickyTemp is prepareDirsTest with <temp> sticky and writable by all, as
// /tmp is.
func stickyTemp(t *testing.T) (string, string) {
	t.Helper()
	stateDir, temp := prepareDirsTest(t)
	if err := os.Chmod(temp, fs.ModeSticky|0o777); err != nil {
		t.Fatal(err)
	}
	return stateDir, temp
}

func TestTaildropRootOwnLayout(t *testing.T) {
	needRoot(t)
	old := syscall.Umask(0)
	defer syscall.Umask(old)
	stateDir, temp := stickyTemp(t)
	options := Options{StateDir: stateDir}
	if err := PrepareDaemonDirs(&options, DaemonConfig{TaildropOwner: "4242:4243"}); err != nil {
		t.Fatal(err)
	}
	if options.taildrop.off != "" || len(options.StartWarnings) != 0 {
		t.Fatalf("%q", options.StartWarnings)
	}
	assertOwner(t, filepath.Join(temp, "sing-box-lxd"), 0, testOwnerGID, 0o750)
	assertOwner(t, options.TaildropDir, 0, testOwnerGID, 0o750)
	// A changed owner regroups the daemon's folders on the next start.
	options = Options{StateDir: stateDir}
	if err := PrepareDaemonDirs(&options, DaemonConfig{TaildropOwner: "4242:4245"}); err != nil {
		t.Fatal(err)
	}
	assertOwner(t, filepath.Join(temp, "sing-box-lxd"), 0, 4245, 0o750)
	assertOwner(t, options.TaildropDir, 0, 4245, 0o750)
}

func TestTaildropRootOwnerUnusable(t *testing.T) {
	needRoot(t)
	stateDir, _ := stickyTemp(t)
	options := Options{StateDir: stateDir}
	if err := PrepareDaemonDirs(&options, DaemonConfig{TaildropOwner: "root"}); err != nil {
		t.Fatal(err)
	}
	if options.taildrop.allOff() != `lxd: tailscale.taildrop_owner "root": received files must not belong to root; Taildrop is off on all nodes` {
		t.Fatalf("%q", options.StartWarnings)
	}
	installTaildropOwner(options.taildrop.owner)
	if lxtaildrop.FileCreated != nil {
		t.Fatal("the hook is set for an unusable owner")
	}
}

func TestTaildropRootClaimForeign(t *testing.T) {
	needRoot(t)
	for _, test := range []struct {
		name  string
		plant func(t *testing.T, path string)
	}{
		{"folder", func(t *testing.T, path string) {
			if err := os.Mkdir(path, 0o777); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(path, "theirs"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chown(path, testOtherUID, testOtherUID); err != nil {
				t.Fatal(err)
			}
		}},
		{"link", func(t *testing.T, path string) {
			if err := os.Symlink("/etc", path); err != nil {
				t.Fatal(err)
			}
			if err := os.Lchown(path, testOtherUID, testOtherUID); err != nil {
				t.Fatal(err)
			}
		}},
		{"file", func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chown(path, testOtherUID, testOtherUID); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			stateDir, temp := stickyTemp(t)
			own := filepath.Join(temp, "sing-box-lxd")
			test.plant(t, own)
			options := Options{StateDir: stateDir}
			if err := PrepareDaemonDirs(&options, DaemonConfig{TaildropOwner: "4242:4243"}); err != nil {
				t.Fatal(err)
			}
			if options.taildrop.off != "" || len(options.StartWarnings) != 1 ||
				!strings.HasPrefix(options.StartWarnings[0], "lxd: "+own+" belonged to uid 4244; moved to "+own+".foreign-") {
				t.Fatalf("%q", options.StartWarnings)
			}
			assertOwner(t, own, 0, testOwnerGID, 0o750)
			matches, _ := filepath.Glob(own + ".foreign-*")
			if len(matches) != 1 {
				t.Fatalf("aside %v", matches)
			}
			info, err := os.Lstat(matches[0])
			if err != nil || info.Sys().(*syscall.Stat_t).Uid != testOtherUID {
				t.Fatalf("the foreign entry was touched: %v", err)
			}
			if test.name == "folder" {
				if _, err = os.Stat(filepath.Join(matches[0], "theirs")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	t.Run("taken again", func(t *testing.T) {
		stateDir, temp := stickyTemp(t)
		own := filepath.Join(temp, "sing-box-lxd")
		plant := func() {
			if err := os.Mkdir(own, 0o777); err != nil {
				t.Fatal(err)
			}
			if err := os.Chown(own, testOtherUID, testOtherUID); err != nil {
				t.Fatal(err)
			}
		}
		plant()
		claimTestHook = plant
		defer func() { claimTestHook = nil }()
		options := Options{StateDir: stateDir}
		if err := PrepareDaemonDirs(&options, DaemonConfig{TaildropOwner: "4242:4243"}); err != nil {
			t.Fatal(err)
		}
		want := "lxd: tailscale.taildrop_dir " + filepath.Join(own, "taildrop") + ": " + own + " belongs to uid 4244 again after it was moved aside; " +
			"Taildrop is off on the nodes without taildrop_directory. Find who creates " + own
		if options.taildrop.off != want {
			t.Fatalf("%q\nwant %q", options.taildrop.off, want)
		}
	})
	t.Run("aside name taken", func(t *testing.T) {
		stateDir, temp := stickyTemp(t)
		own := filepath.Join(temp, "sing-box-lxd")
		if err := os.Mkdir(own, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(own, 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.Chown(own, testOtherUID, testOtherUID); err != nil {
			t.Fatal(err)
		}
		now := time.Now().Unix()
		for second := now; second < now+5; second++ {
			if err := os.Mkdir(own+".foreign-"+strconv.FormatInt(second, 10), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		options := Options{StateDir: stateDir}
		if err := PrepareDaemonDirs(&options, DaemonConfig{TaildropOwner: "4242:4243"}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(options.taildrop.off, own+" belongs to uid 4244 and cannot be moved aside") {
			t.Fatalf("%q", options.taildrop.off)
		}
		assertOwner(t, own, testOtherUID, testOtherUID, 0o777)
	})
	t.Run("root's earlier", func(t *testing.T) {
		stateDir, temp := stickyTemp(t)
		own := filepath.Join(temp, "sing-box-lxd")
		if err := os.Mkdir(own, 0o700); err != nil {
			t.Fatal(err)
		}
		options := Options{StateDir: stateDir}
		if err := PrepareDaemonDirs(&options, DaemonConfig{TaildropOwner: "4242:4243"}); err != nil {
			t.Fatal(err)
		}
		if len(options.StartWarnings) != 0 {
			t.Fatalf("%q", options.StartWarnings)
		}
		assertOwner(t, own, 0, testOwnerGID, 0o750)
	})
}

// §4.2 on real directories.
func TestTaildropRootFolderChecks(t *testing.T) {
	needRoot(t)
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mkdir := func(path string, uid int, gid int, mode fs.FileMode) string {
		t.Helper()
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chown(path, uid, gid); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	owner := testTaildropOwner()
	alice := mkdir(filepath.Join(base, "alice"), testOtherUID, testOtherUID, 0o755)
	group := mkdir(filepath.Join(base, "group"), 0, 0, 0o775)
	sticky := mkdir(filepath.Join(base, "sticky"), 0, 0, fs.ModeSticky|0o777)
	rootBelow := mkdir(filepath.Join(sticky, "root"), 0, 0, 0o755)
	userBelow := mkdir(filepath.Join(sticky, "user"), testOtherUID, testOtherUID, 0o755)
	etcLike := mkdir(filepath.Join(base, "etc"), 0, 0, 0o755)
	rootLike := mkdir(filepath.Join(base, "rootlike"), 0, 0, 0o700)
	good := mkdir(filepath.Join(base, "good"), 0, testOwnerGID, 0o750)
	userLink := filepath.Join(sticky, "link")
	if err = os.Symlink(etcLike, userLink); err != nil {
		t.Fatal(err)
	}
	if err = os.Lchown(userLink, testOtherUID, testOtherUID); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path string
		want string
	}{
		{filepath.Join(alice, "inbox"), alice + " belongs to uid 4244, mode 0755"},
		{filepath.Join(group, "inbox"), group + " is root's, mode 0775, writable by its group"},
		{filepath.Join(rootBelow, "inbox"), ""},
		{filepath.Join(userBelow, "inbox"), userBelow + " belongs to uid 4244"},
		{filepath.Join(userLink, "inbox"), userLink + " is a symbolic link owned by uid 4244"},
		{etcLike, "group root, mode 0755"},
		{rootLike, "group root, mode 0700"},
		{good, ""},
	} {
		problem := checkTaildropFolder(test.path, owner)
		if test.want == "" {
			if problem != nil {
				t.Fatalf("%s: %v", test.path, problem.text)
			}
			continue
		}
		if problem == nil || !strings.Contains(problem.text, test.want) {
			t.Fatalf("%s: %v, want %q", test.path, problem, test.want)
		}
	}
	// The node's WARN for an /etc-like folder.
	warning := taildropNodeWarning("ts", etcLike, checkTaildropFolder(etcLike, owner), owner)
	want := `lxd: tailscale "ts": taildrop_directory ` + etcLike + ": group root, mode 0755; an existing Taildrop folder must have the group of taildrop_owner (4243) " +
		"and no write for group and others. Taildrop is off on this node (no receiving, no sending). Run chgrp 4243 " + etcLike + " and chmod 0750 " + etcLike +
		" only if the folder is made for Taildrop; otherwise set another taildrop_directory"
	if warning != want {
		t.Fatalf("%q\nwant %q", warning, want)
	}
	// A missing folder is made in the daemon's shape.
	resolved, problem := prepareTaildropFolder(filepath.Join(rootBelow, "inbox"), owner)
	if problem != nil {
		t.Fatal(problem.text)
	}
	assertOwner(t, resolved, 0, testOwnerGID, 0o750)
}

// The daemon's folders after an apply and the start pass: root:<group>
// 0750, received files the owner's 0600; links, FIFOs and an explicit
// folder untouched (SPEC 181 §3, §5.2).
func TestTaildropRootStartPass(t *testing.T) {
	needRoot(t)
	g := newGCTest(t)
	owner := testTaildropOwner()
	g.control.taildrop = taildropRoot{path: g.drop, owner: owner}
	explicit := filepath.Join(filepath.Dir(g.drop), "explicit")
	g.apply(tsNode("a"), map[string]any{"type": "tailscale", "tag": "b", "taildrop_directory": explicit})
	inbox := filepath.Join(g.drop, tailscaleNodeName("a"))
	assertOwner(t, inbox, 0, testOwnerGID, 0o750)
	assertOwner(t, explicit, 0, testOwnerGID, 0o750)
	oldDefault := filepath.Join(g.root, tailscaleNodeName("a"), "taildrop")
	if err := os.MkdirAll(oldDefault, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(inbox, "received"), filepath.Join(oldDefault, "old"), filepath.Join(explicit, "operator")} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(inbox, "link")
	if err := os.Symlink("/etc/passwd", link); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(inbox, "fifo")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Fatal(err)
	}
	g.control.taildropStartPass()
	assertOwner(t, filepath.Join(inbox, "received"), testOwnerUID, testOwnerGID, 0o600)
	assertOwner(t, filepath.Join(oldDefault, "old"), testOwnerUID, testOwnerGID, 0o600)
	assertOwner(t, oldDefault, 0, testOwnerGID, 0o750)
	assertOwner(t, filepath.Join(explicit, "operator"), 0, 0, 0o644)
	assertOwner(t, link, 0, 0, 0o777)
	assertOwner(t, fifo, 0, 0, 0o644)
	if info, err := os.Stat("/etc/passwd"); err != nil || info.Sys().(*syscall.Stat_t).Uid != 0 {
		t.Fatal("followed the link")
	}
	// A changed owner: the folders and files move to it.
	g.control.taildrop.owner = taildropOwner{active: true, uid: testOtherUID, gid: testOtherUID, groupName: "x"}
	g.control.taildropStartPass()
	assertOwner(t, filepath.Join(inbox, "received"), testOtherUID, testOtherUID, 0o600)
	assertOwner(t, inbox, 0, testOtherUID, 0o750)
	// Taildrop off on taildrop_dir: its folders are not entered.
	g.control.taildrop.owner = owner
	g.control.taildrop.off = "off"
	g.control.taildropStartPass()
	assertOwner(t, filepath.Join(inbox, "received"), testOtherUID, testOtherUID, 0o600)
}

// The owner reads a received file, but cannot create, rename or delete an
// entry of the folder.
func TestTaildropRootOwnerReadsOnly(t *testing.T) {
	needRoot(t)
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for path := base; path != "/"; path = filepath.Dir(path) {
		info, statErr := os.Stat(path)
		if statErr != nil {
			t.Fatal(statErr)
		}
		if info.Mode().Perm()&0o001 == 0 {
			if err = os.Chmod(path, info.Mode().Perm()|0o011); err != nil {
				t.Fatal(err)
			}
		}
	}
	owner := testTaildropOwner()
	folder, problem := prepareTaildropFolder(filepath.Join(base, "inbox"), owner)
	if problem != nil {
		t.Fatal(problem.text)
	}
	file, err := os.Create(filepath.Join(folder, "received"))
	if err != nil {
		t.Fatal(err)
	}
	installTaildropOwner(owner)
	defer installTaildropOwner(taildropOwner{})
	if err = lxtaildrop.FileCreated(file); err != nil {
		t.Fatal(err)
	}
	file.Close()
	assertOwner(t, filepath.Join(folder, "received"), testOwnerUID, testOwnerGID, 0o600)
	asOwner := func(script string) error {
		command := exec.Command("/bin/sh", "-c", script)
		command.Dir = "/"
		command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: testOwnerUID, Gid: testOwnerGID}}
		return command.Run()
	}
	if err = asOwner("cat " + filepath.Join(folder, "received") + " >/dev/null && ls " + folder + " >/dev/null"); err != nil {
		t.Fatalf("the owner cannot read: %v", err)
	}
	for _, script := range []string{
		"touch " + filepath.Join(folder, "new"),
		"mv " + filepath.Join(folder, "received") + " " + filepath.Join(folder, "renamed"),
		"rm -f " + filepath.Join(folder, "received"),
		"ln -s /etc " + filepath.Join(folder, "link"),
	} {
		if asOwner(script) == nil {
			t.Fatalf("the owner could: %s", script)
		}
	}
	// The hooks' gate rejects a received file.
	if err = checkRootOwnedChain(filepath.Join(folder, "received"), lstatOwner); err == nil {
		t.Fatal("the hooks' gate accepts a received file")
	}
}
