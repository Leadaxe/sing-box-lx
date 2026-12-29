package endpoint

import (
	"context"
	"net"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// refusedEndpointLx stands in for an endpoint the security policy refuses
// (SPEC 219), like refusedOutboundLx of adapter/outbound. The endpoints of
// today drop the refused feature themselves and never get here; this is for a
// check upstream adds later.
type refusedEndpointLx struct {
	Adapter
	refusal error
}

func keepRefusedEndpointLx(logger log.ContextLogger, tag string, endpointType string, endpoint adapter.Endpoint, err error) (adapter.Endpoint, error) {
	if !adapter.IsSecurityFeatureRefusedLx(err) {
		return endpoint, err
	}
	logger.Warn(err, ": the endpoint is disabled")
	return &refusedEndpointLx{
		Adapter: NewAdapter(endpointType, tag, []string{N.NetworkTCP, N.NetworkUDP}, nil),
		refusal: err,
	}, nil
}

func (e *refusedEndpointLx) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	return nil
}

func (e *refusedEndpointLx) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	return nil, e.refusal
}

func (e *refusedEndpointLx) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, e.refusal
}
