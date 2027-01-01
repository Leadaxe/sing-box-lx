//go:build with_lxd && windows

package lxd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// The default Taildrop directory is created under <temp> when nothing is
// there, and refused when a component already there belongs to another
// account.
func TestPrepareTaildropDirForeignOwner(t *testing.T) {
	temp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMP", temp)
	t.Setenv("TEMP", temp)
	path := DefaultTaildropDir()
	if !strings.HasPrefix(path, temp) {
		t.Skip("the temporary directory does not follow TMP: " + path)
	}

	if problem := prepareTaildropDir(path); problem != "" {
		t.Fatal(problem)
	}
	// What the daemon created itself passes again.
	if problem := prepareTaildropDir(path); problem != "" {
		t.Fatal(problem)
	}

	if !ServiceActionPrivileged() {
		t.Skip("needs an elevated token")
	}
	if err = enablePrivilege("SeRestorePrivilege"); err != nil {
		t.Fatal(err)
	}
	users, err := windows.CreateWellKnownSid(windows.WinBuiltinUsersSid)
	if err != nil {
		t.Fatal(err)
	}
	planted := filepath.Dir(path)
	if err = os.RemoveAll(planted); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(planted, 0o700); err != nil {
		t.Fatal(err)
	}
	err = windows.SetNamedSecurityInfo(planted, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION, users, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	problem := prepareTaildropDir(path)
	if !strings.HasPrefix(problem, planted+" belongs to ") {
		t.Fatalf("problem %q", problem)
	}
	if _, err = os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s was created under a foreign directory: %v", path, err)
	}
}
