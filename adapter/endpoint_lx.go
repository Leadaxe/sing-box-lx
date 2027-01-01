package adapter

// lx: since v1.14.13 the outbound manager holds the endpoints too. The two
// helpers below replace the endpoint manager for our own code; both take a nil
// manager.

// EndpointsLx returns the endpoints among the nodes of the manager.
func EndpointsLx(manager OutboundManager) []Endpoint {
	if manager == nil {
		return nil
	}
	var endpoints []Endpoint
	for _, outbound := range manager.Outbounds() {
		if endpoint, isEndpoint := outbound.(Endpoint); isEndpoint {
			endpoints = append(endpoints, endpoint)
		}
	}
	return endpoints
}

// EndpointLx returns the endpoint tagged tag, if the node of that tag is one.
func EndpointLx(manager OutboundManager, tag string) (Endpoint, bool) {
	if manager == nil {
		return nil, false
	}
	outbound, loaded := manager.Outbound(tag)
	if !loaded {
		return nil, false
	}
	endpoint, isEndpoint := outbound.(Endpoint)
	return endpoint, isEndpoint
}

// SoftDependenciesLx is a node whose broken `detour` must not stop the box
// (SPEC 175: Tailscale). The outbound manager calls it before it orders the
// nodes, when a dependency is missing or leads back to the node. Dependencies
// returns nothing after the call, and the node starts as one without them.
type SoftDependenciesLx interface {
	DropDependenciesLx(reason error)
}
