package socks

import (
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/protocol/socks"
)

// lx: SPEC 200 — SOCKS4 and SOCKS4a have no UDP command. A SOCKS4a outbound
// carries UDP only inside udp_over_tcp; a SOCKS4 one never does, because
// udp_over_tcp addresses the server by a domain name and SOCKS4 passes IPv4
// addresses only. Upstream reports the networks of the `network` option as
// they are, and the router, the groups and the Clash API then take the node
// for a UDP one.
func lxOutboundNetworks(version socks.Version, options option.SOCKSOutboundOptions) ([]string, error) {
	networks := options.Network.Build()
	switch {
	case version == socks.Version5:
		return networks, nil
	case version == socks.Version4A && common.PtrValueOrDefault(options.UDPOverTCP).Enabled:
		return networks, nil
	}
	networks = common.Filter(networks, func(it string) bool {
		return it != N.NetworkUDP
	})
	if len(networks) == 0 {
		if version == socks.Version4A {
			return nil, E.New("socks4a does not support UDP; enable udp_over_tcp or use version 5")
		}
		return nil, E.New("socks4 does not support UDP")
	}
	return networks, nil
}
