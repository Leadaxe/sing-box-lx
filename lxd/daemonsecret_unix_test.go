//go:build with_lxd && unix

package lxd

import (
	"os"
	"syscall"
	"testing"
)

// Runs in the root step of lx-ci: the owner of daemon.json stays.
func TestRootEnsureDaemonSecretKeepsOwner(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
	stateDir, config := writeSettings(t, `{"api": {"tls": true}}`, 0o640)
	path := daemonConfigPath(stateDir)
	if err := os.Chown(path, 1234, 4321); err != nil {
		t.Fatal(err)
	}
	if _, note, err := EnsureDaemonSecret(stateDir, config); err != nil {
		t.Fatal(note, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	owner := info.Sys().(*syscall.Stat_t)
	if owner.Uid != 1234 || owner.Gid != 4321 || info.Mode().Perm() != 0o640 {
		t.Fatalf("owner %d:%d mode %o", owner.Uid, owner.Gid, info.Mode().Perm())
	}
}
