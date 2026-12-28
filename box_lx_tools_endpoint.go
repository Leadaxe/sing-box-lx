package box

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 198 — the `tools` commands stop after PreStart, and a tunnel
// endpoint brings its device up only at post-start, so `-o <endpoint>` was
// refused as "not ready yet". StartToolsEndpoint brings the endpoint named by
// tag up after PreStart: the endpoint and the endpoints it reaches through
// `detour`, directly or through outbounds (dependencies first), go through the stages a full start runs after
// the start stage — post-start, then finish-start, each endpoint in its own
// scope of the endpoint manager. PreStart has already run initialize and start
// for every endpoint (the outbound manager starts endpoints at the start
// stage). No other endpoint is touched. Then every one of them that can tell
// when its tunnel is up (adapter.EndpointReadyWaiter) is waited for, not longer
// than C.TCPTimeout.
//
// The tag may name an outbound whose `detour` leads to an endpoint. A tag with no
// endpoint behind it, a group or an empty tag is a no-op. On an error
// the box is closed, as PreStart does.
func (s *Box) StartToolsEndpoint(tag string) error {
	err := s.startToolsEndpoint(tag)
	if err != nil {
		s.Close()
		return err
	}
	return nil
}

func (s *Box) startToolsEndpoint(tag string) error {
	if tag == "" {
		return nil
	}
	endpoints := s.toolsEndpointChain(tag)
	for _, stage := range []adapter.StartStage{adapter.StartStatePostStart, adapter.StartStateStarted} {
		for _, endpoint := range endpoints {
			err := s.endpoint.StartEndpointStage(endpoint, stage)
			if err != nil {
				return err
			}
		}
	}
	for _, endpoint := range endpoints {
		// Starts suspended, and the reference manager that wakes it does not run here.
		onDemandEndpoint, isOnDemandEndpoint := endpoint.(adapter.OnDemandEndpoint)
		if isOnDemandEndpoint && onDemandEndpoint.OnDemand() {
			onDemandEndpoint.SetKeepIdleConnections(true)
		}
	}
	for _, endpoint := range endpoints {
		waiter, isWaiter := endpoint.(adapter.EndpointReadyWaiter)
		if !isWaiter {
			continue
		}
		ctx, cancel := context.WithTimeout(s.scope.Context(), C.TCPTimeout)
		err := waiter.WaitEndpointReady(ctx)
		cancel()
		if err != nil {
			return E.Cause(err, "wait for endpoint/", endpoint.Type(), "[", endpoint.Tag(), "]")
		}
	}
	return nil
}

// toolsEndpointChain returns the endpoints tag leads to through detour, its own
// one included, dependencies first. The walk goes through outbounds, which
// PreStart has started already, and stops at a group: its members are not
// brought up for a command. The outbound manager
// rejects a dependency cycle at initialize, the visited set only guards the walk.
func (s *Box) toolsEndpointChain(tag string) []adapter.Endpoint {
	var (
		chain   []adapter.Endpoint
		visited = make(map[string]bool)
		visit   func(tag string)
	)
	visit = func(tag string) {
		if visited[tag] {
			return
		}
		visited[tag] = true
		outbound, loaded := s.outbound.Outbound(tag) // endpoints included
		if !loaded {
			return
		}
		if _, isGroup := outbound.(adapter.OutboundGroup); isGroup {
			return
		}
		for _, dependency := range outbound.Dependencies() {
			visit(dependency)
		}
		if detoured, isDetoured := outbound.(adapter.HandshakeDetourEndpoint); isDetoured { // lx: SPEC 204
			visit(detoured.HandshakeDetour())
		}
		if endpoint, isEndpoint := s.endpoint.Get(tag); isEndpoint {
			chain = append(chain, endpoint)
		}
	}
	visit(tag)
	return chain
}
