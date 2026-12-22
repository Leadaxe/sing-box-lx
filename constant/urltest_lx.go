package constant

// lx: SPEC 019 — constants of the urltest outbound: its modes, the stickiness
// keys and the default pool. They live in an lx file so that upstream's type
// list (proxy.go) stays untouched.

// lx: SPEC 019 — URLTest balancing mode (urltest "mode" option).
const (
	URLTestModeFastest  = "fastest"  // default — the lowest-delay node, as upstream; tolerance: false holds it until it fails (SPEC 116)
	URLTestModeBalancer = "balancer" // rotate over a fixed-size pool of live nodes
	URLTestModeFailover = "failover" // lx: SPEC 168 — the first live member in the order of the list
	// lx: SPEC 168 — the former names of fastest and balancer, accepted with a warning.
	URLTestModeLeastTest  = "least_test"
	URLTestModeRoundRobin = "round_robin"
)

// lx: SPEC 019 — balancer.sticky_hash key components.
const (
	URLTestStickyProcess    = "process"
	URLTestStickyDomain     = "domain"
	URLTestStickyBaseDomain = "base_domain"
	URLTestStickySourceIP   = "source_ip"
	URLTestStickyDestIP     = "dest_ip"
	URLTestStickyDestPort   = "dest_port"
	// URLTestStickyChain joins components into a chain within one element of the list:
	// the element takes the first non-empty value, left to right.
	URLTestStickyChain = "|"
	// URLTestStickyNone explicitly disables stickiness: sticky_hash: ["none"]. A bare [] cannot
	// be used because the config decoder (badjson.UnmarshallExcludedContext) re-marshals the
	// struct and collapses an empty array to nil, which is indistinguishable from "omitted" —
	// so an explicit sentinel is required. Omitted → the default list (newBalancer).
	URLTestStickyNone = "none"
)

// lx: SPEC 019 — default rotation pool size when balancer.pool is unset.
const DefaultURLTestPool = 3
