package openvpn

// lx: SPEC 198 — the OpenVPN tunnel comes up in the background after
// post-start, and a dial before that is refused as "endpoint is not ready
// yet". The `tools` commands start the endpoint of -o themselves and wait for
// the tunnel here before they dial.

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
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
		c.statusAccess.Lock()
		statusUpdated := c.statusUpdated
		terminalError := c.terminalError
		c.statusAccess.Unlock()
		if terminalError != "" {
			return E.New(terminalError)
		}
		if c.ready() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-statusUpdated:
		}
	}
}

var _ adapter.EndpointNotReadyReporter = (*ClientEndpoint)(nil)

// EndpointNotReady mirrors the refusal of waitReady (SPEC 019, K1): without
// on_demand a dial is refused while the tunnel is down. A terminal error, such
// as rejected credentials, is not a tunnel that is coming up.
func (c *ClientEndpoint) EndpointNotReady() bool {
	if c.onDemand {
		return false
	}
	c.statusAccess.Lock()
	terminalError := c.terminalError
	c.statusAccess.Unlock()
	return terminalError == "" && (!c.ready() || !c.client.Ready())
}
