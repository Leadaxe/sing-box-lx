//go:build !with_lx_command

package daemon

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Build-tag twin of started_service_dnscache_lx.go (SPEC 172, CONSTITUTION §3.6 pt.3).
func (s *StartedService) ClearDNSCache(ctx context.Context, empty *emptypb.Empty) (*emptypb.Empty, error) {
	return nil, status.Error(codes.Unimplemented, "ClearDNSCache is not included in this build, rebuild with -tags with_lx_command")
}
