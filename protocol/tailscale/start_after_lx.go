//go:build with_tailscale

package tailscale

import "github.com/sagernet/sing-box/adapter"

var _ adapter.StartAfterLx = (*Endpoint)(nil)

// Dependencies is empty: what goes through the node does not go through its
// detours. They carry its own connections to the control server, the relays and
// the peers, and References names them. lx
func (e *Endpoint) Dependencies() []string {
	return nil
}

// StartAfterLx implements adapter.StartAfterLx: a detour that is missing or goes
// through this very node leaves only Tailscale without it, not the box.
func (e *Endpoint) StartAfterLx() []string {
	return e.Adapter.Dependencies()
}
