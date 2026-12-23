package sstp

// lx: SPEC 110 §15, H1–H6 — without on_demand a connection that comes while
// the tunnel is coming up waits for it within the bring-up window of the
// endpoint instead of being refused at once.

import (
	"context"

	"github.com/sagernet/sing-box/common/lxready"
)

// waitUpLx stands at the top of upstream's waitForTunnel. It returns nil when
// the dial is upstream's to judge — ready, or refused in upstream's words —
// and the error of ctx when ctx ended the wait. A delay measurement does not
// wait. The endpoint keeps no sign of its start, so a dial before post-start
// opens the window too.
func (c *ClientEndpoint) waitUpLx(ctx context.Context) error {
	if c.onDemand {
		return nil
	}
	window := lxready.WindowOf(c)
	if c.client.Ready() {
		window.Ready()
		return nil
	}
	if !lxready.Held(ctx) {
		return nil
	}
	return window.Wait(ctx, c)
}
