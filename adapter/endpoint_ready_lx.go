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

// lx: SPEC 015 — EndpointUpWaiter is the wait of a measurement of one node
// (URLTestOutbound, GetURLViaOutbound). Unlike WaitEndpointReady, WaitEndpointUp
// does not wake an on_demand endpoint: the reference manager does, see
// EndpointHolder. A failed attempt does not end the wait, the endpoint makes the
// next one; a refusal that will not change by itself (switched off, a rejected
// key) does, at once. An endpoint without it is waited for through
// EndpointReadyWaiter.
type EndpointUpWaiter interface {
	WaitEndpointUp(ctx context.Context) error
}

// lx: SPEC 015 — EndpointDownReporter names in words why traffic through the
// endpoint gets no answer now; empty when the endpoint sees no reason.
type EndpointDownReporter interface {
	EndpointDownReason() string
}

// lx: SPEC 015 — EndpointProgressReporter names what an endpoint without an error yet
// is waiting for, to be followed by "for <time>"; empty when it is not connecting or
// does not know. The address is the one it is really connecting to.
type EndpointProgressReporter interface {
	EndpointProgress() string
}

// lx: SPEC 015 — EndpointHolder keeps on_demand endpoints awake for the time of a
// call. It is the reference manager: the one owner of their sleep.
type EndpointHolder interface {
	// HoldEndpoints counts the on_demand endpoints among endpoints as needed and
	// returns once they have been told to wake, or with the error of ctx. The
	// holds of several calls add up. release takes this one back, and the
	// endpoint goes to what the routing wants by then; it is never nil and may be
	// called twice.
	HoldEndpoints(ctx context.Context, endpoints []Endpoint) (release func(), err error)
}

// lx: SPEC 019 (ALGORITHM, K1) — EndpointNotReadyReporter is implemented by an
// endpoint that refuses a dial at once while its tunnel is not up.
// EndpointNotReady reports that a dial right now is refused for that reason:
// the tunnel is coming up after the start, a network change or a wake of the
// device, or an on_demand endpoint has not been told to wake yet. An endpoint
// that makes a dial wait for the tunnel instead (its own idle sleep) and one
// whose client stopped with a terminal error report false. A urltest group
// reads it right after a probe was refused and rechecks the member a little
// later instead of leaving it without a record until its next run.
type EndpointNotReadyReporter interface {
	EndpointNotReady() bool
}
