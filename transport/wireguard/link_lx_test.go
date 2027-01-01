//go:build with_awg

package wireguard

// The parts of the link that are not AmneziaWG, over real UDP on the loopback.

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	wg "github.com/sagernet/sing-wireguard"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/wireguard-go/conn"

	"github.com/stretchr/testify/require"
)

// loopbackDetour is a detour in all but the name: sockets of its own, dialed by
// somebody else.
type loopbackDetour struct {
	N.Dialer
	dials atomic.Int32
}

func (d *loopbackDetour) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	d.dials.Add(1)
	return net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(loopback4, 0)))
}

// A small padding and ranged headers put the magic where WARP's reserved bytes
// are: over a detour too it must arrive as it was sent (SPEC 026).
func TestLinkOverDetour(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"plain", "ranged headers without padding", "awg 3.1, a live export"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			own, other := newKeyPair(t), newKeyPair(t)
			reference := newReferencePeer(t, other, own.public, awgProfiles[name])
			detour := new(loopbackDetour)
			node := newLinkNode(t, own, other.public, nodeOptions{awg: awgProfiles[name], server: M.SocksaddrFrom(loopback4, reference.port), detour: detour})
			for size := range 20 {
				packet := ip6Packet(testLocalIP, testRemoteIP, 50*size)
				node.write(t, packet)
				requirePacket(t, reference.received, packet, 10*time.Second)
			}
			require.EqualValues(t, 1, detour.dials.Load())
		})
	}
}

// The reserved bytes of WARP go on WireGuard messages only: the decoys and the
// junk ahead of the handshake leave as they are (SPEC 026 §3.4).
func TestReservedOnMessagesOnly(t *testing.T) {
	t.Parallel()
	for name, detour := range map[string]N.Dialer{"socket": nil, "detour": new(loopbackDetour)} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			own, other := newKeyPair(t), newKeyPair(t)
			relay := newUDPRelay(t, freeUDPPort(t))
			node := newLinkNode(t, own, other.public, nodeOptions{
				awg:      option.AmneziaWGOptions{I1: "<b 0xc0000000010811>", Jc: 2, Jmin: 1, Jmax: 1},
				server:   relay.address(),
				reserved: [3]byte{0xa1, 0xb2, 0xc3},
				detour:   detour,
			})
			node.write(t, ip6Packet(testLocalIP, testRemoteIP, 1))
			require.Eventually(t, func() bool { up, _ := relay.sent(); return len(up) >= 4 }, 5*time.Second, 5*time.Millisecond)
			up, _ := relay.sent()
			require.Equal(t, []byte{0xc0, 0, 0, 0, 1, 8, 0x11}, up[0])
			require.Len(t, up[1], 1)
			require.Len(t, up[2], 1)
			require.Len(t, up[3], initiationSize)
			require.Equal(t, []byte{1, 0xa1, 0xb2, 0xc3}, up[3][:4])
		})
	}
}

// blockingDetour never returns before its context ends.
type blockingDetour struct{ N.Dialer }

func (blockingDetour) ListenPacket(ctx context.Context, _ M.Socksaddr) (net.PacketConn, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// SPEC 071 — a dial into a half-alive node ends by itself.
func TestDetourDialTimeout(t *testing.T) {
	previous := detourDialTimeout
	detourDialTimeout = 100 * time.Millisecond
	defer func() { detourDialTimeout = previous }()
	dialer := &detourDialer{Dialer: blockingDetour{}, ctx: t.Context()}
	started := time.Now()
	_, err := dialer.ListenPacket(t.Context(), M.ParseSocksaddr("192.0.2.1:1"))
	require.True(t, errors.Is(err, context.DeadlineExceeded), "%v", err)
	require.Less(t, time.Since(started), 5*time.Second)
}

// SPEC 041 — the server is silent to the first ports of the node: every repetition
// leaves from another one, and the handshake is made on the first that is heard.
func TestRetryFromFreshPort(t *testing.T) {
	t.Parallel()
	for _, silent := range []int{1, 2} {
		for name, awg := range map[string]option.AmneziaWGOptions{
			"wireguard": {RekeyTimeout: "1"},
			"amneziawg": {RekeyTimeout: "1", S1: 3},
		} {
			t.Run(fmt.Sprint(name, ", silent ports: ", silent), func(t *testing.T) {
				t.Parallel()
				own, other := newKeyPair(t), newKeyPair(t)
				reference := newReferencePeer(t, other, own.public, option.AmneziaWGOptions{S1: awg.S1})
				relay := newUDPRelay(t, reference.port)
				relay.set(func() { relay.deafTo = silent })
				node := newLinkNode(t, own, other.public, nodeOptions{awg: awg, server: relay.address()})
				packet := ip6Packet(testLocalIP, testRemoteIP, 1)
				node.write(t, packet)
				requirePacket(t, reference.received, packet, 10*time.Second)
				ports := relay.initiationPorts(int(awg.S1))
				require.Len(t, ports, silent+1, "the handshake was not made with the first port that is heard")
				requireAllDifferent(t, ports)
			})
		}
	}
}

// A server under load answers with a cookie, which is good for the port the
// initiation came from: the repetition leaves from there, with the cookie.
func TestRetryWithCookie(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		awg      option.AmneziaWGOptions
		wireType uint32
	}{
		"wireguard": {option.AmneziaWGOptions{}, kindCookie},
		"amneziawg": {option.AmneziaWGOptions{S1: 3, S3: 5, H1: "1000001", H2: "1000002", H3: "1000003", H4: "1000004"}, 1000003},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			own, other := newKeyPair(t), newKeyPair(t)
			reference := newReferencePeer(t, other, own.public, test.awg)
			relay := newUDPRelay(t, reference.port)
			relay.set(func() {
				relay.load = newServerUnderLoad(other.public, int(test.awg.S1), int(test.awg.S3), test.wireType)
			})
			awg := test.awg
			awg.RekeyTimeout = "1"
			node := newLinkNode(t, own, other.public, nodeOptions{awg: awg, server: relay.address()})
			packet := ip6Packet(testLocalIP, testRemoteIP, 1)
			node.write(t, packet)
			requirePacket(t, reference.received, packet, 10*time.Second)
			ports := relay.initiationPorts(int(awg.S1))
			require.Len(t, ports, 2, "the cookie was not used")
			require.Equal(t, ports[0], ports[1])
			relay.access.Lock()
			defer relay.access.Unlock()
			require.Equal(t, 1, relay.load.replies)
		})
	}
}

// A cookie holds the port for one repetition, and only the one for the last
// initiation does.
func TestCookieHoldsPortOnce(t *testing.T) {
	t.Parallel()
	server := M.ParseSocksaddr("127.0.0.1:9")
	node := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{server: server})
	initiation := func(index uint32) *buf.Buffer {
		packet := make([]byte, initiationSize)
		packet[0] = kindInitiation
		binary.LittleEndian.PutUint32(packet[4:], index)
		return buf.As(packet)
	}
	cookie := func(index uint32) {
		packet := make([]byte, cookieReplySize)
		packet[0] = kindCookie
		binary.LittleEndian.PutUint32(packet[4:], index)
		(*linkDevice)(node.link).Receive([]wg.Datagram{{Source: &replySource{address: server.AddrPort()}, Buffer: buf.As(packet)}})
	}
	p := node.link.peers[0]
	p.sendInitiation(initiation(7))
	cookie(6)
	require.True(t, node.link.turnsPort(), "a cookie for another initiation")
	cookie(7)
	require.False(t, node.link.turnsPort())
	p.sendInitiation(initiation(8))
	require.True(t, node.link.turnsPort(), "the cookie has been used")
	cookie(7)
	require.True(t, node.link.turnsPort(), "a late cookie")
}

func (r *udpRelay) initiationPorts(padding int) (ports []uint16) {
	r.access.Lock()
	defer r.access.Unlock()
	for i, datagram := range r.up {
		if len(datagram) == padding+initiationSize {
			ports = append(ports, r.from[i])
		}
	}
	return
}

func requireAllDifferent(t *testing.T, ports []uint16) {
	t.Helper()
	require.Len(t, slices.Compact(slices.Sorted(slices.Values(ports))), len(ports), "%v", ports)
}

// deafSocket returns a server that never answers and what reads the ports the
// next initiations come from.
func deafSocket(t *testing.T) (M.Socksaddr, func(count int) []uint16) {
	t.Helper()
	socket, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(loopback4, 0)))
	require.NoError(t, err)
	t.Cleanup(func() { socket.Close() })
	return M.SocksaddrFromNet(socket.LocalAddr()), func(count int) (ports []uint16) {
		buffer := make([]byte, 2048)
		for len(ports) < count {
			socket.SetReadDeadline(time.Now().Add(15 * time.Second))
			size, source, err := socket.ReadFromUDPAddrPort(buffer)
			require.NoError(t, err)
			require.Equal(t, initiationSize, size)
			ports = append(ports, source.Port())
		}
		return
	}
}

// A dead server gets as many initiations as before, each from a port of its own
// and with one line in the log, and then nothing.
func TestRetryFromFreshPortEnds(t *testing.T) {
	t.Parallel()
	server, next := deafSocket(t)
	recorder := &debugRecorder{ContextLogger: log.NewNOPFactory().Logger()}
	node := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{
		awg: option.AmneziaWGOptions{RekeyTimeout: "1", MaxHandshakeAttempts: "2"}, server: server, logger: recorder,
	})
	node.write(t, ip6Packet(testLocalIP, testRemoteIP, 1))
	requireAllDifferent(t, next(4))
	time.Sleep(4 * time.Second)
	cycle := &node.link.peers[0].cycle
	cycle.access.Lock()
	attempts := cycle.attempts
	cycle.access.Unlock()
	require.Equal(t, 4, attempts, "an initiation after the end of the handshake")
	lines := strings.Join(recorder.lines(), "\n")
	require.Equal(t, 3, strings.Count(lines, "rebound socket for self-heal"))
	require.Equal(t, 3, strings.Count(lines, "trigger=retry"))
}

// Two peers without an answer share a change of the port: one of its own for
// each would lose the answer to the other.
func TestRetryFromFreshPortShared(t *testing.T) {
	t.Parallel()
	first, nextFirst := deafSocket(t)
	second, nextSecond := deafSocket(t)
	other, neighbour := newKeyPair(t).public, newKeyPair(t).public
	recorder := &debugRecorder{ContextLogger: log.NewNOPFactory().Logger()}
	node := newLinkNode(t, newKeyPair(t), other, nodeOptions{
		awg: fastRekey, server: first, second: &secondPeer{neighbour, second}, logger: recorder,
	})
	require.True(t, node.device.Peer(other).RequestHandshake())
	require.True(t, node.device.Peer(neighbour).RequestHandshake())
	ports := nextFirst(3)
	requireAllDifferent(t, ports)
	require.Equal(t, ports, nextSecond(3))
}

// Where the port of every repetition may not change, three initiations go
// unanswered first, and the fourth is sent on a new socket, once per window: on
// a detour, with a live session of another peer, with a port from the config.
func TestSelfHealAfterThree(t *testing.T) {
	t.Parallel()
	run := func(t *testing.T, options nodeOptions, own keyPair, prepare func(node *linkNode)) []uint16 {
		server, next := deafSocket(t)
		recorder := &debugRecorder{ContextLogger: log.NewNOPFactory().Logger()}
		options.awg, options.server, options.logger = fastRekey, server, recorder
		node := newLinkNode(t, own, newKeyPair(t).public, options)
		if prepare != nil {
			prepare(node)
		}
		node.write(t, ip6Packet(testLocalIP, testRemoteIP, 1))
		ports := next(5)
		lines := strings.Join(recorder.lines(), "\n")
		require.Equal(t, 1, strings.Count(lines, "rebound socket for self-heal"), "one rebind per window")
		require.Contains(t, lines, "trigger=early")
		return ports
	}
	requireFourth := func(t *testing.T, ports []uint16) {
		require.Equal(t, ports[0], ports[1])
		require.Equal(t, ports[0], ports[2])
		require.NotEqual(t, ports[0], ports[3], "the socket was not reopened")
		require.Equal(t, ports[3], ports[4], "one rebind per window")
	}
	t.Run("detour", func(t *testing.T) {
		t.Parallel()
		detour := new(loopbackDetour)
		requireFourth(t, run(t, nodeOptions{detour: detour}, newKeyPair(t), nil))
		require.EqualValues(t, 2, detour.dials.Load())
	})
	t.Run("live session of another peer", func(t *testing.T) {
		t.Parallel()
		own, other := newKeyPair(t), newKeyPair(t)
		reference := newReferencePeer(t, other, own.public, option.AmneziaWGOptions{})
		requireFourth(t, run(t, nodeOptions{second: &secondPeer{other.public, M.SocksaddrFrom(loopback4, reference.port)}}, own, func(node *linkNode) {
			peer := node.device.Peer(other.public)
			require.True(t, peer.RequestHandshake())
			require.Eventually(t, peer.Active, 5*time.Second, 5*time.Millisecond)
		}))
	})
	t.Run("configured port", func(t *testing.T) {
		t.Parallel()
		port := freeUDPPort(t)
		require.Equal(t, []uint16{port, port, port, port, port}, run(t, nodeOptions{port: port}, newKeyPair(t), nil))
	})
}

// An initiation that waits for the name of the server keeps its socket: a new one
// would begin the lookup anew every five seconds.
func TestRetryKeepsLookup(t *testing.T) {
	t.Parallel()
	node := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{server: M.ParseSocksaddr("127.0.0.1:9")})
	p := node.link.peers[0]
	p.cycle.attempts, p.cycle.began, p.cycle.latest = 1, time.Now(), time.Now()
	node.link.heal.sending.Add(1)
	require.False(t, p.healBeforeInitiation(buf.As(make([]byte, initiationSize))))
	node.link.heal.sending.Add(-1)
	require.True(t, p.healBeforeInitiation(buf.As(make([]byte, initiationSize))))
}

// Repetitions that meet a suspend, a wake, a change of the network and the close.
func TestRetryFromFreshPortRaces(t *testing.T) {
	t.Parallel()
	var group sync.WaitGroup
	t.Cleanup(group.Wait) // after the close of the link
	node := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{server: M.ParseSocksaddr("127.0.0.1:9")})
	p := node.link.peers[0]
	for range 4 {
		group.Go(func() {
			for range 100 {
				packet := buf.NewSize(initiationSize)
				packet.Extend(initiationSize)
				p.SendInitiation(packet)
			}
		})
	}
	for range 25 {
		node.link.Suspend()
		require.NoError(t, node.link.Start())
		require.NoError(t, node.link.Rebind())
	}
}

// The nudge heals a dead session at once and leaves a live one alone.
func TestRebindIfSessionStale(t *testing.T) {
	t.Parallel()
	own, other := newKeyPair(t), newKeyPair(t)
	reference := newReferencePeer(t, other, own.public, option.AmneziaWGOptions{})
	node := newLinkNode(t, own, other.public, nodeOptions{server: M.SocksaddrFrom(loopback4, reference.port)})
	require.True(t, node.link.RebindIfSessionStale(), "no session yet")
	require.Eventually(t, func() bool { return node.device.Peer(other.public).Active() }, 5*time.Second, 5*time.Millisecond)
	node.link.heal.last.Store(0)
	require.False(t, node.link.RebindIfSessionStale(), "a live session is left alone")
	node.link.Suspend()
	require.False(t, node.link.RebindIfSessionStale(), "a suspended link is left alone")
}

// SPEC 195 — the refusal of the current session starts a handshake at once and
// keeps the session; anything else of 16 bytes does not.
func TestWarpRefusalStartsHandshake(t *testing.T) {
	t.Parallel()
	for name, options := range map[string]nodeOptions{
		"socket": {},
		"detour": {detour: new(loopbackDetour)},
		// The decoys and the junk go ahead of the handshake only: a refusal comes as it is.
		"amneziawg": {awg: option.AmneziaWGOptions{I1: "<b 0xc0000000010811>", Jc: 2, Jmin: 40, Jmax: 70}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			own, other := newKeyPair(t), newKeyPair(t)
			reference := newReferencePeer(t, other, own.public, option.AmneziaWGOptions{})
			relay := newUDPRelay(t, reference.port)
			options.server = relay.address()
			node := newLinkNode(t, own, other.public, options)
			node.link.peers[0].warp = true
			packet := ip6Packet(testLocalIP, testRemoteIP, 1)
			node.write(t, packet)
			requirePacket(t, reference.received, packet, 5*time.Second)
			initiations := func() (count int, last []byte) {
				up, _ := relay.sent()
				for _, datagram := range up {
					if len(datagram) == initiationSize {
						count++
					} else {
						last = datagram
					}
				}
				return
			}
			count, data := initiations()
			require.Equal(t, 1, count)
			refusal := make([]byte, warpRefusalSize)
			refusal[0] = warpRefusalType
			copy(refusal[5:7], data[5:7])
			refusal[7] = data[4] // the first byte of the index, moved to the end
			binary.LittleEndian.PutUint64(refusal[8:], binary.LittleEndian.Uint64(data[8:]))
			send := func(datagram []byte) {
				relay.access.Lock()
				client := relay.client
				relay.access.Unlock()
				relay.socket.WriteToUDPAddrPort(datagram, client)
			}
			foreign := append([]byte(nil), refusal...)
			foreign[5]++
			send(foreign)
			time.Sleep(200 * time.Millisecond)
			count, _ = initiations()
			require.Equal(t, 1, count, "a refusal of another session")
			send(refusal)
			require.Eventually(t, func() bool { count, _ := initiations(); return count == 2 }, 7*time.Second, 10*time.Millisecond)
			require.True(t, node.device.Peer(other.public).Active(), "the session was dropped")
			node.write(t, packet)
			requirePacket(t, reference.received, packet, 5*time.Second)
		})
	}
}

// Only WARP refuses a session this way: 16 bytes from any other server are
// nothing, not even a line in the log.
func TestWarpRefusalOfAnotherServer(t *testing.T) {
	t.Parallel()
	own, other := newKeyPair(t), newKeyPair(t)
	recorder := &debugRecorder{ContextLogger: log.NewNOPFactory().Logger()}
	server := M.ParseSocksaddr("127.0.0.1:9")
	node := newLinkNode(t, own, other.public, nodeOptions{server: server, logger: recorder})
	packet := make([]byte, warpRefusalSize)
	packet[0] = warpRefusalType
	node.link.receiveRefusal(&replySource{address: server.AddrPort()}, packet)
	require.NotContains(t, strings.Join(recorder.lines(), "\n"), "16-byte datagram")
}

func TestIsWARP(t *testing.T) {
	t.Parallel()
	require.Equal(t, "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=", base64.StdEncoding.EncodeToString(warpPublicKey[:]))
	require.True(t, isWARP(warpPublicKey, [3]byte{}), "a config without reserved")
	require.True(t, isWARP([32]byte{1}, [3]byte{1, 2, 3}))
	require.False(t, isWARP([32]byte{1}, [3]byte{}))
}

func TestWarpRefusalMatches(t *testing.T) {
	t.Parallel()
	const index = 0x04030201
	refusal := func(change func(packet []byte)) []byte {
		packet := []byte{0xcf, 0, 0, 0, 0xee, 2, 3, 1, 7, 0, 0, 0, 0, 0, 0, 0}
		if change != nil {
			change(packet)
		}
		return packet
	}
	require.True(t, warpRefusalMatches(refusal(nil), index, 7))
	require.True(t, warpRefusalMatches(refusal(func(p []byte) { copy(p[4:], []byte{1, 2, 3, 4}) }), index, 9))
	require.False(t, warpRefusalMatches(refusal(nil), index, 6), "a counter not used yet")
	require.False(t, warpRefusalMatches(refusal(func(p []byte) { p[0] = 0xce }), index, 7))
	require.False(t, warpRefusalMatches(refusal(func(p []byte) { p[7] = 9 }), index, 7))
	require.False(t, warpRefusalMatches(refusal(nil)[:15], index, 7))
}

// SPEC 145 — the counters of the session start again with a wake; the keys
// outlive the sleep, and so does the handshake while they are good.
func TestPeerStatusSession(t *testing.T) {
	t.Parallel()
	own, other := newKeyPair(t), newKeyPair(t)
	reference := newReferencePeer(t, other, own.public, option.AmneziaWGOptions{})
	server := M.SocksaddrFrom(loopback4, reference.port)
	node := newLinkNode(t, own, other.public, nodeOptions{server: server})
	status := node.link.PeerStatuses()[0]
	require.Equal(t, server.String(), status.Endpoint)
	require.True(t, status.LastHandshake.IsZero())
	packet := ip6Packet(testLocalIP, testRemoteIP, 1000)
	node.write(t, packet)
	requirePacket(t, reference.received, packet, 5*time.Second)
	require.Eventually(t, func() bool { return node.link.PeerStatuses()[0].TxBytes > 1000 }, time.Second, time.Millisecond)
	status = node.link.PeerStatuses()[0]
	require.EqualValues(t, responseSize, status.RxBytes)
	require.Equal(t, status.TxBytes, status.SessionTxBytes)
	require.WithinDuration(t, time.Now(), status.LastHandshake, 5*time.Second)
	require.Equal(t, status.RxBytes+status.TxBytes, node.link.TransferTotals())

	node.link.Suspend()
	require.NoError(t, node.link.Start())
	status = node.link.PeerStatuses()[0]
	require.False(t, status.LastHandshake.IsZero())
	require.Less(t, status.SessionTxBytes, uint64(200))
	node.write(t, packet)
	requirePacket(t, reference.received, packet, 5*time.Second)
}

// SPEC 060 — over a relay the guard suspects, the sniff decoy goes ahead of a
// QUIC-shaped burst, and the socket asked for its path is the one that carries
// it.
func TestSniffDecoyAheadOfBurst(t *testing.T) {
	t.Parallel()
	own, other := newKeyPair(t), newKeyPair(t)
	relay := newUDPRelay(t, freeUDPPort(t))
	detour := new(suspectDetour)
	ctx := lxsniffguard.ContextWith(t.Context(), testBurstGuard(t, option.LXSniffGuardQUICDecoy))
	node := newLinkNode(t, own, other.public, nodeOptions{
		context: ctx, server: relay.address(), detour: detour,
		awg: option.AmneziaWGOptions{I1: "<b 0xc0000000010811>"},
	})
	node.write(t, ip6Packet(testLocalIP, testRemoteIP, 1))
	require.Eventually(t, func() bool { up, _ := relay.sent(); return len(up) >= 3 }, 5*time.Second, 5*time.Millisecond)
	up, _ := relay.sent()
	require.Equal(t, burstDecoyByte, up[0])
	require.EqualValues(t, 0xc0, up[1][0])
	require.Len(t, up[2], initiationSize)
	require.EqualValues(t, 1, detour.dials.Load())
}

type suspectDetour struct{ loopbackDetour }

type notKernelConn struct{ net.PacketConn }

func (d *suspectDetour) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	pipeDialer{}.ListenPacket(ctx, destination) // records the carrier
	conn, err := d.loopbackDetour.ListenPacket(ctx, destination)
	return notKernelConn{conn}, err
}

// SPEC 026 — reserved bytes are of one peer. Those of another node hold the type
// word or the padding, the nonce of the header cipher with it.
func TestReservedOfAnotherPeer(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"ranged headers without padding", "awg 3.0, header protection"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			own, other := newKeyPair(t), newKeyPair(t)
			reference := newReferencePeer(t, other, own.public, awgProfiles[name])
			node := newLinkNode(t, own, other.public, nodeOptions{awg: awgProfiles[name], server: M.SocksaddrFrom(loopback4, reference.port), warpNeighbour: true})
			for range 5 {
				packet := ip6Packet(testLocalIP, testRemoteIP, 100)
				node.write(t, packet)
				requirePacket(t, reference.received, packet, 3*time.Second)
				packet = ip6Packet(testRemoteIP, testLocalIP, 100)
				reference.peer.WritePackets([][]byte{packet})
				requirePacket(t, node.received, packet, 3*time.Second)
			}
		})
	}
}

// The bytes WARP puts into its answers are taken off, for a server named by a
// domain too, which has answered nothing yet.
func TestReservedInAnswers(t *testing.T) {
	t.Parallel()
	for _, server := range []string{"", "engage.example"} {
		t.Run("server "+server, func(t *testing.T) {
			t.Parallel()
			own, other := newKeyPair(t), newKeyPair(t)
			profile := option.AmneziaWGOptions{Jc: 2, Jmin: 40, Jmax: 70}
			reference := newReferencePeer(t, other, own.public, profile)
			relay := newUDPRelay(t, reference.port)
			relay.reserved.Store(&[3]byte{7, 8, 9})
			address := relay.address()
			if server != "" {
				address = M.Socksaddr{Fqdn: server, Port: address.Port}
			}
			node := newLinkNode(t, own, other.public, nodeOptions{awg: profile, server: address, reserved: [3]byte{7, 8, 9}})
			packet := ip6Packet(testLocalIP, testRemoteIP, 100)
			node.write(t, packet)
			requirePacket(t, reference.received, packet, 3*time.Second)
		})
	}
}

type replySource struct {
	wg.Source
	address netip.AddrPort
	reply   []byte
}

func (s *replySource) Identity() []byte { return common.Must1(s.address.MarshalBinary()) }
func (s *replySource) Reply(packet *buf.Buffer) error {
	s.reply = packet.Bytes()
	return nil
}

// WARP may answer from another address than the one the node sends to.
func TestReservedInAnswersFromAnotherAddress(t *testing.T) {
	t.Parallel()
	own, other := newKeyPair(t), newKeyPair(t)
	profile := option.AmneziaWGOptions{Jc: 2, Jmin: 40, Jmax: 70}
	reference := newReferencePeer(t, other, own.public, profile)
	relay := newUDPRelay(t, reference.port)
	relay.reserved.Store(&[3]byte{7, 8, 9})
	answers, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(loopback4, 0)))
	require.NoError(t, err)
	t.Cleanup(func() { answers.Close() })
	relay.answers.Store(answers)
	// A domain: the socket of a node with one address may take that one alone.
	address := M.Socksaddr{Fqdn: "engage.example", Port: relay.address().Port}
	node := newLinkNode(t, own, other.public, nodeOptions{awg: profile, server: address, reserved: [3]byte{7, 8, 9}})
	node.write(t, ip6Packet(testLocalIP, testRemoteIP, 100))
	require.Eventually(t, func() bool { return !node.link.PeerStatuses()[0].LastHandshake.IsZero() }, 3*time.Second, time.Millisecond)
}

// The bytes are taken off by the address of the sender while a peer without them
// is on the link, and from everybody when there is none.
func TestReservedPeer(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name    string
		options nodeOptions
		from    string
		want    bool
	}{
		{"the peer", nodeOptions{neighbour: true}, "192.0.2.1:2408", true},
		{"the peer, IPv4 in IPv6", nodeOptions{neighbour: true}, "[::ffff:192.0.2.1]:2408", true},
		{"its neighbour without them", nodeOptions{neighbour: true}, "192.0.2.3:2408", false},
		{"its neighbour, IPv4 in IPv6", nodeOptions{neighbour: true}, "[::ffff:192.0.2.3]:2408", false},
		{"a stranger", nodeOptions{neighbour: true}, "192.0.2.9:2408", false},
		{"a stranger, one peer", nodeOptions{}, "192.0.2.9:2408", true},
		{"a stranger, two peers with them", nodeOptions{warpNeighbour: true}, "192.0.2.9:2408", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			options := test.options
			options.awg = option.AmneziaWGOptions{Jc: 1, Jmin: 1, Jmax: 1}
			options.server, options.reserved = M.ParseSocksaddr("192.0.2.1:2408"), [3]byte{7, 8, 9}
			link := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, options).link
			require.Equal(t, test.want, link.reservedPeer(&replySource{address: netip.MustParseAddrPort(test.from)}) != nil)
		})
	}
	t.Run("the config has IPv4 in IPv6", func(t *testing.T) {
		t.Parallel()
		link := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{
			awg: option.AmneziaWGOptions{Jc: 1, Jmin: 1, Jmax: 1}, neighbour: true,
			server: M.Socksaddr{Addr: netip.MustParseAddr("::ffff:192.0.2.1"), Port: 2408}, reserved: [3]byte{7, 8, 9},
		}).link
		require.NotNil(t, link.reservedPeer(&replySource{address: netip.MustParseAddrPort("192.0.2.1:2408")}))
	})
}

// A cookie to the peer with reserved bytes carries them, one to anybody else
// does not.
func TestReservedInCookieReply(t *testing.T) {
	t.Parallel()
	server := netip.MustParseAddrPort("192.0.2.1:2408")
	node := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{
		awg: option.AmneziaWGOptions{Jc: 1, Jmin: 1, Jmax: 1}, server: M.SocksaddrFromNetIP(server), reserved: [3]byte{7, 8, 9}, neighbour: true,
	})
	for address, want := range map[netip.AddrPort][]byte{server: {3, 7, 8, 9}, netip.MustParseAddrPort("192.0.2.2:1"): {3, 0, 0, 0}} {
		source := &replySource{address: address}
		cookie := make([]byte, cookieReplySize)
		cookie[0] = kindCookie
		require.NoError(t, (&linkSource{Source: source, link: node.link}).Reply(buf.As(cookie)))
		require.Equal(t, want, source.reply[:4])
	}
}

// A self-heal that meets a link just suspended leaves it alone: no line about a
// socket that was not reopened, no detour socket nobody would close.
func TestSelfHealSuspended(t *testing.T) {
	t.Parallel()
	detour := new(suspectDetour)
	recorder := &debugRecorder{ContextLogger: log.NewNOPFactory().Logger()}
	node := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{
		context: lxsniffguard.ContextWith(t.Context(), testBurstGuard(t, option.LXSniffGuardQUICDecoy)),
		awg:     option.AmneziaWGOptions{I1: "<b 0xc0000000010811>"}, server: M.ParseSocksaddr("127.0.0.1:9"), detour: detour, logger: recorder,
	})
	node.link.Suspend()
	p := node.link.peers[0]
	p.cycle.attempts, p.cycle.began, p.cycle.latest = healMinAttempts, time.Now(), time.Now()
	require.True(t, p.healBeforeInitiation(buf.As(make([]byte, initiationSize))))
	time.Sleep(300 * time.Millisecond)
	require.Zero(t, detour.dials.Load())
	require.NotContains(t, strings.Join(recorder.lines(), "\n"), "self-heal")

	recorder = &debugRecorder{ContextLogger: log.NewNOPFactory().Logger()}
	node = newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{server: M.ParseSocksaddr("127.0.0.1:9"), logger: recorder})
	node.link.Suspend()
	p = node.link.peers[0]
	p.cycle.attempts, p.cycle.began, p.cycle.latest = 1, time.Now(), time.Now()
	require.True(t, p.healBeforeInitiation(buf.As(make([]byte, initiationSize))))
	time.Sleep(300 * time.Millisecond)
	require.NotContains(t, strings.Join(recorder.lines(), "\n"), "self-heal")
}

// deadServer is a detour to a server that is off: it notes when the initiations
// leave, and nothing comes back.
type deadServer struct {
	N.Dialer
	access      sync.Mutex
	initiations []time.Time
}

func (d *deadServer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return &deadServerConn{pipePacketConn{done: make(chan struct{})}, d}, nil
}

func (d *deadServer) sent() []time.Time {
	d.access.Lock()
	defer d.access.Unlock()
	return slices.Clone(d.initiations)
}

type deadServerConn struct {
	pipePacketConn
	server *deadServer
}

func (c *deadServerConn) LocalAddr() net.Addr { return &net.UDPAddr{} }

func (c *deadServerConn) WriteTo(b []byte, _ net.Addr) (int, error) {
	if len(b) == initiationSize {
		c.server.access.Lock()
		c.server.initiations = append(c.server.initiations, time.Now())
		c.server.access.Unlock()
	}
	return len(b), nil
}

// A link over a detour repeats its initiation a second apart after a change of
// the network, twice: what carries it makes its own handshake in the new network,
// and an initiation sent before that is lost. Without a change the repetition
// comes after RekeyTimeout, as the protocol says. The time is the fake one of
// synctest.
func TestDetourHastensAfterNetworkChange(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*Link) error{
		"none":   func(*Link) error { return nil },
		"wake":   func(l *Link) error { l.Suspend(); return l.Start() },
		"rebind": (*Link).Rebind,
		"same":   (*Link).RebindSameNetwork,
		"return": func(l *Link) error { l.Suspend(); l.DropSessions(); return l.Start() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				server := new(deadServer)
				node := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{
					server: M.ParseSocksaddr("192.0.2.1:51820"), detour: server,
				})
				require.NoError(t, change(node.link))
				node.write(t, ip6Packet(testLocalIP, testRemoteIP, 1))
				time.Sleep(4 * time.Second)
				sent := server.sent()
				if name == "none" || name == "wake" {
					require.Len(t, sent, 1)
					return
				}
				require.Len(t, sent, 3)
				for i := 1; i < len(sent); i++ {
					gap := sent[i].Sub(sent[i-1])
					require.GreaterOrEqual(t, gap, time.Second)
					require.Less(t, gap, 1400*time.Millisecond)
				}
				time.Sleep(4 * time.Second) // the fourth waits for RekeyTimeout
				sent = server.sent()
				require.Len(t, sent, 4)
				require.GreaterOrEqual(t, sent[3].Sub(sent[2]), 5*time.Second)
			})
		})
	}
}

// A node whose server is off goes silent when nothing is sent to it: the
// handshakes end after about 90 s, the self-heal does not start them again, and
// the first new packet does. A persistent keepalive counts as traffic. The time
// is the fake one of synctest.
func TestSilentWithoutTraffic(t *testing.T) {
	t.Parallel()
	for name, awg := range map[string]option.AmneziaWGOptions{"plain": {}, "awg": {I1: "<b 0xc0ffee>", Jc: 2, Jmin: 5, Jmax: 5}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				server := new(deadServer)
				recorder := &debugRecorder{ContextLogger: log.NewNOPFactory().Logger()}
				node := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{
					awg: awg, server: M.ParseSocksaddr("192.0.2.1:51820"), detour: server, logger: recorder,
				})
				for range 2 { // the second packet finds a silent node
					before, began := len(server.sent()), time.Now()
					node.write(t, ip6Packet(testLocalIP, testRemoteIP, 1))
					time.Sleep(time.Hour)
					sent := server.sent()[before:]
					require.Greater(t, len(sent), 10)
					require.Less(t, sent[0].Sub(began), time.Second)
					require.Less(t, sent[len(sent)-1].Sub(began), 100*time.Second)
				}
				lines := strings.Join(recorder.lines(), "\n")
				require.Contains(t, lines, "queued packets dropped: 1")
				require.Contains(t, lines, "rebound socket for self-heal (trigger=early")
			})
		})
	}
	t.Run("keepalive", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			server := new(deadServer)
			newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{
				server: M.ParseSocksaddr("192.0.2.1:51820"), detour: server, keepalive: 25 * time.Second,
			})
			began := time.Now()
			time.Sleep(time.Hour)
			sent := server.sent()
			require.NotEmpty(t, sent)
			require.Greater(t, sent[len(sent)-1].Sub(began), 55*time.Minute)
		})
	})
}

type debugRecorder struct {
	log.ContextLogger
	access  sync.Mutex
	entries []string
}

func (r *debugRecorder) Debug(args ...any) {
	r.access.Lock()
	defer r.access.Unlock()
	r.entries = append(r.entries, fmt.Sprint(args...))
}

func (r *debugRecorder) Warn(args ...any) { r.Debug(args...) }

func (r *debugRecorder) lines() []string {
	r.access.Lock()
	defer r.access.Unlock()
	return slices.Clone(r.entries)
}

// A longer rekey_timeout does not split one cycle into many.
func TestSelfHealLongRekeyTimeout(t *testing.T) {
	t.Parallel()
	node := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{
		awg: option.AmneziaWGOptions{RekeyTimeout: "40-60"}, server: M.ParseSocksaddr("127.0.0.1:9"),
	})
	p := node.link.peers[0]
	p.cycle.attempts, p.cycle.began, p.cycle.latest = healMinAttempts, time.Now().Add(-3*time.Minute), time.Now().Add(-time.Minute)
	require.True(t, p.healBeforeInitiation(buf.As(make([]byte, initiationSize))))
}

type contextDialer struct {
	N.Dialer
	contexts []context.Context
}

func (d *contextDialer) ListenPacket(ctx context.Context, _ M.Socksaddr) (net.PacketConn, error) {
	d.contexts = append(d.contexts, ctx)
	return &pipePacketConn{done: make(chan struct{})}, nil
}

// The context of a dial lives as long as its socket, not as the box.
func TestDetourSocketContext(t *testing.T) {
	t.Parallel()
	target := M.ParseSocksaddr("127.0.0.1:9")
	outbound := new(contextDialer)
	dialer := &detourDialer{Dialer: outbound, ctx: t.Context()}
	_, _, err := dialer.path(target)
	require.NoError(t, err)
	conn, err := dialer.ListenPacket(t.Context(), target)
	require.NoError(t, err)
	require.NoError(t, outbound.contexts[0].Err())
	require.NoError(t, conn.Close())
	require.Error(t, outbound.contexts[0].Err())
	dialer.reset()
	_, _, err = dialer.path(target)
	require.NoError(t, err)
	dialer.reset()
	require.Error(t, outbound.contexts[1].Err(), "a socket nobody took")
}

// reserved in a config with a format that has no place for it: the node works as
// without it.
func TestReservedWithoutPlace(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"ranged headers without padding", "awg 3.0, header protection", "awg 3.1, a live export"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			own, other := newKeyPair(t), newKeyPair(t)
			reference := newReferencePeer(t, other, own.public, awgProfiles[name])
			node := newLinkNode(t, own, other.public, nodeOptions{awg: awgProfiles[name], server: M.SocksaddrFrom(loopback4, reference.port), reserved: [3]byte{1, 2, 3}})
			for range 5 {
				packet := ip6Packet(testLocalIP, testRemoteIP, 100)
				node.write(t, packet)
				requirePacket(t, reference.received, packet, 3*time.Second)
				packet = ip6Packet(testRemoteIP, testLocalIP, 100)
				reference.peer.WritePackets([][]byte{packet})
				requirePacket(t, node.received, packet, 3*time.Second)
			}
		})
	}
}

// The burst and the initiation behind it go to one address, for a server that
// has answered from another one than the config names too.
func TestBurstGoesWithInitiation(t *testing.T) {
	t.Parallel()
	profile := option.AmneziaWGOptions{I1: "<b 0xc0ffee>", Jc: 2, Jmin: 5, Jmax: 5}
	own, other := newKeyPair(t), newKeyPair(t)
	reference := newReferencePeer(t, other, own.public, profile)
	configured, second := newUDPRelay(t, reference.port), newUDPRelay(t, reference.port)
	node := newLinkNode(t, own, other.public, nodeOptions{
		awg: profile, server: configured.address(),
		warpNeighbour: true, // with one peer darwin connects the socket to it, and nobody else is heard
	})
	packet := ip6Packet(testLocalIP, testRemoteIP, 10)
	node.write(t, packet)
	requirePacket(t, reference.received, packet, 5*time.Second)
	configured.access.Lock()
	client := configured.client
	configured.access.Unlock()
	second.access.Lock()
	second.client = client
	second.access.Unlock()
	reference.peer.SetEndpointFromPacket(&conn.StdNetEndpoint{AddrPort: second.address().AddrPort()})
	packet = ip6Packet(testRemoteIP, testLocalIP, 10)
	reference.peer.WritePackets([][]byte{packet})
	requirePacket(t, node.received, packet, 5*time.Second)
	require.Equal(t, second.address().String(), node.link.PeerStatuses()[0].Endpoint)

	sizes := func(relay *udpRelay, from int) (sizes []int) {
		up, _ := relay.sent()
		for _, datagram := range up[from:] {
			sizes = append(sizes, len(datagram))
		}
		return
	}
	first, _ := configured.sent()
	whole := []int{3, 5, 5, initiationSize}
	p := node.link.peers[0]
	require.NoError(t, p.sendInitiation(buf.As(make([]byte, initiationSize))))
	require.Eventually(t, func() bool { return slices.Equal(whole, sizes(second, 0)) }, 5*time.Second, 5*time.Millisecond, "the answer's address first")
	require.NoError(t, p.sendInitiation(buf.As(make([]byte, initiationSize))))
	require.Eventually(t, func() bool { return slices.Equal(whole, sizes(configured, len(first))) }, 5*time.Second, 5*time.Millisecond, "then the configured one")
	require.Equal(t, whole, sizes(second, 0))
}
