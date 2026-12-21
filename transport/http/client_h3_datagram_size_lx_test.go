//go:build with_quic

package http

import (
	"context"
	stdtls "crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/congestion"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/quic-go/monotime"
	"github.com/sagernet/sing-box/common/lxmtu"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-quic"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 196 — "Limit calculation": the bytes quic-go and HTTP/3 add to an
// inner packet, measured on the wire, and the largest inner packet that gets
// through, for every length a masque-client connection can have.

const (
	quicPacketCeilingLx = 1452
	// What SendDatagram lets into the queue on a 1452-byte packet: the quarter
	// stream ID, the context ID and the inner packet together.
	quicDatagramEstimateLx = 1452 - 1 - 20 - 16
	floodSizeLx            = 800 // one per QUIC packet
	markerSizeLx           = 10
)

// wireConnLx is the UDP socket of the server. It records the size of every
// UDP payload that comes in, and drops what goes out while muted.
type wireConnLx struct {
	net.PacketConn
	muted  atomic.Bool
	access sync.Mutex
	sizes  map[int]bool
}

func (c *wireConnLx) ReadFrom(p []byte) (int, net.Addr, error) {
	n, addr, err := c.PacketConn.ReadFrom(p)
	c.access.Lock()
	c.sizes[n] = true
	c.access.Unlock()
	return n, addr, err
}

func (c *wireConnLx) WriteTo(p []byte, addr net.Addr) (int, error) {
	if c.muted.Load() {
		return len(p), nil
	}
	return c.PacketConn.WriteTo(p, addr)
}

func (c *wireConnLx) reset() {
	c.access.Lock()
	defer c.access.Unlock()
	c.sizes = make(map[int]bool)
}

func (c *wireConnLx) seen(size int) bool {
	c.access.Lock()
	defer c.access.Unlock()
	return c.sizes[size]
}

// openCongestionLx never holds a packet back.
type openCongestionLx struct{}

func (openCongestionLx) SetRTTStatsProvider(congestion.RTTStatsProvider)      {}
func (openCongestionLx) TimeUntilSend(congestion.ByteCount) (t monotime.Time) { return }
func (openCongestionLx) HasPacingBudget(monotime.Time) bool                   { return true }
func (openCongestionLx) CanSend(congestion.ByteCount) bool                    { return true }
func (openCongestionLx) MaybeExitSlowStart()                                  {}
func (openCongestionLx) OnRetransmissionTimeout(bool)                         {}
func (openCongestionLx) SetMaxDatagramSize(congestion.ByteCount)              {}
func (openCongestionLx) InSlowStart() bool                                    { return false }
func (openCongestionLx) InRecovery() bool                                     { return false }
func (openCongestionLx) GetCongestionWindow() congestion.ByteCount            { return 1 << 30 }

func (openCongestionLx) OnPacketSent(monotime.Time, congestion.ByteCount, congestion.PacketNumber, congestion.ByteCount, bool) {
}

func (openCongestionLx) OnPacketAcked(congestion.PacketNumber, congestion.ByteCount, congestion.ByteCount, monotime.Time) {
}

func (openCongestionLx) OnCongestionEvent(congestion.PacketNumber, congestion.ByteCount, congestion.ByteCount) {
}

func TestLXHTTP3DatagramSize(t *testing.T) {
	for _, testCase := range []struct {
		connectionID   int
		request        int // number of the request on the connection
		quarterStream  int // bytes of the quarter stream ID
		packetNumber   int // bytes of the packet number
		limit          int // the largest inner packet that gets through
		refusedByQueue bool
	}{
		// A fresh connection to WARP: 1410, as measured on the board.
		{connectionID: 20, request: 0, quarterStream: 1, packetNumber: 2, limit: 1410},
		{connectionID: 20, request: 64, quarterStream: 2, packetNumber: 2, limit: 1409},
		{connectionID: 20, request: 0, quarterStream: 1, packetNumber: 3, limit: 1409},
		// The worst case of a masque-client, the limit itself.
		{connectionID: 20, request: 64, quarterStream: 2, packetNumber: 3, limit: lxmtu.MASQUEHTTP3MTU},
		// 1426 and 1425 would fit; the check at the queue always counts 20
		// bytes of connection ID.
		{connectionID: 4, request: 0, quarterStream: 1, packetNumber: 2, limit: 1413, refusedByQueue: true},
		{connectionID: 4, request: 64, quarterStream: 2, packetNumber: 2, limit: 1412, refusedByQueue: true},
	} {
		t.Run(fmt.Sprintf("connection ID %d, request %d, packet number %d", testCase.connectionID, testCase.request, testCase.packetNumber), func(t *testing.T) {
			wire, stream, received := openDatagramStreamLx(t, testCase.connectionID, testCase.request)
			if testCase.packetNumber == 3 {
				// 3 bytes from 32768 packets above the last acknowledged one.
				wire.muted.Store(true)
				time.Sleep(50 * time.Millisecond) // ACKs on their way
				for range 1<<15 + 100 {
					if err := sendInnerLx(stream, floodSizeLx); err != nil {
						t.Fatal(err)
					}
				}
			}
			// 1 first byte, 16 AEAD tag, 1 frame type, no frame length, 1 context ID.
			overhead := 1 + testCase.connectionID + testCase.packetNumber + 16 + 1 + 0 + testCase.quarterStream + 1
			if !testCase.refusedByQueue && testCase.limit+overhead != quicPacketCeilingLx {
				t.Fatalf("the sum does not meet: %d + %d", testCase.limit, overhead)
			}

			// The largest packet arrives and takes exactly the counted bytes.
			// An ACK in the same packet makes it larger: try again then.
			exact := false
			for range 20 {
				wire.reset()
				if err := sendInnerLx(stream, testCase.limit); err != nil {
					t.Fatal(err)
				}
				if arrived, complete := waitInnerLx(t, stream, received, testCase.limit); arrived && complete && wire.seen(testCase.limit+overhead) {
					exact = true
					break
				}
			}
			if !exact {
				t.Fatalf("an inner packet of %d bytes did not arrive in a UDP payload of %d", testCase.limit, testCase.limit+overhead)
			}

			// One byte more does not.
			err := sendInnerLx(stream, testCase.limit+1)
			if testCase.refusedByQueue {
				var tooLarge *DatagramTooLargeError
				if !errors.As(err, &tooLarge) || tooLarge.MaxPayloadSize != quicDatagramEstimateLx-testCase.quarterStream {
					t.Fatalf("%d bytes: %v", testCase.limit+1, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("%d bytes were refused, not dropped: %v", testCase.limit+1, err)
			}
			for range 20 {
				arrived, complete := waitInnerLx(t, stream, received, testCase.limit+1)
				if arrived {
					t.Fatalf("an inner packet of %d bytes arrived", testCase.limit+1)
				}
				if complete {
					return
				}
			}
			t.Fatal("no marker arrived after the large packet")
		})
	}
}

// sendInnerLx sends an inner packet of size bytes as the MASQUE client does.
func sendInnerLx(stream *http3RequestDatagramStream, size int) error {
	datagram := PrependContextID(buf.As(make([]byte, size)))
	defer datagram.Release()
	return stream.SendDatagram(datagram.Bytes())
}

// waitInnerLx sends a marker and reads until it arrives. Datagrams keep their
// order on loopback, so whatever was sent before the marker and did not come
// ahead of it was dropped.
func waitInnerLx(t *testing.T, stream *http3RequestDatagramStream, received <-chan int, size int) (arrived bool, complete bool) {
	t.Helper()
	if err := sendInnerLx(stream, markerSizeLx); err != nil {
		t.Fatal(err)
	}
	timeout := time.After(time.Second)
	for {
		select {
		case got := <-received:
			switch got {
			case size:
				arrived = true
			case markerSizeLx:
				return arrived, true
			}
		case <-timeout:
			return arrived, false
		}
	}
}

// openDatagramStreamLx opens the request with the given number to a server that
// chose connection IDs of connectionIDLength bytes. The sizes of the inner
// packets the server gets go to the returned channel.
func openDatagramStreamLx(t *testing.T, connectionIDLength int, number int) (*wireConnLx, *http3RequestDatagramStream, <-chan int) {
	t.Helper()
	// httptest only lends its certificate.
	certSource := httptest.NewTLSServer(http.NotFoundHandler())
	certificates := certSource.TLS.Certificates
	certSource.Close()
	packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	wire := &wireConnLx{PacketConn: packetConn, sizes: make(map[int]bool)}
	received := make(chan int, 64)
	server := &http3.Server{
		TLSConfig:       http3.ConfigureTLSConfig(&stdtls.Config{Certificates: certificates}),
		EnableDatagrams: true,
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			writer.WriteHeader(http.StatusOK)
			writer.(http.Flusher).Flush()
			stream := writer.(http3.HTTPStreamer).HTTPStream()
			for {
				datagram, err := stream.ReceiveDatagram(request.Context())
				if err != nil {
					return
				}
				if size := len(datagram) - 1; size != floodSizeLx {
					received <- size
				}
			}
		}),
	}
	transport := &quic.Transport{Conn: wire, ConnectionIDLength: connectionIDLength}
	listener, err := transport.ListenEarly(server.TLSConfig, &quic.Config{EnableDatagrams: true})
	if err != nil {
		t.Fatal(err)
	}
	go server.ServeListener(listener)
	t.Cleanup(func() {
		server.Close()
		listener.Close()
		transport.Close()
		packetConn.Close()
	})

	address := M.ParseSocksaddr(packetConn.LocalAddr().String())
	tlsConfig, err := tls.NewSTDClient(context.Background(), log.NewNOPFactory().Logger(), address.String(), option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "example.com", // in the httptest certificate
		Insecure:   true,
		ALPN:       []string{http3.NextProtoH3},
	})
	if err != nil {
		t.Fatal(err)
	}
	client, err := newHTTP3Client(ClientOptions{
		Server:       address,
		TLSConfig:    tlsConfig,
		HTTP3Options: option.QUICOptions{InitialPacketSize: quicPacketCeilingLx},
	}, "", &atomic.Bool{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	impl := client.(*http3ClientImpl)
	// As dialConn does, with a congestion control that lets the packets out
	// without acknowledgements.
	rawConn, err := impl.dialer.DialContext(t.Context(), N.NetworkUDP, address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rawConn.Close() })
	quicConn, err := qtls.DialEarly(t.Context(), rawConn, impl.tlsConfig, impl.quicConfig, nil)
	if err != nil {
		t.Fatal(err)
	}
	quicConn.SetCongestionControl(openCongestionLx{})
	impl.conn = &http3Conn{ClientConn: impl.transport.NewClientConn(quicConn)}
	for range number {
		conn, err := impl.DialContext(t.Context(), M.ParseSocksaddrHostPort("example.com", 443))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
	}
	stream, conn, err := impl.openStream(t.Context(), &http.Request{
		Method: http.MethodConnect,
		Proto:  "connect-ip",
		URL:    &url.URL{Scheme: "https", Host: "example.com", Path: "/"},
		Host:   "example.com",
		Header: http.Header{"Capsule-Protocol": {"?1"}},
	}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := int(stream.StreamID() / 4); got != number {
		t.Fatalf("request number %d, expected %d", got, number)
	}
	datagrams := &http3RequestDatagramStream{
		stream:           stream,
		datagramsEnabled: true,
		onClose:          func() { impl.release(conn, false) },
	}
	t.Cleanup(func() { datagrams.Close() })
	return wire, datagrams, received
}
