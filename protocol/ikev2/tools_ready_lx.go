package ikev2

// lx: SPEC 198 — the IKEv2 tunnel comes up in the background after
// post-start. The `tools` commands start the endpoint of -o themselves and
// wait for the tunnel here before they dial: their deadline is their own, and
// their delay measurement is not held by the endpoint (SPEC 110 §15).

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
)

var _ adapter.EndpointReadyWaiter = (*ClientEndpoint)(nil)

// WaitEndpointReady waits until a dial is accepted: the client configures the
// endpoint before it reports ready. An on_demand tunnel is resumed. A terminal
// error, such as rejected credentials, ends the wait at once. The deadline is
// the caller's.
func (c *ClientEndpoint) WaitEndpointReady(ctx context.Context) error {
	if c.onDemand {
		c.client.Resume()
	}
	return c.client.WaitReady(ctx)
}

var _ adapter.EndpointNotReadyReporter = (*ClientEndpoint)(nil)

// EndpointNotReady reports a tunnel that is down or coming up (SPEC 019, K1):
// a delay measurement is refused at once then, while a user connection without
// on_demand waits for it within the bring-up window (SPEC 110 §15). An on_demand
// tunnel refuses until the reference manager has woken it. A terminal error,
// such as rejected credentials, is not a tunnel that is coming up.
func (c *ClientEndpoint) EndpointNotReady() bool {
	if c.client.Status().TerminalError != nil {
		return false
	}
	return !c.ready() || !c.client.Ready()
}
