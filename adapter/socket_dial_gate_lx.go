package adapter

// lx: SPEC 210 — the dials of a WG/AWG endpoint's own socket against the build
// budget. To tear an endpoint down is to wait for the dial of its socket, and that
// dial may wait for the endpoint the slot is wanted for, on a lock no context ends.
// So the budget first stops new dials, then looks whether one is under way.

import (
	"context"
	"net"
	"sync"
)

// SocketDialGate counts the dials under way and lets the budget hold new ones. The
// zero value is open. The dial side is nil-safe.
type SocketDialGate struct {
	access  sync.Mutex
	dials   int
	held    chan struct{} // set while the budget decides, closed with its answer
	refused bool
}

// Enter begins a dial; Leave ends it. While the budget decides, the dial waits. If
// the endpoint goes down, it ends with net.ErrClosed; if not, it goes on at once.
func (g *SocketDialGate) Enter(ctx context.Context) error {
	if g == nil {
		return nil
	}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		g.access.Lock()
		if g.refused {
			g.access.Unlock()
			return net.ErrClosed
		}
		held := g.held
		if held == nil {
			g.dials++
			g.access.Unlock()
			return nil
		}
		g.access.Unlock()
		select {
		case <-held:
		case <-ctx.Done():
		}
	}
}

func (g *SocketDialGate) Leave() {
	if g == nil {
		return
	}
	g.access.Lock()
	g.dials--
	g.access.Unlock()
}

// Hold stops new dials, unless one is under way. Open must follow a true.
func (g *SocketDialGate) Hold() bool {
	g.access.Lock()
	defer g.access.Unlock()
	if g.dials > 0 || g.held != nil || g.refused {
		return false
	}
	g.held = make(chan struct{})
	return true
}

// Refuse ends the dials that wait and those to come, until Open.
func (g *SocketDialGate) Refuse() {
	g.access.Lock()
	defer g.access.Unlock()
	g.refused = true
	g.releaseLocked()
}

// Open lets the dials through again.
func (g *SocketDialGate) Open() {
	g.access.Lock()
	defer g.access.Unlock()
	g.refused = false
	g.releaseLocked()
}

func (g *SocketDialGate) releaseLocked() {
	if g.held != nil {
		close(g.held)
		g.held = nil
	}
}
