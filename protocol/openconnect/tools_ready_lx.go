package openconnect

// lx: SPEC 198 — the OpenConnect tunnel comes up in the background after
// post-start. The `tools` commands start the endpoint of -o themselves and
// wait for the tunnel here before they dial: their deadline is their own, and
// their delay measurement is not held by the endpoint (SPEC 110 §15).

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
)

var _ adapter.EndpointReadyWaiter = (*Endpoint)(nil)

// WaitEndpointReady waits until a dial is accepted. The client reports ready
// before its tunnel configuration reaches the endpoint, so the endpoint's own
// state is awaited after it. A terminal error, such as rejected credentials,
// ends the wait at once. The deadline is the caller's.
func (e *Endpoint) WaitEndpointReady(ctx context.Context) error {
	if e.onDemand {
		e.client.Resume()
	}
	err := e.client.WaitReady(ctx)
	if err != nil {
		return err
	}
	for {
		updated := e.StatusUpdated()
		status := e.client.Status()
		if status.TerminalError != nil {
			return status.TerminalError
		}
		if status.Ready && e.ready() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-updated:
		}
	}
}

var _ adapter.EndpointNotReadyReporter = (*Endpoint)(nil)

// EndpointNotReady reports a tunnel that is down or coming up (SPEC 019, K1):
// a delay measurement is refused at once then, while a user connection without
// on_demand waits for it within the bring-up window (SPEC 110 §15). An on_demand
// tunnel refuses until the reference manager has woken it. A terminal error,
// such as rejected credentials, is not a tunnel that is coming up.
func (e *Endpoint) EndpointNotReady() bool {
	status := e.client.Status()
	return status.TerminalError == nil && (!e.ready() || !status.Ready)
}
