package dns

import C "github.com/sagernet/sing-box/constant"

// DefaultStrategyLx is dns.strategy. lx: SPEC 212
func (r *Router) DefaultStrategyLx() C.DomainStrategy {
	return r.defaultDomainStrategy
}
