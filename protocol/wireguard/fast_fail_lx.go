package wireguard

import (
	"net/netip"
)

// lx: SPEC 187 — the facts lx.fast_fail judges a WireGuard or AmneziaWG
// endpoint by (ALGORITHM J2–J5). Both come from the config: the port addresses
// are the cached copy of `address`, the allowed set is the static union of
// peers[].allowed_ips. Neither builds, wakes nor dials the device (J3, I3), so
// an endpoint built lazily, asleep, torn down or switched off is judged the
// same as a running one (A4).

// FastFailAddressesLx returns the addresses and the MTU of the tunnel; a
// WireGuard endpoint always knows them.
func (w *Endpoint) FastFailAddressesLx() (inet4 netip.Addr, inet6 netip.Addr, mtu uint32, known bool) {
	inet4, inet6 = w.endpoint.PortAddresses()
	return inet4, inet6, w.endpoint.PortMTU(), true
}

// FastFailAllowedLx reports whether the destination lies inside allowed_ips.
func (w *Endpoint) FastFailAllowedLx(address netip.Addr) bool {
	return w.endpoint.AllowedContainsLx(address)
}
