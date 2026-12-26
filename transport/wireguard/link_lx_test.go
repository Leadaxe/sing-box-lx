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

// SPEC 041 — three initiations unanswered on a dead path: the fourth leaves from
// another port, and the junk of the profile goes with it.
func TestSelfHealFreshPort(t *testing.T) {
	t.Parallel()
	own, other := newKeyPair(t), newKeyPair(t)
	socket, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(loopback4, 0)))
	require.NoError(t, err)
	defer socket.Close()
	node := newLinkNode(t, own, other.public, nodeOptions{
		awg: option.AmneziaWGOptions{S1: 3, RekeyTimeout: "1"}, server: M.SocksaddrFromNet(socket.LocalAddr()),
	})
	node.write(t, ip6Packet(testLocalIP, testRemoteIP, 1))
	var ports []uint16
	buffer := make([]byte, 2048)
	for len(ports) < 5 {
		socket.SetReadDeadline(time.Now().Add(15 * time.Second))
		count, source, err := socket.ReadFromUDPAddrPort(buffer)
		require.NoError(t, err)
		require.Equal(t, 3+initiationSize, count)
		ports = append(ports, source.Port())
	}
	require.Equal(t, ports[0], ports[1])
	require.Equal(t, ports[0], ports[2])
	require.NotEqual(t, ports[0], ports[3], "the socket was not reopened")
	require.Equal(t, ports[3], ports[4], "one rebind per window")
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
