package masque

import "github.com/sagernet/sing-box/adapter"

var (
	_ adapter.MASQUEStatusReporter    = (*ClientEndpoint)(nil)
	_ adapter.HandshakeDetourEndpoint = (*ClientEndpoint)(nil)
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
