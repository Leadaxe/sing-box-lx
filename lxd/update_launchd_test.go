//go:build with_lxd

package lxd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
)

// The macOS flow of `lxd update` (SPEC 129 §2.8) on a fake host: no build tag,
// so it runs wherever the package is tested.

const launchdTestTarget = "system/" + launchdLabel

// launchdUpdateHost is the injected macOS of one runUpdate call.
type launchdUpdateHost struct {
	target  string   // the service's binary
	states  []string // successive states of `launchctl print` after the preflight
	loaded  bool
	program string // what the plist runs; "" = target
	calls   []string
	fetched []string
	out     bytes.Buffer
	urls    map[string][]byte
}

func newLaunchdUpdateHost(t *testing.T, version string) *launchdUpdateHost {
	t.Helper()
	archive, sum := makeArchive(t, []byte("new core"), false)
	name := "sing-box-" + version + "-darwin-arm64.tar.gz"
	dir := t.TempDir()
	target := filepath.Join(dir, execCopyName)
	if err := os.WriteFile(target, []byte("old core"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &launchdUpdateHost{target: target, loaded: true, urls: map[string][]byte{
		"https://github.com/Leadaxe/sing-box-lx/releases/latest/download/SHA256SUMS": []byte(
			sum + "  sing-box-" + version + "-darwin-amd64.tar.gz\n" + sum + "  " + name + "\n"),
		"https://github.com/Leadaxe/sing-box-lx/releases/download/v" + version + "/" + name: archive,
	}}
}

func (h *launchdUpdateHost) env() updateEnv {
	preflight := true
	return updateEnv{
		goos: "darwin", euid: 0, executable: h.target, version: "1.14.8-lx.51", platform: "darwin-arm64", initSystem: initNameLaunchd,
		out: &h.out,
		fetch: func(url string) (io.ReadCloser, int64, error) {
			h.fetched = append(h.fetched, url)
			content, found := h.urls[url]
			if !found {
				return nil, -1, E.New("404 ", url)
			}
			return io.NopCloser(bytes.NewReader(content)), int64(len(content)), nil
		},
		run: func(name string, args ...string) (string, error) {
			call := name + " " + strings.Join(args, " ")
			h.calls = append(h.calls, call)
			if name != "launchctl" || args[0] != "print" {
				return "", nil
			}
			if !h.loaded {
				return "Bad request.\nCould not find service \"" + launchdLabel + "\" in domain for system\n", E.New("exit status 113")
			}
			state := "running"
			if preflight {
				preflight = false
			} else if len(h.states) > 0 {
				state, h.states = h.states[0], h.states[1:]
			}
			return args[1] + " = {\n\tstate = " + state + "\n\tprogram = " + h.target + "\n\tendpoints = {\n\t\tstate = active\n\t}\n}\n", nil
		},
		freeBytes: func(string) (uint64, error) { return 1 << 30, nil },
		sleep:     func(time.Duration) {},
		launchdProgram: func(label string, user bool) (string, error) {
			if h.program != "" {
				return h.program, nil
			}
			return h.target, nil
		},
		replaceProcess: func(string, []string) error { return E.New("no exec on the fake host") },
	}
}

func (h *launchdUpdateHost) writeMarker(t *testing.T) installMarker {
	t.Helper()
	oldSum, err := sha256File(h.target, maxExecutableSize)
	if err != nil {
		t.Fatal(err)
	}
	marker := installMarker{
		Source: "/Users/me/bin/sing-box", SHA256: oldSum, Version: "1.14.8-lx.51",
		InstalledAt: "2026-12-01T10:00:00Z", PlistPath: "/Library/LaunchDaemons/" + launchdLabel + ".plist", Label: launchdLabel,
	}
	if err = writeInstallMarker(filepath.Dir(h.target), marker, false); err != nil {
		t.Fatal(err)
	}
	return marker
}

// TestUpdateLaunchdSucceeds: the system service's copy is replaced, the job is
// restarted with kickstart -k, and the sidecar describes the new file.
func TestUpdateLaunchdSucceeds(t *testing.T) {
	host := newLaunchdUpdateHost(t, "1.14.8-lx.52")
	previous := host.writeMarker(t)
	code, err := runUpdate(host.env(), UpdateOptions{Service: updateDefaultService})
	if err != nil || code != UpdateExitOK {
		t.Fatalf("code %d err %v\n%s", code, err, host.out.String())
	}
	if readTarget(t, host.target) != "new core" {
		t.Fatal("the copy must be the new binary")
	}
	want := []string{
		"launchctl print " + launchdTestTarget,
		host.target + ".new version",
		"launchctl kickstart -k " + launchdTestTarget,
		"launchctl print " + launchdTestTarget,
		"launchctl print " + launchdTestTarget,
	}
	if strings.Join(host.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s\nwant:\n%s", strings.Join(host.calls, "\n"), strings.Join(want, "\n"))
	}
	marker, found, err := readInstallMarker(filepath.Dir(host.target))
	if err != nil || !found {
		t.Fatalf("sidecar: %v %v", found, err)
	}
	newSum, _ := sha256File(host.target, maxExecutableSize)
	if marker.SHA256 != newSum || marker.Version != "1.14.8-lx.52" || !strings.HasSuffix(marker.Source, "-darwin-arm64.tar.gz") {
		t.Fatalf("the sidecar must describe the new file: %+v", marker)
	}
	if marker.Label != previous.Label || marker.PlistPath != previous.PlistPath || marker.InstalledAt == previous.InstalledAt {
		t.Fatalf("the binding stays, the time moves: %+v", marker)
	}
	for _, leftover := range []string{host.target + ".new", host.target + ".old"} {
		if _, err := os.Stat(leftover); !os.IsNotExist(err) {
			t.Fatal("nothing may be left beside the binary: ", leftover)
		}
	}
	if !strings.Contains(host.out.String(), "done: 1.14.8-lx.52 is running") {
		t.Fatalf("output:\n%s", host.out.String())
	}
}

// TestUpdateLaunchdRollsBack: a job that launchd holds loaded but not running
// is not up; the old copy and its sidecar come back before the second kickstart.
func TestUpdateLaunchdRollsBack(t *testing.T) {
	host := newLaunchdUpdateHost(t, "1.14.8-lx.52")
	previous := host.writeMarker(t)
	for i := 0; i < 15; i++ {
		host.states = append(host.states, "spawn scheduled")
	}
	code, err := runUpdate(host.env(), UpdateOptions{Service: updateDefaultService})
	if err == nil || code != UpdateExitRolledBack {
		t.Fatalf("code %d err %v\n%s", code, err, host.out.String())
	}
	if readTarget(t, host.target) != "old core" {
		t.Fatal("the old copy must be back")
	}
	marker, found, _ := readInstallMarker(filepath.Dir(host.target))
	if !found || marker != previous {
		t.Fatalf("the old sidecar must be back: %+v", marker)
	}
	kickstarts := 0
	for _, call := range host.calls {
		if call == "launchctl kickstart -k "+launchdTestTarget {
			kickstarts++
		}
	}
	if kickstarts != 2 || host.calls[len(host.calls)-1] != "launchctl kickstart -k "+launchdTestTarget {
		t.Fatalf("restart, then restart on the old copy: %v", host.calls)
	}
}

// TestUpdateLaunchdGuards: nothing is fetched and nothing changes unless this
// binary is the one the loaded job runs; the low-space flow stays on linux.
func TestUpdateLaunchdGuards(t *testing.T) {
	host := newLaunchdUpdateHost(t, "1.14.8-lx.52")
	host.loaded = false
	if code, err := runUpdate(host.env(), UpdateOptions{}); err == nil || code != UpdateExitFailed || !strings.Contains(err.Error(), "no launchd service "+launchdTestTarget+" is loaded (Bad request.)") {
		t.Fatalf("not loaded: %d %v", code, err)
	}

	host = newLaunchdUpdateHost(t, "1.14.8-lx.52")
	host.program = "/Library/Privileged Helper Tools/sing-box-lxd"
	code, err := runUpdate(host.env(), UpdateOptions{})
	if err == nil || code != UpdateExitFailed || !strings.Contains(err.Error(), "run: sudo '/Library/Privileged Helper Tools/sing-box-lxd' lxd update") {
		t.Fatalf("another program: %d %v", code, err)
	}
	if len(host.fetched) != 0 {
		t.Fatal("a refused update fetches nothing: ", host.fetched)
	}

	host = newLaunchdUpdateHost(t, "1.14.8-lx.52")
	if code, err := runUpdate(host.env(), UpdateOptions{LowSpace: true}); err == nil || code != UpdateExitFailed || len(host.calls) != 0 {
		t.Fatalf("--low-space: %d %v %v", code, err, host.calls)
	}

	host = newLaunchdUpdateHost(t, "1.14.8-lx.52")
	env := host.env()
	env.freeBytes = func(string) (uint64, error) { return 1, nil }
	if code, err := runUpdate(env, UpdateOptions{}); err == nil || code != UpdateExitFailed || !strings.Contains(err.Error(), "KiB free") {
		t.Fatalf("no room: %d %v", code, err)
	}
	if readTarget(t, host.target) != "old core" {
		t.Fatal("guards must change nothing")
	}

	// Not root: the caller's own LaunchAgent, a custom label.
	host = newLaunchdUpdateHost(t, "1.14.8-lx.52")
	env = host.env()
	env.euid = 501
	if code, err := runUpdate(env, UpdateOptions{Service: "org.example.lxd", DryRun: true}); err != nil || code != UpdateExitOK {
		t.Fatalf("user scope: %d %v\n%s", code, err, host.out.String())
	}
	if host.calls[0] != "launchctl print gui/501/org.example.lxd" || !strings.Contains(host.out.String(), "restart gui/501/org.example.lxd via launchd") {
		t.Fatalf("user scope: %v\n%s", host.calls, host.out.String())
	}
}

func TestShellQuoteArg(t *testing.T) {
	for arg, want := range map[string]string{
		"/Library/PrivilegedHelperTools/sing-box-lxd":      "/Library/PrivilegedHelperTools/sing-box-lxd",
		"/Users/me/Library/Application Support/x/sing-box": "'/Users/me/Library/Application Support/x/sing-box'",
		"it's": `'it'\''s'`,
		"":     "''",
	} {
		if got := shellQuoteArg(arg); got != want {
			t.Fatalf("%q: got %s, want %s", arg, got, want)
		}
	}
}
