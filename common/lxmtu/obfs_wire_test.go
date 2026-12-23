package lxmtu

import (
	"net"
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-quic/hysteria"
	"github.com/sagernet/sing-quic/hysteria2"

	"github.com/stretchr/testify/require"
)

type writeSizeConn struct {
	net.Conn
	sizes []int
}

func (c *writeSizeConn) Write(p []byte) (int, error) {
	c.sizes = append(c.sizes, len(p))
	return len(p), nil
}

// wireSizes is the UDP payload of every datagram the obfuscation of the
// clients sends for one QUIC packet.
func wireSizes(t *testing.T, obfs string, packet []byte, geckoMin, geckoMax int) []int {
	t.Helper()
	recorder := &writeSizeConn{}
	var conn net.Conn
	switch obfs {
	case "salamander":
		conn = hysteria2.NewSalamanderClientConn(recorder, []byte("x"))
	case "gecko":
		conn = hysteria2.NewGeckoClientConn(recorder, []byte("x"), geckoMin, geckoMax)
	case "xplus":
		conn = hysteria.NewXPlusClientConn(recorder, []byte("x"))
	}
	_, err := conn.Write(packet)
	require.NoError(t, err)
	return recorder.sizes
}

// On the 1.14 line the largest packet is 1452 whatever the obfuscation adds.
func TestResolverObfsCeiling(t *testing.T) {
	t.Parallel()
	for _, obfsType := range []string{C.Hysteria2ObfsTypeSalamander, C.Hysteria2ObfsTypeGecko} {
		node := hy2Obfs(hy2("1.2.3.4", "wg-in", 0), obfsType, 0)
		(&graph{}).ep("wg-in", C.TypeWireGuard, wg("1.2.3.4", "", 1500)).out("node", C.TypeHysteria2, node).align(t, Policy{})
		want := QUICMaxPacketSize
		require.Equal(t, want, node.InitialPacketSize, obfsType)
	}
	// The search cannot pass 1500 − 28 − 8, so PMTUD stays on.
	parrot := hy2Obfs(hy2Parrot("1.2.3.4", "wg-in", 0), C.Hysteria2ObfsTypeSalamander, 0)
	(&graph{}).ep("wg-in", C.TypeWireGuard, wg("1.2.3.4", "", 1500)).out("node", C.TypeHysteria2, parrot).align(t, Policy{})
	require.False(t, parrot.DisablePathMTUDiscovery)
}
