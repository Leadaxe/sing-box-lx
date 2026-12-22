package ikev2

// lx: SPEC 198 — the IKEv2 tunnel comes up in the background after
// post-start, and a dial before that is refused as "endpoint is not ready
// yet". The `tools` commands start the endpoint of -o themselves and wait for
// the tunnel here before they dial.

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

// EndpointNotReady mirrors the refusal of a dial (SPEC 019, K1): without
// on_demand a dial is refused while the tunnel is down. A terminal error, such
// as rejected credentials, is not a tunnel that is coming up.
func (c *ClientEndpoint) EndpointNotReady() bool {
	if c.onDemand || c.client.Status().TerminalError != nil {
		return false
	}
	return !c.ready() || !c.client.Ready()
}
