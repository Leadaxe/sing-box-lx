package wireguard

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
)

// lx: SPEC 015 §3.8 — the wait of a measurement of one node.

func TestProbeWait_untilStarted(t *testing.T) {
	w := newBareTestEndpoint("wg-test")
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if err := w.WaitEndpointUp(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("not started: %v", err)
	}
	time.AfterFunc(50*time.Millisecond, func() { w.started.Store(true) })
	if err := w.WaitEndpointUp(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// The wait neither wakes nor builds, and does not move the idle clock: the dial does.
func TestProbeWait_leavesSleepAlone(t *testing.T) {
	w := newIdleTestEndpoint()
	w.lastActivity.Store(time.Now().Add(-time.Hour).UnixNano())
	w.SuspendIfIdle(false, time.Minute, 0)
	if err := w.WaitEndpointUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertState(t, w, adapter.EndpointStateAsleep)
	if w.IdleSince() < time.Minute {
		t.Fatal("the wait counts as activity")
	}
}

func TestProbeWait_refusedAtOnce(t *testing.T) {
	w := newIdleTestEndpoint()
	if err := w.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	if err := w.WaitEndpointUp(t.Context()); !errors.Is(err, errEndpointDisabled) {
		t.Fatal(err)
	}
	w.closing.Store(true)
	if err := w.WaitEndpointUp(t.Context()); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
}
