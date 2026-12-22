package adapter

// lx: SPEC 073 / 165 — the seams of the `chain` outbound shared by the core and
// observability.
//
// A chain is a rewrite of `detour` at config load (SPEC 165): the nodes of
// positions >= 1 go through the hop of the position below by themselves. What
// stays here is one context binding, "a `direct` picked by a group is the hop
// below" (ALGORITHM Х8), and the interfaces the tracker, the RPC and the Clash
// API talk to a chain through without importing its package.

import "context"

type chainDirectKey struct{}

// ContextWithChainDirect marks ctx: a group on this dial that picks `direct`
// goes through below instead (ALGORITHM Х3, Х8). A hop of position >= 1 always
// overwrites the mark with its own below; the entry hop clears it (below nil).
func ContextWithChainDirect(ctx context.Context, below Outbound) context.Context {
	if below == nil && ctx.Value(chainDirectKey{}) == nil {
		return ctx
	}
	return context.WithValue(ctx, chainDirectKey{}, below)
}

// ResolveChainLeaf is the hook where a group dials the member it picked; the
// dial goes with the returned context. It records the carrier of the connection
// (SPEC 060, ALGORITHM Х7) and, when the dial goes through a hop of a position
// >= 1, replaces a picked `direct` with the hop below (Х8). Nothing else is
// replaced: a picked node dials as itself, through its own detour and without
// the mark, for its own dials (DNS of its server) are not the chain's. The mark
// stays only for a nested group.
func ResolveChainLeaf(ctx context.Context, picked Outbound) (context.Context, Outbound, error) {
	if picked == nil {
		return ctx, picked, nil
	}
	if picked.Type() == chainTypeDirect {
		if below, _ := ctx.Value(chainDirectKey{}).(Outbound); below != nil {
			return ctx, below, nil
		}
	}
	RecordCarrier(ctx, picked) // lx: SPEC 060 — the member the group picked carries the dial
	if _, isGroup := picked.(OutboundGroup); isGroup {
		return ctx, picked, nil
	}
	return ContextWithChainDirect(ctx, nil), picked, nil
}

// The type names the seams compare with; constant imports adapter-free
// packages only, so the two literals live here.
const (
	chainTypeDirect = "direct"
	chainTypeHop    = "chain-hop"
)

// ChainPathProvider gives the resolved path of a chain: one node tag per
// position that carries traffic, in packet order (entry first). A snapshot of
// the moment of the call.
type ChainPathProvider interface {
	ChainPath() []string
}

// ChainHopRouter is the internal hop of a chain, for the reader that walks the
// detour path of a connection. next is where a dial through the hop goes right
// now, nil when the hop dials the real network itself (the entry is switched
// off). below is the hop that replaces a `direct` picked by a group on the
// position (ALGORITHM Х8), nil on the entry.
type ChainHopRouter interface {
	ChainHopRoute() (next Outbound, below Outbound)
}

// ChainStatusProvider is the state of a chain for the RPC and the Clash API.
type ChainStatusProvider interface {
	ChainStatus() ChainStatus
}

// ChainController — SPEC 075: runtime control surface of a chain outbound.
// SetPositionEnabled toggles one position (packet order, 0 = entry).
type ChainController interface {
	SetPositionEnabled(position int, enabled bool) error
}

// ChainDisabledStore — SPEC 075: cache-file extension persisting the disabled
// position set per chain tag. Stored as position tags (not indices), so config
// edits keep the right hops disabled; tags no longer present are ignored on
// load. Implemented by the cache-file service; discovered via type assertion
// on adapter.CacheFile so the upstream interface stays untouched.
type ChainDisabledStore interface {
	LoadChainDisabled(chainTag string) []string
	StoreChainDisabled(chainTag string, disabledTags []string) error
}

// ChainStatus is the positions of a chain, the node picked on each, the
// switched-off ones and the error counters.
type ChainStatus struct {
	Tag       string                `json:"tag"`
	Positions []ChainPositionStatus `json:"positions"`
	Dials     int64                 `json:"dials"`
	Errors    int64                 `json:"errors"`
}

type ChainPositionStatus struct {
	Tag         string `json:"tag"`
	IsGroup     bool   `json:"is_group"`
	Now         string `json:"now"`
	Transparent bool   `json:"transparent"`
	Disabled    bool   `json:"disabled"` // SPEC 075: runtime toggle
	Errors      int64  `json:"errors"`
}
