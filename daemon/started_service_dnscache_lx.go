//go:build with_lx_command

package daemon

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// ClearDNSCache — SPEC 172: clears the DNS cache of the running instance, the
// same call Clash API /cache/dns/flush makes. A client that runs the core
// without clash_api (the launcher in daemon mode) has no other way to do it.
// FakeIP is not touched: Clash API has a separate handler for it.
func (s *StartedService) ClearDNSCache(ctx context.Context, empty *emptypb.Empty) (*emptypb.Empty, error) {
	s.serviceAccess.RLock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		s.serviceAccess.RUnlock()
		return nil, status.Error(codes.FailedPrecondition, "service is not started")
	}
	boxService := s.instance
	s.serviceAccess.RUnlock()

	dnsRouter := service.FromContext[adapter.DNSRouter](boxService.ctx)
	if dnsRouter == nil {
		return nil, status.Error(codes.Unavailable, "DNS router is not available")
	}
	dnsRouter.ClearCache()
	return &emptypb.Empty{}, nil
}
