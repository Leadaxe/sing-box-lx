//go:build with_lx_idle_suspend

// lx: SPECS/TASKS/230-SMALL_DEFECTS
//
// A urltest group selects the node for UDP apart from the one for TCP. Both
// carry traffic, so both are in the active routing tree: a WireGuard node
// selected for UDP alone must not fall asleep on the short threshold of the
// nodes nothing leads to.
package startclose

import (
	"context"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestURLTestUDPNodeIsReachable_LX(t *testing.T) {
	// Nothing listens there: the group falls back to the first node that
	// carries the network.
	node := func(tag string, network option.NetworkList) option.Outbound {
		options := &option.SOCKSOutboundOptions{Network: network}
		options.Server = "127.0.0.1"
		options.ServerPort = 1
		return option.Outbound{Type: C.TypeSOCKS, Tag: tag, Options: options}
	}
	ctx, cancel := context.WithCancel(include.Context(context.Background()))
	defer cancel()
	instance, err := box.New(box.Options{
		Context: ctx,
		Options: option.Options{
			Log: &option.LogOptions{Level: "warning"},
			Outbounds: []option.Outbound{
				node("tcp-node", N.NetworkTCP),
				node("udp-node", ""),
				node("idle-node", ""),
				{Type: C.TypeURLTest, Tag: "group", Options: &option.URLTestOutboundOptions{
					Outbounds: []option.OutboundReference{{Tag: "tcp-node"}, {Tag: "udp-node"}, {Tag: "idle-node"}},
					URL:       "http://127.0.0.1:1/",
				}},
			},
			Route: &option.RouteOptions{Final: option.OutboundReference{Tag: "group"}},
			LX: &option.LXOptions{WG: &option.LXWGOptions{Idle: &option.LXWGIdleOptions{
				Suspend: badoption.Duration(time.Minute),
			}}},
		},
	})
	require.NoError(t, err)
	require.NoError(t, instance.Start())
	defer instance.Close()

	group, loaded := instance.Outbound().Outbound("group")
	require.True(t, loaded)
	require.Equal(t, "tcp-node", group.(adapter.OutboundGroup).Selected(N.NetworkTCP).Tag())
	require.Equal(t, "udp-node", group.(adapter.OutboundGroup).Selected(N.NetworkUDP).Tag())

	reporter := instance.Router().(adapter.ReachabilityReporter)
	// Until the first walk is published every node counts as reachable, so the
	// node outside the tree is a part of the condition.
	require.Eventually(t, func() bool {
		return reporter.OutboundReachable("tcp-node") && reporter.OutboundReachable("udp-node") &&
			!reporter.OutboundReachable("idle-node")
	}, 10*time.Second, 50*time.Millisecond, "the active routing tree is not the two selected nodes")
}
