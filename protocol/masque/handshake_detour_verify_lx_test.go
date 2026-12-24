//go:build with_quic

package masque

import (
	"context"
	"io"
	"math/rand/v2"
	"net"
	"net/netip"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/quic-go/quicvarint"
	"github.com/sagernet/sing-box/log"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/miekg/dns"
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
	lift   time.Duration // the limit ends this long after the first datagram instead
	loss   int           // percent of the datagrams of the direct lines, each way

	access sync.Mutex
	peers  map[string]*limitedPeer
}

type limitedPeer struct {
	credit   int
	deaf     bool
	answered bool
	verified bool
	padded   int
	first    time.Time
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
		peer = &limitedPeer{deaf: len(c.peers) < c.deaf, first: time.Now()}
		c.peers[address] = peer
	}
	if c.lift > 0 && time.Since(peer.first) >= c.lift {
		peer.verified = true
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
		if rand.IntN(100) < c.loss {
			return 0, address, nil
		}
		peer.credit += 3 * n
		peer.verified = peer.verified || peer.answered && !peer.deaf && c.lift == 0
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
	if peer == nil {
		return packet, true
	}
	if rand.IntN(100) < c.loss {
		peer.credit = max(peer.credit-1452, 0)
		return nil, false
	}
	if peer.verified {
		return packet, true
	}
	if len(p) > peer.credit {
		return nil, false
	}
	padding := min(peer.credit, 1452) - len(p)
	if padding < 32 && len(p) <= smallDatagramLx {
		return nil, false // WARP has nothing so small under the limit
	}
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
				require.GreaterOrEqual(t, stand.server.limited.paddedTo(first), 2)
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

// The proof by the sizes the server sent on the stand (SPEC 204, section 8). A
// negative size is one of ours.
func TestPathWatch(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		sizes    []int
		verified bool
	}{
		"nothing came":                       {[]int{-102}, false},
		"under the limit":                    {[]int{-102, 306, -47, 141, -41, -41, 123, 123, -187, 561}, false},
		"a probe of ours and its credit":     {[]int{-102, 306, -1376, 1452, 1452, 1224}, false},
		"the limit to the byte":              {[]int{-484, 1452}, false},
		"ours is lost, the limit is not off": {[]int{-102, -102, 306}, false},
		"more than the limit":                {[]int{-102, 306, -47, 141, -53, -45, 1452}, true},
		"an ACK alone":                       {[]int{-102, 306, -1376, -1421, 23}, true},
		"an ACK of many ranges":              {[]int{-102, -1376, 34}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			watch := newPathWatchLx()
			for _, size := range test.sizes {
				if size < 0 {
					watch.noteSent(-size)
				} else {
					watch.noteReceived(size)
				}
			}
			require.Equal(t, test.verified, isClosedLx(watch.verified))
			watch.noteReceived(1) // the proof comes once
			watch.noteReceived(1)
		})
	}
	var none *pathWatchLx // after the opening
	none.noteSent(1)
	none.noteReceived(1)
}

// The limit of a line that works ends by the clock of the server: not one opening
// more.
func TestHandshakeDetourVerifyLift(t *testing.T) {
	t.Parallel()
	for _, delay := range []time.Duration{0, 60 * time.Millisecond} {
		for _, lift := range []time.Duration{150 * time.Millisecond, 200 * time.Millisecond} {
			t.Run(delay.String()+" "+lift.String(), func(t *testing.T) {
				t.Parallel()
				stand := newDetourStand(t, detourOptions{probe: true, limited: &limitedConn{delay: delay, lift: lift}})
				stand.requireUp(t)
				require.Equal(t, 1, stand.server.connCount())
				require.Zero(t, stand.journal.count("the server has not verified"))
				require.Zero(t, stand.journal.count(narrowLineLx))
				port, _ := stand.direct.last()
				require.Positive(t, stand.server.limited.paddedTo(port))
			})
		}
	}
}

// scriptedLine is a server that answers the questions of the check by a script,
// without QUIC.
type scriptedLine struct {
	transportHTTP.DatagramStream
	watch     *pathWatchLx
	question  *pathQuestionLx
	roundTrip time.Duration
	// lost tells of a question by its number from 1: it, its ACK, its answer.
	lost    func(number int) (question bool, ack bool, answer bool)
	lift    time.Duration // when the limit goes, from the start of the check; negative: never
	begun   time.Time
	asked   []time.Duration
	answers chan []byte
}

func (l *scriptedLine) SendDatagram(datagram []byte) error {
	const questionSize, answerSize, ackSize = 102, 121, 23
	now := time.Since(l.begun)
	l.asked = append(l.asked, now)
	l.watch.noteSent(questionSize)
	var noQuestion, noACK, noAnswer bool
	if l.lost != nil {
		noQuestion, noACK, noAnswer = l.lost(len(l.asked))
	}
	if noQuestion {
		return nil
	}
	reply := new(dns.Msg)
	reply.Id, reply.Response = l.question.id, true
	reply.Question = []dns.Question{{Name: pathQuestionNameLx, Qtype: dns.TypeA, Qclass: dns.ClassINET}}
	payload, _ := reply.Pack()
	content := make([]byte, 1+udp4HeaderSizeLx+len(payload))
	copy(content[1+udp4HeaderSizeLx:], payload)
	encodeUDP4Lx(content[1:], pathQuestionServerLx, l.question.local)
	isLimited := l.lift < 0 || now+l.roundTrip/2 < l.lift
	time.AfterFunc(l.roundTrip, func() {
		size := answerSize
		if isLimited {
			size = 3 * questionSize
		} else if !noACK {
			l.watch.noteReceived(ackSize)
		}
		if !noAnswer {
			l.watch.noteReceived(size)
			l.answers <- content
		}
	})
	return nil
}

func (l *scriptedLine) ReceiveDatagram(ctx context.Context) ([]byte, error) {
	select {
	case answer := <-l.answers:
		return answer, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// The check by an artificial clock. It begins a round trip after the move, with
// the answer that has proven it.
func TestVerifyAddress(t *testing.T) {
	t.Parallel()
	const ms = time.Millisecond
	type script struct {
		roundTrip, deadline, lift time.Duration
		lost                      func(int) (bool, bool, bool)
		verified, expired         bool
		from, to                  time.Duration // when it ends, from its start
	}
	all := func(int) (bool, bool, bool) { return true, true, true }
	scripts := map[string]script{
		"never, 60 ms":                 {roundTrip: 60 * ms, lift: -1, from: 1000 * ms, to: 1000 * ms},
		"never, 300 ms":                {roundTrip: 300 * ms, lift: -1, from: 1500 * ms, to: 1500 * ms},
		"never, 900 ms":                {roundTrip: 900 * ms, lift: -1, from: 4500 * ms, to: 4500 * ms},
		"never, 1500 ms":               {roundTrip: 1500 * ms, lift: -1, from: 5000 * ms, to: 5000 * ms},
		"silence":                      {roundTrip: 60 * ms, lost: all, from: 1000 * ms, to: 1000 * ms},
		"silence of a slow line":       {roundTrip: 1000 * ms, lost: all, from: 3000 * ms, to: 3000 * ms},
		"slow, not limited":            {roundTrip: 1500 * ms, verified: true, from: 1500 * ms, to: 1500 * ms},
		"slow, the limit goes":         {roundTrip: 1500 * ms, lift: 750 * ms, verified: true, from: 1500 * ms, to: 1500 * ms},
		"only ACKs come":               {roundTrip: 60 * ms, lost: func(int) (bool, bool, bool) { return false, false, true }, verified: true, from: 60 * ms, to: 60 * ms},
		"three lost":                   {roundTrip: 60 * ms, lost: func(n int) (bool, bool, bool) { return n <= 3, false, false }, verified: true, from: 500 * ms, to: 999 * ms},
		"the opening is out of time":   {roundTrip: 600 * ms, deadline: 700 * ms, lift: -1, expired: true, from: 700 * ms, to: 700 * ms},
		"out of time without a answer": {roundTrip: 600 * ms, deadline: 300 * ms, lift: -1, expired: true, from: 300 * ms, to: 300 * ms},
	}
	for _, roundTrip := range []time.Duration{ms, 10 * ms, 60 * ms, 200 * ms, 600 * ms} {
		for _, lift := range []time.Duration{0, 150 * ms, 200 * ms} {
			lift = max(lift-roundTrip, roundTrip/4) // by the clock of the check; not before a round trip and a half
			scripts["lifted "+lift.String()+", "+roundTrip.String()] = script{roundTrip: roundTrip, lift: lift, verified: true, from: roundTrip, to: lift + verifyPaceLx + 2*roundTrip}
		}
	}
	for name, test := range scripts {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()
				if test.deadline > 0 {
					var cancel context.CancelFunc
					ctx, cancel = context.WithTimeout(ctx, test.deadline)
					defer cancel()
				}
				question, err := newPathQuestionLx(netip.MustParseAddr("172.16.0.2"))
				require.NoError(t, err)
				conn := &movableConnLx{closed: make(chan struct{})}
				watch := newPathWatchLx()
				watch.noteSent(1376) // a probe of the client, so that the small one alone proves
				conn.watch.Store(watch)
				line := &scriptedLine{watch: watch, question: question, roundTrip: test.roundTrip, lost: test.lost, lift: test.lift, begun: time.Now(), answers: make(chan []byte, 100)}
				verified, expired, err := new(handshakeDetourLx).verifyAddress(ctx, conn, line, question, test.roundTrip)
				took := time.Since(line.begun)
				require.NoError(t, err)
				require.Equal(t, test.verified, verified)
				require.Equal(t, test.expired, expired)
				require.GreaterOrEqual(t, took, test.from)
				require.LessOrEqual(t, took, test.to)
				for i := 1; i < len(line.asked); i++ {
					require.GreaterOrEqual(t, line.asked[i]-line.asked[i-1], verifyPaceLx)
				}
				time.Sleep(10 * time.Second) // the timers of the script
			})
		})
	}
}

// The series: at most two openings more, all of it inside 15 s, the last one with
// what is left of them. A network change and an end of another kind begin it anew.
func TestReopenUnverified(t *testing.T) {
	t.Parallel()
	now := time.Now()
	detour := &handshakeDetourLx{logger: log.NewNOPFactory().Logger(), now: func() time.Time { return now }}
	require.Zero(t, detour.seriesRest())
	end := func(took time.Duration) bool {
		opening := &detourOpeningLx{begun: now}
		_, opening.network = detour.remembered()
		now = now.Add(took)
		return detour.reopenUnverified(opening)
	}
	for range 2 {
		require.True(t, end(time.Second))
		require.Equal(t, 14*time.Second, detour.seriesRest())
		require.True(t, end(time.Second))
		require.Equal(t, 13*time.Second, detour.seriesRest())
		require.False(t, end(time.Second))
		detour.endSeries()
		require.Zero(t, detour.seriesRest())
	}
	require.True(t, end(time.Second))
	stale := &detourOpeningLx{begun: now}
	detour.networkChanged()
	require.Zero(t, detour.seriesRest())
	require.True(t, detour.reopenUnverified(stale))
	require.Zero(t, detour.unverified, "the opening of the network before")
	require.True(t, end(5*time.Second))  // one more of 5 s ends at the 10th
	require.False(t, end(6*time.Second)) // and one of 6 s at the 17th
	detour.endSeries()
	require.False(t, end(8*time.Second))
	require.True(t, end(time.Second))
	now = now.Add(verifySeriesLx)
	require.Zero(t, detour.seriesRest())
	require.Zero(t, detour.unverified)
}

// An opening that goes on a series has what is left of the 15 s for a deadline;
// a failure ends the series.
func TestReopenDeadline(t *testing.T) {
	t.Parallel()
	now := time.Now()
	detour := &handshakeDetourLx{logger: log.NewNOPFactory().Logger(), now: func() time.Time { return now }}
	left := func() time.Duration {
		var rest time.Duration
		_, err := detour.open(t.Context(), func(ctx context.Context) (io.ReadWriteCloser, error) {
			if deadline, limited := ctx.Deadline(); limited {
				rest = time.Until(deadline)
			}
			return nil, io.EOF
		})
		require.ErrorIs(t, err, io.EOF)
		return rest
	}
	require.Zero(t, left())
	detour.unverified, detour.unverifiedSince = 1, now.Add(-10*time.Second)
	require.InDelta(t, 5, left().Seconds(), 0.5)
	require.Zero(t, left())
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
