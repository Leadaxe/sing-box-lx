//go:build with_lxd

package lxd

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/common/lxclosewatch"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
)

// A core close that does not return (SPEC 182). SPEC 030 §3
// forbids abandoning a close inside a live process — a netstack freed under a
// running worker is a use-after-free — and names the end of the whole process
// safe. So when a close of the core does not return in time, the daemon
// writes one line to its log and a record to the state directory and exits;
// the init system starts it again, and the boot brings up the last good
// config.
//
// The deadline fires at the earlier of two moments: when the close watchdog
// (common/lxclosewatch, 20 s) has written what has not closed and a goroutine
// dump — the only trace of the hang — or at the hard limit.

// coreCloseHardLimit bounds a core close that the watchdog report does not
// end: a hang outside the watched passes, or a report not finished in time.
const coreCloseHardLimit = 30 * time.Second

// coreCloseWriteBudget is the most the exit waits for the log line and the
// record; past it the process exits without them.
const coreCloseWriteBudget = time.Second

// serviceStopSeconds is how long a service manager lets the daemon stop
// before SIGKILL in our templates: term_timeout of procd (5 s by default) and
// ExitTimeOut of launchd (20 s by default, service_darwin.go). It is the
// longest close of the core with the record of its exit (31 s, SPEC 182
// rule 5), then the post_stop hook with its default budget (15 s, SPEC 135),
// then shutdownGrace, rounded up.
const serviceStopSeconds = 50

// The operations whose close the deadline names. A reload by signal is an
// apply; the rollback inside an apply is part of the apply.
const (
	closeOperationApply    = "apply"
	closeOperationStop     = "stop"
	closeOperationRollback = "rollback"
	closeOperationStart    = "start"
	closeOperationShutdown = "shutdown"
	closeOperationBoot     = "boot"
	// closeOperationUnknown names a close outside every labelled call; no
	// path of the daemon does one.
	closeOperationUnknown = "close"
)

// coreCloseTimeout is the record the daemon leaves when it exits on the
// deadline. FailedStart says the core that did not close had failed to start
// (or its start was cut short); ConfigSHA256 is then the sha256 of its config
// in the client's form, as the pending marker has it, and DaemonVersion the
// version of the daemon that failed to start it.
type coreCloseTimeout struct {
	Operation     string    `json:"operation"`
	At            time.Time `json:"at"`
	WaitedSeconds int       `json:"waited_seconds"`
	FailedStart   bool      `json:"failed_start,omitempty"`
	ConfigSHA256  string    `json:"config_sha256,omitempty"`
	DaemonVersion string    `json:"daemon_version,omitempty"`
}

// closeLabel describes the service call in flight: which operation, whether a
// core was running when it began, and the config it starts.
type closeLabel struct {
	operation  string
	coreLive   bool
	contentSHA string
	closes     int
}

type closeDeadline struct {
	hardLimit   time.Duration
	writeBudget time.Duration
	// reported is lxclosewatch.Reported; writeLine, saveRecord and exit are
	// replaced in tests.
	reported   func() (<-chan struct{}, func())
	writeLine  func(line string)
	saveRecord func(record coreCloseTimeout) error
	exit       func(code int)

	access sync.Mutex
	label  *closeLabel

	// watching counts the deadlines armed now (tests: nothing is left armed).
	watching atomic.Int32
}

func newCloseDeadline(stateStore *store) *closeDeadline {
	return &closeDeadline{
		hardLimit:   coreCloseHardLimit,
		writeBudget: coreCloseWriteBudget,
		reported:    lxclosewatch.Reported,
		writeLine:   writeDaemonLogLine,
		saveRecord:  stateStore.SaveCoreCloseTimeout,
		exit:        os.Exit,
	}
}

// install makes every Box.Close of this process arm the deadline — the close
// from Instance.Close and the one a failed Box.Start makes itself; the
// returned function removes it.
func (d *closeDeadline) install() (uninstall func()) {
	box.SetCloseObserver(d.begin)
	return func() { box.SetCloseObserver(nil) }
}

// during runs a service call under a label. coreLive says a core was running
// when the call began: the first close of the call is then the close of that
// core, any other close is of a core the call failed to start — the close
// inside its failed Box.Start, then the second, quick close of the same box
// from Instance.Close. content is
// the config the call starts, in the client's form; empty for a close only.
// A nil deadline runs the call bare (unit tests of the pipeline).
func (d *closeDeadline) during(operation string, coreLive bool, content string, call func() error) error {
	if d == nil {
		return call()
	}
	label := &closeLabel{operation: operation, coreLive: coreLive}
	if content != "" {
		label.contentSHA = contentSHA(content)
	}
	d.access.Lock()
	d.label = label
	d.access.Unlock()
	defer func() {
		d.access.Lock()
		if d.label == label {
			d.label = nil
		}
		d.access.Unlock()
	}()
	return call()
}

// begin is the observer of Box.Close: it arms the deadline for this
// close and returns its disarm.
func (d *closeDeadline) begin() (closed func()) {
	return d.arm(d.labelClose())
}

// labelClose counts a close under the current label and returns the record
// the deadline writes if this close does not return.
func (d *closeDeadline) labelClose() coreCloseTimeout {
	record := coreCloseTimeout{Operation: closeOperationUnknown}
	d.access.Lock()
	if label := d.label; label != nil {
		record.Operation = label.operation
		if label.closes > 0 || !label.coreLive {
			record.FailedStart = true
			record.ConfigSHA256 = label.contentSHA
			record.DaemonVersion = C.Version
		}
		label.closes++
	}
	d.access.Unlock()
	return record
}

// arm starts the deadline of one close and returns its disarm.
func (d *closeDeadline) arm(record coreCloseTimeout) (closed func()) {
	started := time.Now()
	reported, cancelReported := d.reported()
	done := make(chan struct{})
	d.watching.Add(1)
	go d.watch(record, started, reported, cancelReported, done)
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }
}

func (d *closeDeadline) watch(record coreCloseTimeout, started time.Time, reported <-chan struct{}, cancelReported func(), done <-chan struct{}) {
	defer d.watching.Add(-1)
	defer cancelReported()
	timer := time.NewTimer(d.hardLimit)
	defer timer.Stop()
	select {
	case <-done:
		return
	case <-reported:
	case <-timer.C:
	}
	select {
	case <-done:
		// The close returned in the meantime.
		return
	default:
	}
	waited := time.Since(started)
	record.At = time.Now().UTC().Truncate(time.Second)
	record.WaitedSeconds = int(waited / time.Second)
	d.fire(record)
}

// fire writes the line and the record and exits. Neither write can hold the
// exit back: both run aside, and the exit waits for them at most writeBudget.
func (d *closeDeadline) fire(record coreCloseTimeout) {
	line := coreCloseTimeoutLine(record)
	written := make(chan struct{}, 2)
	go func() {
		defer func() { written <- struct{}{} }()
		d.writeLine(line)
	}()
	go func() {
		defer func() { written <- struct{}{} }()
		_ = d.saveRecord(record)
	}()
	budget := time.NewTimer(d.writeBudget)
	defer budget.Stop()
wait:
	for pending := 2; pending > 0; pending-- {
		select {
		case <-written:
		case <-budget.C:
			break wait
		}
	}
	d.exit(1)
}

func coreCloseTimeoutLine(record coreCloseTimeout) string {
	return fmt.Sprintf("lxd: the core did not close within %ds (%s), exiting; the service restarts lxd", record.WaitedSeconds, record.Operation)
}

// writeDaemonLogLine writes past the core's logger: after the first start
// every log.* of the daemon goes through the factory of the core, under the
// log section of its config — "disabled" loses the line, "output" sends it
// into the core's file. The daemon's log is the standard error: fd 2 points
// into the log file on Linux and macOS, os.Stderr is the file in a Windows
// service, and in a terminal it is the operator's screen. os.Stderr is read
// at the call, after any redirect.
func writeDaemonLogLine(line string) {
	formatter := log.Formatter{DisableColors: true, FullTimestamp: true, TimestampFormat: "-0700 2006-01-02 15:04:05"}
	_, _ = os.Stderr.WriteString(formatter.Format(context.Background(), log.LevelFatal, "", line, time.Now()))
}

// startService starts or reloads the core under the deadline's label.
// coreLive says a core is running now: the caller knows, a failed start
// before it in the same operation has left none.
func (c *controller) startService(ctx context.Context, operation string, coreLive bool, content string, coreContent string) error {
	return c.closeDeadline.during(operation, coreLive, content, func() error {
		return c.service.StartOrReloadService(ctx, coreContent, nil)
	})
}

// labelledService is the service as one operation calls it: the boot's
// retry loop (no core is running at boot, and a failed attempt leaves none)
// and the stop (a close of the running core).
type labelledService struct {
	control   *controller
	operation string
	content   string
}

func (s labelledService) StartOrReloadService(ctx context.Context, coreContent string, options *daemon.OverrideOptions) error {
	return s.control.closeDeadline.during(s.operation, false, s.content, func() error {
		return s.control.service.StartOrReloadService(ctx, coreContent, options)
	})
}

func (s labelledService) CloseService() error {
	return s.control.closeDeadline.during(s.operation, true, "", s.control.service.CloseService)
}

// loadCoreCloseTimeout reads the record the previous process left at boot:
// the status shows it until a successful apply, start or rollback.
func (c *controller) loadCoreCloseTimeout() {
	record, err := c.store.LoadCoreCloseTimeout()
	if err != nil {
		log.Warn(E.Cause(err, "lxd: read the record of the core close deadline"))
		return
	}
	if record == nil {
		return
	}
	c.stateAccess.Lock()
	c.coreCloseTimeout = record
	c.stateAccess.Unlock()
	log.Warn("lxd: the previous process exited: the core did not close within ", record.WaitedSeconds, "s (", record.Operation, ")")
}

// clearCoreCloseTimeout removes the record after a successful apply, start
// or rollback.
func (c *controller) clearCoreCloseTimeout() {
	c.stateAccess.Lock()
	recorded := c.coreCloseTimeout != nil
	c.coreCloseTimeout = nil
	c.stateAccess.Unlock()
	if recorded {
		c.store.ClearCoreCloseTimeout()
	}
}

// coreCloseTimeoutBlocksBoot is rule 8 of the deadline: when the core that
// did not close had failed to start, and the boot would start that same
// config, the daemon does not start it by itself — the start would fail the
// same way and the process would restart in a loop. An apply or an explicit
// start is accepted. Another build of the daemon starts the config again:
// lxd update reads a fatal status after its restart as a failed update and
// would roll the new build back. A record without a version (written before
// the field existed) counts as the same build.
func (c *controller) coreCloseTimeoutBlocksBoot(bootConfig string) error {
	c.stateAccess.Lock()
	record := c.coreCloseTimeout
	c.stateAccess.Unlock()
	if record == nil || !record.FailedStart || record.ConfigSHA256 != contentSHA(bootConfig) {
		return nil
	}
	if record.DaemonVersion != "" && record.DaemonVersion != C.Version {
		return nil
	}
	return E.New("core not started: this config failed to start before and its core did not close within ",
		record.WaitedSeconds, "s (", record.Operation, "); apply a config or POST /admin/start")
}

// coreCloseTimeoutView is the core_close_timeout field of /admin/status;
// nil when there is no record. Caller holds stateAccess.
func (c *controller) coreCloseTimeoutView() map[string]any {
	record := c.coreCloseTimeout
	if record == nil {
		return nil
	}
	return map[string]any{
		"operation":      record.Operation,
		"at":             record.At.UTC().Format(time.RFC3339),
		"waited_seconds": record.WaitedSeconds,
	}
}
