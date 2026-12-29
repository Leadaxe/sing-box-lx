package openconnect

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 219

func TestDropRefusedWrappersLx(t *testing.T) {
	logger := log.NewNOPFactory().NewLogger("")
	original := option.OpenConnectEndpointOptions{
		CSD:  &option.OpenConnectCSDOptions{WrapperPath: "/csd"},
		HIP:  &option.OpenConnectHIPOptions{WrapperPath: "/hip"},
		TNCC: &option.OpenConnectTNCCOptions{WrapperPath: "/tncc", UserAgent: "agent"},
	}

	kept, refusal := dropRefusedWrappersLx(context.Background(), logger, original)
	require.NoError(t, refusal)
	require.Equal(t, original, kept)

	policy, err := adapter.NewSecurityPolicyLx("here", "openconnect.hip.wrapper_path")
	require.NoError(t, err)
	dropped, refusal := dropRefusedWrappersLx(service.ContextWith(context.Background(), policy), logger, original)
	require.ErrorContains(t, refusal, "`csd.wrapper_path` is not allowed here")
	require.ErrorContains(t, refusal, "`tncc.wrapper_path` is not allowed here")
	require.Equal(t, "/csd", original.CSD.WrapperPath)
	require.Equal(t, "/tncc", original.TNCC.WrapperPath)

	// What the client is built with.
	clientOptions, err := new(Endpoint).buildClientOptions(dropped, nil)
	require.NoError(t, err)
	require.Empty(t, clientOptions.CSD.WrapperPath)
	require.Equal(t, "/hip", clientOptions.HIP.WrapperPath)
	require.Empty(t, clientOptions.TNCC.WrapperPath)
	require.Equal(t, "agent", clientOptions.TNCC.UserAgent)
}

func TestExplainRefusedWrapperLx(t *testing.T) {
	status := adapter.VPNStatus{LastError: "denied"}
	new(Endpoint).explainRefusedWrapperLx(&status)
	require.Equal(t, "denied", status.LastError)

	endpoint := &Endpoint{refusedWrapper: &adapter.SecurityFeatureRefusedLx{Feature: "X", Where: "here"}}
	endpoint.explainRefusedWrapperLx(&status)
	require.Equal(t, "denied (X is not allowed here: the built-in check of the device is used)", status.LastError)
	require.Empty(t, status.Error)
}
