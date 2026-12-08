//go:build !with_lx_command

package tun

import "github.com/sagernet/sing-box/adapter"

// lx: SPEC 167 — without with_lx_command the router counts nothing, so the queue
// judges through the router itself.
func queueRouterLx(router adapter.Router) adapter.Router {
	return router
}
