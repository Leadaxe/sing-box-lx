package lxmtu

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// hy2Parrot is a hysteria2 node as most configs have it: Chrome parrot on.
func hy2Parrot(server, detour string, packetSize int) *option.Hysteria2OutboundOptions {
	options := hy2(server, detour, packetSize)
	options.DisableChromeParrot = false
	return options
}

// lx: SPEC 120 §4 — quic-go replaces the packet size of a Chrome-parroting
// client with the profile's, so that is the size reported when it fits.
func TestResolverChromeParrotFits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		server     string
		mtu        uint32
		configured int
		mode       Mode
		want       int
		pmtudOff   bool
		line       string
	}{
		{"ipv4", "1.2.3.4", 1420, 0, ModeClamp, 1250, true, "hy2 initial_packet_size → 1250 (chrome parrot; detour wg-in[wireguard] mtu 1420 − 28 ipv4; pmtud off)"},
		{"ipv6", "2606:4700:104::2", 1420, 0, ModeFill, 1230, true, "hy2 initial_packet_size → 1230 (chrome parrot; detour wg-in[wireguard] mtu 1420 − 48 ipv6; pmtud off)"},
		{"domain", "hy2.example.com", 1420, 0, ModeClamp, 1230, true, "hy2 initial_packet_size → 1230 (chrome parrot, 1250 if the domain resolves to ipv4; detour wg-in[wireguard] mtu 1420 − 48 ipv6; pmtud off)"},
		{"exactly 1278", "1.2.3.4", 1278, 0, ModeClamp, 1250, true, "hy2 initial_packet_size → 1250 (chrome parrot; detour wg-in[wireguard] mtu 1278 − 28 ipv4; pmtud off)"},
		{"explicit is not in force", "1.2.3.4", 1420, 1300, ModeFill, 1250, true, "hy2 initial_packet_size 1300 → 1250 (chrome parrot; detour wg-in[wireguard] mtu 1420 − 28 ipv4; pmtud off)"},
		{"explicit below the profile", "1.2.3.4", 1420, 1200, ModeClamp, 1250, true, "hy2 initial_packet_size 1200 → 1250 (chrome parrot; detour wg-in[wireguard] mtu 1420 − 28 ipv4; pmtud off)"},
		{"explicit equal to the profile", "1.2.3.4", 1420, 1250, ModeClamp, 1250, true, "hy2 initial_packet_size 1250 (chrome parrot; detour wg-in[wireguard] mtu 1420 − 28 ipv4; pmtud off)"},
		{"the search ends below the limit", "1.2.3.4", 1500, 0, ModeClamp, 1250, false, "hy2 initial_packet_size → 1250 (chrome parrot; detour wg-in[wireguard] mtu 1500 − 28 ipv4)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			node := hy2Parrot(tc.server, "wg-in", tc.configured)
			decisions := (&graph{}).ep("wg-in", C.TypeWireGuard, wg("1.2.3.4", "", tc.mtu)).out("hy2", C.TypeHysteria2, node).align(t, Policy{Mode: tc.mode})
			require.Equal(t, tc.want, node.InitialPacketSize)
			require.False(t, node.DisableChromeParrot)
			require.Equal(t, tc.pmtudOff, node.DisablePathMTUDiscovery)
			d := findDecision(decisions, "hy2", "initial_packet_size")
			require.NotNil(t, d)
			require.True(t, d.Changed)
			require.Equal(t, uint32(tc.want), d.Effective)
			require.Empty(t, d.Warning)
			require.Equal(t, tc.line, d.String())
		})
	}
}

// lx: SPEC 120 §4 — a tunnel the profile's packet does not fit turns the
// parrot off: with it on, the node would be silent.
func TestResolverChromeParrotDoesNotFit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		server     string
		mtu        uint32
		configured int
		mode       Mode
		want       int
		warning    string
	}{
		{"ipv4, one byte short", "1.2.3.4", 1277, 0, ModeClamp, 1249, "hy2 chrome parrot turned off: its packet of 1250 bytes does not fit (detour wg-in[wireguard] mtu 1277 − 28 ipv4; limit 1249); initial_packet_size 1249"},
		{"ipv6, one byte short", "2606:4700:104::2", 1277, 0, ModeFill, 1229, "hy2 chrome parrot turned off: its packet of 1230 bytes does not fit (detour wg-in[wireguard] mtu 1277 − 48 ipv6; limit 1229); initial_packet_size 1229"},
		{"explicit above the limit", "1.2.3.4", 1260, 1300, ModeFill, 1232, "hy2 chrome parrot turned off: its packet of 1250 bytes does not fit (detour wg-in[wireguard] mtu 1260 − 28 ipv4; limit 1232); initial_packet_size 1232"},
		{"explicit within the limit", "1.2.3.4", 1260, 1210, ModeClamp, 1210, "hy2 chrome parrot turned off: its packet of 1250 bytes does not fit (detour wg-in[wireguard] mtu 1260 − 28 ipv4; limit 1232); initial_packet_size 1210"},
		{"exactly the QUIC minimum", "1.2.3.4", 1228, 0, ModeClamp, 1200, "hy2 chrome parrot turned off: its packet of 1250 bytes does not fit (detour wg-in[wireguard] mtu 1228 − 28 ipv4; limit 1200); initial_packet_size 1200"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			node := hy2Parrot(tc.server, "wg-in", tc.configured)
			decisions := (&graph{}).ep("wg-in", C.TypeWireGuard, wg("1.2.3.4", "", tc.mtu)).out("hy2", C.TypeHysteria2, node).align(t, Policy{Mode: tc.mode})
			require.True(t, node.DisableChromeParrot)
			require.Equal(t, tc.want, node.InitialPacketSize)
			require.True(t, node.DisablePathMTUDiscovery)
			d := findDecision(decisions, "hy2", "initial_packet_size")
			require.NotNil(t, d)
			require.True(t, d.Changed)
			require.Equal(t, tc.warning, d.Warning)
		})
	}
}

// The explicit size was not in force with the parrot on, so it is replaced in
// fill as well: not "clamped".
func TestResolverChromeParrotReplacesExplicitSize(t *testing.T) {
	t.Parallel()
	for _, mode := range []Mode{ModeClamp, ModeFill} {
		for configured, line := range map[int]string{
			1400: "hy2 initial_packet_size 1400 → 1242 replaced (detour wg-in[wireguard] mtu 1270 − 28 ipv4; chrome parrot off, 1400 was not in force with it; pmtud off)",
			1210: "hy2 initial_packet_size 1210 (detour wg-in[wireguard] mtu 1270 − 28 ipv4; chrome parrot off; pmtud off)",
		} {
			node := hy2Parrot("1.2.3.4", "wg-in", configured)
			decisions := (&graph{}).ep("wg-in", C.TypeWireGuard, wg("1.2.3.4", "", 1270)).out("hy2", C.TypeHysteria2, node).align(t, Policy{Mode: mode})
			require.Equal(t, line, findDecision(decisions, "hy2", "initial_packet_size").String(), mode)
		}
	}
}

func TestResolverChromeParrotUntouched(t *testing.T) {
	t.Parallel()
	narrow := func(node *option.Hysteria2OutboundOptions, mtu uint32) *graph {
		return (&graph{}).ep("wg-in", C.TypeWireGuard, wg("1.2.3.4", "", mtu)).out("hy2", C.TypeHysteria2, node)
	}
	t.Run("off only warns", func(t *testing.T) {
		node := hy2Parrot("1.2.3.4", "wg-in", 0)
		decisions := narrow(node, 1277).align(t, Policy{Mode: ModeOff})
		require.Equal(t, *hy2Parrot("1.2.3.4", "wg-in", 0), *node)
		require.Len(t, decisions, 1)
		require.False(t, decisions[0].Changed)
		require.Equal(t, "hy2 chrome parrot packet of 1250 bytes does not fit (detour wg-in[wireguard] mtu 1277 − 28 ipv4; limit 1249)", decisions[0].Warning)
	})
	t.Run("off is silent when the profile fits or the parrot is off", func(t *testing.T) {
		require.Empty(t, narrow(hy2Parrot("1.2.3.4", "wg-in", 0), 1278).align(t, Policy{Mode: ModeOff}))
		require.Empty(t, narrow(hy2("1.2.3.4", "wg-in", 0), 1277).align(t, Policy{Mode: ModeOff}))
	})
	t.Run("below the QUIC minimum turning it off would not help", func(t *testing.T) {
		for _, mode := range []Mode{ModeClamp, ModeFill, ModeOff} {
			for mtu, limit := range map[uint32]string{1220: "1192", 1227: "1199"} {
				node := hy2Parrot("1.2.3.4", "wg-in", 0)
				decisions := narrow(node, mtu).align(t, Policy{Mode: mode})
				require.Equal(t, *hy2Parrot("1.2.3.4", "wg-in", 0), *node)
				require.Len(t, decisions, 1)
				require.False(t, decisions[0].Changed)
				require.Equal(t, fmt.Sprintf("hy2 chrome parrot packet of 1250 bytes does not fit (detour wg-in[wireguard] mtu %d − 28 ipv4; limit %s)", mtu, limit), decisions[0].Warning)
			}
		}
	})
	t.Run("excepted", func(t *testing.T) {
		for _, mode := range []Mode{ModeClamp, ModeFill, ModeOff} {
			node := hy2Parrot("1.2.3.4", "wg-in", 0)
			decisions := narrow(node, 1277).align(t, Policy{Mode: mode, Except: map[string]bool{"hy2": true}})
			require.Equal(t, *hy2Parrot("1.2.3.4", "wg-in", 0), *node)
			for _, d := range decisions {
				require.False(t, d.Changed)
				require.Empty(t, d.Warning)
			}
		}
	})
	t.Run("no tunnel below", func(t *testing.T) {
		node := hy2Parrot("1.2.3.4", "", 0)
		require.Empty(t, (&graph{}).out("hy2", C.TypeHysteria2, node).align(t, Policy{}))
		require.Zero(t, node.InitialPacketSize)
	})
}

// firstPacketConn hands the size of the first datagram written to it over.
type firstPacketConn struct {
	net.PacketConn
	size chan int
}

func (c *firstPacketConn) WriteTo(p []byte, _ net.Addr) (int, error) {
	select {
	case c.size <- len(p):
	default:
	}
	return len(p), nil
}

// The profile sizes are unexported in quic-go. This dials nowhere with the
// pinned library and compares the first packet it sends with our numbers.
func TestChromeParrotPacketSizeMatchesLibrary(t *testing.T) {
	t.Parallel()
	for _, server := range []string{"192.0.2.1", "2001:db8::1"} {
		t.Run(server, func(t *testing.T) {
			udpConn, err := net.ListenPacket("udp", "127.0.0.1:0")
			require.NoError(t, err)
			defer udpConn.Close()
			conn := &firstPacketConn{PacketConn: udpConn, size: make(chan int, 1)}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				defer close(done)
				_, _ = quic.Dial(ctx, conn, net.UDPAddrFromAddrPort(netip.AddrPortFrom(netip.MustParseAddr(server), 443)),
					&tls.Config{ServerName: "example.com", NextProtos: []string{"h3"}},
					&quic.Config{ChromeParrot: true, InitialPacketSize: 1200})
			}()
			defer func() {
				cancel()
				<-done
			}()
			select {
			case size := <-conn.size:
				require.Equal(t, ChromeParrotPacketSize(server), size)
			case <-time.After(10 * time.Second):
				t.Fatal("no packet sent")
			}
		})
	}
}
