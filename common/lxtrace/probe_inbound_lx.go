package lxtrace

// Inbound types of the connections the core's own tests bring into the router
// (SPEC 139 §5.8): they tell a test from production traffic in the connection list.
const (
	InboundTypeConnectionTest     = "lx-connection-test"
	InboundTypeSTUNTest           = "lx-stun-test"
	InboundTypeNetworkQualityTest = "lx-nq-test"
)

// IsProbeInbound reports whether a tracked connection belongs to a test of the core,
// where the trace of its context is no longer at hand.
func IsProbeInbound(inboundType string) bool {
	switch inboundType {
	case InboundTypeConnectionTest, InboundTypeSTUNTest, InboundTypeNetworkQualityTest:
		return true
	}
	return false
}
