package adapter

import "context"

// lx: SPEC 198 — EndpointReadyWaiter is implemented by an endpoint whose
// tunnel comes up in the background after its start stages, so a dial right
// after the start is refused. The `tools` commands start the endpoint of `-o`
// themselves and wait through this interface before they dial. WaitEndpointReady
// returns nil once the tunnel carries traffic, or the context's error.
type EndpointReadyWaiter interface {
	WaitEndpointReady(ctx context.Context) error
}
