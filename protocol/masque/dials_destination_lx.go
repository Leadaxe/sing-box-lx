package masque

// lx:begin SPEC 054 / SPEC 138
//
// MASQUE carries IP packets (CONNECT-IP), and the masque-client endpoint opens
// every connection itself on the stack of its device: a site that refuses
// answers with an RST, and the open fails with ECONNREFUSED — the site's
// answer, not a dead node.

import "github.com/sagernet/sing-box/adapter"

var _ adapter.DestinationDialerLx = (*ClientEndpoint)(nil)

func (c *ClientEndpoint) DialsDestinationLx() bool { return true }

// lx:end SPEC 054 / SPEC 138
