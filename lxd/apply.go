//go:build with_lxd

package lxd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
)

// reloader is the slice of daemon.StartedService the apply pipeline needs;
// an interface so the pipeline is unit-testable without booting a real box.
type reloader interface {
	StartOrReloadService(ctx context.Context, profileContent string, options *daemon.OverrideOptions) error
	CloseService() error
}

// validateFunc checks a staged candidate config. The default implementation
// re-executes this binary as `check -c <path>`: validation crashes are
// isolated in the subprocess and can never take the daemon down (the reason
// the upstream desktop daemon delegates CheckConfig to a worker process).
type validateFunc func(ctx context.Context, configPath string) error

const validateTimeout = 10 * time.Second

// infraError marks a validation failure that is NOT a verdict on the config —
// the validator could not run (binary missing, exec failed, request aborted).
// Apply maps it to applyError (HTTP 500), never 422: a 422 tells the launcher
// "your config is broken", which must not be said when nothing was checked.
type infraError struct{ inner error }

func (e infraError) Error() string { return e.inner.Error() }
func (e infraError) Unwrap() error { return e.inner }

func execSelfCheck(ctx context.Context, configPath string) error {
	executable, err := os.Executable()
	if err != nil {
		return infraError{E.Cause(err, "locate own binary")}
	}
	checkCtx, cancel := context.WithTimeout(ctx, validateTimeout)
	defer cancel()
	markInheritableCloseOnExec()
	output, err := exec.CommandContext(checkCtx, executable, "check", "--disable-color", "-c", configPath).CombinedOutput()
	if err != nil {
		// The parent request being canceled aborts the check mid-flight; that
		// says nothing about the config. Our own deadline firing does: a check
		// that cannot finish in validateTimeout is a config verdict.
		if ctx.Err() != nil {
			return infraError{E.Cause(ctx.Err(), "validation aborted")}
		}
		if checkCtx.Err() != nil {
			return E.New("validation timed out after ", validateTimeout.String())
		}
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			return infraError{E.Cause(err, "run validator")}
		}
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = err.Error()
		}
		return E.New(message)
	}
	return nil
}

type applyOutcome int

const (
	applyApplied     applyOutcome = iota
	applyRejected                 // config failed validation — the instance was never touched
	applyFailed                   // the swap failed at Start time (with or without rollback)
	applyError                    // infrastructure failure (disk, state store) — not a config verdict
	applyUnavailable              // a folder the start needs is not trusted (SPEC 183 §3.3): 503, nothing touched
)

type applyResult struct {
	Outcome    applyOutcome
	RolledBack bool
	Err        error
	// Refused are the features the running config asked for and did not get
	// (SPEC 219), each with the way to allow it.
	Refused []string
}

type controller struct {
	// features is the security policy of the core (SPEC 219); nil-safe.
	features *featurePolicy

	service   reloader
	store     *store
	resources *resourceStore // nil until SPEC 063 wiring; guards handle absence
	// ruleSetConfirmTimeout overrides defaultRuleSetConfirmTimeout (tests).
	ruleSetConfirmTimeout time.Duration
	validate              validateFunc
	clients               *clientRegistry // nil when TLS/mTLS is disabled
	// serverFingerprint and advertiseAddr build enrollment invites; set only
	// when TLS is enabled.
	serverFingerprint string
	advertiseAddr     string

	// Immutable identity facts served by GET /admin/info (set once in Run,
	// before the listener starts): clients discover the daemon's home and
	// version instead of hard-coding paths on their side.
	infoStateDir string
	// workDir is the process's working directory, against which the core
	// resolves a relative path of the config (SPEC 176 §3.2).
	workDir string
	// infoResourcesDir is the absolute <state_dir>/resources — the base the
	// resource REST plane reports in `path`, so a client copies it verbatim
	// into a config's `type: local, path:` (SPEC 063; absolute by owner
	// decision, matching /admin/info.state_dir).
	infoResourcesDir string
	// The daemon's other directories (SPEC 180 §3), absolute: the core's
	// working directory, the Tailscale zone, the received Taildrop files.
	infoCoreDir      string
	infoTailscaleDir string
	infoTaildropDir  string
	// taildrop is tailscale.taildrop_dir and taildrop_owner after the start
	// checks (SPEC 181): whether Taildrop is off and who owns the files.
	taildrop taildropRoot
	// paths holds the functions that are off for a folder that is not
	// trusted (SPEC 183); nil-safe.
	paths *pathGate
	// coreDirPending: the process did not enter core.dir at start (SPEC 183
	// §4.6); the first start of the core whose check passes enters it.
	// Guarded by applyAccess.
	coreDirPending bool
	// tailscaleGCOff is tailscale.state_gc: false (SPEC 180 §6).
	tailscaleGCOff bool
	// convertedConfig is daemon.json read in the old form, written in
	// sections when the core first reaches started (SPEC 180 §7.1); nil
	// once written or when there is nothing to write.
	convertedConfig *DaemonConfig
	// coreLog bounds the core's own log file (SPEC 180 §5); nil = none.
	coreLog *coreLogRotator
	// infoLogPath is the ACTUAL rotated-log path the daemon writes (daemon.json
	// log_file override included). Empty = no log file at all (a dev/terminal
	// run) — /admin/info then advertises none and /admin/logs answers 404.
	infoLogPath string
	infoTLS     bool
	startedAt   time.Time
	// executable names the running binary and its sha256 (SPEC 100): a
	// client compares hashes, not paths, to tell whether the daemon runs
	// the same core as its own — the service executes a root-owned copy.
	executable *executableIdentity
	// platform is the platform card (SPEC 127): the binary's goos/goarch and
	// release asset, the host's init system and whether this process is its
	// service; read once in Run.
	platform platformInfo

	// Observability plane (SPEC 065). memory is nil-safe only through
	// newController; profiles holds the mutable pprof state (in-flight
	// recording, block/mutex rates) and is deliberately per-daemon, never
	// persisted.
	memory   *memoryCache
	profiles profilePlane

	// clientInfo is the IP → device directory (SPEC 066); nil until wired, and
	// the routes are registered only when it is set.
	clientInfo *clientInfo

	// host is the host telemetry cache (SPEC 068), holding the previous CPU
	// and interface samples that percentages and rates are derived from.
	host *hostCache

	// commands runs daemon.json's named commands (SPEC 128); nil when none
	// are configured, and the routes are registered only when it is set.
	commands *commandRunner

	// tailscaleGC collects unused Tailscale state directories (SPEC 176);
	// nil = no collection (unit tests that do not need it).
	tailscaleGC *tailscaleGC

	// hooks runs the admin's lifecycle scripts (SPEC 135); nil when the
	// platform has none — every call on a nil runner is a no-op.
	hooks *hookRunner

	applyAccess sync.Mutex
	// closed is set (under applyAccess) by the daemon teardown: admin requests
	// that were queued behind the mutex must not touch the service afterwards.
	closed bool

	stateAccess      sync.Mutex
	activeContent    string
	activeSHA        string
	running          bool
	lastError        string
	interruptedApply bool
	// The record of the last exit on the core close deadline (under
	// stateAccess), and the deadline itself; a nil deadline arms none (unit
	// tests of the pipeline). SPEC 182.
	coreCloseTimeout *coreCloseTimeout
	closeDeadline    *closeDeadline
}

func contentSHA(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// setActive records a successful swap: the daemon is running `content`.
// lastError is kept as informational history (e.g. the cause of a rollback)
// and never drives the status once running is true.
func (c *controller) setActive(content string, lastError string) {
	c.stateAccess.Lock()
	c.activeContent = content
	c.activeSHA = contentSHA(content)
	c.running = true
	c.lastError = lastError
	c.stateAccess.Unlock()
	for _, refused := range c.features.refused() {
		log.Warn("lxd: ", refused)
	}
	// G1 of the Tailscale state collection (SPEC 176): every caller has just
	// applied a config, under applyAccess.
	c.tailscaleGCApplied()
	c.writeConvertedConfig()
	if c.coreLog != nil {
		c.coreLog.follow(c.coreLogPath(content))
	}
}

// convertedConfigIdleDelay: a daemon whose core is not to start writes the
// converted daemon.json after this much running time (SPEC 180 §7.1).
const convertedConfigIdleDelay = time.Minute

// writeConvertedConfigLater writes the converted daemon.json after delay
// when the core has not started and is not failing: no last-good, or the
// recorded run-state is stopped. A core that failed keeps the old file for
// the rollback of `lxd update`.
func (c *controller) writeConvertedConfigLater(ctx context.Context, delay time.Duration) {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return
	case <-timer.C:
	}
	c.applyAccess.Lock()
	defer c.applyAccess.Unlock()
	c.stateAccess.Lock()
	failing := c.lastError != ""
	c.stateAccess.Unlock()
	if !failing {
		c.writeConvertedConfig()
	}
}

// writeConvertedConfig writes daemon.json in sections the first time the
// core has started (SPEC 180 §7.1): until then the old file stays on disk, so
// a rollback of `lxd update` to the old binary finds the file it can read.
func (c *controller) writeConvertedConfig() {
	config := c.convertedConfig
	if config == nil {
		return
	}
	c.convertedConfig = nil
	if err := WriteConvertedDaemonConfig(c.infoStateDir, *config); err != nil {
		log.Warn("lxd: daemon.json: converted in memory only: ", err)
		return
	}
	log.Info("lxd: daemon.json converted to sections (", strings.Join(config.Moved, ", "), "); the previous file is ", daemonConfigBackupFile)
}

// setFatal records a swap that left no running instance behind: active
// content is cleared so /admin/config never reports a config that is not
// actually running.
func (c *controller) setFatal(err error) {
	c.stateAccess.Lock()
	c.activeContent = ""
	c.activeSHA = ""
	c.running = false
	c.lastError = err.Error()
	c.stateAccess.Unlock()
	if c.coreLog != nil {
		c.coreLog.follow("")
	}
}

// Apply runs the full pipeline: stage → validate (subprocess, instance
// untouched on reject) → pending marker → swap instance → persist last-good,
// with an automatic rollback to last-good when the swap fails at Start time.
// Serialized: concurrent applies (REST + SIGHUP) queue behind the mutex.
func (c *controller) Apply(ctx context.Context, content string) applyResult {
	c.applyAccess.Lock()
	defer c.applyAccess.Unlock()
	if c.closed {
		return applyResult{Outcome: applyError, Err: E.New("daemon is shutting down")}
	}
	if err := c.coreDirReady(); err != nil {
		return applyResult{Outcome: applyUnavailable, Err: err}
	}

	// The core gets the config with the Tailscale paths set (SPEC 176 §3), and
	// the check sees that very text; everything stored stays the client's.
	coreContent, err := c.coreContent(content)
	if err != nil {
		return applyResult{Outcome: applyRejected, Err: err}
	}
	candidatePath, err := c.store.StageCandidate(coreContent)
	if err != nil {
		// A disk failure is not a config verdict — surface it as such, not 422.
		return applyResult{Outcome: applyError, Err: E.Cause(err, "stage candidate")}
	}
	if err = c.validate(ctx, candidatePath); err != nil {
		var infra infraError
		if errors.As(err, &infra) {
			return applyResult{Outcome: applyError, Err: err}
		}
		return applyResult{Outcome: applyRejected, Err: err}
	}
	if err = c.store.SetPending(contentSHA(content)); err != nil {
		return applyResult{Outcome: applyError, Err: E.Cause(err, "persist pending marker")}
	}
	defer c.store.ClearPending()

	// Lifecycle hooks (SPEC 135): the facts of the live core are taken BEFORE
	// the swap — they are the _PREV side of post_reload, or what post_stop
	// announces when the swap leaves nothing behind. An apply over no core is
	// a start: pre_start gates it, post_start (not post_reload) answers it.
	origin := hookOriginFrom(ctx)
	previous, wasRunning := c.liveFacts()
	if !wasRunning {
		if err = c.hooks.preStart(origin, configFacts(content, nil)); err != nil {
			c.setFatal(err)
			return applyResult{Outcome: applyFailed, Err: err}
		}
	}
	// The nodes' folders are made now, and a folder the daemon could not
	// make turns Taildrop off in the text the core gets (SPEC 181 §4.2).
	if started, startErr := c.startContentLogged(content, false); startErr == nil {
		coreContent = started
	}
	if err = c.startService(ctx, closeOperationApply, wasRunning, content, coreContent); err == nil {
		c.confirmReplacedResources()
		c.clearCoreCloseTimeout()
		// The interrupted apply is history once an apply went through
		// (SPEC 182 rule 11); a start or a rollback does not reset it.
		c.stateAccess.Lock()
		c.interruptedApply = false
		c.stateAccess.Unlock()
		_ = c.store.SetWasRunning(true)
		result := applyResult{Outcome: applyApplied}
		if saveErr := c.store.SaveLastGood(content); saveErr != nil {
			// The config is live; a failed persist only degrades the next boot.
			c.setActive(content, E.Cause(saveErr, "persist last-good").Error())
			result.Err = E.Cause(saveErr, "applied, but persisting last-good failed")
		} else {
			c.setActive(content, "")
		}
		result.Refused = c.features.refused()
		c.announceSwap(origin, previous, wasRunning, "")
		return result
	}

	applyErr := err
	// SPEC 159: a rule-set replaced while nobody could confirm it may be what
	// broke this start — the previous bytes go back before anything else runs.
	reverted := c.revertReplacedResources()
	lastGood, loaded, loadErr := c.store.LoadLastGood()
	if loadErr != nil {
		// Per the store contract an IO failure is not "no file" — but at this
		// point there is no instance either way; keep the cause visible.
		applyErr = E.Cause(applyErr, "read last-good for rollback: "+loadErr.Error())
	}
	if !loaded || (lastGood == content && reverted == 0) {
		// Nothing distinct to roll back to (no last-good, or it is the very
		// config that just failed, over the very same resources): no running
		// instance remains.
		c.setFatal(applyErr)
		c.announceFatal(previous, wasRunning, content, applyErr)
		return applyResult{Outcome: applyFailed, Err: applyErr}
	}
	// The failed start has left no core running.
	if rollbackErr := c.startCore(ctx, closeOperationApply, false, lastGood); rollbackErr != nil {
		c.setFatal(rollbackErr)
		combined := E.Cause(applyErr, "rollback also failed: "+rollbackErr.Error())
		c.announceFatal(previous, wasRunning, lastGood, combined)
		return applyResult{Outcome: applyFailed, Err: combined}
	}
	c.confirmReplacedResources()
	// The rollback left the core running: record the intent so a daemon
	// restart brings it back even if this was the very first apply.
	_ = c.store.SetWasRunning(true)
	c.setActive(lastGood, applyErr.Error())
	c.announceSwap(hookOrigin{reason: hookReasonRollback, client: origin.client}, previous, wasRunning, applyErr.Error())
	return applyResult{Outcome: applyFailed, RolledBack: true, Err: applyErr}
}

// startCore starts or reloads the core with content, the Tailscale paths
// set (SPEC 176 §3). operation and coreLive label its closes for the
// deadline (see startService).
func (c *controller) startCore(ctx context.Context, operation string, coreLive bool, content string) error {
	coreContent, err := c.startContent(content)
	if err != nil {
		return err
	}
	return c.startService(ctx, operation, coreLive, content, coreContent)
}

// tunNames is the live box's answer to "what are the tun interfaces called";
// nil for a service that cannot say (the unit tests' fake).
func (c *controller) tunNames() tunNameSource {
	if source, ok := c.service.(tunNameSource); ok {
		return source
	}
	return nil
}

// liveFacts are the facts of the running core: config facts from the active
// content plus the actual interface names from the box. ok=false when no core
// is up. Taken before a swap or a close, so the _PREV side of the next hook
// describes what existed.
func (c *controller) liveFacts() (coreFacts, bool) {
	c.stateAccess.Lock()
	content, running := c.activeContent, c.running
	c.stateAccess.Unlock()
	if !running {
		return coreFacts{}, false
	}
	return configFacts(content, c.tunNames()), true
}

// mustLiveFacts is liveFacts right after setActive, where a core is up.
func (c *controller) mustLiveFacts() coreFacts {
	facts, _ := c.liveFacts()
	return facts
}

// announceSwap fires the hook after a successful StartOrReloadService: a
// reload when a core was running before, a start otherwise.
func (c *controller) announceSwap(origin hookOrigin, previous coreFacts, wasRunning bool, errorText string) {
	current, _ := c.liveFacts()
	if wasRunning {
		c.hooks.postReload(origin, current, previous, errorText)
		return
	}
	c.hooks.postStart(origin, current, errorText)
}

// announceFatal fires post_stop(fatal) after a swap that left no core: the
// facts are those of the core that existed before the swap, or — when none
// did — of the config that did not come up.
func (c *controller) announceFatal(previous coreFacts, wasRunning bool, failedContent string, err error) {
	if !wasRunning {
		previous = configFacts(failedContent, nil)
	}
	c.hooks.postStop(hookOrigin{reason: hookReasonFatal}, previous, err.Error())
}

// resourceReferenced reports whether a config that must not lose the resource
// `name` currently references it — the active (running) config or the persisted
// last-good. It gates DELETE outright and PUT for anything but a verified
// rule-set (SPEC 063 guard B2, narrowed by SPEC 159): a named resource is
// mutable, so deleting one a live-or-recoverable config points at, or
// overwriting it with bytes nobody checked, could leave that config unable to
// start.
//
// Called under applyAccess so it cannot race an apply that adds a reference:
// either the apply's new activeContent is already visible here, or this check
// completed and the apply queues behind us.
//
// The test is a conservative substring match on `/<resources folder>/<name>`:
// it can false-positive (the token appearing in a comment or unrelated string)
// and answer "referenced" for a free name, which only ever costs an over-eager
// 409 — never a silently broken rollback, the failure that actually matters.
func (c *controller) resourceReferenced(name string) (bool, error) {
	c.stateAccess.Lock()
	active := c.activeContent
	c.stateAccess.Unlock()
	if referencesResource(active, c.infoResourcesDir, name, resourceNamesFoldCase) {
		return true, nil
	}
	lastGood, loaded, err := c.store.LoadLastGood()
	if err != nil {
		// An unreadable last-good must not be treated as "not referenced": that
		// could green-light a delete that a recoverable config depends on.
		return false, E.Cause(err, "read last-good for reference check")
	}
	if loaded && referencesResource(lastGood, c.infoResourcesDir, name, resourceNamesFoldCase) {
		return true, nil
	}
	return false, nil
}

// resourceNamesFoldCase: macOS and Windows do not tell file names apart by
// case, so another spelling of a referenced name is the same file there.
const resourceNamesFoldCase = runtime.GOOS == "darwin" || runtime.GOOS == "windows"

// referencesResource is the substring test behind resourceReferenced: the name
// in a folder called like dir (resources.dir of daemon.json, SPEC 180 §3) or
// "resources". A Windows path reaches a config with backslashes, written `\\`
// in the JSON text, so separators are folded to `/` before the match — without
// that the guard never fired for a config written with native Windows paths.
// A rule-set path with `{tag}` in it carries no name; it is expanded per tag.
func referencesResource(content string, dir string, name string, foldCase bool) bool {
	if dir != "" && len(localRuleSetTags(content, filepath.Join(dir, name))) > 0 {
		return true
	}
	if strings.ContainsRune(content, '\\') {
		content = strings.ReplaceAll(content, `\\`, "/")
		content = strings.ReplaceAll(content, `\`, "/")
	}
	folder := filepath.Base(dir)
	if foldCase {
		content, folder, name = strings.ToLower(content), strings.ToLower(folder), strings.ToLower(name)
	}
	return strings.Contains(content, "/resources/"+name) || strings.Contains(content, "/"+folder+"/"+name)
}

// Rollback re-applies last-good directly, skipping validation: it is the
// emergency path and its content already passed the pipeline once.
func (c *controller) Rollback(ctx context.Context) (applyResult, bool) {
	return c.rollbackAs(ctx, closeOperationRollback)
}

// rollbackAs is Rollback with the operation the close deadline names.
func (c *controller) rollbackAs(ctx context.Context, operation string) (applyResult, bool) {
	c.applyAccess.Lock()
	defer c.applyAccess.Unlock()
	if c.closed {
		return applyResult{Outcome: applyError, Err: E.New("daemon is shutting down")}, true
	}
	lastGood, loaded, loadErr := c.store.LoadLastGood()
	if loadErr != nil {
		// An unreadable last-good is an infrastructure failure, not "nothing
		// recorded" — a 404 would mislead the launcher into a full re-apply.
		return applyResult{Outcome: applyError, Err: E.Cause(loadErr, "read last-good")}, true
	}
	if !loaded {
		return applyResult{}, false
	}
	if err := c.coreDirReady(); err != nil {
		return applyResult{Outcome: applyUnavailable, Err: err}, true
	}
	// With a live core this is a reload of last-good (post_reload, reason
	// rollback); without one it is a start (pre_start gate, post_start).
	origin := hookOriginFrom(ctx)
	previous, wasRunning := c.liveFacts()
	if wasRunning {
		origin.reason = hookReasonRollback
	} else {
		origin.reason = hookReasonStart
		if err := c.hooks.preStart(origin, configFacts(lastGood, nil)); err != nil {
			c.setFatal(err)
			return applyResult{Outcome: applyFailed, Err: err}, true
		}
	}
	err := c.startCore(ctx, operation, wasRunning, lastGood)
	if err != nil && c.revertReplacedResources() > 0 {
		// SPEC 159: last-good did not come up over an unconfirmed rule-set;
		// once more over the bytes it is known to start with.
		err = c.startCore(ctx, operation, false, lastGood)
	}
	if err != nil {
		c.setFatal(err)
		c.announceFatal(previous, wasRunning, lastGood, err)
		return applyResult{Outcome: applyFailed, Err: err}, true
	}
	c.confirmReplacedResources()
	c.clearCoreCloseTimeout()
	_ = c.store.SetWasRunning(true)
	c.setActive(lastGood, "")
	c.announceSwap(origin, previous, wasRunning, "")
	return applyResult{Outcome: applyApplied}, true
}

// Start brings the core up from the recorded last-good without a new config —
// the counterpart to Stop, letting the launcher own the core's lifecycle
// independently of which config is loaded. Returns false when there is no
// last-good to start from.
func (c *controller) Start(ctx context.Context) (applyResult, bool) {
	return c.rollbackAs(ctx, closeOperationStart)
}

// Stop tears the core instance down while the daemon, its control channel and
// all client connections stay up. Records the stopped intent so a restart
// does not silently bring the core back.
func (c *controller) Stop() error {
	return c.stopFrom(hookOrigin{reason: hookReasonStop})
}

// stopFrom is Stop with the hook origin (the REST client's name).
func (c *controller) stopFrom(origin hookOrigin) error {
	c.applyAccess.Lock()
	defer c.applyAccess.Unlock()
	if c.closed {
		return E.New("daemon is shutting down")
	}
	previous, wasRunning := c.liveFacts()
	_ = c.store.SetWasRunning(false)
	if err := (labelledService{control: c, operation: closeOperationStop}).CloseService(); err != nil {
		return err
	}
	c.stateAccess.Lock()
	c.running = false
	c.activeContent = ""
	c.activeSHA = ""
	c.lastError = ""
	c.stateAccess.Unlock()
	if c.coreLog != nil {
		c.coreLog.follow("")
	}
	if wasRunning {
		c.hooks.postStop(origin, previous, "")
	}
	return nil
}
