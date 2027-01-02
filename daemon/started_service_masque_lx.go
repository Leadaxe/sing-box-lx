//go:build with_lx_command

package daemon

import (
	"context"
	"time"

	"github.com/sagernet/sing-box/adapter"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// lx: SPEC 203 — status snapshot of one masque-client endpoint. Mirrors
// GetWireGuardStatus (SPEC 114): one unary status per endpoint type.

// GetMasqueStatus never opens or wakes the tunnel.
func (s *StartedService) GetMasqueStatus(ctx context.Context, request *MasqueStatusRequest) (*MasqueEndpointStatus, error) {
	s.serviceAccess.RLock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		s.serviceAccess.RUnlock()
		return nil, status.Error(codes.FailedPrecondition, "service is not started")
	}
	boxService := s.instance
	s.serviceAccess.RUnlock()

	endpoint, loaded := adapter.EndpointLx(boxService.outboundManager, request.Tag)
	if !loaded {
		return nil, status.Error(codes.NotFound, "endpoint not found: "+request.Tag)
	}
	reporter, isReporter := endpoint.(adapter.MASQUEStatusReporter)
	if !isReporter {
		return nil, status.Error(codes.InvalidArgument, "endpoint is not masque-client: "+request.Tag)
	}
	masqueStatus := reporter.MASQUEStatus()
	return &MasqueEndpointStatus{
		EndpointTag:        endpoint.Tag(),
		State:              masqueStatus.State,
		Transport:          masqueStatus.Transport,
		ConnectedSinceUnix: unixOrZeroLx(masqueStatus.ConnectedSince),
		LastError:          masqueStatus.LastError,
		LastErrorUnix:      unixOrZeroLx(masqueStatus.LastErrorTime),
		Http3Error:         masqueStatus.HTTP3Error,
		Http3ErrorUnix:     unixOrZeroLx(masqueStatus.HTTP3ErrorTime),
		HandshakeDetour:    masqueStatus.HandshakeDetour,

		HandshakeDetourUDP:     masqueStatus.HandshakeDetourUDP,
		HandshakeDetourTunnel:  masqueStatus.HandshakeDetourTunnel,
		HandshakeDetourMoved:   masqueStatus.HandshakeDetourMoved,
		HandshakeDetourFailure: masqueStatus.HandshakeDetourFailure,
		HandshakeDetourStage:   masqueStatus.HandshakeDetourStage,
	}, nil
}

// unixOrZeroLx maps a zero time to 0, not to a negative Unix value.
func unixOrZeroLx(at time.Time) int64 {
	if at.IsZero() {
		return 0
	}
	return at.Unix()
}
