//go:build !with_lx_command

package daemon

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Build-tag twin of started_service_match_route_lx.go (SPEC 139 §3.7, CONSTITUTION §3.6 pt.3).
func (s *StartedService) MatchRoute(ctx context.Context, request *MatchRouteRequest) (*MatchRouteResponse, error) {
	return nil, status.Error(codes.Unimplemented, "MatchRoute is not included in this build, rebuild with -tags with_lx_command")
}
