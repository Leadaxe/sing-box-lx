package openconnect

// lx: SPEC 198 — the OpenConnect tunnel comes up in the background after
// post-start, and a dial before that is refused as "endpoint is not ready
// yet". The `tools` commands start the endpoint of -o themselves and wait for
// the tunnel here before they dial.

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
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
		e.statusAccess.Lock()
		statusUpdated := e.statusUpdated
		terminalError := e.terminalError
		e.statusAccess.Unlock()
		if terminalError != "" {
			return E.New(terminalError)
		}
		if e.ready() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-statusUpdated:
		}
	}
}

var _ adapter.EndpointNotReadyReporter = (*Endpoint)(nil)

// EndpointNotReady mirrors the refusal of waitReady (SPEC 019, K1): without
// on_demand a dial is refused while the tunnel is down. A terminal error, such
// as rejected credentials, is not a tunnel that is coming up.
func (e *Endpoint) EndpointNotReady() bool {
	if e.onDemand {
		return false
	}
	e.statusAccess.Lock()
	terminalError := e.terminalError
	e.statusAccess.Unlock()
	return terminalError == "" && (!e.ready() || !e.client.Ready())
}
