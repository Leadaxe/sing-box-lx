//go:build with_lxd && !windows

package lxd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestDaemonHomeRecipe runs the printed commands in a shell with the usual
// umask: daemon.json is closed to others before the chmod line, reads back in
// the current sectioned form, and its secret is the generated one.
func TestDaemonHomeRecipe(t *testing.T) {
	base := filepath.Join(t.TempDir(), "sing box")
	stateDir := filepath.Join(base, "state")
	recipe := daemonHomeRecipe(stateDir, "$(printf 5ec7e7)")
	create, _, found := strings.Cut(recipe, "chmod ")
	if !found {
		t.Fatalf("no chmod line for a home that existed before:\n%s", recipe)
	}
	run := func(script string) {
		t.Helper()
		if output, err := exec.Command("/bin/sh", "-c", "umask 022\n"+script).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s\n%s", err, output, script)
		}
	}
	run(create)
	for path, want := range map[string]os.FileMode{base: 0o700, stateDir: 0o700, filepath.Join(stateDir, daemonConfigFile): 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Fatalf("%s: mode %o before the chmod line, want %o", path, info.Mode().Perm(), want)
		}
	}
	run(recipe)
	config, found, err := LoadDaemonConfig(stateDir)
	if err != nil || !found {
		t.Fatal(found, err)
	}
	if config.Converted() {
		t.Fatal("the recipe writes the old flat form, which the daemon converts at its first start")
	}
	if config.Listen.Advertise() != "127.0.0.1:19091" || !config.TLS || config.Secret != "5ec7e7" {
		t.Fatalf("unexpected settings: %+v", config)
	}
}
