package adapter

// HandshakeDetourEndpoint is implemented by an endpoint that opens its
// connection through another node and then carries the traffic directly (lx:
// SPEC 204). The node is not one of its Dependencies: those are what the
// traffic goes through.
type HandshakeDetourEndpoint interface {
	// HandshakeDetour is the tag of that node, empty when there is none.
	HandshakeDetour() string
}
