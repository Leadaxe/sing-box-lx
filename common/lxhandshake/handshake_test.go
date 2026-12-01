package lxhandshake

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

func setTimeout(t *testing.T, timeout time.Duration) {
	original := Timeout
	Timeout = timeout
	t.Cleanup(func() { Timeout = original })
}

func TestErrTimeoutIsDeadlineExceeded(t *testing.T) {
	if !errors.Is(ErrTimeout, os.ErrDeadlineExceeded) {
		t.Fatal("ErrTimeout does not match os.ErrDeadlineExceeded")
	}
	var netErr net.Error
	if !errors.As(ErrTimeout, &netErr) || !netErr.Timeout() {
		t.Fatal("ErrTimeout is not a timeout net.Error")
	}
}

// TestContextTimerStartsOnlyAfterDial: without a dial through the wrapper the
// context never times out, and its cancel ends it as a cancellation.
func TestContextTimerStartsOnlyAfterDial(t *testing.T) {
	setTimeout(t, 50*time.Millisecond)
	ctx, cancel := Context(context.Background())
	if _, loaded := ctx.Deadline(); loaded {
		t.Fatal("the handshake context exposes a deadline")
	}
	time.Sleep(150 * time.Millisecond)
	if err := ctx.Err(); err != nil {
		t.Fatalf("the context ended without a dial: %v", err)
	}
	cancel()
	if err := ctx.Err(); !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled after cancel, got %v", err)
	}
}

func TestContextTimerReportsTimeout(t *testing.T) {
	setTimeout(t, 50*time.Millisecond)
	ctx, cancel := Context(context.Background())
	defer cancel()
	ctx.(*handshakeContext).startTimer()
	stopped := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { close(stopped) })
	defer stop()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("the timer did not end the context")
	}
	if err := ctx.Err(); err != ErrTimeout {
		t.Fatalf("want ErrTimeout, got %v", err)
	}
}

// deadlineIgnoringConn accepts SetDeadline and does nothing, like a wrapper
// that forgets to forward it.
type deadlineIgnoringConn struct {
	net.Conn
}

func (deadlineIgnoringConn) SetDeadline(time.Time) error { return nil }
