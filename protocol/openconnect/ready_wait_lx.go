package openconnect

// lx: SPEC 110 §15, H1–H6 — a connection that comes while the tunnel is
// coming up waits for it within the bring-up window of the endpoint instead of
// being refused at once.

import (
	"context"

	"github.com/sagernet/sing-box/common/lxready"
)

// waitUpLx stands before upstream's own check. It returns nil when the
// dial is upstream's to judge — ready, or refused in upstream's words — and
// the error of ctx when ctx ended the wait. Before post-start, when the client
// is not started, and for a delay measurement nothing waits.
func (e *Endpoint) waitUpLx(ctx context.Context) error {
	window := lxready.WindowOf(e)
	if e.ready() && e.client.Ready() {
		window.Ready()
		return nil
	}
	if !e.state.Load().started || !lxready.Held(ctx) {
		return nil
	}
	return window.Wait(ctx, e)
}
