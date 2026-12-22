package masque

// lx: SPEC 198 — the tunnel of masque-client comes up in the background after
// post-start, and a dial before that is refused as "endpoint is not ready
// yet". The `tools` commands start the endpoint of -o themselves and wait for
// the tunnel here before they dial.

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
)

var _ adapter.EndpointReadyWaiter = (*ClientEndpoint)(nil)

// WaitEndpointReady waits until the tunnel is up, as a dial does: a tunnel
// asleep by lx.masque.idle_timeout (SPEC 110) is woken, an on_demand one is
// resumed. The deadline is the caller's.
func (c *ClientEndpoint) WaitEndpointReady(ctx context.Context) error {
	handled, err := c.idleLx.dial(ctx)
	if handled {
		return err
	}
	if c.onDemand {
		c.client.Resume()
	}
	return c.client.WaitReady(ctx)
}

var _ adapter.EndpointNotReadyReporter = (*ClientEndpoint)(nil)

// EndpointNotReady mirrors the refusal of waitReady (SPEC 019, K1): without
// on_demand a dial is refused while the tunnel is down. A tunnel asleep by
// lx.masque.idle_timeout is woken and waited for by the dial, not refused.
func (c *ClientEndpoint) EndpointNotReady() bool {
	return !c.onDemand && !c.idleLx.isPending() && !c.client.Ready()
}
