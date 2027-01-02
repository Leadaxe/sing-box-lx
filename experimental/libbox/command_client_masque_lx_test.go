package libbox

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/daemon"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// lx: SPEC 203 — CommandClient.GetMasqueStatus forwards the tag and every field.

type masqueStatusClient struct {
	daemon.StartedServiceClient
	request  *daemon.MasqueStatusRequest
	response *daemon.MasqueEndpointStatus
	err      error
}

func (c *masqueStatusClient) GetMasqueStatus(ctx context.Context, request *daemon.MasqueStatusRequest, opts ...grpc.CallOption) (*daemon.MasqueEndpointStatus, error) {
	c.request = request
	return c.response, c.err
}

func TestCommandClientGetMasqueStatus_LX(t *testing.T) {
	fake := &masqueStatusClient{response: &daemon.MasqueEndpointStatus{
		EndpointTag: "warp", State: "up", Transport: "h2", ConnectedSinceUnix: 3,
		LastError: "a", LastErrorUnix: 1, Http3Error: "b", Http3ErrorUnix: 2, HandshakeDetour: "de",
		HandshakeDetourUDP: "failed", HandshakeDetourTunnel: "ok", HandshakeDetourMoved: true, HandshakeDetourFailure: "direct_line", HandshakeDetourStage: "moving",
	}}
	client := NewCommandClient(nil, CommandClientOptions{})
	client.grpcClient = &commandServiceClient{StartedServiceClient: fake}
	result, err := client.GetMasqueStatus("warp")
	require.NoError(t, err)
	require.Equal(t, "warp", fake.request.Tag)
	require.Equal(t, MasqueEndpointStatus{
		EndpointTag: "warp", State: "up", Transport: "h2", ConnectedSinceUnix: 3,
		LastError: "a", LastErrorUnix: 1, HTTP3Error: "b", HTTP3ErrorUnix: 2, HandshakeDetour: "de",
		HandshakeDetourUDP: "failed", HandshakeDetourTunnel: "ok", HandshakeDetourMoved: true, HandshakeDetourFailure: "direct_line", HandshakeDetourStage: "moving",
	}, result)

	fake.response, fake.err = nil, status.Error(codes.InvalidArgument, "endpoint is not masque-client: ts")
	result, err = client.GetMasqueStatus("ts")
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.Zero(t, result)
}
