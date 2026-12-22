//go:build with_lxd

package lxd

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/common/lxclosewatch"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/include"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
)

// closingReloader is a service whose cores report their closes to the
// deadline, as Box.Close does through the observer of the box package. A
// core that fails to start closes twice, as the real one does: Box.Start
// closes its box itself, then Instance.Close closes the same box again and
// returns at once. A close the test marks hangs until released.
type closingReloader struct {
	deadline *closeDeadline

	access  sync.Mutex
	running bool
	calls   []string
	failFor map[string]error
	hangOld bool // the close of the running core hangs
	hangNew bool // the close inside the failed start of a core hangs
	// hangAt, when set, decides instead: the index of the close, from 0.
	hangAt    func(index int) bool
	onClose   func() (stop func())
	release   chan struct{}
	closeSeen int
}

func newClosingReloader() *closingReloader {
	return &closingReloader{failFor: map[string]error{}, release: make(chan struct{})}
}

func (f *closingReloader) closeCore(hang bool) {
	closed := f.deadline.begin()
	defer closed()
	if f.onClose != nil {
		stop := f.onClose()
		defer stop()
	}
	f.access.Lock()
	if f.hangAt != nil {
		hang = f.hangAt(f.closeSeen)
	}
	f.closeSeen++
	f.access.Unlock()
	if hang {
		<-f.release
	}
}

func (f *closingReloader) StartOrReloadService(ctx context.Context, content string, options *daemon.OverrideOptions) error {
	f.access.Lock()
	running, hangOld, hangNew := f.running, f.hangOld, f.hangNew
	f.running = false
	f.calls = append(f.calls, content)
	err := f.failFor[content]
	f.access.Unlock()
	if running {
		f.closeCore(hangOld)
	}
	if err != nil {
		f.closeCore(hangNew) // Box.Start closes its box
		f.closeCore(false)   // Instance.Close closes it again
		return err
	}
	f.access.Lock()
	f.running = true
	f.access.Unlock()
	return nil
}

func (f *closingReloader) CloseService() error {
	f.access.Lock()
	running, hangOld := f.running, f.hangOld
	f.running = false
	f.access.Unlock()
	if running {
		f.closeCore(hangOld)
	}
	return nil
}

func (f *closingReloader) callCount() int {
	f.access.Lock()
	defer f.access.Unlock()
	return len(f.calls)
}

// deadlineHarness is a controller over a closingReloader, with the exit, the
// log line and the clock of the deadline under the test's control.
type deadlineHarness struct {
	control *controller
	service *closingReloader
	exits   chan int
	lines   chan string
}

func newDeadlineHarness(t *testing.T, hardLimit time.Duration) *deadlineHarness {
	t.Helper()
	stateStore, err := newStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := newClosingReloader()
	h := &deadlineHarness{service: service, exits: make(chan int, 8), lines: make(chan string, 8)}
	deadline := newCloseDeadline(stateStore)
	deadline.hardLimit = hardLimit
	// The 1 s budget of production has its own test; here the record must
	// land, and its save (CreateTemp, Sync, Rename) can take over a second
	// on a loaded Windows runner.
	deadline.writeBudget = 30 * time.Second
	deadline.writeLine = func(line string) { h.lines <- line }
	deadline.exit = func(code int) { h.exits <- code }
	service.deadline = deadline
	h.control = &controller{
		service:       service,
		store:         stateStore,
		validate:      func(context.Context, string) error { return nil },
		closeDeadline: deadline,
	}
	return h
}

// hang marks the next closes as hanging and returns a run of op in the
// background; cleanup releases the hung close and waits for op.
func (h *deadlineHarness) runHung(t *testing.T, op func()) {
	t.Helper()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		op()
	}()
	t.Cleanup(func() {
		close(h.service.release)
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Error("the operation did not finish after the close was released")
		}
	})
}

func (h *deadlineHarness) waitExit(t *testing.T, within time.Duration) {
	t.Helper()
	select {
	case code := <-h.exits:
		if code != 1 {
			t.Fatalf("exit code %d, want 1", code)
		}
	case <-time.After(within):
		t.Fatal("the deadline did not end the process")
	}
}

func (h *deadlineHarness) record(t *testing.T) *coreCloseTimeout {
	t.Helper()
	record, err := h.control.store.LoadCoreCloseTimeout()
	if err != nil {
		t.Fatal(err)
	}
	if record == nil {
		t.Fatal("no record in the state directory")
	}
	return record
}

func (h *deadlineHarness) mustApply(t *testing.T, content string) {
	t.Helper()
	if result := h.control.Apply(context.Background(), content); result.Outcome != applyApplied {
		t.Fatalf("apply %s: %+v", content, result)
	}
}

func TestCoreCloseDeadlinePerOperation(t *testing.T) {
	const v1, v2 = `{"v":1}`, `{"v":2}`
	for _, testCase := range []struct {
		name        string
		prepare     func(t *testing.T, h *deadlineHarness)
		op          func(h *deadlineHarness)
		operation   string
		failedStart bool
		configSHA   string
		check       func(t *testing.T, h *deadlineHarness)
	}{
		{
			name: "apply over a running core",
			prepare: func(t *testing.T, h *deadlineHarness) {
				h.mustApply(t, v1)
				h.service.hangOld = true
			},
			op:        func(h *deadlineHarness) { h.control.Apply(context.Background(), v2) },
			operation: closeOperationApply,
			check: func(t *testing.T, h *deadlineHarness) {
				pending, ok := h.control.store.PendingSHA()
				if !ok || pending != contentSHA(v2) {
					t.Fatalf("the pending marker of the cut apply must stay: %q %v", pending, ok)
				}
			},
		},
		{
			name: "apply whose new core failed to start",
			prepare: func(t *testing.T, h *deadlineHarness) {
				h.mustApply(t, v1)
				h.service.failFor[v2] = E.New("bind failed")
				h.service.hangNew = true
			},
			op:          func(h *deadlineHarness) { h.control.Apply(context.Background(), v2) },
			operation:   closeOperationApply,
			failedStart: true,
			configSHA:   contentSHA(v2),
		},
		{
			name: "second close of the core that failed to start",
			prepare: func(t *testing.T, h *deadlineHarness) {
				h.mustApply(t, v1)
				h.service.failFor[v2] = E.New("bind failed")
				// The closes of v1; of v2 inside its failed start; of v2
				// again from Instance.Close: the last one hangs.
				h.service.hangAt = func(index int) bool { return index == 2 }
			},
			op:          func(h *deadlineHarness) { h.control.Apply(context.Background(), v2) },
			operation:   closeOperationApply,
			failedStart: true,
			configSHA:   contentSHA(v2),
		},
		{
			name: "rollback inside an apply that failed to start",
			prepare: func(t *testing.T, h *deadlineHarness) {
				h.mustApply(t, v1)
				h.service.failFor[v2] = E.New("bind failed")
				h.service.failFor[v1] = E.New("rollback bind failed")
				// The closes of v1; of v2 inside its failed start and
				// again; of v1 inside its failed start and again: only
				// the close inside the start of v1 hangs.
				h.service.hangAt = func(index int) bool { return index == 3 }
			},
			op:          func(h *deadlineHarness) { h.control.Apply(context.Background(), v2) },
			operation:   closeOperationApply,
			failedStart: true,
			configSHA:   contentSHA(v1),
		},
		{
			name: "stop",
			prepare: func(t *testing.T, h *deadlineHarness) {
				h.mustApply(t, v1)
				h.service.hangOld = true
			},
			op:        func(h *deadlineHarness) { _ = h.control.Stop() },
			operation: closeOperationStop,
			check: func(t *testing.T, h *deadlineHarness) {
				if running, recorded := h.control.store.WasRunning(); running || !recorded {
					t.Fatal("the stopped intent must be on disk before the close")
				}
			},
		},
		{
			name: "rollback",
			prepare: func(t *testing.T, h *deadlineHarness) {
				h.mustApply(t, v1)
				h.service.hangOld = true
			},
			op:        func(h *deadlineHarness) { h.control.Rollback(context.Background()) },
			operation: closeOperationRollback,
		},
		{
			name: "start of a core that fails",
			prepare: func(t *testing.T, h *deadlineHarness) {
				h.mustApply(t, v1)
				if err := h.control.Stop(); err != nil {
					t.Fatal(err)
				}
				h.service.failFor[v1] = E.New("bind failed")
				h.service.hangNew = true
			},
			op:          func(h *deadlineHarness) { h.control.Start(context.Background()) },
			operation:   closeOperationStart,
			failedStart: true,
			configSHA:   contentSHA(v1),
		},
		{
			name: "shutdown",
			prepare: func(t *testing.T, h *deadlineHarness) {
				h.mustApply(t, v1)
				h.service.hangOld = true
			},
			op: func(h *deadlineHarness) {
				// What shutdown() runs, without the planes it also stops.
				_ = h.control.closeDeadline.during(closeOperationShutdown, true, "", h.service.CloseService)
			},
			operation: closeOperationShutdown,
		},
		{
			name: "boot",
			prepare: func(t *testing.T, h *deadlineHarness) {
				if err := h.control.store.SaveLastGood(v1); err != nil {
					t.Fatal(err)
				}
				h.service.failFor[v1] = E.New("bind failed")
				h.service.hangNew = true
			},
			op: func(h *deadlineHarness) {
				h.control.applyAccess.Lock()
				defer h.control.applyAccess.Unlock()
				bootstrap(context.Background(), h.control, h.control.store, Options{StateDir: h.control.store.dir})
			},
			operation:   closeOperationBoot,
			failedStart: true,
			configSHA:   contentSHA(v1),
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			h := newDeadlineHarness(t, 100*time.Millisecond)
			testCase.prepare(t, h)
			h.runHung(t, func() { testCase.op(h) })
			h.waitExit(t, 5*time.Second)
			select {
			case line := <-h.lines:
				// The wait is whole seconds: 0 here, more on a slow runner.
				want := regexp.MustCompile(`^lxd: the core did not close within \d+s \(` + testCase.operation + `\), exiting; the service restarts lxd$`)
				if !want.MatchString(line) {
					t.Fatalf("log line %q, want %s", line, want)
				}
			default:
				t.Fatal("the line must be written before the exit")
			}
			record := h.record(t)
			if record.Operation != testCase.operation || record.FailedStart != testCase.failedStart || record.ConfigSHA256 != testCase.configSHA {
				t.Fatalf("record %+v, want operation %s failed_start %v sha %s", record, testCase.operation, testCase.failedStart, testCase.configSHA)
			}
			if wantVersion := map[bool]string{true: C.Version}[testCase.failedStart]; record.DaemonVersion != wantVersion {
				t.Fatalf("record version %q, want %q", record.DaemonVersion, wantVersion)
			}
			if record.At.IsZero() {
				t.Fatal("the record must carry the time")
			}
			if testCase.check != nil {
				testCase.check(t, h)
			}
		})
	}
}

// The deadline ends the process right after the close watchdog has written
// its report, well before the hard limit.
func TestCoreCloseDeadlineExitsAfterWatchdogReport(t *testing.T) {
	h := newDeadlineHarness(t, time.Minute)
	logger := &lineLogger{}
	h.mustApply(t, `{"v":1}`)
	h.service.hangOld = true
	h.service.onClose = func() func() {
		watchdog := lxclosewatch.Start(logger, "box close", 100*time.Millisecond, nil)
		return watchdog.Stop
	}
	began := time.Now()
	h.runHung(t, func() { h.control.Apply(context.Background(), `{"v":2}`) })
	h.waitExit(t, 10*time.Second)
	if elapsed := time.Since(began); elapsed > 10*time.Second {
		t.Fatalf("the exit took %v: it must follow the report, not the hard limit", elapsed)
	}
	if !logger.has("box close: still running after ") {
		t.Fatalf("the watchdog report must be written before the exit, log: %q", logger.snapshot())
	}
}

// Without a watchdog report the hard limit ends the process.
func TestCoreCloseDeadlineHardLimit(t *testing.T) {
	h := newDeadlineHarness(t, 300*time.Millisecond)
	h.control.closeDeadline.reported = func() (<-chan struct{}, func()) { return nil, func() {} }
	h.mustApply(t, `{"v":1}`)
	h.service.hangOld = true
	began := time.Now()
	h.runHung(t, func() { h.control.Apply(context.Background(), `{"v":2}`) })
	h.waitExit(t, 5*time.Second)
	if elapsed := time.Since(began); elapsed < 300*time.Millisecond {
		t.Fatalf("the hard limit fired after %v, before its 300ms", elapsed)
	}
}

// A close that returns in time disarms the deadline: no exit, no record, no
// timer left behind.
func TestCoreCloseDeadlineCloseInTime(t *testing.T) {
	h := newDeadlineHarness(t, 200*time.Millisecond)
	h.mustApply(t, `{"v":1}`)
	h.mustApply(t, `{"v":2}`)
	if err := h.control.Stop(); err != nil {
		t.Fatal(err)
	}
	if h.service.closeSeen != 2 {
		t.Fatalf("expected two closes, saw %d", h.service.closeSeen)
	}
	waitUntil(t, "the deadlines to disarm", func() bool { return h.control.closeDeadline.watching.Load() == 0 })
	time.Sleep(400 * time.Millisecond)
	select {
	case <-h.exits:
		t.Fatal("a close that returned in time must not end the process")
	default:
	}
	if record, _ := h.control.store.LoadCoreCloseTimeout(); record != nil {
		t.Fatalf("no record expected, got %+v", record)
	}
}

// Neither a log line nor a record that cannot be written holds the exit back.
func TestCoreCloseDeadlineExitNotHeldByWrites(t *testing.T) {
	h := newDeadlineHarness(t, 50*time.Millisecond)
	blocked := make(chan struct{})
	defer close(blocked)
	h.control.closeDeadline.writeBudget = 100 * time.Millisecond
	h.control.closeDeadline.writeLine = func(string) { <-blocked }
	h.control.closeDeadline.saveRecord = func(coreCloseTimeout) error { <-blocked; return nil }
	h.mustApply(t, `{"v":1}`)
	h.service.hangOld = true
	h.runHung(t, func() { h.control.Apply(context.Background(), `{"v":2}`) })
	h.waitExit(t, 2*time.Second)
}

// A close outside every labelled call still arms the deadline.
func TestCoreCloseDeadlineUnlabelledClose(t *testing.T) {
	h := newDeadlineHarness(t, 50*time.Millisecond)
	closed := h.control.closeDeadline.begin()
	defer closed()
	h.waitExit(t, 2*time.Second)
	if record := h.record(t); record.Operation != closeOperationUnknown || record.FailedStart {
		t.Fatalf("unexpected record %+v", record)
	}
}

// The real path: install() makes the closes of a real StartedService arm
// the deadline — the reload closes the old core, the stop the new one.
func TestCoreCloseDeadlineInstallsTheObserver(t *testing.T) {
	// The core writes its cache file into the working directory.
	t.Chdir(t.TempDir())
	startedService := daemon.NewStartedService(daemon.ServiceOptions{
		Context:     include.Context(context.Background()),
		LogMaxLines: 16,
	})
	// A core left running holds cache.db open past the test (Windows).
	defer func() {
		_ = startedService.CloseService()
		startedService.Close()
	}()
	stateStore, err := newStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	control := &controller{
		service:  startedService,
		store:    stateStore,
		validate: func(context.Context, string) error { return nil },
	}
	deadline := newCloseDeadline(stateStore)
	deadline.exit = func(int) { t.Error("a close that returns must not end the process") }
	var armed sync.WaitGroup
	var access sync.Mutex
	closes := 0
	deadline.reported = func() (<-chan struct{}, func()) {
		access.Lock()
		closes++
		access.Unlock()
		armed.Add(1)
		return nil, armed.Done
	}
	control.closeDeadline = deadline
	uninstall := deadline.install()
	defer uninstall()

	const config = `{"log": {"disabled": true}, "outbounds": [{"type": "direct", "tag": "direct"}]}`
	for _, content := range []string{config, config + " "} {
		if result := control.Apply(context.Background(), content); result.Outcome != applyApplied {
			t.Fatalf("apply: %+v", result)
		}
	}
	if err = control.Stop(); err != nil {
		t.Fatal(err)
	}
	armed.Wait()
	waitUntil(t, "the deadlines to disarm", func() bool { return deadline.watching.Load() == 0 })
	access.Lock()
	defer access.Unlock()
	if closes != 2 {
		t.Fatalf("the reload and the stop must arm the deadline, armed %d times", closes)
	}
}

// A real core whose start fails (its inbound port is taken) closes its box
// inside Box.Start; that close must arm the deadline as a failed start of
// the config being applied, and so must the second close of the same box.
func TestCoreCloseDeadlineArmsTheCloseInsideAFailedStart(t *testing.T) {
	t.Chdir(t.TempDir())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	takenPort := listener.Addr().(*net.TCPAddr).Port
	startedService := daemon.NewStartedService(daemon.ServiceOptions{
		Context:     include.Context(context.Background()),
		LogMaxLines: 16,
	})
	// The rollback leaves the good core running, and StartedService.Close
	// does not close it: close it here, or its cache.db stays open and
	// Windows cannot remove the temporary directory.
	defer func() {
		_ = startedService.CloseService()
		startedService.Close()
	}()
	stateStore, err := newStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	control := &controller{
		service:  startedService,
		store:    stateStore,
		validate: func(context.Context, string) error { return nil },
	}
	deadline := newCloseDeadline(stateStore)
	deadline.exit = func(int) { t.Error("a close that returns must not end the process") }
	control.closeDeadline = deadline
	var access sync.Mutex
	var records []coreCloseTimeout
	box.SetCloseObserver(func() func() {
		record := deadline.labelClose()
		access.Lock()
		records = append(records, record)
		access.Unlock()
		return deadline.arm(record)
	})
	defer box.SetCloseObserver(nil)

	const good = `{"log": {"disabled": true}, "outbounds": [{"type": "direct", "tag": "direct"}]}`
	if result := control.Apply(context.Background(), good); result.Outcome != applyApplied {
		t.Fatalf("apply: %+v", result)
	}
	failing := fmt.Sprintf(`{"log": {"disabled": true}, "inbounds": [{"type": "mixed", "tag": "in", "listen": "127.0.0.1", "listen_port": %d}], "outbounds": [{"type": "direct", "tag": "direct"}]}`, takenPort)
	if result := control.Apply(context.Background(), failing); result.Outcome == applyApplied {
		t.Fatalf("the apply on a taken port must fail: %+v", result)
	}
	waitUntil(t, "the deadlines to disarm", func() bool { return deadline.watching.Load() == 0 })
	access.Lock()
	defer access.Unlock()
	if len(records) < 3 {
		t.Fatalf("want the close of the running core, the close inside the failed start and its repeat, got %+v", records)
	}
	if records[0].Operation != closeOperationApply || records[0].FailedStart {
		t.Fatalf("the close of the running core: %+v", records[0])
	}
	for _, record := range records[1:3] {
		if record.Operation != closeOperationApply || !record.FailedStart || record.ConfigSHA256 != contentSHA(failing) || record.DaemonVersion != C.Version {
			t.Fatalf("a close of the core that failed to start must carry its config: %+v (want SHA %s)", record, contentSHA(failing))
		}
	}
}

func TestWriteDaemonLogLineGoesToStderr(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = file
	writeDaemonLogLine(coreCloseTimeoutLine(coreCloseTimeout{Operation: closeOperationApply, WaitedSeconds: 21}))
	os.Stderr = saved
	file.Close()
	content, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	if !strings.HasSuffix(text, " FATAL lxd: the core did not close within 21s (apply), exiting; the service restarts lxd\n") {
		t.Fatalf("unexpected line %q", text)
	}
	if strings.Contains(text, "\x1b[") {
		t.Fatalf("no colors in the log file: %q", text)
	}
}

// bootHarness is a controller with a state directory as the previous
// process left it: last-good, run-state, and a deadline record.
func bootHarness(t *testing.T, lastGood string, record *coreCloseTimeout, pending bool) (*controller, *fakeReloader) {
	t.Helper()
	stateStore, err := newStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = stateStore.SaveLastGood(lastGood); err != nil {
		t.Fatal(err)
	}
	if err = stateStore.SetWasRunning(true); err != nil {
		t.Fatal(err)
	}
	if record != nil {
		if err = stateStore.SaveCoreCloseTimeout(*record); err != nil {
			t.Fatal(err)
		}
	}
	if pending {
		if err = stateStore.SetPending(contentSHA(`{"v":2}`)); err != nil {
			t.Fatal(err)
		}
	}
	service := &fakeReloader{}
	control := &controller{service: service, store: stateStore, validate: func(context.Context, string) error { return nil }}
	control.applyAccess.Lock()
	bootstrap(context.Background(), control, stateStore, Options{StateDir: stateStore.dir})
	control.applyAccess.Unlock()
	return control, service
}

func statusOf(t *testing.T, control *controller) map[string]any {
	t.Helper()
	recorder := httptest.NewRecorder()
	control.handleStatus(recorder, httptest.NewRequest(http.MethodGet, "/admin/status", nil))
	var status map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	return status
}

func TestBootAfterApplyCloseTimeout(t *testing.T) {
	at := time.Date(2026, 12, 10, 12, 28, 31, 0, time.UTC)
	control, service := bootHarness(t, `{"v":1}`, &coreCloseTimeout{Operation: closeOperationApply, At: at, WaitedSeconds: 21}, true)
	if len(service.calls) != 1 || service.calls[0] != `{"v":1}` {
		t.Fatalf("the last good config must start, calls: %v", service.calls)
	}
	status := statusOf(t, control)
	if status["status"] != "started" || status["interrupted_apply"] != true {
		t.Fatalf("unexpected status %v", status)
	}
	field, ok := status["core_close_timeout"].(map[string]any)
	if !ok {
		t.Fatalf("status must carry core_close_timeout: %v", status)
	}
	if field["operation"] != "apply" || field["at"] != "2026-12-10T12:28:31Z" || field["waited_seconds"] != float64(21) || len(field) != 3 {
		t.Fatalf("unexpected core_close_timeout %v", field)
	}

	// A start does not reset interrupted_apply (rule 11).
	if result, found := control.Start(context.Background()); !found || result.Outcome != applyApplied {
		t.Fatalf("start: %+v", result)
	}
	if statusOf(t, control)["interrupted_apply"] != true {
		t.Fatal("only a successful apply resets interrupted_apply")
	}

	// A successful apply removes the record and the field, and resets
	// interrupted_apply.
	if result := control.Apply(context.Background(), `{"v":3}`); result.Outcome != applyApplied {
		t.Fatal(result.Err)
	}
	status = statusOf(t, control)
	if _, present := status["core_close_timeout"]; present {
		t.Fatal("a successful apply must remove the field")
	}
	if status["interrupted_apply"] != false {
		t.Fatalf("a successful apply must reset interrupted_apply: %v", status)
	}
	if record, _ := control.store.LoadCoreCloseTimeout(); record != nil {
		t.Fatal("a successful apply must remove the record")
	}
}

func TestBootRefusesTheConfigWhoseFailedCoreHung(t *testing.T) {
	record := &coreCloseTimeout{Operation: closeOperationApply, WaitedSeconds: 21, FailedStart: true, ConfigSHA256: contentSHA(`{"v":1}`), DaemonVersion: C.Version}
	control, service := bootHarness(t, `{"v":1}`, record, false)
	if len(service.calls) != 0 {
		t.Fatalf("the core must not start by itself, calls: %v", service.calls)
	}
	status := statusOf(t, control)
	if status["status"] != "fatal" {
		t.Fatalf("status must be fatal, got %v", status)
	}
	if lastError, _ := status["last_error"].(string); !strings.Contains(lastError, "did not close within 21s (apply)") {
		t.Fatalf("last_error must give the reason, got %q", lastError)
	}
	if _, present := status["core_close_timeout"]; !present {
		t.Fatal("the status must carry core_close_timeout")
	}

	// An explicit start is accepted and removes the record.
	if result, found := control.Start(context.Background()); !found || result.Outcome != applyApplied {
		t.Fatalf("an explicit start must be accepted: %+v", result)
	}
	if len(service.calls) != 1 {
		t.Fatalf("the explicit start must start the core, calls: %v", service.calls)
	}
	if loaded, _ := control.store.LoadCoreCloseTimeout(); loaded != nil {
		t.Fatal("an explicit start must remove the record")
	}
	if status = statusOf(t, control); status["status"] != "started" || status["core_close_timeout"] != nil {
		t.Fatalf("unexpected status after the start: %v", status)
	}
}

// Another build of the daemon (after lxd update) starts the same config: a
// refusal would read as a failed update and roll it back.
func TestBootStartsTheConfigUnderAnotherVersion(t *testing.T) {
	record := &coreCloseTimeout{Operation: closeOperationApply, WaitedSeconds: 21, FailedStart: true, ConfigSHA256: contentSHA(`{"v":1}`), DaemonVersion: C.Version + "-other"}
	control, service := bootHarness(t, `{"v":1}`, record, false)
	if len(service.calls) != 1 || service.calls[0] != `{"v":1}` {
		t.Fatalf("another version must start the config, calls: %v", service.calls)
	}
	if status := statusOf(t, control); status["status"] != "started" || status["core_close_timeout"] == nil {
		t.Fatalf("unexpected status %v", status)
	}
}

// A record written before the version field counts as the same build.
func TestBootRefusesWithARecordWithoutVersion(t *testing.T) {
	record := &coreCloseTimeout{Operation: closeOperationApply, WaitedSeconds: 21, FailedStart: true, ConfigSHA256: contentSHA(`{"v":1}`)}
	control, service := bootHarness(t, `{"v":1}`, record, false)
	if len(service.calls) != 0 {
		t.Fatalf("the core must not start by itself, calls: %v", service.calls)
	}
	if status := statusOf(t, control); status["status"] != "fatal" {
		t.Fatalf("status must be fatal, got %v", status)
	}
}

func TestBootStartsAnotherConfigAfterAFailedCoreHung(t *testing.T) {
	record := &coreCloseTimeout{Operation: closeOperationApply, WaitedSeconds: 21, FailedStart: true, ConfigSHA256: contentSHA(`{"v":2}`)}
	control, service := bootHarness(t, `{"v":1}`, record, true)
	if len(service.calls) != 1 || service.calls[0] != `{"v":1}` {
		t.Fatalf("a different config must start, calls: %v", service.calls)
	}
	status := statusOf(t, control)
	if status["status"] != "started" || status["core_close_timeout"] == nil {
		t.Fatalf("unexpected status %v", status)
	}
}

func TestRollbackRemovesTheRecord(t *testing.T) {
	control, _ := bootHarness(t, `{"v":1}`, &coreCloseTimeout{Operation: closeOperationStop, WaitedSeconds: 30}, false)
	if result, found := control.Rollback(context.Background()); !found || result.Outcome != applyApplied {
		t.Fatalf("rollback: %+v", result)
	}
	if loaded, _ := control.store.LoadCoreCloseTimeout(); loaded != nil {
		t.Fatal("a successful rollback must remove the record")
	}
}

type lineLogger struct {
	access sync.Mutex
	lines  []string
}

func (l *lineLogger) add(args ...any) {
	l.access.Lock()
	l.lines = append(l.lines, F.ToString(args...))
	l.access.Unlock()
}

func (l *lineLogger) snapshot() []string {
	l.access.Lock()
	defer l.access.Unlock()
	return append([]string(nil), l.lines...)
}

func (l *lineLogger) has(prefix string) bool {
	for _, line := range l.snapshot() {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

func (l *lineLogger) Trace(args ...any) { l.add(args...) }
func (l *lineLogger) Debug(args ...any) { l.add(args...) }
func (l *lineLogger) Info(args ...any)  { l.add(args...) }
func (l *lineLogger) Warn(args ...any)  { l.add(args...) }
func (l *lineLogger) Error(args ...any) { l.add(args...) }
func (l *lineLogger) Fatal(args ...any) { l.add(args...) }
func (l *lineLogger) Panic(args ...any) { l.add(args...) }

func waitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestServiceStopCoversTheDeadline: a service manager with our stop time does
// not kill a daemon that waits for its core, writes its record or runs
// post_stop (SPEC 182 rule 10).
func TestServiceStopCoversTheDeadline(t *testing.T) {
	longest := coreCloseHardLimit + coreCloseWriteBudget + defaultHookTimeout + shutdownGrace
	if serviceStopSeconds*time.Second < longest {
		t.Fatalf("%d s, a stop may take %s", serviceStopSeconds, longest)
	}
}
