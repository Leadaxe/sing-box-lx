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

// lx: SPEC 019 (ALGORITHM, K1) — EndpointNotReadyReporter is implemented by an
// endpoint that refuses a dial at once while its tunnel is not up.
// EndpointNotReady reports that a dial right now is refused for that reason:
// the tunnel is coming up after the start, a network change or a wake of the
// device. An endpoint that makes a dial wait for the tunnel instead (on_demand,
// its own idle sleep) and one whose client stopped with a terminal error report
// false. A urltest group reads it right after a probe was refused and rechecks
// the member a little later instead of leaving it without a record until its
// next run.
type EndpointNotReadyReporter interface {
	EndpointNotReady() bool
}
