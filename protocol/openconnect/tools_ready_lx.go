package openconnect

// lx: SPEC 198 — the OpenConnect tunnel comes up in the background after
// post-start. The `tools` commands start the endpoint of -o themselves and
// wait for the tunnel here before they dial: their deadline is their own, and
// their delay measurement is not held by the endpoint (SPEC 110 §15).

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

// EndpointNotReady reports a tunnel that is down or coming up (SPEC 019, K1):
// without on_demand a delay measurement is refused at once then, while a user
// connection waits for it within the bring-up window (SPEC 110 §15). A terminal error, such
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
