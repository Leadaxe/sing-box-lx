//go:build with_lx_command

package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// lx: SPEC 203 — GetMasqueStatus answers the tunnel of one masque-client
// endpoint; times that are not set are 0.

type masqueEndpoint struct {
	listedEndpoint
	status adapter.MASQUEStatus
}

func (e *masqueEndpoint) MASQUEStatus() adapter.MASQUEStatus { return e.status }

func TestGetMasqueStatus_LX(t *testing.T) {
	up := &masqueEndpoint{
		listedEndpoint: listedEndpoint{tag: "warp"},
		status: adapter.MASQUEStatus{
			State: "up", Transport: "h2", ConnectedSince: time.Unix(1790000010, 5),
			LastError: "tcp blocked", LastErrorTime: time.Unix(1790000001, 0),
			HTTP3Error: "udp blocked", HTTP3ErrorTime: time.Unix(1790000009, 0),
			HandshakeDetour: "de", HandshakeDetourUDP: "failed", HandshakeDetourTunnel: "ok", HandshakeDetourMoved: true, HandshakeDetourFailure: "direct_line", HandshakeDetourStage: "moving",
		},
	}
	fresh := &masqueEndpoint{listedEndpoint: listedEndpoint{tag: "fresh"}, status: adapter.MASQUEStatus{State: "connecting"}}
	service := newToggleService(up, fresh, &typedEndpoint{listedEndpoint: listedEndpoint{tag: "ts"}, typ: "tailscale"})

	response, err := service.GetMasqueStatus(context.Background(), &MasqueStatusRequest{Tag: "warp"})
	require.NoError(t, err)
	require.True(t, proto.Equal(&MasqueEndpointStatus{
		EndpointTag: "warp", State: "up", Transport: "h2", ConnectedSinceUnix: 1790000010,
		LastError: "tcp blocked", LastErrorUnix: 1790000001,
		Http3Error: "udp blocked", Http3ErrorUnix: 1790000009,
		HandshakeDetour: "de", HandshakeDetourUDP: "failed", HandshakeDetourTunnel: "ok", HandshakeDetourMoved: true, HandshakeDetourFailure: "direct_line", HandshakeDetourStage: "moving",
	}, response), "%v", response)

	response, err = service.GetMasqueStatus(context.Background(), &MasqueStatusRequest{Tag: "fresh"})
	require.NoError(t, err)
	require.True(t, proto.Equal(&MasqueEndpointStatus{EndpointTag: "fresh", State: "connecting"}, response), "%v", response)

	_, err = service.GetMasqueStatus(context.Background(), &MasqueStatusRequest{Tag: "missing"})
	require.Equal(t, codes.NotFound, status.Code(err))
	_, err = service.GetMasqueStatus(context.Background(), &MasqueStatusRequest{Tag: "ts"})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	stopped := &StartedService{serviceStatus: &ServiceStatus{Status: ServiceStatus_IDLE}}
	_, err = stopped.GetMasqueStatus(context.Background(), &MasqueStatusRequest{Tag: "warp"})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
}
