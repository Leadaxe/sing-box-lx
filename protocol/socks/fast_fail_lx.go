package socks

import (
	"github.com/sagernet/sing/common"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 187 — the facts lx.fast_fail.auto judges a SOCKS outbound by
// (ALGORITHM §10, AU1, AU3): SOCKS 4 and 4a carry no IPv6 address and no UDP;
// the client fails a UDP dial with "socks4: udp unsupported" though the
// declared network list has UDP. udp_over_tcp carries it for SOCKS 4a only: it
// addresses the server by a domain name, and SOCKS 4 passes IPv4 addresses
// only (SPEC 200).

// FastFailSOCKS4Lx reports whether the outbound speaks SOCKS 4 or 4a.
func (h *Outbound) FastFailSOCKS4Lx() bool {
	return h.socks4Lx
}

// FastFailNetworksLx is the network list the outbound can carry.
func (h *Outbound) FastFailNetworksLx() []string {
	// resolve is set for SOCKS 4 exactly, not 4a.
	if !h.socks4Lx || (h.uotClient != nil && !h.resolve) {
		return h.Network()
	}
	return common.Filter(h.Network(), func(network string) bool {
		return network != N.NetworkUDP
	})
}
