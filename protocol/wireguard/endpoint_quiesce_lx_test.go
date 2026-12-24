// lx: SPEC 030 — the protocol side of the shutdown pre-pass. What is
// pinned here is the closing gate and that the call reaches the tunnel.
package wireguard

import (
	"os"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/logger"
)

// The pre-pass marks the endpoint closing before Close runs, so every wake path
// (resumeOnDial fast path, Start) refuses from that point on.
func TestQuiesceForShutdown_setsClosingGate(t *testing.T) {
	w := newIdleTestEndpoint()
	w.QuiesceForShutdown()
	if !w.closing.Load() {
		t.Fatal("QuiesceForShutdown must set the closing gate")
	}
	if w.resumeOnDial(t.Context()) {
		t.Fatal("a quiesced endpoint must not be dialable")
	}
	if err := w.Start(adapter.StartStateStart, adapter.NewScope(t.Context(), logger.NOP())); err != os.ErrClosed {
		t.Fatalf("Start after the pre-pass must refuse with os.ErrClosed, got %v", err)
	}
	// Close after the pre-pass is the normal teardown.
	if err := w.Close(); err != nil {
		t.Fatalf("Close after QuiesceForShutdown: %v", err)
	}
}

// The pre-pass brings the tunnel down by itself, ahead of Close.
func TestQuiesceForShutdown_suspends(t *testing.T) {
	w := newIdleTestEndpoint()
	w.QuiesceForShutdown()
	for deadline := time.Now().Add(5 * time.Second); !w.tunnel.Suspended(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("QuiesceForShutdown must bring the tunnel down")
		}
	}
}
