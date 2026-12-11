//go:build with_lxd && unix

package lxd

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// The tests of SPEC 183 without root make a folder untrusted by its mode
// (0777, writable by others): the walk is the same for another owner, which
// the root test at the end covers. Names carry "Trust" so the sudo step of
// lx-ci runs them as root too.

// resolvedTempDir is t.TempDir with links resolved (macOS /var), as the
// texts name it.
func resolvedTempDir(t *testing.T) string {
	t.Helper()
	path, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// untrustedFolder is a folder writable by others, not sticky.
func untrustedFolder(t *testing.T) string {
	t.Helper()
	folder := filepath.Join(resolvedTempDir(t), "open")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(folder, 0o777); err != nil {
		t.Fatal(err)
	}
	return folder
}

func fixFolder(t *testing.T, folder string) {
	t.Helper()
	if err := os.Chmod(folder, 0o700); err != nil {
		t.Fatal(err)
	}
}

func adminCall(t *testing.T, server *httptest.Server, method string, path string, body string) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	return response.StatusCode, decoded
}

func pathProblems(t *testing.T, server *httptest.Server) []any {
	t.Helper()
	status, info := adminCall(t, server, http.MethodGet, "/admin/info", "")
	if status != http.StatusOK {
		t.Fatalf("info: %d", status)
	}
	problems, ok := info["path_problems"].([]any)
	if !ok {
		t.Fatalf("path_problems: %#v", info["path_problems"])
	}
	return problems
}

// The gate keeps one entry per function and forgets it once it passes.
func TestTrustGateEntries(t *testing.T) {
	gate := &pathGate{}
	problem := &pathProblem{kind: problemOwner, path: "/srv", owner: "root", text: "/srv belongs to uid 1000 (alice), mode 0755"}
	gate.record(gateCoreDir, "/srv/core", problem, "")
	gate.record(gateCoreDir, "/srv/core", problem, "")
	if list := gate.list(); len(list) != 1 || list[0]["off"] != "the core does not start" || list[0]["problem"] != problem.text {
		t.Fatalf("%v", list)
	}
	if text := gate.unavailable(gateCoreDir); text != "core.dir /srv/core: /srv belongs to uid 1000 (alice), mode 0755; the core does not start" {
		t.Fatal(text)
	}
	want := "lxd: core.dir /srv/core: /srv belongs to uid 1000 (alice), mode 0755; the core does not start. Give /srv to root (chown root /srv) or set another core.dir"
	if text := gateWarning(gateCoreDir, "/srv/core", problem, gateOffText[gateCoreDir]); text != want {
		t.Fatal(text)
	}
	gate.record(gateCoreDir, "/srv/core", nil, "")
	if list := gate.list(); len(list) != 0 || gate.unavailable(gateCoreDir) != "" {
		t.Fatalf("%v", list)
	}
	var none *pathGate
	if list := none.list(); list == nil || len(list) != 0 {
		t.Fatal("nil gate lists nothing")
	}
}

// core.dir that is not trusted: apply, start and rollback answer 503, the
// instance and the store stay untouched, nothing is created in the folder;
// fixed, the next apply starts the core (SPEC 183 §4.6).
func TestTrustCoreDirUntrusted(t *testing.T) {
	service := &fakeReloader{}
	control := newTestController(t, service, nil)
	control.paths = &pathGate{}
	if result := control.Apply(context.Background(), `{"v": 1}`); result.Outcome != applyApplied {
		t.Fatal(result.Err)
	}
	folder := untrustedFolder(t)
	control.infoCoreDir = filepath.Join(folder, "core")
	// The process did not enter core.dir at start (EnterCoreDir).
	start := resolvedTempDir(t)
	t.Chdir(start)
	control.coreDirPending = true
	server := httptest.NewServer(control.adminHandler(""))
	defer server.Close()
	calls := len(service.calls)

	status, body := adminCall(t, server, http.MethodPost, "/admin/apply", `{"v": 2}`)
	if status != http.StatusServiceUnavailable || body["applied"] != false || !strings.Contains(body["error"].(string), "core.dir "+control.infoCoreDir+": "+folder+" is ") {
		t.Fatalf("apply: %d %v", status, body)
	}
	if !strings.HasSuffix(body["error"].(string), "writable by others; the core does not start") {
		t.Fatalf("apply: %v", body)
	}
	status, body = adminCall(t, server, http.MethodPost, "/admin/start", "")
	if status != http.StatusServiceUnavailable || body["started"] != false {
		t.Fatalf("start: %d %v", status, body)
	}
	status, body = adminCall(t, server, http.MethodPost, "/admin/rollback", "")
	if status != http.StatusServiceUnavailable || body["applied"] != false {
		t.Fatalf("rollback: %d %v", status, body)
	}
	if len(service.calls) != calls {
		t.Fatal("the instance was touched")
	}
	if _, pending := control.store.PendingSHA(); pending {
		t.Fatal("staged")
	}
	if lastGood, _, _ := control.store.LoadLastGood(); lastGood != `{"v": 1}` {
		t.Fatal("last-good changed: ", lastGood)
	}
	if _, err := os.Lstat(control.infoCoreDir); err == nil {
		t.Fatal("created in an untrusted folder")
	}
	if working, _ := os.Getwd(); working != start {
		t.Fatal("entered an untrusted core.dir: ", working)
	}
	if problems := pathProblems(t, server); len(problems) != 1 || problems[0].(map[string]any)["key"] != "core.dir" {
		t.Fatalf("%v", problems)
	}

	fixFolder(t, folder)
	status, body = adminCall(t, server, http.MethodPost, "/admin/apply", `{"v": 2}`)
	if status != http.StatusOK {
		t.Fatalf("after the fix: %d %v", status, body)
	}
	if info, err := os.Stat(control.infoCoreDir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("core.dir not created 0700: %v", err)
	}
	if working, _ := os.Getwd(); working != control.infoCoreDir || control.coreDirPending {
		t.Fatal("core.dir not entered after the fix: ", working)
	}
	if problems := pathProblems(t, server); len(problems) != 0 {
		t.Fatalf("%v", problems)
	}
}

// The boot does not start the core over an untrusted core.dir and records
// the reason as the core's error.
func TestTrustCoreDirBoot(t *testing.T) {
	service := &fakeReloader{}
	control := newTestController(t, service, nil)
	control.paths = &pathGate{}
	control.infoCoreDir = filepath.Join(untrustedFolder(t), "core")
	if err := control.store.SaveLastGood(`{"v": 1}`); err != nil {
		t.Fatal(err)
	}
	control.applyAccess.Lock()
	bootstrap(context.Background(), control, control.store, Options{})
	control.applyAccess.Unlock()
	if len(service.calls) != 0 {
		t.Fatal("the core started")
	}
	control.stateAccess.Lock()
	fatal := control.lastError
	control.stateAccess.Unlock()
	if !strings.Contains(fatal, "the core does not start") {
		t.Fatalf("fatal: %q", fatal)
	}
}

// resources.dir that is not trusted: every route answers 503, the kept
// copies are left alone; fixed, the routes work without a restart.
func TestTrustResourcesUntrusted(t *testing.T) {
	control := newTestController(t, &fakeReloader{}, nil)
	control.paths = &pathGate{}
	folder := untrustedFolder(t)
	control.resources = &resourceStore{dir: filepath.Join(folder, "resources")}
	control.infoResourcesDir = control.resources.dir
	server := httptest.NewServer(control.adminHandler(""))
	defer server.Close()
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/admin/resources"},
		{http.MethodPut, "/admin/resources/a.srs"},
		{http.MethodGet, "/admin/resources/a.srs"},
		{http.MethodGet, "/admin/resources/a.srs/content"},
		{http.MethodDelete, "/admin/resources/a.srs"},
	} {
		status, body := adminCall(t, server, route.method, route.path, "x")
		if status != http.StatusServiceUnavailable || !strings.Contains(body["error"].(string), "; rule sets cannot be uploaded, read or deleted through the API") {
			t.Fatalf("%s %s: %d %v", route.method, route.path, status, body)
		}
	}
	if control.revertReplacedResources() != 0 {
		t.Fatal("reverted")
	}
	control.confirmReplacedResources()
	if _, err := os.Lstat(control.resources.dir); err == nil {
		t.Fatal("created in an untrusted folder")
	}
	fixFolder(t, folder)
	if status, body := adminCall(t, server, http.MethodGet, "/admin/resources", ""); status != http.StatusOK {
		t.Fatalf("after the fix: %d %v", status, body)
	}
}

// tailscale.dir that is not trusted: nothing is deleted, by the collection
// or on request, and the nodes' folders are not created in it; the expired
// directory goes on the first pass after the fix (SPEC 183 §4.3).
func TestTrustTailscaleZoneUntrusted(t *testing.T) {
	g := newGCTest(t)
	name := tailscaleNodeName("a")
	g.apply(tsNode("a"))
	g.mkdir(name)
	g.pass()
	g.apply()
	parent := filepath.Dir(g.root)
	if err := os.Chmod(parent, 0o777); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o700) })
	g.elapsed = 7 * gcDay
	g.pass()
	if !g.exists(name) {
		t.Fatal("deleted in an untrusted zone")
	}
	server := httptest.NewServer(g.control.adminHandler(""))
	defer server.Close()
	if status, body := adminCall(t, server, http.MethodDelete, "/admin/tailscale-state/"+name, ""); status != http.StatusServiceUnavailable ||
		!strings.Contains(body["error"].(string), "; unused Tailscale state is not cleaned up") {
		t.Fatalf("delete by name: %d %v", status, body)
	}
	if status, _ := adminCall(t, server, http.MethodDelete, "/admin/tailscale-state?tag=a", ""); status != http.StatusServiceUnavailable {
		t.Fatalf("delete by tag: %d", status)
	}
	g.apply(tsNode("b"))
	if g.exists(tailscaleNodeName("b")) {
		t.Fatal("a node's folder created in an untrusted zone")
	}
	g.apply()
	if err := os.Chmod(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	g.pass()
	if g.exists(name) {
		t.Fatal("kept after the fix")
	}
}

// The core's log in an untrusted folder leaves the core's copy; the file
// a link points to is not touched (SPEC 183 §4.1).
func TestTrustCoreLogUntrustedFolder(t *testing.T) {
	folder := untrustedFolder(t)
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(folder, "core.log")
	if err := os.Symlink(target, logPath); err != nil {
		t.Fatal(err)
	}
	control := newTestController(t, &fakeReloader{}, nil)
	control.paths = &pathGate{}
	control.workDir = t.TempDir()
	content := `{"log": {"level": "info", "output": "` + logPath + `"}, "outbounds": []}`
	coreText, err := control.startContent(content)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(coreText, `"output": ""`) || strings.Contains(coreText, logPath) {
		t.Fatalf("core copy: %s", coreText)
	}
	if control.coreLogPath(content) != "" {
		t.Fatal("rotation follows the removed file")
	}
	if problems := control.paths.list(); len(problems) != 1 || problems[0]["key"] != "core log" || problems[0]["off"] != "the core's log goes to the daemon's log" {
		t.Fatalf("%v", problems)
	}
	if err = copyAndTruncate(logPath, 1); err == nil {
		t.Fatal("rotated through a link")
	}
	if data, _ := os.ReadFile(target); string(data) != "keep" {
		t.Fatal("target touched")
	}
	// The text the client sent is not edited.
	if strings.Contains(content, `"output": ""`) {
		t.Fatal("client text edited")
	}
}

// A file directly in a sticky folder: missing — created 0600 before the
// core; a hard link and a FIFO — refused (SPEC 183 §2.3).
func TestTrustCoreLogStickyFolder(t *testing.T) {
	old := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(old) })
	sticky := filepath.Join(resolvedTempDir(t), "tmp")
	if err := os.Mkdir(sticky, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sticky, os.ModeSticky|0o777); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(sticky, "core.log")
	if _, problem := checkLogFile(logPath, false); problem != nil {
		t.Fatal("missing file refused: ", problem)
	}
	if _, err := os.Lstat(logPath); err == nil {
		t.Fatal("created by the check")
	}
	if _, problem := checkLogFile(logPath, true); problem != nil {
		t.Fatal(problem)
	}
	if info, err := os.Lstat(logPath); err != nil || info.Mode().Perm() != 0o600 || !info.Mode().IsRegular() {
		t.Fatalf("created: %v %v", info, err)
	}
	other := filepath.Join(sticky, "other")
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	hardLink := filepath.Join(sticky, "hard.log")
	if err := os.Link(other, hardLink); err != nil {
		t.Fatal(err)
	}
	if _, problem := checkLogFile(hardLink, true); problem == nil || problem.text != hardLink+" has 2 links" ||
		problem.advice("set log.output elsewhere") != "Remove "+hardLink+" or set log.output elsewhere" {
		t.Fatalf("hard link: %v", problem)
	}
	fifo := filepath.Join(sticky, "fifo.log")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, problem := checkLogFile(fifo, true); problem == nil || problem.text != fifo+" is not a regular file" {
		t.Fatalf("fifo: %v", problem)
	}
	// The sticky folder may not be a daemon's folder itself.
	if _, problem := trustedDir(sticky, daemonTrustRule()); problem == nil {
		t.Fatal("sticky folder trusted as a folder")
	}
}

// A config without Tailscale endpoints gets the edit too, and the
// rotation stops, with one WARN, once the folder turns bad.
func TestTrustCoreLogRotationStops(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "logs")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(folder, "core.log")
	control := newTestController(t, &fakeReloader{}, nil)
	control.paths = &pathGate{}
	content := `{"log": {"output": "` + logPath + `"}}`
	if coreText, err := control.startContent(content); err != nil || coreText != content {
		t.Fatalf("%v %s", err, coreText)
	}
	if info, err := os.Lstat(logPath); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal("not created before the core: ", err)
	}
	rotator := newCoreLogRotator("", 1, 1, 0)
	rotator.follow(logPath)
	if err := os.WriteFile(logPath, make([]byte, 2<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(folder, 0o777); err != nil {
		t.Fatal(err)
	}
	rotator.checkOnce()
	rotator.checkOnce()
	if _, err := os.Lstat(logPath + ".1"); err == nil {
		t.Fatal("rotated in an untrusted folder")
	}
	if !rotator.warned {
		t.Fatal("no WARN")
	}
	fixFolder(t, folder)
	rotator.checkOnce()
	if _, err := os.Lstat(logPath + ".1"); err != nil {
		t.Fatal("not rotated after the fix")
	}
}

// The daemon's log: a file in an untrusted folder is not taken over, a
// folder that turns bad stops the rotation (SPEC 183 §4.2).
func TestTrustDaemonLog(t *testing.T) {
	folder := untrustedFolder(t)
	rotator := newLogRotator(filepath.Join(folder, "lxd.log"), 1, 1, 0)
	rotator.redirect = func(*os.File) error { return nil }
	if err := rotator.Start(); err == nil {
		rotator.Stop()
		t.Fatal("taken over in an untrusted folder")
	}
	if _, err := os.Lstat(filepath.Join(folder, "lxd.log")); err == nil {
		t.Fatal("file created")
	}
	good := filepath.Join(t.TempDir(), "logs")
	path := filepath.Join(good, "lxd.log")
	rotator = newLogRotator(path, 1, 1, 0)
	rotator.redirect = func(*os.File) error { return nil }
	if err := rotator.Start(); err != nil {
		t.Fatal(err)
	}
	rotator.Stop()
	if info, err := os.Stat(good); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatal("folder not created 0700")
	}
	if err := os.WriteFile(path, make([]byte, 2<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(good, 0o777); err != nil {
		t.Fatal(err)
	}
	rotator.checkOnce()
	if _, err := os.Lstat(path + ".1"); err == nil || !rotator.warned {
		t.Fatal("rotated in a folder that turned bad")
	}
	fixFolder(t, good)
}

// Which file the daemon takes over: daemon.log.file, the default file of
// macOS and Windows, or none (SPEC 183 §4.2).
func TestTrustDaemonLogChoice(t *testing.T) {
	bad := filepath.Join(untrustedFolder(t), "lxd.log")
	fallback := filepath.Join(resolvedTempDir(t), "support", "lxd.log")
	taken := chooseDaemonLog(bad, "")
	if taken.path != "" || taken.problem == nil || taken.off != "the daemon writes no log file, its lines go to the system log" {
		t.Fatalf("%+v", taken)
	}
	taken = chooseDaemonLog(bad, fallback)
	if taken.path != fallback || taken.off != "the daemon writes its log to "+fallback {
		t.Fatalf("%+v", taken)
	}
	if info, err := os.Lstat(fallback); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal("the default file not created 0600: ", err)
	}
	if want := "lxd: daemon.log.file " + bad + ": " + filepath.Dir(bad) + " is "; !strings.HasPrefix(gateWarning(gateDaemonLog, bad, taken.problem, taken.off), want) {
		t.Fatal(gateWarning(gateDaemonLog, bad, taken.problem, taken.off))
	}
	good := filepath.Join(resolvedTempDir(t), "lxd.log")
	if taken = chooseDaemonLog(good, fallback); taken.path != good || taken.problem != nil {
		t.Fatalf("%+v", taken)
	}
	// What Run makes of it: no file, log_path "", the entry of path_problems.
	setDaemonLogTaken(chooseDaemonLog(bad, ""))
	daemonLog := takeDaemonLogTaken()
	gate := &pathGate{}
	gate.recordQuiet(gateDaemonLog, daemonLog.configured, daemonLog.problem, daemonLog.off)
	if list := gate.list(); daemonLog.path != "" || len(list) != 1 || list[0]["key"] != "daemon.log.file" {
		t.Fatalf("%+v %v", daemonLog, list)
	}
	if takeDaemonLogTaken().checked {
		t.Fatal("read twice")
	}
}

// A FIFO in dhcp_lease_files is skipped, without blocking.
func TestTrustLeaseFIFO(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "leases")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	if files := existingFiles([]string{fifo, "/dev/null"}); len(files) != 0 {
		t.Fatalf("%v", files)
	}
}

// Under root: a folder of another user is named with its owner, and a log
// file of another user in a sticky folder is refused.
func TestTrustOtherOwnerRoot(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
	folder := filepath.Join(resolvedTempDir(t), "alice")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(folder, 4242, 4242); err != nil {
		t.Fatal(err)
	}
	problem := checkDaemonFolder(filepath.Join(folder, "core"))
	if problem == nil || problem.text != folder+" belongs to uid 4242, mode 0755" ||
		problem.advice("set another core.dir") != "Give "+folder+" to root (chown root "+folder+") or set another core.dir" {
		t.Fatalf("%v", problem)
	}
	if _, err := os.Lstat(filepath.Join(folder, "core")); err == nil {
		t.Fatal("created in another user's folder")
	}
	sticky := filepath.Join(resolvedTempDir(t), "tmp")
	if err := os.Mkdir(sticky, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sticky, os.ModeSticky|0o777); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(sticky, "core.log")
	if err := os.WriteFile(logPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(logPath, 4242, 4242); err != nil {
		t.Fatal(err)
	}
	if _, problem = checkLogFile(logPath, true); problem == nil || problem.text != logPath+" belongs to uid 4242" {
		t.Fatalf("%v", problem)
	}
	link := filepath.Join(sticky, "link.log")
	if err := os.Symlink("/etc/passwd", link); err != nil {
		t.Fatal(err)
	}
	if err := os.Lchown(link, 4242, 4242); err != nil {
		t.Fatal(err)
	}
	if _, problem = checkLogFile(link, true); problem == nil || problem.text != link+" is a symbolic link owned by uid 4242" ||
		problem.advice("set log.output elsewhere") != "Remove "+link+" or set log.output elsewhere" {
		t.Fatalf("%v", problem)
	}
}

// Taildrop turned off at the start is listed in /admin/info.path_problems
// with what to do, and stays there until the service restarts.
func TestTaildropOffInPathProblems(t *testing.T) {
	control := newTestController(t, &fakeReloader{}, nil)
	control.paths = &pathGate{}
	owner := lookupTaildropOwner("0", taildropLookup{
		user:    func(string) (*user.User, error) { return nil, errors.New("none") },
		userID:  func(string) (*user.User, error) { return nil, errors.New("none") },
		group:   func(string) (*user.Group, error) { return nil, errors.New("none") },
		groupID: func(string) (*user.Group, error) { return nil, errors.New("none") },
	})
	if owner.off == "" {
		t.Fatal("uid 0 must turn Taildrop off")
	}
	root := taildropRoot{
		path:  "/tmp/sing-box-lxd/taildrop",
		owner: owner,
		off:   "lxd: tailscale.taildrop_dir /tmp/sing-box-lxd/taildrop: /tmp/sing-box-lxd belongs to uid 501 (alice), mode 0755; Taildrop is off on the nodes without taildrop_directory. Give /tmp/sing-box-lxd to root (chown root /tmp/sing-box-lxd) or set another tailscale.taildrop_dir",
	}
	control.paths.recordTaildrop(root)
	server := httptest.NewServer(control.adminHandler(""))
	defer server.Close()
	problems := pathProblems(t, server)
	if len(problems) != 2 {
		t.Fatalf("%v", problems)
	}
	dir := problems[0].(map[string]any)
	want := map[string]any{
		"key":     "tailscale.taildrop_dir",
		"path":    "/tmp/sing-box-lxd/taildrop",
		"problem": "/tmp/sing-box-lxd belongs to uid 501 (alice), mode 0755. Give /tmp/sing-box-lxd to root (chown root /tmp/sing-box-lxd) or set another tailscale.taildrop_dir; fix it and restart the service",
		"off":     "Taildrop is off on the nodes without taildrop_directory",
	}
	for key, value := range want {
		if dir[key] != value {
			t.Fatalf("taildrop_dir %s = %q, want %q", key, dir[key], value)
		}
	}
	ownerEntry := problems[1].(map[string]any)
	if ownerEntry["key"] != "tailscale.taildrop_owner" || ownerEntry["path"] != "0" || ownerEntry["off"] != "Taildrop is off on all nodes" ||
		ownerEntry["problem"] != "received files must not belong to root; fix it and restart the service" {
		t.Fatalf("taildrop_owner: %v", ownerEntry)
	}
	// Nothing turned off: no entries.
	empty := &pathGate{}
	empty.recordTaildrop(taildropRoot{path: "/x"})
	if len(empty.list()) != 0 {
		t.Fatalf("%v", empty.list())
	}
}
