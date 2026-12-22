//go:build with_lx_command

package daemon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// lx: SPEC 139 §5.10 — a client that keeps the stream open and stops reading it must
// not hold a test slot: Send blocks on gRPC flow control until the stream ends, and
// gRPC ends it when the handler returns.

type stalledStream struct{ *recordingStream }

func (s *stalledStream) Send(*ConnectionTestProgress) error {
	<-s.ctx.Done()
	return s.ctx.Err()
}

type stalledSTUNStream struct{ *recordingSTUNStream }

func (s *stalledSTUNStream) Send(*STUNTestProgress) error {
	<-s.ctx.Done()
	return s.ctx.Err()
}

type stalledNQStream struct{ *recordingNQStream }

func (s *stalledNQStream) Send(*NetworkQualityTestProgress) error {
	<-s.ctx.Done()
	return s.ctx.Err()
}

func TestStalledClientFreesTheSlot_LX(t *testing.T) {
	previous := streamStallTimeout
	streamStallTimeout = 300 * time.Millisecond
	defer func() { streamStallTimeout = previous }()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	stunStand := stunService(t, stunTestConfig(""))
	nqPort, _ := startNQServer(t, "nq.test")
	nqStand := nqService(t, nqTestConfig)

	for _, testCase := range []struct {
		name string
		run  func(ctx context.Context) error
	}{
		{"connection", func(ctx context.Context) error {
			return newProbeService(&probeDialer{}).StartConnectionTest(&ConnectionTestRequest{Link: server.URL, OutboundTag: "node", Timeout: 1000}, &stalledStream{newRecordingStream(ctx)})
		}},
		{"stun", func(ctx context.Context) error {
			return stunStand.StartSTUNTest(&STUNTestRequest{Server: "reject.stun.test:1"}, &stalledSTUNStream{newRecordingSTUNStream(ctx)})
		}},
		{"network quality", func(ctx context.Context) error {
			return nqStand.StartNetworkQualityTest(nqRequest(nqPort), &stalledNQStream{newRecordingNQStream(ctx)})
		}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- testCase.run(ctx) }()
			select {
			case err := <-done:
				if status.Code(err) != codes.DeadlineExceeded {
					t.Fatalf("err = %v, want DeadlineExceeded", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("the handler waits for a client that does not read")
			}
			cancel() // what gRPC does when the handler returns
			for deadline := time.Now().Add(5 * time.Second); len(connectionTestSlots) != 0 || len(networkQualityTestSlot) != 0; time.Sleep(10 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatal("the slot of the test is still taken")
				}
			}
		})
	}
}

// The test runs outside the handler's goroutine: its panic is still answered with
// codes.Internal and does not take the daemon down (SPEC 103).
func TestGuardedStreamPanic_LX(t *testing.T) {
	err := runGuardedStream[ConnectionTestProgress](newRecordingStream(context.Background()), func(*guardedStream[ConnectionTestProgress]) error {
		panic("test")
	})
	if status.Code(err) != codes.Internal {
		t.Fatalf("err = %v, want Internal", err)
	}
}
