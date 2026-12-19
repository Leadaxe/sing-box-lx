package wireguard

import (
	"net/netip"
	"sort"
)

// lx: SPEC 187 — the allowed_ips check of lx.fast_fail (ALGORITHM J5).

// AllowedContainsLx reports whether the address lies inside the union of
// peers[].allowed_ips. It reads allowedAddress, the static prefix list built
// from the config at construction (lazy endpoints included), not the device
// table: a lazy or torn-down endpoint has no device, and the check must not
// build one. The list is the minimal sorted cover of netipx.IPSet, so the
// prefixes are disjoint and ordered by their first address.
func (e *Endpoint) AllowedContainsLx(address netip.Addr) bool {
	address = address.Unmap()
	prefixes := e.allowedAddress
	index := sort.Search(len(prefixes), func(i int) bool {
		return prefixes[i].Addr().Compare(address) > 0
	})
	return index > 0 && prefixes[index-1].Contains(address)
}
