package openvpn

import (
	"github.com/sagernet/sing-box/adapter"
	N "github.com/sagernet/sing/common/network"
)

var _ adapter.EndpointProgressReporter = (*ClientEndpoint)(nil)

// EndpointProgress implements adapter.EndpointProgressReporter (lx: SPEC 015). The
// server is recorded once its socket is open: over UDP at once, over TCP only after the
// connection, so the record may be of another server of the list until then.
func (c *ClientEndpoint) EndpointProgress() string {
	info := c.state.Load().tunnelInfo
	if c.client.Status().Suspended || info.Server == "" || info.Network != N.NetworkUDP {
		return ""
	}
	return "still connecting to " + info.Server
}
