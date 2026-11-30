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
}

// runLx is the entry of every run of the group asked for from outside: the
// ticker, the API, the network change, the valve of SPEC 054, a parent group.
func (g *URLTestGroup) runLx(ctx context.Context, force bool) (map[string]uint16, error) {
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
	gate.access.Unlock()

	result, err := g.urlTest(ctx, force)

	gate.access.Lock()
	if force {
		gate.lastForcedEnd = rrClock(time.Now())
		gate.lastForcedResult = maps.Clone(result)
	}
	gate.running = false
	close(gate.done)
	gate.access.Unlock()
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
	defer func() {
		gate.access.Lock()
		gate.running = false
		close(gate.done)
		gate.access.Unlock()
	}()
	if g.checking.Swap(true) {
		return false
	}
	defer g.checking.Store(false)
	fn()
	return true
}

// testGroupMemberLx takes a member of a batch that is a group; false leaves an
// ordinary node to the upstream batch.
func (b *urlTestBatch) testGroupMemberLx(detour adapter.Outbound, link string, interval time.Duration, force bool) bool {
	group, isGroup := detour.(adapter.OutboundGroup)
	if !isGroup {
		return false
	}
	tag := detour.Tag()
	b.checked[tag] = true
	b.groups = append(b.groups, group)
	if nested, isURLTest := detour.(*URLTest); isURLTest && force && nested.group != nil {
		// G2: the forced run reached a urltest member — its own forced run.
		b.batch.Go(tag, func() (any, error) {
			nestedResult, _ := nested.group.runLx(b.ctx, true)
			b.access.Lock()
			maps.Copy(b.result, nestedResult)
			b.access.Unlock()
			return nil, nil
		})
		return true
	}
	// G1, G3: one request through the group. Its result is the history of the
	// leaf the group resolves to when the request ends.
	if !force {
		if leaf := RealTag(detour, N.NetworkTCP); leaf != "" {
			if history := b.history.LoadURLTestHistory(leaf); history != nil && time.Since(history.Time) < interval {
				return true
			}
		}
	}
	b.batch.Go(tag, func() (any, error) {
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
		leaf := RealTag(detour, N.NetworkTCP)
		if leaf == "" {
			return nil, nil
		}
		if testResult.err != nil {
			if b.ctx.Err() != nil {
				return nil, nil
			}
			b.logger.Debug("outbound ", tag, " unavailable: ", testResult.err)
			probeFailedLx(b.ctx, leaf)
			b.access.Lock()
			b.deleted = append(b.deleted, leaf)
			b.access.Unlock()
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
		probeAliveLx(b.ctx, leaf)
		return nil, nil
	})
	return true
}

// lx:end SPEC 168
