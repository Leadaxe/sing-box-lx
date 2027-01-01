package chain

import "github.com/sagernet/sing-box/option"

// lx: SPEC 204 C7 — a masque-client node with `handshake.detour` opens its
// connection through one node and then carries the traffic on the direct line.
// A `detour` from a chain would contradict the key, so the chain leaves the
// node as it is and says so in the changes of the config.

const leftOutReason = "left out of the chain: the node has handshake.detour and gets no detour"

func keepsOwnDetour(entry *rewriteEntry) bool {
	client, isClient := entry.options.(*option.MASQUEClientEndpointOptions)
	return isClient && client.HandshakeDetour() != ""
}

func leftOutChange(chainTag string, position int) option.LXConfigChange {
	return option.LXConfigChange{
		Field: "detour",
		By:    option.LXConfigChangeBy{Type: option.LXChangeByChain, Chain: chainTag, Position: position, Reason: leftOutReason},
	}
}
