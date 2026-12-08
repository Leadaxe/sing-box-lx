package group

// lx:begin SPEC 168 the status of a urltest group
//
// What the daemon reads from a urltest group by a type assertion (ALGORITHM of
// SPEC 168, §11 item 22): the penalties of the members with the halving applied,
// the tolerance and the hold, the interval and the state of the runs. balancer and
// failover keep no penalties and no tolerance: they report zeros, except the
// interval and the state of the runs.

import (
	"time"

	N "github.com/sagernet/sing/common/network"
)

// fastestLx reports whether the group is fastest or its hold.
func (s *URLTest) fastestLx() bool {
	return s.balancer == nil && !s.ordered
}

// KeepsSelectionOnOpenErrorLx tells the router not to erase history or re-select
// after an open through the group failed (route/conntest_lx.go): in fastest and
// the hold only the probes move the selection (I8, S5).
func (s *URLTest) KeepsSelectionOnOpenErrorLx() bool {
	return s.fastestLx()
}

// PenaltiesLx is member tag (as All reports it) → the penalties of the member now,
// the halving applied (S7); only the members with penalties.
func (s *URLTest) PenaltiesLx() map[string]int32 {
	group := s.group
	if group == nil || !s.fastestLx() {
		return nil
	}
	now := time.Now()
	var penalties map[string]int32
	for _, member := range group.outbounds {
		leaf := RealTag(member, N.NetworkTCP)
		if leaf == "" {
			continue
		}
		if count := group.penaltyAt(leaf, now); count > 0 {
			if penalties == nil {
				penalties = make(map[string]int32)
			}
			penalties[member.Tag()] = count
		}
	}
	return penalties
}

// ToleranceLx is the tolerance in ms and whether the group holds its member
// (tolerance: false); the hold reports no tolerance.
func (s *URLTest) ToleranceLx() (ms uint16, hold bool) {
	if !s.fastestLx() {
		return 0, false
	}
	if s.hold {
		return 0, true
	}
	if s.group != nil {
		return s.group.tolerance, false
	}
	return s.tolerance, false
}

// IntervalLx is the interval of the runs of the group.
func (s *URLTest) IntervalLx() time.Duration {
	if s.group != nil {
		return s.group.interval
	}
	return s.interval
}

// RunStateLx is the state of the runs: whether a run is in flight and whether it
// is forced, whether the run in flight moved a network urgently (S9), and the end
// of the last run (zero before the first one): in fastest the run over every
// member; in the hold that run or the scheduled check of the held members,
// whichever ended later; in balancer and failover their scheduled or forced run
// (a tick skipped as too soon and a complaint are not runs).
func (s *URLTest) RunStateLx() (running bool, forced bool, urgent bool, lastEnd time.Time) {
	group := s.group
	if group == nil {
		return false, false, false, time.Time{}
	}
	gate := &group.runs
	gate.access.Lock()
	running, forced = gate.running, gate.forced
	lastRun := gate.lastEnd
	gate.access.Unlock()
	if !s.fastestLx() {
		if lastRun != 0 {
			lastEnd = rrTime(lastRun)
		}
		return running, forced, false, lastEnd
	}
	_, urgent, mark := group.urgent.state()
	if s.hold && lastRun > mark {
		// SPEC 019 §6.2 — while the held members answer, the scheduled run probes
		// only them (H2) and never reaches the run over every member: it is a
		// check all the same.
		mark = lastRun
	}
	if mark != 0 {
		lastEnd = rrTime(mark)
	}
	return running, forced, urgent, lastEnd
}

// lx:end SPEC 168
