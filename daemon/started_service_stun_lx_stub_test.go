//go:build !with_lx_command

package daemon

import (
	"context"
	"strconv"
	"testing"
)

// lx: SPEC 139 §3.5, criterion 16 — without with_lx_command StartSTUNTest is
// upstream's: an empty tag opens the socket on route.final (here a block
// outbound, so the test fails) and no lx field is set.
func TestStartSTUNTestStub_EmptyTagIsRouteFinal_LX(t *testing.T) {
	port, answered := startSTUNResponder(t)
	service := stunService(t, stunTestConfig(""))

	stream := newRecordingSTUNStream(context.Background())
	if err := service.StartSTUNTest(&STUNTestRequest{Server: "stun.test:" + strconv.Itoa(int(port))}, stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	for _, event := range stream.all() {
		if event.Routed || event.Stage != nil || event.RootCause != 0 || event.StagesTruncated {
			t.Fatalf("lx field set without with_lx_command: %v", event)
		}
	}
	final := stream.final()
	if final == nil || !final.IsFinal || final.Error == "" {
		t.Fatalf("final = %v, want the failure of route.final (block)", final)
	}
	if answered() != 0 {
		t.Fatal("the responder was reached past route.final")
	}

	// The direct tag still works the upstream way.
	stream = newRecordingSTUNStream(context.Background())
	if err := service.StartSTUNTest(&STUNTestRequest{Server: "stun.test:" + strconv.Itoa(int(port)), OutboundTag: "direct"}, stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if final := stream.final(); final == nil || final.Error != "" || final.ExternalAddr == "" {
		t.Fatalf("final = %v, want success through direct", final)
	}
}
