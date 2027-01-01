//go:build with_quic

package masque

import (
	"context"
	"net/netip"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-tun/gtcpip/header"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 204 — a server on IPv6: the temporary tunnel, the packets in it, the
// question and the direct line are of its family.

// The opening and the move, with the large datagram: its ACK leaves from the
// direct line, and the connection has the full MSS.
func TestHandshakeDetourServer6(t *testing.T) {
	t.Parallel()
	for name, domain := range map[string]string{"address": "", "domain": "example.com"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stand := newDetourStand(t, detourOptions{probe: true, ipv6: true, domain: domain, prepare: func(stand *detourStand) {
				stand.direct.onDial = func(conn *movableConnLx) {
					require.True(t, conn.local.Addr().Is6())
					time.Sleep(60 * time.Millisecond)
				}
			}})
			stand.requireUp(t)
			port, wide := stand.direct.last()
			require.True(t, wide)
			require.True(t, netip.MustParseAddrPort(port).Addr().Is6())
			require.Eventually(t, func() bool { return stand.server.measured.acked() != "" }, 5*time.Second, time.Millisecond)
			require.Equal(t, port, stand.server.measured.acked())
			require.Equal(t, 1, stand.server.connCount())
			require.Equal(t, 1, stand.journal.count("INFO moved to the direct line, "+port+" -> "+stand.server.address.String()))
			require.NotContains(t, stand.journal.all(), "ERROR")
		})
	}
}

// O16 on IPv6: a line without the limit of the server is not opened again, one
// under it is, once.
func TestHandshakeDetourServer6Unverified(t *testing.T) {
	t.Parallel()
	for name, deaf := range map[string]int{"verified": 0, "unverified": 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stand := newDetourStand(t, detourOptions{probe: true, ipv6: true, limited: &limitedConn{deaf: deaf, delay: 30 * time.Millisecond}})
			stand.waitConns(t, deaf+1)
			stand.requireUp(t)
			require.Equal(t, deaf+1, stand.server.connCount())
			require.Equal(t, deaf, stand.journal.count("INFO "+unverifiedReopenLx))
			require.Zero(t, stand.journal.count(narrowLineLx))
		})
	}
}

// O9 and O13 on IPv6.
func TestHandshakeDetourServer6NarrowLine(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, ipv6: true, prepare: narrowLine})
	stand.waitConns(t, 2)
	stand.requireUp(t)
	_, wide := stand.direct.last()
	require.False(t, wide)
	require.Equal(t, uint16(narrowMSSLx), stand.dial(t))
	require.Equal(t, 1, stand.journal.count("INFO "+narrowLineLx))
	require.Equal(t, 1, stand.journal.count("opening for a narrow line, no wait"))
}

// O8: the server answers once and goes silent, as WARP does in some moves
// over IPv6. The next opening begins at once; the third silence is F3.
func TestHandshakeDetourServer6SilentMove(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		mutes  int
		ipv6   bool
		conns  int
		failed string
	}{
		"once":  {1, true, 2, ""},
		"twice": {2, true, 3, ""},
		"more":  {9, true, 3, "move to the direct line: the server went silent after the first answer"},
		"IPv4":  {9, false, 3, "move to the direct line: the server went silent after the first answer"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stand := newDetourStand(t, detourOptions{probe: true, ipv6: test.ipv6, prepare: func(stand *detourStand) { stand.direct.mutes = test.mutes }})
			if test.failed != "" {
				require.Equal(t, test.failed, stand.requireFailed(t))
			} else {
				stand.requireUp(t)
				// Without the rule a failure takes 5 s of the move and 1 s of the pause.
				require.Less(t, stand.endpoint.MASQUEStatus().ConnectedSince.Sub(stand.begun), time.Duration(test.mutes)*5*time.Second)
				require.NotContains(t, stand.journal.all(), "ERROR")
			}
			require.Equal(t, test.conns, stand.server.connCount())
			require.Equal(t, test.conns-1, stand.journal.count("INFO "+silentMoveLx))
		})
	}
}

func TestPathWatchWentSilent(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		watch, boundAt := newPathWatchLx(), time.Now()
		require.True(t, watch.isEmpty())
		time.Sleep(3 * time.Second)
		require.False(t, watch.wentSilent(boundAt, 3*time.Second))
		time.Sleep(time.Millisecond)
		require.True(t, watch.wentSilent(boundAt, 3*time.Second), "nothing has come")
		watch, boundAt = newPathWatchLx(), time.Now()
		time.Sleep(60 * time.Millisecond)
		watch.noteReceived(366)
		require.False(t, watch.isEmpty())
		time.Sleep(silentMoveTimeLx)
		require.False(t, watch.wentSilent(boundAt, 0))
		time.Sleep(time.Millisecond)
		require.True(t, watch.wentSilent(boundAt, 0))
		watch.noteReceived(1200)
		require.False(t, watch.wentSilent(boundAt, 0))
		watch, boundAt = newPathWatchLx(), time.Now()
		time.Sleep(300 * time.Millisecond) // a slow line
		watch.noteReceived(366)
		time.Sleep(3 * time.Second)
		require.False(t, watch.wentSilent(boundAt, 0))
	})
}

// How long a line may bring nothing: by its own time, else by the one of the carrier.
func TestMovableConnSilentTime(t *testing.T) {
	t.Parallel()
	const ms = time.Millisecond
	for want, trips := range map[time.Duration][2]time.Duration{
		1500 * ms: {0, 500 * ms},
		1800 * ms: {0, 600 * ms},
		1501 * ms: {0, 1501 * ms / 3},
		2700 * ms: {270 * ms, 2 * time.Second},
	} {
		conn := &movableConnLx{lineTrip: trips[0], carriedTrip: trips[1]}
		require.InDelta(t, want, conn.silentTime(), float64(ms))
	}
	require.Equal(t, silentMoveTimeLx, (&movableConnLx{lineTrip: 65 * ms, carriedTrip: 3 * time.Second}).silentTime())
}

// O5: the large datagram comes before the reply. It holds nothing back, the move
// goes at once, and the segments over IPv6 stay small.
func TestHandshakeDetourServer6LargeFirst(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{ipv6: true, prepare: func(stand *detourStand) {
		stand.server.early = true
		stand.direct.onDial = func(conn *movableConnLx) {
			conn.heldAccess.Lock()
			defer conn.heldAccess.Unlock()
			require.Nil(t, conn.held)
			require.Nil(t, conn.heldTimer, "nothing has waited")
		}
	}})
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	require.NoError(t, stand.endpoint.client.WaitSessionLx(ctx, false), "%s", stand.journal.all())
	require.Equal(t, 1, stand.journal.count("large packet of WARP before the move: true, waited 0 ms"))
	require.Equal(t, 1, stand.journal.count("was acknowledged before the move"))
	require.Equal(t, uint16(narrowMSSLx), stand.forward(t, header.TCPFlagSyn, 1220))
	require.Equal(t, 1, stand.server.connCount())
	require.Zero(t, stand.journal.count(narrowLineLx))
	stand.requireEcho(t)
}

// F1: the error of a jump server without IPv6 names the cause.
func TestHandshakeDetourServer6HelperRefuses(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{ipv6: true, prepare: func(stand *detourStand) { stand.helper.refuses = true }})
	require.Equal(t, "handshake detour helper: socks5: request rejected, code=1; the server address is IPv6, the jump server has to support IPv6", stand.requireFailed(t))
	require.Zero(t, stand.direct.count())
}

// O3: a domain with IPv6 addresses alone and no IPv6 address in the tunnel.
func TestHandshakeDetourServer6NoAddress(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{ipv6: true, domain: "example.com", node: `, "address": ["172.16.0.2/32"]`})
	require.Equal(t, "handshake detour helper: the tunnel has no IPv6 address for the server ::1", stand.requireFailed(t))
	require.Zero(t, stand.helper.dials.Load())
}

func TestUDP6Packet(t *testing.T) {
	t.Parallel()
	source, destination := netip.MustParseAddrPort("[2606:4700:110::2]:20000"), netip.MustParseAddrPort("[2606:4700:103::2]:443")
	for _, size := range []int{0, 1, 2, 1351, 1452} {
		packet := make([]byte, udp6HeaderSizeLx+size)
		for i := range size {
			packet[udp6HeaderSizeLx+i] = byte(i + 1)
		}
		encodeUDPLx(packet, source, destination)
		from, to, content, isValid := readUDP(packet)
		require.True(t, isValid, "the checksum")
		require.Equal(t, source, from)
		require.Equal(t, destination, to)
		payload, matched := decodeUDPLx(packet, source, destination)
		require.True(t, matched)
		require.Equal(t, content, payload)
		require.Len(t, payload, size)
		for _, other := range []func(packet []byte){
			func(packet []byte) { packet[header.IPv6NextHeaderOffset] = 44 }, // a fragment
			func(packet []byte) { packet[8]++ },
			func(packet []byte) { packet[24]++ },
			func(packet []byte) { packet[41]++ },
			func(packet []byte) { packet[44], packet[45] = 0, 7 }, // shorter than its header
		} {
			changed := append([]byte(nil), packet...)
			other(changed)
			_, matched = decodeUDPLx(changed, source, destination)
			require.False(t, matched)
		}
		_, matched = decodeUDPLx(packet[:len(packet)-1], source, destination)
		require.False(t, matched)
	}
	question, err := newPathQuestionLx(source.Addr())
	require.NoError(t, err)
	require.Len(t, question.datagram, pathAnswerSizeLx(source.Addr()))
	question.renew()
	_, to, _, isValid := readUDP(question.datagram[1:])
	require.True(t, isValid)
	require.Equal(t, pathQuestionServer6Lx, to)
}
