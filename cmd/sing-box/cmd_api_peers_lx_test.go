//go:build with_lx_command

package main

import (
	"slices"
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
)

// SPEC 114: without a tag the command asks about WG/AWG endpoints only. A Tailscale
// endpoint has a state too, and asking GetWireGuardStatus about it ends the command.
func TestAPIPeersEndpointTags(t *testing.T) {
	tags := wireGuardEndpointTags([]*daemon.GroupItem{
		{Tag: "direct", Type: C.TypeDirect},
		{Tag: "warp", Type: C.TypeWireGuard, EndpointState: "up"},
		{Tag: "tailnet", Type: C.TypeTailscale, EndpointState: "up"},
		{Tag: "awg", Type: C.TypeWireGuard, EndpointState: "asleep"},
	})
	if !slices.Equal(tags, []string{"warp", "awg"}) {
		t.Fatalf("tags = %v, want the WireGuard endpoints", tags)
	}
}

// SPEC 115: with several Tailscale endpoints the command asks for --endpoint, so it has it.
func TestAPITailscalePeersEndpointFlag(t *testing.T) {
	defer func() { commandAPITailscaleFlagEndpoint = "" }()
	if err := commandAPITailscalePeers.ParseFlags([]string{"--endpoint", "tailnet"}); err != nil {
		t.Fatal(err)
	}
	if commandAPITailscaleFlagEndpoint != "tailnet" {
		t.Fatalf("endpoint = %q", commandAPITailscaleFlagEndpoint)
	}
}
