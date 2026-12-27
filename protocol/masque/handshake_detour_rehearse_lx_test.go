//go:build with_quic

package masque

import (
	"crypto/ecdsa"
	stdtls "crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 204 — O17, the whole handshake on the direct line before the move, on the
// stand of handshake_detour_lx_test.go.

// rehearsalIDs knows the datagrams of these handshakes: past the temporary
// tunnel they alone have long headers.
type rehearsalIDs struct {
	access sync.Mutex
	known  map[[7]byte]bool // the source IDs without the last byte
}

// note takes a datagram of the client and tells whether it is of a rehearsal.
func (r *rehearsalIDs) note(datagram []byte) bool {
	if len(datagram) < 6 || datagram[0]&0x80 == 0 {
		return false
	}
	source := datagram[6+int(datagram[5]):]
	if source[0] != 8 {
		return false
	}
	r.access.Lock()
	defer r.access.Unlock()
	if r.known == nil {
		r.known = make(map[[7]byte]bool)
	}
	r.known[[7]byte(source[1:8])] = true
	return true
}

// owns is for a datagram of the server.
func (r *rehearsalIDs) owns(datagram []byte) bool {
	if len(datagram) < 14 {
		return false
	}
	id := datagram[1:8]
	if datagram[0]&0x80 != 0 {
		id = datagram[6:13]
	}
	r.access.Lock()
	defer r.access.Unlock()
	return r.known[[7]byte(id)]
}

func (r *rehearsalIDs) one(t *testing.T) (id [7]byte) {
	t.Helper()
	r.access.Lock()
	defer r.access.Unlock()
	require.Len(t, r.known, 1)
	for id = range r.known {
	}
	return id
}

// lateDatagrams are what the server may still send to a rehearsal: an ACK, a
// large datagram, a packet with a long header, and the last of its IDs.
func lateDatagrams(id [7]byte) [][]byte {
	short := func(size int, last byte) []byte {
		return append(append(append([]byte{0x40}, id[:]...), last), make([]byte, size-9)...)
	}
	long := append([]byte{0xe0, 0, 0, 0, 1, 8}, id[:]...)
	return [][]byte{short(23, 1), short(1452, 2), append(long, make([]byte, 1400)...), short(40, 255)}
}

func (s *detourServer) isExit(address string) bool {
	s.access.Lock()
	defer s.access.Unlock()
	return s.exits[address]
}

func (s *detourServer) rehearsals() []*quic.Conn {
	s.access.Lock()
	defer s.access.Unlock()
	return append([]*quic.Conn(nil), s.rehearsed...)
}

// kinds are the first bytes of the datagrams from a direct line.
func (s *detourServer) kinds(address string) []byte {
	s.measured.access.Lock()
	defer s.measured.access.Unlock()
	return append([]byte(nil), s.measured.kinds[address]...)
}

func isInitial(datagram []byte) bool { return datagram[0]&0xb0 == 0x80 }

// losesHandshakes is a line that brings no answer to a rehearsal.
func losesHandshakes(_ *directFlow, datagram []byte, isReply bool) bool {
	return isReply || datagram[0]&0x80 == 0
}

// needsBeginnings is a network that loses a flow whose first datagram has no
// Initial packet. The first lost flows lose their handshakes before it.
func needsBeginnings(lost int) func(*directFlow, []byte, bool) bool {
	return func(flow *directFlow, datagram []byte, isReply bool) bool {
		if flow.number <= lost && datagram[0]&0x80 != 0 {
			return false
		}
		if !flow.begun {
			flow.begun, flow.isMuted = true, !isInitial(datagram)
		}
		return !flow.isMuted
	}
}

const (
	rehearsalDone   = "INFO handshake on the direct line before the move done in "
	rehearsalFailed = "INFO handshake on the direct line before the move failed after "
)

// requireLeft waits for the end of the handshake on the server and checks that
// nothing else has come from it: no close, no certificate, no request.
func requireLeft(t *testing.T, conn *quic.Conn) {
	t.Helper()
	select {
	case <-conn.HandshakeComplete():
	case <-time.After(5 * time.Second):
		require.Fail(t, "the handshake has no end on the server")
	}
	state := conn.ConnectionState()
	require.Equal(t, "example.com", state.TLS.ServerName)
	require.Equal(t, "h3", state.TLS.NegotiatedProtocol)
	require.Empty(t, state.TLS.PeerCertificates)
	time.Sleep(100 * time.Millisecond) // the rest of the last datagram
	received := conn.ConnectionStats().PacketsReceived
	time.Sleep(700 * time.Millisecond) // the server has repeated what is not acknowledged
	require.NoError(t, conn.Context().Err(), "it is not closed")
	require.Equal(t, received, conn.ConnectionStats().PacketsReceived)
}

// The server sees a new address begin with a whole handshake, then the packets
// of the main connection. Every opening does the same.
func TestHandshakeDetourRehearsal(t *testing.T) {
	t.Parallel()
	certificate, _ := detourCertificate(t)
	key, err := x509.MarshalPKCS8PrivateKey(certificate.PrivateKey.(*ecdsa.PrivateKey))
	require.NoError(t, err)
	quoted := func(kind string, content []byte) string {
		text, err := json.Marshal(string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: content})))
		require.NoError(t, err)
		return string(text)
	}
	stand := newDetourStand(t, detourOptions{
		probe:   true,
		moreTLS: `, "client_certificate": ` + quoted("CERTIFICATE", certificate.Certificate[0]) + `, "client_key": ` + quoted("PRIVATE KEY", key),
	})
	for opening := 1; opening <= 2; opening++ {
		stand.requireUp(t)
		require.Equal(t, opening, stand.server.connCount())
		_, main, _ := stand.server.lastConn()
		require.Len(t, main.ConnectionState().TLS.PeerCertificates, 1)
		rehearsed := stand.server.rehearsals()
		require.Len(t, rehearsed, opening)
		port, _ := stand.direct.last()
		require.Equal(t, port, rehearsed[opening-1].RemoteAddr().String())
		requireLeft(t, rehearsed[opening-1])
		stand.requireEcho(t)
		kinds := stand.server.kinds(port)
		require.Equal(t, byte(0x80), kinds[0]&0xb0, "an Initial packet begins the flow")
		var isMain, hasHandshake bool
		for _, kind := range kinds {
			isShort := kind&0x80 == 0
			require.False(t, isMain && !isShort, "%x", kinds)
			isMain = isMain || isShort
			hasHandshake = hasHandshake || kind&0xb0 == 0xa0
		}
		require.True(t, isMain)
		require.Equal(t, opening, stand.journal.count(rehearsalDone))
		require.Zero(t, stand.journal.count("wrong certificate"))
		stand.server.access.Lock()
		require.Len(t, stand.server.names, 2*opening, "a request of the temporary tunnel and one of the main connection")
		stand.server.access.Unlock()
		t.Log("opening", opening, "handshake packet alone:", hasHandshake, stand.journal.all())
		if opening == 1 {
			stand.endpoint.InterfaceUpdated(t.Context())
			require.Eventually(t, func() bool { return stand.server.connCount() == 2 }, 5*time.Second, time.Millisecond)
		}
	}
	require.NotContains(t, stand.journal.all(), "ERROR")
}

// The server does not answer the rehearsal: the move goes on from the same port, in
// time for the large datagram.
func TestHandshakeDetourRehearsalUnanswered(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: func(stand *detourStand) {
		stand.server.measured.setNetwork(losesHandshakes)
	}})
	stand.requireUp(t)
	require.Equal(t, 1, stand.direct.count())
	port, _ := stand.direct.last()
	require.True(t, isInitial(stand.server.kinds(port)))
	require.Empty(t, stand.server.rehearsals())
	require.Equal(t, 1, stand.server.connCount())
	require.Equal(t, 1, stand.journal.count(rehearsalFailed))
	require.Contains(t, stand.journal.all(), " ms, moving without it: ")
	require.Contains(t, stand.journal.all(), "no end of it in "+rehearseTimeLx.String())
	require.Zero(t, stand.journal.count("was acknowledged before the move"))
	require.NotContains(t, stand.journal.all(), "ERROR")
	require.Less(t, stand.endpoint.MASQUEStatus().ConnectedSince.Sub(stand.begun), 3*time.Second)
}

// C8: turned off, nothing goes ahead of the main connection.
func TestHandshakeDetourRehearsalOff(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, node: `, "handshake_detour_warmup": false`})
	stand.requireUp(t)
	require.Equal(t, 1, stand.direct.count())
	port, _ := stand.direct.last()
	kinds := stand.server.kinds(port)
	require.NotEmpty(t, kinds)
	for _, kind := range kinds {
		require.Zero(t, kind&0x80, "%x", kinds)
	}
	require.Empty(t, stand.server.rehearsals())
	require.Zero(t, stand.journal.count("handshake on the direct line"))
	require.NotContains(t, stand.journal.all(), "ERROR")
}

// A network that has to see a flow begin: the rehearsal is that beginning.
// Without it the move gets no answer, and the next opening makes it.
func TestHandshakeDetourRehearsalNeeded(t *testing.T) {
	t.Parallel()
	t.Run("made", func(t *testing.T) {
		t.Parallel()
		stand := newDetourStand(t, detourOptions{probe: true, prepare: func(stand *detourStand) {
			stand.server.measured.setNetwork(needsBeginnings(0))
		}})
		stand.requireUp(t)
		require.Equal(t, 1, stand.direct.count())
		require.Equal(t, 1, stand.server.connCount())
		require.NotContains(t, stand.journal.all(), "ERROR")
	})
	t.Run("lost", func(t *testing.T) {
		t.Parallel()
		stand := newDetourStand(t, detourOptions{probe: true, prepare: func(stand *detourStand) {
			stand.server.measured.setNetwork(needsBeginnings(1))
		}})
		require.Equal(t, detourMoveError, stand.requireFailed(t))
		require.Equal(t, 1, stand.direct.count())
		stand.requireUp(t)
		require.Equal(t, 2, stand.direct.count())
		require.Equal(t, 2, stand.server.connCount())
		require.Equal(t, 1, stand.journal.count(rehearsalFailed))
		require.Equal(t, 1, stand.journal.count(rehearsalDone))
	})
}

// O9: a large datagram of the rehearsal that comes late is not one of the main
// connection, the line stays unproven.
func TestHandshakeDetourRehearsalLate(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: silentLine})
	stand.waitChecking(t)
	port, _ := stand.direct.last()
	for _, datagram := range lateDatagrams(stand.direct.rehearsals.one(t)) {
		_, err := stand.server.transport.WriteTo(datagram, M.ParseSocksaddr(port).UDPAddr())
		require.NoError(t, err)
	}
	stand.waitConns(t, 2)
	require.Zero(t, stand.journal.count("large datagram on the direct line"))
	require.Equal(t, 1, stand.journal.count(narrowLineLx))
	stand.requireUp(t)
}

type writesCounted struct {
	net.Conn
	rehearsals rehearsalIDs
	writes     atomic.Int64
	largest    atomic.Int64
}

func (c *writesCounted) Write(p []byte) (int, error) {
	c.writes.Add(1)
	c.largest.Store(max(c.largest.Load(), int64(len(p)))) // one write at a time
	c.rehearsals.note(p)
	return c.Conn.Write(p)
}

// The socket after the handshake: nothing of it leaves any more, nobody reads
// it, and its late datagrams reach neither the pump nor the reader after it.
func TestRehearsedLine(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{prepare: silentHelper})
	dial := func(server *detourServer) *writesCounted {
		conn, err := net.DialUDP("udp4", nil, server.address.UDPAddr())
		require.NoError(t, err)
		t.Cleanup(func() { conn.Close() })
		return &writesCounted{Conn: conn}
	}
	client := stand.endpoint.handshakeDetour.client
	socket := dial(stand.server)
	line, certificateErr, err := client.RehearseHTTP3Lx(t.Context(), socket)
	require.NoError(t, err)
	require.NoError(t, certificateErr)
	require.EqualValues(t, 1200, socket.largest.Load(), "the least size of an Initial packet and no more")
	writes := socket.writes.Load()
	require.Len(t, stand.server.rehearsals(), 1)
	requireLeft(t, stand.server.rehearsals()[0])
	require.Equal(t, writes, socket.writes.Load())

	conn := newMovableConnLx(stand.server.address.AddrPort(), stand.server.address.AddrPort(), 1331)
	defer conn.Close()
	conn.bind(line)
	send := func(datagram []byte) {
		_, err := stand.server.transport.WriteTo(datagram, socket.LocalAddr())
		require.NoError(t, err)
	}
	late := lateDatagrams(socket.rehearsals.one(t))
	read := func(size int) {
		t.Helper()
		require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
		n, err := conn.Read(make([]byte, 2048))
		require.NoError(t, err)
		require.Equal(t, size, n)
	}
	for _, isSettled := range []bool{false, true} {
		if isSettled {
			conn.settle()
		}
		for _, datagram := range late {
			send(datagram)
		}
		send(make([]byte, 100)) // of the main connection
		read(100)
		require.Equal(t, ", smallest datagram 100 bytes", conn.watch.Load().seen())
		require.False(t, isClosedLx(conn.directProven))
	}
	send(make([]byte, 1452))
	read(1452)
	require.True(t, isClosedLx(conn.directProven))

	// Another certificate does not end the handshake and is told.
	foreign := startDetourServer(t, false)
	_, certificateErr, err = client.RehearseHTTP3Lx(t.Context(), dial(foreign))
	require.NoError(t, err)
	require.ErrorContains(t, certificateErr, foreignServerError)
	require.Eventually(t, func() bool { return foreign.connCount() == 1 }, 5*time.Second, time.Millisecond)
	_, left, _ := foreign.lastConn()
	requireLeft(t, left)
}

// A handshake the client itself refuses says nothing to the server about it: the
// server has chosen no protocol.
func TestRehearsedLineFails(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{prepare: silentHelper})
	certificate, _ := detourCertificate(t)
	packetConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	defer packetConn.Close()
	var accepted atomic.Pointer[quic.Conn]
	listener, err := quic.ListenEarly(packetConn, &stdtls.Config{Certificates: []stdtls.Certificate{certificate}}, &quic.Config{})
	require.NoError(t, err)
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept(t.Context())
			if err != nil {
				return
			}
			accepted.Store(conn)
		}
	}()
	socket, err := net.DialUDP("udp4", nil, packetConn.LocalAddr().(*net.UDPAddr))
	require.NoError(t, err)
	defer socket.Close()
	line, _, err := stand.endpoint.handshakeDetour.client.RehearseHTTP3Lx(t.Context(), socket)
	require.ErrorContains(t, err, "ALPN")
	require.Eventually(t, func() bool { return accepted.Load() != nil }, 5*time.Second, time.Millisecond)
	time.Sleep(300 * time.Millisecond)
	require.NoError(t, accepted.Load().Context().Err())
	// The line is fit for the move.
	require.NoError(t, line.SetReadDeadline(time.Now().Add(50*time.Millisecond)))
	_, err = line.Read(make([]byte, 100))
	require.True(t, err.(net.Error).Timeout())
}

// Nothing to make it with is no failure and no matter for INFO.
func TestRehearseWithoutClient(t *testing.T) {
	t.Parallel()
	journal := &detourJournal{ContextLogger: log.NewNOPFactory().Logger()}
	conn := &countedLine{}
	line := (&handshakeDetourLx{logger: journal}).rehearse(t.Context(), conn)
	require.Same(t, conn, line)
	require.Empty(t, conn.sizes)
	require.Equal(t, "DEBUG handshake on the direct line before the move not made: no client", journal.all())
}
