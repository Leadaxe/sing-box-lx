//go:build with_lx_command

package daemon

import (
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"google.golang.org/grpc"
)

// lx: SPEC 202 — the status stream across restarts of the core. The core is replaced
// inside Send, between two frames, so every frame has one possible value.

type statusStream struct {
	grpc.ServerStream
	onFrame func(*Status) error
}

func (s *statusStream) Context() context.Context { return context.Background() }

func (s *statusStream) Send(status *Status) error { return s.onFrame(status) }

// coreWithTraffic is a running core that has carried size bytes each way.
func coreWithTraffic(t *testing.T, port uint16, size int) *Instance {
	t.Helper()
	started, router, _ := ruleHitsServiceWith(t, fmt.Sprintf(ruleTrafficConfig, port))
	conn, done := routeTCP(t, router, fmt.Sprintf("127.0.0.1:%d", port))
	echo(t, conn, size)
	conn.Close()
	waitDone(t, done)
	manager := started.instance.trafficManager
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		upload, download := manager.Total()
		if manager.ConnectionsLen() == 0 && upload == int64(size) && download == int64(size) {
			return started.instance
		}
		if time.Now().After(deadline) {
			t.Fatalf("traffic of the core: %d/%d, want %d", upload, download, size)
		}
	}
}

func TestSubscribeStatusAcrossRestart_LX(t *testing.T) {
	port := echoServer(t)
	first, second, third := coreWithTraffic(t, port, 400), coreWithTraffic(t, port, 100), coreWithTraffic(t, port, 1000)
	service := NewStartedService(ServiceOptions{Context: context.Background()})
	setInstance := func(instance *Instance) {
		service.serviceAccess.Lock()
		service.instance = instance
		service.serviceAccess.Unlock()
	}
	setInstance(first)
	steps := []struct {
		name string
		rate int64
		next *Instance
	}{
		{"the first frame of the stream", 0, first},
		{"the same core, no traffic", 0, second},
		{"a restart between two frames", 100, nil},
		{"no core", 0, first},
		{"a core started after a pause", 400, third},
		{"a restart, the new core is past the old total", 1000, third},
		{"the same core again", 0, third},
	}
	var frame int
	err := service.SubscribeStatus(&SubscribeStatusRequest{Interval: int64(minSubscribeInterval)}, &statusStream{onFrame: func(status *Status) error {
		step := steps[frame]
		if status.Uplink != step.rate || status.Downlink != step.rate {
			t.Errorf("%s: uplink %d, downlink %d, want %d", step.name, status.Uplink, status.Downlink, step.rate)
		}
		setInstance(step.next)
		frame++
		if frame == len(steps) {
			return io.EOF
		}
		return nil
	}})
	if err != io.EOF || frame != len(steps) {
		t.Fatalf("err = %v after %d frames", err, frame)
	}
	setInstance(nil)
}
