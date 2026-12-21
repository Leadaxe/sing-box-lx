package v2rayxhttp

import (
	"context"
	"testing"
	"time"
)

// TestBackoffHoldsPoolGrowth: with the default pool (max_connections 3) a trip
// throttles opening too, although live connections remain. Inside the window
// dials ride those; each elapsed window opens one transport; the first genuine
// success lets the pool grow back at once. SPECS/TASKS/076 §2.
func TestBackoffHoldsPoolGrowth(t *testing.T) {
	now := time.Now()
	savedNow := timeNow
	timeNow = func() time.Time { return now }
	defer func() { timeNow = savedNow }()

	config, err := normalizeXmux(nil)
	if err != nil {
		t.Fatal(err)
	}
	manager, conns := poolOf(t, config)
	first, _ := manager.get()
	manager.get()
	manager.get()
	for i := int32(0); i < xmuxBreakerThreshold; i++ {
		first.noteFailure()
	}
	for i := 0; i < 5; i++ {
		client, wait := manager.get()
		if client == nil || client == first {
			t.Fatalf("dial inside the window: got (%v, %s), want a live pooled connection", client, wait)
		}
	}
	if got := len(conns()); got != 3 {
		t.Fatalf("opened %d transports inside the backoff window, want the initial 3", got)
	}
	now = now.Add(xmuxBackoffInitial + time.Millisecond)
	fresh, _ := manager.get()
	if got := len(conns()); got != 4 {
		t.Fatalf("%d transports after the window elapsed, want 4", got)
	}
	// The fresh one dies as well: the streak is not reset by opening it, the
	// window doubles.
	for i := int32(0); i < xmuxBreakerThreshold; i++ {
		fresh.noteFailure()
	}
	now = now.Add(xmuxBackoffInitial + time.Millisecond)
	survivor, _ := manager.get()
	if got := len(conns()); got != 4 {
		t.Fatalf("%d transports inside the doubled window, want 4", got)
	}
	survivor.noteSuccess()
	manager.get()
	if got := len(conns()); got != 5 {
		t.Fatalf("%d transports after a success, want the pool to grow to 5 opened", got)
	}
}

// TestBackoffGatesFullConcurrency: every connection being at max_concurrency is
// an opening like any other. The dial waits, and the first genuine success —
// not the end of the window — lets it through.
func TestBackoffGatesFullConcurrency(t *testing.T) {
	savedInitial := xmuxBackoffInitial
	xmuxBackoffInitial = time.Minute
	defer func() { xmuxBackoffInitial = savedInitial }()

	manager, conns := poolOf(t, xmuxConfig{maxConcurrency: intRange{1, 1}})
	busy, _ := manager.get()
	manager.noteBreakerTrip()
	if client, wait := manager.get(); client != nil || wait <= 0 {
		t.Fatalf("busy pool in window: got (%v, %s), want (nil, >0)", client, wait)
	}
	dialed := make(chan error, 1)
	go func() {
		_, err := manager.getContext(context.Background())
		dialed <- err
	}()
	select {
	case err := <-dialed:
		t.Fatalf("dial did not wait out the window: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	busy.noteSuccess()
	select {
	case err := <-dialed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(writeFreeBudget):
		t.Fatal("dial still parked after a success disarmed the backoff")
	}
	if got := len(conns()); got != 2 {
		t.Fatalf("opened %d transports, want 2", got)
	}
}
