package lxsniffguard

import (
	"context"
)

// protectedTries is how many protected handshakes of a series have to fail
// before it goes without protection.
const protectedTries = 2

// series is the run of handshakes of one Node.DialSeries on one key.
type series struct {
	key         labelKey
	cleanFailed bool // a handshake without protection has failed
	failed      int  // protected handshakes that failed fast
}

// DialSeries is Dial for a node whose dial may take several handshakes in a row
// and whose protected handshake may fail by chance (lx: SPEC 204, O15). again
// tells whether there is one more after a failure. The first one goes as in
// Dial. After a fast failure the next one is protected, but for one without
// protection after two protected ones have failed: clean, then protected on a
// clean path; protected, protected, clean, then protected on a suspect one.
//
// A label moves by the success of the opposite decision, as in Dial, but one
// failure with protection is no evidence: a path goes to clean by the success
// without protection after two failures with it. Nor does it leave a pending
// pair; a handshake without protection that got no answer does, so that the
// next dial is protected.
//
// An attempt without the mark ends the series, as it is not retried in Dial.
func (n *Node) DialSeries(ctx context.Context, again func(err error) bool, do func(ctx context.Context) error) error {
	if n == nil {
		return do(ctx)
	}
	var (
		run    series
		forced *forcedDecision
	)
	for {
		attempt := n.newAttempt(forced)
		err := do(contextWithAttempt(ctx, attempt))
		forced = n.settleSeries(ctx, &run, attempt, err)
		if forced == nil || !again(err) {
			return err
		}
		n.guard.logger.Debug("sniff guard: ", forced.key.String(), ": node ", n.tag, " failed ", describe(attempt.protected), " (", err, "), retrying ", describe(forced.protect))
	}
}

// settleSeries counts the outcome of a marked attempt and returns the decision
// of the next handshake, nil when there is none.
func (n *Node) settleSeries(ctx context.Context, run *series, attempt *Attempt, err error) *forcedDecision {
	g := n.guard
	var notices []notice
	defer func() { g.runNotices(notices) }() // after the unlock
	g.access.Lock()
	defer g.access.Unlock()
	m := attempt.mark
	attempt.closed = true
	if m == nil {
		return nil
	}
	attempt.protected = m.protect
	if m.pair != nil && n.pending == m.pair {
		n.pending = nil
	}
	if m.epoch != g.epoch && g.isLocal(m.key) {
		return nil // the network changed under the dial
	}
	if run.key != m.key { // a group in the detour has picked another member
		*run = series{key: m.key}
	}
	if m.pair != nil && !m.pair.failedProtect { // in the dial before this one
		run.cleanFailed = true
	}
	l := g.label(m.key, m.start)
	if err == nil {
		if m.protect && run.cleanFailed || !m.protect && run.failed >= protectedTries {
			notices = n.pairCompleted(m, l)
		}
		return nil
	}
	if isTimeout(err) || ctx.Err() != nil {
		if !m.protect && !n.byLabel(m.key, l) {
			n.pending = &pendingPair{key: m.key, at: g.now()}
			notices = []notice{{debug: true, message: []any{"sniff guard: ", m.key.String(), ": node ", n.tag, " failed ", describe(false), ", next dial goes ", describe(true)}}}
		}
		return nil
	}
	if m.protect {
		run.failed++
	} else {
		run.cleanFailed = true
	}
	return &forcedDecision{key: m.key, protect: run.cleanFailed || run.failed < protectedTries}
}
