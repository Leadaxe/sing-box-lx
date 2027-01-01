package wireguard

// lx: SPEC 212 — which endpoints start their handshakes with IPv4: those that
// reach their server through another WireGuard endpoint, unless the config asks
// for IPv6. The rule itself is in transport/wireguard.

import (
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	C "github.com/sagernet/sing-box/constant"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

// startDetourLx resolves the detour and notes the nodes behind it. A handshake
// asks for them later, while somebody may be holding the lock of the manager and
// waiting for that very handshake to end.
func (w *Endpoint) startDetourLx() error {
	err := dialer.InitializeDetour(w.outboundDialer)
	if err != nil {
		return err
	}
	outbounds := service.FromContext[adapter.OutboundManager](w.ctx)
	if outbounds == nil || len(w.Dependencies()) == 0 {
		return nil
	}
	nodes := make(map[string]adapter.Outbound)
	var visit func(tags []string)
	visit = func(tags []string) {
		for _, tag := range tags {
			if nodes[tag] != nil {
				continue
			}
			node, loaded := outbounds.Outbound(tag) // endpoints included
			if !loaded {
				continue
			}
			nodes[tag] = node
			visit(node.Dependencies())
			if group, isGroup := node.(adapter.OutboundGroup); isGroup {
				visit(group.All())
			}
		}
	}
	visit(w.Dependencies())
	w.prefersIPv6 = w.prefersIPv6Lx()
	w.detourNodes.Store(&nodes)
	return nil
}

// prefersIPv6Lx reports whether the config asks for the IPv6 addresses of the
// server. The strategy of the endpoint or of route.default_domain_resolver comes
// before dns.strategy, as in the lookup itself.
func (w *Endpoint) prefersIPv6Lx() bool {
	strategy := C.DomainStrategyAsIS
	if resolver, isResolver := w.outboundDialer.(dialer.ResolveDialer); isResolver {
		options := resolver.QueryOptions()
		strategy = options.LookupStrategy
		if strategy == C.DomainStrategyAsIS {
			strategy = options.Strategy
		}
	}
	if strategy == C.DomainStrategyAsIS {
		if router, isRouter := w.dnsRouter.(interface{ DefaultStrategyLx() C.DomainStrategy }); isRouter {
			strategy = router.DefaultStrategyLx()
		}
	}
	return strategy == C.DomainStrategyPreferIPv6 || strategy == C.DomainStrategyIPv6Only
}

// ipv4FirstLx is LinkOptions.IPv4First, nil without a detour.
func (w *Endpoint) ipv4FirstLx() func() bool {
	if len(w.Dependencies()) == 0 {
		return nil
	}
	return w.overWireGuardLx
}

// overWireGuardLx reports whether the detour leads through a WireGuard endpoint
// now. A group counts by the member it has picked.
func (w *Endpoint) overWireGuardLx() bool {
	stored := w.detourNodes.Load()
	if stored == nil || w.prefersIPv6 {
		return false
	}
	nodes := *stored
	visited := make(map[string]bool)
	var leads func(node adapter.Outbound) bool
	leads = func(node adapter.Outbound) bool {
		if node == nil || visited[node.Tag()] {
			return false
		}
		visited[node.Tag()] = true
		if node.Type() == C.TypeWireGuard {
			return true
		}
		if group, isGroup := node.(adapter.OutboundGroup); isGroup {
			return leads(group.Selected(N.NetworkUDP))
		}
		for _, tag := range node.Dependencies() {
			if leads(nodes[tag]) {
				return true
			}
		}
		return false
	}
	for _, tag := range w.Dependencies() {
		if leads(nodes[tag]) {
			return true
		}
	}
	return false
}
