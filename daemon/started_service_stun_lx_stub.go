//go:build !with_lx_command

package daemon

import "google.golang.org/grpc"

// Build-tag twin of started_service_stun_lx.go (SPEC 139 §3.5): without
// with_lx_command StartSTUNTest stays upstream's, an empty tag is route.final.

func (s *StartedService) startSTUNTestLx(instance *Instance, request *STUNTestRequest, stream grpc.ServerStreamingServer[STUNTestProgress]) (bool, error) {
	return false, nil
}
