package ikev2

import (
	"net/netip"

	"github.com/sagernet/sing-ikev2"
)

// lx: SPEC 187 — the facts lx.fast_fail judges an IKEv2 client by (ALGORITHM
// J2, J3, A5): the addresses and the MTU of the current session. Without a
// session they are unknown and the endpoint is not refused; the reading neither
// resumes nor dials the tunnel. The server endpoint has no judgement.
func (c *ClientEndpoint) FastFailAddressesLx() (inet4 netip.Addr, inet6 netip.Addr, mtu uint32, known bool) {
	return fastFailSessionLx(c.client.Status())
}

func fastFailSessionLx(status ikev2.ClientStatus) (inet4 netip.Addr, inet6 netip.Addr, mtu uint32, known bool) {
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
	return inet4, inet6, configuration.MTU, true
}
