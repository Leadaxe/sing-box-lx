package masque

// lx: SPEC 197 — the MSS of outgoing SYNs over IPv6 while the path to WARP is
// not known to be wide. The tunnel tests run the whole outbound against an
// HTTP/3 server on loopback: the userspace stack sends the SYN, the server
// reads it out of the tunnel. The server's own QUIC never sends more than 1200
// bytes; large datagrams are written to its socket by hand, as WARP's probes
// arrive: quic-go drops them, the outer socket sees them.

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/lxmss"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/common/bufio/deadline"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// pathTestServer is a CONNECT-IP server that hands out the inner packets it
// receives and can write bare datagrams to the client of the last tunnel.
type pathTestServer struct {
	address M.Socksaddr
	conn    net.PacketConn
	client  atomic.Pointer[net.UDPAddr]
	packets chan []byte
}

func startPathTestServer(t *testing.T) *pathTestServer {
	t.Helper()
	packetConn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &pathTestServer{
		address: M.SocksaddrFromNet(packetConn.LocalAddr()),
		conn:    packetConn,
		packets: make(chan []byte, 256),
	}
	server := &http3.Server{
		TLSConfig:       http3.ConfigureTLSConfig(&tls.Config{Certificates: testServerCertificates(t)}),
		QUICConfig:      &quic.Config{EnableDatagrams: true, InitialPacketSize: 1200, DisablePathMTUDiscovery: true},
		EnableDatagrams: true,
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			client, resolveErr := net.ResolveUDPAddr("udp4", request.RemoteAddr)
			if resolveErr != nil {
				t.Error(resolveErr)
				return
			}
			s.client.Store(client)
			writer.Header().Set(http3.CapsuleProtocolHeader, "?1")
			writer.WriteHeader(http.StatusOK)
			writer.(http.Flusher).Flush()
			stream := writer.(http3.HTTPStreamer).HTTPStream()
			for {
				datagram, receiveErr := stream.ReceiveDatagram(request.Context())
				if receiveErr != nil {
					return
				}
				select {
				case s.packets <- datagram[1:]: // context ID 0
				default:
				}
			}
		}),
	}
	go server.Serve(packetConn)
	t.Cleanup(func() {
		_ = server.Close()
		_ = packetConn.Close()
	})
	return s
}

func (s *pathTestServer) sendBare(t *testing.T, size int) {
	t.Helper()
	datagram := make([]byte, size)
	datagram[0] = 0x40 // looks like a 1-RTT packet of an unknown connection
	if _, err := s.conn.WriteTo(datagram, s.client.Load()); err != nil {
		t.Fatal(err)
	}
}

func newPathTestOutbound(t *testing.T, server *pathTestServer, mtu uint32) *Outbound {
	t.Helper()
	requireUserspaceStack(t)
	o := newH3BoundTestOutbound(t, server.address)
	o.ctx = context.Background()
	o.network = "h3"
	o.mtu = mtu
	o.profile = masque.ProfileCloudflare()
	o.prefixes = testPathPrefixes()
	o.quicConfig = &quic.Config{EnableDatagrams: true, InitialPacketSize: outerInitialPacketSize(mtu)}
	t.Cleanup(func() { _ = o.Close() })
	return o
}

func testPathPrefixes() []netip.Prefix {
	return []netip.Prefix{netip.MustParsePrefix("172.16.0.2/32"), netip.MustParsePrefix("2606:4700:110::2/128")}
}

var pathTestPort atomic.Uint32

// synMSS opens a TCP connection through the outbound and returns the MSS of
// the SYN that came out of the tunnel.
func synMSS(t *testing.T, o *Outbound, packets <-chan []byte, host string) uint16 {
	t.Helper()
	port := uint16(10000 + pathTestPort.Add(1))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dialled := make(chan error, 1)
	go func() {
		conn, err := o.DialContext(ctx, N.NetworkTCP, M.Socksaddr{Addr: netip.MustParseAddr(host), Port: port})
		if err == nil {
			_ = conn.Close()
		}
		dialled <- err
	}()
	for {
		select {
		case packet := <-packets:
			if mss, isSYN := parseSYN(t, packet, port); isSYN {
				cancel()
				<-dialled
				return mss
			}
		case err := <-dialled:
			t.Fatal("the dial ended before its SYN was seen: ", err)
		}
	}
}

// parseSYN returns the MSS of a SYN to port and checks its TCP checksum.
func parseSYN(t *testing.T, packet []byte, port uint16) (uint16, bool) {
	t.Helper()
	headerLen, addresses, protocol := 40, []byte(nil), byte(0)
	if packet[0]>>4 == 6 {
		addresses, protocol = packet[8:40], packet[6]
	} else {
		headerLen, addresses, protocol = int(packet[0]&0xf)*4, packet[12:20], packet[9]
	}
	if protocol != 6 {
		return 0, false
	}
	segment := packet[headerLen:]
	if binary.BigEndian.Uint16(segment[2:]) != port || segment[13]&0x02 == 0 {
		return 0, false
	}
	pseudo := append(append([]byte(nil), addresses...), 0, 6)
	pseudo = append(binary.BigEndian.AppendUint16(pseudo, uint16(len(segment))), segment...)
	var sum uint32
	for i := 0; i+1 < len(pseudo); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(pseudo[i:]))
	}
	for sum > 0xffff {
		sum = sum&0xffff + sum>>16
	}
	if sum != 0xffff {
		t.Errorf("wrong TCP checksum, the sum is %#x: %x", sum, packet)
	}
	for options := segment[20 : int(segment[12]>>4)*4]; len(options) > 0 && options[0] != 0; {
		switch options[0] {
		case 1:
			options = options[1:]
		case 2:
			return binary.BigEndian.Uint16(options[2:]), true
		default:
			options = options[options[1]:]
		}
	}
	t.Errorf("a SYN without an MSS: %x", packet)
	return 0, true
}

func requireMSS(t *testing.T, what string, got, want uint16) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: MSS %d, want %d", what, got, want)
	}
}

const (
	pathTestHost6 = "2001:db8::1"
	pathTestHost4 = "192.0.2.1"
)

// deadlinelessDialer hands out conns like a stream detour does: no working
// read deadline and no kernel socket in sight, so the outbound puts its
// truncating and deadline wrappers under the counter.
type deadlinelessDialer struct{ N.Dialer }

type deadlinelessConn struct{ inner net.Conn }

func (d *deadlinelessDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	conn, err := d.Dialer.DialContext(ctx, network, destination)
	if err != nil {
		return nil, err
	}
	return &deadlinelessConn{conn}, nil
}

func (c *deadlinelessConn) Read(p []byte) (int, error)       { return c.inner.Read(p) }
func (c *deadlinelessConn) Write(p []byte) (int, error)      { return c.inner.Write(p) }
func (c *deadlinelessConn) Close() error                     { return c.inner.Close() }
func (c *deadlinelessConn) LocalAddr() net.Addr              { return c.inner.LocalAddr() }
func (c *deadlinelessConn) RemoteAddr() net.Addr             { return c.inner.RemoteAddr() }
func (c *deadlinelessConn) SetDeadline(time.Time) error      { return os.ErrInvalid }
func (c *deadlinelessConn) SetReadDeadline(time.Time) error  { return os.ErrInvalid }
func (c *deadlinelessConn) SetWriteDeadline(time.Time) error { return os.ErrInvalid }
func (c *deadlinelessConn) NeedAdditionalReadDeadline() bool { return true }

var _ deadline.WithoutReadDeadline = (*deadlinelessConn)(nil)

// The life of a tunnel: narrow from the start, wide after the second large
// datagram whatever comes later, and narrow again in the next tunnel.
func TestNarrowPathTunnel(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		mtu    uint32
		auto   bool
		detour bool
	}{
		{name: "mtu 1280", mtu: 1280},
		{name: "mtu 1300", mtu: 1300},
		{name: "mtu 1408", mtu: 1408},
		{name: "vhttp auto", mtu: 1280, auto: true},
		{name: "detour", mtu: 1280, detour: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			server := startPathTestServer(t)
			o := newPathTestOutbound(t, server, test.mtu)
			if test.auto {
				o.autoMode, o.autoH3Delay = true, 10*time.Second
			}
			if test.detour {
				o.dialer = &deadlinelessDialer{o.dialer}
			}
			full6, full4 := uint16(test.mtu-60), uint16(test.mtu-40)

			requireMSS(t, "the first connection", synMSS(t, o, server.packets, pathTestHost6), lxmss.NarrowMSS)
			requireMSS(t, "IPv4", synMSS(t, o, server.packets, pathTestHost4), full4)
			first := readSession(o)

			for range 8 {
				server.sendBare(t, lxmss.WideDatagram-1)
			}
			server.sendBare(t, lxmss.WideDatagram)
			waitTrue(t, "the large datagram must be counted", func() bool { return first.path.large.Load() == 1 })
			requireMSS(t, "one large datagram", synMSS(t, o, server.packets, pathTestHost6), lxmss.NarrowMSS)

			server.sendBare(t, lxmss.WideDatagram)
			waitTrue(t, "the path must become wide", func() bool { return !first.path.narrow() })
			requireMSS(t, "the wide path", synMSS(t, o, server.packets, pathTestHost6), full6)
			server.sendBare(t, 100)
			requireMSS(t, "the wide path after a small datagram", synMSS(t, o, server.packets, pathTestHost6), full6)

			o.teardownSession(first)
			requireMSS(t, "the next tunnel", synMSS(t, o, server.packets, pathTestHost6), lxmss.NarrowMSS)
			if second := readSession(o); second == first || second.path == first.path {
				t.Fatal("the next tunnel must not inherit the path of the previous one")
			}
		})
	}
}

// A server that is not WARP keeps the MSS of the stack.
func TestNarrowPathStandardProfile(t *testing.T) {
	t.Parallel()
	server := startPathTestServer(t)
	o := newPathTestOutbound(t, server, 1280)
	o.profile = masque.ProfileStandard()
	requireMSS(t, "standard", synMSS(t, o, server.packets, pathTestHost6), 1220)
}

type recordingIpConn struct {
	*blockingIpConn
	packets chan []byte
}

func (c *recordingIpConn) WritePacket(b []byte) ([]byte, error) {
	select {
	case c.packets <- append([]byte(nil), b...):
	default:
	}
	return nil, nil
}

func newH2PathTestOutbound(t *testing.T, packets chan []byte) *Outbound {
	t.Helper()
	o := newCloseTestOutbound(&connectLegs{
		h3: func(context.Context, time.Duration) (io.Closer, masque.IpConn, error) {
			return nil, nil, errors.New("h3 is closed here")
		},
		h2: func(context.Context) (io.Closer, masque.IpConn, error) {
			return stubCloser{}, &recordingIpConn{newBlockingIpConn(), packets}, nil
		},
	})
	o.profile = masque.ProfileCloudflare()
	o.prefixes = testPathPrefixes()
	t.Cleanup(func() { _ = o.Close() })
	return o
}

// Over HTTP/2 the MSS stays, whether the config asked for h2 or auto fell
// back to it.
func TestNarrowPathHTTP2(t *testing.T) {
	t.Parallel()
	requireUserspaceStack(t)
	for _, auto := range []bool{false, true} {
		packets := make(chan []byte, 16)
		o := newH2PathTestOutbound(t, packets)
		if auto {
			o.autoMode, o.autoH3Delay = true, 10*time.Second
		} else {
			o.network = "h2"
		}
		requireMSS(t, fmt.Sprint("h2, auto ", auto), synMSS(t, o, packets, pathTestHost6), 1220)
	}
}

type debugCountLogger struct {
	discardLogger
	lines []string
}

func (l *debugCountLogger) Debug(args ...any) { l.lines = append(l.lines, fmt.Sprint(args...)) }

type sizedReads struct {
	net.Conn
	sizes []int
}

func (c *sizedReads) Read([]byte) (int, error) {
	size := c.sizes[0]
	c.sizes = c.sizes[1:]
	return size, nil
}

// The path turns wide on the second datagram of 1333 bytes, for good, with one
// line in the log.
func TestPathWidth(t *testing.T) {
	t.Parallel()
	logs := &debugCountLogger{}
	path := &pathWidth{logger: logs}
	sizes := []int{1200, 1332, 1332, 1332, 1333, 1331, 1350, 60, 1425, 1452}
	narrowAfter := []bool{true, true, true, true, true, true, false, false, false, false}
	conn := path.watch(&sizedReads{sizes: append([]int(nil), sizes...)})
	if !path.narrow() {
		t.Fatal("a new path must be narrow")
	}
	for i, size := range sizes {
		if n, err := conn.Read(nil); n != size || err != nil {
			t.Fatal(n, err)
		}
		if path.narrow() != narrowAfter[i] {
			t.Fatalf("after datagram %d of %d bytes: narrow = %v", i, size, path.narrow())
		}
	}
	if len(logs.lines) != 1 || !strings.Contains(logs.lines[0], "1333") {
		t.Fatalf("want one line in the log, got %q", logs.lines)
	}
	if (*pathWidth)(nil).narrow() {
		t.Fatal("a tunnel without the rules is never narrow")
	}
}
