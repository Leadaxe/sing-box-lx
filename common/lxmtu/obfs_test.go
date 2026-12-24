package lxmtu

import (
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

func hy2Obfs(node *option.Hysteria2OutboundOptions, obfsType string, geckoMax int) *option.Hysteria2OutboundOptions {
	node.Obfs = &option.Hysteria2Obfs{Type: obfsType, Password: "x"}
	node.Obfs.GeckoOptions.MaxPacketSize = geckoMax
	return node
}

func hy1Obfs(obfs string) *option.HysteriaOutboundOptions {
	node := &option.HysteriaOutboundOptions{Obfs: obfs}
	node.Server = "1.2.3.4"
	node.Detour = option.OutboundReference{Tag: "wg-in"}
	return node
}

// lx: SPEC 120 §4 — the bytes an obfuscation adds to every packet are paid on
// top of the IP and UDP headers.
func TestResolverObfs(t *testing.T) {
	t.Parallel()
	align := func(t *testing.T, typeName string, node any, mtu uint32) *Decision {
		d := findDecision((&graph{}).ep("wg-in", C.TypeWireGuard, wg("1.2.3.4", "", mtu)).out("node", typeName, node).align(t, Policy{}), "node", "initial_packet_size")
		require.NotNil(t, d)
		return d
	}
	t.Run("hysteria2", func(t *testing.T) {
		for _, obfsType := range []string{C.Hysteria2ObfsTypeSalamander, C.Hysteria2ObfsTypeGecko} {
			node := hy2Obfs(hy2("1.2.3.4", "wg-in", 0), obfsType, 0)
			d := align(t, C.TypeHysteria2, node, 1280)
			require.Equal(t, 1280-28-8, node.InitialPacketSize)
			require.Equal(t, 36, d.Overhead)
			require.Equal(t, "node initial_packet_size → 1244 (detour wg-in[wireguard] mtu 1280 − 36 ipv4 (obfs "+obfsType+" 8); pmtud off)", d.String())
			require.Empty(t, d.Warning)
		}
	})
	t.Run("hysteria", func(t *testing.T) {
		node := hy1Obfs("x")
		require.Equal(t, "node initial_packet_size → 1236 (detour wg-in[wireguard] mtu 1280 − 44 ipv4 (obfs 16); pmtud off)", align(t, C.TypeHysteria, node, 1280).String())
		require.Equal(t, 1280-28-16, node.InitialPacketSize)
		node = hy1Obfs("")
		require.Equal(t, uint32(1280-28), align(t, C.TypeHysteria, node, 1280).Effective)
	})
	t.Run("chrome parrot", func(t *testing.T) {
		node := hy2Obfs(hy2Parrot("1.2.3.4", "wg-in", 0), C.Hysteria2ObfsTypeSalamander, 0)
		d := align(t, C.TypeHysteria2, node, 1286)
		require.False(t, node.DisableChromeParrot)
		require.Equal(t, "node initial_packet_size → 1250 (chrome parrot; detour wg-in[wireguard] mtu 1286 − 36 ipv4 (obfs salamander 8); pmtud off)", d.String())
		node = hy2Obfs(hy2Parrot("1.2.3.4", "wg-in", 0), C.Hysteria2ObfsTypeSalamander, 0)
		d = align(t, C.TypeHysteria2, node, 1285)
		require.True(t, node.DisableChromeParrot)
		require.Equal(t, 1249, node.InitialPacketSize)
		require.Equal(t, "node chrome parrot turned off: its packet of 1250 bytes does not fit (detour wg-in[wireguard] mtu 1285 − 36 ipv4 (obfs salamander 8); limit 1249); initial_packet_size 1249", d.Warning)
	})
	t.Run("chrome parrot, off", func(t *testing.T) {
		node := hy2Obfs(hy2Parrot("1.2.3.4", "wg-in", 0), C.Hysteria2ObfsTypeSalamander, 0)
		decisions := (&graph{}).ep("wg-in", C.TypeWireGuard, wg("1.2.3.4", "", 1285)).out("node", C.TypeHysteria2, node).align(t, Policy{Mode: ModeOff})
		require.Len(t, decisions, 1)
		require.False(t, node.DisableChromeParrot)
	})
	t.Run("gecko max_packet_size", func(t *testing.T) {
		// It is the whole UDP payload of a piece of a handshake packet.
		require.Empty(t, align(t, C.TypeHysteria2, hy2Obfs(hy2("1.2.3.4", "wg-in", 0), C.Hysteria2ObfsTypeGecko, 1252), 1280).Warning)
		require.Equal(t, "node obfs gecko max_packet_size 1253 does not fit (detour wg-in[wireguard] mtu 1280 − 28 ipv4; limit 1252): some handshake packets will be fragmented",
			align(t, C.TypeHysteria2, hy2Obfs(hy2("1.2.3.4", "wg-in", 0), C.Hysteria2ObfsTypeGecko, 1253), 1280).Warning)
	})
}

// The sizes are unexported in sing-quic: what the pinned library puts on the
// wire for one QUIC packet is compared with our numbers.
func TestObfsOverheadMatchesLibrary(t *testing.T) {
	t.Parallel()
	const size = 1250
	short := make([]byte, size) // a data packet: the high bit of the first byte is 0
	long := make([]byte, size)  // a handshake packet
	long[0] = 0x80
	require.Equal(t, []int{size + salamanderOverhead}, wireSizes(t, "salamander", short, 0, 0))
	require.Equal(t, []int{size + salamanderOverhead}, wireSizes(t, "salamander", long, 0, 0))
	require.Equal(t, []int{size + xplusOverhead}, wireSizes(t, "xplus", short, 0, 0))
	require.Equal(t, []int{size + xplusOverhead}, wireSizes(t, "xplus", long, 0, 0))
	require.Equal(t, []int{size + salamanderOverhead}, wireSizes(t, "gecko", short, 512, 1200))
	// gecko cuts a handshake packet into 2–8 pieces and pads each up to
	// max_packet_size, the total with its own headers. A piece that is larger
	// by itself goes unpadded and stays far below the QUIC minimum.
	for range 200 {
		pieces := wireSizes(t, "gecko", long, 1300, 1300)
		require.GreaterOrEqual(t, len(pieces), 2)
		for _, piece := range pieces {
			require.Equal(t, 1300, piece)
		}
		for _, piece := range wireSizes(t, "gecko", long, 20, 20) {
			require.Less(t, piece, QUICMinPacketSize)
		}
	}
}
