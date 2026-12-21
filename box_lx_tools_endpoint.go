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
// `detour` (dependencies first) go through the stages a full start runs after
// the start stage — post-start, then finish-start, each endpoint in its own
// scope of the endpoint manager. PreStart has already run initialize and start
// for every endpoint (the outbound manager starts endpoints at the start
// stage). No other endpoint is touched. Then every one of them that can tell
// when its tunnel is up (adapter.EndpointReadyWaiter) is waited for, not longer
// than C.TCPTimeout.
//
// A tag that names no endpoint (an outbound, or empty) is a no-op. On an error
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
	if _, loaded := s.endpoint.Get(tag); !loaded {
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

// toolsEndpointChain returns the endpoint of tag and the endpoints it depends
// on through detour, directly or through other endpoints, dependencies first.
// Outbounds end the walk: they are started by PreStart. The outbound manager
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
		endpoint, loaded := s.endpoint.Get(tag)
		if !loaded {
			return
		}
		for _, dependency := range endpoint.Dependencies() {
			visit(dependency)
		}
		chain = append(chain, endpoint)
	}
	visit(tag)
	return chain
}
