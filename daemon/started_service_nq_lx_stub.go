//go:build !with_lx_command

package daemon

import (
	"github.com/sagernet/sing-box/common/dialer"

	"google.golang.org/grpc"
)

// Build-tag twin of started_service_nq_lx.go (SPEC 139 §3.6): without
// with_lx_command StartNetworkQualityTest stays upstream's, an empty tag is
// route.final.

func (s *StartedService) guardNetworkQualityTestLx(request *NetworkQualityTestRequest, stream grpc.ServerStreamingServer[NetworkQualityTestProgress]) (handled bool, err error) {
	return false, nil
}

func (s *StartedService) networkQualityDialerLx(instance *Instance, request *NetworkQualityTestRequest, stream grpc.ServerStreamingServer[NetworkQualityTestProgress], upstream dialer.ResolveDialer) (dialer.ResolveDialer, func(), bool, error) {
	return upstream, func() {}, false, nil
}
