//go:build with_lxd && windows

package lxd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Windows: a junction on the way of a folder turns its function off; a
// regular folder works (SPEC 183 §2.4).
func TestTrustJunctionWindows(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	junction := filepath.Join(base, "junction")
	if output, err := exec.Command("cmd", "/c", "mklink", "/J", junction, target).CombinedOutput(); err != nil {
		t.Skip("mklink /J: ", err, " ", string(output))
	}
	problem := checkDaemonFolder(filepath.Join(junction, "core"))
	if problem == nil || !strings.HasSuffix(problem.text, " is a reparse point") {
		t.Fatalf("%v", problem)
	}
	if _, err := os.Lstat(filepath.Join(target, "core")); err == nil {
		t.Fatal("created behind a junction")
	}
	if problem = checkDaemonFolder(filepath.Join(target, "core")); problem != nil {
		t.Fatal(problem)
	}
	if _, problem = checkLogFile(filepath.Join(junction, "lxd.log"), true); problem == nil {
		t.Fatal("a log file behind a junction")
	}
}
