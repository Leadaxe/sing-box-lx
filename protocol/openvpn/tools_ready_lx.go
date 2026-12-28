package openvpn

// lx: SPEC 198 — the OpenVPN tunnel comes up in the background after
// post-start. The `tools` commands start the endpoint of -o themselves and
// wait for the tunnel here before they dial: their deadline is their own, and
// their delay measurement is not held by the endpoint (SPEC 110 §15).

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
)

var _ adapter.EndpointReadyWaiter = (*ClientEndpoint)(nil)

// WaitEndpointReady waits until a dial is accepted. The client reports ready
// before its tunnel configuration reaches the endpoint, so the endpoint's own
// state is awaited after it. A terminal error, such as rejected credentials,
// ends the wait at once. The deadline is the caller's.
func (c *ClientEndpoint) WaitEndpointReady(ctx context.Context) error {
	if c.onDemand {
		c.client.Resume()
	}
	err := c.client.WaitReady(ctx)
	if err != nil {
		return err
	}
	for {
		updated := c.StatusUpdated()
		status := c.client.Status()
		if status.TerminalError != nil {
			return status.TerminalError
		}
		if status.Ready && c.ready() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-updated:
		}
	}
}

var _ adapter.EndpointNotReadyReporter = (*ClientEndpoint)(nil)

// EndpointNotReady reports a tunnel that is down or coming up (SPEC 019, K1):
// a delay measurement is refused at once then, while a user connection without
// on_demand waits for it within the bring-up window (SPEC 110 §15). An on_demand
// tunnel refuses until the reference manager has woken it. A terminal error,
// such as rejected credentials, is not a tunnel that is coming up.
func (c *ClientEndpoint) EndpointNotReady() bool {
	status := c.client.Status()
	return status.TerminalError == nil && (!c.ready() || !status.Ready)
}
