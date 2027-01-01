//go:build with_awg

package wireguard

// The AmneziaWG layer against our wireguard-go fork, the implementation the
// 1.14 line ships and the servers in the field are known to work with (SPEC
// 155). Everything runs over real UDP on the loopback, through a relay that
// records the datagrams.

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	wg "github.com/sagernet/sing-wireguard"
	"github.com/sagernet/sing-wireguard/udp"
	"github.com/sagernet/sing/common/buf"
	F "github.com/sagernet/sing/common/format"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/wireguard-go/conn"
	"github.com/sagernet/wireguard-go/device"
	"github.com/sagernet/wireguard-go/tun"

	"github.com/stretchr/testify/require"
)

var (
	testLocalIP  = netip.MustParseAddr("fd00::1")
	testRemoteIP = netip.MustParseAddr("fd00::2")
	loopback4    = netip.MustParseAddr("127.0.0.1")
)

// referenceLines renders the options as the uapi of the reference.
func referenceLines(t *testing.T, o option.AmneziaWGOptions) string {
	t.Helper()
	var b strings.Builder
	line := func(key string, value any, isSet bool) {
		if isSet {
			b.WriteString(F.ToString(key, "=", value, "\n"))
		}
	}
	for key, value := range map[string]uint32{
		"jc": o.Jc, "jmin": o.Jmin, "jmax": o.Jmax, "s1": o.S1, "s2": o.S2, "s3": o.S3, "s4": o.S4,
	} {
		line(key, value, value != 0)
	}
	for key, value := range map[string]option.AWGRange{
		"h1": o.H1, "h2": o.H2, "h3": o.H3, "h4": o.H4,
		"content_padding_addition": o.ContentPaddingAddition,
		"rekey_after_time":         o.RekeyAfterTime,
		"rekey_timeout":            o.RekeyTimeout,
		"reject_after_time":        o.RejectAfterTime,
		"keepalive_timeout":        o.KeepaliveTimeout,
		"max_handshake_attempts":   o.MaxHandshakeAttempts,
	} {
		spec, err := value.Spec()
		require.NoError(t, err)
		line(key, spec, spec != "")
	}
	for key, value := range map[string]string{"i1": o.I1, "i2": o.I2, "i3": o.I3, "i4": o.I4, "i5": o.I5} {
		line(key, value, value != "")
	}
	if o.HeaderProtectionKey != "" {
		key, err := base64.StdEncoding.DecodeString(o.HeaderProtectionKey)
		require.NoError(t, err)
		line("header_protection_key", hex.EncodeToString(key), true)
	}
	line("random_trailers", 1, o.RandomTrailers)
	line("disable_cookies", 1, o.DisableCookies)
	return b.String()
}

type keyPair struct {
	private, public [32]byte
}

func newKeyPair(t *testing.T) keyPair {
	t.Helper()
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	return keyPair{[32]byte(key.Bytes()), [32]byte(key.PublicKey().Bytes())}
}

func ip6Packet(source, destination netip.Addr, size int) []byte {
	packet := make([]byte, 40+size)
	packet[0], packet[6], packet[7] = 0x60, 253, 64
	binary.BigEndian.PutUint16(packet[4:], uint16(size))
	copy(packet[8:], source.AsSlice())
	copy(packet[24:], destination.AsSlice())
	rand.Read(packet[40:])
	return packet
}

// referencePeer is the wireguard-go fork on a loopback socket.
type referencePeer struct {
	device   *device.Device
	peer     *device.Peer
	port     uint16
	received chan []byte
}

func newReferencePeer(t *testing.T, own keyPair, remote [32]byte, o option.AmneziaWGOptions) *referencePeer {
	t.Helper()
	r := &referencePeer{received: make(chan []byte, 256)}
	bind := &referenceBind{Bind: conn.NewStdNetBind(nil)}
	r.device = device.NewDevice(t.Context(), &referenceTUN{events: make(chan tun.Event), received: r.received}, bind,
		device.NewLogger(device.LogLevelError, "reference: "), 1)
	t.Cleanup(r.device.Close)
	require.NoError(t, r.device.IpcSet("private_key="+hex.EncodeToString(own.private[:])+"\n"+referenceLines(t, o)+
		"public_key="+hex.EncodeToString(remote[:])+"\nallowed_ip="+testLocalIP.String()+"/128\n"))
	require.NoError(t, r.device.Up())
	r.peer = r.device.LookupPeer(remote)
	r.port = bind.port
	return r
}

type referenceBind struct {
	conn.Bind
	port uint16
}

func (b *referenceBind) Open(port uint16) ([]conn.ReceiveFunc, uint16, error) {
	receivers, bound, err := b.Bind.Open(port)
	b.port = bound
	return receivers, bound, err
}

type referenceTUN struct {
	events   chan tun.Event
	received chan []byte
}

func (d *referenceTUN) File() *os.File           { return nil }
func (d *referenceTUN) Name() (string, error)    { return "reference", nil }
func (d *referenceTUN) MTU() (int, error)        { return 1280, nil }
func (d *referenceTUN) BatchSize() int           { return 1 }
func (d *referenceTUN) Events() <-chan tun.Event { return d.events }

func (d *referenceTUN) Read([]byte, []tun.ReadPacket) (int, error) {
	<-d.events
	return 0, os.ErrClosed
}

func (d *referenceTUN) Write(packets [][]byte, offset int) (int, error) {
	for _, packet := range packets {
		d.received <- bytes.Clone(packet[offset:])
	}
	return len(packets), nil
}

func (d *referenceTUN) Close() error {
	close(d.events)
	return nil
}

// linkNode is the module with our link, as the endpoint puts them together.
type linkNode struct {
	device   *wg.Device[struct{}]
	link     *Link
	remote   [32]byte
	received chan []byte
}

type nodeOptions struct {
	awg       option.AmneziaWGOptions
	server    M.Socksaddr
	port      uint16
	reserved  [3]byte
	detour    N.Dialer
	keepalive time.Duration
	context   context.Context
	// warpNeighbour adds a peer with reserved bytes at another address.
	warpNeighbour bool
	// neighbour adds a peer without them, at 192.0.2.3:2408.
	neighbour bool
	// second is one more peer, at a server of its own.
	second *secondPeer
	logger log.ContextLogger
	warp   bool // profile: cloudflare
	// lookup, if set, resolves the name of the server; ipv4First is LinkOptions.IPv4First.
	lookup    func(context.Context, string) ([]netip.Addr, error)
	ipv4First func() bool
	carrier   func() *Link // LinkOptions.Carrier
}

type secondPeer struct {
	publicKey [32]byte
	server    M.Socksaddr
}

func newLinkNode(t *testing.T, own keyPair, remote [32]byte, o nodeOptions) *linkNode {
	t.Helper()
	logger := o.logger
	if logger == nil {
		logger = log.NewNOPFactory().Logger()
	}
	layer, err := NewAmneziaWG(o.awg, logger)
	require.NoError(t, err)
	n := &linkNode{remote: remote, received: make(chan []byte, 256)}
	const mtu = 1280
	options := wg.Options[struct{}]{
		Logger: logger, PrivateKey: own.private, MTU: mtu, Workers: 2,
		WriteInbound: func(_ *wg.Peer[struct{}], packets []*buf.Buffer) error {
			for _, packet := range packets {
				n.received <- bytes.Clone(packet.Bytes())
				packet.Release()
			}
			return nil
		},
	}
	ApplyOptions(&options, layer, func() *Link { return n.link })
	ApplyWARPFormat(&options, o.warp)
	n.device, err = wg.NewDevice(options)
	require.NoError(t, err)
	if o.context == nil {
		o.context = t.Context()
	}
	if o.lookup == nil {
		o.lookup = func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{loopback4}, nil }
	}
	n.link = NewLink(n.device, mtu, LinkOptions{
		Context: o.context, Logger: logger, Tag: "awg", AmneziaWG: layer, Port: o.port, Detour: o.detour, WARP: o.warp,
		IPv4First: o.ipv4First, Carrier: o.carrier,
		UDP: udp.Options{Logger: logger, Lookup: o.lookup},
	})
	t.Cleanup(func() {
		if !n.link.heal.closed.Load() { // the module closes once
			n.link.Close()
		}
	})
	peers := []wg.PeerOptions{{
		PublicKey:           remote,
		AllowedIPs:          []netip.Prefix{netip.PrefixFrom(testRemoteIP, 128)},
		Endpoint:            n.link.Endpoint(remote, o.server, o.reserved),
		OnSession:           n.link.OnSession(remote),
		PersistentKeepalive: o.keepalive,
	}}
	if o.warpNeighbour {
		neighbour := newKeyPair(t).public
		peers = append(peers, wg.PeerOptions{
			PublicKey: neighbour,
			Endpoint:  n.link.Endpoint(neighbour, M.ParseSocksaddr("192.0.2.1:2408"), [3]byte{1, 2, 3}),
		})
	}
	if o.neighbour {
		neighbour := newKeyPair(t).public
		peers = append(peers, wg.PeerOptions{
			PublicKey: neighbour,
			Endpoint:  n.link.Endpoint(neighbour, M.ParseSocksaddr("192.0.2.3:2408"), [3]byte{}),
		})
	}
	if o.second != nil {
		peers = append(peers, wg.PeerOptions{
			PublicKey: o.second.publicKey,
			Endpoint:  n.link.Endpoint(o.second.publicKey, o.second.server, [3]byte{}),
			OnSession: n.link.OnSession(o.second.publicKey),
		})
	}
	require.NoError(t, n.device.SetPeers(peers, nil))
	require.NoError(t, n.link.Start())
	return n
}

func (n *linkNode) write(t *testing.T, packet []byte) {
	t.Helper()
	require.Empty(t, n.device.WritePackets([][]byte{packet}))
}

func requirePacket(t *testing.T, received <-chan []byte, want []byte, within time.Duration) {
	t.Helper()
	select {
	case got := <-received:
		require.Equal(t, want, got)
	case <-time.After(within):
		t.Fatal("the packet did not arrive")
	}
}

// serverUnderLoad answers an initiation without the cookie of its sender, the
// port included, with a cookie. The packets are in the form of the wire, options
// tell the paddings and the type of the answer.
type serverUnderLoad struct {
	checker  device.CookieChecker
	s1, s3   int
	wireType uint32
	replies  int
}

func newServerUnderLoad(server [32]byte, s1, s3 int, wireType uint32) *serverUnderLoad {
	s := &serverUnderLoad{s1: s1, s3: s3, wireType: wireType}
	s.checker.Init(device.NoisePublicKey(server))
	return s
}

func (s *serverUnderLoad) reply(packet []byte, source netip.AddrPort) []byte {
	if s == nil || len(packet) != s.s1+initiationSize {
		return nil
	}
	message := packet[s.s1:]
	address, _ := source.MarshalBinary()
	if !s.checker.CheckMAC1(message) || s.checker.CheckMAC2(message, address) {
		return nil
	}
	reply, err := s.checker.CreateReply(message, binary.LittleEndian.Uint32(message[4:]), address, s.wireType)
	if err != nil {
		return nil
	}
	s.replies++
	var b bytes.Buffer
	b.Write(make([]byte, s.s3))
	binary.Write(&b, binary.LittleEndian, reply)
	return b.Bytes()
}

// udpRelay stands between the two and records what passes, by direction.
type udpRelay struct {
	socket *net.UDPConn
	access sync.Mutex
	client netip.AddrPort
	up     [][]byte
	down   [][]byte
	// from are the ports up came from; whatever comes from the first deafTo of
	// them is lost.
	from   []uint16
	deafTo int
	// load, if set, asks for a cookie ahead of every handshake.
	load *serverUnderLoad
	// reserved are put into the answers, as WARP does.
	reserved atomic.Pointer[[3]byte]
	// answers, if set, is the socket the answers leave from.
	answers atomic.Pointer[net.UDPConn]
}

func newUDPRelay(t *testing.T, serverPort uint16) *udpRelay {
	t.Helper()
	socket, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(loopback4, 0)))
	require.NoError(t, err)
	t.Cleanup(func() { socket.Close() })
	r := &udpRelay{socket: socket}
	server := netip.AddrPortFrom(loopback4, serverPort)
	go func() {
		buffer := make([]byte, 65536)
		for {
			count, source, err := socket.ReadFromUDPAddrPort(buffer)
			if err != nil {
				return
			}
			source = netip.AddrPortFrom(source.Addr().Unmap(), source.Port())
			packet := bytes.Clone(buffer[:count])
			r.access.Lock()
			destination, from := server, socket
			if source == server {
				if answers := r.answers.Load(); answers != nil {
					from = answers
				}
				if reserved := r.reserved.Load(); reserved != nil {
					copy(packet[1:4], reserved[:])
				}
				r.down = append(r.down, packet)
				destination = r.client
			} else {
				r.up = append(r.up, bytes.Clone(packet))
				if r.reserved.Load() != nil && packet[0] <= kindTransport {
					clear(packet[1:4])
				}
				r.from = append(r.from, source.Port())
				if distinct := slices.Compact(slices.Clone(r.from)); len(distinct) <= r.deafTo {
					r.access.Unlock()
					continue
				}
				if reply := r.load.reply(packet, source); reply != nil {
					r.access.Unlock()
					socket.WriteToUDPAddrPort(reply, source)
					continue
				}
				r.client = source
			}
			r.access.Unlock()
			if destination.IsValid() {
				from.WriteToUDPAddrPort(packet, destination)
			}
		}
	}()
	return r
}

func (r *udpRelay) address() M.Socksaddr {
	return M.SocksaddrFromNet(r.socket.LocalAddr())
}

func (r *udpRelay) set(change func()) {
	r.access.Lock()
	defer r.access.Unlock()
	change()
}

func (r *udpRelay) sent() (up, down [][]byte) {
	r.access.Lock()
	defer r.access.Unlock()
	return append([][]byte(nil), r.up...), append([][]byte(nil), r.down...)
}

const testHeaderKey = "x3za0H7DznSii2eF/MOPWzlQp5sQeV7vjuJgRBvIpds="

var awgProfiles = map[string]option.AmneziaWGOptions{
	"plain": {},
	"junk and templates": {
		Jc: 5, Jmin: 1, Jmax: 50,
		I1: "<b 0xc0ff00><r 20><t>", I2: "<rc 7><rd 9>", I3: "<b 0x01>",
	},
	"awg 1.0, single headers": {Jc: 3, Jmin: 40, Jmax: 70, S1: 86, S2: 574, H1: "1", H2: "2", H3: "3", H4: "4"},
	"awg 2.0, ranged headers": {
		Jc: 4, Jmin: 10, Jmax: 50, S1: 28, S2: 121, S3: 25, S4: 9,
		H1: "43613244-384550127", H2: "826869626-2105069164", H3: "2124774725-2141151992", H4: "2144594503-2146278491",
	},
	"ranged headers without padding": {
		H1: "43613244-384550127", H2: "826869626-2105069164", H3: "2124774725-2141151992", H4: "2144594503-2146278491",
	},
	"headers in another order": {S1: 1, S2: 2, S3: 3, S4: 3, H1: "4", H2: "3", H3: "2", H4: "1"},
	"headers with the top bit": {S1: 15, S4: 12, H1: "4000000000-4100000000", H2: "3000000000", H3: "2900000000", H4: "4200000000-4294967295"},
	"awg 3.0, header protection": {
		S1: 55, S2: 42, S3: 40, S4: 12, HeaderProtectionKey: testHeaderKey,
	},
	"awg 3.0, content padding": {S4: 20, ContentPaddingAddition: "10-100"},
	"awg 3.1, trailers":        {S1: 10, S2: 11, S3: 12, S4: 13, RandomTrailers: true, H4: "5-900000000"},
	"awg 3.1, a live export": {
		Jc: 4, Jmin: 10, Jmax: 50, S1: 55, S2: 42, S3: 40, S4: 12, H1: "1", H2: "2", H3: "3", H4: "4",
		HeaderProtectionKey: testHeaderKey, ContentPaddingAddition: "10-100",
		RekeyAfterTime: "100-120", RekeyTimeout: "3-7", RejectAfterTime: "150-180",
		KeepaliveTimeout: "5-15", MaxHandshakeAttempts: "15-20",
		RandomTrailers: true, DisableCookies: true,
	},
}

// Packets of many sizes both ways, with either side starting the handshake.
func TestAWGAgainstReference(t *testing.T) {
	t.Parallel()
	for name, profile := range awgProfiles {
		for _, referenceFirst := range []bool{false, true} {
			t.Run(F.ToString(name, ", reference first ", referenceFirst), func(t *testing.T) {
				t.Parallel()
				own, other := newKeyPair(t), newKeyPair(t)
				reference := newReferencePeer(t, other, own.public, profile)
				options := nodeOptions{awg: profile}
				if referenceFirst {
					options.port = freeUDPPort(t)
					reference.peer.SetEndpointFromPacket(&conn.StdNetEndpoint{AddrPort: netip.AddrPortFrom(loopback4, options.port)})
				} else {
					options.server = M.SocksaddrFrom(loopback4, reference.port)
				}
				node := newLinkNode(t, own, other.public, options)
				upload := func(size int) {
					packet := ip6Packet(testLocalIP, testRemoteIP, size)
					node.write(t, packet)
					requirePacket(t, reference.received, packet, 10*time.Second)
				}
				download := func(size int) {
					packet := ip6Packet(testRemoteIP, testLocalIP, size)
					reference.peer.WritePackets([][]byte{packet})
					requirePacket(t, node.received, packet, 10*time.Second)
				}
				if referenceFirst {
					download(17)
				}
				// Among them the sizes a data packet shares with the handshake
				// messages under a wide H4 (SPEC 081).
				for size := 0; size <= 1240; size += 31 {
					upload(size)
					download(size)
				}
				status := node.link.PeerStatuses()
				require.Len(t, status, 1)
				require.False(t, status[0].LastHandshake.IsZero())
				require.Equal(t, netip.AddrPortFrom(loopback4, reference.port).String(), status[0].Endpoint, "learned from the peer when it starts")
				require.Greater(t, status[0].RxBytes, uint64(20000))
				require.Greater(t, status[0].TxBytes, uint64(20000))
			})
		}
	}
}

// A range of headers may contain 0, which the old core took as any other number.
func TestAWGHeaderZero(t *testing.T) {
	t.Parallel()
	profile := option.AmneziaWGOptions{H1: "0-1", H2: "2", H3: "3", H4: "4"}
	for i := range 12 { // each of them picks 0 or 1
		own, other := newKeyPair(t), newKeyPair(t)
		reference := newReferencePeer(t, other, own.public, profile)
		port := freeUDPPort(t)
		reference.peer.SetEndpointFromPacket(&conn.StdNetEndpoint{AddrPort: netip.AddrPortFrom(loopback4, port)})
		node := newLinkNode(t, own, other.public, nodeOptions{awg: profile, port: port})
		packet := ip6Packet(testRemoteIP, testLocalIP, i)
		reference.peer.WritePackets([][]byte{packet})
		requirePacket(t, node.received, packet, 4500*time.Millisecond) // a retry comes after 5 seconds
	}
}

// A wrong header must not pass, or the test above proves nothing.
func TestAWGHeaderMismatch(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(o *option.AmneziaWGOptions){
		"h1":  func(o *option.AmneziaWGOptions) { o.H1 = "7" },
		"s2":  func(o *option.AmneziaWGOptions) { o.S2++ },
		"key": func(o *option.AmneziaWGOptions) { o.HeaderProtectionKey = "" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			profile := awgProfiles["awg 3.0, header protection"]
			own, other := newKeyPair(t), newKeyPair(t)
			reference := newReferencePeer(t, other, own.public, profile)
			change(&profile)
			node := newLinkNode(t, own, other.public, nodeOptions{awg: profile, server: M.SocksaddrFrom(loopback4, reference.port)})
			node.write(t, ip6Packet(testLocalIP, testRemoteIP, 10))
			select {
			case <-reference.received:
				t.Fatal("a packet passed with other parameters")
			case <-time.After(time.Second):
			}
		})
	}
}

// What is on the wire of a handshake: the templates, the junk and the padded
// initiation, each a datagram of its own and in this order.
func TestAWGHandshakeOnTheWire(t *testing.T) {
	t.Parallel()
	profile := option.AmneziaWGOptions{
		Jc: 6, Jmin: 30, Jmax: 40, S1: 33, S2: 44, H1: "1000-2000",
		I1: "<b 0xc0ff00><r 20>", I3: "<rd 9>", I5: "<t>",
	}
	own, other := newKeyPair(t), newKeyPair(t)
	reference := newReferencePeer(t, other, own.public, profile)
	relay := newUDPRelay(t, reference.port)
	node := newLinkNode(t, own, other.public, nodeOptions{awg: profile, server: relay.address()})
	packet := ip6Packet(testLocalIP, testRemoteIP, 5)
	before := time.Now().Unix()
	node.write(t, packet)
	requirePacket(t, reference.received, packet, 5*time.Second)
	up, down := relay.sent()
	require.GreaterOrEqual(t, len(up), 3+6+1+1)
	require.Len(t, up[0], 23)
	require.Equal(t, []byte{0xc0, 0xff, 0x00}, up[0][:3])
	require.Regexp(t, `^\d{9}$`, string(up[1]))
	require.InDelta(t, before, binary.BigEndian.Uint32(up[2]), 2)
	for _, junk := range up[3:9] {
		require.True(t, 30 <= len(junk) && len(junk) <= 40, "junk of %d bytes", len(junk))
	}
	require.Len(t, up[9], 33+initiationSize)
	header := binary.LittleEndian.Uint32(up[9][33:])
	require.True(t, 1000 <= header && header <= 2000)
	require.Len(t, down[0], 44+responseSize)
}

// Under load both sides demand a cookie before they answer. The MACs and the
// cookie cover the type word of the wire, so this passes only when the layer
// and the module agree on it (H1, H3 and S3 in use).
func TestAWGCookies(t *testing.T) {
	t.Parallel()
	profile := option.AmneziaWGOptions{
		S1: 20, S2: 21, S3: 22, S4: 23, H1: "10-20", H2: "30-40", H3: "50-60", H4: "70-80",
		RekeyTimeout: "1", HeaderProtectionKey: testHeaderKey,
	}
	for _, floodReference := range []bool{true, false} {
		t.Run(F.ToString("reference under load ", floodReference), func(t *testing.T) {
			t.Parallel()
			own, other := newKeyPair(t), newKeyPair(t)
			reference := newReferencePeer(t, other, own.public, profile)
			port := freeUDPPort(t)
			// Bursts over an eighth of the queue, which is load to both, and well
			// under the whole of it, which would drop the handshake under test.
			flooded, burst := port, 60
			if floodReference {
				flooded, burst = reference.port, 400
			}
			// The flood is an initiation with a valid MAC for the side under load,
			// from a key it does not know: it costs a cookie, and never starts a
			// session of its own in between. A relay that leads nowhere records it.
			relay := newUDPRelay(t, freeUDPPort(t))
			loaded := own
			if floodReference {
				loaded = other
			}
			stranger := newLinkNode(t, newKeyPair(t), loaded.public, nodeOptions{awg: profile, server: relay.address()})
			stranger.write(t, ip6Packet(testLocalIP, testRemoteIP, 1))
			options := nodeOptions{awg: profile, port: port}
			if floodReference {
				options = nodeOptions{awg: profile, server: M.SocksaddrFrom(loopback4, reference.port)}
			}
			node := newLinkNode(t, own, other.public, options)
			initiator := func() []byte {
				up, _ := relay.sent()
				for _, packet := range up {
					if len(packet) == 20+initiationSize {
						return packet
					}
				}
				return nil
			}
			require.Eventually(t, func() bool { return initiator() != nil }, 5*time.Second, 10*time.Millisecond)
			initiation := initiator()

			socket, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(netip.AddrPortFrom(loopback4, flooded)))
			require.NoError(t, err)
			cookies := make(chan struct{}, 1)
			go func() {
				buffer := make([]byte, 2048)
				for {
					count, err := socket.Read(buffer)
					if err != nil {
						return
					}
					if count == 22+cookieReplySize {
						select {
						case cookies <- struct{}{}:
						default:
						}
					}
				}
			}()
			stop := make(chan struct{})
			var flood sync.WaitGroup
			flood.Go(func() {
				for {
					select {
					case <-stop:
						return
					default:
						for range burst {
							socket.Write(initiation)
						}
						// The load is remembered for a second. In between the queue
						// is empty, on a slow machine too.
						time.Sleep(300 * time.Millisecond)
					}
				}
			})
			defer func() { close(stop); flood.Wait(); socket.Close() }()
			select {
			case <-cookies:
			case <-time.After(5 * time.Second):
				t.Fatal("the side under load sends no cookies")
			}

			// A handshake against the loaded side, while the flood goes on.
			if floodReference {
				packet := ip6Packet(testLocalIP, testRemoteIP, 77)
				node.write(t, packet)
				requirePacket(t, reference.received, packet, 15*time.Second)
			} else {
				reference.peer.SetEndpointFromPacket(&conn.StdNetEndpoint{AddrPort: netip.AddrPortFrom(loopback4, port)})
				packet := ip6Packet(testRemoteIP, testLocalIP, 1)
				reference.peer.WritePackets([][]byte{packet})
				requirePacket(t, node.received, packet, 15*time.Second)
			}
		})
	}
}

// Every initiation gets a trailer of its own length, within the path window.
func TestAWGTrailersVary(t *testing.T) {
	t.Parallel()
	profile := option.AmneziaWGOptions{S1: 12, S2: 12, S3: 12, S4: 12, RandomTrailers: true, HeaderProtectionKey: testHeaderKey, RekeyTimeout: "1"}
	own, other := newKeyPair(t), newKeyPair(t)
	relay := newUDPRelay(t, freeUDPPort(t)) // nobody answers
	node := newLinkNode(t, own, other.public, nodeOptions{awg: profile, server: relay.address()})
	node.write(t, ip6Packet(testLocalIP, testRemoteIP, 1))
	sizes := make(map[int]bool)
	require.Eventually(t, func() bool {
		up, _ := relay.sent()
		for _, packet := range up {
			require.GreaterOrEqual(t, len(packet), 12+initiationSize)
			require.LessOrEqual(t, len(packet), defaultPathWindow)
			sizes[len(packet)] = true
		}
		return len(up) >= 4
	}, 10*time.Second, 20*time.Millisecond)
	require.Greater(t, len(sizes), 1, "every initiation has the same length")
}

var nextUDPPort atomic.Uint32

// freeUDPPort looks below the ports the systems hand out by themselves, or
// another socket of the tests may get the port in between.
func freeUDPPort(t *testing.T) uint16 {
	t.Helper()
	nextUDPPort.CompareAndSwap(0, uint32(os.Getpid()))
	for range 1000 {
		port := uint16(20000 + nextUDPPort.Add(1)%10000)
		socket, err := net.ListenUDP("udp", &net.UDPAddr{Port: int(port)})
		if err == nil {
			socket.Close()
			return port
		}
	}
	t.Fatal("no free UDP port")
	return 0
}
