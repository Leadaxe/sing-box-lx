//go:build with_lx_command

package daemon

import (
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// streamStallTimeout is how long one Send of a test may stay blocked before the client
// counts as gone (SPEC 139 §5.10). A slow client is not cut: it lets each Send through.
var streamStallTimeout = 30 * time.Second

// guardedStream notes the Send in flight for runGuardedStream. Sends do not overlap: the
// network quality test reports both directions from goroutines of their own, and gRPC
// allows one sender at a time.
type guardedStream[T any] struct {
	grpc.ServerStreamingServer[T]
	access      sync.Mutex
	created     time.Time
	sendingFrom atomic.Int64 // since created, plus one; 0 — no Send in flight
}

func (s *guardedStream[T]) Send(message *T) error {
	s.access.Lock()
	defer s.access.Unlock()
	s.sendingFrom.Store(int64(time.Since(s.created)) + 1)
	defer s.sendingFrom.Store(0)
	return s.ServerStreamingServer.Send(message)
}

func (s *guardedStream[T]) stalled() bool {
	from := s.sendingFrom.Load()
	return from != 0 && time.Since(s.created)-time.Duration(from) > streamStallTimeout
}

// runGuardedStream runs a test that holds a slot and returns when the test ends, or when
// the client keeps the stream open and stops reading it. Send then blocks on gRPC flow
// control until the stream ends, and gRPC ends the stream only when the handler returns:
// waiting for the test would hold its slot until the core restarts. After the return
// Send fails, the test unwinds on the cancelled stream context and frees the slot itself.
func runGuardedStream[T any](stream grpc.ServerStreamingServer[T], run func(*guardedStream[T]) error) error {
	guarded := &guardedStream[T]{ServerStreamingServer: stream, created: time.Now()}
	done := make(chan error, 1)
	go func() {
		var err error
		defer func() {
			// The recover interceptor (SPEC 103) covers the handler's goroutine only.
			if r := recover(); r != nil {
				err = recoveredPanic("a streamed test", r)
			}
			done <- err
		}()
		err = run(guarded)
	}()
	ticker := time.NewTicker(streamStallTimeout / 4)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-ticker.C:
			if guarded.stalled() {
				return status.Error(codes.DeadlineExceeded, "the client does not read the stream")
			}
		}
	}
}
