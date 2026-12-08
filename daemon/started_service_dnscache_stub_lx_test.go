//go:build !with_lx_command

package daemon

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// lx: SPEC 172 — without with_lx_command ClearDNSCache answers Unimplemented.
func TestClearDNSCacheStub_LX(t *testing.T) {
	service := &StartedService{}
	_, err := service.ClearDNSCache(context.Background(), &emptypb.Empty{})
	if status.Code(err) != codes.Unimplemented {
		t.Fatalf("expected codes.Unimplemented, got %v", err)
	}
}
