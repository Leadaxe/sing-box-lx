//go:build with_quic

package masque

import (
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-tun/gtcpip/header"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 204 — the check of TCP, off in the builds, on the stand of
// handshake_detour_lx_test.go.

func TestHandshakeDetourTCP(t *testing.T) {
	t.Parallel()
	require.False(t, newDetourStand(t, detourOptions{prepare: silentHelper}).endpoint.handshakeDetour.checkTCP)
	for name, test := range map[string]struct {
		silent, delay int // the tunnels that answer no SYN, the milliseconds of one way
	}{
		"works":            {},
		"round trip 600":   {delay: 600},
		"one silent":       {silent: 1},
		"all are silent":   {silent: 100},
		"silent, slow too": {silent: 1, delay: 300},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stand := newDetourStand(t, detourOptions{
				probe: true, limited: &limitedConn{delay: time.Duration(test.delay) * time.Millisecond}, checkTCP: true,
				prepare: func(stand *detourStand) { stand.server.silentTCP = test.silent },
			})
			reopened := min(test.silent, verifyReopenLx)
			stand.waitConns(t, reopened+1)
			require.Eventually(t, stand.endpoint.client.Ready, 10*time.Second, time.Millisecond, "%s", stand.journal.all())
			stand.requireUp(t)
			require.Equal(t, reopened+1, stand.server.connCount())
			require.Equal(t, reopened, stand.journal.count("INFO "+silentTCPReopenLx))
			var accepted int
			if test.silent > verifyReopenLx {
				accepted = 1
			}
			require.Equal(t, accepted, stand.journal.count("WARN "+silentTCPAcceptLx))
			require.Equal(t, 1-accepted, stand.journal.count("TCP opens through the tunnel"))
			require.Zero(t, stand.journal.count(narrowLineLx))
			require.NotContains(t, stand.journal.all(), "ERROR")
		})
	}
}

func TestPathSYN(t *testing.T) {
	t.Parallel()
	syn := newPathSYNLx(netip.MustParseAddr("172.16.0.2"))
	datagram := syn.datagram(header.TCPFlagSyn, syn.sequence, 0)
	ipHdr := header.IPv4(datagram[1:])
	require.True(t, ipHdr.IsValid(len(datagram)-1))
	require.True(t, ipHdr.IsChecksumValid())
	tcpHdr := header.TCP(ipHdr.Payload())
	require.True(t, tcpHdr.IsChecksumValid(ipHdr.SourceAddress(), ipHdr.DestinationAddress(), 0, 0))
	_, matched := syn.matches(datagram)
	require.False(t, matched, "the segment itself")
	_, matched = syn.matches(nil)
	require.False(t, matched)
	_, matched = (*pathSYNLx)(nil).matches(datagram)
	require.False(t, matched)
}
