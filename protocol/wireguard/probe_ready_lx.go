package wireguard

import (
	"context"
	"os"
	"time"

	"github.com/sagernet/sing-box/adapter"
)

var (
	_ adapter.EndpointUpWaiter     = (*Endpoint)(nil)
	_ adapter.EndpointDownReporter = (*Endpoint)(nil)
)

// startPollLx is how often the end of the start is looked for: it gives no
// signal, and nobody but a measurement right after the start waits for it.
const startPollLx = 20 * time.Millisecond

// WaitEndpointUp implements adapter.EndpointUpWaiter (lx: SPEC 015): it waits
// until a dial is accepted. It wakes and builds nothing and leaves the idle clock
// alone — the dial of the measurement does what every dial does, through the
// build budget (SPEC 020, 097).
func (w *Endpoint) WaitEndpointUp(ctx context.Context) error {
	for {
		switch {
		case w.closing.Load():
			return os.ErrClosed
		case w.disabled.Load():
			return errEndpointDisabled
		case w.started.Load() || w.idleAsleep.Load():
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(startPollLx):
		}
	}
}

// EndpointDownReason implements adapter.EndpointDownReporter: a peer that never
// answers looks like a connection that times out, and the handshake tells it from
// a target that is down.
func (w *Endpoint) EndpointDownReason() string {
	peers := w.PeerStatuses()
	if len(peers) == 0 {
		return ""
	}
	for _, peer := range peers {
		if !peer.LastHandshake.IsZero() {
			return ""
		}
	}
	return "no handshake with the peer"
}
