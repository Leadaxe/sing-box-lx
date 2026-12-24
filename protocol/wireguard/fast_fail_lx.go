package wireguard

import (
	"net/netip"
	"sort"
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
	inet4, inet6 = w.device.PortAddresses()
	return inet4, inet6, w.device.PortMTU(), true
}

// FastFailAllowedLx reports whether the destination lies inside allowed_ips.
func (w *Endpoint) FastFailAllowedLx(address netip.Addr) bool {
	// The routes of the config are the minimal sorted cover of allowed_ips, so
	// the prefixes are disjoint and ordered by their first address.
	address = address.Unmap()
	prefixes := w.deviceOptions.Configuration.Routes
	index := sort.Search(len(prefixes), func(i int) bool {
		return prefixes[i].Addr().Compare(address) > 0
	})
	return index > 0 && prefixes[index-1].Contains(address)
}
