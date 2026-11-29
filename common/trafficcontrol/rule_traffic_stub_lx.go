//go:build !with_lx_command

package trafficcontrol

// lx: SPEC 167 — without with_lx_command nothing reads the per-rule traffic, so
// a closing connection adds nothing.

type ruleTrafficLx struct{}

func (t *ruleTrafficLx) add(metadata *TrackerMetadata) {}
