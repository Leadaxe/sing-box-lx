package socks

import (
	"context"
	"slices"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 187 — the facts lx.fast_fail.auto reads from a SOCKS outbound
// (ALGORITHM §10.3, AU1, AU3).
func TestFastFailFactsLx(t *testing.T) {
	cases := []struct {
		version  string
		uot      bool
		network  string
		socks4   bool
		networks []string
	}{
		{version: "", socks4: false, networks: []string{N.NetworkTCP, N.NetworkUDP}},
		{version: "5", socks4: false, networks: []string{N.NetworkTCP, N.NetworkUDP}},
		{version: "4", socks4: true, networks: []string{N.NetworkTCP}},
		{version: "4a", socks4: true, networks: []string{N.NetworkTCP}},
		{version: "4a", uot: true, socks4: true, networks: []string{N.NetworkTCP, N.NetworkUDP}},
		{version: "4", uot: true, socks4: true, networks: []string{N.NetworkTCP}},
		{version: "5", network: N.NetworkTCP, socks4: false, networks: []string{N.NetworkTCP}},
	}
	for _, test := range cases {
		options := option.SOCKSOutboundOptions{
			ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
			Version:       test.version,
			Network:       option.NetworkList(test.network),
		}
		if test.uot {
			options.UDPOverTCP = &option.UDPOverTCPOptions{Enabled: true}
		}
		created, err := NewOutbound(context.Background(), nil, log.NewNOPFactory().NewLogger("socks"), "socks-out", options)
		if err != nil {
			t.Fatalf("version %q: %v", test.version, err)
		}
		outbound := created.(*Outbound)
		if got := outbound.FastFailSOCKS4Lx(); got != test.socks4 {
			t.Errorf("version %q: SOCKS4 %v, want %v", test.version, got, test.socks4)
		}
		if got := outbound.FastFailNetworksLx(); !slices.Equal(got, test.networks) {
			t.Errorf("version %q uot %v network %q: networks %v, want %v", test.version, test.uot, test.network, got, test.networks)
		}
	}
}
