//go:build with_lx_chain

package include

import (
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/protocol/chain"
)

// lx: SPEC 073 — the `chain` outbound: a multi-hop path of nodes and groups.
func registerChainOutbound(registry *outbound.Registry) {
	chain.RegisterOutbound(registry)
}
