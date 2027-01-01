package adapter

// lx: the endpoints live in the outbound manager, upstream has no manager of
// their own since v1.15.0-beta.8.

// EndpointsLx returns the endpoints of manager, in the order of the config.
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

// EndpointLx returns the endpoint with the tag; an outbound with it is none.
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

// EndpointsFirstLx returns the nodes of manager, the endpoints ahead of the rest.
// A change of the network is told in this order: a urltest group starts a run on
// it, and a tunnel reset under that run would count as a dead member.
func EndpointsFirstLx(manager OutboundManager) []Outbound {
	var endpoints, rest []Outbound
	for _, outbound := range manager.Outbounds() {
		if _, isEndpoint := outbound.(Endpoint); isEndpoint {
			endpoints = append(endpoints, outbound)
		} else {
			rest = append(rest, outbound)
		}
	}
	return append(endpoints, rest...)
}

// StartAfterLx is a node with a detour that is not on the path of its traffic
// (the control connection of Tailscale and NetBird). The start waits for these
// nodes where it can. Upstream declares them as dependencies since
// v1.15.0-beta.8, and then a missing one or a loop stops the whole box.
type StartAfterLx interface {
	StartAfterLx() []string
}
