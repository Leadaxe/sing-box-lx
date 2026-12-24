//go:build with_awg

package wireguard

// The parts of the link that are not AmneziaWG, over real UDP on the loopback.

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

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
		socket.SetReadDeadline(time.Now().Add(5 * time.Second))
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
	for name, detour := range map[string]N.Dialer{"socket": nil, "detour": new(loopbackDetour)} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			own, other := newKeyPair(t), newKeyPair(t)
			reference := newReferencePeer(t, other, own.public, option.AmneziaWGOptions{})
			relay := newUDPRelay(t, reference.port)
			node := newLinkNode(t, own, other.public, nodeOptions{server: relay.address(), detour: detour})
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
