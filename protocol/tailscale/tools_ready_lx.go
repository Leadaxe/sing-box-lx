//go:build with_tailscale

package tailscale

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
)

var _ adapter.EndpointReadyWaiter = (*Endpoint)(nil)

// WaitEndpointReady waits until the node is online. lx: SPEC 198 — a `tools`
// command starts the endpoint of -o itself, and no reference manager runs there to
// wake an on_demand node. The deadline is the caller's.
func (t *Endpoint) WaitEndpointReady(ctx context.Context) error {
	if !t.started.Load() {
		return t.notReadyLx()
	}
	if t.onDemand {
		t.SetKeepIdleConnections(true)
	}
	return t.client.WaitReady(ctx)
}
