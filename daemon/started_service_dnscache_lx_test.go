//go:build with_lx_command

package daemon

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// lx: SPEC 172 — ClearDNSCache reaches ClearCache of the instance's DNS
// router, and answers with a status code when there is nothing to clear.

type cacheClearingDNSRouter struct {
	adapter.DNSRouter
	cleared int
}

func (r *cacheClearingDNSRouter) ClearCache() { r.cleared++ }

func TestClearDNSCache_LX(t *testing.T) {
	dnsRouter := &cacheClearingDNSRouter{}
	ctx := service.ContextWith[adapter.DNSRouter](context.Background(), dnsRouter)
	started := &StartedService{
		serviceStatus: &ServiceStatus{Status: ServiceStatus_STARTED},
		instance:      &Instance{ctx: ctx},
	}
	_, err := started.ClearDNSCache(context.Background(), &emptypb.Empty{})
	if err != nil || dnsRouter.cleared != 1 {
		t.Fatalf("clear: err=%v cleared=%d", err, dnsRouter.cleared)
	}

	started.serviceStatus = &ServiceStatus{Status: ServiceStatus_IDLE}
	_, err = started.ClearDNSCache(context.Background(), &emptypb.Empty{})
	if status.Code(err) != codes.FailedPrecondition || dnsRouter.cleared != 1 {
		t.Fatalf("not started: err=%v cleared=%d", err, dnsRouter.cleared)
	}

	withoutRouter := &StartedService{
		serviceStatus: &ServiceStatus{Status: ServiceStatus_STARTED},
		instance:      &Instance{ctx: context.Background()},
	}
	_, err = withoutRouter.ClearDNSCache(context.Background(), &emptypb.Empty{})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("no DNS router: err=%v", err)
	}
}
