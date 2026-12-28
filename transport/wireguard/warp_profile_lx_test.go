//go:build with_awg

package wireguard

// SPEC 211 — `profile: cloudflare` over real UDP, against a stand-in for WARP.

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	wg "github.com/sagernet/sing-wireguard"
	"github.com/sagernet/sing-wireguard/udp"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// warpStandIn is a plain WireGuard server behind a socket that speaks the format
// of WARP. Its reading of the format is its own, not the code under test.
type warpStandIn struct {
	socket   *net.UDPConn
	server   netip.AddrPort
	received chan []byte
	device   *wg.Device[struct{}]

	access   sync.Mutex
	tag      [4]byte
	usual    bool    // answers the next handshakes in the usual format
	refuses  bool    // the data, as another machine does
	mute     int     // so many answers to a handshake are lost
	deaf     int     // so many initiations are lost
	other    [4]byte // the machine an initiation without a tag comes to; zero: the same
	load     *serverUnderLoad
	hold     bool // keeps the data to the client in down only
	form     map[uint32]string
	from     []netip.AddrPort // of up
	up, down [][]byte
}

var warpClientID = [3]byte{0x4a, 0x86, 0x4b}

func newWARPStandIn(t *testing.T, own keyPair, client [32]byte) *warpStandIn {
	t.Helper()
	s := &warpStandIn{received: make(chan []byte, 1024), tag: [4]byte{4, 0x6b, 0, 3}, form: make(map[uint32]string)}
	logger := log.NewNOPFactory().Logger()
	var err error
	s.device, err = wg.NewDevice(wg.Options[struct{}]{
		Logger: logger, PrivateKey: own.private, MTU: 1280, Workers: 2, ShortIndices: true,
		WriteInbound: func(_ *wg.Peer[struct{}], packets []*buf.Buffer) error {
			for _, packet := range packets {
				s.received <- bytes.Clone(packet.Bytes())
				packet.Release()
			}
			return nil
		},
	})
	require.NoError(t, err)
	port := freeUDPPort(t)
	link := udp.NewLink(t.Context(), s.device, udp.Options{Logger: logger}, port)
	require.NoError(t, s.device.SetPeers([]wg.PeerOptions{{
		PublicKey: client, AllowedIPs: []netip.Prefix{netip.PrefixFrom(testLocalIP, 128)}, Endpoint: link.Endpoint(M.Socksaddr{}, [3]byte{}),
	}}, nil))
	require.NoError(t, link.Start())
	t.Cleanup(func() { link.Close() })
	s.server = netip.AddrPortFrom(loopback4, port)
	s.socket, err = net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(loopback4, 0)))
	require.NoError(t, err)
	t.Cleanup(func() { s.socket.Close() })
	go s.run()
	return s
}

func (s *warpStandIn) run() {
	buffer := make([]byte, 65536)
	var client netip.AddrPort
	for {
		count, source, err := s.socket.ReadFromUDPAddrPort(buffer)
		if err != nil {
			return
		}
		source = netip.AddrPortFrom(source.Addr().Unmap(), source.Port())
		packet := bytes.Clone(buffer[:count])
		s.access.Lock()
		destination := client
		if source == s.server {
			packet = s.toClient(packet)
		} else {
			client, destination = source, s.server
			s.from = append(s.from, source)
			s.up = append(s.up, bytes.Clone(packet))
			var refusal []byte
			packet, refusal = s.toServer(packet)
			if reply := s.load.reply(packet, source); reply != nil {
				refusal = s.toClient(reply)
			}
			if refusal != nil {
				packet, destination = refusal, source
			}
		}
		s.access.Unlock()
		if packet != nil && destination.IsValid() {
			s.socket.WriteToUDPAddrPort(packet, destination)
		}
	}
}

func (s *warpStandIn) toServer(p []byte) (packet, refusal []byte) {
	if len(p) < 32 {
		return nil, nil
	}
	switch p[0] {
	case 0xc1, 0xc4:
		if p[0] == 0xc1 && s.deaf > 0 {
			s.deaf--
			return nil, nil
		}
		if p[0] == 0xc1 && [4]byte(p[1:5]) == [4]byte{} && s.other != [4]byte{} {
			s.tag = s.other
		}
		index := binary.LittleEndian.Uint32([]byte{p[7], p[5], p[6], 0})
		if p[0] == 0xc4 && (s.refuses || s.form[index] != hex.EncodeToString(p[1:5])) {
			return nil, append([]byte{0xcf, 0, 0, 0, 0, p[5], p[6], p[7]}, p[8:16]...)
		}
		p[0], p[1], p[2], p[3], p[4], p[7] = p[0]&0x0f, 0, 0, 0, p[7], 0
		return p, nil
	case 1, 4:
		if [3]byte(p[1:4]) != warpClientID || p[0] == 4 && s.form[binary.LittleEndian.Uint32(p[4:])] != "usual" {
			return nil, nil
		}
		p[1], p[2], p[3] = 0, 0, 0
		return p, nil
	}
	return nil, nil // the decoys and the junk
}

func (s *warpStandIn) toClient(p []byte) []byte {
	if p[0] == 2 {
		if s.mute > 0 {
			s.mute--
			return nil
		}
		s.form[binary.LittleEndian.Uint32(p[4:])] = "usual"
		if !s.usual {
			s.form[binary.LittleEndian.Uint32(p[4:])] = hex.EncodeToString(s.tag[:])
		}
		s.refuses = false
	}
	if s.usual {
		copy(p[1:4], warpClientID[:])
	} else {
		p[0], p[7] = p[0]|0xc0, p[4]
		copy(p[1:5], s.tag[:])
	}
	s.down = append(s.down, p)
	if s.hold && p[0]&0x0f == 4 {
		return nil
	}
	return p
}

func (s *warpStandIn) set(change func()) {
	s.access.Lock()
	defer s.access.Unlock()
	change()
}

// seen returns the first five bytes of every initiation and of every data packet,
// in either format.
func (s *warpStandIn) seen() (initiations, data []string) {
	s.access.Lock()
	defer s.access.Unlock()
	for _, packet := range s.up {
		switch {
		case len(packet) == initiationSize && packet[0]&0x3f == 1:
			initiations = append(initiations, hex.EncodeToString(packet[:5]))
		case len(packet) >= 32 && packet[0]&0x3f == 4 && len(packet)%16 == 0:
			data = append(data, hex.EncodeToString(packet[:5]))
		}
	}
	return
}

func (s *warpStandIn) ports() map[uint16]bool {
	s.access.Lock()
	defer s.access.Unlock()
	ports := make(map[uint16]bool)
	for _, from := range s.from {
		ports[from.Port()] = true
	}
	return ports
}

func (s *warpStandIn) address() M.Socksaddr { return M.SocksaddrFromNet(s.socket.LocalAddr()) }

// fastRekey makes the least time between two handshakes a second.
var fastRekey = option.AmneziaWGOptions{RekeyTimeout: "1"}

type warpPair struct {
	*linkNode
	warp *warpStandIn
	log  *debugRecorder
}

func newWARPPair(t *testing.T, o nodeOptions) *warpPair {
	t.Helper()
	own, other := newKeyPair(t), newKeyPair(t)
	p := &warpPair{warp: newWARPStandIn(t, other, own.public), log: &debugRecorder{ContextLogger: log.NewNOPFactory().Logger()}}
	o.server, o.logger = p.warp.address(), p.log
	p.linkNode = newLinkNode(t, own, other.public, o)
	return p
}

func (p *warpPair) exchange(t *testing.T, within time.Duration) {
	t.Helper()
	packet := ip6Packet(testLocalIP, testRemoteIP, 100)
	p.write(t, packet)
	requirePacket(t, p.warp.received, packet, within)
	packet = ip6Packet(testRemoteIP, testLocalIP, 100)
	require.Empty(t, p.warp.device.WritePackets([][]byte{packet}))
	requirePacket(t, p.received, packet, within)
}

// The first handshake has no tag, everything after it has the one of the server;
// the session goes on from another port, a sleep and a loss of the keys keep the
// tag, and the masquerade leaves as it is.
func TestWARPProfile(t *testing.T) {
	t.Parallel()
	awg := option.AmneziaWGOptions{I1: "<b 0xc0000000010811>", Jc: 2, Jmin: 5, Jmax: 5, H1: "1", H2: "2", H3: "3", H4: "4"}
	for _, test := range []struct {
		name   string
		awg    option.AmneziaWGOptions
		detour N.Dialer
	}{
		{"socket", option.AmneziaWGOptions{}, nil},
		{"detour", option.AmneziaWGOptions{}, new(loopbackDetour)},
		{"amneziawg", awg, nil},
		{"amneziawg over detour", awg, new(loopbackDetour)},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			p := newWARPPair(t, nodeOptions{warp: true, awg: test.awg, detour: test.detour, reserved: [3]byte{1, 2, 3}})
			p.exchange(t, 5*time.Second)
			initiations, _ := p.warp.seen()
			require.Equal(t, []string{"c100000000"}, initiations)
			if test.awg.Jc != 0 {
				p.warp.access.Lock()
				require.Equal(t, []byte{0xc0, 0, 0, 0, 1, 8, 0x11}, p.warp.up[0])
				require.Len(t, p.warp.up[1], 5)
				require.Len(t, p.warp.up[2], 5)
				require.Len(t, p.warp.up[3], initiationSize)
				p.warp.access.Unlock()
			}

			// A batch: equal packets go to the kernel as one with UDP GSO.
			const count = 32
			batch := make([][]byte, count)
			for i := range batch {
				batch[i] = ip6Packet(testLocalIP, testRemoteIP, 1200)
			}
			require.Empty(t, p.device.WritePackets(batch))
			for i := range batch {
				requirePacket(t, p.warp.received, batch[i], 5*time.Second)
			}

			require.NoError(t, p.link.RebindFresh())
			p.exchange(t, 5*time.Second)
			require.Greater(t, len(p.warp.ports()), 1, "the socket kept its port")
			// Another network: a handshake goes along with the first data (SPEC 195).
			require.NoError(t, p.link.Rebind())
			p.exchange(t, 5*time.Second)
			require.Eventually(t, func() bool { initiations, _ := p.warp.seen(); return len(initiations) == 2 }, 5*time.Second, time.Millisecond)
			time.Sleep(100 * time.Millisecond)

			p.link.Suspend()
			p.link.DropSessions()
			require.NoError(t, p.link.Start())
			p.exchange(t, 5*time.Second)

			initiations, data := p.warp.seen()
			require.Len(t, initiations, 3)
			for _, head := range initiations[1:] {
				require.Equal(t, "c1046b0003", head)
			}
			require.Greater(t, len(data), count)
			for _, head := range data {
				require.Equal(t, "c4046b0003", head)
			}
		})
	}
}

// A usual answer turns the session to the usual format, and the next handshake
// asks for a tag again. On a key that WARP knows in the usual format too.
func TestWARPProfileUsualAnswer(t *testing.T) {
	t.Parallel()
	p := newWARPPair(t, nodeOptions{warp: true, awg: fastRekey, reserved: warpClientID})
	p.warp.set(func() { p.warp.usual = true })
	p.exchange(t, 5*time.Second)
	initiations, data := p.warp.seen()
	require.Equal(t, []string{"c100000000"}, initiations)
	require.NotEmpty(t, data)
	for _, head := range data {
		require.Equal(t, "044a864b", head[:8])
	}
	require.Contains(t, strings.Join(p.log.lines(), "\n"), "WARP answered without a tag")

	p.warp.set(func() { p.warp.usual, p.warp.up = false, nil })
	require.True(t, p.device.Peer(p.remote).RequestHandshake())
	require.Eventually(t, func() bool { return p.link.peers[0].format.session.Load().tagged }, 5*time.Second, time.Millisecond)
	p.warp.set(func() { p.warp.up = nil })
	p.exchange(t, 5*time.Second)
	_, data = p.warp.seen()
	require.Contains(t, data, "c4046b0003")
}

// One initiation of a rekey is lost after a change of the port: the repetition has
// the tag, the machine and the session of the server stay. Two are lost: the
// third asks for any machine.
func TestWARPProfileLostInitiation(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		lost        int
		initiations []string
		tag         warpTag
	}{
		{1, []string{"c1046b0003", "c1046b0003"}, warpTag{4, 0x6b, 0, 3}},
		{2, []string{"c1046b0003", "c1046b0003", "c100000000"}, warpTag{3, 0xb6, 0, 7}},
	} {
		t.Run(strconv.Itoa(test.lost), func(t *testing.T) {
			t.Parallel()
			p := newWARPPair(t, nodeOptions{warp: true, awg: fastRekey})
			p.exchange(t, 5*time.Second)
			require.NoError(t, p.link.RebindFresh())
			p.exchange(t, 5*time.Second)
			require.Greater(t, len(p.warp.ports()), 1, "the socket kept its port")
			p.warp.set(func() { p.warp.up, p.warp.deaf, p.warp.other = nil, test.lost, [4]byte{3, 0xb6, 0, 7} })
			before := p.link.peers[0].handshake.Load()
			require.True(t, p.device.Peer(p.remote).RequestHandshake())
			require.Eventually(t, func() bool { return p.link.peers[0].handshake.Load() != before }, 10*time.Second, time.Millisecond)
			initiations, _ := p.warp.seen()
			require.Equal(t, test.initiations, initiations)
			require.Equal(t, test.tag, p.link.peers[0].format.session.Load().tag)
			p.exchange(t, 5*time.Second)
		})
	}
}

// Without a session every repetition leaves from another port, and the count of
// the initiations with the tag goes on over them.
func TestWARPProfileFreshPorts(t *testing.T) {
	t.Parallel()
	p := newWARPPair(t, nodeOptions{warp: true, awg: fastRekey})
	p.exchange(t, 5*time.Second)
	p.link.DropSessions()
	p.warp.set(func() { p.warp.up, p.warp.from, p.warp.deaf, p.warp.other = nil, nil, 2, [4]byte{3, 0xb6, 0, 7} })
	p.exchange(t, 10*time.Second)
	initiations, _ := p.warp.seen()
	require.Equal(t, []string{"c1046b0003", "c1046b0003", "c100000000"}, initiations)
	require.Len(t, p.warp.ports(), 3)
}

// The cookie of a server under load comes in the format of WARP too.
func TestWARPProfileCookie(t *testing.T) {
	t.Parallel()
	own, other := newKeyPair(t), newKeyPair(t)
	warp := newWARPStandIn(t, other, own.public)
	warp.set(func() { warp.load = newServerUnderLoad(other.public, 0, 0, kindCookie) })
	node := newLinkNode(t, own, other.public, nodeOptions{warp: true, awg: fastRekey, server: warp.address()})
	packet := ip6Packet(testLocalIP, testRemoteIP, 100)
	node.write(t, packet)
	requirePacket(t, warp.received, packet, 10*time.Second)
	initiations, _ := warp.seen()
	require.Len(t, initiations, 2, "the cookie was not used")
	require.Len(t, warp.ports(), 1)
}

// An answer is lost: the handshake is repeated with the tag once, then without. A
// new socket in between, and the count starts again.
func TestWARPProfileLostAnswer(t *testing.T) {
	t.Parallel()
	p := newWARPPair(t, nodeOptions{warp: true, awg: fastRekey})
	p.exchange(t, 5*time.Second)
	lose := func(answers int, meanwhile func()) (initiations []string) {
		p.warp.set(func() { p.warp.up, p.warp.mute = nil, answers })
		before := p.link.peers[0].handshake.Load()
		require.True(t, p.device.Peer(p.remote).RequestHandshake())
		if meanwhile != nil {
			require.Eventually(t, func() bool { initiations, _ := p.warp.seen(); return len(initiations) == 1 }, 5*time.Second, time.Millisecond)
			meanwhile()
		}
		require.Eventually(t, func() bool { return p.link.peers[0].handshake.Load() != before }, 10*time.Second, time.Millisecond)
		initiations, _ = p.warp.seen()
		return
	}
	require.Equal(t, []string{"c1046b0003", "c1046b0003", "c100000000"}, lose(2, nil))
	require.Equal(t, []string{"c1046b0003", "c1046b0003", "c1046b0003"}, lose(2, func() { require.NoError(t, p.link.Rebind()) }))
	p.exchange(t, 5*time.Second)
}

// Another machine refuses the session: a handshake with the tag there is, and the
// new tag from its answer.
func TestWARPProfileRefusal(t *testing.T) {
	t.Parallel()
	p := newWARPPair(t, nodeOptions{warp: true, awg: fastRekey})
	p.exchange(t, 5*time.Second)
	p.warp.set(func() { p.warp.up, p.warp.refuses, p.warp.tag = nil, true, [4]byte{3, 0xb6, 0, 7} })
	p.write(t, ip6Packet(testLocalIP, testRemoteIP, 1))
	require.Eventually(t, func() bool {
		return p.link.peers[0].format.session.Load().tag == warpTag{3, 0xb6, 0, 7}
	}, 5*time.Second, time.Millisecond)
	initiations, _ := p.warp.seen()
	require.Equal(t, []string{"c1046b0003"}, initiations)
	require.Contains(t, strings.Join(p.log.lines(), "\n"), "WARP refused the session")
	p.exchange(t, 5*time.Second)
	_, data := p.warp.seen()
	require.Equal(t, "c403b60007", data[len(data)-1])
}

type noAddressEndpoint struct{ wg.Endpoint }

func (noAddressEndpoint) Authenticated(wg.Source) {}

func (e noAddressEndpoint) SendHandshake(packets []*buf.Buffer) error {
	return e.Endpoint.(handshakeSender).SendHandshake(packets)
}

// A forged answer changes nothing, alone and ahead of a genuine data packet.
func TestWARPProfileForgedAnswer(t *testing.T) {
	t.Parallel()
	p := newWARPPair(t, nodeOptions{warp: true})
	peer := p.link.peers[0]
	peer.inner = noAddressEndpoint{peer.inner} // the datagrams below come from no socket
	p.exchange(t, 5*time.Second)
	session := peer.format.session.Load()
	p.warp.set(func() { p.warp.hold, p.warp.down = true, nil })
	packet := ip6Packet(testRemoteIP, testLocalIP, 100)
	require.Empty(t, p.warp.device.WritePackets([][]byte{packet}))
	var genuine []byte
	require.Eventually(t, func() bool {
		p.warp.access.Lock()
		defer p.warp.access.Unlock()
		for _, datagram := range p.warp.down {
			if len(datagram) > 128 {
				genuine = bytes.Clone(datagram)
			}
		}
		return genuine != nil
	}, 5*time.Second, time.Millisecond)
	source := &replySource{address: p.warp.address().AddrPort()}
	forged := func(first byte) wg.Datagram {
		answer := make([]byte, responseSize)
		answer[0] = first
		copy(answer[1:5], []byte{6, 6, 6, 6})
		copy(answer[5:8], genuine[5:8]) // the number of our session, on the wire for all to see
		copy(answer[8:12], []byte{genuine[7], genuine[5], genuine[6], 0})
		return wg.Datagram{Source: source, Buffer: buf.As(answer)}
	}
	(*linkDevice)(p.link).Receive([]wg.Datagram{forged(0xc2), forged(2), forged(0xc2), {Source: source, Buffer: buf.As(genuine)}})
	requirePacket(t, p.received, packet, 5*time.Second)
	require.Same(t, session, peer.format.session.Load())
	p.warp.set(func() { p.warp.hold = false })
	p.exchange(t, 5*time.Second)
}

// Without the profile an answer in the format of the official client is dropped,
// and the handshake is repeated (ALGORITHM §6).
func TestWARPFormatWithoutProfile(t *testing.T) {
	t.Parallel()
	p := newWARPPair(t, nodeOptions{awg: fastRekey, reserved: warpClientID})
	p.write(t, ip6Packet(testLocalIP, testRemoteIP, 1))
	require.Eventually(t, func() bool {
		p.warp.access.Lock()
		defer p.warp.access.Unlock()
		return len(p.warp.down) == 1
	}, 5*time.Second, time.Millisecond)
	p.warp.set(func() { p.warp.usual = true })
	select {
	case <-p.warp.received:
	case <-time.After(5 * time.Second):
		t.Fatal("no session")
	}
	initiations, data := p.warp.seen()
	require.Len(t, initiations, 2)
	for _, head := range append(initiations, data...) {
		require.Equal(t, "4a864b", head[2:8])
	}
	require.Nil(t, p.link.peers[0].format)
}
