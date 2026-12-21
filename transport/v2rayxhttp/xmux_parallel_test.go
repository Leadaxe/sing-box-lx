package v2rayxhttp

import (
	"context"
	"testing"
)

// SPECS/TASKS/059-XHTTP_XMUX
//
// The stream is counted on the connection in the same critical section that
// hands the connection out: between the two a parallel dial could join a
// connection already at max_concurrency, or retire it as idle and tear it down
// under the stream about to start on it.

// TestXmuxHandoutCountsStream: two dials that both got their connection before
// either issued a request respect max_concurrency.
func TestXmuxHandoutCountsStream(t *testing.T) {
	manager, conns := poolOf(t, xmuxConfig{maxConcurrency: intRange{1, 1}})
	first, err := manager.getContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	second, err := manager.getContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("two dials share a connection at max_concurrency=1")
	}
	if got := len(conns()); got != 2 {
		t.Fatalf("opened %d connections, want 2", got)
	}
}

// TestXmuxEvictionSparesHandedOut: a connection handed to a dial is not torn
// down when another dial retires it before the first one has used it.
func TestXmuxEvictionSparesHandedOut(t *testing.T) {
	manager, conns := poolOf(t, xmuxConfig{cMaxReuseTimes: intRange{1, 1}})
	client, err := manager.getContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = manager.getContext(context.Background()); err != nil { // evicts the first one: cause "reuse"
		t.Fatal(err)
	}
	if got := conns()[0].closes(); got != 0 {
		t.Fatalf("connection torn down before its stream started (closes=%d)", got)
	}
	newXmuxRelease(client).release()
	if got := conns()[0].closes(); got != 1 {
		t.Fatalf("retired connection closed %d times after its stream left, want 1", got)
	}
}
