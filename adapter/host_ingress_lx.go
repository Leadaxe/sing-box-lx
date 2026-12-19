package adapter

import (
	"context"
	"net/netip"

	"github.com/sagernet/sing-tun"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

// lx: SPEC 188 — a connection from a tunnel peer to the device itself asks
// route.rules before it goes into the tun. JudgeHostFlow has neither the router
// nor the endpoint, so both are found through the endpoint's context.

// HostIngressVerdictLx is the answer of the rules. ActionFlow delivers the flow to
// the device, ActionAccept hands it to the endpoint's stack and the full pass.
type HostIngressVerdictLx struct {
	Action tun.FlowAction
	// WrapTracker adds the observers of a delivered flow to the logger of it.
	WrapTracker func(ctx context.Context, logger tun.FlowTracker) tun.FlowTracker
}

// HostIngressRouterLx is implemented by route.Router.
type HostIngressRouterLx interface {
	JudgeHostIngressLx(metadata InboundContext) HostIngressVerdictLx
}

func judgeHostIngressLx(ctx context.Context, networkName string, source netip.AddrPort, destination netip.AddrPort) HostIngressVerdictLx {
	accept := HostIngressVerdictLx{Action: tun.ActionAccept}
	endpointContext := ContextFrom(ctx)
	if endpointContext == nil || endpointContext.Outbound == "" {
		return accept
	}
	endpointManager := service.FromContext[EndpointManager](ctx)
	if endpointManager == nil {
		return accept
	}
	endpoint, loaded := endpointManager.Get(endpointContext.Outbound)
	if !loaded {
		return accept
	}
	router, isRouter := service.FromContext[Router](ctx).(HostIngressRouterLx)
	if !isRouter {
		return accept
	}
	metadata := InboundContext{
		Inbound:           endpoint.Tag(),
		InboundType:       endpoint.Type(),
		Network:           networkName,
		Source:            M.SocksaddrFromNetIP(source),
		OriginDestination: M.SocksaddrFromNetIP(destination),
	}
	if networkName == N.NetworkICMP {
		metadata.Source.Port = 0
		metadata.OriginDestination.Port = 0
	}
	loopback := netip.AddrFrom4([4]byte{127, 0, 0, 1})
	if destination.Addr().Is6() {
		loopback = netip.IPv6Loopback()
	}
	metadata.Destination = M.Socksaddr{Addr: loopback, Port: metadata.OriginDestination.Port}
	return router.JudgeHostIngressLx(metadata)
}
