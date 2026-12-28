package masque

// lx: SPEC 198 — the tunnel of masque-client comes up in the background after
// post-start. The `tools` commands start the endpoint of -o themselves and
// wait for the tunnel here before they dial: their deadline is their own, and
// their delay measurement is not held by the endpoint (SPEC 110 §15, G6).

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
)

var _ adapter.EndpointReadyWaiter = (*ClientEndpoint)(nil)

// WaitEndpointReady waits until the tunnel is up, as a dial does: a tunnel
// asleep by lx.masque.idle_timeout (SPEC 110) is woken, an on_demand one is
// resumed. The deadline is the caller's.
func (c *ClientEndpoint) WaitEndpointReady(ctx context.Context) error {
	if c.onDemand {
		c.SetKeepIdleConnections(true)
	}
	handled, err := c.idleLx.dial(ctx)
	if handled {
		return err
	}
	return c.client.WaitReady(ctx)
}

var _ adapter.EndpointNotReadyReporter = (*ClientEndpoint)(nil)

// EndpointNotReady reports a tunnel that is down or coming up (SPEC 019, K1):
// a delay measurement is refused at once then (SPEC 110 §15, G6), while a user
// connection without on_demand waits for a tunnel that is coming up. An
// on_demand tunnel refuses until the reference manager has woken it. A tunnel
// asleep by lx.masque.idle_timeout is woken and waited for by every dial, not
// refused.
func (c *ClientEndpoint) EndpointNotReady() bool {
	return !c.idleLx.isPending() && !c.client.Ready()
}
