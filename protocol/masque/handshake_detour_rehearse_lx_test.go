//go:build with_quic

package masque

import (
	"context"
	"crypto/ecdsa"
	stdtls "crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/masque"
	E "github.com/sagernet/sing/common/exceptions"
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

// knowsBeginnings is a network that loses a flow whose first datagram has an
// Initial packet.
func knowsBeginnings(flow *directFlow, datagram []byte, isReply bool) bool {
	if !flow.begun {
		flow.begun, flow.isMuted = true, isInitial(datagram)
	}
	return !flow.isMuted
}

// spoilsFlows is a network in which nothing passes in the first flows.
func spoilsFlows(count int) func(*directFlow, []byte, bool) bool {
	return func(flow *directFlow, _ []byte, _ bool) bool { return flow.number > count }
}

const (
	rehearsalDone    = "INFO handshake on the direct line before the move done in "
	rehearsalFailed  = "INFO handshake on the direct line before the move failed after "
	rehearsalTurned  = "INFO handshake on the direct line before the move skipped: the attempt before this one went with it"
	rehearsalDefault = "INFO handshake on the direct line before the move skipped: the last tunnel that worked went without it"
)

// requireRehearsals checks how many openings have come to the direct line with
// the handshake and without it, by both reasons.
func (s *detourStand) requireRehearsals(t *testing.T, made, turned, byDefault int) {
	t.Helper()
	journal := s.journal.all()
	require.Equal(t, made, s.journal.count(rehearsalDone)+s.journal.count(rehearsalFailed), "%s", journal)
	require.Equal(t, turned, s.journal.count(rehearsalTurned), "%s", journal)
	require.Equal(t, byDefault, s.journal.count(rehearsalDefault), "%s", journal)
	require.Equal(t, made+turned+byDefault, s.direct.count(), "%s", journal)
}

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
// Without it the move gets no answer; the next opening of the series goes without it
// by O17, the one after that makes it.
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
		stand.requireUp(t)
		require.NotContains(t, stand.journal.all(), "ERROR")
		require.Equal(t, 3, stand.server.connCount())
		require.Equal(t, 1, stand.journal.count(rehearsalFailed))
		require.Equal(t, 1, stand.journal.count(rehearsalDone))
		stand.requireRehearsals(t, 2, 1, 0)
	})
}

// O17: the opening after a line that has brought nothing goes the other way, in the same
// series; the first one after a network change goes as the last tunnel that worked did.
func TestHandshakeDetourRehearsalTurns(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, lifeTime: time.Second, prepare: func(stand *detourStand) {
		stand.server.measured.setNetwork(knowsBeginnings)
	}})
	stand.requireUp(t)
	stand.requireRehearsals(t, 1, 1, 0)
	reopen := func() {
		stand.waitLived(t)
		conns := stand.server.connCount()
		stand.endpoint.InterfaceUpdated(t.Context())
		stand.waitConns(t, conns+1)
	}
	reopen()
	stand.requireUp(t)
	stand.requireRehearsals(t, 1, 1, 1)
	port, _ := stand.direct.last()
	require.Zero(t, stand.server.kinds(port)[0]&0x80, "the flow begins with the main connection")

	stand.server.measured.setNetwork(needsBeginnings(0))
	reopen()
	stand.requireUp(t)
	stand.requireRehearsals(t, 2, 1, 2)
	reopen()
	stand.requireUp(t)
	stand.requireRehearsals(t, 3, 1, 2)
	require.NotContains(t, stand.journal.all(), "ERROR")
}

// O17 on a mobile network: it spoils some flows, and the server never verifies the
// address of a flow without the handshake. One series gets through it, and the tunnel
// is not a silent one.
func TestHandshakeDetourSpoiledFlow(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, limited: &limitedConn{needsHandshake: true}, prepare: func(stand *detourStand) {
		stand.server.measured.setNetwork(spoilsFlows(1))
	}})
	stand.requireUp(t)
	stand.requireRehearsals(t, 2, 1, 0)
	require.Equal(t, 3, stand.server.connCount())
	require.Equal(t, 1, stand.journal.count("INFO "+silentMoveLx+", no datagram came"))
	require.Equal(t, 1, stand.journal.count("INFO "+unverifiedReopenLx))
	require.Zero(t, stand.journal.count(unverifiedAcceptLx))
	require.NotContains(t, stand.journal.all(), "ERROR")
	require.Less(t, stand.endpoint.MASQUEStatus().ConnectedSince.Sub(stand.begun), 6*time.Second)
}

// A network the handshake spoils the port in, and a tunnel without it has worked: an
// address not verified by chance does not bring the handshake back at once.
func TestHandshakeDetourUnverifiedByDefault(t *testing.T) {
	t.Parallel()
	limited := &limitedConn{}
	stand := newDetourStand(t, detourOptions{probe: true, lifeTime: time.Second, limited: limited, prepare: func(stand *detourStand) {
		stand.server.measured.setNetwork(knowsBeginnings)
	}})
	stand.requireUp(t)
	stand.waitLived(t)
	limited.access.Lock()
	limited.deaf = len(limited.peers) + 1
	limited.access.Unlock()
	conns := stand.server.connCount()
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.waitConns(t, conns+2)
	stand.requireUp(t)
	stand.requireRehearsals(t, 1, 1, 2)
	require.Equal(t, 1, stand.journal.count("INFO "+unverifiedReopenLx))
	require.NotContains(t, stand.journal.all(), "ERROR")
}

// O8: a line that brings nothing is left after 1.5 s, and the next opening begins
// without a pause. C8 keeps the mode.
func TestHandshakeDetourDeadLine(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		ipv6   bool
		warmup string
		made   int
	}{
		"IPv4":               {false, "false", 0},
		"IPv6":               {true, "false", 0},
		"with the handshake": {false, "true", 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stand := newDetourStand(t, detourOptions{probe: true, ipv6: test.ipv6, node: `, "handshake_detour_warmup": ` + test.warmup, prepare: func(stand *detourStand) {
				stand.server.measured.setNetwork(spoilsFlows(1))
			}})
			stand.requireUp(t)
			require.Less(t, stand.endpoint.MASQUEStatus().ConnectedSince.Sub(stand.begun), 4500*time.Millisecond)
			require.Equal(t, 2, stand.direct.count())
			require.Equal(t, 2, stand.server.connCount())
			require.Equal(t, test.made, stand.journal.count(rehearsalDone)+stand.journal.count(rehearsalFailed))
			require.Equal(t, 1, stand.journal.count("INFO "+silentMoveLx+", no datagram came"))
			require.NotContains(t, stand.journal.all(), "ERROR")
		})
	}
}

// O17: a tunnel that died while the device slept is no failed attempt.
func TestHandshakeDetourRehearsalSlept(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true})
	stand.requireUp(t)
	stand.slept.Store(int64(time.Minute))
	stand.breakConn(t)
	stand.waitConns(t, 2)
	stand.requireUp(t)
	stand.requireRehearsals(t, 2, 0, 0)
	stand.breakConn(t) // and without a sleep it is one
	stand.waitConns(t, 3)
	stand.requireUp(t)
	stand.requireRehearsals(t, 2, 1, 0)
}

// waitLived waits until the open tunnel is a good attempt.
func (s *detourStand) waitLived(t *testing.T) {
	t.Helper()
	detour := s.endpoint.handshakeDetour
	require.Eventually(t, func() bool {
		s.requireEcho(t)
		detour.access.Lock()
		defer detour.access.Unlock()
		return detour.rehearsal.life.proven.Load()
	}, 10*time.Second, 50*time.Millisecond)
}

// A tunnel that ends by itself before the server has answered for lifeTime gives the
// next attempt its turn; after that the next one, and the one after a pause, go as this one did.
func TestHandshakeDetourRehearsalLife(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, lifeTime: 3 * time.Second, node: `, "connection_rotation_interval": "1ms"`, prepare: func(stand *detourStand) {
		stand.server.measured.setNetwork(knowsBeginnings)
	}})
	next := func() {
		stand.waitConns(t, stand.direct.count()+1)
	}
	stand.requireUp(t)
	stand.requireRehearsals(t, 1, 1, 0)

	stand.breakConn(t)
	next()
	require.Eventually(t, func() bool { return stand.direct.count() == 3 }, 5*time.Second, time.Millisecond)
	next()
	stand.requireUp(t)
	stand.requireRehearsals(t, 2, 2, 0)

	stand.waitLived(t)
	stand.breakConn(t)
	next()
	stand.requireUp(t)
	stand.requireRehearsals(t, 2, 2, 1)

	stand.endpoint.client.Suspend()
	stand.endpoint.client.Resume()
	next()
	stand.requireUp(t)
	stand.requireRehearsals(t, 2, 2, 2)
	stand.server.endTunnel() // the connection is past its rotation
	next()
	require.Eventually(t, func() bool { return stand.direct.count() == 7 }, 5*time.Second, time.Millisecond)
	next()
	stand.requireUp(t)
	stand.requireRehearsals(t, 3, 3, 2)
}

// The same for a tunnel opened with the handshake. One without it that has opened and
// not lived leaves the default as it was.
func TestHandshakeDetourRehearsalShortLife(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true})
	stand.requireUp(t)
	stand.breakConn(t)
	stand.waitConns(t, 2)
	stand.requireUp(t)
	stand.requireRehearsals(t, 1, 1, 0)
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.waitConns(t, 3)
	stand.requireUp(t)
	stand.requireRehearsals(t, 2, 1, 0)
}

func TestLineLife(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		life := new(lineLifeLx)
		life.begin(lineLifeTimeLx)
		time.Sleep(lineLifeTimeLx - time.Millisecond)
		life.noteReceived(100)
		time.Sleep(2 * time.Millisecond)
		require.False(t, life.proven.Load(), "the last datagram came too soon")
		life.noteReceived(0) // a read that failed
		require.False(t, life.proven.Load())
		life.noteReceived(100)
		require.True(t, life.proven.Load())
	})
}

// C8: always on, the opening after a failed one makes the handshake again.
func TestHandshakeDetourRehearsalAlways(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, node: `, "handshake_detour_warmup": true`, prepare: func(stand *detourStand) {
		stand.server.measured.setNetwork(needsBeginnings(1))
	}})
	stand.requireUp(t)
	require.Equal(t, 2, stand.server.connCount())
	require.Equal(t, 1, stand.journal.count(rehearsalFailed))
	require.Equal(t, 1, stand.journal.count(rehearsalDone))
	require.Zero(t, stand.journal.count(rehearsalNameLx+"skipped"))
	detour := stand.endpoint.handshakeDetour
	detour.access.Lock()
	defer detour.access.Unlock()
	require.Empty(t, detour.rehearsal.next)
	require.Nil(t, detour.rehearsal.life)
}

// C8: turned off, a failure changes nothing.
func TestHandshakeDetourRehearsalOffFails(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, node: `, "handshake_detour_warmup": false`, prepare: blockedLine})
	require.Equal(t, detourMoveError, stand.requireFailed(t))
	stand.direct.blocked.Store(false)
	stand.requireUp(t)
	require.Equal(t, 4, stand.direct.count())
	require.Empty(t, stand.server.rehearsals())
	require.Zero(t, stand.journal.count("handshake on the direct line"))
	detour := stand.endpoint.handshakeDetour
	detour.access.Lock()
	defer detour.access.Unlock()
	require.Empty(t, detour.rehearsal.next)
	require.Nil(t, detour.rehearsal.life)
}

// A failure before the move says nothing about the handshake.
func TestHandshakeDetourRehearsalEarlyFailure(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: func(stand *detourStand) { stand.server.dropCarried.Store(true) }})
	require.Eventually(t, func() bool { return stand.journal.count("carrier open") == 1 }, 5*time.Second, time.Millisecond)
	stand.helper.breakAll()
	stand.requireFailed(t)
	stand.server.dropCarried.Store(false)
	stand.requireUp(t)
	stand.requireRehearsals(t, 1, 0, 0)
}

// The opening for a narrow line goes on with what the one before it began.
func TestHandshakeDetourRehearsalReopen(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: func(stand *detourStand) {
		narrowLine(stand)
		stand.server.measured.setNetwork(knowsBeginnings)
	}})
	stand.requireUp(t)
	require.Equal(t, 1, stand.journal.count(narrowLineLx))
	stand.requireRehearsals(t, 1, 2, 0)
	require.NotContains(t, stand.journal.all(), "ERROR")
}

// A pause that cuts the opening on the direct line is no attempt: the next one goes
// as this one did.
func TestHandshakeDetourRehearsalPaused(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: blockedLine})
	require.Eventually(t, func() bool { return stand.direct.count() == 1 }, 5*time.Second, time.Millisecond)
	stand.endpoint.client.Suspend()
	stand.direct.blocked.Store(false)
	stand.endpoint.client.Resume()
	stand.requireUp(t)
	require.Zero(t, stand.journal.count("ERROR"))
	detour := stand.endpoint.handshakeDetour
	detour.access.Lock()
	defer detour.access.Unlock()
	require.Empty(t, detour.rehearsal.next)
	require.Empty(t, detour.rehearsal.mode, "the handshake was left out")
}

// Which ends of an opening are an attempt.
func TestLearnRehearsal(t *testing.T) {
	t.Parallel()
	failure := E.New("move to the direct line: no answer")
	expired, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	cut, cancelCut := context.WithCancel(t.Context())
	cancelCut()
	for name, test := range map[string]struct {
		ctx     context.Context
		err     error
		carried bool // the direct line is not bound
		cut     func(detour *handshakeDetourLx)
		// The mode after an attempt with the handshake, and without it.
		made, skipped string
	}{
		"opened":             {made: "", skipped: rehearsalTurnedLx},
		"failed":             {err: failure, made: rehearsalTurnedLx, skipped: ""},
		"out of time":        {ctx: expired, err: failure, made: rehearsalTurnedLx, skipped: ""},
		"cut":                {ctx: cut, err: context.Canceled, made: "", skipped: rehearsalTurnedLx},
		"the network change": {err: failure, cut: (*handshakeDetourLx).networkChanged, made: "", skipped: ""},
		"a pause":            {err: failure, cut: func(detour *handshakeDetourLx) { detour.paused()() }, made: "", skipped: ""},
		"reopened":           {err: masque.ErrReopenLx, made: "", skipped: rehearsalTurnedLx},
		"not on the line":    {err: failure, carried: true, made: "", skipped: rehearsalTurnedLx},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := test.ctx
			if ctx == nil {
				ctx = t.Context()
			}
			for before, want := range map[string]string{"": test.made, rehearsalTurnedLx: test.skipped} {
				detour := &handshakeDetourLx{logger: log.NewNOPFactory().Logger(), now: time.Now}
				detour.rehearsal.next = before
				opening := &detourOpeningLx{conn: &movableConnLx{life: new(lineLifeLx)}}
				if !test.carried {
					opening.conn.line.Store(&directLineLx{})
				}
				if test.cut != nil {
					test.cut(detour)
				}
				detour.learnRehearsal(ctx, opening, test.err)
				require.Equal(t, want, detour.rehearsal.next)
				require.Equal(t, test.err == nil, detour.rehearsal.life != nil)
			}
		})
	}
}

// The mode of the next opening of a series.
func TestTurnInSeries(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		warmup     option.HandshakeDetourWarmup
		byDefault  string
		unverified int
		isDead     bool
		isCut      bool
		// The mode after an opening with the handshake, and without it.
		made, skipped string
	}{
		"datagrams come":               {unverified: 1},
		"nothing comes":                {unverified: 1, isDead: true, made: rehearsalTurnedLx},
		"by default without, first":    {byDefault: rehearsalDefaultLx, unverified: 1, skipped: rehearsalDefaultLx},
		"by default without, second":   {byDefault: rehearsalDefaultLx, unverified: 2},
		"by default without, and dead": {byDefault: rehearsalDefaultLx, unverified: 1, isDead: true, made: rehearsalTurnedLx},
		"cut":                          {unverified: 1, isDead: true, isCut: true, skipped: rehearsalDefaultLx},
		"always":                       {warmup: option.HandshakeDetourWarmupAlways, unverified: 1, isDead: true, skipped: rehearsalDefaultLx},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for before, want := range map[string]string{"": test.made, rehearsalDefaultLx: test.skipped} {
				detour := &handshakeDetourLx{warmup: test.warmup, unverified: test.unverified}
				detour.rehearsal.next, detour.rehearsal.byDefault = before, test.byDefault
				opening := &detourOpeningLx{conn: &movableConnLx{}}
				opening.conn.watch.Store(newPathWatchLx())
				if !test.isDead {
					opening.conn.watch.Load().noteReceived(366)
				}
				if test.isCut {
					detour.rehearsal.cuts++
				}
				detour.turnInSeries(opening)
				require.Equal(t, want, detour.rehearsal.next)
			}
		})
	}
}

// The count over several attempts. The steps: F a failed move, O an open tunnel, B its
// break by itself, L the server has answered for long enough, C a pause or a
// network change. The modes of the attempts: W with the handshake, w without it.
func TestRehearsalTurn(t *testing.T) {
	t.Parallel()
	for steps, want := range map[string]string{
		"FFFF":     "WwWwW", // only failures
		"OBOBO":    "WwWW",  // open or not, the next goes the other way
		"FOBOBO":   "WwWww",
		"FOC":      "WwW", // opened, but no good attempt: the default is as it was
		"FOLB":     "Www", // a good attempt: the next goes as it did
		"FOLC":     "Www",
		"FOLBFOB":  "WwwWw", // and the turns go on
		"FC":       "WW",    // cut before any tunnel
		"FOLBFC":   "Wwww",
		"FOLBFOCF": "WwwWwW",
		"FOLBOLB":  "Wwww",
		"FOLOC":    "Wwww", // the end of the first one was not told: a refused registration
		"OCB":      "WW",   // a quick pause brings both
		"OBB":      "Ww",   // two tunnels of one connection
		"OBLB":     "WW",   // the second one of them has lived
	} {
		t.Run(steps, func(t *testing.T) {
			t.Parallel()
			var turn rehearsalTurnLx
			var modes string
			attempt := func() {
				if turn.next == "" {
					modes += "W"
				} else {
					modes += "w"
				}
			}
			for _, step := range steps {
				switch step {
				case 'F':
					attempt()
					turn.turn(turn.next)
				case 'O':
					attempt()
					turn.opened(new(lineLifeLx))
				case 'B':
					turn.ended()
				case 'L':
					turn.life.proven.Store(true)
				case 'C':
					turn.cut()
				}
			}
			attempt()
			require.Equal(t, want, modes)
		})
	}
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
	// The server takes the connection a moment after the client is done with it.
	require.Eventually(t, func() bool { return len(stand.server.rehearsals()) == 1 }, 5*time.Second, time.Millisecond)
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
	line, trip := (&handshakeDetourLx{logger: journal}).rehearse(t.Context(), conn)
	require.Same(t, conn, line)
	require.Zero(t, trip)
	require.Empty(t, conn.sizes)
	require.Equal(t, "DEBUG handshake on the direct line before the move not made: no client", journal.all())
}
