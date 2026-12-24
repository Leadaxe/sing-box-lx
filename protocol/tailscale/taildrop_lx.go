//go:build with_tailscale

package tailscale

import (
	"github.com/sagernet/sing-tailscale"
)

// lx: SPEC 149 — with disable_taildrop the node shares files with nobody.
func (t *Endpoint) taildropTargetsLx(snapshot *tailscale.Snapshot) (canShareFiles bool, targets map[string]bool) {
	if t.taildrop.disabled {
		return false, nil
	}
	return taildropTargets(snapshot)
}
