//go:build !with_lx_command

package daemon

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Build-tag twin of started_service_masque_lx.go (SPEC 203, CONSTITUTION §3.6 pt.3).
func (s *StartedService) GetMasqueStatus(ctx context.Context, request *MasqueStatusRequest) (*MasqueEndpointStatus, error) {
	return nil, status.Error(codes.Unimplemented, "GetMasqueStatus is not included in this build, rebuild with -tags with_lx_command")
}
