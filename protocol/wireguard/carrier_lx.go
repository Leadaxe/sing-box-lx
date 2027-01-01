package wireguard

// lx: SPEC 223 — the WireGuard endpoint that carries the datagrams of this one.

import (
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	lxwireguard "github.com/sagernet/sing-box/transport/wireguard"
	N "github.com/sagernet/sing/common/network"
)

// carrierLx returns the link of the WireGuard endpoint the detour leads to now:
// through groups by the member they have picked, and through the hops of a chain.
// Behind a proxy there is none: the datagrams go into a stream there, and no queue
// of a tunnel holds them. It asks no manager: a handshake
// must not wait for its lock.
func (w *Endpoint) carrierLx() *lxwireguard.Link {
	nodes := w.detourNodes.Load()
	if nodes == nil || len(w.Dependencies()) != 1 {
		return nil
	}
	node := (*nodes)[w.Dependencies()[0]]
	var below adapter.Outbound // replaces a `direct` picked by a group on a position of a chain
	visited := make(map[string]bool)
	for node != nil && !visited[node.Tag()] {
		visited[node.Tag()] = true
		if hop, isHop := node.(adapter.ChainHopRouter); isHop {
			node, below = hop.ChainHopRoute()
			continue
		}
		if group, isGroup := node.(adapter.OutboundGroup); isGroup {
			node = group.Selected(N.NetworkUDP)
			if node != nil && node.Type() == C.TypeDirect && below != nil {
				node = below
			}
			continue
		}
		break
	}
	endpoint, isEndpoint := node.(*Endpoint)
	if !isEndpoint || endpoint == w {
		return nil
	}
	state := endpoint.tunnel.holder.load()
	if state == nil {
		return nil
	}
	return state.link
}
