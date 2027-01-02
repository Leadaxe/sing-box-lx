//go:build with_quic

package masque

import (
	"bufio"
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	stdtls "crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/quic-go/quicvarint"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	tf "github.com/sagernet/sing-box/common/tlsfragment"
	C "github.com/sagernet/sing-box/constant"
	sbDNS "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-tun/gtcpip/checksum"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/protocol/socks"
	"github.com/sagernet/sing/service"

	"github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// lx: SPEC 204 — an endpoint with handshake.detour on loopback: a server that
// speaks the tunnel over HTTP/2 and HTTP/3 on one port, and a socks5 helper.
// The letters in the comments are those of the ALGORITHM.

const (
	detourHelperTag = "helper"
	detourMoveError = "move to the direct line: no answer; UDP to the server may be blocked"
)

// detourServer is WARP as far as an opening sees it. Over HTTP/2 it forwards
// the UDP packets of the tunnel from a socket of its own, which stands for the
// exit address of the temporary tunnel. Over HTTP/3 it answers DNS, echoes UDP
// to port 7 and hands out the rest.
type detourServer struct {
	address     M.Socksaddr
	publicKey   string // base64 of the SHA-256 of the certificate's public key
	dropCarried atomic.Bool
	probe       bool        // sends a large datagram after the reply and one after the move, as WARP does
	holdDirect  atomic.Bool // does not send the second one
	transport   *quic.Transport
	limited     *limitedConn  // under transport, when set
	measured    *measuredConn // under transport
	talks       bool          // goes on sending after the large datagram
	early       bool          // sends the large datagram before the reply, as WARP on IPv6 does
	closes      bool          // ends the temporary tunnel a tunnel is requested inside, as Zero Trust does
	certificate stdtls.Certificate
	accepts     atomic.Int64                       // TCP connections
	foreign     atomic.Pointer[stdtls.Certificate] // over HTTP/3 in place of its own, when set
	// answer, when set, stands for WARP that does not open the tunnel over
	// HTTP/3.
	answer atomic.Pointer[func(writer http.ResponseWriter, conn *quic.Conn)]

	access  sync.Mutex
	exits   map[string]bool   // addresses of the forwarding sockets
	inside  map[string]bool   // of those that have carried a packet with a short header
	ends    map[string]func() // of the temporary tunnels
	flows   map[string]int    // how many direct lines had carried more than a handshake when the connection from there was opened
	openers []string          // address each HTTP/3 connection was opened from
	names   []string          // authority and SNI of every request
	conns   []*quic.Conn
	streams []*http3.Stream // of the tunnels over HTTP/3
	packets chan []byte
	// detoured tells that a connection is opened through a temporary tunnel; one
	// opened past it is a rehearsal of the direct line.
	detoured  bool
	rehearsed []*quic.Conn
}

func detourCertificate(t *testing.T) (stdtls.Certificate, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(time.Hour), DNSNames: []string{"example.com"}}
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	publicKey, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	hash := sha256.Sum256(publicKey)
	return stdtls.Certificate{Certificate: [][]byte{certificate}, PrivateKey: key}, base64.StdEncoding.EncodeToString(hash[:])
}

func startDetourServer(t *testing.T, probe bool, limits ...*limitedConn) *detourServer {
	t.Helper()
	return startDetourServerOn(t, "127.0.0.1", probe, limits...)
}

func startDetourServerOn(t *testing.T, host string, probe bool, limits ...*limitedConn) *detourServer {
	t.Helper()
	server := &detourServer{probe: probe, exits: make(map[string]bool), inside: make(map[string]bool), ends: make(map[string]func()), flows: make(map[string]int), packets: make(chan []byte, 4096)}
	var (
		listener   net.Listener
		packetConn net.PacketConn
		err        error
	)
	for range 20 { // a port free for TCP may be taken for UDP
		listener, err = net.Listen("tcp", net.JoinHostPort(host, "0"))
		require.NoError(t, err)
		packetConn, err = net.ListenPacket("udp", listener.Addr().String())
		if err == nil {
			break
		}
		listener.Close()
	}
	require.NoError(t, err)
	server.address = M.SocksaddrFromNet(listener.Addr())
	certificate, publicKey := detourCertificate(t)
	server.publicKey, server.certificate = publicKey, certificate
	tlsConfig := &stdtls.Config{Certificates: []stdtls.Certificate{certificate}, NextProtos: []string{"h2"}}
	http2Server := &http.Server{Handler: http.HandlerFunc(server.serveCarrier), ErrorLog: nil, ConnState: func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			server.accepts.Add(1)
		}
	}}
	go http2Server.Serve(stdtls.NewListener(listener, tlsConfig))
	http3Server := &http3.Server{
		Handler:         http.HandlerFunc(server.serveTunnel),
		EnableDatagrams: true,
		ConnContext: func(ctx context.Context, conn *quic.Conn) context.Context {
			flows := server.directFlows()
			server.access.Lock()
			defer server.access.Unlock()
			server.flows[conn.RemoteAddr().String()] = flows
			if server.detoured && !server.exits[conn.RemoteAddr().String()] {
				server.rehearsed = append(server.rehearsed, conn)
				return ctx
			}
			server.conns = append(server.conns, conn)
			server.openers = append(server.openers, conn.RemoteAddr().String())
			return ctx
		},
	}
	for _, limited := range limits {
		limited.PacketConn, limited.server, limited.peers = packetConn, server, make(map[string]*limitedPeer)
		server.limited, packetConn = limited, limited
	}
	server.measured = &measuredConn{PacketConn: packetConn, server: server}
	packetConn = server.measured
	transport := &quic.Transport{Conn: packetConn, ConnectionIDLength: 20}
	server.transport = transport
	// The server does not measure the path itself: the large datagrams are the
	// test's.
	quicConfig := &quic.Config{EnableDatagrams: true, InitialPacketSize: 1200, DisablePathMTUDiscovery: true, Tracer: server.measured.trace}
	quicListener, err := transport.ListenEarly(http3.ConfigureTLSConfig(&stdtls.Config{GetCertificate: func(*stdtls.ClientHelloInfo) (*stdtls.Certificate, error) {
		if foreign := server.foreign.Load(); foreign != nil {
			return foreign, nil
		}
		return &server.certificate, nil
	}, ClientAuth: stdtls.RequestClientCert}), quicConfig)
	require.NoError(t, err)
	go http3Server.ServeListener(quicListener)
	t.Cleanup(func() {
		http2Server.Close()
		http3Server.Close()
		quicListener.Close()
		transport.Close()
		packetConn.Close()
	})
	return server
}

func (s *detourServer) noteName(request *http.Request) {
	s.access.Lock()
	defer s.access.Unlock()
	s.names = append(s.names, request.Host+" "+request.TLS.ServerName)
}

func (s *detourServer) serveCarrier(writer http.ResponseWriter, request *http.Request) {
	s.noteName(request)
	writer.WriteHeader(http.StatusOK)
	_ = http.NewResponseController(writer).Flush()
	exit, err := net.ListenUDP("udp", &net.UDPAddr{IP: s.address.Addr.AsSlice()})
	if err != nil {
		return
	}
	defer exit.Close()
	s.access.Lock()
	s.exits[exit.LocalAddr().String()] = true
	s.ends[exit.LocalAddr().String()] = func() { request.Body.Close() }
	s.access.Unlock()
	var client atomic.Pointer[netip.AddrPort]
	var down sync.WaitGroup
	defer down.Wait()
	defer exit.Close()
	down.Go(func() {
		buffer := make([]byte, 2048)
		for {
			n, source, err := exit.ReadFromUDPAddrPort(buffer)
			if err != nil {
				return
			}
			headerSize := udpHeaderSizeLx(s.address.Addr)
			packet := make([]byte, headerSize+n)
			copy(packet[headerSize:], buffer[:n])
			encodeUDPLx(packet, netip.AddrPortFrom(source.Addr().Unmap(), source.Port()), *client.Load())
			capsule := quicvarint.Append(nil, uint64(transportHTTP.CapsuleTypeDatagram))
			capsule = quicvarint.Append(capsule, uint64(len(packet)))
			_, _ = writer.Write(append(capsule, packet...))
			_ = http.NewResponseController(writer).Flush()
		}
	})
	reader := bufio.NewReader(request.Body)
	for {
		if _, _, err = transportHTTP.ReadVarint(reader); err != nil {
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
		source, destination, payload, isValid := readUDP(packet)
		if !isValid || destination.Addr().Is4() != s.address.IsIPv4() || s.dropCarried.Load() {
			continue
		}
		client.Store(&source)
		if payload[0]&0x80 == 0 {
			s.access.Lock()
			s.inside[exit.LocalAddr().String()] = true
			s.access.Unlock()
		}
		_, _ = exit.WriteToUDPAddrPort(payload, destination)
	}
}

// readUDP reads a UDP packet of either family. Its checksums have to be right.
func readUDP(packet []byte) (source netip.AddrPort, destination netip.AddrPort, payload []byte, isValid bool) {
	var (
		udpHdr   header.UDP
		from, to netip.Addr
	)
	if header.IPVersion(packet) == header.IPv4Version {
		ipHdr := header.IPv4(packet)
		if !ipHdr.IsChecksumValid() || ipHdr.Protocol() != uint8(header.UDPProtocolNumber) {
			return
		}
		udpHdr, from, to = ipHdr.Payload(), ipHdr.SourceAddr(), ipHdr.DestinationAddr()
	} else {
		ipHdr := header.IPv6(packet)
		if !ipHdr.IsValid(len(packet)) || ipHdr.TransportProtocol() != header.UDPProtocolNumber {
			return
		}
		udpHdr, from, to = ipHdr.Payload(), ipHdr.SourceAddr(), ipHdr.DestinationAddr()
	}
	sum := header.PseudoHeaderChecksum(header.UDPProtocolNumber, from.AsSlice(), to.AsSlice(), udpHdr.Length())
	if udpHdr.Checksum() == 0 || checksum.Checksum(udpHdr, sum) != 0xffff {
		return
	}
	return netip.AddrPortFrom(from, udpHdr.SourcePort()), netip.AddrPortFrom(to, udpHdr.DestinationPort()), udpHdr.Payload(), true
}

func (s *detourServer) serveTunnel(writer http.ResponseWriter, request *http.Request) {
	s.noteName(request)
	if answer := s.answer.Load(); answer != nil {
		_, conn, _ := s.lastConn()
		(*answer)(writer, conn)
		return
	}
	if opener, _, _ := s.lastConn(); s.noteRequest(opener) && s.closes {
		s.access.Lock()
		end := s.ends[opener]
		s.access.Unlock()
		if end != nil { // there is none to close over the UDP of the helper
			end()
			<-request.Context().Done()
			return
		}
	}
	if s.early {
		opener, _, _ := s.lastConn()
		s.sendLarge(opener, 1452)
		time.Sleep(30 * time.Millisecond) // it is ahead of the reply
	}
	writer.WriteHeader(http.StatusOK)
	writer.(http.Flusher).Flush()
	stream := writer.(http3.HTTPStreamer).HTTPStream()
	defer stream.Close()
	defer stream.CancelRead(0)
	s.access.Lock()
	s.streams = append(s.streams, stream)
	s.access.Unlock()
	if s.probe {
		opener, conn, _ := s.lastConn()
		time.AfterFunc(50*time.Millisecond, func() { s.measured.probe(stream, opener) })
		go func() {
			for conn.Context().Err() == nil {
				if moved := conn.RemoteAddr().String(); moved != opener && (s.limited == nil || s.limited.isVerified(moved)) {
					if !s.holdDirect.Load() {
						s.sendLarge(moved, 1452)
					}
					return
				}
				time.Sleep(time.Millisecond)
			}
		}()
	}
	for {
		datagram, err := stream.ReceiveDatagram(request.Context())
		if err != nil {
			return
		}
		packet := append([]byte(nil), datagram[1:]...)
		if source, destination, content, isUDP := readUDP(packet); isUDP {
			payload := append([]byte(nil), content...)
			switch destination.Port() {
			case 53:
				question := new(dns.Msg)
				if question.Unpack(payload) != nil {
					continue
				}
				answer := new(dns.Msg).SetReply(question)
				answer.Answer = append(answer.Answer, &dns.A{Hdr: dns.RR_Header{Name: question.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60}, A: net.IPv4(104, 16, 0, 1)})
				payload, _ = answer.Pack()
			case 7:
			default:
				continue
			}
			headerSize := udpHeaderSizeLx(source.Addr())
			reply := make([]byte, 1+headerSize+len(payload))
			copy(reply[1+headerSize:], payload)
			encodeUDPLx(reply[1:], destination, source)
			_ = stream.SendDatagram(reply)
			continue
		}
		select {
		case s.packets <- packet:
		default:
		}
	}
}

// sendLarge sends a datagram QUIC drops: the size is all that matters here.
func (s *detourServer) sendLarge(to string, size int) {
	_, _ = s.transport.WriteTo(make([]byte, size), M.ParseSocksaddr(to).UDPAddr())
}

func (s *detourServer) lastConn() (opener string, conn *quic.Conn, isExit bool) {
	s.access.Lock()
	defer s.access.Unlock()
	if len(s.conns) == 0 {
		return "", nil, false
	}
	opener = s.openers[len(s.openers)-1]
	return opener, s.conns[len(s.conns)-1], s.exits[opener]
}

// directFlows counts the addresses past the temporary tunnel that have sent a
// packet with a short header, which a rehearsal does not.
func (s *detourServer) directFlows() (count int) {
	s.measured.access.Lock()
	defer s.measured.access.Unlock()
	for _, kinds := range s.measured.kinds {
		if slices.ContainsFunc(kinds, func(kind byte) bool { return kind&0x80 == 0 }) {
			count++
		}
	}
	return count
}

// noteRequest tells whether the request of a tunnel on the connection opened from
// there has come from inside the temporary tunnel. It may share a datagram with the
// end of the handshake.
func (s *detourServer) noteRequest(opener string) bool {
	flows := s.directFlows()
	s.access.Lock()
	defer s.access.Unlock()
	isInside := flows == s.flows[opener]
	s.inside[opener] = s.inside[opener] || isInside
	return isInside
}

// isInside tells that the connection opened from there has gone on inside the
// temporary tunnel after its handshake.
func (s *detourServer) isInside(opener string) bool {
	s.access.Lock()
	defer s.access.Unlock()
	return s.inside[opener]
}

// endTunnel ends the last tunnel and leaves its connection.
func (s *detourServer) endTunnel() {
	s.access.Lock()
	defer s.access.Unlock()
	s.streams[len(s.streams)-1].Close()
}

func (s *detourServer) connCount() int {
	s.access.Lock()
	defer s.access.Unlock()
	return len(s.conns)
}

// socksHelper is a socks5 proxy for TCP.
type socksHelper struct {
	listener net.Listener
	delay    time.Duration // of every byte, each way
	silent   atomic.Bool   // accepts and says nothing
	stuck    atomic.Bool   // takes nothing more from its clients
	stopped  chan struct{}
	refuses  bool                             // every request
	redirect func(dial int, to string) string // nil: where it is asked to
	// sniff, when set, makes it read the first TLS record as Xray does and go
	// where sniff says for the server name it has found, "" to close.
	sniff func(to string) string
	dials atomic.Int64

	access sync.Mutex
	conns  map[net.Conn]bool
	names  []string // the server name each sniffed connection has shown
}

func startSocksHelper(t *testing.T) *socksHelper {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	helper := &socksHelper{listener: listener, conns: make(map[net.Conn]bool), stopped: make(chan struct{})}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			helper.dials.Add(1)
			helper.access.Lock()
			helper.conns[conn] = true
			helper.access.Unlock()
			go helper.serve(conn, int(helper.dials.Load()))
		}
	}()
	t.Cleanup(func() {
		close(helper.stopped)
		helper.stop()
	})
	return helper
}

func (h *socksHelper) serve(conn net.Conn, dial int) {
	defer func() {
		conn.Close()
		h.access.Lock()
		delete(h.conns, conn)
		h.access.Unlock()
	}()
	if h.silent.Load() {
		_, _ = io.Copy(io.Discard, conn)
		return
	}
	request := make([]byte, 262)
	if _, err := io.ReadFull(conn, request[:2]); err != nil {
		return
	}
	if _, err := io.ReadFull(conn, request[:request[1]]); err != nil {
		return
	}
	_, _ = conn.Write([]byte{5, 0})
	if _, err := io.ReadFull(conn, request[:4]); err != nil {
		return
	}
	addressSize := map[byte]int{1: 4, 4: 16}[request[3]]
	if addressSize == 0 {
		return // C4: an address is what the helper is given
	}
	if _, err := io.ReadFull(conn, request[4:4+addressSize+2]); err != nil {
		return
	}
	address, _ := netip.AddrFromSlice(request[4 : 4+addressSize])
	to := netip.AddrPortFrom(address, binary.BigEndian.Uint16(request[4+addressSize:])).String()
	if h.redirect != nil {
		to = h.redirect(dial, to)
	}
	reply := []byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	if h.refuses {
		reply[1] = 1
		_, _ = conn.Write(reply)
		return
	}
	var first []byte
	if h.sniff != nil {
		_, _ = conn.Write(reply)
		reply = nil
		var name string
		first, name = readServerName(conn)
		h.access.Lock()
		h.names = append(h.names, name)
		h.access.Unlock()
		if name != "" {
			if to = h.sniff(to); to == "" {
				return
			}
		}
	}
	upstream, err := net.Dial("tcp", to)
	if err != nil {
		return
	}
	defer upstream.Close()
	_, _ = conn.Write(reply)
	up, flushUp := h.late(upstream)
	defer flushUp()
	_, _ = up.Write(first)
	go func() {
		down, flushDown := h.late(conn)
		_, _ = io.Copy(down, upstream)
		flushDown()
		// A close with unread data would reset the connection, and the client
		// might lose the last bytes of the server: a TLS alert.
		_ = conn.(*net.TCPConn).CloseWrite()
	}()
	buffer := make([]byte, 32*1024)
	for {
		n, err := conn.Read(buffer)
		if h.stuck.Load() {
			<-h.stopped
			return
		}
		if err != nil {
			return
		}
		if _, err = up.Write(buffer[:n]); err != nil {
			return
		}
	}
}

type lateChunk struct {
	due     time.Time
	content []byte
}

// lateWriter passes what it takes on after the delay.
type lateWriter struct {
	delay  time.Duration
	chunks chan lateChunk
}

func (w *lateWriter) Write(p []byte) (int, error) {
	w.chunks <- lateChunk{time.Now().Add(w.delay), append([]byte(nil), p...)}
	return len(p), nil
}

// late returns writer behind the delay of the helper and the func that waits for
// the last of it.
func (h *socksHelper) late(writer io.Writer) (io.Writer, func()) {
	if h.delay == 0 {
		return writer, func() {}
	}
	late := &lateWriter{h.delay, make(chan lateChunk, 1024)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for chunk := range late.chunks {
			time.Sleep(time.Until(chunk.due))
			_, _ = writer.Write(chunk.content)
		}
	}()
	return late, func() {
		close(late.chunks)
		<-done
	}
}

// readServerName reads the first TLS record and the server name in it, if it is
// there whole.
func readServerName(conn net.Conn) (record []byte, name string) {
	record = make([]byte, 5)
	if _, err := io.ReadFull(conn, record); err != nil {
		return nil, ""
	}
	record = append(record, make([]byte, int(record[3])<<8|int(record[4]))...)
	if _, err := io.ReadFull(conn, record[5:]); err != nil {
		return nil, ""
	}
	if found := tf.IndexTLSServerName(record); found != nil {
		name = string(record[found.Index : found.Index+found.Length])
	}
	return record, name
}

func (h *socksHelper) sniffed() []string {
	h.access.Lock()
	defer h.access.Unlock()
	return slices.Clone(h.names)
}

func (h *socksHelper) open() int {
	h.access.Lock()
	defer h.access.Unlock()
	return len(h.conns)
}

func (h *socksHelper) breakAll() {
	h.access.Lock()
	defer h.access.Unlock()
	for conn := range h.conns {
		conn.Close()
	}
}

func (h *socksHelper) stop() {
	h.listener.Close()
	h.breakAll()
}

type detourOutbound struct {
	N.Dialer
	adapter.Outbound
	open atomic.Int64 // connections the endpoint has not closed
	udp  *helperUDP   // nil when it names no UDP
	note func(at string)
}

type detourOutboundConn struct {
	net.Conn
	outbound *detourOutbound
	once     sync.Once
}

func (c *detourOutboundConn) Close() error {
	c.once.Do(func() { c.outbound.open.Add(-1) })
	return c.Conn.Close()
}

func (o *detourOutbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	dial := o.Dialer.DialContext
	if N.NetworkName(network) == N.NetworkUDP {
		dial = o.udp.dial
	}
	if o.note != nil {
		o.note(N.NetworkName(network))
	}
	conn, err := dial(ctx, network, destination)
	if err != nil {
		return nil, err
	}
	o.open.Add(1)
	return &detourOutboundConn{Conn: conn, outbound: o}, nil
}

func (o *detourOutbound) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return o.Dialer.ListenPacket(ctx, destination)
}

func (o *detourOutbound) Type() string { return "socks" }
func (o *detourOutbound) Tag() string  { return detourHelperTag }

func (o *detourOutbound) Network() []string {
	if o.udp != nil {
		return []string{N.NetworkTCP, N.NetworkUDP}
	}
	return []string{N.NetworkTCP}
}

type detourOutbounds struct {
	adapter.OutboundManager
	helper adapter.Outbound
}

func (o *detourOutbounds) BindReference(reference option.OutboundReference, tag *string) error {
	*tag = reference.Tag
	return nil
}

func (m *detourOutbounds) Outbound(tag string) (adapter.Outbound, bool) {
	return m.helper, tag == detourHelperTag
}

// directLines is the direct line of the endpoint: it counts what leaves it and
// may be deaf or, towards the endpoint, lose what is above 1312 bytes.
type directLines struct {
	N.Dialer
	blocked atomic.Bool
	narrow  atomic.Bool
	mutes   int // so many first lines bring one datagram QUIC cannot read and no more, the rehearsal apart
	onDial  func(conn *movableConnLx)
	note    func(at string)
	isExit  func(address string) bool
	open    atomic.Int64 // sockets the endpoint has not closed

	rehearsals rehearsalIDs

	access sync.Mutex
	ports  []string
	wide   []bool // what the opening knew at the move (O5)
}

func (d *directLines) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	moving := ctx.Value(detourOpeningKeyLx{}).(*detourOpeningLx).conn
	if d.onDial != nil {
		d.onDial(moving)
	}
	if d.note != nil {
		d.note("direct")
	}
	conn, err := d.Dialer.DialContext(ctx, network, destination)
	// The system may give the port of an exit closed since, and the server would
	// take the line for that exit.
	for err == nil && d.isExit(conn.LocalAddr().String()) {
		defer conn.Close() // or the next one may get the same port
		conn, err = d.Dialer.DialContext(ctx, network, destination)
	}
	if err != nil {
		return nil, err
	}
	d.access.Lock()
	defer d.access.Unlock()
	d.ports = append(d.ports, conn.LocalAddr().String())
	d.wide = append(d.wide, moving.wide)
	d.open.Add(1)
	return &directLinesConn{Conn: conn, lines: d, isMute: len(d.ports) <= d.mutes}, nil
}

func (d *directLines) last() (port string, wide bool) {
	d.access.Lock()
	defer d.access.Unlock()
	if len(d.ports) == 0 {
		return "", false
	}
	return d.ports[len(d.ports)-1], d.wide[len(d.wide)-1]
}

func (d *directLines) count() int {
	d.access.Lock()
	defer d.access.Unlock()
	return len(d.ports)
}

type directLinesConn struct {
	net.Conn
	lines  *directLines
	isMute bool
	hasOne bool // the reader's alone
	once   sync.Once
}

func (c *directLinesConn) Close() error {
	c.once.Do(func() { c.lines.open.Add(-1) })
	return c.Conn.Close()
}

func (c *directLinesConn) Write(p []byte) (int, error) {
	if c.lines.blocked.Load() {
		return len(p), nil
	}
	c.lines.rehearsals.note(p)
	return c.Conn.Write(p)
}

func (c *directLinesConn) Read(p []byte) (int, error) {
	for {
		n, err := c.Conn.Read(p)
		if err == nil && c.lines.rehearsals.owns(p[:n]) {
			return n, nil
		}
		if err == nil && c.isMute {
			if c.hasOne {
				continue
			}
			clear(p[:n]) // it may hold the answer to the question of the move
		}
		c.hasOne = c.hasOne || err == nil // the rehearsal ends its reads with a deadline
		if err != nil || n <= 1312 || !c.lines.narrow.Load() {
			return n, err
		}
	}
}

// detourJournal keeps the lines of the endpoint.
type detourJournal struct {
	log.ContextLogger
	access sync.Mutex
	lines  []string
}

func (j *detourJournal) add(level string, args ...any) {
	j.access.Lock()
	defer j.access.Unlock()
	j.lines = append(j.lines, level+" "+F.ToString(args...))
}

func (j *detourJournal) Debug(args ...any) { j.add("DEBUG", args...) }
func (j *detourJournal) Info(args ...any)  { j.add("INFO", args...) }
func (j *detourJournal) Warn(args ...any)  { j.add("WARN", args...) }
func (j *detourJournal) Error(args ...any) { j.add("ERROR", args...) }

func (j *detourJournal) all() string {
	j.access.Lock()
	defer j.access.Unlock()
	return strings.Join(j.lines, "\n")
}

func (j *detourJournal) count(text string) int { return strings.Count(j.all(), text) }

type detourStand struct {
	*widthStand
	server  *detourServer
	helper  *socksHelper
	through *detourOutbound // the helper as the endpoint sees it
	udp     *helperUDP      // set by prepare for a helper with UDP
	scope   *adapter.Scope
	direct  *directLines
	journal *detourJournal
	begun   time.Time
	slept   atomic.Int64 // how far the wall clock of the endpoint has outrun the monotonic one

	stageAccess sync.Mutex
	stages      []string // what is dialed and the step the status names then (S7)
}

func (s *detourStand) noteStage(at string) {
	stage := s.endpoint.MASQUEStatus().HandshakeDetourStage
	s.stageAccess.Lock()
	defer s.stageAccess.Unlock()
	s.stages = append(s.stages, at+" "+stage)
}

func (s *detourStand) stageLog() []string {
	s.stageAccess.Lock()
	defer s.stageAccess.Unlock()
	return slices.Clone(s.stages)
}

type detourOptions struct {
	domain    string // the name of the server, and no server_name in its tls
	probe     bool   // the server sends a large datagram before the move
	node      string // more keys of the endpoint
	handshake string // and of its block handshake
	mode      string // of the block; h2 when empty
	tls       string // the keys of its tls that name the server's key
	moreTLS   string // and more of them, after a comma
	idle      time.Duration
	warp      bool // as `profile: cloudflare` marks it
	guard     *lxsniffguard.Guard
	limited   *limitedConn
	ipv6      bool // the server is on IPv6
	prepare   func(stand *detourStand)
	lifeTime  time.Duration // O17
}

func newDetourStand(t *testing.T, options detourOptions) *detourStand {
	t.Helper()
	var limits []*limitedConn
	if options.limited != nil {
		limits = append(limits, options.limited)
	}
	host := "127.0.0.1"
	if options.ipv6 {
		host = "::1"
	}
	stand := &detourStand{
		server:  startDetourServerOn(t, host, options.probe, limits...),
		helper:  startSocksHelper(t),
		journal: &detourJournal{ContextLogger: log.NewNOPFactory().Logger()},
	}
	stand.server.access.Lock()
	stand.server.detoured = true
	stand.server.access.Unlock()
	stand.direct = &directLines{note: stand.noteStage, isExit: stand.server.isExit}
	if options.prepare != nil {
		options.prepare(stand)
	}
	ctx := service.ContextWith[adapter.NetworkManager](context.Background(), keepAliveTestNetwork{})
	if stand.udp != nil {
		stand.udp.server = stand.server
	}
	stand.through = &detourOutbound{udp: stand.udp, note: stand.noteStage, Dialer: socks.NewClient(N.SystemDialer, M.SocksaddrFromNet(stand.helper.listener.Addr()), socks.Version5, "", "")}
	ctx = service.ContextWith[adapter.OutboundManager](ctx, &detourOutbounds{helper: stand.through})
	if options.guard != nil {
		ctx = lxsniffguard.ContextWith(ctx, options.guard)
	}
	server, serverName := host, `"server_name": "example.com", `
	if options.domain != "" {
		server, serverName = options.domain, ""
		ctx = service.ContextWith[adapter.DNSRouter](ctx, &detourDNS{addresses: []netip.Addr{netip.MustParseAddr(host)}})
		ctx = service.ContextWith[adapter.DNSTransportManager](ctx, detourDNSTransports{})
	}
	resolved, err := option.ResolveLX(&option.Options{LX: &option.LXOptions{MASQUE: &option.LXMASQUEOptions{IdleTimeout: badoption.Duration(options.idle)}}})
	require.NoError(t, err)
	ctx = service.ContextWithPtr(ctx, resolved)
	tlsKeys := options.tls
	if tlsKeys == "" {
		tlsKeys = `"certificate_public_key_sha256": "` + stand.server.publicKey + `"`
	}
	mode := cmp.Or(options.mode, "h2")
	var endpointOptions option.MASQUEClientEndpointOptions
	require.NoError(t, json.UnmarshalContext(ctx, []byte(`{"server": "`+server+`", "server_port": `+strconv.Itoa(int(stand.server.address.Port))+`,
		"address": ["172.16.0.2/32", "2606:4700:110::2/128"], "http2_connect_mode": "plain", "mtu": 1280,
		"handshake": {"detour": "`+detourHelperTag+`", "mode": "`+mode+`"`+options.handshake+`},
		"tls": {"enabled": true, `+serverName+tlsKeys+options.moreTLS+`}`+warpNodeLx+options.node+`}`), &endpointOptions))
	endpointOptions.WARP = options.warp
	created, err := NewClientEndpoint(ctx, nil, stand.journal, "warp", endpointOptions)
	require.NoError(t, err)
	stand.widthStand = &widthStand{endpoint: created.(*ClientEndpoint), packets: stand.server.packets}
	stand.direct.Dialer = &staleDialer{stand.endpoint.handshakeDetour.direct, stand.server}
	stand.endpoint.handshakeDetour.direct = stand.direct
	stand.endpoint.handshakeDetour.now = func() time.Time { return time.Now().Add(time.Duration(stand.slept.Load())) }
	if options.lifeTime > 0 {
		stand.endpoint.handshakeDetour.lifeTime = options.lifeTime
	}
	scope := adapter.NewScope(ctx, stand.journal)
	stand.scope = scope
	t.Cleanup(func() { scope.Close() })
	require.NoError(t, stand.endpoint.Start(adapter.StartStateInitialize, scope))
	stand.begun = time.Now()
	require.NoError(t, stand.endpoint.Start(adapter.StartStatePostStart, scope))
	return stand
}

// requireUp waits for the tunnel and checks an opening from the outside: the
// server saw the connection opened from the exit of the temporary tunnel and
// then on the direct line; the temporary tunnel is closed; traffic passes both
// ways; the full MSS is in force on a connection that is wide by O5, the small one
// on any other.
func (s *detourStand) requireUp(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	require.NoError(t, s.endpoint.client.WaitSessionLx(ctx, false), "%s", s.journal.all())
	opener, conn, isExit := s.server.lastConn()
	require.True(t, isExit, "opened from %s", opener)
	port, wide := s.direct.last()
	require.NotEqual(t, opener, port)
	require.Eventually(t, func() bool { return conn.RemoteAddr().String() == port }, 5*time.Second, 5*time.Millisecond)
	require.Eventually(t, func() bool { return s.helper.open() == 0 }, 5*time.Second, 5*time.Millisecond, "the temporary tunnel is closed")
	s.requireEcho(t)
	want := uint16(narrowMSSLx)
	if wide {
		want = 1220
	}
	require.Equal(t, want, s.forward(t, header.TCPFlagSyn, 1220))
	status := s.endpoint.MASQUEStatus()
	require.Equal(t, adapter.EndpointStateUp, status.State)
	require.Equal(t, "h3", status.Transport)
	require.Equal(t, detourHelperTag, status.HandshakeDetour)
}

func (s *detourStand) requireEcho(t *testing.T) {
	t.Helper()
	conn, err := s.endpoint.DialContext(t.Context(), N.NetworkUDP, M.ParseSocksaddr("192.0.2.1:7"))
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	for _, size := range []int{10, 1000} {
		_, err = conn.Write(make([]byte, size))
		require.NoError(t, err)
		n, err := conn.Read(make([]byte, 2048))
		require.NoError(t, err)
		require.Equal(t, size, n)
	}
}

// requireFailed waits for the first failed opening and returns its error.
func (s *detourStand) requireFailed(t *testing.T) string {
	t.Helper()
	require.Eventually(t, func() bool { return s.endpoint.MASQUEStatus().LastError != "" }, 20*time.Second, 5*time.Millisecond, "%s", s.journal.all())
	status := s.endpoint.MASQUEStatus()
	require.Empty(t, status.HandshakeDetour)
	require.Empty(t, status.Transport)
	// The line follows the status, not under one lock.
	require.Eventually(t, func() bool { return s.journal.count("ERROR connection closed: "+status.LastError) > 0 }, 5*time.Second, time.Millisecond, "%s", s.journal.all())
	return status.LastError
}

// Scenarios 1 and 7, acceptance 2: the opening, the traffic after the helper is
// gone, and the journal.
func TestHandshakeDetour(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true})
	stand.requireUp(t)
	stand.helper.stop()
	stand.requireEcho(t)
	port, _ := stand.direct.last()
	require.Equal(t, strings.Join([]string{
		"INFO handshake detour helper: opening through a temporary tunnel over HTTP/2: handshake.mode is h2",
		"DEBUG handshake detour helper: carrier open",
		"DEBUG handshake through helper: large packet of WARP before the move: true, waited N ms",
		"DEBUG handshake through helper done, moving to the direct line",
		"INFO handshake on the direct line before the move done in N ms",
		"INFO moved to the direct line, " + port + " -> " + stand.server.address.String(),
		"INFO tunnel established over h3",
	}, "\n"), regexp.MustCompile(`\d+ ms`).ReplaceAllString(strings.Join(slices.DeleteFunc(strings.Split(stand.journal.all(), "\n"), func(line string) bool {
		// These two come when the datagram does, before or after the move is proven.
		return strings.Contains(line, "large datagram on the direct line") || strings.Contains(line, widePathLineLx)
	})[:7], "\n"), "N ms"))
}

// O5: the result of the wait for a large datagram is known at the move; without
// one the move waits a second and goes on, and the line is not checked.
func TestHandshakeDetourLargeDatagram(t *testing.T) {
	t.Parallel()
	for _, probe := range []bool{true, false} {
		t.Run(strconv.FormatBool(probe), func(t *testing.T) {
			t.Parallel()
			stand := newDetourStand(t, detourOptions{probe: probe})
			stand.requireUp(t)
			port, wide := stand.direct.last()
			require.Equal(t, probe, wide)
			if !probe {
				require.GreaterOrEqual(t, stand.endpoint.MASQUEStatus().ConnectedSince.Sub(stand.begun), time.Second)
			}
			// W2, W3: one large datagram on the direct line has made the wide
			// connection use the full size; any number changes nothing on the
			// narrow one.
			for range 10 {
				stand.server.sendLarge(port, 1333)
			}
			require.Eventually(t, func() bool {
				return stand.journal.count("large datagram on the direct line: ") == directLargeLx
			}, 5*time.Second, time.Millisecond)
			require.Zero(t, stand.journal.count(narrowLineLx))
			require.Equal(t, 1, stand.server.connCount())
			want, lines := uint16(narrowMSSLx), 0
			if probe {
				want, lines = 1220, 1
			}
			require.Equal(t, want, stand.forward(t, header.TCPFlagSyn, 1220))
			require.Equal(t, want, stand.dial(t))
			require.Equal(t, lines, strings.Count(stand.journal.all(), widePathLineLx))
			require.Contains(t, stand.journal.all(), "large packet of WARP before the move: "+strconv.FormatBool(probe))
			stand.endpoint.InterfaceUpdated(t.Context())
			require.Eventually(t, func() bool { return stand.server.connCount() == 2 }, 5*time.Second, time.Millisecond)
			stand.requireUp(t)
		})
	}
}

// F1, F4, scenario 2: the helper refuses, nothing leaves the direct line.
func TestHandshakeDetourHelperRefuses(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{prepare: func(stand *detourStand) { stand.helper.stop() }})
	message := stand.requireFailed(t)
	require.True(t, strings.HasPrefix(message, "handshake detour helper: "), message)
	require.Contains(t, message, "connection refused")
	require.Equal(t, adapter.EndpointStateDown, stand.endpoint.MASQUEStatus().State)
	time.Sleep(1500 * time.Millisecond) // the next attempt
	require.Zero(t, stand.direct.count())
	require.Zero(t, stand.server.connCount())
}

// F1, scenario 15: the helper accepts and says nothing.
func TestHandshakeDetourHelperSilent(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{prepare: func(stand *detourStand) { stand.helper.silent.Store(true) }})
	require.Equal(t, "handshake detour helper: the temporary tunnel did not open in time", stand.requireFailed(t))
	require.InDelta(t, 15, time.Since(stand.begun).Seconds(), 2)
	require.Zero(t, stand.direct.count())
	require.Eventually(t, func() bool { return stand.helper.open() == 0 || stand.helper.dials.Load() > 1 }, 5*time.Second, 5*time.Millisecond)
}

// O2, scenario 4: a server that is not WARP answers the temporary tunnel.
func TestHandshakeDetourForeignServer(t *testing.T) {
	t.Parallel()
	t.Run("once", func(t *testing.T) {
		t.Parallel()
		foreign := startDetourServer(t, false)
		stand := newDetourStand(t, detourOptions{probe: true, prepare: func(stand *detourStand) {
			stand.helper.redirect = func(dial int, to string) string {
				if dial == 1 {
					return foreign.address.String()
				}
				return to
			}
		}})
		stand.requireUp(t)
		require.Equal(t, int64(2), stand.helper.dials.Load())
		require.NotContains(t, stand.journal.all(), "ERROR")
	})
	t.Run("always", func(t *testing.T) {
		t.Parallel()
		_, otherKey := detourCertificate(t)
		stand := newDetourStand(t, detourOptions{tls: `"certificate_public_key_sha256": "` + otherKey + `"`})
		message := stand.requireFailed(t)
		require.Equal(t, int64(6), stand.helper.dials.Load())
		require.True(t, strings.HasPrefix(message, "handshake detour helper: the server that answered is not WARP, 6 tries: "), message)
		require.Contains(t, message, foreignServerError)
		require.Zero(t, stand.direct.count())
	})
}

// F2: the temporary tunnel is open, the server does not answer inside it.
func TestHandshakeDetourServerSilent(t *testing.T) {
	t.Parallel()
	drop := func(stand *detourStand) { stand.server.dropCarried.Store(true) }
	t.Run("timeout", func(t *testing.T) {
		t.Parallel()
		stand := newDetourStand(t, detourOptions{prepare: drop})
		message := stand.requireFailed(t)
		require.True(t, strings.HasPrefix(message, "handshake through helper: "), message)
		require.NotContains(t, message, "HTTP/3 unavailable")
		require.Zero(t, stand.direct.count())
		require.Eventually(t, func() bool { return stand.helper.open() == 0 }, 5*time.Second, 5*time.Millisecond)
	})
	t.Run("the carrier breaks", func(t *testing.T) {
		t.Parallel()
		stand := newDetourStand(t, detourOptions{prepare: drop})
		require.Eventually(t, func() bool { return strings.Contains(stand.journal.all(), "carrier open") }, 5*time.Second, time.Millisecond)
		stand.helper.breakAll()
		message := stand.requireFailed(t)
		require.True(t, strings.HasPrefix(message, "handshake detour helper: the temporary tunnel broke: "), message)
		require.Less(t, time.Since(stand.begun), 4*time.Second)
	})
}

// F3, O8, scenario 3: UDP is blocked on the direct line. The whole move is on one
// socket, then both the connection and the temporary tunnel end.
func TestHandshakeDetourDirectLineBlocked(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: func(stand *detourStand) { stand.direct.blocked.Store(true) }})
	require.Equal(t, detourMoveError, stand.requireFailed(t))
	require.InDelta(t, 5, time.Since(stand.begun).Seconds(), 1)
	_, conn, _ := stand.server.lastConn()
	require.Equal(t, 1, stand.direct.count())
	require.Eventually(t, func() bool { return conn.Context().Err() != nil }, 2*time.Second, 5*time.Millisecond, "the server is told")
	stand.direct.blocked.Store(false)
	stand.requireUp(t)
}

// O10, S4, scenarios 5, 6 and 10: a wake and a network change open the tunnel
// through the helper again.
func TestHandshakeDetourReopens(t *testing.T) {
	t.Parallel()
	t.Run("network change", func(t *testing.T) {
		t.Parallel()
		stand := newDetourStand(t, detourOptions{probe: true})
		stand.requireUp(t)
		stand.endpoint.InterfaceUpdated(t.Context())
		stand.requireUp(t)
		require.Equal(t, int64(2), stand.helper.dials.Load())
		require.Equal(t, 2, stand.server.connCount())
		require.NotContains(t, stand.journal.all(), "ERROR")
	})
	t.Run("sleep", func(t *testing.T) {
		t.Parallel()
		stand := newDetourStand(t, detourOptions{probe: true, idle: 3 * time.Second})
		stand.requireUp(t)
		require.Eventually(t, func() bool { return stand.endpoint.MASQUEStatus().State == adapter.EndpointStateAsleep }, 10*time.Second, 5*time.Millisecond)
		require.Empty(t, stand.endpoint.MASQUEStatus().HandshakeDetour)
		_, conn, _ := stand.server.lastConn()
		require.Eventually(t, func() bool { return conn.Context().Err() != nil }, 5*time.Second, 5*time.Millisecond)
		stand.requireEcho(t) // the dial wakes it
		require.Equal(t, int64(2), stand.helper.dials.Load())
	})
	t.Run("network change in the middle", func(t *testing.T) {
		t.Parallel()
		stand := newDetourStand(t, detourOptions{probe: true, prepare: func(stand *detourStand) { stand.helper.silent.Store(true) }})
		require.Eventually(t, func() bool { return stand.helper.open() == 1 }, 5*time.Second, time.Millisecond)
		stand.helper.silent.Store(false)
		changed := time.Now()
		stand.endpoint.InterfaceUpdated(t.Context())
		stand.requireUp(t)
		require.Less(t, time.Since(changed), 5*time.Second)
		require.NotContains(t, stand.journal.all(), "ERROR")
	})
	t.Run("network change while moving", func(t *testing.T) {
		t.Parallel()
		stand := newDetourStand(t, detourOptions{probe: true, prepare: func(stand *detourStand) { stand.direct.blocked.Store(true) }})
		require.Eventually(t, func() bool { return stand.direct.count() == 1 }, 5*time.Second, time.Millisecond)
		stand.direct.blocked.Store(false)
		stand.endpoint.InterfaceUpdated(t.Context())
		stand.requireUp(t)
		require.Zero(t, stand.journal.count(rehearsalTurned))
		require.NotContains(t, stand.journal.all(), "ERROR")
	})
	t.Run("sleep in the middle", func(t *testing.T) {
		t.Parallel()
		stand := newDetourStand(t, detourOptions{prepare: func(stand *detourStand) { stand.helper.silent.Store(true) }})
		require.Eventually(t, func() bool { return stand.helper.open() == 1 }, 5*time.Second, time.Millisecond)
		stand.endpoint.client.Suspend()
		require.Eventually(t, func() bool { return stand.helper.open() == 0 }, 5*time.Second, time.Millisecond)
		require.Zero(t, stand.direct.count())
	})
}

// detourDNS answers the lookup of the server.
type detourDNS struct {
	adapter.DNSRouter
	asked     []C.DomainStrategy
	addresses []netip.Addr
	err       error // when there is none of the family
}

type detourDNSTransports struct{ adapter.DNSTransportManager }

func (detourDNSTransports) Transports() []adapter.DNSTransport { return nil }
func (detourDNSTransports) Default() adapter.DNSTransport      { return nil }

func (d *detourDNS) Lookup(ctx context.Context, domain string, options adapter.DNSQueryOptions) ([]netip.Addr, error) {
	d.asked = append(d.asked, options.Strategy)
	addresses := slices.DeleteFunc(slices.Clone(d.addresses), func(address netip.Addr) bool {
		return address.Is4() != (options.Strategy == C.DomainStrategyIPv4Only)
	})
	if len(addresses) == 0 {
		return nil, d.err
	}
	return addresses, nil
}

// pastDeadline is a context in the moment between its deadline and its end.
type pastDeadline struct{ context.Context }

func (pastDeadline) Deadline() (time.Time, bool) { return time.Now().Add(-time.Millisecond), true }

// F1: a socket that ends on the deadline a moment before the context does gives
// the same error.
func TestHandshakeDetourDeadlineFirst(t *testing.T) {
	t.Parallel()
	opening := new(detourOpeningLx)
	ctx := pastDeadline{context.WithValue(t.Context(), detourOpeningKeyLx{}, opening)}
	_, err := (&handshakeDetourLx{helper: "jump"}).DialContext(ctx, N.NetworkUDP, M.ParseSocksaddr("192.0.2.1:443"))
	require.EqualError(t, err, "handshake detour jump: the temporary tunnel did not open in time")
	require.Equal(t, err, opening.err)
}

// The temporary tunnel dials the address of the server, but names it as the main
// one does: by its domain, in the request and in the TLS.
func TestHandshakeDetourDomainServer(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{domain: "example.com"})
	stand.requireUp(t)
	stand.server.access.Lock()
	defer stand.server.access.Unlock()
	name := "example.com:" + strconv.Itoa(int(stand.server.address.Port)) + " example.com"
	require.Equal(t, []string{name, name}, stand.server.names)
}

// C4: a domain is looked up to IPv4, and to IPv6 when DNS says there is none.
func TestHandshakeDetourResolve(t *testing.T) {
	t.Parallel()
	resolver := &detourDNS{addresses: []netip.Addr{netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("192.0.2.7")}}
	ctx := service.ContextWith[adapter.NetworkManager](context.Background(), keepAliveTestNetwork{})
	ctx = service.ContextWith[adapter.DNSRouter](ctx, resolver)
	ctx = service.ContextWith[adapter.DNSTransportManager](ctx, detourDNSTransports{})
	detour := &handshakeDetourLx{ctx: ctx}
	server, err := detour.resolve(t.Context(), M.ParseSocksaddrHostPort("engage.example", 443))
	require.NoError(t, err)
	require.Equal(t, "192.0.2.7:443", server.String())
	require.Equal(t, []C.DomainStrategy{C.DomainStrategyIPv4Only}, resolver.asked)
	only6 := resolver.addresses[:1]
	for _, empty := range []error{nil, sbDNS.ErrEmptyResultLx, sbDNS.RcodeNameError} {
		if empty != nil {
			empty = E.Cause(empty, "lookup engage.example") // as the router gives it
		}
		resolver.addresses, resolver.err, resolver.asked = only6, empty, nil
		server, err = detour.resolve(t.Context(), M.ParseSocksaddrHostPort("engage.example", 443))
		require.NoError(t, err)
		require.Equal(t, "[2001:db8::1]:443", server.String())
		require.Equal(t, []C.DomainStrategy{C.DomainStrategyIPv4Only, C.DomainStrategyIPv6Only}, resolver.asked)
		resolver.addresses = nil
		_, err = detour.resolve(t.Context(), M.ParseSocksaddrHostPort("engage.example", 443))
		require.EqualError(t, err, "the server has no IPv4 or IPv6 address: engage.example")
	}
	// A lookup that failed says nothing about the addresses.
	for _, failed := range []error{context.DeadlineExceeded, sbDNS.RcodeError(dns.RcodeServerFailure), io.EOF} {
		resolver.addresses, resolver.err, resolver.asked = only6, failed, nil
		_, err = detour.resolve(t.Context(), M.ParseSocksaddrHostPort("engage.example", 443))
		require.EqualError(t, err, "resolve the server: "+failed.Error())
		require.Equal(t, []C.DomainStrategy{C.DomainStrategyIPv4Only}, resolver.asked)
	}
	server, err = detour.resolve(t.Context(), M.ParseSocksaddr("[2001:db8::2]:443"))
	require.NoError(t, err)
	require.Equal(t, "[2001:db8::2]:443", server.String())
	server, err = detour.resolve(t.Context(), M.ParseSocksaddr("192.0.2.8:443"))
	require.NoError(t, err)
	require.Equal(t, "192.0.2.8:443", server.String())
}

// O3 and C3: no IPv4 address in the tunnel, no way around the helper.
func TestHandshakeDetourNoIPv4Address(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{node: `, "address": ["2606:4700:110::2/128"]`})
	require.Equal(t, "handshake detour helper: the tunnel has no IPv4 address", stand.requireFailed(t))
	require.Zero(t, stand.helper.dials.Load())
	require.Zero(t, stand.direct.count())
}

// The question and the filter of its late answers: only the answer is taken
// out, and only for a while. Its port is not one of the user's connections.
func TestPathQuestion(t *testing.T) {
	t.Parallel()
	local := netip.MustParseAddr("172.16.0.2")
	question, err := newPathQuestionLx(local)
	require.NoError(t, err)
	require.Len(t, question.datagram, pathAnswerSizeLx(local))
	require.Less(t, question.local.Port(), uint16(32768))
	require.False(t, question.isAnswer(question.datagram), "the question itself")
	payload, matched := decodeUDPLx(question.datagram[1:], question.local, pathQuestionServerLx)
	require.True(t, matched)
	message := new(dns.Msg)
	require.NoError(t, message.Unpack(payload))
	require.Equal(t, "cloudflare.com.", message.Question[0].Name)
	require.Equal(t, dns.TypeA, message.Question[0].Qtype)
	answer := func(source netip.AddrPort, destination netip.AddrPort, id uint16) []byte {
		reply := new(dns.Msg).SetReply(message)
		reply.Id = id
		content, err := reply.Pack()
		require.NoError(t, err)
		datagram := make([]byte, 1+udp4HeaderSizeLx+len(content))
		copy(datagram[1+udp4HeaderSizeLx:], content)
		encodeUDP4Lx(datagram[1:], source, destination)
		return datagram
	}
	own := answer(pathQuestionServerLx, question.local, question.id)
	require.True(t, question.isAnswer(own))
	others := [][]byte{
		answer(pathQuestionServerLx, netip.AddrPortFrom(local, 40000), question.id),
		answer(netip.MustParseAddrPort("8.8.8.8:53"), question.local, question.id),
		answer(pathQuestionServerLx, question.local, question.id+1),
		{0},
		{},
		own[:20],
	}
	stream := &pathQuestionStreamLx{DatagramStream: &datagramList{list: append([][]byte{own}, append(others, own)...)}, question: question, until: time.Now().Add(time.Minute)}
	for _, other := range others {
		got, err := stream.ReceiveDatagram(t.Context())
		require.NoError(t, err)
		require.Equal(t, other, got)
	}
	_, err = stream.ReceiveDatagram(t.Context())
	require.ErrorIs(t, err, io.EOF)
	stream = &pathQuestionStreamLx{DatagramStream: &datagramList{list: [][]byte{own}}, question: question}
	got, err := stream.ReceiveDatagram(t.Context())
	require.NoError(t, err)
	require.Equal(t, own, got)
	require.Nil(t, stream.question)
}

type datagramList struct {
	transportHTTP.DatagramStream
	list [][]byte
}

func (l *datagramList) ReceiveDatagram(context.Context) ([]byte, error) {
	if len(l.list) == 0 {
		return nil, io.EOF
	}
	datagram := l.list[0]
	l.list = l.list[1:]
	return datagram, nil
}

// The socket under QUIC keeps its read deadline over the move, and what the pump
// took comes before what is read from the line itself.
func TestMovableConnDeadline(t *testing.T) {
	t.Parallel()
	peer, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	defer peer.Close()
	conn := newMovableConnLx(M.SocksaddrFromNet(peer.LocalAddr()).AddrPort(), netip.MustParseAddrPort("172.16.0.2:20000"), 1331)
	defer conn.Close()
	require.NoError(t, conn.WriteInboundBuffers([]*buf.Buffer{buf.As(make([]byte, 5))}), "not a packet")
	read := func() (int, error) { return conn.Read(make([]byte, 100)) }
	require.NoError(t, conn.SetReadDeadline(time.Now()))
	_, err = read()
	require.True(t, err.(net.Error).Timeout())
	require.NoError(t, conn.SetReadDeadline(time.Time{}))

	line, err := net.DialUDP("udp4", nil, peer.LocalAddr().(*net.UDPAddr))
	require.NoError(t, err)
	conn.bind(line)
	send := func(size int) {
		_, err := peer.WriteToUDP(make([]byte, size), line.LocalAddr().(*net.UDPAddr))
		require.NoError(t, err)
	}
	send(10)
	require.Eventually(t, func() bool { return len(conn.received) == 1 }, 5*time.Second, time.Millisecond)
	conn.settle()
	send(20)
	for _, want := range []int{10, 20} {
		n, err := read()
		require.NoError(t, err)
		require.Equal(t, want, n)
	}
	require.NoError(t, conn.SetReadDeadline(time.Now()))
	_, err = read()
	require.True(t, err.(net.Error).Timeout())
	require.NoError(t, conn.Close())
	_, err = conn.Write(nil)
	require.ErrorIs(t, err, net.ErrClosed)
}

// staleDialer takes the port of a closed exit whenever there is one.
type staleDialer struct {
	N.Dialer
	server *detourServer
}

func (d *staleDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	d.server.access.Lock()
	var exits []string
	for address := range d.server.exits {
		exits = append(exits, address)
	}
	d.server.access.Unlock()
	for _, address := range exits {
		conn, err := (&net.Dialer{LocalAddr: M.ParseSocksaddr(address).UDPAddr()}).DialContext(ctx, "udp", destination.String())
		if err == nil {
			return conn, nil
		}
	}
	return d.Dialer.DialContext(ctx, network, destination)
}
