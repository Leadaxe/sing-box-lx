package masque

import "github.com/sagernet/sing-box/adapter"

var (
	_ adapter.MASQUEStatusReporter    = (*ClientEndpoint)(nil)
	_ adapter.HandshakeDetourEndpoint = (*ClientEndpoint)(nil)
	_ adapter.Referrer                = (*ClientEndpoint)(nil)
)

// MASQUEStatus implements adapter.MASQUEStatusReporter (lx: SPEC 203).
func (c *ClientEndpoint) MASQUEStatus() adapter.MASQUEStatus {
	return c.handshakeDetour.status(c.client.StatusLx())
}

// HandshakeDetour implements adapter.HandshakeDetourEndpoint (lx: SPEC 204).
func (c *ClientEndpoint) HandshakeDetour() string {
	if c.handshakeDetour == nil {
		return ""
	}
	return c.handshakeDetour.helper
}

// References implements adapter.Referrer: the node of handshake_detour is needed
// at every opening, so the reference manager must not put it to sleep (lx: SPEC
// 204). It is not one of the Dependencies, which set the order of the start.
func (c *ClientEndpoint) References() (outbounds []string, dnsServers []string) {
	outbounds = append(outbounds, c.Dependencies()...)
	if c.handshakeDetour != nil {
		outbounds = append(outbounds, c.handshakeDetour.helper)
	}
	return outbounds, nil
}
