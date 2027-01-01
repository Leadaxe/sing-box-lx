package outbound

import (
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	N "github.com/sagernet/sing/common/network"
)

// refusedEndpointLx stands in for an endpoint the security policy refuses
// (SPEC 219), like refusedOutboundLx. The endpoints of
// today drop the refused feature themselves and never get here; this is for a
// check upstream adds later.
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

func (e *refusedEndpointLx) IsEndpoint() {}
