package wireguard

// lx: SPEC 223 — the WireGuard endpoint that carries the datagrams of this one.

import (
	"github.com/sagernet/sing-box/adapter"
	lxwireguard "github.com/sagernet/sing-box/transport/wireguard"
	N "github.com/sagernet/sing/common/network"
)

// carrierLx returns the link of the WireGuard endpoint the detour leads to now,
// through groups by the member they have picked. Behind a proxy there is none:
// the datagrams go into a stream there, and no queue of a tunnel holds them.
func (w *Endpoint) carrierLx() *lxwireguard.Link {
	nodes := w.detourNodes.Load()
	if nodes == nil || len(w.Dependencies()) != 1 {
		return nil
	}
	node := (*nodes)[w.Dependencies()[0]]
	for range len(*nodes) {
		group, isGroup := node.(adapter.OutboundGroup)
		if !isGroup {
			break
		}
		node = group.Selected(N.NetworkUDP)
	}
	below, isEndpoint := node.(*Endpoint)
	if !isEndpoint || below == w {
		return nil
	}
	state := below.tunnel.holder.load()
	if state == nil {
		return nil
	}
	return state.link
}
