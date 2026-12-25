//go:build with_tailscale && with_awg && with_tailscale_awg

package tailscale

import (
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
)

func TestAWGIndependentPeerDialersLx(t *testing.T) {
	for _, tc := range []struct {
		name          string
		control       string
		peer          string
		derp          string
		mode          string
		expectedPeer  string
		expectedError bool
	}{
		{name: "control native and peer proxied", peer: "vless", derp: "vless", expectedPeer: "vless"},
		{name: "control and peer independent", control: "login", peer: "peer", expectedPeer: "peer"},
		{name: "legacy shared carrier", control: "legacy", expectedPeer: "legacy"},
		{name: "legacy forced relay", control: "legacy", mode: "derp"},
		{name: "reject relay with UDP dialer", peer: "vless", mode: "derp", expectedError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			options := option.TailscaleEndpointOptions{
				AWG: &option.TailscaleAWGOptions{
					Version:    2,
					Parameters: option.AmneziaWGOptions{S4: 21},
				},
				UnderlayMode: tc.mode,
			}
			options.Detour.Tag = tc.control
			if tc.peer != "" {
				options.WireGuardDialer = &option.DialerOptions{}
				options.WireGuardDialer.Detour.Tag = tc.peer
			}
			if tc.derp != "" {
				options.DERPDialer = &option.DialerOptions{}
				options.DERPDialer.Detour.Tag = tc.derp
			}
			config, err := prepareTransportLx(&options, 1280, log.NewNOPFactory().Logger())
			if tc.expectedError {
				if err == nil {
					t.Fatal("conflicting carrier configuration was accepted")
				}
				return
			}
			if err != nil || config.framing == nil || config.mode != "awg2" {
				t.Fatalf("valid AWG profile not accepted: %v", err)
			}
			var actualPeer string
			if options.WireGuardDialer != nil {
				actualPeer = options.WireGuardDialer.Detour.Tag
			}
			if actualPeer != tc.expectedPeer || options.Detour.Tag != tc.control {
				t.Fatalf("control detour = %q, peer detour = %q, want %q and %q", options.Detour.Tag, actualPeer, tc.control, tc.expectedPeer)
			}
		})
	}
}
