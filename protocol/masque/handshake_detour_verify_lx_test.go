//go:build with_quic

package masque

import (
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/quic-go/quicvarint"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 204 — O16, the address of the direct line the server has not verified,
// on the stand of handshake_detour_lx_test.go.

// limitedConn is the socket of the server with the limit of RFC 9000, 9.3: an
// address of a direct line gets three bytes for each one that came from it, and
// every datagram is padded to all that is left, as WARP does. The limit ends
// with the second datagram after the first answer, where the PATH_RESPONSE
// would be; on the first deaf lines it never does.
type limitedConn struct {
	net.PacketConn
	server *detourServer
	delay  time.Duration // one way
	deaf   int

	access sync.Mutex
	peers  map[string]*limitedPeer
}

type limitedPeer struct {
	credit   int
	deaf     bool
	answered bool
	verified bool
	padded   int
}

func (c *limitedConn) peer(address string) *limitedPeer {
	c.server.access.Lock()
	isExit := c.server.exits[address]
	c.server.access.Unlock()
	if isExit {
		return nil
	}
	peer := c.peers[address]
	if peer == nil {
		peer = &limitedPeer{deaf: len(c.peers) < c.deaf}
		c.peers[address] = peer
	}
	return peer
}

func (c *limitedConn) ReadFrom(p []byte) (int, net.Addr, error) {
	n, address, err := c.PacketConn.ReadFrom(p)
	if err != nil {
		return n, address, err
	}
	c.access.Lock()
	defer c.access.Unlock()
	if peer := c.peer(address.String()); peer != nil {
		peer.credit += 3 * n
		peer.verified = peer.verified || peer.answered && !peer.deaf
	}
	return n, address, nil
}

func (c *limitedConn) WriteTo(p []byte, address net.Addr) (int, error) {
	if len(p) == 1200 && !c.isVerified(address.String()) {
		// The server of the stand checks the address too, with the full size at
		// once, and does not follow the client before that. It goes past the
		// direct line, the limit there is the matter of this socket alone.
		opener, _, _ := c.server.lastConn()
		address = M.ParseSocksaddr(opener).UDPAddr()
	}
	packet, passes := c.limit(p, address.String())
	if passes {
		if c.delay > 0 {
			time.AfterFunc(c.delay, func() { _, _ = c.PacketConn.WriteTo(packet, address) })
		} else {
			_, _ = c.PacketConn.WriteTo(packet, address)
		}
	}
	return len(p), nil
}

func (c *limitedConn) limit(p []byte, address string) (packet []byte, passes bool) {
	c.access.Lock()
	defer c.access.Unlock()
	packet = append([]byte(nil), p...)
	peer := c.peer(address)
	if peer == nil || peer.verified {
		return packet, true
	}
	if len(p) > peer.credit {
		return nil, false
	}
	padding := min(peer.credit, 1452) - len(p)
	peer.credit -= len(p)
	if padding >= 32 {
		// A Handshake packet in front: its keys are gone, QUIC goes on to the
		// next packet of the datagram.
		peer.credit -= padding
		header := []byte{0xe0, 0, 0, 0, 1, 0, 0}
		header = append(header, quicvarint.AppendWithLen(nil, uint64(padding-len(header)-2), 2)...)
		packet = append(append(header, make([]byte, padding-len(header))...), p...)
		peer.padded++
	}
	peer.answered = true
	return packet, true
}

func (c *limitedConn) isVerified(address string) bool {
	c.access.Lock()
	defer c.access.Unlock()
	peer := c.peer(address)
	return peer == nil || peer.verified
}

func (c *limitedConn) paddedTo(address string) int {
	c.access.Lock()
	defer c.access.Unlock()
	return c.peers[address].padded
}

// The server never verifies the first address, or the first two: the tunnel is
// opened again and works, and the line is not taken for a narrow one. The third
// is taken as it is.
func TestHandshakeDetourUnverified(t *testing.T) {
	t.Parallel()
	for _, deaf := range []int{0, 1, 2, 3} {
		t.Run(string(rune('0'+deaf)), func(t *testing.T) {
			t.Parallel()
			stand := newDetourStand(t, detourOptions{probe: true, limited: &limitedConn{deaf: deaf}})
			stand.waitConns(t, min(deaf+1, 3))
			if deaf < 3 {
				stand.requireUp(t)
			} else {
				require.Eventually(t, stand.endpoint.client.Ready, 10*time.Second, time.Millisecond, "%s", stand.journal.all())
			}
			time.Sleep(200 * time.Millisecond)
			reopened, accepted := min(deaf, 2), max(deaf-2, 0)
			require.Equal(t, reopened+1, stand.server.connCount())
			require.Equal(t, reopened+1, stand.direct.count())
			require.Equal(t, int64(reopened+1), stand.helper.dials.Load())
			require.Equal(t, reopened, stand.journal.count("INFO "+unverifiedReopenLx))
			require.Equal(t, accepted, stand.journal.count("WARN "+unverifiedAcceptLx))
			require.Zero(t, stand.journal.count(narrowLineLx))
			require.NotContains(t, stand.journal.all(), "ERROR")
			stand.server.access.Lock()
			for _, opener := range stand.server.openers { // F4
				require.True(t, stand.server.exits[opener])
			}
			stand.server.access.Unlock()
			if deaf > 0 {
				stand.direct.access.Lock()
				first := stand.direct.ports[0]
				stand.direct.access.Unlock()
				require.GreaterOrEqual(t, stand.server.limited.paddedTo(first), verifyAnswersLx)
			}
			t.Log(deaf, "open after", stand.endpoint.MASQUEStatus().ConnectedSince.Sub(stand.begun))
		})
	}
}

// A round trip of 600 ms and no losses: not one opening more, on a wide
// connection and on a narrow one.
func TestHandshakeDetourVerifySlow(t *testing.T) {
	t.Parallel()
	for name, probe := range map[string]bool{"wide": true, "narrow": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stand := newDetourStand(t, detourOptions{probe: probe, limited: &limitedConn{delay: 600 * time.Millisecond}})
			stand.requireUp(t)
			require.Equal(t, 1, stand.server.connCount())
			require.Zero(t, stand.journal.count(unverifiedReopenLx))
			require.Zero(t, stand.journal.count(narrowLineLx))
			require.NotContains(t, stand.journal.all(), "ERROR")
		})
	}
}

// The sizes the server sent on the stand (SPEC 204, section 8).
func TestPathWatchVerdict(t *testing.T) {
	t.Parallel()
	const question, answer = 61, 93
	for name, test := range map[string]struct {
		before, sent, received []int // before: ahead of the check, sent then received
		answer                 int
		want                   pathVerdictLx
	}{
		"nothing came":                   {sent: []int{102}, answer: 0, want: pathUnknownLx},
		"three times the question":       {sent: []int{102}, received: []int{306}, answer: answer, want: pathUnverifiedLx},
		"with an ACK of ours":            {sent: []int{41, 102}, received: []int{429}, answer: answer, want: pathUnverifiedLx},
		"three times an ACK alone":       {sent: []int{102, 46}, received: []int{138}, answer: answer, want: pathUnknownLx},
		"as it is":                       {sent: []int{102}, received: []int{121}, answer: answer, want: pathVerifiedLx},
		"after an ACK and before one":    {sent: []int{102}, received: []int{23, 121, 23}, answer: answer, want: pathVerifiedLx},
		"in a probe of the path":         {before: []int{1391}, sent: []int{102}, received: []int{1452}, answer: answer, want: pathUnknownLx},
		"more than the limit, no answer": {before: []int{102, 47}, sent: []int{53, 45}, received: []int{306, 141, 1452}, want: pathVerifiedLx},
		"the limit to the byte":          {sent: []int{484}, received: []int{1452}, want: pathUnknownLx},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			watch := new(pathWatchLx)
			for _, size := range test.before {
				watch.noteSent(size)
			}
			watch.begin()
			for _, size := range test.sent {
				watch.noteSent(size)
			}
			for _, size := range test.received {
				watch.noteReceived(size)
			}
			require.Equal(t, test.want, watch.verdict(question, test.answer))
		})
	}
	var none *pathWatchLx // after the opening
	none.noteSent(1)
	none.noteReceived(1)
}

// The series: at most two openings more, all of it inside 15 s, a new one after
// that, after a verified address and after a network change.
func TestReopenUnverified(t *testing.T) {
	t.Parallel()
	now := time.Now()
	detour := &handshakeDetourLx{logger: log.NewNOPFactory().Logger(), now: func() time.Time { return now }}
	end := func(took time.Duration) bool {
		opening := &detourOpeningLx{begun: now}
		now = now.Add(took)
		return detour.reopenUnverified(opening)
	}
	for range 2 {
		require.True(t, end(time.Second))
		require.True(t, end(time.Second))
		require.False(t, end(time.Second))
	}
	require.True(t, end(time.Second))
	require.True(t, end(time.Second))
	detour.networkChanged()
	require.True(t, end(time.Second))
	require.True(t, end(time.Second))
	detour.endSeries()
	require.True(t, end(time.Second))
	now = now.Add(verifySeriesLx)
	require.True(t, end(time.Second))
	require.True(t, end(time.Second))
	require.False(t, end(time.Second))
	require.True(t, end(5*time.Second))  // one more of 5 s ends at the 10th
	require.False(t, end(6*time.Second)) // and one of 6 s at the 17th
	require.False(t, end(8*time.Second))
}

func TestPathQuestionRenew(t *testing.T) {
	t.Parallel()
	question, err := newPathQuestionLx(netip.MustParseAddr("172.16.0.2"))
	require.NoError(t, err)
	first := question.id
	for range 3 {
		question.renew()
		payload, matched := decodeUDP4Lx(question.datagram[1:], question.local, pathQuestionServerLx)
		require.True(t, matched)
		fresh := make([]byte, len(question.datagram)-1)
		copy(fresh[udp4HeaderSizeLx:], payload)
		encodeUDP4Lx(fresh, question.local, pathQuestionServerLx)
		require.Equal(t, fresh[udp4HeaderSizeLx-8:], question.datagram[1+udp4HeaderSizeLx-8:], "the checksum of UDP")
	}
	require.Equal(t, first+3, question.id)
}
