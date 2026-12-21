package route

import (
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common"
	F "github.com/sagernet/sing/common/format"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 187 — lx.fast_fail.auto on the 1.15 line (ALGORITHM §10.3): the
// judgements of a node by its settings and by the local state of the host,
// without network.

// fastFailSOCKSLx is a SOCKS outbound: version 4 and 4a carry no IPv6
// address, and no UDP without udp_over_tcp (AU1, AU3).
type fastFailSOCKSLx interface {
	FastFailSOCKS4Lx() bool
	FastFailNetworksLx() []string
}

// fastFailDirectLx is a direct outbound: the interface it binds to, empty for
// the default one (AU1).
type fastFailDirectLx interface {
	FastFailInterfaceLx() string
}

// fastFailRoutesLx is an outbound judged by the routes it has now (AU2, the
// tailnet of a Tailscale endpoint); known is false before it has them.
type fastFailRoutesLx interface {
	FastFailRoutesLx(address netip.Addr) (inside bool, known bool)
}

// fastFailNetworkLx is AU3: the outbound does not carry the network of the
// flow. The fact is the list the main pass checks (resolveOutbound), except
// SOCKS 4 and 4a, whose client fails UDP although the list has it.
func fastFailNetworkLx(outbound adapter.Outbound, network string) string {
	if network != N.NetworkTCP && network != N.NetworkUDP {
		return ""
	}
	networks := outbound.Network()
	if socks, isSOCKS := outbound.(fastFailSOCKSLx); isSOCKS {
		networks = socks.FastFailNetworksLx()
	}
	if common.Contains(networks, network) {
		return ""
	}
	name := "TCP"
	if network == N.NetworkUDP {
		name = "UDP"
	}
	return F.ToString("outbound/", outbound.Type(), "[", outbound.Tag(), "] does not carry ", name)
}

// fastFailGlobalIPv6Lx reports whether the probe judges the destination
// (PR3, Q7): a global IPv6 address. Loopback, link-local, ULA, multicast, the
// unspecified address and IPv4-mapped addresses go by auto alone.
func fastFailGlobalIPv6Lx(address netip.Addr) bool {
	if !address.Is6() || address.Is4In6() {
		return false
	}
	return !address.IsLoopback() && !address.IsLinkLocalUnicast() && !address.IsLinkLocalMulticast() &&
		!address.IsMulticast() && !address.IsPrivate() && !address.IsUnspecified()
}

// fastFailScopeLx is the scope of an IPv6 address for the direct rule of AU1.
type fastFailScopeLx uint8

const (
	fastFailScopeLinkLocalLx fastFailScopeLx = iota
	fastFailScopeULALx
	fastFailScopeGlobalLx
)

func (s fastFailScopeLx) String() string {
	switch s {
	case fastFailScopeLinkLocalLx:
		return "link-local"
	case fastFailScopeULALx:
		return "ULA"
	default:
		return "global"
	}
}

// fastFailNeedsScopeLx is the scope an IPv6 destination needs on the
// interface: a link-local destination any IPv6 address, a ULA one a ULA or a
// global one, any other a global one.
func fastFailNeedsScopeLx(destination netip.Addr) fastFailScopeLx {
	switch {
	case destination.IsLinkLocalUnicast():
		return fastFailScopeLinkLocalLx
	case destination.IsPrivate():
		return fastFailScopeULALx
	default:
		return fastFailScopeGlobalLx
	}
}

// fastFailHasScopeLx reports whether the addresses of an interface give the
// scope.
func fastFailHasScopeLx(addresses []netip.Prefix, need fastFailScopeLx) bool {
	for _, prefix := range addresses {
		address := prefix.Addr()
		if !address.Is6() || address.Is4In6() || address.IsLoopback() || address.IsUnspecified() {
			continue
		}
		switch need {
		case fastFailScopeLinkLocalLx:
			return true
		case fastFailScopeULALx:
			if address.IsPrivate() || address.IsGlobalUnicast() {
				return true
			}
		default:
			if address.IsGlobalUnicast() && !address.IsPrivate() {
				return true
			}
		}
	}
	return false
}

// fastFailInterfaceLx is the interface a direct outbound sends through: the
// one it binds to, else the default interface the core tracks; nil while it is
// not known (J3).
func (r *Router) fastFailInterfaceLx(name string) *adapter.NetworkInterface {
	if r.network == nil {
		return nil
	}
	if name == "" {
		return r.network.DefaultNetworkInterface()
	}
	for _, networkInterface := range r.network.NetworkInterfaces() {
		if networkInterface.Name == name {
			return &networkInterface
		}
	}
	if finder := r.network.InterfaceFinder(); finder != nil {
		if found, err := finder.ByName(name); err == nil && found != nil {
			return &adapter.NetworkInterface{Interface: *found}
		}
	}
	return nil
}

// fastFailDirectLx is AU1 for direct: by the addresses of its interface, read
// again at every judgement, so a change of the network is seen at once.
func (r *Router) fastFailDirectLx(outbound adapter.Outbound, name string, destination netip.Addr) string {
	if destination.IsLoopback() {
		return ""
	}
	networkInterface := r.fastFailInterfaceLx(name)
	if networkInterface == nil {
		return ""
	}
	if destination.Is4() {
		for _, prefix := range networkInterface.Addresses {
			if prefix.Addr().Is4() {
				return ""
			}
		}
		return F.ToString("outbound/", outbound.Type(), "[", outbound.Tag(), "] has no IPv4 address on ", networkInterface.Name)
	}
	need := fastFailNeedsScopeLx(destination)
	if fastFailHasScopeLx(networkInterface.Addresses, need) {
		return ""
	}
	return F.ToString("outbound/", outbound.Type(), "[", outbound.Tag(), "] has no IPv6 address for ", need, " destinations on ", networkInterface.Name)
}

// fastFailWholePacketsLx reports whether the node carries the application's
// packets whole (direct and the endpoints): its probe mark resets when the
// network up to the node changes (PR7).
func fastFailWholePacketsLx(outbound adapter.Outbound) bool {
	if outbound.Type() == C.TypeDirect {
		return true
	}
	_, isEndpoint := outbound.(adapter.Endpoint)
	return isEndpoint
}
