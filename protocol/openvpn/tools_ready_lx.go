package openvpn

// lx: SPEC 198 — the OpenVPN tunnel comes up in the background after
// post-start. The `tools` commands start the endpoint of -o themselves and
// wait for the tunnel here before they dial: their deadline is their own, and
// their delay measurement is not held by the endpoint (SPEC 110 §15).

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

// EndpointNotReady reports a tunnel that is down or coming up (SPEC 019, K1):
// without on_demand a delay measurement is refused at once then, while a user
// connection waits for it within the bring-up window (SPEC 110 §15). A terminal error, such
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
