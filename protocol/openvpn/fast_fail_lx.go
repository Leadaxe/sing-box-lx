package openvpn

import (
	"net/netip"
)

// lx: SPEC 187 — the facts lx.fast_fail judges an OpenVPN client by
// (ALGORITHM J2, J3, A5): the addresses of the current session, which the
// server pushes; block-ipv6, from the config or pushed, means no IPv6. Without
// a configured session the addresses are unknown and the endpoint is not
// refused. The MTU is the one of the session; zero means none was given. The
// server endpoint has no judgement.
func (c *ClientEndpoint) FastFailAddressesLx() (inet4 netip.Addr, inet6 netip.Addr, mtu uint32, known bool) {
	state := c.state.Load()
	if state == nil || !state.started || !state.tunnelConfigured {
		return
	}
	inet4, inet6 = fastFailSessionAddressesLx(state.localAddresses)
	if state.blockIPv6 {
		inet6 = netip.Addr{}
	}
	return inet4, inet6, state.configuration.MTU, true
}

func fastFailSessionAddressesLx(prefixes []netip.Prefix) (inet4 netip.Addr, inet6 netip.Addr) {
	for _, prefix := range prefixes {
		address := prefix.Addr()
		if address.Is4() {
			if !inet4.IsValid() {
				inet4 = address
			}
		} else if !inet6.IsValid() {
			inet6 = address
		}
	}
	return
}
