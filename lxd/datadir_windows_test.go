//go:build with_lxd && windows

package lxd

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// SPEC 208: the first run already leaves state\, logs\ and the files written
// into them to Administrators, also when the token gives new objects to the
// account itself, as it does under Git Bash.
func TestPrepareDataDirFirstRunOwner(t *testing.T) {
	if !ServiceActionPrivileged() {
		t.Skip("needs an elevated token")
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	if err = setTokenOwner(user.User.Sid); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "sing-box-lxd")
	var out strings.Builder
	if _, err = prepareDataDir(&out, root); err != nil {
		t.Fatal(err)
	}
	if err = SaveDaemonConfig(filepath.Join(root, "state"), DaemonConfig{Secret: "secret"}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{root, filepath.Join(root, "state"), filepath.Join(root, "logs"), filepath.Join(root, "state", daemonConfigFile)} {
		facts, err := readSecurityFacts(path)
		if err != nil {
			t.Fatal(err)
		}
		if facts.Owner.SID != sidAdministrators {
			t.Errorf("%s: owner %s, want Administrators", path, principalName(facts.Owner))
		}
		// SYSTEM and Administrators have full access and nobody else has any.
		if !dataNodeProtected(facts, path == root) {
			t.Errorf("%s: not in the norm: %+v", path, facts.DACL)
		}
	}

	// The second run finds nothing to change and nobody to warn about.
	out.Reset()
	warnings, err := prepareDataDir(&out, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 || !strings.Contains(out.String(), "is protected") {
		t.Errorf("second run: warnings %v, output:\n%s", warnings, out.String())
	}
	if _, err = os.Stat(filepath.Join(root, "logs")); err != nil {
		t.Fatal(err)
	}
}

// setSecurity gives path the owner and the DACL of the SDDL string.
func setSecurity(t *testing.T, path, sddl string) {
	t.Helper()
	handle, err := openNoFollow(path, windows.READ_CONTROL|windows.WRITE_DAC|windows.WRITE_OWNER)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(handle)
	if err = applySecurity(handle, sddl, true); err != nil {
		t.Fatal(err)
	}
}

// foreignDataDir is a data dir with a client list, made by the account itself.
func foreignDataDir(t *testing.T) (root string, accountSID string) {
	t.Helper()
	if !ServiceActionPrivileged() {
		t.Skip("needs an elevated token")
	}
	for _, privilege := range []string{"SeTakeOwnershipPrivilege", "SeRestorePrivilege"} {
		if err := enablePrivilege(privilege); err != nil {
			t.Fatal(err)
		}
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	if err = setTokenOwner(user.User.Sid); err != nil {
		t.Fatal(err)
	}
	root = filepath.Join(t.TempDir(), "sing-box-lxd")
	if err = os.MkdirAll(filepath.Join(root, "state"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"clients.json":   `[{"name":"other","fingerprint":"00"}]`,
		daemonConfigFile: `{"api":{"secret":"other"}}`,
	} {
		if err = os.WriteFile(filepath.Join(root, "state", name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root, user.User.Sid.String()
}

func movedAside(t *testing.T, root string) []string {
	t.Helper()
	moved, err := filepath.Glob(root + ".foreign-*")
	if err != nil {
		t.Fatal(err)
	}
	return moved
}

// checkNewDataDir: the root is new, closed and empty but for its two folders,
// and what was there lies aside as it was.
func checkNewDataDir(t *testing.T, root string, warnings []installWarning, out string) {
	t.Helper()
	moved := movedAside(t, root)
	if len(moved) != 1 {
		t.Fatalf("moved aside: %v", moved)
	}
	if len(warnings) != 1 || warnings[0].Code != warningStateDirMoved || !strings.Contains(warnings[0].Text, moved[0]) ||
		!strings.Contains(warnings[0].Text, "Pair the launcher") || !strings.Contains(out, warnings[0].Text) {
		t.Fatalf("warnings %+v, output:\n%s", warnings, out)
	}
	for _, path := range []string{root, filepath.Join(root, "state"), filepath.Join(root, "logs")} {
		facts, err := readSecurityFacts(path)
		if err != nil {
			t.Fatal(err)
		}
		if !dataNodeProtected(facts, path == root) {
			t.Fatalf("%s: not in the norm: %+v", path, facts)
		}
	}
	if entries, err := os.ReadDir(filepath.Join(root, "state")); err != nil || len(entries) != 0 {
		t.Fatalf("the new state folder holds %v, %v", entries, err)
	}
	if content, err := os.ReadFile(filepath.Join(moved[0], "state", "clients.json")); err != nil || !strings.Contains(string(content), "other") {
		t.Fatalf("the folder moved aside changed: %s, %v", content, err)
	}
	// The next install finds its own folder.
	var again strings.Builder
	if warnings, err := prepareDataDir(&again, root); err != nil || len(warnings) != 0 || !strings.Contains(again.String(), "is protected") {
		t.Fatalf("the next install: %v, %v, %s", warnings, err, again.String())
	}
	if len(movedAside(t, root)) != 1 {
		t.Fatal("the next install moved its own folder")
	}
}

func TestPrepareDataDirForeignOwner(t *testing.T) {
	root, account := foreignDataDir(t)
	var out strings.Builder
	warnings, err := prepareDataDir(&out, root)
	if err != nil {
		t.Fatal(err)
	}
	checkNewDataDir(t, root, warnings, out.String())
	if facts, err := readSecurityFacts(movedAside(t, root)[0]); err != nil || facts.Owner.SID != account {
		t.Fatalf("the owner of the folder moved aside: %+v, %v", facts.Owner, err)
	}
}

// Administrators own the folder, but every user may write into it.
func TestPrepareDataDirOpenForWriting(t *testing.T) {
	root, _ := foreignDataDir(t)
	setSecurity(t, root, "O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;CI;0x116;;;BU)")
	var out strings.Builder
	warnings, err := prepareDataDir(&out, root)
	if err != nil {
		t.Fatal(err)
	}
	checkNewDataDir(t, root, warnings, out.String())
}

// A junction of another account is renamed itself; its target is not touched.
func TestPrepareDataDirForeignJunction(t *testing.T) {
	target, _ := foreignDataDir(t)
	before, err := readSecurityFacts(target)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "sing-box-lxd")
	if output, err := exec.Command("cmd", "/c", "mklink", "/J", root, target).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	var out strings.Builder
	warnings, err := prepareDataDir(&out, root)
	if err != nil {
		t.Fatal(err)
	}
	checkNewDataDir(t, root, warnings, out.String())
	after, err := readSecurityFacts(target)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("the target changed: %+v, %v", after, err)
	}
}

// A folder that cannot be renamed refuses the install and stays as it was.
func TestPrepareDataDirForeignInUse(t *testing.T) {
	root, account := foreignDataDir(t)
	file, err := os.Open(filepath.Join(root, "state", "clients.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var out strings.Builder
	if _, err = prepareDataDir(&out, root); err == nil || !strings.Contains(err.Error(), "cannot be moved aside") {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if facts, err := readSecurityFacts(root); err != nil || facts.Owner.SID != account {
		t.Fatalf("the folder changed: %+v, %v", facts.Owner, err)
	}
}

// The folders of earlier versions: install made the root closed, and from Git
// Bash left state\ and its files to the account itself. They are kept.
func TestPrepareDataDirKeepsEarlierVersions(t *testing.T) {
	made, _ := foreignDataDir(t)
	root := filepath.Join(t.TempDir(), "sing-box-lxd")
	if err := createProtectedDir(root, dataDirSDDL); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "state"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"clients.json", daemonConfigFile} {
		content, err := os.ReadFile(filepath.Join(made, "state", name))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(root, "state", name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out strings.Builder
	warnings, err := prepareDataDir(&out, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(movedAside(t, root)) != 0 {
		t.Fatalf("the folder of an earlier version was moved aside:\n%s", out.String())
	}
	for _, warning := range warnings {
		if warning.Code == warningStateDirMoved {
			t.Fatal(warning.Text)
		}
	}
	if config, _, err := LoadDaemonConfig(filepath.Join(root, "state")); err != nil || config.Secret != "other" {
		t.Fatalf("daemon.json: %v", err)
	}
	if clients, err := (&store{dir: filepath.Join(root, "state")}).LoadClients(); err != nil || len(clients) != 1 {
		t.Fatalf("clients: %v, %v", clients, err)
	}
}
