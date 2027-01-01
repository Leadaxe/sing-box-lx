package outbound

import (
	"context"
	"net"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// refusedOutboundLx stands in for an outbound the security policy refuses
// (SPEC 219): groups, rules and detours that name the tag stay valid, and
// every connection through it ends with the refusal.
type refusedOutboundLx struct {
	Adapter
	refusal error
}

// keepRefusedOutboundLx passes the result of the constructor on, except for a
// refusal of the policy.
func keepRefusedOutboundLx(logger log.ContextLogger, tag string, outboundType string, outbound adapter.Outbound, err error) (adapter.Outbound, error) {
	if !adapter.IsSecurityFeatureRefusedLx(err) {
		return outbound, err
	}
	logger.Warn(err, ": the outbound is disabled")
	return &refusedOutboundLx{
		Adapter: NewAdapter(outboundType, tag, []string{N.NetworkTCP, N.NetworkUDP}, nil),
		refusal: err,
	}, nil
}

func (o *refusedOutboundLx) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	return nil, o.refusal
}

func (o *refusedOutboundLx) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, o.refusal
}

// refusedEndpointLx does the same for an endpoint. The endpoints of today drop
// the refused feature themselves and never get here; this is for a check
// upstream adds later.
type refusedEndpointLx struct {
	refusedOutboundLx
}

func keepRefusedEndpointLx(logger log.ContextLogger, tag string, endpointType string, endpoint adapter.Endpoint, err error) (adapter.Endpoint, error) {
	if !adapter.IsSecurityFeatureRefusedLx(err) {
		return endpoint, err
	}
	logger.Warn(err, ": the endpoint is disabled")
	return &refusedEndpointLx{refusedOutboundLx{
		Adapter: NewAdapter(endpointType, tag, []string{N.NetworkTCP, N.NetworkUDP}, nil),
		refusal: err,
	}}, nil
}

func (e *refusedEndpointLx) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	return nil
}

func (e *refusedEndpointLx) IsEndpoint() {
}
