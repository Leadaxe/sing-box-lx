package daemon

import (
	"context"

	"github.com/sagernet/sing-box/common/lxprobe"
)

// probeCoreLx is what a measurement of one node needs to wake it and wait for its
// tunnel (SPEC 015 §3.8).
func (i *Instance) probeCoreLx() lxprobe.Core {
	return lxprobe.Core{Context: i.ctx, Outbounds: i.outboundManager, Endpoints: i.endpointManager}
}

// prepareProbeLx is lxprobe.Core.Prepare for a call: the wait ends with the call and
// with the core.
func (i *Instance) prepareProbeLx(call context.Context, tag string) (*lxprobe.Node, error) {
	ctx, cancel := context.WithCancel(call)
	defer cancel()
	defer context.AfterFunc(i.ctx, cancel)()
	return i.probeCoreLx().Prepare(ctx, tag)
}
