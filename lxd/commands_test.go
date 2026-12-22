//go:build with_lxd && unix

package lxd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestValidateCommands(t *testing.T) {
	good := map[string]string{"update": "/usr/bin/sing-box lxd update", "a": "x", "re-start_2": "true"}
	if err := validateCommands(good); err != nil {
		t.Fatal(err)
	}
	if err := validateCommands(nil); err != nil {
		t.Fatal("no commands must validate", err)
	}
	for _, bad := range []map[string]string{
		{"Update": "x"},
		{"-x": "x"},
		{"a b": "x"},
		{strings.Repeat("a", 33): "x"},
		{"": "x"},
		{"update": ""},
	} {
		if err := validateCommands(bad); err == nil {
			t.Fatalf("%v must be rejected", bad)
		}
	}
}

// commandsController wires a runner with real /bin/sh over a temp outcome dir.
func commandsController(t *testing.T, commands map[string]string) (*controller, http.Handler) {
	t.Helper()
	control := newTestController(t, &fakeReloader{}, nil)
	control.platform = platformInfo{goos: "linux", goarch: "arm64", platform: "linux-arm64", initSystem: "procd", service: true}
	control.infoStateDir = t.TempDir()
	runner, err := newCommandRunner(commands, filepath.Join(t.TempDir(), "commands"),
		commandEnv(control.platform, control.infoStateDir, "/usr/bin/sing-box"))
	if err != nil {
		t.Fatal(err)
	}
	control.commands = runner
	waitCommandsAtEnd(t, runner)
	return control, control.adminHandler("")
}

// waitCommandsAtEnd holds the end of the test until no command of runner
// runs: a detached one still writes its log and exit code into the outcome
// directory, which t.TempDir removes after this cleanup.
func waitCommandsAtEnd(t *testing.T, runner *commandRunner) {
	t.Helper()
	t.Cleanup(func() {
		deadline := time.Now().Add(10 * time.Second)
		for name := range runner.commands {
			for runner.view(name, false).State == commandRunning {
				if time.Now().After(deadline) {
					t.Errorf("command %s still runs at the end of the test", name)
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
	})
}

// waitDone polls GET until the command has an exit code.
func waitDone(t *testing.T, handler http.Handler, name string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		status, payload := serveAdmin(t, handler, httptest.NewRequest(http.MethodGet, "/admin/commands/"+name, nil))
		if status != http.StatusOK {
			t.Fatal("GET must be served, got", status)
		}
		if payload["state"] == commandDone {
			return payload
		}
		if time.Now().After(deadline) {
			t.Fatalf("command never finished: %v", payload)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestCommandRunRecordsOutcome(t *testing.T) {
	_, handler := commandsController(t, map[string]string{"hi": "echo hi; echo oops >&2; exit 3"})

	status, payload := serveAdmin(t, handler, httptest.NewRequest(http.MethodGet, "/admin/commands", nil))
	if status != http.StatusOK {
		t.Fatal("list must be served, got", status)
	}
	list, _ := payload["commands"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["state"] != commandIdle || list[0].(map[string]any)["command"] != "echo hi; echo oops >&2; exit 3" {
		t.Fatalf("list = %v", payload)
	}

	status, payload = serveAdmin(t, handler, httptest.NewRequest(http.MethodPost, "/admin/commands/hi", nil))
	if status != http.StatusAccepted || payload["client"] != "operator" || payload["started_at"] == "" {
		t.Fatalf("POST = %d %v", status, payload)
	}
	done := waitDone(t, handler, "hi")
	if code, _ := done["exit_code"].(float64); int(code) != 3 || done["log"] != "hi\noops\n" || done["finished_at"] == "" {
		t.Fatalf("done = %v", done)
	}
}

func TestCommandEnvironment(t *testing.T) {
	control, handler := commandsController(t, map[string]string{"env": "env"})
	if status, _ := serveAdmin(t, handler, httptest.NewRequest(http.MethodPost, "/admin/commands/env", nil)); status != http.StatusAccepted {
		t.Fatal("POST = ", status)
	}
	logText, _ := waitDone(t, handler, "env")["log"].(string)
	for _, want := range []string{
		"LXD_PLATFORM=linux-arm64\n", "LXD_INIT_SYSTEM=procd\n", "LXD_CLIENT=operator\n",
		"LXD_STATE_DIR=" + control.infoStateDir + "\n", "LXD_BIN=/usr/bin/sing-box\n", "LXD_VERSION=",
	} {
		if !strings.Contains(logText, want) {
			t.Fatalf("environment lacks %q:\n%s", want, logText)
		}
	}
	if strings.Contains(logText, "LXD_CMD=") {
		t.Fatal("the wrapper's own variables must not leak into the command")
	}
}

func TestCommandConflictAndDetached(t *testing.T) {
	control, handler := commandsController(t, map[string]string{"slow": "sleep 1"})
	status, payload := serveAdmin(t, handler, httptest.NewRequest(http.MethodPost, "/admin/commands/slow", nil))
	if status != http.StatusAccepted || payload["state"] != commandRunning {
		t.Fatalf("POST = %d %v", status, payload)
	}
	// Second POST while running: 409 with the running view, no second process.
	if status, payload = serveAdmin(t, handler, httptest.NewRequest(http.MethodPost, "/admin/commands/slow", nil)); status != http.StatusConflict || payload["state"] != commandRunning {
		t.Fatalf("second POST = %d %v", status, payload)
	}
	// Detached: the wrapper leads its own session, so killing the daemon's
	// process group would not reach it.
	var run commandRun
	readJSONFile(t, control.commands.runPath("slow"), &run)
	if sid, err := unix.Getsid(run.PID); err != nil || sid != run.PID {
		t.Fatalf("wrapper pid %d sid %d err %v: must lead its own session", run.PID, sid, err)
	}
	// A fresh runner over the same directory (the daemon restarted) reads the
	// state from the files.
	again, err := newCommandRunner(control.commands.commands, control.commands.dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if view := again.view("slow", false); view.State != commandRunning {
		t.Fatalf("after restart state = %s", view.State)
	}
	waitDone(t, handler, "slow")
	// Lost: a run record without an exit code whose pid is gone.
	_ = os.Remove(control.commands.exitPath("slow"))
	again.alive = func(commandRun) bool { return false }
	if view := again.view("slow", false); view.State != commandLost {
		t.Fatalf("dead pid without exit must be lost, got %s", view.State)
	}
}

func TestCommandRoutesAndInput(t *testing.T) {
	_, handler := commandsController(t, map[string]string{"ok": "true"})
	if status, payload := serveAdmin(t, handler, httptest.NewRequest(http.MethodPost, "/admin/commands/nope", nil)); status != http.StatusNotFound {
		t.Fatalf("unknown name = %d %v", status, payload)
	}
	if status, _ := serveAdmin(t, handler, httptest.NewRequest(http.MethodGet, "/admin/commands/nope", nil)); status != http.StatusNotFound {
		t.Fatal("unknown name GET = ", status)
	}
	request := httptest.NewRequest(http.MethodPost, "/admin/commands/ok", strings.NewReader(`{"arg":"x"}`))
	if status, payload := serveAdmin(t, handler, request); status != http.StatusBadRequest || payload["error"] != "commands take no input" {
		t.Fatalf("body must be refused, got %d %v", status, payload)
	}

	// No commands configured: the routes do not exist.
	bare := newTestController(t, &fakeReloader{}, nil).adminHandler("")
	for _, probe := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/admin/commands", nil),
		httptest.NewRequest(http.MethodGet, "/admin/commands/ok", nil),
		httptest.NewRequest(http.MethodPost, "/admin/commands/ok", nil),
	} {
		recorder := httptest.NewRecorder()
		bare.ServeHTTP(recorder, probe)
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("%s %s without commands = %d", probe.Method, probe.URL.Path, recorder.Code)
		}
	}
}

func TestCommandOutcomeDirAndCleanup(t *testing.T) {
	if got := commandOutcomeDir("/tmp/lxd.log", "/etc/sing-box-lxd/state"); got != "/tmp/commands" {
		t.Fatalf("beside the log: %s", got)
	}
	if got := commandOutcomeDir("", "/etc/sing-box-lxd/state"); got != "/etc/sing-box-lxd/state/commands" {
		t.Fatalf("without a log: %s", got)
	}
	dir := filepath.Join(t.TempDir(), "commands")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	record := []byte(`{"started_at":"2026-10-11T18:02:11Z","pid":1,"client":"operator"}`)
	for _, name := range []string{"old.json", "old.log", "old.exit", "keep.json"} {
		if err := os.WriteFile(filepath.Join(dir, name), record, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := newCommandRunner(map[string]string{"keep": "true"}, dir, nil); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "keep.json" {
		t.Fatalf("outcomes of unconfigured names must go, left %v", entries)
	}
}

func readJSONFile(t *testing.T, path string, target any) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(content, target); err != nil {
		t.Fatal(err)
	}
}

// TestMarkInheritableCloseOnExec: a descriptor opened without CLOEXEC (the
// way sing-tun opens /dev/net/tun) gets the flag; stdio is left alone.
func TestMarkInheritableCloseOnExec(t *testing.T) {
	var pipe [2]int
	if err := unix.Pipe(pipe[:]); err != nil {
		t.Fatal(err)
	}
	defer unix.Close(pipe[0])
	defer unix.Close(pipe[1])
	cloexec := func(fd int) bool {
		flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
		if err != nil {
			t.Fatal(err)
		}
		return flags&unix.FD_CLOEXEC != 0
	}
	if cloexec(pipe[0]) {
		t.Skip("unix.Pipe returned a close-on-exec descriptor; nothing to prove")
	}
	stdioBefore := []bool{cloexec(0), cloexec(1), cloexec(2)}
	markInheritableCloseOnExec()
	if !cloexec(pipe[0]) || !cloexec(pipe[1]) {
		t.Fatal("inheritable descriptors must be marked close-on-exec")
	}
	for fd, before := range stdioBefore {
		if cloexec(fd) != before {
			t.Fatalf("fd %d must not be touched", fd)
		}
	}
}

// TestCommandDoesNotInheritDescriptors: the spawned command must not see a
// descriptor the daemon holds without CLOEXEC — a copy of the TUN fd in a
// detached `lxd update` kept the interface alive across the service restart.
func TestCommandDoesNotInheritDescriptors(t *testing.T) {
	var pipe [2]int
	if err := unix.Pipe(pipe[:]); err != nil {
		t.Fatal(err)
	}
	defer unix.Close(pipe[0])
	defer unix.Close(pipe[1])
	probe := "if [ -e /dev/fd/" + strconv.Itoa(pipe[1]) + " ]; then echo leaked; else echo clean; fi"
	_, handler := commandsController(t, map[string]string{"fds": probe})
	if status, _ := serveAdmin(t, handler, httptest.NewRequest(http.MethodPost, "/admin/commands/fds", nil)); status != http.StatusAccepted {
		t.Fatal("POST = ", status)
	}
	if logText, _ := waitDone(t, handler, "fds")["log"].(string); logText != "clean\n" {
		t.Fatalf("the command inherited the daemon's descriptor: %q", logText)
	}
}

// TestTrustCommandOutcomeDir: root writes and deletes only in a directory of
// its own. Another one under that name keeps its files, the routes answer 503
// and the reason is in path_problems until it is fixed (SPEC 128 §2.3).
func TestTrustCommandOutcomeDir(t *testing.T) {
	parent := resolvedTempDir(t)
	foreign := filepath.Join(parent, "foreign")
	link := filepath.Join(parent, "link")
	target := filepath.Join(parent, "target")
	for path, mode := range map[string]os.FileMode{foreign: 0o755, target: 0o700} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "notes.json"), []byte(`{"started_at":"x"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{foreign, link} {
		control := newTestController(t, &fakeReloader{}, nil)
		control.paths = &pathGate{}
		runner, err := newCommandRunner(map[string]string{"hi": "true"}, dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		control.commands = runner
		control.checkOutcomeFolders()
		if problems := control.paths.list(); len(problems) != 1 || problems[0]["key"] != gateCommands {
			t.Fatalf("path_problems %v", problems)
		}
		handler := control.adminHandler("")
		for _, request := range []*http.Request{
			httptest.NewRequest(http.MethodGet, "/admin/commands", nil),
			httptest.NewRequest(http.MethodGet, "/admin/commands/hi", nil),
			httptest.NewRequest(http.MethodPost, "/admin/commands/hi", nil),
		} {
			if status, body := serveAdmin(t, handler, request); status != http.StatusServiceUnavailable || !strings.Contains(body["error"].(string), dir) {
				t.Fatalf("%s %s: %d %v", request.Method, request.URL.Path, status, body)
			}
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 1 {
			t.Fatalf("%s: %v", dir, entries)
		}
		if dir != foreign {
			continue
		}
		if err = os.Chmod(foreign, 0o700); err != nil {
			t.Fatal(err)
		}
		if status, _ := serveAdmin(t, handler, httptest.NewRequest(http.MethodGet, "/admin/commands", nil)); status != http.StatusOK || len(control.paths.list()) != 0 {
			t.Fatalf("after the fix: %d %v", status, control.paths.list())
		}
	}
}

// TestCommandCleanupKeepsStrangers: only outcomes of named commands go.
func TestCommandCleanupKeepsStrangers(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "commands")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"notes.txt", "settings.json", "README"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(`{"a": 1}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "backup"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := newCommandRunner(map[string]string{"keep": "true"}, dir, nil); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 4 {
		t.Fatalf("left %v", entries)
	}
}

// TestCommandFiles: the outcome is 0600 whatever the umask, the command keeps
// the daemon's umask, and planted links are replaced, not followed.
func TestCommandFiles(t *testing.T) {
	control, handler := commandsController(t, map[string]string{"hi": "umask"})
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	paths := []string{control.commands.runPath("hi"), control.commands.logPath("hi"), control.commands.exitPath("hi")}
	for _, path := range paths {
		if err := os.Symlink(victim, path); err != nil {
			t.Fatal(err)
		}
	}
	old := unix.Umask(0o002)
	t.Cleanup(func() { unix.Umask(old) })
	if status, body := serveAdmin(t, handler, httptest.NewRequest(http.MethodPost, "/admin/commands/hi", nil)); status != http.StatusAccepted {
		t.Fatal(status, body)
	}
	if log := waitDone(t, handler, "hi")["log"]; log != "0002\n" && log != "002\n" {
		t.Fatalf("the command's umask %q", log)
	}
	for _, path := range paths {
		if info, err := os.Lstat(path); err != nil || info.Mode() != 0o600 {
			t.Fatalf("%s: %v %v", path, info, err)
		}
	}
	if content, _ := os.ReadFile(victim); string(content) != "precious" {
		t.Fatalf("written through a link: %q", content)
	}
}

// TestCommandRecordedBeforeStart: the record is on disk before the process
// exists (SPEC 128 §2.3); a record nobody completed is a lost run.
func TestCommandRecordedBeforeStart(t *testing.T) {
	control, handler := commandsController(t, map[string]string{"hi": "true"})
	runner := control.commands
	spawn := runner.spawn
	runner.spawn = func(dir, name, command string, env []string) (int, string, error) {
		var run commandRun
		readJSONFile(t, runner.runPath(name), &run)
		if run.StartedAt == "" || run.PID != 0 || run.Client != "operator" {
			t.Errorf("record before the start %+v", run)
		}
		if state := runner.view(name, false).State; state != commandRunning {
			t.Errorf("state during the start %s", state)
		}
		again, _ := newCommandRunner(runner.commands, runner.dir, nil)
		if state := again.view(name, false).State; state != commandLost {
			t.Errorf("a daemon that never started it says %s", state)
		}
		return spawn(dir, name, command, env)
	}
	if status, _ := serveAdmin(t, handler, httptest.NewRequest(http.MethodPost, "/admin/commands/hi", nil)); status != http.StatusAccepted {
		t.Fatal(status)
	}
	waitDone(t, handler, "hi")
	// A start that fails leaves the command idle.
	runner.spawn = func(string, string, string, []string) (int, string, error) { return 0, "", unix.EAGAIN }
	if status, _ := serveAdmin(t, handler, httptest.NewRequest(http.MethodPost, "/admin/commands/hi", nil)); status != http.StatusInternalServerError {
		t.Fatal(status)
	}
	if state := runner.view("hi", false).State; state != commandIdle {
		t.Fatal(state)
	}
}

// TestCommandPidReused: the pid of a run belongs to another process after a
// reboot: the run is lost and the command starts again.
func TestCommandPidReused(t *testing.T) {
	stamp := processStamp(os.Getpid())
	if stamp == "" || stamp != processStamp(os.Getpid()) {
		t.Fatalf("the start of this process: %q", stamp)
	}
	control, handler := commandsController(t, map[string]string{"hi": "true"})
	for process, want := range map[string]string{stamp: commandRunning, "": commandRunning, "another boot/1": commandLost} {
		record, _ := json.Marshal(commandRun{StartedAt: nowStamp(), PID: os.Getpid(), Process: process})
		if err := os.WriteFile(control.commands.runPath("hi"), record, 0o600); err != nil {
			t.Fatal(err)
		}
		if state := control.commands.view("hi", false).State; state != want {
			t.Fatalf("process %q: %s, want %s", process, state, want)
		}
	}
	record, _ := json.Marshal(commandRun{StartedAt: nowStamp(), PID: os.Getpid(), Process: "another boot/1"})
	if err := os.WriteFile(control.commands.runPath("hi"), record, 0o600); err != nil {
		t.Fatal(err)
	}
	if status, body := serveAdmin(t, handler, httptest.NewRequest(http.MethodPost, "/admin/commands/hi", nil)); status != http.StatusAccepted {
		t.Fatal(status, body)
	}
	waitDone(t, handler, "hi")
}

// TestCommandExitCodeOrder: a run is done once its exit code is in the file,
// not when the shell has created the file; and a run that ends between the
// look for the code and the look for the process is done, not lost.
func TestCommandExitCodeOrder(t *testing.T) {
	control, _ := commandsController(t, map[string]string{"hi": "true"})
	runner := control.commands
	if err := os.WriteFile(runner.runPath("hi"), []byte(`{"started_at":"2026-10-11T18:02:11Z","pid":1,"client":"operator"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	writeExit := func(content string) {
		if err := os.WriteFile(runner.exitPath("hi"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeExit("")
	runner.alive = func(commandRun) bool { return true }
	if view := runner.view("hi", false); view.State != commandRunning || view.FinishedAt != "" {
		t.Fatalf("the code is not written yet: %+v", view)
	}
	runner.alive = func(commandRun) bool { return false }
	if view := runner.view("hi", false); view.State != commandLost {
		t.Fatalf("no code and no process: %+v", view)
	}
	runner.alive = func(commandRun) bool {
		writeExit("3\n")
		return false
	}
	if view := runner.view("hi", false); view.State != commandDone || view.ExitCode == nil || *view.ExitCode != 3 {
		t.Fatalf("ended between the two looks: %+v", view)
	}
}

// TestCommandSystemdScope: under systemd the wrapper runs through systemd-run
// and keeps its pid; a systemd-run that fails leaves the command in the
// service. systemd-run is a script here.
func TestCommandSystemdScope(t *testing.T) {
	for name, script := range map[string]string{
		"scope":  "#!/bin/sh\necho \"$@\" >>\"$SCOPE_TRACE\"\nwhile [ \"$1\" != -- ]; do shift; done\nshift\nexec \"$@\"\n",
		"no bus": "#!/bin/sh\necho 'Failed to connect to bus' >&2\nexit 1\n",
	} {
		t.Run(name, func(t *testing.T) {
			bin := t.TempDir()
			trace := filepath.Join(bin, "trace")
			if err := os.WriteFile(filepath.Join(bin, "systemd-run"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			t.Setenv("SCOPE_TRACE", trace)
			dir := filepath.Join(t.TempDir(), "commands")
			runner, err := newCommandRunner(map[string]string{"hi": "echo $PPID; exit 4"}, dir, []string{"LXD_INIT_SYSTEM=" + initNameSystemd})
			if err != nil {
				t.Fatal(err)
			}
			waitCommandsAtEnd(t, runner)
			if _, err = runner.start("hi", "operator"); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(5 * time.Second)
			view := runner.view("hi", true)
			for ; view.State != commandDone; view = runner.view("hi", true) {
				if time.Now().After(deadline) {
					t.Fatalf("%+v", view)
				}
				time.Sleep(20 * time.Millisecond)
			}
			var run commandRun
			readJSONFile(t, runner.runPath("hi"), &run)
			if *view.ExitCode != 4 || view.Log != strconv.Itoa(run.PID)+"\n" {
				t.Fatalf("exit %d log %q pid %d", *view.ExitCode, view.Log, run.PID)
			}
			traced, _ := os.ReadFile(trace)
			if name == "scope" && strings.Count(string(traced), "--scope") != 2 {
				t.Fatalf("systemd-run calls:\n%s", traced)
			}
		})
	}
}
