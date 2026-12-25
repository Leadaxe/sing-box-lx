//go:build with_lxd && windows

package lxd

import (
	"os"
	"path/filepath"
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
