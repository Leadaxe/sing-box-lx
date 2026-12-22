//go:build with_lxd && unix

package lxd

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// Every directory the daemon creates is 0700, every file it writes 0600,
// whatever the umask (SPEC 180 §7.4).
func TestDaemonDirsPermissions(t *testing.T) {
	old := syscall.Umask(0)
	t.Cleanup(func() { syscall.Umask(old) })
	stateDir, temp := prepareDirsTest(t)
	options := Options{StateDir: stateDir}
	if err := PrepareDaemonDirs(&options, DaemonConfig{CoreDir: "a/b/core"}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{stateDir, filepath.Join(stateDir, "a"), filepath.Join(stateDir, "a", "b"), options.CoreDir,
		options.ResourcesDir, options.TailscaleDir} {
		assertMode(t, path, 0o700)
	}
	// The Taildrop folders: the owner's group lists them under a root
	// daemon (SPEC 181 §3).
	taildropMode := fs.FileMode(0o700)
	if os.Geteuid() == 0 {
		taildropMode = 0o750
	}
	for _, path := range []string{filepath.Join(temp, "sing-box-lxd"), options.TaildropDir} {
		assertMode(t, path, taildropMode)
	}
	writeDaemonJSON(t, stateDir, `{"secret": "x"}`)
	config := loadDaemonJSON(t, stateDir)
	if err := WriteConvertedDaemonConfig(stateDir, config); err != nil {
		t.Fatal(err)
	}
	assertMode(t, filepath.Join(stateDir, daemonConfigFile), 0o600)
	assertMode(t, filepath.Join(stateDir, daemonConfigBackupFile), 0o600)
	// Rotated copies of the logs.
	logPath := filepath.Join(stateDir, "lxd.log")
	if err := os.WriteFile(logPath, []byte("line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyAndTruncate(logPath, 1); err != nil {
		t.Fatal(err)
	}
	assertMode(t, logPath+".1", 0o600)
	daemonLog := filepath.Join(stateDir, "daemon.log")
	if err := os.WriteFile(daemonLog, []byte("line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rotator := &logRotator{path: daemonLog, maxBackups: 1}
	rotator.shiftBackups()
	assertMode(t, daemonLog+".1", 0o600)
}

// The nodes' directories are created 0700 before the core starts.
func TestTailscaleNodeDirsPermissions(t *testing.T) {
	// The test's folders are made first: 0777 under umask 0 would not be
	// trusted (SPEC 183 §2.1).
	g := newGCTest(t)
	old := syscall.Umask(0)
	t.Cleanup(func() { syscall.Umask(old) })
	g.apply(tsNode("a"))
	for _, path := range []string{filepath.Join(g.root, tailscaleNodeName("a")), filepath.Join(g.drop, tailscaleNodeName("a"))} {
		assertMode(t, path, 0o700)
	}
}

// A FIFO named by log.output is not touched.
func TestCoreLogLeavesFIFO(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fifo.log")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	rotator := newCoreLogRotator("", 1, 0, 0)
	rotator.follow(path)
	rotator.checkOnce()
	if fileExists(path+".1") || rotator.path != "" {
		t.Fatal("a FIFO followed")
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("%v %v", info, err)
	}
}

// An explicit state_directory outside the daemon's folders: root neither
// creates it nor changes its mode, and a missing one fails the node with its
// reason (SPEC 183 §4.3). A daemon of a user creates it as before.
func TestTailscaleForeignStateDir(t *testing.T) {
	root := rootDaemon
	t.Cleanup(func() { rootDaemon = root })
	g := newGCTest(t)
	parent := filepath.Join(t.TempDir(), "home")
	missing := filepath.Join(parent, "a", "ts")
	existing := filepath.Join(t.TempDir(), "ts")
	if err := os.Mkdir(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	node := func(path string) map[string]any {
		return map[string]any{"type": "tailscale", "tag": "a", "state_directory": path}
	}
	rootDaemon = func() bool { return true }
	g.apply(node(missing))
	if fileExists(parent) {
		t.Fatal("root created a folder outside its own")
	}
	if err := g.control.foreignStateDirMissing(missing); err == nil || !strings.Contains(err.Error(), missing+" does not exist") {
		t.Fatal(err)
	}
	g.apply(node(existing))
	assertMode(t, existing, 0o755)
	if err := g.control.foreignStateDirMissing(existing); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(g.root, "group", "ts")
	g.apply(node(own))
	assertMode(t, own, 0o700)
	if err := g.control.foreignStateDirMissing(filepath.Join(g.root, "none")); err != nil {
		t.Fatal("the daemon's own folder:", err)
	}
	rootDaemon = func() bool { return false }
	g.apply(node(missing))
	assertMode(t, missing, 0o700)
}
