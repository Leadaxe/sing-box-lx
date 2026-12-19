package route

import (
	"github.com/sagernet/sing-box/adapter"
)

// perConnectionGroupLx marks a group that picks its node for every connection
// in its own DialContext / ListenPacket: the urltest group of this fork, whose
// penalties, in-connection fallback on a failed dial (SPEC 054), round_robin
// slots (SPEC 019) and failover mode (SPEC 116) all run there.
type perConnectionGroupLx interface {
	SelectsPerConnectionLx()
}

// resolveOutboundLx is resolveOutbound for a routed connection, cut after the
// first group that picks per connection: the router then hands the connection
// to that group, as it did before upstream 03335338a resolved groups itself.
// The groups before the cut still get the connection attached for interrupts.
// The network check of resolveOutbound stays on the node the group points at
// right now. Pre-match flows keep resolveOutbound: they bypassed the group's
// dial before the change as well.
func resolveOutboundLx(outbound adapter.Outbound, metadata *adapter.InboundContext) ([]adapter.Outbound, error) {
	chain, err := resolveOutbound(outbound, metadata)
	if err != nil {
		return nil, err
	}
	for index, element := range chain[:len(chain)-1] {
		if _, isPerConnection := element.(perConnectionGroupLx); isPerConnection {
			return chain[:index+1], nil
		}
	}
	return chain, nil
}

// actualOutboundLx is the SPEC 138 cell of a routed connection: the group that
// picks per connection records its node there, the connection list reads it.
// Without a tracker nobody reads it, so no cell is allocated.
func actualOutboundLx(trackers []adapter.ConnectionTracker) *adapter.ActualOutboundLx {
	if len(trackers) == 0 {
		return nil
	}
	return new(adapter.ActualOutboundLx)
}
