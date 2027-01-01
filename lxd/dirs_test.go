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
	// t.TempDir is 0777 less the umask; a test under umask 0 would get a
	// folder writable by others, which the daemon does not trust (SPEC 183).
	if err = os.Chmod(base, 0o700); err != nil {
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
	// It does not refuse the start: the core does not start (SPEC 183 §4.6).
	options := Options{StateDir: stateDir}
	if err := PrepareDaemonDirs(&options, DaemonConfig{}); err != nil {
		t.Fatal(err)
	}
	if !options.folderFailed(gateCoreDir) || options.folderProblems[0].problem.text != filepath.Join(stateDir, "core")+" is not a directory" {
		t.Fatalf("%+v", options.folderProblems)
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

// The problem comes with the whole path of the component it is at, also when
// there is a space in it: the advice is to remove that path.
func TestPrepareTaildropDirProblemPath(t *testing.T) {
	_, temp := prepareDirsTest(t)
	parent := filepath.Join(temp, "Ivan Petrov")
	if err := os.Mkdir(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	planted := filepath.Join(parent, "sing-box-lxd")
	if err := os.WriteFile(planted, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	at, problem := prepareTaildropDir(filepath.Join(planted, "taildrop"))
	if at != planted || problem != planted+" is not a directory" {
		t.Fatalf("at %q, problem %q", at, problem)
	}
}

// A Taildrop directory that cannot be used turns Taildrop off on the nodes
// without their own folder; there is no fallback folder and the daemon
// starts (SPEC 181 §4.2).
func TestDaemonDirsTaildropOff(t *testing.T) {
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
			if os.Geteuid() == 0 && !test.explict {
				t.Skip("as root the default is claimed: TestDaemonDirsTaildropClaimed")
			}
			stateDir, temp := prepareDirsTest(t)
			config := DaemonConfig{}
			target := filepath.Join(temp, "sing-box-lxd")
			taildrop := filepath.Join(target, "taildrop")
			if test.explict {
				target = filepath.Join(temp, "operator", "drop")
				taildrop = target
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
			if os.Geteuid() == 0 {
				// The walk of §4.2 names the link's owner or the file.
				if options.taildrop.off == "" || !strings.Contains(options.taildrop.off, target) {
					t.Fatalf("%q", options.StartWarnings)
				}
				return
			}
			if runtime.GOOS != "windows" {
				// A daemon of another user walks by SPEC 183 §2.1 (SPEC
				// 181 §6): its own link is followed, a file fails.
				if strings.Contains(test.name, "symlink") {
					if options.taildrop.off != "" {
						t.Fatalf("the daemon's own link: %q", options.taildrop.off)
					}
					return
				}
				want := "lxd: tailscale.taildrop_dir " + taildrop + ": " + target + " is not a directory; Taildrop is off on the nodes without taildrop_directory. Fix " + target + " or set another tailscale.taildrop_dir"
				if len(options.StartWarnings) != 1 || options.StartWarnings[0] != want || options.taildrop.off != want {
					t.Fatalf("%q\nwant %q", options.StartWarnings, want)
				}
				return
			}
			want := "lxd: tailscale.taildrop_dir " + taildrop + ": " + problem + "; Taildrop is off on the nodes without taildrop_directory. Remove " + target + " or set another tailscale.taildrop_dir"
			if options.TaildropDir != taildrop || len(options.StartWarnings) != 1 || options.StartWarnings[0] != want || options.taildrop.off != want {
				t.Fatalf("%q %q\nwant %q", options.TaildropDir, options.StartWarnings, want)
			}
			if _, err := os.Stat(filepath.Join(stateDir, "taildrop")); !os.IsNotExist(err) {
				t.Fatalf("a fallback folder was made: %v", err)
			}
		})
	}
}

// taildrop_dir among the daemon's directories (SPEC 181 §4.1): the daemon
// starts, Taildrop is off on the nodes without their own folder.
func TestDaemonDirsTaildropOverlap(t *testing.T) {
	stateDir, _ := prepareDirsTest(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		dir  string
		want string
	}{
		{"the core dir", filepath.Join(stateDir, "core"), "must not contain core.dir " + filepath.Join(stateDir, "core")},
		{"the state dir", stateDir, "must not contain the state directory " + stateDir},
		{"the hooks", filepath.Join(stateDir, "hooks"), "must not contain <state_dir>/hooks"},
		{"inside the hooks", filepath.Join(stateDir, "hooks", "drop"), "must not lie inside <state_dir>/hooks"},
		{"inside resources", filepath.Join(stateDir, "resources", "drop"), "must not lie inside resources.dir"},
		{"inside the zone", filepath.Join(stateDir, "tailscale", "drop"), "must not lie inside tailscale.dir"},
		{"the directory of sing-box", filepath.Dir(executable), "must not contain the directory of sing-box"},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := Options{StateDir: stateDir}
			if err := PrepareDaemonDirs(&options, DaemonConfig{TaildropDir: test.dir}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(options.taildrop.off, test.want) || !strings.HasSuffix(options.taildrop.off, "received files would land among the daemon's own; Taildrop is off on the nodes without taildrop_directory") {
				t.Fatalf("%q, want %q", options.taildrop.off, test.want)
			}
		})
	}
	// Inside the state dir, apart from the others: allowed.
	options := Options{StateDir: stateDir}
	if err := PrepareDaemonDirs(&options, DaemonConfig{TaildropDir: "drop"}); err != nil || options.taildrop.off != "" {
		t.Fatalf("%v %q", err, options.taildrop.off)
	}
	// Through a link to the hooks: refused on the resolved path (§4.4).
	if runtime.GOOS != "windows" {
		if err := os.MkdirAll(filepath.Join(stateDir, "hooks"), 0o700); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(filepath.Dir(stateDir), "drop-link")
		if err := os.Symlink(filepath.Join(stateDir, "hooks"), link); err != nil {
			t.Fatal(err)
		}
		options = Options{StateDir: stateDir}
		if err := PrepareDaemonDirs(&options, DaemonConfig{TaildropDir: link}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(options.taildrop.off, "must not contain <state_dir>/hooks") {
			t.Fatalf("%q", options.taildrop.off)
		}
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
