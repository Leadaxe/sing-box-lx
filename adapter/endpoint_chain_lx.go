package adapter

// EndpointChain returns the endpoints tag leads to through detour, its own one
// included, dependencies first. The walk goes through outbounds and stops at a
// group: its members are not brought up for one call. The node of
// handshake_detour counts while the tunnel it opens is not up: after that the
// traffic does not go through it. The outbound manager rejects a dependency
// cycle at initialize, the visited set only guards the walk.
//
// lx: SPEC 198 — the `tools` commands start and wait for these endpoints; SPEC
// 015 — a measurement of one node wakes and waits for them.
func EndpointChain(outbounds OutboundManager, endpoints EndpointManager, tag string) []Endpoint {
	var (
		chain   []Endpoint
		visited = make(map[string]bool)
		visit   func(tag string)
	)
	visit = func(tag string) {
		if visited[tag] {
			return
		}
		visited[tag] = true
		endpoint, isEndpoint := endpoints.Get(tag)
		node, loaded := outbounds.Outbound(tag) // endpoints included
		if !loaded {
			if !isEndpoint {
				return
			}
			node = endpoint
		}
		if _, isGroup := node.(OutboundGroup); isGroup {
			return
		}
		for _, dependency := range node.Dependencies() {
			visit(dependency)
		}
		if detoured, isDetoured := node.(HandshakeDetourEndpoint); isDetoured && !tunnelUp(node) { // SPEC 204
			visit(detoured.HandshakeDetour())
		}
		if isEndpoint {
			chain = append(chain, endpoint)
		}
	}
	visit(tag)
	return chain
}

func tunnelUp(node Outbound) bool {
	reporter, isReporter := node.(MASQUEStatusReporter)
	return isReporter && reporter.MASQUEStatus().State == EndpointStateUp
}
