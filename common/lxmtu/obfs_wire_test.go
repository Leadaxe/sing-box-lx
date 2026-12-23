package lxmtu

import (
	"testing"

	"github.com/sagernet/quic-go"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-quic/hysteria"
	"github.com/sagernet/sing-quic/hysteria2"

	"github.com/stretchr/testify/require"
)

// wireSizes is the UDP payload of every datagram the obfuscation of the
// clients sends for one QUIC packet.
func wireSizes(t *testing.T, obfs string, packet []byte, geckoMin, geckoMax int) []int {
	t.Helper()
	var codec quic.PacketCodec
	switch obfs {
	case "salamander":
		codec = hysteria2.NewSalamanderCodec([]byte("x"))
	case "gecko":
		codec = hysteria2.NewGeckoCodec([]byte("x"), geckoMin, geckoMax)
	case "xplus":
		codec = hysteria.NewXPlusCodec([]byte("x"))
	}
	var sizes []int
	require.NoError(t, codec.Encode(packet, func(datagram []byte) error {
		sizes = append(sizes, len(datagram))
		return nil
	}))
	return sizes
}

// quic-go takes the salamander bytes out of its largest packet, 1452.
func TestResolverObfsCeiling(t *testing.T) {
	t.Parallel()
	for _, obfsType := range []string{C.Hysteria2ObfsTypeSalamander, C.Hysteria2ObfsTypeGecko} {
		node := hy2Obfs(hy2("1.2.3.4", "wg-in", 0), obfsType, 0)
		(&graph{}).ep("wg-in", C.TypeWireGuard, wg("1.2.3.4", "", 1500)).out("node", C.TypeHysteria2, node).align(t, Policy{})
		want := QUICMaxPacketSize
		if obfsType == C.Hysteria2ObfsTypeSalamander {
			want -= salamanderOverhead
			require.Equal(t, salamanderOverhead, hysteria2.NewSalamanderCodec(nil).Overhead())
		}
		require.Equal(t, want, node.InitialPacketSize, obfsType)
	}
	// The search cannot pass 1500 − 28 − 8, so PMTUD stays on.
	parrot := hy2Obfs(hy2Parrot("1.2.3.4", "wg-in", 0), C.Hysteria2ObfsTypeSalamander, 0)
	(&graph{}).ep("wg-in", C.TypeWireGuard, wg("1.2.3.4", "", 1500)).out("node", C.TypeHysteria2, parrot).align(t, Policy{})
	require.False(t, parrot.DisablePathMTUDiscovery)
}
