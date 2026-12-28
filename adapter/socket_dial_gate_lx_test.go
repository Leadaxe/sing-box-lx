package adapter

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func enterGate(gate *SocketDialGate, ctx context.Context) chan error {
	done := make(chan error, 1)
	go func() { done <- gate.Enter(ctx) }()
	return done
}

func requireGate(t *testing.T, done chan error, want error) {
	t.Helper()
	select {
	case err := <-done:
		if !errors.Is(err, want) {
			t.Fatalf("got %v, want %v", err, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the dial still waits")
	}
}

func requireGateWaits(t *testing.T, done chan error) {
	t.Helper()
	select {
	case err := <-done:
		t.Fatal("the dial did not wait: ", err)
	case <-time.After(50 * time.Millisecond):
	}
}

// lx: SPEC 210
func TestSocketDialGate(t *testing.T) {
	var gate SocketDialGate
	ctx := context.Background()
	requireGate(t, enterGate(&gate, ctx), nil)
	if gate.Hold() {
		t.Fatal("held over a dial under way")
	}
	gate.Leave()

	// The victim is spared: the dial that came meanwhile goes on.
	if !gate.Hold() || gate.Hold() {
		t.Fatal("one holder at a time")
	}
	spared := enterGate(&gate, ctx)
	requireGateWaits(t, spared)
	gate.Open()
	requireGate(t, spared, nil)
	gate.Leave()

	// The victim goes down: the dial ends, and so does one that comes later.
	if !gate.Hold() {
		t.Fatal("not held")
	}
	waiting := enterGate(&gate, ctx)
	requireGateWaits(t, waiting)
	gate.Refuse()
	requireGate(t, waiting, net.ErrClosed)
	requireGate(t, enterGate(&gate, ctx), net.ErrClosed)
	gate.Open()
	requireGate(t, enterGate(&gate, ctx), nil)
	gate.Leave()

	// The waiting dial hears its own end.
	if !gate.Hold() {
		t.Fatal("not held")
	}
	canceled, cancel := context.WithCancel(ctx)
	waiting = enterGate(&gate, canceled)
	requireGateWaits(t, waiting)
	cancel()
	requireGate(t, waiting, context.Canceled)
	gate.Open()

	requireGate(t, enterGate(nil, ctx), nil)
	(*SocketDialGate)(nil).Leave()
}
