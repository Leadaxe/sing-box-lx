//go:build with_lxd && unix

package lxd

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// A directory of another user under <temp>: chown needs root.
func TestDaemonDirsTaildropForeignOwner(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root to chown")
	}
	stateDir, temp := prepareDirsTest(t)
	planted := filepath.Join(temp, "sing-box-lxd")
	if err := os.Mkdir(planted, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(planted, 65534, 65534); err != nil {
		t.Fatal(err)
	}
	options := Options{StateDir: stateDir}
	if err := PrepareDaemonDirs(&options, DaemonConfig{}); err != nil {
		t.Fatal(err)
	}
	want := planted + " belongs to uid 65534, the daemon runs as uid 0"
	if options.TaildropDir != filepath.Join(stateDir, "taildrop") || len(options.StartWarnings) != 1 || !strings.Contains(options.StartWarnings[0], want) {
		t.Fatalf("%+v", options)
	}
}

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
		options.ResourcesDir, options.TailscaleDir, filepath.Join(temp, "sing-box-lxd"), options.TaildropDir} {
		assertMode(t, path, 0o700)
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
	old := syscall.Umask(0)
	t.Cleanup(func() { syscall.Umask(old) })
	g := newGCTest(t)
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
