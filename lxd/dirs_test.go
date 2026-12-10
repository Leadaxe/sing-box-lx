//go:build with_lxd

package lxd

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// SPEC 180 §3: the daemon's directories.

// prepareDirsTest has an absolute state dir and a private <temp>.
func prepareDirsTest(t *testing.T) (stateDir string, temp string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stateDir = filepath.Join(base, "state")
	temp = filepath.Join(base, "temp")
	if err = os.Mkdir(temp, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", temp)
	t.Setenv("TMP", temp)
	t.Setenv("TEMP", temp)
	return stateDir, temp
}

func TestDaemonDirsDefaults(t *testing.T) {
	stateDir, temp := prepareDirsTest(t)
	options := Options{StateDir: stateDir}
	if err := PrepareDaemonDirs(&options, DaemonConfig{}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		options.CoreDir:      filepath.Join(stateDir, "core"),
		options.ResourcesDir: filepath.Join(stateDir, "resources"),
		options.TailscaleDir: filepath.Join(stateDir, "tailscale"),
		options.TaildropDir:  filepath.Join(temp, "sing-box-lxd", "taildrop"),
	}
	for got, wanted := range want {
		if got != wanted {
			t.Fatalf("%q, want %q (%+v)", got, wanted, options)
		}
		if info, err := os.Stat(got); err != nil || !info.IsDir() {
			t.Fatalf("%s not created: %v", got, err)
		}
	}
	if len(options.StartWarnings) != 0 {
		t.Fatalf("warnings %q", options.StartWarnings)
	}
}

func TestDaemonDirsAbsoluteAndRelative(t *testing.T) {
	stateDir, temp := prepareDirsTest(t)
	other := filepath.Join(temp, "elsewhere", "res")
	options := Options{StateDir: stateDir}
	err := PrepareDaemonDirs(&options, DaemonConfig{CoreDir: "work/core", ResourcesDir: other, TailscaleDir: "ts", TaildropDir: "drop"})
	if err != nil {
		t.Fatal(err)
	}
	if options.CoreDir != filepath.Join(stateDir, "work", "core") || options.ResourcesDir != other ||
		options.TailscaleDir != filepath.Join(stateDir, "ts") || options.TaildropDir != filepath.Join(stateDir, "drop") {
		t.Fatalf("%+v", options)
	}
}

func TestDaemonDirsRefused(t *testing.T) {
	stateDir, temp := prepareDirsTest(t)
	parent := filepath.Dir(stateDir)
	for _, test := range []struct {
		name   string
		config DaemonConfig
		want   string
	}{
		{"core.dir is the state dir", DaemonConfig{CoreDir: stateDir}, "lxd: daemon.json: core.dir " + stateDir + " must not be the state directory or contain it"},
		{"core.dir is .", DaemonConfig{CoreDir: "."}, "core.dir " + stateDir + " must not be the state directory or contain it"},
		{"tailscale.dir contains the state dir", DaemonConfig{TailscaleDir: parent}, "tailscale.dir " + parent + " must not be the state directory or contain it"},
		{"resources.dir inside tailscale.dir", DaemonConfig{TailscaleDir: "ts", ResourcesDir: "ts/res"},
			"resources.dir " + filepath.Join(stateDir, "ts", "res") + " and tailscale.dir " + filepath.Join(stateDir, "ts") + " must not be the same directory or lie inside each other"},
		{"equal paths", DaemonConfig{CoreDir: "x", ResourcesDir: "x"}, "core.dir " + filepath.Join(stateDir, "x") + " and resources.dir"},
		{"inside hooks", DaemonConfig{ResourcesDir: "hooks/res"}, "resources.dir " + filepath.Join(stateDir, "hooks", "res") + " must not lie inside " + filepath.Join(stateDir, "hooks")},
		{"taildrop_dir is the core dir", DaemonConfig{TaildropDir: filepath.Join(stateDir, "core")}, "core.dir"},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := Options{StateDir: stateDir}
			err := PrepareDaemonDirs(&options, test.config)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("%v, want %q", err, test.want)
			}
		})
	}
	// A file in the place of a directory.
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "core"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	options := Options{StateDir: stateDir}
	if err := PrepareDaemonDirs(&options, DaemonConfig{}); err == nil || !strings.Contains(err.Error(), "lxd: create core.dir "+filepath.Join(stateDir, "core")) {
		t.Fatalf("%v", err)
	}
	_ = temp
}

// The case of a path does not hide nesting where the file system ignores it.
func TestDaemonDirsCase(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("case-insensitive file systems")
	}
	stateDir, _ := prepareDirsTest(t)
	options := Options{StateDir: stateDir}
	if err := PrepareDaemonDirs(&options, DaemonConfig{CoreDir: "Work", ResourcesDir: "work/res"}); err == nil {
		t.Fatal("nesting in another case accepted")
	}
}

// A Taildrop directory that cannot be trusted falls back to
// <state_dir>/taildrop with a warning naming the cause.
func TestDaemonDirsTaildropFallback(t *testing.T) {
	for _, test := range []struct {
		name    string
		explict bool
		plant   func(t *testing.T, path string) string // the problem text
	}{
		{"default is a symlink", false, plantSymlink},
		{"default is a file", false, plantFile},
		{"operator path is a symlink", true, plantSymlink},
		{"operator path is a file", true, plantFile},
	} {
		t.Run(test.name, func(t *testing.T) {
			if runtime.GOOS == "windows" && strings.Contains(test.name, "symlink") {
				t.Skip("symlinks")
			}
			stateDir, temp := prepareDirsTest(t)
			config := DaemonConfig{}
			target := filepath.Join(temp, "sing-box-lxd")
			if test.explict {
				target = filepath.Join(temp, "operator", "drop")
				config.TaildropDir = target
				if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			problem := test.plant(t, target)
			options := Options{StateDir: stateDir}
			if err := PrepareDaemonDirs(&options, config); err != nil {
				t.Fatal(err)
			}
			fallback := filepath.Join(stateDir, "taildrop")
			want := "lxd: tailscale.taildrop_dir: " + problem + "; Taildrop goes to " + fallback + ". Remove " + target + " or set tailscale.taildrop_dir in daemon.json"
			if options.TaildropDir != fallback || len(options.StartWarnings) != 1 || options.StartWarnings[0] != want {
				t.Fatalf("%q %q\nwant %q", options.TaildropDir, options.StartWarnings, want)
			}
			if info, err := os.Stat(fallback); err != nil || !info.IsDir() {
				t.Fatalf("fallback: %v", err)
			}
		})
	}
}

func plantSymlink(t *testing.T, path string) string {
	t.Helper()
	victim := filepath.Join(filepath.Dir(path), "victim")
	if err := os.Mkdir(victim, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, path); err != nil {
		t.Fatal(err)
	}
	return path + " is a symlink to " + victim + "; the daemon does not write through it"
}

func plantFile(t *testing.T, path string) string {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return path + " is not a directory"
}

func assertMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != want {
		t.Fatalf("%s: %s, want %s", path, info.Mode().Perm(), strconv.FormatUint(uint64(want), 8))
	}
}

// An old Tailscale directory left behind when tailscale.dir moves.
func TestDaemonDirsStaleZone(t *testing.T) {
	stateDir, _ := prepareDirsTest(t)
	if err := os.MkdirAll(filepath.Join(stateDir, "tailscale", "node-1"), 0o700); err != nil {
		t.Fatal(err)
	}
	options := Options{StateDir: stateDir}
	if err := PrepareDaemonDirs(&options, DaemonConfig{TailscaleDir: "ts"}); err != nil {
		t.Fatal(err)
	}
	want := "lxd: " + filepath.Join(stateDir, "tailscale") + " holds Tailscale state of 1 nodes, tailscale.dir is " + filepath.Join(stateDir, "ts") + "; the state is not moved"
	if len(options.StartWarnings) != 1 || options.StartWarnings[0] != want {
		t.Fatalf("%q", options.StartWarnings)
	}
}
