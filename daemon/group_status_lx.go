package daemon

// lx:begin SPEC 168 the status of a urltest group in GetGroup (the lean list of GetGroups / SubscribeGroups drops it)

import "time"

// urlTestStatusLx is what readGroups reads from a urltest group (protocol/group,
// urltest_status_lx.go): the tolerance and the hold, the interval, the state of
// the runs and the penalties of the members.
type urlTestStatusLx interface {
	ToleranceLx() (ms uint16, hold bool)
	IntervalLx() time.Duration
	RunStateLx() (running bool, forced bool, urgent bool, lastEnd time.Time)
	PenaltiesLx() map[string]int32
}

// fillURLTestStatusLx fills the SPEC 168 fields of the status of group g.
func fillURLTestStatusLx(g *Group, provider urlTestStatusLx) {
	tolerance, hold := provider.ToleranceLx()
	g.Tolerance = int32(tolerance)
	g.Hold = hold
	g.IntervalSeconds = int64(provider.IntervalLx() / time.Second)
	running, forced, urgent, lastEnd := provider.RunStateLx()
	g.CheckRunning, g.CheckForced, g.CheckUrgent = running, forced, urgent
	if !lastEnd.IsZero() {
		g.LastCheckTime = lastEnd.Unix()
	}
}

// lx:end SPEC 168
