package daemon

import (
	"context"
	"time"

	"github.com/sagernet/sing-box/common/lxprobe"
)

// probeCoreLx is what a measurement of one node needs to wake it and wait for its
// tunnel (SPEC 015 §3.8).
func (i *Instance) probeCoreLx() lxprobe.Core {
	return lxprobe.Core{Context: i.ctx, Outbounds: i.outboundManager, Endpoints: i.endpointManager}
}

// prepareProbeLx is lxprobe.Core.Prepare for a call: the wait ends with the call and
// with the core. deadline is that of the caller's own timeout, zero without one: a
// deadline of the call itself is no such timeout, it takes the answer away with it, so
// the wait keeps its own bound then.
func (i *Instance) prepareProbeLx(call context.Context, deadline time.Time, tag string) (*lxprobe.Node, error) {
	ctx, cancel := context.WithCancel(i.ctx)
	defer cancel()
	defer context.AfterFunc(call, cancel)()
	if !deadline.IsZero() {
		var cancelDeadline context.CancelFunc
		ctx, cancelDeadline = context.WithDeadline(ctx, deadline)
		defer cancelDeadline()
	}
	return i.probeCoreLx().Prepare(ctx, tag)
}
