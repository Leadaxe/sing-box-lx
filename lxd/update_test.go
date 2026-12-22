//go:build with_lxd

package lxd

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
)

func TestParseAndCompareLxVersion(t *testing.T) {
	order := []string{"1.14.3-lx.15", "1.14.3-lx.16-rc.1", "1.14.3-lx.16-rc.2", "1.14.3-lx.16", "1.14.3-lx.20", "1.15.0-lx.1", "v2.0.0-lx.1"}
	for i := 1; i < len(order); i++ {
		older, err := parseLxVersion(order[i-1])
		if err != nil {
			t.Fatal(err)
		}
		newer, err := parseLxVersion(order[i])
		if err != nil {
			t.Fatal(err)
		}
		if compareLxVersion(older, newer) != -1 || compareLxVersion(newer, older) != 1 || compareLxVersion(newer, newer) != 0 {
			t.Fatalf("%s must sort before %s", order[i-1], order[i])
		}
	}
	for _, bad := range []string{"unknown", "1.14.3", "v1.14.3-lx", "1.14.3-lx.1-beta.1", ""} {
		if _, err := parseLxVersion(bad); err == nil {
			t.Fatalf("%q must not parse", bad)
		}
	}
}

func TestParseChecksums(t *testing.T) {
	sums := strings.Join([]string{
		strings.Repeat("a", 64) + "  sing-box-1.14.3-lx.16-linux-mips-softfloat.tar.gz",
		strings.Repeat("b", 64) + "  sing-box-1.14.3-lx.16-linux-mipsle-softfloat.tar.gz",
		strings.Repeat("e", 64) + "  sing-box-1.14.3-lx.16-linux-arm64.upx.tar.gz",
		strings.Repeat("c", 64) + " *sing-box-1.14.3-lx.16-linux-arm64.tar.gz",
		strings.Repeat("d", 64) + "  sing-box-1.14.3-lx.16-windows-amd64.zip",
		"garbage line",
		"",
	}, "\n")
	asset, err := parseChecksums(sums, "linux-mips-softfloat", false)
	if err != nil || asset.name != "sing-box-1.14.3-lx.16-linux-mips-softfloat.tar.gz" || asset.sha256 != strings.Repeat("a", 64) || asset.version != "1.14.3-lx.16" {
		t.Fatalf("mips: %+v %v", asset, err)
	}
	if asset, err = parseChecksums(sums, "linux-arm64", false); err != nil || asset.sha256 != strings.Repeat("c", 64) || asset.packed {
		t.Fatalf("arm64 (with the binary-mode star, the .upx copy listed first): %+v %v", asset, err)
	}
	if asset, err = parseChecksums(sums, "linux-arm64", true); err != nil || asset.sha256 != strings.Repeat("e", 64) || !asset.packed || asset.version != "1.14.3-lx.16" {
		t.Fatalf("arm64 UPX copy: %+v %v", asset, err)
	}
	if _, err = parseChecksums(sums, "linux-mips-softfloat", true); err == nil {
		t.Fatal("a platform without a UPX copy must be an error for the packed flavour")
	}
	if _, err = parseChecksums(sums, "linux-amd64", false); err == nil {
		t.Fatal("a missing platform must be an error")
	}
	if _, err = parseChecksums(sums, "windows-amd64", false); err == nil {
		t.Fatal("only tar.gz assets are updates")
	}
}

func TestPackedWithUPX(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, content []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, content, 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	elf := append([]byte("\x7fELF"), make([]byte, 0xac)...)
	if !packedWithUPX(write("packed", append(append(elf, "UPX!"...), make([]byte, 8192)...))) {
		t.Fatal("UPX! after the ELF headers marks a packed binary")
	}
	if packedWithUPX(write("plain", append(elf, make([]byte, 8192)...))) {
		t.Fatal("a plain binary is not packed")
	}
	if packedWithUPX(write("late", append(append(elf, make([]byte, 8192)...), "UPX!"...))) {
		t.Fatal("only the head counts: a string deep in .rodata is not the loader")
	}
	if packedWithUPX(write("short", []byte("UPX"))) || packedWithUPX(filepath.Join(dir, "missing")) {
		t.Fatal("a short or missing file is not packed")
	}
}

// makeArchive builds the release .tar.gz shape: a versioned directory with the
// binary and a licence beside it. Returns the archive and its sha256.
func makeArchive(t *testing.T, binary []byte, extraBinary bool) ([]byte, string) {
	t.Helper()
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)
	write := func(name string, content []byte, mode int64) {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	write("sing-box-1.14.3-lx.16-linux-arm64/LICENSE", []byte("GPL"), 0o644)
	write("sing-box-1.14.3-lx.16-linux-arm64/sing-box", binary, 0o755)
	if extraBinary {
		write("other/sing-box", []byte("impostor"), 0o755)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buffer.Bytes())
	return buffer.Bytes(), hex.EncodeToString(sum[:])
}

func TestExtractBinary(t *testing.T) {
	archive, sum := makeArchive(t, []byte("new core"), false)
	dst := filepath.Join(t.TempDir(), "sing-box.new")
	if err := extractBinary(bytes.NewReader(archive), dst, sum, nil); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(dst)
	if err != nil || string(content) != "new core" {
		t.Fatalf("extracted %q %v", content, err)
	}
	// Windows has no execute bits: os.OpenFile's 0o755 comes back as 0o666.
	if info, _ := os.Stat(dst); runtime.GOOS != "windows" && info.Mode().Perm() != 0o755 {
		t.Fatalf("mode %v", info.Mode())
	}
	// Wrong sum: the file is gone.
	if err := extractBinary(bytes.NewReader(archive), dst, strings.Repeat("0", 64), nil); err == nil || !strings.Contains(err.Error(), "MISMATCH") {
		t.Fatal("mismatch must fail, got", err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("a mismatched download must not stay on disk")
	}
	// Two binaries: refused.
	archive, sum = makeArchive(t, []byte("x"), true)
	if err := extractBinary(bytes.NewReader(archive), dst, sum, nil); err == nil {
		t.Fatal("two sing-box entries must be refused")
	}
	// No room for the binary its tar header announces: nothing is written.
	archive, sum = makeArchive(t, []byte("new core"), false)
	dst = filepath.Join(t.TempDir(), "sing-box.new")
	var announced int64
	err = extractBinary(bytes.NewReader(archive), dst, sum, func(size int64) error {
		announced = size
		return E.New("no room")
	})
	if err == nil || announced != int64(len("new core")) {
		t.Fatalf("room: %v, announced %d", err, announced)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("a refused binary must not be written")
	}
}

// fakeUpdateHost is the injected world of one runUpdate call.
type fakeUpdateHost struct {
	t        *testing.T
	urls     map[string][]byte
	calls    []string
	running  []bool // successive answers of the "running" probe
	runFails map[string]string
	out      bytes.Buffer
}

func (h *fakeUpdateHost) env(target string) updateEnv {
	return updateEnv{
		goos: "linux", euid: 0, executable: target, version: "1.14.3-lx.15", platform: "linux-arm64", initSystem: "procd",
		out: &h.out,
		fetch: func(url string) (io.ReadCloser, int64, error) {
			content, found := h.urls[url]
			if !found {
				return nil, -1, E.New("404 ", url)
			}
			return io.NopCloser(bytes.NewReader(content)), int64(len(content)), nil
		},
		run: func(name string, args ...string) (string, error) {
			call := name + " " + strings.Join(args, " ")
			h.calls = append(h.calls, call)
			if msg, fails := h.runFails[call]; fails {
				return msg, E.New("exit 1")
			}
			if strings.HasSuffix(call, " running") {
				if len(h.running) == 0 {
					return "", E.New("not running")
				}
				answer := h.running[0]
				h.running = h.running[1:]
				if !answer {
					return "", E.New("not running")
				}
			}
			return "", nil
		},
		freeBytes: func(string) (uint64, error) { return 1 << 30, nil },
		sleep:     func(time.Duration) {},
		// The low-space hand-over is driven by update_lowspace_test.go.
		replaceProcess: func(string, []string) error { return E.New("no exec on the fake host") },
	}
}

func newFakeUpdateHost(t *testing.T, binary []byte, version string) (*fakeUpdateHost, string) {
	t.Helper()
	archive, sum := makeArchive(t, binary, false)
	name := "sing-box-" + version + "-linux-arm64.tar.gz"
	host := &fakeUpdateHost{t: t, urls: map[string][]byte{
		"https://github.com/Leadaxe/sing-box-lx/releases/latest/download/SHA256SUMS":             []byte(sum + "  " + name + "\n"),
		"https://github.com/Leadaxe/sing-box-lx/releases/download/v" + version + "/" + name:      archive,
		"https://api.github.com/repos/Leadaxe/sing-box-lx/releases?per_page=30&page=1":           []byte(`[{"tag_name":"v1.14.3-lx.17-rc.1"}]`),
		"https://github.com/Leadaxe/sing-box-lx/releases/download/v1.14.3-lx.17-rc.1/SHA256SUMS": []byte(sum + "  sing-box-1.14.3-lx.17-rc.1-linux-arm64.tar.gz\n"),
	}, runFails: map[string]string{}}
	target := filepath.Join(t.TempDir(), "sing-box")
	if err := os.WriteFile(target, []byte("old core"), 0o755); err != nil {
		t.Fatal(err)
	}
	return host, target
}

func readTarget(t *testing.T, target string) string {
	t.Helper()
	content, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestUpdateSucceeds(t *testing.T) {
	host, target := newFakeUpdateHost(t, []byte("new core"), "1.14.3-lx.16")
	host.running = []bool{false, true, true}
	stateDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(stateDir, "last_good.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, err := runUpdate(host.env(target), UpdateOptions{StateDir: stateDir})
	if err != nil || code != UpdateExitOK {
		t.Fatalf("code %d err %v\n%s", code, err, host.out.String())
	}
	if readTarget(t, target) != "new core" {
		t.Fatal("the binary was not replaced")
	}
	for _, leftover := range []string{target + ".new", target + ".old"} {
		if _, err := os.Stat(leftover); !os.IsNotExist(err) {
			t.Fatal("leftover", leftover)
		}
	}
	want := []string{
		target + ".new version",
		target + ".new check --disable-color -c " + filepath.Join(stateDir, "last_good.json"),
		"/etc/init.d/sing-box-lxd restart",
		"/etc/init.d/sing-box-lxd running", "/etc/init.d/sing-box-lxd running", "/etc/init.d/sing-box-lxd running",
	}
	if strings.Join(host.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s\nwant:\n%s", strings.Join(host.calls, "\n"), strings.Join(want, "\n"))
	}
	if !strings.Contains(host.out.String(), "done: 1.14.3-lx.16 is running") {
		t.Fatal(host.out.String())
	}
}

// TestUpdateWaitsForCore: the init's "running" is not enough — the update
// asks /admin/status and succeeds only on "started"; "fatal" rolls back with
// the daemon's error; an unanswered probe is reported, not punished (§2.2 8b).
func TestUpdateWaitsForCore(t *testing.T) {
	type probe struct {
		answers  []CoreStatus
		err      error
		wantCode int
		wantOut  string
		wantBin  string
	}
	busy := "start inbound/tun[tun-in]: configure tun interface: open tun: TUNSETIFF: device or resource busy"
	cases := map[string]probe{
		"idle then started": {
			answers:  []CoreStatus{{Status: "idle"}, {Status: "idle"}, {Status: "started"}},
			wantCode: UpdateExitOK, wantOut: "core started", wantBin: "new core",
		},
		"fatal rolls back": {
			answers:  []CoreStatus{{Status: "idle"}, {Status: "fatal", LastError: busy}},
			wantCode: UpdateExitRolledBack, wantOut: "is up but the core did not start: " + busy, wantBin: "old core",
		},
		"idle for the whole window rolls back": {
			answers:  []CoreStatus{{Status: "idle"}},
			wantCode: UpdateExitRolledBack, wantOut: "still idle after 20s", wantBin: "old core",
		},
		"unreachable is not a verdict": {
			err:      E.New("reach daemon (is it running?)"),
			wantCode: UpdateExitOK, wantOut: "core status unknown", wantBin: "new core",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			host, target := newFakeUpdateHost(t, []byte("new core"), "1.14.3-lx.16")
			host.running = []bool{true, true, true, true}
			env := host.env(target)
			answers := tc.answers
			env.coreStatus = func() (CoreStatus, error) {
				if tc.err != nil {
					return CoreStatus{}, tc.err
				}
				answer := answers[0]
				if len(answers) > 1 {
					answers = answers[1:]
				}
				return answer, nil
			}
			code, err := runUpdate(env, UpdateOptions{})
			if code != tc.wantCode {
				t.Fatalf("code %d err %v\n%s", code, err, host.out.String())
			}
			if !strings.Contains(host.out.String(), tc.wantOut) && (err == nil || !strings.Contains(err.Error(), tc.wantOut)) {
				t.Fatalf("want %q in output or error\nout: %s\nerr: %v", tc.wantOut, host.out.String(), err)
			}
			if readTarget(t, target) != tc.wantBin {
				t.Fatalf("binary is %q, want %q", readTarget(t, target), tc.wantBin)
			}
		})
	}

	// No probe: the reason is printed and the init's verdict stands.
	host, target := newFakeUpdateHost(t, []byte("new core"), "1.14.3-lx.16")
	host.running = []bool{true, true}
	env := host.env(target)
	env.coreStatusSkip = "no daemon.json in /x"
	if code, err := runUpdate(env, UpdateOptions{}); code != UpdateExitOK || err != nil || !strings.Contains(host.out.String(), "core status not checked: no daemon.json in /x") {
		t.Fatalf("code %d err %v\n%s", code, err, host.out.String())
	}
}

func TestLoopbackAdminAddress(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1:19091":   "127.0.0.1:19091",
		"0.0.0.0:19091":     "127.0.0.1:19091",
		"[::]:19091":        "[::1]:19091",
		":19091":            "127.0.0.1:19091",
		"192.168.1.1:19091": "",
	}
	for listen, want := range cases {
		if got := loopbackAdminAddress(ListenAddress(listen)); got != want {
			t.Errorf("%s: got %q want %q", listen, got, want)
		}
	}
	multi := ListenConfig{Address: []string{"192.168.1.1", "127.0.0.1"}, Port: 19091}
	if got := loopbackAdminAddress(multi); got != "127.0.0.1:19091" {
		t.Errorf("multi: got %q", got)
	}
	// coreProbe: stopped-by-operator state yields no probe with a reason.
	dir := t.TempDir()
	if err := SaveDaemonConfig(dir, DaemonConfig{Listen: ListenAddress("127.0.0.1:19091")}); err != nil {
		t.Fatal(err)
	}
	stateStore, _ := newStore(dir)
	_ = stateStore.SetWasRunning(false)
	if probe, skip := coreProbe(dir); probe != nil || !strings.Contains(skip, "stopped by the operator") {
		t.Fatalf("probe %v skip %q", probe != nil, skip)
	}
	_ = stateStore.SetWasRunning(true)
	if probe, skip := coreProbe(dir); probe == nil || skip != "" {
		t.Fatalf("probe %v skip %q", probe != nil, skip)
	}
	if _, skip := coreProbe(""); skip != "no state dir" {
		t.Fatal(skip)
	}
}

func TestUpdateRollsBack(t *testing.T) {
	host, target := newFakeUpdateHost(t, []byte("new core"), "1.14.3-lx.16")
	host.running = nil // never comes up
	code, err := runUpdate(host.env(target), UpdateOptions{})
	if code != UpdateExitRolledBack || err == nil {
		t.Fatalf("code %d err %v", code, err)
	}
	if readTarget(t, target) != "old core" {
		t.Fatal("the old binary must be back")
	}
	if _, err := os.Stat(target + ".old"); !os.IsNotExist(err) {
		t.Fatal(".old must be renamed back, not left")
	}
	restarts := 0
	for _, call := range host.calls {
		if strings.HasSuffix(call, " restart") {
			restarts++
		}
	}
	if restarts != 2 {
		t.Fatalf("restart must run again after the rollback, got %d", restarts)
	}
	if !strings.Contains(host.out.String(), "skipping check") {
		t.Fatal("no state dir: check must be skipped with a line", host.out.String())
	}
}

func TestUpdateRestartFailureKeepsNewBinary(t *testing.T) {
	host, target := newFakeUpdateHost(t, []byte("new core"), "1.14.3-lx.16")
	host.runFails["systemctl restart custom"] = "Unit custom.service not found"
	env := host.env(target)
	env.initSystem = "systemd"
	code, err := runUpdate(env, UpdateOptions{Service: "custom"})
	if err != nil || code != UpdateExitOK || readTarget(t, target) != "new core" {
		t.Fatalf("code %d err %v content %q", code, err, readTarget(t, target))
	}
	if !strings.Contains(host.out.String(), "restart the service yourself") {
		t.Fatal(host.out.String())
	}
	for _, call := range host.calls {
		if strings.Contains(call, "is-active") {
			t.Fatal("no health probe after a failed restart")
		}
	}
}

func TestUpdateNoRestartAndUnknownInit(t *testing.T) {
	for _, variant := range []struct {
		name string
		init string
		opts UpdateOptions
	}{{"no-restart", "procd", UpdateOptions{NoRestart: true}}, {"unknown init", "", UpdateOptions{}}} {
		host, target := newFakeUpdateHost(t, []byte("new core"), "1.14.3-lx.16")
		env := host.env(target)
		env.initSystem = variant.init
		code, err := runUpdate(env, variant.opts)
		if err != nil || code != UpdateExitOK || readTarget(t, target) != "new core" {
			t.Fatalf("%s: code %d err %v", variant.name, code, err)
		}
		for _, call := range host.calls {
			if strings.Contains(call, "restart") || strings.Contains(call, "running") {
				t.Fatalf("%s: init must not be touched, got %s", variant.name, call)
			}
		}
	}
}

func TestUpdateDryRunUpToDateAndNewer(t *testing.T) {
	host, target := newFakeUpdateHost(t, []byte("new core"), "1.14.3-lx.16")
	code, err := runUpdate(host.env(target), UpdateOptions{DryRun: true})
	if err != nil || code != UpdateExitOK || readTarget(t, target) != "old core" || len(host.calls) != 0 {
		t.Fatalf("dry run: code %d err %v calls %v", code, err, host.calls)
	}
	if !strings.Contains(host.out.String(), "would download sing-box-1.14.3-lx.16-linux-arm64.tar.gz") {
		t.Fatal(host.out.String())
	}

	host, target = newFakeUpdateHost(t, []byte("same"), "1.14.3-lx.15")
	if code, err := runUpdate(host.env(target), UpdateOptions{}); err != nil || code != UpdateExitOK || !strings.Contains(host.out.String(), "already up to date") {
		t.Fatalf("up to date: code %d err %v\n%s", code, err, host.out.String())
	}

	host, target = newFakeUpdateHost(t, []byte("older"), "1.14.3-lx.14")
	if code, err := runUpdate(host.env(target), UpdateOptions{}); err == nil || code != UpdateExitFailed || readTarget(t, target) != "old core" {
		t.Fatalf("downgrade: code %d err %v", code, err)
	}
}

func TestUpdatePrereleaseAndGuards(t *testing.T) {
	host, target := newFakeUpdateHost(t, []byte("rc core"), "1.14.3-lx.17-rc.1")
	host.running = []bool{true, true}
	if code, err := runUpdate(host.env(target), UpdateOptions{Prerelease: true}); err != nil || code != UpdateExitOK || readTarget(t, target) != "rc core" {
		t.Fatalf("prerelease: code %d err %v\n%s", code, err, host.out.String())
	}

	host, target = newFakeUpdateHost(t, []byte("x"), "1.14.3-lx.16")
	env := host.env(target)
	env.goos = "windows"
	if code, err := runUpdate(env, UpdateOptions{}); err == nil || code != UpdateExitFailed {
		t.Fatal("windows must refuse")
	}
	env = host.env(target)
	env.euid = 501
	if code, err := runUpdate(env, UpdateOptions{}); err == nil || code != UpdateExitFailed {
		t.Fatal("non-root must refuse")
	}
	env = host.env(target)
	env.freeBytes = func(string) (uint64, error) { return 1, nil }
	if code, err := runUpdate(env, UpdateOptions{}); err == nil || code != UpdateExitFailed || !strings.Contains(err.Error(), "KiB free") {
		t.Fatalf("no space: %d %v", code, err)
	}
	env = host.env(target)
	env.platform = "linux-amd64"
	if code, err := runUpdate(env, UpdateOptions{}); err == nil || code != UpdateExitFailed || !strings.Contains(err.Error(), "no asset") {
		t.Fatalf("missing asset: %d %v", code, err)
	}
	if readTarget(t, target) != "old core" {
		t.Fatal("guards must change nothing")
	}
}

// TestUpdateKeepsUPXFlavour: a packed binary updates to the packed copy of
// the release; a release without one falls back to the plain binary.
func TestUpdateKeepsUPXFlavour(t *testing.T) {
	host, target := newFakeUpdateHost(t, []byte("plain core"), "1.14.3-lx.16")
	packed, packedSum := makeArchive(t, []byte("packed core"), false)
	upxName := "sing-box-1.14.3-lx.16-linux-arm64.upx.tar.gz"
	sumsURL := "https://github.com/Leadaxe/sing-box-lx/releases/latest/download/SHA256SUMS"
	plainSums := string(host.urls[sumsURL])
	host.urls[sumsURL] = []byte(packedSum + "  " + upxName + "\n" + plainSums)
	host.urls["https://github.com/Leadaxe/sing-box-lx/releases/download/v1.14.3-lx.16/"+upxName] = packed
	host.running = []bool{true, true}
	env := host.env(target)
	env.packed = true
	if code, err := runUpdate(env, UpdateOptions{}); err != nil || code != UpdateExitOK || readTarget(t, target) != "packed core" {
		t.Fatalf("packed: code %d err %v\n%s", code, err, host.out.String())
	}
	if !strings.Contains(host.out.String(), "(linux-arm64, UPX-packed)") {
		t.Fatal(host.out.String())
	}

	host, target = newFakeUpdateHost(t, []byte("plain core"), "1.14.3-lx.16")
	host.running = []bool{true, true}
	env = host.env(target)
	env.packed = true
	if code, err := runUpdate(env, UpdateOptions{}); err != nil || code != UpdateExitOK || readTarget(t, target) != "plain core" {
		t.Fatalf("fallback: code %d err %v\n%s", code, err, host.out.String())
	}
	if !strings.Contains(host.out.String(), "falling back to the plain binary") {
		t.Fatal(host.out.String())
	}
}

// TestUpdateRoomForTheNewBinary: the running binary passes the early check,
// but the new one is larger (a packed core replaced by the plain one) — its
// tar header stops the update before the write, and with no room in the temp
// directory either the low-space flow refuses too: the old binary stays.
func TestUpdateRoomForTheNewBinary(t *testing.T) {
	host, target := newFakeUpdateHost(t, bytes.Repeat([]byte("x"), 64<<10), "1.14.3-lx.16")
	env := host.env(target)
	env.freeBytes = func(string) (uint64, error) { return 16 << 10, nil }
	code, err := runUpdate(env, UpdateOptions{})
	if err == nil || code != UpdateExitFailed || !strings.Contains(err.Error(), "low-space mode needs 70 KiB free") {
		t.Fatalf("code %d err %v\n%s", code, err, host.out.String())
	}
	if readTarget(t, target) != "old core" {
		t.Fatal("the old binary must stay")
	}
	if _, err := os.Stat(target + ".new"); !os.IsNotExist(err) {
		t.Fatal("nothing may be left beside the binary")
	}
}

func TestServiceCommands(t *testing.T) {
	if restart, running, ok := serviceCommands("procd", "sing-box-lxd"); !ok || restart[0] != "/etc/init.d/sing-box-lxd" || running[1] != "running" {
		t.Fatalf("procd: %v %v %v", restart, running, ok)
	}
	if restart, _, ok := serviceCommands("systemd", "x"); !ok || strings.Join(restart, " ") != "systemctl restart x" {
		t.Fatalf("systemd: %v", restart)
	}
	if restart, running, ok := serviceCommands("launchd", "system/x"); !ok || strings.Join(restart, " ") != "launchctl kickstart -k system/x" || strings.Join(running, " ") != "launchctl print system/x" {
		t.Fatalf("launchd: %v %v %v", restart, running, ok)
	}
	if _, _, ok := serviceCommands("scm", "x"); ok {
		t.Fatal("the SCM is not driven here")
	}
}

// TestDownloadProgress: the archive's bytes are reported at most once per
// progressInterval, with the total when the server gave one.
func TestDownloadProgress(t *testing.T) {
	var out bytes.Buffer
	clock := time.Unix(0, 0)
	env := updateEnv{out: &out, now: func() time.Time { return clock }}
	payload := bytes.Repeat([]byte("x"), 3<<20)
	reader := env.progress(bytes.NewReader(payload), "core.tar.gz", int64(len(payload)))
	chunk := make([]byte, 1<<20)
	// Same tick: silent.
	if _, err := reader.Read(chunk); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("no line within one tick, got %q", out.String())
	}
	clock = clock.Add(progressInterval)
	if _, err := reader.Read(chunk); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "update: downloading core.tar.gz: 2.0 / 3.0 MiB (66%)\n" {
		t.Fatalf("progress line = %q", got)
	}
	// Half a tick later: still silent.
	clock = clock.Add(progressInterval / 2)
	if _, err := reader.Read(chunk); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("one line per tick, got %q", out.String())
	}
	// Unknown total: bytes only.
	if got := formatProgress(1536<<10, -1); got != "1.5 MiB" {
		t.Fatalf("unknown total = %q", got)
	}
}

// TestUpdateDurableOrder: the new binary is on the disk before the rename
// makes it the binary, and the rename is on the disk before the service
// restarts and the old copy goes (SPEC 129 §2.2 step 6).
func TestUpdateDurableOrder(t *testing.T) {
	host, target := newFakeUpdateHost(t, []byte("new core"), "1.14.3-lx.16")
	host.running = []bool{true, true}
	env := host.env(target)
	var steps []string
	state := func() string {
		old := "no old"
		if _, err := os.Stat(target + ".old"); err == nil {
			old = "old kept"
		}
		return readTarget(t, target) + ", " + old
	}
	env.syncFile = func(path string) error {
		if path != target+".new" || readTarget(t, path) != "new core" {
			t.Errorf("synced %s", path)
		}
		steps = append(steps, "file: "+state())
		return nil
	}
	env.syncDir = func(dir string) {
		if dir != filepath.Dir(target) {
			t.Errorf("synced directory %s", dir)
		}
		steps = append(steps, "dir: "+state())
	}
	run := env.run
	env.run = func(name string, args ...string) (string, error) {
		if len(args) == 1 && args[0] == "restart" {
			steps = append(steps, "restart: "+state())
		}
		return run(name, args...)
	}
	if code, err := runUpdate(env, UpdateOptions{}); code != UpdateExitOK || err != nil {
		t.Fatalf("code %d err %v", code, err)
	}
	want := []string{"file: old core, no old", "dir: old core, old kept", "dir: new core, old kept", "restart: new core, old kept"}
	if strings.Join(steps, "\n") != strings.Join(want, "\n") {
		t.Fatalf("steps:\n%s\nwant:\n%s", strings.Join(steps, "\n"), strings.Join(want, "\n"))
	}
}

// TestUpdateDiskFailureChangesNothing: a new binary that did not reach the
// disk does not replace the old one.
func TestUpdateDiskFailureChangesNothing(t *testing.T) {
	host, target := newFakeUpdateHost(t, []byte("new core"), "1.14.3-lx.16")
	env := host.env(target)
	env.syncFile = func(string) error { return E.New("I/O error") }
	code, err := runUpdate(env, UpdateOptions{})
	if code != UpdateExitFailed || err == nil || readTarget(t, target) != "old core" {
		t.Fatalf("code %d err %v", code, err)
	}
	if _, err := os.Stat(target + ".new"); !os.IsNotExist(err) {
		t.Fatal("leftover .new")
	}
}

// TestCreateBinaryNotExecutable: the file cannot be run before the sum
// matched, and a file changed after it was written is refused.
func TestCreateBinaryNotExecutable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sing-box.new")
	sum, err := createBinary(path, strings.NewReader("new core"))
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v before the check", info.Mode())
	}
	if err = os.WriteFile(path, []byte("evil core"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = makeExecutable(path, sum); err == nil {
		t.Fatal("a changed file must be refused")
	}
}

// TestUpdateStateDir: the flag, then the daemon's LXD_STATE_DIR, before the
// installed service's default (SPEC 129 §2.1).
func TestUpdateStateDir(t *testing.T) {
	t.Setenv("LXD_STATE_DIR", "/mnt/usb/lxd")
	if got := UpdateStateDir("lxd-state", false); got != "/mnt/usb/lxd" {
		t.Fatalf("started by the daemon: %q", got)
	}
	if got := UpdateStateDir("/other", true); got != "/other" {
		t.Fatalf("--state-dir: %q", got)
	}
}

// TestUpdateWithoutStateRefuses: an update whose core cannot be checked
// changes nothing; --no-restart is the way past, a dry run only says so.
func TestUpdateWithoutStateRefuses(t *testing.T) {
	stateDir := t.TempDir()
	missing := filepath.Join(stateDir, "missing")
	for _, dir := range []string{"", missing} {
		if err := checkUpdateStateDir(dir); err == nil || !strings.Contains(err.Error(), "--state-dir") {
			t.Fatalf("%q: %v", dir, err)
		}
	}
	if probe, _ := coreProbe(missing); probe != nil || fileExists(missing) {
		t.Fatal("the probe must not create the state directory")
	}
	if err := os.WriteFile(filepath.Join(stateDir, daemonConfigFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkUpdateStateDir(stateDir); err == nil {
		t.Fatal("a broken daemon.json must be refused")
	}
	if err := os.WriteFile(filepath.Join(stateDir, daemonConfigFile), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkUpdateStateDir(stateDir); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		options UpdateOptions
		code    int
		binary  string
	}{
		{UpdateOptions{}, UpdateExitFailed, "old core"},
		{UpdateOptions{LowSpace: true}, UpdateExitFailed, "old core"},
		{UpdateOptions{DryRun: true}, UpdateExitOK, "old core"},
		{UpdateOptions{NoRestart: true}, UpdateExitOK, "new core"},
	} {
		host, target := newFakeUpdateHost(t, []byte("new core"), "1.14.3-lx.16")
		env := host.env(target)
		env.stateErr = checkUpdateStateDir("")
		code, err := runUpdate(env, test.options)
		if code != test.code || readTarget(t, target) != test.binary {
			t.Fatalf("%+v: code %d err %v, binary %s", test.options, code, err, readTarget(t, target))
		}
		if test.options.DryRun && !strings.Contains(host.out.String(), "the update would refuse") {
			t.Fatal(host.out.String())
		}
	}
}

// TestUpdateServiceWithoutDaemonConfig: a daemon started with flags alone has
// no daemon.json and listens on its defaults; the update takes the same, checks
// the core there and rolls back when it did not start.
func TestUpdateServiceWithoutDaemonConfig(t *testing.T) {
	stateDir := t.TempDir()
	if err := checkUpdateStateDir(stateDir); err != nil {
		t.Fatal(err)
	}
	client, skip := probeClient(stateDir)
	if client == nil || client.base != "http://"+DefaultListen || client.secret != "" {
		t.Fatalf("probe %+v, skip %q", client, skip)
	}
	// daemon.json without a listen address: the default one too.
	if err := os.WriteFile(filepath.Join(stateDir, daemonConfigFile), []byte(`{"api": {"secret": "s"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if client, skip = probeClient(stateDir); client == nil || client.base != "http://"+DefaultListen || client.secret != "s" {
		t.Fatalf("probe %+v, skip %q", client, skip)
	}
	if err := os.Remove(filepath.Join(stateDir, daemonConfigFile)); err != nil {
		t.Fatal(err)
	}
	for status, want := range map[string]struct {
		code   int
		binary string
	}{"started": {UpdateExitOK, "new core"}, "fatal": {UpdateExitRolledBack, "old core"}} {
		host, target := newFakeUpdateHost(t, []byte("new core"), "1.14.3-lx.16")
		host.running = []bool{true, true}
		env := host.env(target)
		env.stateErr = checkUpdateStateDir(stateDir)
		env.coreStatus = func() (CoreStatus, error) { return CoreStatus{Status: status, LastError: "no tun"}, nil }
		if code, err := runUpdate(env, UpdateOptions{StateDir: stateDir}); code != want.code || readTarget(t, target) != want.binary {
			t.Fatalf("%s: code %d err %v\n%s", status, code, err, host.out.String())
		}
	}
}

// TestUpdateLines: the latest stable release is taken whatever its line; with
// --prerelease the newest of it and the releases of the running version's own
// line, never an rc of another one (SPEC 129 §2.2 step 2).
func TestUpdateLines(t *testing.T) {
	const list = `[
		{"tag_name":"v1.15.0-lx.1-rc.9","prerelease":true},
		{"tag_name":"not-a-version","prerelease":false},
		{"tag_name":"v1.14.3-lx.16-rc.2","prerelease":true},
		{"tag_name":"v1.14.3-lx.17-rc.1","prerelease":true},
		{"tag_name":"v1.14.3-lx.16","prerelease":false},
		{"tag_name":"v1.14.3-lx.15","prerelease":false}]`
	for _, test := range []struct {
		name, installed, latest string
		prerelease              bool
		code                    int
		binary, output          string
	}{
		{"stable of the line", "1.14.3-lx.15", "1.14.3-lx.16", false, UpdateExitOK, "1.14.3-lx.16", ""},
		{"stable of the next line", "1.14.3-lx.16", "1.15.0-lx.1", false, UpdateExitOK, "1.15.0-lx.1", ""},
		{"rc of the line, not the newer rc of the next", "1.14.3-lx.15", "1.14.3-lx.16", true, UpdateExitOK, "1.14.3-lx.17-rc.1", ""},
		{"only the next line has a newer rc", "1.14.3-lx.17-rc.1", "1.14.3-lx.16", true, UpdateExitOK, "old core", "already up to date"},
		{"stable of the next line is newer than the rc", "1.14.3-lx.15", "1.15.0-lx.1", true, UpdateExitOK, "1.15.0-lx.1", ""},
		{"rc line", "1.15.0-lx.1-rc.8", "1.14.3-lx.16", true, UpdateExitOK, "1.15.0-lx.1-rc.9", ""},
		{"rc line without --prerelease", "1.15.0-lx.1-rc.8", "1.14.3-lx.16", false, UpdateExitFailed, "old core", "is newer than 1.14.3-lx.16 (pre-release builds: --prerelease)"},
		{"not a release build", "unknown", "1.14.3-lx.16", true, UpdateExitOK, "1.14.3-lx.16", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			host, target := newFakeUpdateHost(t, []byte("x"), "1.14.3-lx.16")
			host.running = []bool{true, true}
			for _, version := range []string{"1.15.0-lx.1", "1.15.0-lx.1-rc.9", "1.14.3-lx.17-rc.1", "1.14.3-lx.16"} {
				archive, sum := makeArchive(t, []byte(version), false)
				name := "sing-box-" + version + "-linux-arm64.tar.gz"
				base := "https://github.com/Leadaxe/sing-box-lx/releases/download/v" + version + "/"
				host.urls[base+"SHA256SUMS"], host.urls[base+name] = []byte(sum+"  "+name+"\n"), archive
				if version == test.latest {
					host.urls["https://github.com/Leadaxe/sing-box-lx/releases/latest/download/SHA256SUMS"] = host.urls[base+"SHA256SUMS"]
				}
			}
			env := host.env(target)
			env.version = test.installed
			fetch := env.fetch
			env.fetch = func(url string) (io.ReadCloser, int64, error) {
				if strings.HasPrefix(url, "https://api.github.com/repos/Leadaxe/sing-box-lx/releases?") {
					return io.NopCloser(strings.NewReader(list)), -1, nil
				}
				return fetch(url)
			}
			code, err := runUpdate(env, UpdateOptions{Prerelease: test.prerelease})
			output := host.out.String()
			if err != nil {
				output += err.Error()
			}
			if code != test.code || readTarget(t, target) != test.binary || !strings.Contains(output, test.output) {
				t.Fatalf("code %d, binary %q\n%s", code, readTarget(t, target), output)
			}
		})
	}
}
