package lxmtu

import (
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 120 §2 — a wireguard endpoint with s4 and without mtu runs at
// 1280, so that is its capacity and its own starting value.
func TestResolverAWGDefaultMTU(t *testing.T) {
	t.Parallel()
	awg := func(detour string) *option.WireGuardEndpointOptions {
		options := wg("1.2.3.4", detour, 0)
		options.S4 = 20
		return options
	}
	t.Run("capacity", func(t *testing.T) {
		exit := wg("1.2.3.4", "awg", 0)
		(&graph{}).ep("awg", C.TypeWireGuard, awg("")).ep("wg-exit", C.TypeWireGuard, exit).align(t, Policy{})
		require.Equal(t, uint32(1280-60), exit.MTU)
		tuic := &option.TUICOutboundOptions{}
		tuic.Server = "1.2.3.4"
		tuic.Detour = option.OutboundReference{Tag: "awg"}
		(&graph{}).ep("awg", C.TypeWireGuard, awg("")).out("tuic", C.TypeTUIC, tuic).align(t, Policy{})
		require.Equal(t, 1280-28, tuic.InitialPacketSize)
	})
	t.Run("not raised above 1280", func(t *testing.T) {
		for _, mode := range []Mode{ModeClamp, ModeFill} {
			exit := awg("wg-in")
			decisions := (&graph{}).ep("wg-in", C.TypeWireGuard, wg("1.2.3.4", "", 1408)).ep("awg", C.TypeWireGuard, exit).align(t, Policy{Mode: mode})
			require.Zero(t, exit.MTU) // left to the endpoint, which takes 1280
			d := findDecision(decisions, "awg", "mtu")
			require.NotNil(t, d)
			require.False(t, d.Changed)
			require.Equal(t, uint32(1280), d.Effective)
		}
	})
	t.Run("lowered from 1280", func(t *testing.T) {
		exit := awg("wg-in")
		decisions := (&graph{}).ep("wg-in", C.TypeWireGuard, wg("1.2.3.4", "", 1300)).ep("awg", C.TypeWireGuard, exit).align(t, Policy{})
		require.Equal(t, uint32(1300-60-20), exit.MTU)
		require.Equal(t, uint32(1280), findDecision(decisions, "awg", "mtu").Configured)
	})
}
