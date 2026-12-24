package option

import (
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
	if M.ParseAddr(o.Server).Is6() && !M.ParseAddr(o.Server).Is4In6() {
		return E.New("handshake_detour requires an IPv4 server: ", o.Server)
	}
	return nil
}
