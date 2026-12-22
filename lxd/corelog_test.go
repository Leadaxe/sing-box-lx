//go:build with_lxd

package lxd

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// SPEC 180 §5: the core's own log file within core.log's limits.

// coreLogOutput is the file log.output names, as findCoreLog reads it.
func coreLogOutput(content string, workDir string) string {
	blanked, err := blankJSONComments([]byte(content))
	if err != nil {
		return ""
	}
	logText, exists, err := findCoreLog(blanked)
	if err != nil || !exists {
		return ""
	}
	return logText.file(workDir)
}

func TestCoreLogOutput(t *testing.T) {
	work := t.TempDir()
	for content, want := range map[string]string{
		`{"log": {"output": "box.log"}}`: filepath.Join(work, "box.log"),
		`{"log": {"output": "` + filepath.ToSlash(filepath.Join(work, "abs.log")) + `"}}`: filepath.Join(work, "abs.log"),
		`{"log": {"output": "stderr"}}`:                    "",
		`{"log": {"disabled": true, "output": "box.log"}}`: "",
		`{"log": {"level": "info"}}`:                       "",
		`{}`:                                               "",
		"{\n // comment\n \"log\": {\"output\": \"c.log\",},}": filepath.Join(work, "c.log"),
		`{"log": `: "",
	} {
		if got := coreLogOutput(content, work); got != filepath.Clean(want) && !(want == "" && got == "") {
			t.Errorf("%s: %q, want %q", content, got, want)
		}
	}
}

func TestCoreLogRotatesBySize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "box.log")
	// The core's handle: O_APPEND, as log/observable.go opens it.
	core, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	big := strings.Repeat("x", 1<<20)
	for range 3 {
		if _, err = core.WriteString(big); err != nil {
			t.Fatal(err)
		}
	}
	rotator := newCoreLogRotator("", 0, 0, 0)
	rotator.follow(path)
	rotator.checkOnce()
	backup, err := os.Stat(path + ".1")
	if err != nil || backup.Size() != 3<<20 {
		t.Fatalf("backup %v %v", backup, err)
	}
	if runtime.GOOS != "windows" && backup.Mode().Perm() != 0o600 {
		t.Fatalf("backup mode %s", backup.Mode().Perm())
	}
	if _, err = core.WriteString("after\n"); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "after\n" {
		t.Fatalf("the core does not write at the new end: %d bytes %v", len(content), err)
	}
	// Under the bound: nothing happens.
	rotator.checkOnce()
	if content, _ = os.ReadFile(path); string(content) != "after\n" {
		t.Fatal("rotated under the bound")
	}
}

func TestCoreLogRotatesByAge(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "box.log")
	if err := os.WriteFile(path, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	rotator := newCoreLogRotator("", 0, 0, 0)
	rotator.now = func() time.Time { return now }
	rotator.follow(path)
	now = now.Add(23 * time.Hour)
	rotator.checkOnce()
	if fileExists(path + ".1") {
		t.Fatal("rotated before 24 h")
	}
	now = now.Add(time.Hour)
	rotator.checkOnce()
	if content, _ := os.ReadFile(path + ".1"); string(content) != "old\n" {
		t.Fatalf("not rotated after 24 h: %q", content)
	}
}

func TestCoreLogLeavesOthers(t *testing.T) {
	dir := t.TempDir()
	daemonLog := filepath.Join(dir, "lxd.log")
	if err := os.WriteFile(daemonLog, []byte(strings.Repeat("x", 4<<20)), 0o600); err != nil {
		t.Fatal(err)
	}
	rotator := newCoreLogRotator(daemonLog, 1, 0, 0)
	// The daemon's own log: rotated by daemon.log, not twice.
	rotator.follow(daemonLog)
	rotator.checkOnce()
	if fileExists(daemonLog + ".1") {
		t.Fatal("the daemon's log rotated by core.log")
	}
	if runtime.GOOS == "windows" {
		return
	}
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte(strings.Repeat("x", 2<<20)), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.log")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	rotator.follow(link)
	rotator.checkOnce()
	if fileExists(link+".1") || fileExists(target+".1") {
		t.Fatal("a symlink rotated")
	}
}
