package masque

// lx: SPEC 196 — the MTU of the endpoint follows the HTTP version of the
// tunnel: at most 1412 over HTTP/3, the configured mtu over HTTP/2 and
// HTTP/1.1. Set when a session opens, before its configuration reaches the
// device, so no packet is sized by the MTU of another version.

import (
	"github.com/sagernet/sing-box/transport/masque"
)

var _ masque.TunnelHandlerLx = (*ClientEndpoint)(nil)

// TunnelOpenedLx picks the MTU of the session just opened over vhttp.
func (c *ClientEndpoint) TunnelOpenedLx(vhttp string) {
	mtu := masque.TunnelMTULx(c.mtu, vhttp)
	if mtu != c.mtu {
		c.logger.Warn("mtu ", c.mtu, " exceeds the HTTP/3 limit, using ", mtu)
	}
	c.tunnelMTU.Store(mtu)
	c.pathProbeLx.opened(vhttp) // lx: SPEC 197
}

// deviceMTULx is the MTU the device gets with the configuration of the
// current session; the configured mtu before the first one.
func (c *ClientEndpoint) deviceMTULx() uint32 {
	if mtu := c.tunnelMTU.Load(); mtu != 0 {
		return mtu
	}
	return c.mtu
}
