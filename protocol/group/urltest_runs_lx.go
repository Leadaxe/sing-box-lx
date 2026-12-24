package group

// lx:begin SPEC 168 runs of a group and the probe of a member that is a group
//
// The common layer of the checks (ALGORITHM of SPEC 168, §4.1–§4.4):
//
//   - one run of a group is in flight at a time. A forced run asked for while a
//     forced run is in flight joins it and takes its result (R1); asked for while
//     a scheduled run is in flight, it waits for its end and then runs (R2); asked
//     for less than forcedReuse after the end of the previous forced run, it takes
//     that result and probes nothing (R3). A tick that finds a run in flight is
//     skipped (R4). The wait and the run end with the request or the group (R5);
//   - a forced run answers other requests only when it is whole and went in the
//     network of now: a run cut short by its own request, and a run started before
//     the last network change signal, are neither joined nor reused (R1, R3, N1);
//   - a member that is a group is probed with one request through it (G1, G3).
//     The exception is a forced run that reached a urltest member: the member
//     runs its own forced run (G2). A selector is never expanded.

import (
	"context"
	"maps"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	N "github.com/sagernet/sing/common/network"
)

// forcedReuse is R: the age up to which the result of a forced run answers the
// next request for one (R3). A variable for the tests of the package.
var forcedReuse = 5 * time.Second

// runGate is the state of the runs of one group.
type runGate struct {
	access sync.Mutex
	// running and forced describe the run in flight, run is that run.
	running bool
	forced  bool
	run     *groupRun
	// lastForced is the last whole forced run, lastForcedEnd the rrClock reading
	// of its end.
	lastForced    *groupRun
	lastForcedEnd int64
	// signals counts the network change signals the group got (N1).
	signals uint64
	// lastEnd is the rrClock reading of the end of the last scheduled or forced
	// run that was not skipped as too soon (SPEC 168 §6, last_check_time of
	// balancer and failover; SPEC 019 §6.2, of the hold).
	lastEnd int64
	// tickSkipped is set by a scheduled run that tickTooSoon skipped.
	tickSkipped atomic.Bool
	// slotWrite is held by a write of the self-heal into a slot (rrWriteSlot); a
	// run that starts waits for the write in progress.
	slotWrite sync.Mutex
}

// groupRun is one run of a group.
type groupRun struct {
	forced bool
	// recheck marks a recheck of the members that were not ready (SPEC 019, K3):
	// a tick that finds it in flight waits for its end.
	recheck bool
	// signals is the count of the network change signals known at the start.
	signals uint64
	// done is closed at the end of the run; whole and result are written before.
	done   chan struct{}
	whole  bool // the run was not cut short by its context
	result map[string]uint16
}

// answers reports whether the run answers a request that knows of signals network
// changes.
func (r *groupRun) answers(signals uint64) bool {
	return r.forced && r.whole && r.signals >= signals
}

type runSignalsKey struct{}

// withRunSignalsLx carries the count of the network change signals into the forced
// runs of the nested groups (G2). Every group gets every signal, so the counts of
// a parent and a member agree: when the run of the parent reaches the member
// before the signal does, the run of the member already answers that signal
// (scenario 17).
func withRunSignalsLx(ctx context.Context, signals uint64) context.Context {
	return context.WithValue(ctx, runSignalsKey{}, signals)
}

func runSignalsLx(ctx context.Context) uint64 {
	signals, _ := ctx.Value(runSignalsKey{}).(uint64)
	return signals
}

// runContext is the context of a run asked for on ctx: it ends with the request
// and with the group (R5, 050).
func (g *URLTestGroup) runContext(ctx context.Context) (context.Context, func()) {
	runCtx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(g.ctx, cancel)
	return runCtx, func() {
		stop()
		cancel()
	}
}

// runLx is the entry of every run of the group asked for from outside: the
// ticker, the API, the network change, the valve (S11), a parent group.
func (g *URLTestGroup) runLx(ctx context.Context, force bool) (map[string]uint16, error) {
	if force && manualRunLx(ctx) {
		g.penaltyResetAll() // SPEC 168, S7 — the start of a manual test of the group or of its parent
	}
	ctx, release := g.runContext(ctx)
	defer release()
	gate := &g.runs
	var signals uint64
	for {
		gate.access.Lock()
		signals = max(gate.signals, runSignalsLx(ctx))
		if !gate.running {
			break
		}
		run := gate.run
		gate.access.Unlock()
		if !force && !run.recheck {
			return make(map[string]uint16), nil // R4
		}
		select {
		case <-run.done:
		case <-ctx.Done():
			return make(map[string]uint16), nil // R5
		}
		if run.answers(signals) { // R1
			return maps.Clone(run.result), nil
		}
		// R2: the scheduled run ended — or a forced one that does not answer this
		// request; go round for a forced run.
	}
	if force && gate.lastForced != nil && gate.lastForced.answers(signals) && time.Since(rrTime(gate.lastForcedEnd)) < forcedReuse { // R3
		result := gate.lastForced.result
		gate.access.Unlock()
		return maps.Clone(result), nil
	}
	if ctx.Err() != nil || g.ctx.Err() != nil {
		gate.access.Unlock()
		return make(map[string]uint16), nil // R5: a request that left or a closed group starts nothing
	}
	run := gate.begin(force, signals)
	gate.access.Unlock()
	gate.slotWrite.Lock() // a write of a slot in progress ends first, a later one sees the run
	gate.slotWrite.Unlock()

	result, err := g.urlTest(withRunSignalsLx(ctx, signals), force)

	gate.access.Lock()
	defer gate.access.Unlock()
	run.whole = ctx.Err() == nil
	run.result = maps.Clone(result)
	now := rrClock(time.Now())
	if run.forced && run.whole {
		gate.lastForced, gate.lastForcedEnd = run, now
	}
	if !gate.tickSkipped.Load() {
		gate.lastEnd = now
	}
	gate.end()
	return result, err
}

// begin starts a run; the caller holds access and found no run in flight.
func (gate *runGate) begin(force bool, signals uint64) *groupRun {
	run := &groupRun{forced: force, signals: signals, done: make(chan struct{})}
	gate.running, gate.forced, gate.run = true, force, run
	gate.tickSkipped.Store(false)
	return run
}

// end ends the run in flight; the caller holds access.
func (gate *runGate) end() {
	close(gate.run.done)
	gate.running, gate.run = false, nil
}

// noteSignals takes the count of the network change signals after one of them. Two
// signals at once may come here out of order: the greater count stays.
func (gate *runGate) noteSignals(signals uint64) {
	gate.access.Lock()
	defer gate.access.Unlock()
	gate.signals = max(gate.signals, signals)
}

// knownSignals is the count of the network change signals the group got.
func (gate *runGate) knownSignals() uint64 {
	gate.access.Lock()
	defer gate.access.Unlock()
	return gate.signals
}

// inFlight reports whether a run of the group is in flight.
func (gate *runGate) inFlight() bool {
	gate.access.Lock()
	defer gate.access.Unlock()
	return gate.running
}

// runGated runs fn as a run of the group that is not forced, unless a run is in
// flight (a complaint, C4) or claim, called at the start of the run, refuses; nil
// refuses nothing. It reports whether fn ran.
func (g *URLTestGroup) runGated(claim func() bool, fn func()) bool {
	gate := &g.runs
	gate.access.Lock()
	if gate.running || claim != nil && !claim() {
		gate.access.Unlock()
		return false
	}
	gate.begin(false, gate.signals)
	gate.access.Unlock()
	defer func() {
		gate.access.Lock()
		gate.end()
		gate.access.Unlock()
	}()
	if g.checking.Swap(true) {
		return false
	}
	defer g.checking.Store(false)
	fn()
	return true
}

// testGroupMemberLx takes a member of a batch that is a group, or one the run over
// every member probes first (S1); false leaves an ordinary node to the upstream
// batch. The first probes take their places in the batch before any other probe
// is started.
func (b *urlTestBatch) testGroupMemberLx(detour adapter.Outbound, link string, interval time.Duration, force bool) bool {
	tag := detour.Tag()
	first := firstProbesLx(b.ctx)
	isFirst := first.has(tag)
	if !isFirst {
		first.wait(b.ctx) // S1: every first probe has its place
	}
	group, isGroup := detour.(adapter.OutboundGroup)
	if !isGroup {
		if !isFirst {
			return false
		}
		b.checked[tag] = true
		b.goRequestLx(tag, detour, link, interval, force, first)
		return true
	}
	b.checked[tag] = true
	b.groups = append(b.groups, group)
	if nested, isURLTest := detour.(*URLTest); isURLTest && force && nested.group != nil && !singleRequestLx(b.ctx) {
		// G2: the forced run reached a urltest member — its own forced run.
		b.batch.Go(tag, func() (any, error) {
			first.started(tag)
			nestedResult, _ := nested.group.runLx(b.ctx, true)
			b.access.Lock()
			maps.Copy(b.result, nestedResult)
			b.access.Unlock()
			return nil, nil
		})
		return true
	}
	b.goRequestLx(tag, detour, link, interval, force, first)
	return true
}

// goRequestLx probes detour with one request through it (G1, G3; a first probe of
// S1). An answer is the history of the leaf the member resolves to when the
// request ends: a group may have moved to another node on the way (its own
// retry). A failure is the history of the leaf it resolved to before the request:
// a group that erased that record and re-selected at once already points at a node
// this request never went through. For a node both leaves are its tag.
func (b *urlTestBatch) goRequestLx(tag string, detour adapter.Outbound, link string, interval time.Duration, force bool, first *firstProbes) {
	before := RealTag(detour, N.NetworkTCP)
	if !force && before != "" {
		if history := b.history.LoadURLTestHistory(before); history != nil && time.Since(history.Time) < interval {
			first.started(tag)
			return
		}
	}
	b.batch.Go(tag, func() (any, error) {
		first.started(tag)
		testResult := probeOnceLx(b.ctx, C.TCPTimeout, link, detour)
		if testResult.err != nil {
			if b.ctx.Err() != nil || before == "" {
				return nil, nil
			}
			b.logger.Debug("outbound ", tag, " unavailable: ", testResult.err)
			probeFailedMemberLx(b.ctx, tag, before, testResult.err)
			b.access.Lock()
			b.deleted = append(b.deleted, before)
			b.access.Unlock()
			return nil, nil
		}
		leaf := RealTag(detour, N.NetworkTCP)
		if leaf == "" {
			return nil, nil
		}
		b.logger.Debug("outbound ", tag, " available: ", testResult.delay, "ms")
		b.access.Lock()
		b.stored[leaf] = &adapter.URLTestHistory{
			Time:  time.Now(),
			Delay: testResult.delay,
		}
		b.result[leaf] = testResult.delay
		b.access.Unlock()
		probeAliveLx(b.ctx, leaf, testResult.delay)
		return nil, nil
	})
}

// probeOnceLx is one probe through detour that ends within timeout even when the
// node does not observe its context, as the probe of the upstream batch.
func probeOnceLx(ctx context.Context, timeout time.Duration, link string, detour adapter.Outbound) urlTestResult {
	testCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	done := make(chan urlTestResult, 1)
	go func() {
		delay, err := urltest.URLTest(testCtx, link, detour)
		done <- urlTestResult{delay, err}
	}()
	select {
	case result := <-done:
		return result
	case <-testCtx.Done():
		return urlTestResult{err: testCtx.Err()}
	}
}

// --- the erasure at the end of a batch ----------------------------------------------
//
// The upstream batch erases the history of every node whose probe failed in it
// when the batch ends, and a batch of a large group ends minutes after its first
// probes. The history is one per core (A4): a record another group, or a recheck,
// made after that probe failed is newer knowledge about the node and stays.

type failedTimesKey struct{}

// failedTimes keeps, per leaf, when its probe of the batch failed.
type failedTimes struct {
	access sync.Mutex
	at     map[string]time.Time
}

// withFailedTimesLx attaches the failure times of a new batch.
func withFailedTimesLx(ctx context.Context) context.Context {
	return context.WithValue(ctx, failedTimesKey{}, &failedTimes{at: make(map[string]time.Time)})
}

// noteFailedLx records that the probe of leaf failed now.
func noteFailedLx(ctx context.Context, leaf string) {
	times, _ := ctx.Value(failedTimesKey{}).(*failedTimes)
	if times == nil {
		return
	}
	times.access.Lock()
	times.at[leaf] = time.Now()
	times.access.Unlock()
}

// updateHistoryLx writes the history of a batch that ended: stored is written,
// deleted is erased, except the leaves whose record was made after their probe of
// the batch failed.
func updateHistoryLx(ctx context.Context, history *urltest.HistoryStorage, stored map[string]*adapter.URLTestHistory, deleted []string) {
	times, _ := ctx.Value(failedTimesKey{}).(*failedTimes)
	if times == nil {
		history.UpdateURLTestHistory(stored, deleted)
		return
	}
	times.access.Lock()
	defer times.access.Unlock()
	history.UpdateURLTestHistoryKeepNewerLx(stored, deleted, times.at)
}

type singleRequestKey struct{}

// withSingleRequestLx marks the probes of ctx as those of a run that is not
// forced: a urltest member gets one request through it whatever the age of its
// history, and its own forced run does not start (G1). The probes of the walk and
// of the confirmation, and those of a complaint, ignore the age of the history
// and are not a forced run of the parent.
func withSingleRequestLx(ctx context.Context) context.Context {
	return context.WithValue(ctx, singleRequestKey{}, true)
}

func singleRequestLx(ctx context.Context) bool {
	single, _ := ctx.Value(singleRequestKey{}).(bool)
	return single
}

// lx:end SPEC 168
