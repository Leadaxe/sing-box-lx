//go:build with_quic

package masque

import (
	"context"
	"io"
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
	mute   time.Duration // after one answer to the check nothing comes for so long, then the limit is off
	moved  func() bool   // with mute: the check has begun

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
	muted    time.Time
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
	if c.lift > 0 && time.Since(peer.first) >= c.lift || !peer.muted.IsZero() && time.Since(peer.muted) >= c.mute {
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
		peer.credit += 3 * n
		peer.verified = peer.verified || peer.answered && !peer.deaf && c.lift == 0 && c.mute == 0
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
	if len(p) > peer.credit || !peer.muted.IsZero() {
		return nil, false
	}
	if c.mute > 0 && peer.credit > 3*250 {
		// The credit for a probe of the client: no large datagram from it here.
		peer.credit = 3 * max(len(p), 100)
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
	if c.mute > 0 && len(p) > 100 && c.moved() { // an answer to the question, not an ACK
		peer.muted = time.Now()
	}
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
		"an ACK and then the question":   {sent: []int{34, 102}, received: []int{408}, answer: answer, want: pathUnverifiedLx},
		"an ACK as large as a question":  {sent: []int{76}, received: []int{228}, answer: answer, want: pathUnknownLx},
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

// One answer under the limit and then nothing: O9 does not take the line for a
// narrow one, the tunnel is opened as it is and works once the server does.
func TestHandshakeDetourVerifyDoubt(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, limited: &limitedConn{mute: 1500 * time.Millisecond}, prepare: func(stand *detourStand) {
		stand.server.limited.moved = func() bool { return stand.journal.count("moved to the direct line") > 0 }
	}})
	require.Eventually(t, stand.endpoint.client.Ready, 10*time.Second, time.Millisecond, "%s", stand.journal.all())
	require.Equal(t, 1, stand.journal.count(unverifiedDoubtLx), "%s", stand.journal.all())
	require.Zero(t, stand.journal.count("large datagram on the direct line"))
	require.Eventually(t, func() bool { return stand.journal.count(widePathLineLx) == 1 }, 5*time.Second, time.Millisecond)
	stand.requireUp(t)
	require.Equal(t, 1, stand.server.connCount())
	require.Zero(t, stand.journal.count(narrowLineLx))
	narrow, _ := stand.endpoint.handshakeDetour.remembered()
	require.False(t, narrow)
}

// scriptedLine answers the questions of the check by a script, without QUIC.
type scriptedLine struct {
	transportHTTP.DatagramStream
	watch     *pathWatchLx
	question  *pathQuestionLx
	roundTrip time.Duration
	// reply tells the size of the datagram with the answer to a question that
	// reaches the server at this time from the start, 0 when it is lost.
	reply   func(number int, reached time.Duration) int
	begun   time.Time
	asked   []time.Duration
	answers chan scriptedAnswer
}

type scriptedAnswer struct {
	datagram []byte
	size     int
}

const scriptedQuestion, scriptedAnswerSize = 102, 121

func (l *scriptedLine) SendDatagram(datagram []byte) error {
	now := time.Since(l.begun)
	l.asked = append(l.asked, now)
	l.watch.noteSent(scriptedQuestion)
	size := l.reply(len(l.asked), now+l.roundTrip/2)
	if size == 0 {
		return nil
	}
	reply := new(dns.Msg)
	reply.Id, reply.Response = l.question.id, true
	reply.Question = []dns.Question{{Name: pathQuestionNameLx, Qtype: dns.TypeA, Qclass: dns.ClassINET}}
	payload, _ := reply.Pack()
	content := make([]byte, 1+udp4HeaderSizeLx+len(payload))
	copy(content[1+udp4HeaderSizeLx:], payload)
	encodeUDP4Lx(content[1:], pathQuestionServerLx, l.question.local)
	time.AfterFunc(l.roundTrip, func() { l.answers <- scriptedAnswer{datagram: content, size: size} })
	return nil
}

func (l *scriptedLine) ReceiveDatagram(ctx context.Context) ([]byte, error) {
	select {
	case answer := <-l.answers:
		l.watch.noteReceived(answer.size)
		return answer.datagram, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// The verdicts by an artificial clock. The check begins a round trip after the
// move, with the answer that has proven it.
func TestVerifyAddress(t *testing.T) {
	t.Parallel()
	const limited = 3 * scriptedQuestion
	liftAt := func(lift time.Duration) func(int, time.Duration) int {
		return func(_ int, reached time.Duration) int {
			if reached < lift {
				return limited
			}
			return scriptedAnswerSize
		}
	}
	ever := func(int, time.Duration) int { return limited }
	type result struct {
		want     pathVerdictLx
		from, to time.Duration // when the verdict comes, from the start of the check
	}
	type script struct {
		roundTrip time.Duration
		deadline  time.Duration
		reply     func(int, time.Duration) int
		result
	}
	scripts := map[string]script{
		"never verified, 60 ms":         {60 * time.Millisecond, 0, ever, result{pathUnverifiedLx, 260 * time.Millisecond, 400 * time.Millisecond}},
		"never verified, 300 ms":        {300 * time.Millisecond, 0, ever, result{pathUnverifiedLx, 1200 * time.Millisecond, 1500 * time.Millisecond}},
		"never verified, 600 ms":        {600 * time.Millisecond, 0, ever, result{pathUnverifiedLx, 2400 * time.Millisecond, 3 * time.Second}},
		"never verified, 900 ms":        {900 * time.Millisecond, 0, ever, result{pathUnverifiedLx, 3600 * time.Millisecond, 4500 * time.Millisecond}},
		"no answer":                     {60 * time.Millisecond, 0, func(int, time.Duration) int { return 0 }, result{pathUnknownLx, time.Second, time.Second}},
		"slower than the check":         {3 * time.Second, 0, ever, result{pathUnknownLx, time.Second, time.Second}},
		"one sign, then losses":         {60 * time.Millisecond, 0, func(n int, _ time.Duration) int { return limited * max(2-n, 0) }, result{pathDoubtfulLx, time.Second, time.Second}},
		"a sign, a loss, then verified": {60 * time.Millisecond, 0, func(n int, _ time.Duration) int { return []int{limited, 0, scriptedAnswerSize}[min(n, 3)-1] }, result{pathVerifiedLx, 200 * time.Millisecond, 500 * time.Millisecond}},
		"every other one is lost":       {60 * time.Millisecond, 0, func(n int, _ time.Duration) int { return limited * (n % 2) }, result{pathUnverifiedLx, 260 * time.Millisecond, time.Second}},
		"the opening is out of time":    {600 * time.Millisecond, 700 * time.Millisecond, ever, result{pathDoubtfulLx, 700 * time.Millisecond, 700 * time.Millisecond}},
		"out of time without an answer": {600 * time.Millisecond, 300 * time.Millisecond, ever, result{pathDoubtfulLx, 300 * time.Millisecond, 300 * time.Millisecond}},
	}
	for _, roundTrip := range []time.Duration{time.Millisecond, 10 * time.Millisecond, 60 * time.Millisecond, 200 * time.Millisecond, 600 * time.Millisecond} {
		for _, lift := range []time.Duration{0, 150 * time.Millisecond, 200 * time.Millisecond} {
			lift = max(lift-roundTrip, roundTrip/4) // by the clock of the check; not before a round trip and a half
			scripts["lifted "+lift.String()+", "+roundTrip.String()] = script{roundTrip, 0, liftAt(lift), result{pathVerifiedLx, roundTrip, 250*time.Millisecond + 2*roundTrip}}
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
				watch := new(pathWatchLx)
				conn.watch.Store(watch)
				line := &scriptedLine{watch: watch, question: question, roundTrip: test.roundTrip, reply: test.reply, begun: time.Now(), answers: make(chan scriptedAnswer, 100)}
				verdict, err := new(handshakeDetourLx).verifyAddress(ctx, conn, line, question)
				took := time.Since(line.begun)
				require.NoError(t, err)
				require.Equal(t, test.want, verdict)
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
