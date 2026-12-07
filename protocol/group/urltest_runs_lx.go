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
//     skipped (R4). The wait ends with the request or the group (R5);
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
	// running, forced and done describe the run in flight; done is closed at
	// its end.
	running bool
	forced  bool
	done    chan struct{}
	// lastForcedEnd is the rrClock reading of the end of the last forced run,
	// lastForcedResult its result.
	lastForcedEnd    int64
	lastForcedResult map[string]uint16
	// lastEnd is the rrClock reading of the end of the last scheduled or forced
	// run that was not skipped as too soon (SPEC 168 §6, last_check_time of
	// balancer and failover).
	lastEnd int64
	// tickSkipped is set by a scheduled run that tickTooSoon skipped.
	tickSkipped atomic.Bool
}

// notifyRunStateLx pushes a frame to the subscribers of the groups: the start
// and the end of a run and a change of the penalties change the status of the
// group (check_running, last_check_time, penalties) without a history write.
func (g *URLTestGroup) notifyRunStateLx() {
	if g.history != nil {
		g.history.NotifyUpdated()
	}
}

// runLx is the entry of every run of the group asked for from outside: the
// ticker, the API, the network change, the valve (S11), a parent group.
func (g *URLTestGroup) runLx(ctx context.Context, force bool) (map[string]uint16, error) {
	if force && manualRunLx(ctx) {
		g.penaltyResetAll() // SPEC 168, S7 — the start of a manual test of the group or of its parent
	}
	gate := &g.runs
	for {
		gate.access.Lock()
		if !gate.running {
			break
		}
		done, joinable := gate.done, gate.forced
		gate.access.Unlock()
		if !force {
			return make(map[string]uint16), nil // R4
		}
		select {
		case <-done:
		case <-ctx.Done():
			return make(map[string]uint16), nil // R5
		case <-g.ctx.Done():
			return make(map[string]uint16), nil // R5
		}
		if joinable { // R1
			gate.access.Lock()
			result := gate.lastForcedResult
			gate.access.Unlock()
			return maps.Clone(result), nil
		}
		// R2: the scheduled run ended, go round for the forced one.
	}
	if force && gate.lastForcedEnd != 0 && time.Since(rrTime(gate.lastForcedEnd)) < forcedReuse { // R3
		result := gate.lastForcedResult
		gate.access.Unlock()
		return maps.Clone(result), nil
	}
	gate.running, gate.forced, gate.done = true, force, make(chan struct{})
	gate.tickSkipped.Store(false)
	gate.access.Unlock()
	g.notifyRunStateLx()

	result, err := g.urlTest(ctx, force)

	gate.access.Lock()
	now := rrClock(time.Now())
	if force {
		gate.lastForcedEnd = now
		gate.lastForcedResult = maps.Clone(result)
	}
	if !gate.tickSkipped.Load() {
		gate.lastEnd = now
	}
	gate.running = false
	close(gate.done)
	gate.access.Unlock()
	g.notifyRunStateLx()
	return result, err
}

// runGated runs fn as a run of the group that is not forced, unless a run is in
// flight (a complaint, C4). It reports whether fn ran.
func (g *URLTestGroup) runGated(fn func()) bool {
	gate := &g.runs
	gate.access.Lock()
	if gate.running {
		gate.access.Unlock()
		return false
	}
	gate.running, gate.forced, gate.done = true, false, make(chan struct{})
	gate.access.Unlock()
	g.notifyRunStateLx()
	defer func() {
		gate.access.Lock()
		gate.running = false
		close(gate.done)
		gate.access.Unlock()
		g.notifyRunStateLx()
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
		testCtx, cancel := context.WithTimeout(b.ctx, C.TCPTimeout)
		defer cancel()
		testChan := make(chan urlTestResult, 1)
		go func() {
			delay, testErr := urltest.URLTest(testCtx, link, detour)
			testChan <- urlTestResult{delay, testErr}
		}()
		var testResult urlTestResult
		select {
		case testResult = <-testChan:
		case <-testCtx.Done():
			testResult.err = testCtx.Err()
		}
		if testResult.err != nil {
			if b.ctx.Err() != nil || before == "" {
				return nil, nil
			}
			b.logger.Debug("outbound ", tag, " unavailable: ", testResult.err)
			probeFailedLx(b.ctx, before)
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
