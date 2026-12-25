package option

import (
	"net/netip"

	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
)

// checkHandshakeDetour is what `handshake_detour` asks of its own node (lx:
// SPEC 204 ALGORITHM C2). What it asks of the rest of the config is checked in
// the pre-pass of the box.
func (o *MASQUEClientEndpointOptions) checkHandshakeDetour() error {
	if o.HandshakeDetour == "" {
		return nil
	}
	if o.Detour.Tag != "" {
		return E.New("handshake_detour conflicts with detour: the traffic of the node goes directly")
	}
	if o.Version == 1 || o.Version == 2 {
		return E.New("handshake_detour requires HTTP/3: remove version ", o.Version)
	}
	// Without any address the profile has an error of its own.
	if server := M.ParseAddr(o.Server); server.Is6() && !server.Is4In6() && len(o.Address) > 0 &&
		!common.Any(o.Address, func(prefix netip.Prefix) bool { return prefix.Addr().Is6() }) {
		return E.New("handshake_detour with an IPv6 server requires an IPv6 address in address: ", o.Server)
	}
	return nil
}
