//go:build with_lx_command

package tun

import "github.com/sagernet/sing-box/adapter"

// lx: SPEC 167 — the auto_redirect queue (nfqueue) judges the first packet of a
// flow before the TUN does, and a packet it sends on into the TUN is judged there
// again. The router counts a rule match of the queue only for a verdict that
// keeps the flow out of the TUN (route/rule_hits_lx.go, П3а); this wrapper marks
// the queue's pre-match so the router can tell the two apart.
type queuePreMatchRouterLx struct {
	adapter.Router
}

func queueRouterLx(router adapter.Router) adapter.Router {
	return queuePreMatchRouterLx{router}
}

func (r queuePreMatchRouterLx) PreMatch(metadata adapter.InboundContext, firstPacket []byte) adapter.PreMatchResult {
	metadata.PreMatchQueueLx = true
	return r.Router.PreMatch(metadata, firstPacket)
}
