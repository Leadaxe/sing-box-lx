package masque

import (
	"net/netip"
)

// lx: SPEC 187 — the facts lx.fast_fail judges a masque-client endpoint by
// (ALGORITHM J2, J3, A7). Addresses set by `address` in the config are the
// addresses of every session: they are known in any state, as for WireGuard.
// Without them the server assigns the addresses (ADDRESS_ASSIGN): they are
// known only while a session is up, as for OpenVPN; the state of an ended
// session is not cleared, so Ready decides. Neither reading starts, resumes nor
// dials the tunnel (J3, I3). The MTU is the configured one. The endpoint has no
// allowed_ips judgement: the routes the server advertises are not in the
// config. The server endpoint and the masque outbound have no judgement.
func (c *ClientEndpoint) FastFailAddressesLx() (inet4 netip.Addr, inet6 netip.Addr, mtu uint32, known bool) {
	if static := c.client.StaticAddressesLx(); len(static) > 0 {
		inet4, inet6 = fastFailAddressesLx(static)
		return inet4, inet6, c.mtu, true
	}
	// Ready first: a session that comes up stores its state before it
	// reports ready, so the state read after it is that session's.
	if !c.client.Ready() {
		return
	}
	state := c.state.Load()
	if state == nil || !state.configured {
		return
	}
	inet4, inet6 = fastFailAddressesLx(state.localAddresses)
	return inet4, inet6, c.mtu, true
}

// fastFailAddressesLx is the first address of each IP version.
func fastFailAddressesLx(prefixes []netip.Prefix) (inet4 netip.Addr, inet6 netip.Addr) {
	for _, prefix := range prefixes {
		address := prefix.Addr()
		if address.Is4() {
			if !inet4.IsValid() {
				inet4 = address
			}
		} else if address.Is6() && !inet6.IsValid() {
			inet6 = address
		}
	}
	return
}
