package masque

import "github.com/sagernet/sing-box/adapter"

var _ adapter.MASQUEStatusReporter = (*ClientEndpoint)(nil)

// MASQUEStatus implements adapter.MASQUEStatusReporter (lx: SPEC 203).
func (c *ClientEndpoint) MASQUEStatus() adapter.MASQUEStatus {
	return c.client.StatusLx()
}
