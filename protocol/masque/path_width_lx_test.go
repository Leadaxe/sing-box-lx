//go:build with_quic

package masque

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-tun/gtcpip/checksum"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

const (
	widePathLineLx = "path carries full-size packets, new TCP connections over IPv6 use them"
	narrowMSSLx    = 1087
	warpNodeLx     = `, "protocol": "cf-connect-ip", "disable_capsule_context_id": true`
)

// widthJournal counts the lines of S8.
type widthJournal struct {
	log.ContextLogger
	lines atomic.Int64
}

func (j *widthJournal) Debug(args ...any) {
	if F.ToString(args...) == widePathLineLx {
		j.lines.Add(1)
	}
}

// chanConn is a socket whose datagrams are written by the test.
type chanConn struct {
	net.Conn
	sizes chan int
}

func (c *chanConn) Read(p []byte) (int, error) {
	size, isOpen := <-c.sizes
	if !isOpen {
		return 0, net.ErrClosed
	}
	return min(size, len(p)), nil
}

func (c *chanConn) Close() error { return nil }

type chanDialer struct{ N.Dialer }

func (chanDialer) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return &chanConn{sizes: make(chan int, 1)}, nil
}

// M4, S2, S3, S8 on the sockets alone: the second datagram from 1333 bytes
// makes a socket wide until its end, and the sign is that of the last opened
// socket still open.
func TestPathWidthSockets(t *testing.T) {
	t.Parallel()
	journal := &widthJournal{ContextLogger: log.NewNOPFactory().Logger()}
	dialer, wide := newPathWidthLx(journal, "cf-connect-ip", chanDialer{})
	open := func() net.Conn {
		conn, err := dialer.DialContext(t.Context(), N.NetworkUDP, M.Socksaddr{})
		require.NoError(t, err)
		return conn
	}
	receive := func(conn net.Conn, sizes ...int) {
		for _, size := range sizes {
			conn.(*pathWidthConnLx).Conn.(*chanConn).sizes <- size
			n, err := conn.Read(make([]byte, 1452))
			require.NoError(t, err)
			require.Equal(t, min(size, 1452), n)
		}
	}
	require.False(t, wide.Load(), "no socket")
	first := open()
	receive(first, 1200, 1332, 1332, 1332, 1333)
	require.False(t, wide.Load(), "one large datagram")
	receive(first, 100)
	require.False(t, wide.Load())
	receive(first, 1333)
	require.True(t, wide.Load())
	receive(first, 1200, 1452, 1452, 1500)
	require.True(t, wide.Load(), "wide until its end")
	require.Equal(t, int64(1), journal.lines.Load())

	second := open()
	require.False(t, wide.Load(), "a new connection is narrow")
	receive(first, 1452, 1452)
	require.False(t, wide.Load(), "the old one no longer counts")
	receive(second, 1452)
	third := open()
	receive(second, 1452)
	require.False(t, wide.Load(), "the last opened is narrow")
	require.Equal(t, int64(1), journal.lines.Load(), "the sign in force has not changed")
	require.NoError(t, third.Close())
	require.True(t, wide.Load(), "the last of those still open is wide")
	require.Equal(t, int64(1), journal.lines.Load(), "an old socket back in force is no news")
	require.NoError(t, first.Close())
	require.True(t, wide.Load())
	require.NoError(t, second.Close())
	require.False(t, wide.Load(), "no open socket")
	require.NoError(t, second.Close())
	receive(third, 1452, 1452)
	require.False(t, wide.Load())
	require.Equal(t, int64(1), journal.lines.Load(), "a closed socket has nothing to say")
	require.Empty(t, dialer.(*pathWidthLx).sockets)
	older, newer := open(), open()
	receive(newer, 1452, 1452)
	require.True(t, wide.Load())
	require.Equal(t, int64(2), journal.lines.Load())
	receive(older, 1452, 1452)
	require.Equal(t, int64(2), journal.lines.Load(), "the sign was wide already")
}

// The wrapper is the only way to read the socket: quic-go and sing find no
// descriptor and no upstream under it. TCP and other protocols are not wrapped.
func TestPathWidthHidesTheSocket(t *testing.T) {
	t.Parallel()
	listener, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	server := M.SocksaddrFromNet(listener.LocalAddr())
	dialer, _ := newPathWidthLx(logger.NOP(), "cf-connect-ip", N.SystemDialer)
	conn, err := dialer.DialContext(t.Context(), N.NetworkUDP, server)
	require.NoError(t, err)
	defer conn.Close()
	_, isSyscallConn := conn.(syscall.Conn)
	require.False(t, isSyscallConn)
	_, isUDPConn := common.Cast[*net.UDPConn](conn)
	require.False(t, isUDPConn)
	_, isExtended := conn.(N.ExtendedReader)
	require.False(t, isExtended)

	tcpListener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer tcpListener.Close()
	tcpConn, err := dialer.DialContext(t.Context(), N.NetworkTCP, M.SocksaddrFromNet(tcpListener.Addr()))
	require.NoError(t, err)
	defer tcpConn.Close()
	require.IsType(t, (*net.TCPConn)(nil), tcpConn)

	same, wide := newPathWidthLx(logger.NOP(), "connect-ip", N.SystemDialer)
	require.Equal(t, N.SystemDialer, same)
	require.Nil(t, wide)
}

// widthRelay is the path between the endpoint and the HTTP/3 server. Like the
// relay of the board stand it limits the datagrams towards the client alone.
type widthRelay struct {
	conn    *net.UDPConn
	server  *net.UDPAddr
	largest atomic.Int64 // UDP payload that gets through to the client
	lost    atomic.Int64 // the largest one that did not

	access  sync.Mutex
	clients map[netip.AddrPort]*net.UDPConn
	last    netip.AddrPort
}

func newWidthRelay(t *testing.T, server M.Socksaddr, path int) *widthRelay {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	relay := &widthRelay{conn: conn, server: server.UDPAddr(), clients: make(map[netip.AddrPort]*net.UDPConn)}
	relay.largest.Store(int64(path - 28))
	t.Cleanup(relay.close)
	go relay.loopUp()
	return relay
}

func (r *widthRelay) close() {
	r.conn.Close()
	r.access.Lock()
	defer r.access.Unlock()
	for _, upstream := range r.clients {
		upstream.Close()
	}
}

func (r *widthRelay) loopUp() {
	packet := make([]byte, 2048)
	for {
		n, client, err := r.conn.ReadFromUDPAddrPort(packet)
		if err != nil {
			return
		}
		r.access.Lock()
		upstream := r.clients[client]
		if upstream == nil {
			upstream, err = net.DialUDP("udp", nil, r.server)
			if err != nil {
				r.access.Unlock()
				return
			}
			r.clients[client] = upstream
			r.last = client
			go r.loopDown(client, upstream)
		}
		r.access.Unlock()
		_, _ = upstream.Write(packet[:n])
	}
}

func (r *widthRelay) loopDown(client netip.AddrPort, upstream *net.UDPConn) {
	packet := make([]byte, 2048)
	for {
		n, err := upstream.Read(packet)
		if err != nil {
			return
		}
		if int64(n) > r.largest.Load() {
			r.lost.Store(max(r.lost.Load(), int64(n)))
			continue
		}
		_, _ = r.conn.WriteToUDPAddrPort(packet[:n], client)
	}
}

// inject sends the current QUIC connection a datagram of the given size. The
// connection drops what it cannot decrypt; the size is all that matters here.
func (r *widthRelay) inject(t *testing.T, size int) {
	t.Helper()
	r.access.Lock()
	client := r.last
	r.access.Unlock()
	_, err := r.conn.WriteToUDPAddrPort(make([]byte, size), client)
	require.NoError(t, err)
}

// widthStand is an endpoint built from its config against a loopback server,
// which hands out the inner packets it gets.
type widthStand struct {
	endpoint *ClientEndpoint
	journal  *widthJournal
	relay    *widthRelay
	packets  chan []byte
	sessions atomic.Int64
}

type widthOptions struct {
	mtu   int
	path  int    // 0: no relay
	probe bool   // the server measures the path, as WARP does
	node  string // more keys of the endpoint
	idle  time.Duration
}

func newWidthStand(t *testing.T, options widthOptions) *widthStand {
	t.Helper()
	stand := &widthStand{packets: make(chan []byte, 4096)}
	deliver := func(packet []byte) {
		select {
		case stand.packets <- packet:
		default:
		}
	}
	server := startTunnelServer(t, func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		stand.sessions.Add(1)
		streamer, isHTTP3 := writer.(http3.HTTPStreamer)
		if !isHTTP3 {
			reader := bufio.NewReader(request.Body)
			for {
				_, _, err := transportHTTP.ReadVarint(reader)
				if err != nil {
					return
				}
				length, _, err := transportHTTP.ReadVarint(reader)
				if err != nil {
					return
				}
				packet := make([]byte, length)
				if _, err = io.ReadFull(reader, packet); err != nil {
					return
				}
				deliver(packet)
			}
		}
		stream := streamer.HTTPStream()
		defer stream.Close()
		defer stream.CancelRead(0)
		for {
			datagram, err := stream.ReceiveDatagram(request.Context())
			if err != nil {
				return
			}
			deliver(append([]byte(nil), datagram[1:]...))
		}
	}, &quic.Config{EnableDatagrams: true, InitialPacketSize: 1200, DisablePathMTUDiscovery: !options.probe})
	if options.path != 0 {
		stand.relay = newWidthRelay(t, server, options.path)
		server = M.SocksaddrFromNet(stand.relay.conn.LocalAddr())
	}

	ctx := service.ContextWith[adapter.NetworkManager](context.Background(), keepAliveTestNetwork{})
	resolved, err := option.ResolveLX(&option.Options{LX: &option.LXOptions{MASQUE: &option.LXMASQUEOptions{IdleTimeout: badoption.Duration(options.idle)}}})
	require.NoError(t, err)
	ctx = service.ContextWithPtr(ctx, resolved)
	var endpointOptions option.MASQUEClientEndpointOptions
	require.NoError(t, json.UnmarshalContext(ctx, []byte(`{"server": "`+server.AddrString()+`", "server_port": `+strconv.Itoa(int(server.Port))+`,
		"address": ["172.16.0.2/32", "2606:4700:110::2/128"], "path": "/", "http2_connect_mode": "plain",
		"tls": {"enabled": true, "insecure": true, "server_name": "example.com"}, "mtu": `+strconv.Itoa(options.mtu)+options.node+`}`), &endpointOptions))
	stand.journal = &widthJournal{ContextLogger: log.NewNOPFactory().Logger()}
	created, err := NewClientEndpoint(ctx, nil, stand.journal, "masque", endpointOptions)
	require.NoError(t, err)
	stand.endpoint = created.(*ClientEndpoint)
	scope := adapter.NewScope(ctx, stand.journal)
	t.Cleanup(func() { scope.Close() })
	require.NoError(t, stand.endpoint.Start(adapter.StartStateInitialize, scope))
	require.NoError(t, stand.endpoint.Start(adapter.StartStatePostStart, scope))
	return stand
}

func (s *widthStand) waitSession(t *testing.T, vhttp string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	require.NoError(t, s.endpoint.client.WaitSessionLx(ctx, false))
	_, got, _ := s.endpoint.client.TunnelInfoLx()
	require.Equal(t, vhttp, got)
}

var widthPort atomic.Uint32

func nextWidthPort() uint16 { return uint16(10000 + widthPort.Add(1)) }

// mssAt waits for the SYN to the port on the server's side and returns its MSS.
func (s *widthStand) mssAt(t *testing.T, port uint16) uint16 {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case packet := <-s.packets:
			var segment header.TCP
			var source, destination netip.Addr
			switch header.IPVersion(packet) {
			case header.IPv4Version:
				ipHdr := header.IPv4(packet)
				if ipHdr.Protocol() != uint8(header.TCPProtocolNumber) {
					continue
				}
				segment, source, destination = ipHdr.Payload(), ipHdr.SourceAddr(), ipHdr.DestinationAddr()
			case header.IPv6Version:
				ipHdr := header.IPv6(packet)
				if ipHdr.NextHeader() != uint8(header.TCPProtocolNumber) {
					continue
				}
				segment, source, destination = ipHdr.Payload(), ipHdr.SourceAddr(), ipHdr.DestinationAddr()
			}
			if segment.DestinationPort() != port {
				continue
			}
			sum := header.PseudoHeaderChecksum(header.TCPProtocolNumber, source.AsSlice(), destination.AsSlice(), uint16(len(segment)))
			require.Equal(t, uint16(0xffff), checksum.Checksum(segment, sum), "checksum")
			options := segment.Options()
			for len(options) > 0 {
				switch options[0] {
				case header.TCPOptionMSS:
					return binary.BigEndian.Uint16(options[2:])
				case header.TCPOptionNOP:
					options = options[1:]
				default:
					options = options[options[1]:]
				}
			}
			t.Fatal("no MSS")
		case <-timeout:
			t.Fatal("no SYN to port ", port)
		}
	}
}

// forward sends a SYN the way a program behind a TUN does and returns the MSS
// the server got.
func (s *widthStand) forward(t *testing.T, flags header.TCPFlags, mss uint16) uint16 {
	t.Helper()
	return s.forwardTo(t, netip.MustParseAddr("2606:4700:110::2"), netip.MustParseAddr("2001:db8::1"), flags, mss)
}

func (s *widthStand) forwardTo(t *testing.T, source netip.Addr, destination netip.Addr, flags header.TCPFlags, mss uint16) uint16 {
	t.Helper()
	const segmentSize = header.TCPMinimumSize + header.TCPOptionMSSLength
	headerSize := header.IPv6MinimumSize
	if destination.Is4() {
		headerSize = header.IPv4MinimumSize
	}
	packet := make([]byte, headerSize+segmentSize)
	if destination.Is4() {
		ipHdr := header.IPv4(packet)
		ipHdr.Encode(&header.IPv4Fields{TotalLength: uint16(len(packet)), TTL: 64, Protocol: uint8(header.TCPProtocolNumber), SrcAddr: source, DstAddr: destination})
		ipHdr.SetChecksum(^ipHdr.CalculateChecksum())
	} else {
		header.IPv6(packet).Encode(&header.IPv6Fields{PayloadLength: segmentSize, TransportProtocol: header.TCPProtocolNumber, HopLimit: 64, SrcAddr: source, DstAddr: destination})
	}
	port := nextWidthPort()
	segment := header.TCP(packet[headerSize:])
	segment.Encode(&header.TCPFields{SrcPort: 40000, DstPort: port, DataOffset: segmentSize, Flags: flags, WindowSize: 65535})
	copy(segment[header.TCPMinimumSize:], []byte{header.TCPOptionMSS, header.TCPOptionMSSLength, byte(mss >> 8), byte(mss)})
	segment.SetChecksum(^checksum.Checksum(segment, header.PseudoHeaderChecksum(header.TCPProtocolNumber, source.AsSlice(), destination.AsSlice(), segmentSize)))
	require.NoError(t, s.endpoint.WritePackets([][]byte{packet}))
	return s.mssAt(t, port)
}

// dial opens a connection the way a socks inbound does and returns the MSS the
// server got.
func (s *widthStand) dial(t *testing.T) uint16 {
	t.Helper()
	port := nextWidthPort()
	ctx, cancel := context.WithCancel(t.Context())
	var done sync.WaitGroup
	done.Go(func() {
		conn, err := s.endpoint.DialContext(ctx, N.NetworkTCP, M.Socksaddr{Addr: netip.MustParseAddr("2001:db8::1"), Port: port})
		if err == nil {
			conn.Close()
		}
	})
	defer done.Wait()
	defer cancel()
	return s.mssAt(t, port)
}

func (s *widthStand) requireWide(t *testing.T, lines int64) {
	t.Helper()
	require.Eventually(t, func() bool { return s.journal.lines.Load() == lines }, 10*time.Second, time.Millisecond)
}

// Scenarios 1, 2, 7 and 9, with and without "don't fragment": every SYN over IPv6
// is lowered until two datagrams from 1333 bytes have come, none after them. A
// new QUIC connection starts over (scenario 5).
func TestPathWidthEndpoint(t *testing.T) {
	t.Parallel()
	for _, mtu := range []int{1280, 1300} {
		for name, fragment := range map[string]string{"unset": ``, "true": `, "udp_fragment": true`, "false": `, "udp_fragment": false`} {
			t.Run(F.ToString("mtu ", mtu, " udp_fragment ", name), func(t *testing.T) {
				t.Parallel()
				full := uint16(mtu - 60)
				stand := newWidthStand(t, widthOptions{mtu: mtu, path: 1500, node: warpNodeLx + fragment})
				requireNarrow := func() {
					t.Helper()
					require.Equal(t, uint16(narrowMSSLx), stand.dial(t))
					require.Equal(t, uint16(narrowMSSLx), stand.forward(t, header.TCPFlagSyn, full))
					require.Equal(t, uint16(narrowMSSLx), stand.forward(t, header.TCPFlagSyn|header.TCPFlagAck, 1440))
					require.Equal(t, uint16(1000), stand.forward(t, header.TCPFlagSyn, 1000))
					require.Equal(t, full, stand.forwardTo(t, netip.MustParseAddr("172.16.0.2"), netip.MustParseAddr("192.0.2.1"), header.TCPFlagSyn, full), "IPv4")
				}
				stand.waitSession(t, "h3")
				requireNarrow()
				for _, size := range []int{1332, 1332, 1332, 1333} {
					stand.relay.inject(t, size)
				}
				time.Sleep(100 * time.Millisecond)
				requireNarrow()
				require.Zero(t, stand.journal.lines.Load())
				stand.relay.inject(t, 1333)
				stand.requireWide(t, 1)
				require.Equal(t, full, stand.dial(t))
				require.Equal(t, full, stand.forward(t, header.TCPFlagSyn, full))
				require.Equal(t, uint16(1440), stand.forward(t, header.TCPFlagSyn|header.TCPFlagAck, 1440))

				stand.endpoint.InterfaceUpdated(t.Context())
				require.Eventually(t, func() bool { return stand.sessions.Load() == 2 }, 10*time.Second, time.Millisecond)
				stand.waitSession(t, "h3")
				requireNarrow()
				require.Equal(t, int64(1), stand.journal.lines.Load())
			})
		}
	}
}

// Scenarios 1, 2 and 4 with a server that measures the path itself: on 1500 its
// probes make the connection wide, on 1360 and below they are lost.
func TestPathWidthMeasuredByServer(t *testing.T) {
	t.Parallel()
	for _, path := range []int{1280, 1340, 1360, 1500} {
		t.Run(strconv.Itoa(path), func(t *testing.T) {
			t.Parallel()
			stand := newWidthStand(t, widthOptions{mtu: 1280, path: path, probe: true, node: warpNodeLx})
			stand.waitSession(t, "h3")
			deadline := time.Now().Add(10 * time.Second)
			for time.Now().Before(deadline) {
				mss := stand.forward(t, header.TCPFlagSyn, 1220)
				if path == 1500 && stand.journal.lines.Load() == 1 && mss == 1220 {
					return
				}
				if path != 1500 {
					require.Equal(t, uint16(narrowMSSLx), mss)
					if stand.relay.lost.Load() >= 1333 && time.Until(deadline) < 8*time.Second {
						require.Zero(t, stand.journal.lines.Load())
						return
					}
				}
				time.Sleep(5 * time.Millisecond)
			}
			t.Fatal("the server did not measure the path; lost ", stand.relay.lost.Load())
		})
	}
}

// S1, S7, scenario 9: nothing changes over HTTP/2 and for another protocol.
func TestPathWidthNotApplied(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct{ name, node, vhttp string }{
		{"HTTP/2", warpNodeLx + `, "version": 2`, "h2"},
		{"another protocol", ``, "h3"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			stand := newWidthStand(t, widthOptions{mtu: 1280, node: testCase.node})
			stand.waitSession(t, testCase.vhttp)
			require.Equal(t, uint16(1220), stand.dial(t))
			require.Equal(t, uint16(1220), stand.forward(t, header.TCPFlagSyn, 1220))
			require.Equal(t, uint16(1440), stand.forward(t, header.TCPFlagSyn|header.TCPFlagAck, 1440))
		})
	}
}

// Scenario 8: a connection that wakes a sleeping tunnel goes through a new QUIC
// connection, which is narrow though the one before it was wide.
func TestPathWidthAfterSleep(t *testing.T) {
	t.Parallel()
	stand := newWidthStand(t, widthOptions{mtu: 1280, path: 1500, node: warpNodeLx, idle: time.Second})
	stand.waitSession(t, "h3")
	stand.relay.inject(t, 1452)
	stand.relay.inject(t, 1452)
	stand.requireWide(t, 1)
	for range 2 { // by a packet from a TUN, then by a dial
		require.Eventually(t, func() bool { return stand.endpoint.idleLx.pending.Load() && !stand.endpoint.client.Ready() }, 10*time.Second, 5*time.Millisecond)
		// The tunnel stream ends a moment after the session. A wake before that
		// keeps the QUIC connection, and it is still wide: not this scenario.
		time.Sleep(200 * time.Millisecond)
		sessions := stand.sessions.Load()
		if sessions == 1 {
			require.Equal(t, uint16(narrowMSSLx), stand.forward(t, header.TCPFlagSyn, 1220))
		} else {
			require.Equal(t, uint16(narrowMSSLx), stand.dial(t))
		}
		require.Equal(t, sessions+1, stand.sessions.Load())
	}
}

// D1: the first QUIC packet is mtu + 51 again, initial_packet_size stays.
func TestClientInitialPacketSize(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct {
		mtu  int
		node string
		want int
	}{
		{1280, warpNodeLx, 1331},
		{1300, warpNodeLx, 1351},
		{1408, warpNodeLx, 1452},
		{1280, ``, 1331},
		{1300, warpNodeLx + `, "initial_packet_size": 1250`, 1250},
	} {
		t.Run(F.ToString(testCase.mtu, testCase.node), func(t *testing.T) {
			t.Parallel()
			packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
			require.NoError(t, err)
			defer packetConn.Close()
			ctx := service.ContextWith[adapter.NetworkManager](context.Background(), keepAliveTestNetwork{})
			var options option.MASQUEClientEndpointOptions
			require.NoError(t, json.UnmarshalContext(ctx, []byte(`{"server": "127.0.0.1", "server_port": `+strconv.Itoa(int(M.SocksaddrFromNet(packetConn.LocalAddr()).Port))+`,
				"address": ["172.16.0.2/32", "2606:4700:110::2/128"], "tls": {"enabled": true}, "mtu": `+strconv.Itoa(testCase.mtu)+testCase.node+`}`), &options))
			endpoint, err := NewClientEndpoint(ctx, nil, log.NewNOPFactory().Logger(), "masque", options)
			require.NoError(t, err)
			scope := adapter.NewScope(ctx, log.NewNOPFactory().Logger())
			defer scope.Close()
			require.NoError(t, endpoint.Start(adapter.StartStateInitialize, scope))
			require.NoError(t, endpoint.Start(adapter.StartStatePostStart, scope))
			packet := make([]byte, 2000)
			require.NoError(t, packetConn.SetReadDeadline(time.Now().Add(10*time.Second)))
			n, _, err := packetConn.ReadFrom(packet)
			require.NoError(t, err)
			require.Equal(t, testCase.want, n)
		})
	}
}
