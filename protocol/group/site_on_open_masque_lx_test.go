//go:build with_quic

package group

import (
	"context"
	"syscall"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/outbound"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/masque"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// taggedMASQUEClient is the real endpoint type without a tunnel.
type taggedMASQUEClient struct {
	*masque.ClientEndpoint
}

func (e *taggedMASQUEClient) Type() string      { return C.TypeMASQUEClient }
func (e *taggedMASQUEClient) Tag() string       { return "warp" }
func (e *taggedMASQUEClient) Network() []string { return []string{N.NetworkTCP} }

// SPEC 110: a masque-client endpoint reaches the group through the real
// manager unwrapped, and its refused open is the site's answer.
func TestSiteOnOpen_masqueClient(t *testing.T) {
	t.Parallel()
	registry := endpoint.NewRegistry()
	endpoint.Register[option.MASQUEClientEndpointOptions](registry, C.TypeMASQUEClient, func(context.Context, adapter.Router, log.ContextLogger, string, option.MASQUEClientEndpointOptions) (adapter.Endpoint, error) {
		return &taggedMASQUEClient{&masque.ClientEndpoint{}}, nil
	})
	outbounds := outbound.NewManager(log.NewNOPFactory().Logger(), outbound.NewRegistry(), registry, option.OutboundReference{})
	require.NoError(t, outbounds.CreateEndpoint(context.Background(), nil, nil, "warp", C.TypeMASQUEClient, &option.MASQUEClientEndpointOptions{}))
	node, loaded := outbounds.Outbound("warp")
	require.True(t, loaded)
	require.True(t, siteOnOpenLx(outbounds, node))
	group := &URLTestGroup{ctx: context.Background(), outbound: outbounds}
	urltest := &URLTest{outbound: outbounds, group: group, lxURLTest: lxURLTest{balancer: &balancer{}}}
	require.Equal(t, rrRefused, urltest.rrOutcome(node, syscall.ECONNREFUSED))
}
