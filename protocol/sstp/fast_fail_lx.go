package sstp

import (
	"net/netip"

	"github.com/sagernet/sing-sstp"
)

// lx: SPEC 187 — the facts lx.fast_fail judges an SSTP client by (ALGORITHM
// J2, J3, A5): the addresses and the MTU of the current session. Without a
// session they are unknown and the endpoint is not refused; the reading neither
// resumes nor dials the tunnel. While an address of either IP
// version is still being negotiated, a dial waits for it, so nothing is known
// yet. The server endpoint has no judgement.
func (c *ClientEndpoint) FastFailAddressesLx() (inet4 netip.Addr, inet6 netip.Addr, mtu uint32, known bool) {
	return fastFailSessionLx(c.client.Status())
}

func fastFailSessionLx(status sstp.ClientStatus) (inet4 netip.Addr, inet6 netip.Addr, mtu uint32, known bool) {
	if !status.Ready {
		return
	}
	configuration := status.Configuration
	for _, prefix := range configuration.Addresses {
		address := prefix.Addr()
		if address.Is4() {
			if !inet4.IsValid() {
				inet4 = address
			}
		} else if !inet6.IsValid() {
			inet6 = address
		}
	}
	if configuration.IPv4Pending && !inet4.IsValid() || configuration.IPv6Pending && !inet6.IsValid() {
		return netip.Addr{}, netip.Addr{}, 0, false
	}
	return inet4, inet6, configuration.MTU, true
}
