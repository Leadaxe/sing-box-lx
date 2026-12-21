package masque

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/buf"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 197 — the rules and the scenarios of ALGORITHM.md on a tunnel
// replaced by a stub that answers or drops pings by size. The time is that of
// synctest: a wait of a second takes none.

const (
	probeWarnLx     = "WARN path is too tight for HTTP/3, reopening over HTTP/2"
	probePassedLx   = "DEBUG path probe passed, staying on HTTP/3"
	probeNoFirstLx  = "DEBUG path probe has no verdict, repeating after the next inbound packet"
	probeRepeat1Lx  = "DEBUG path probe: repeat 1"
	probeNoSecondLx = "DEBUG path probe has no verdict, repeating 15s after the previous repeat"
	probeRepeat2Lx  = "DEBUG path probe: repeat 2"
	probeNoThirdLx  = "DEBUG path probe has no verdict, no more repeats"
	probeNoFamilyLx = "DEBUG path probe has no target of an address family of the tunnel"
	probeMTULx      = 1412
	probeTarget1Lx  = "10.0.0.1"
	probeTarget2Lx  = "172.16.0.1"
	probeTarget6Lx  = "2606:4700:4700::1111"
)

type probeJournal struct {
	logger.ContextLogger
	access sync.Mutex
	lines  []string
}

func (j *probeJournal) write(level string, args []any) {
	j.access.Lock()
	defer j.access.Unlock()
	j.lines = append(j.lines, level+" "+F.ToString(args...))
}

func (j *probeJournal) Debug(args ...any) { j.write("DEBUG", args) }
func (j *probeJournal) Warn(args ...any)  { j.write("WARN", args) }

func (j *probeJournal) take() []string {
	j.access.Lock()
	defer j.access.Unlock()
	lines := j.lines
	j.lines = nil
	return lines
}

// probePing is one ping the stub was given.
type probePing struct {
	at      time.Duration // since the start of the test
	target  string
	size    int
	attempt int // from 1, of this target and this size within the session
}

func (p probePing) isFull() bool { return p.size > 100 }

type probeReaction struct {
	dropped bool
	after   time.Duration
	refused error // by the core itself
	tooBig  bool  // the path answers with an ICMP error
}

// probeStub is the tunnel: its HTTP version follows the calls of the probe the
// way the client's does.
type probeStub struct {
	t        *testing.T
	probe    *pathProbeLx
	journal  *probeJournal
	start    time.Time
	inet4    netip.Addr
	inet6    netip.Addr
	react    func(ping probePing) probeReaction
	access   sync.Mutex
	session  *probeStubSession
	avoid    bool
	reopened int
	pings    []probePing
	passed   int // packets the probe left to the device
}

type probeStubSession struct {
	stub   *probeStub
	ctx    context.Context
	cancel context.CancelFunc
	sent   map[string]int
}

func newProbeStub(t *testing.T, targets []string, react func(ping probePing) probeReaction) *probeStub {
	stub := &probeStub{
		t:       t,
		journal: &probeJournal{ContextLogger: logger.NOP()},
		start:   time.Now(),
		inet4:   netip.MustParseAddr("172.16.0.2"),
		inet6:   netip.MustParseAddr("2606:4700:110::2"),
		react:   react,
	}
	var addresses []netip.Addr
	for _, target := range targets {
		addresses = append(addresses, netip.MustParseAddr(target))
	}
	stub.probe = newPathProbeLx(stub.journal, stub, addresses, probeMTULx)
	t.Cleanup(func() { stub.probe.close() })
	return stub
}

// open is the client opening its next session.
func (s *probeStub) open() string {
	s.access.Lock()
	if s.session != nil {
		s.session.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.session = &probeStubSession{stub: s, ctx: ctx, cancel: cancel, sent: make(map[string]int)}
	vhttp := "h3"
	if s.avoid {
		vhttp = "h2"
	}
	s.access.Unlock()
	s.probe.opened(vhttp)
	return vhttp
}

func (s *probeStub) down() {
	s.access.Lock()
	defer s.access.Unlock()
	s.session.cancel()
}

func (s *probeStub) ProbeSessionLx(ctx context.Context) (masque.ProbeSessionLx, error) {
	s.access.Lock()
	defer s.access.Unlock()
	return s.session, ctx.Err()
}

func (s *probeStub) ReopenHTTP2Lx(session masque.ProbeSessionLx) bool {
	s.access.Lock()
	defer s.access.Unlock()
	if session != masque.ProbeSessionLx(s.session) || s.session.ctx.Err() != nil {
		return false
	}
	s.session.cancel()
	s.avoid = true
	s.reopened++
	return true
}

func (s *probeStub) AllowHTTP3Lx() {
	s.access.Lock()
	defer s.access.Unlock()
	s.avoid = false
}

// deliver is a packet from the tunnel.
func (s *probeStub) deliver(packet []byte) {
	passed := s.probe.filterInbound([]*buf.Buffer{buf.As(packet)})
	s.access.Lock()
	defer s.access.Unlock()
	s.passed += len(passed)
}

func (s *probeStub) takePings() []probePing {
	s.access.Lock()
	defer s.access.Unlock()
	pings := s.pings
	s.pings = nil
	return pings
}

func (s *probeStubSession) Context() context.Context { return s.ctx }

func (s *probeStubSession) Addresses() (netip.Addr, netip.Addr) { return s.stub.inet4, s.stub.inet6 }

func (s *probeStubSession) WritePacket(packet []byte) error {
	source, destination := packetAddrs(packet)
	if destination.Is4() && source != s.stub.inet4 || destination.Is6() && source != s.stub.inet6 {
		s.stub.t.Errorf("ping of %s from %s", destination, source)
	}
	s.stub.access.Lock()
	key := fmt.Sprint(destination, len(packet))
	s.sent[key]++
	ping := probePing{at: time.Since(s.stub.start), target: destination.String(), size: len(packet), attempt: s.sent[key]}
	s.stub.pings = append(s.stub.pings, ping)
	s.stub.access.Unlock()
	reaction := s.stub.react(ping)
	switch {
	case reaction.refused != nil:
		return reaction.refused
	case reaction.dropped:
	case reaction.tooBig:
		time.AfterFunc(reaction.after, func() { s.stub.deliver(tooBigFor(packet)) })
	default:
		time.AfterFunc(reaction.after, func() { s.stub.deliver(echoReplyFor(packet)) })
	}
	return nil
}

func packetAddrs(packet []byte) (netip.Addr, netip.Addr) {
	if header.IPVersion(packet) == header.IPv4Version {
		return header.IPv4(packet).SourceAddr(), header.IPv4(packet).DestinationAddr()
	}
	return header.IPv6(packet).SourceAddr(), header.IPv6(packet).DestinationAddr()
}

// echoReplyFor answers an echo request the way a host does.
func echoReplyFor(packet []byte) []byte {
	reply := slices.Clone(packet)
	source, destination := packetAddrs(packet)
	if destination.Is4() {
		ipHdr := header.IPv4(reply)
		ipHdr.SetSourceAddr(destination)
		ipHdr.SetDestinationAddr(source)
		header.ICMPv4(ipHdr.Payload()).SetType(header.ICMPv4EchoReply)
		return reply
	}
	ipHdr := header.IPv6(reply)
	ipHdr.SetSourceAddr(destination)
	ipHdr.SetDestinationAddr(source)
	header.ICMPv6(ipHdr.Payload()).SetType(header.ICMPv6EchoReply)
	return reply
}

// tooBigFor is "packet too big" of a router on the path.
func tooBigFor(packet []byte) []byte {
	source, destination := packetAddrs(packet)
	quote := packet[:min(len(packet), 548)]
	if destination.Is4() {
		reply := buildPingLx(destination, source, header.IPv4MinimumSize+header.ICMPv4MinimumSize+len(quote), 0, 1200)
		message := header.ICMPv4(header.IPv4(reply).Payload())
		message.SetType(header.ICMPv4DstUnreachable)
		message.SetCode(header.ICMPv4FragmentationNeeded)
		copy(message[header.ICMPv4MinimumSize:], quote)
		return reply
	}
	reply := buildPingLx(destination, source, header.IPv6MinimumSize+header.ICMPv6MinimumSize+4+len(quote), 0, 1200)
	message := header.ICMPv6(header.IPv6(reply).Payload())
	message.SetType(header.ICMPv6PacketTooBig)
	copy(message[8:], quote)
	return reply
}

func otherPacket() []byte {
	packet := buildPingLx(netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("172.16.0.2"), 64, 1, 1)
	header.IPv4(packet)[9] = uint8(header.UDPProtocolNumber)
	return packet
}

func answerAll(probePing) probeReaction { return probeReaction{after: 20 * time.Millisecond} }

func dropAll(probePing) probeReaction { return probeReaction{dropped: true} }

func dropFull(ping probePing) probeReaction {
	return probeReaction{after: 20 * time.Millisecond, dropped: ping.isFull()}
}

// after lets the time pass and everything it wakes finish.
func after(duration time.Duration) {
	time.Sleep(duration)
	synctest.Wait()
}

// sent is "target size×attempts" of every ping, in the order of the first one.
func sent(pings []probePing) []string {
	var keys []string
	counts := make(map[string]int)
	for _, ping := range pings {
		key := fmt.Sprint(ping.target, " ", ping.size)
		if counts[key] == 0 {
			keys = append(keys, key)
		}
		counts[key]++
	}
	for i, key := range keys {
		keys[i] = fmt.Sprint(key, "×", counts[key])
	}
	return keys
}

// Scenario 1, §2: an ordinary path. The sizes: 64 and the MTU over IPv4, 84
// and the MTU over IPv6. The answers never reach the device.
func TestPathProbeScenario1Fine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := newProbeStub(t, []string{probeTarget1Lx, probeTarget6Lx}, answerAll)
		require.Equal(t, "h3", stub.open())
		after(time.Minute)
		require.Equal(t, []string{"10.0.0.1 64×1", "10.0.0.1 1412×1", "2606:4700:4700::1111 84×1", "2606:4700:4700::1111 1412×1"}, sent(stub.takePings()))
		require.Equal(t, []string{probePassedLx}, stub.journal.take())
		// A1: no probe for the next session of the same network.
		require.Equal(t, "h3", stub.open())
		after(time.Minute)
		require.Empty(t, stub.takePings())
		require.Empty(t, stub.journal.take())
		// R1: another network, another probe.
		stub.probe.reset()
		require.Equal(t, "h3", stub.open())
		after(time.Minute)
		require.Len(t, stub.takePings(), 4)
		require.Equal(t, []string{probePassedLx}, stub.journal.take())
		require.Zero(t, stub.reopened)
	})
}

// Scenarios 2, 8 and 7: tight, the reconnect of the same network goes over
// HTTP/2 without a probe, a network change brings HTTP/3 and a new probe.
func TestPathProbeScenarios278Tight(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := newProbeStub(t, []string{probeTarget1Lx, probeTarget2Lx}, dropFull)
		stub.open()
		after(2 * time.Second)
		require.Empty(t, stub.journal.take(), "the full-size ping has its third attempt left")
		after(2 * time.Second)
		require.Equal(t, []string{"10.0.0.1 64×1", "10.0.0.1 1412×3", "172.16.0.1 64×1", "172.16.0.1 1412×3"}, sent(stub.takePings()))
		require.Equal(t, []string{probeWarnLx}, stub.journal.take())
		require.Equal(t, 1, stub.reopened)
		for range 2 {
			require.Equal(t, "h2", stub.open(), "scenario 8")
			after(time.Minute)
			require.Empty(t, stub.takePings())
		}
		require.Empty(t, stub.journal.take())
		stub.probe.reset()
		require.Equal(t, "h3", stub.open(), "scenario 7")
		after(time.Minute)
		require.Len(t, stub.takePings(), 8)
		require.Equal(t, []string{probeWarnLx}, stub.journal.take(), "one line per move")
		require.Equal(t, 2, stub.reopened)
	})
}

// Scenario 3 and P3: the first target is silent, the second is the judge, once
// the first has used up its attempts.
func TestPathProbeScenario3SecondTargetJudges(t *testing.T) {
	for _, isTight := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			stub := newProbeStub(t, []string{probeTarget1Lx, probeTarget2Lx}, func(ping probePing) probeReaction {
				return probeReaction{dropped: ping.target == probeTarget1Lx || isTight && ping.isFull()}
			})
			stub.open()
			after(2900 * time.Millisecond)
			require.Empty(t, stub.journal.take())
			after(200 * time.Millisecond)
			want := probePassedLx
			if isTight {
				want = probeWarnLx
			}
			require.Equal(t, []string{want}, stub.journal.take())
		})
	}
}

// Scenario 4: list order, not speed. The first target answers the small ping on
// attempt 3 and loses the full-size one; the second answered both at once.
func TestPathProbeScenario4ListOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := newProbeStub(t, []string{probeTarget1Lx, probeTarget2Lx}, func(ping probePing) probeReaction {
			return probeReaction{dropped: ping.target == probeTarget1Lx && (ping.isFull() || ping.attempt < 3)}
		})
		stub.open()
		after(time.Minute)
		require.Equal(t, []string{"10.0.0.1 64×3", "10.0.0.1 1412×3", "172.16.0.1 64×1", "172.16.0.1 1412×1"}, sent(stub.takePings()))
		require.Equal(t, []string{probeWarnLx}, stub.journal.take())
	})
}

// P3: later targets are not waited for once the judge has both results.
func TestPathProbeJudgeDoesNotWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := newProbeStub(t, []string{probeTarget1Lx, probeTarget2Lx}, func(ping probePing) probeReaction {
			return probeReaction{after: 20 * time.Millisecond, dropped: ping.target == probeTarget2Lx}
		})
		stub.open()
		after(30 * time.Millisecond)
		require.Equal(t, []string{probePassedLx}, stub.journal.take())
		after(time.Minute)
		require.Len(t, stub.takePings(), 4)
	})
}

// Scenarios 5 and 6, A3–A5, I2, I3: nothing answers. Repeat 1 waits for a
// packet from the tunnel, however long, repeat 2 starts 15 s after repeat 1
// did, then the probe is silent until a network change.
func TestPathProbeScenarios56NoVerdict(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := newProbeStub(t, []string{"1.1.1.1", "8.8.8.8"}, dropAll)
		stub.open()
		after(time.Minute)
		pings := stub.takePings()
		require.Len(t, pings, 12)
		for _, ping := range pings {
			require.Equal(t, time.Duration(ping.attempt-1)*time.Second, ping.at, "a second per attempt")
		}
		require.Equal(t, []string{probeNoFirstLx}, stub.journal.take())

		stub.deliver(otherPacket())
		after(5 * time.Second)
		pings = stub.takePings()
		require.Len(t, pings, 12)
		require.Equal(t, time.Minute, pings[0].at)
		require.Equal(t, []string{probeRepeat1Lx, probeNoSecondLx}, stub.journal.take())
		after(9 * time.Second)
		require.Empty(t, stub.takePings())
		after(6 * time.Second)
		pings = stub.takePings()
		require.Len(t, pings, 12)
		require.Equal(t, time.Minute+15*time.Second, pings[0].at)
		require.Equal(t, []string{probeRepeat2Lx, probeNoThirdLx}, stub.journal.take())

		for range 3 {
			stub.deliver(otherPacket())
			after(time.Minute)
			require.Equal(t, "h3", stub.open())
		}
		after(time.Minute)
		require.Empty(t, stub.takePings())
		require.Empty(t, stub.journal.take())
		require.Equal(t, 4, stub.passed, "packets that are no answers reach the device")
		require.Zero(t, stub.reopened)
		stub.probe.reset()
		stub.open()
		after(time.Minute)
		require.Len(t, stub.takePings(), 12)
	})
}

// A repeat that has a verdict ends the repeats.
func TestPathProbeRepeatVerdict(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := newProbeStub(t, []string{probeTarget1Lx}, func(ping probePing) probeReaction {
			return probeReaction{dropped: ping.at < time.Minute || ping.isFull()}
		})
		stub.open()
		after(time.Minute)
		stub.deliver(otherPacket())
		after(time.Minute)
		require.Equal(t, []string{probeNoFirstLx, probeRepeat1Lx, probeWarnLx}, stub.journal.take())
	})
}

// Scenario 9, W4: no target of the family of the tunnel.
func TestPathProbeScenario9NoFamily(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := newProbeStub(t, []string{probeTarget6Lx}, answerAll)
		stub.inet6 = netip.Addr{}
		stub.open()
		after(time.Minute)
		stub.deliver(otherPacket())
		stub.open()
		after(time.Minute)
		require.Empty(t, stub.takePings())
		require.Equal(t, []string{probeNoFamilyLx}, stub.journal.take())
	})
	synctest.Test(t, func(t *testing.T) {
		stub := newProbeStub(t, []string{probeTarget6Lx, probeTarget1Lx}, answerAll)
		stub.inet6 = netip.Addr{}
		stub.open()
		after(time.Minute)
		require.Equal(t, []string{"10.0.0.1 64×1", "10.0.0.1 1412×1"}, sent(stub.takePings()))
		require.Equal(t, []string{probePassedLx}, stub.journal.take())
	})
}

// P2: "packet too big" for the full-size ping, from the core or from the path,
// ends its attempts as one that did not come back.
func TestPathProbePacketTooBig(t *testing.T) {
	for name, reaction := range map[string]probeReaction{
		"core": {refused: masque.ErrPacketTooBigLx},
		"path": {tooBig: true, after: 10 * time.Millisecond},
	} {
		for _, target := range []string{probeTarget1Lx, probeTarget6Lx} {
			t.Run(name+" "+target, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					stub := newProbeStub(t, []string{target}, func(ping probePing) probeReaction {
						if ping.isFull() {
							return reaction
						}
						return answerAll(ping)
					})
					stub.open()
					after(100 * time.Millisecond)
					require.Len(t, stub.takePings(), 2)
					require.Equal(t, []string{probeWarnLx}, stub.journal.take())
					require.Zero(t, stub.passed)
				})
			})
		}
	}
}

// P6, A6: a tunnel that goes down takes its probe with it, the next one over
// HTTP/3 starts it anew under the same number.
func TestPathProbeTunnelDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := newProbeStub(t, []string{probeTarget1Lx}, dropFull)
		stub.open()
		after(1500 * time.Millisecond)
		stub.down()
		after(time.Minute)
		require.Len(t, stub.takePings(), 3, "the small one and two attempts of the full-size one")
		require.Empty(t, stub.journal.take())
		require.Zero(t, stub.reopened)

		stub.react = dropAll
		stub.open()
		after(time.Minute)
		require.Equal(t, []string{probeNoFirstLx}, stub.journal.take())
		// Down while it waits for a packet: the next session is repeat 1 at once.
		stub.down()
		after(time.Second)
		stub.open()
		after(5 * time.Second)
		require.Equal(t, []string{probeRepeat1Lx, probeNoSecondLx}, stub.journal.take())
		// Down in the 15 seconds: the same with repeat 2, and it is the last.
		stub.down()
		after(time.Second)
		stub.open()
		after(5 * time.Second)
		require.Equal(t, []string{probeRepeat2Lx, probeNoThirdLx}, stub.journal.take())
		stub.open()
		after(time.Minute)
		require.Empty(t, stub.journal.take())
	})
}

// R1: a network change in the middle of a probe drops it, its late answers
// bring no verdict.
func TestPathProbeResetDuringProbe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := newProbeStub(t, []string{probeTarget1Lx}, func(probePing) probeReaction {
			return probeReaction{after: 500 * time.Millisecond}
		})
		stub.open()
		after(100 * time.Millisecond)
		stub.probe.reset()
		after(time.Minute)
		require.Empty(t, stub.journal.take())
		require.Len(t, stub.takePings(), 2)
	})
}

// M4: an answer has the identifier and the sequence number of the ping; the
// ping of somebody else through the same tunnel is left to the device.
func TestPathProbeForeignPing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := newProbeStub(t, []string{probeTarget1Lx}, dropAll)
		stub.open()
		after(100 * time.Millisecond)
		identifier := stub.probe.task.Load().run.Load().identifier
		source, target := stub.inet4, netip.MustParseAddr(probeTarget1Lx)
		stub.deliver(echoReplyFor(buildPingLx(source, target, 64, identifier+1, 0)))
		stub.deliver(echoReplyFor(buildPingLx(source, target, 64, identifier, 6)))
		stub.deliver(buildPingLx(target, source, 64, identifier, 0))
		stub.deliver(tooBigFor(echoReplyFor(buildPingLx(source, target, 64, identifier, 0))))
		stub.deliver(otherPacket())
		after(3 * time.Second)
		require.Equal(t, 5, stub.passed)
		require.Equal(t, []string{probeNoFirstLx}, stub.journal.take())
	})
}

// The close ends the probe wherever it is: in a run, in either wait. synctest
// fails on a goroutine left behind.
func TestPathProbeClose(t *testing.T) {
	for _, wait := range []time.Duration{0, 1500 * time.Millisecond, 10 * time.Second, 70 * time.Second} {
		t.Run(wait.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				stub := newProbeStub(t, []string{probeTarget1Lx}, dropAll)
				stub.open()
				if wait > time.Minute {
					after(time.Minute)
					stub.deliver(otherPacket())
					after(wait - time.Minute)
				} else {
					time.Sleep(wait)
				}
				closedAt := time.Now()
				require.NoError(t, stub.probe.close())
				require.Zero(t, time.Since(closedAt), "the close waits for no timer")
				require.Nil(t, stub.probe.task.Load())
				stub.takePings()
				stub.probe.opened("h3")
				after(time.Minute)
				require.Empty(t, stub.takePings(), "no probe after the close")
			})
		})
	}
}

// A malformed or a cut packet is no answer and no panic.
func TestPathProbeParseShort(t *testing.T) {
	t.Parallel()
	inet4, inet6 := netip.MustParseAddr("172.16.0.2"), netip.MustParseAddr("2606:4700:110::2")
	for _, ping := range [][]byte{
		buildPingLx(inet4, netip.MustParseAddr(probeTarget1Lx), 64, 7, 9),
		buildPingLx(inet6, netip.MustParseAddr(probeTarget6Lx), 84, 7, 9),
	} {
		for _, packet := range [][]byte{echoReplyFor(ping), tooBigFor(ping)} {
			identifier, sequence, _, isAnswer := parsePingAnswerLx(packet)
			require.True(t, isAnswer)
			require.Equal(t, [2]uint16{7, 9}, [2]uint16{identifier, sequence})
			for length := range packet {
				parsePingAnswerLx(packet[:length])
			}
		}
	}
}
