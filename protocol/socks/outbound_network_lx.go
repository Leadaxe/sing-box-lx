package socks

import (
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/protocol/socks"
)

// lx: SPEC 200 — SOCKS4 and SOCKS4a have no UDP command, so an outbound of
// these versions carries UDP only inside udp_over_tcp. Upstream reports the
// networks of the `network` option as they are, and the router, the groups and
// the Clash API then take the node for a UDP one.
func lxOutboundNetworks(version socks.Version, options option.SOCKSOutboundOptions) ([]string, error) {
	networks := options.Network.Build()
	if version == socks.Version5 || common.PtrValueOrDefault(options.UDPOverTCP).Enabled {
		return networks, nil
	}
	networks = common.Filter(networks, func(it string) bool {
		return it != N.NetworkUDP
	})
	if len(networks) == 0 {
		return nil, E.New("socks4 does not support UDP; enable udp_over_tcp or use version 5")
	}
	return networks, nil
}
