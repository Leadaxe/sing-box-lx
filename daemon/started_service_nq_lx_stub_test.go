//go:build !with_lx_command

package daemon

import (
	"context"
	"testing"
)

// lx: SPEC 139 §3.6, criterion 20 — without with_lx_command
// StartNetworkQualityTest is upstream's: an empty tag runs on route.final
// (here a block outbound, so the test fails) and nothing is routed.
func TestStartNetworkQualityTestStub_EmptyTagIsRouteFinal_LX(t *testing.T) {
	port, served := startNQServer(t, "nq.test")
	service := nqService(t, nqTestConfig)
	connections := nqWatchConnections(t, service)
	request := &NetworkQualityTestRequest{ConfigURL: "http://nq.test:" + port + "/config", Serial: true, MaxRuntimeSeconds: 2}

	stream := newRecordingNQStream(context.Background())
	if err := service.StartNetworkQualityTest(request, stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if final := stream.final(); final == nil || !final.IsFinal || final.Error == "" {
		t.Fatalf("final = %v, want the failure of route.final (block)", final)
	}
	if served() != 0 {
		t.Fatal("the server was reached past route.final")
	}
	if len(connections()) != 0 {
		t.Fatal("an upstream test left connections in the list")
	}

	// The direct tag still works the upstream way.
	request.OutboundTag = "direct"
	stream = newRecordingNQStream(context.Background())
	if err := service.StartNetworkQualityTest(request, stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if final := stream.final(); final == nil || final.Error != "" || final.DownloadCapacity == 0 {
		t.Fatalf("final = %v, want a result through direct", final)
	}
}
