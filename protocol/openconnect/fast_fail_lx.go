package openconnect

import (
	"net/netip"
)

// lx: SPEC 187 — the facts lx.fast_fail judges an OpenConnect endpoint by
// (ALGORITHM J2, J3, A5): the addresses the server gave the current session.
// Without a configured session they are unknown and the endpoint is not
// refused. The MTU is the one of the session; zero means none was given.
func (e *Endpoint) FastFailAddressesLx() (inet4 netip.Addr, inet6 netip.Addr, mtu uint32, known bool) {
	state := e.state.Load()
	if state == nil || !state.started || !state.tunnelConfigured {
		return
	}
	for _, prefix := range state.localAddresses {
		address := prefix.Addr()
		if address.Is4() {
			if !inet4.IsValid() {
				inet4 = address
			}
		} else if !inet6.IsValid() {
			inet6 = address
		}
	}
	return inet4, inet6, state.configuration.MTU, true
}
