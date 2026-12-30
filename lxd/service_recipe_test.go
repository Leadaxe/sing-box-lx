//go:build with_lxd && !windows

package lxd

import (
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// recipeTools makes a PATH with the named programs only, and what the recipe
// always needs.
func recipeTools(t *testing.T, generators ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range append([]string{"mkdir", "cat", "chmod", "tr"}, generators...) {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Skip("the host has no ", name)
		}
		if err = os.Symlink(path, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runRecipe(t *testing.T, path string, script string) string {
	t.Helper()
	command := exec.Command("/bin/sh", "-c", "umask 022\n"+script)
	command.Env = []string{"PATH=" + path}
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, output, script)
	}
	return string(output)
}

// TestDaemonHomeRecipe runs the printed commands in a shell with the usual
// umask and one generator at a time: daemon.json is closed to others without
// the chmod commands too, reads back in the current sectioned form, and
// carries a whole secret that is not on the screen.
func TestDaemonHomeRecipe(t *testing.T) {
	for _, generator := range []string{"openssl", "od", "hexdump"} {
		t.Run(generator, func(t *testing.T) {
			base := filepath.Join(t.TempDir(), "sing box")
			stateDir := filepath.Join(base, "state")
			recipe := daemonHomeRecipe(stateDir)
			tools := recipeTools(t, generator)
			create := strings.NewReplacer(" && chmod 700 ", " && true ", " && chmod 600 ", " && true ").Replace(recipe)
			if create == recipe {
				t.Fatalf("no chmod for a home that existed before:\n%s", recipe)
			}
			runRecipe(t, tools, create)
			for path, want := range map[string]os.FileMode{base: 0o700, stateDir: 0o700, filepath.Join(stateDir, daemonConfigFile): 0o600} {
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				if info.Mode().Perm() != want {
					t.Fatalf("%s: mode %o without chmod, want %o", path, info.Mode().Perm(), want)
				}
			}
			output := runRecipe(t, tools, recipe)
			config, found, err := LoadDaemonConfig(stateDir)
			if err != nil || !found {
				t.Fatal(found, err)
			}
			if config.Converted() {
				t.Fatal("the recipe writes the old flat form, which the daemon converts at its first start")
			}
			if config.Listen.Advertise() != "127.0.0.1:19091" || !config.TLS {
				t.Fatalf("unexpected settings: %+v", config)
			}
			if raw, err := hex.DecodeString(config.Secret); err != nil || len(raw) != 32 {
				t.Fatalf("the secret has %d characters, want 64 hex digits", len(config.Secret))
			}
			if output != "" {
				t.Fatalf("the recipe prints: %s", output)
			}
		})
	}
}

// TestDaemonHomeRecipeWithoutGenerator: no secret, no files, and the settings
// of an earlier installation stay.
func TestDaemonHomeRecipeWithoutGenerator(t *testing.T) {
	stateDir := filepath.Join(t.TempDir(), "state")
	tools := recipeTools(t)
	if output := runRecipe(t, tools, daemonHomeRecipe(stateDir)); !strings.Contains(output, "no secret: install openssl") {
		t.Fatalf("the recipe must say why it stopped: %s", output)
	}
	if fileExists(stateDir) {
		t.Fatal("the recipe made the home without a secret")
	}
	saved := DaemonConfig{Listen: ListenAddress("127.0.0.1:1"), TLS: true, Secret: "kept"}
	if err := SaveDaemonConfig(stateDir, saved); err != nil {
		t.Fatal(err)
	}
	runRecipe(t, tools, daemonHomeRecipe(stateDir))
	if config, _, err := LoadDaemonConfig(stateDir); err != nil || config.Secret != "kept" {
		t.Fatalf("the settings of an earlier installation: %+v %v", config, err)
	}
}
