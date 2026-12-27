//go:build with_quic

package http

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/qlog"
	"github.com/sagernet/quic-go/qlogwriter"
	"github.com/sagernet/quic-go/quicvarint"
	"github.com/sagernet/sing-quic"
	E "github.com/sagernet/sing/common/exceptions"
)

// rehearsalPacketSizeLx is the least size QUIC allows for a datagram with an
// Initial packet. The main connection starts with a larger one, which a narrow
// line would lose. Nothing here is larger: the search for the packet size of the
// path begins after the end of the handshake.
const rehearsalPacketSizeLx = 1200

func (c *http3ClientImpl) rehearseLx(ctx context.Context, conn net.Conn) (net.Conn, error, error) {
	if _, isQUICConfig := c.tlsConfig.(qtls.Config); isQUICConfig {
		// ECH: the config without what it looks up would show the real name.
		return conn, nil, fmt.Errorf("%w: %w", ErrNotRehearsedLx, E.New("ECH is on"))
	}
	tlsConfig, err := c.tlsConfig.STDConfig()
	if err != nil {
		return conn, nil, fmt.Errorf("%w: %w", ErrNotRehearsedLx, err)
	}
	var certificateErr error
	tlsConfig = rehearsalTLSLx(tlsConfig, &certificateErr)
	source := newRehearsalSourceLx()
	socket := &rehearsalConnLx{Conn: conn, finished: make(chan struct{})}
	quicConfig := c.quicConfig.Clone()
	quicConfig.InitialPacketSize = rehearsalPacketSizeLx
	quicConfig.Tracer = socket.trace
	// The ID of a client connection is empty here otherwise, and its datagrams
	// could not be told from those of the next connection on the socket.
	transport := &quic.Transport{Conn: quic.WrapConnected(socket), ConnectionIDGenerator: source}
	_, err = transport.Dial(ctx, conn.RemoteAddr(), tlsConfig, quicConfig)
	if err == nil {
		select {
		case <-socket.finished:
		case <-ctx.Done():
			err = context.Cause(ctx)
		}
	}
	socket.isCut.Store(true)
	// Ends the connection without telling the server and waits for the reader.
	_ = transport.Close()
	_ = conn.SetReadDeadline(time.Time{})
	if err != nil && !socket.isUsed.Load() {
		return conn, nil, fmt.Errorf("%w: %w", ErrNotRehearsedLx, qtls.WrapError(err))
	}
	line := &rehearsedLineLx{Conn: conn, source: source.first}
	if err != nil {
		return line, nil, qtls.WrapError(err)
	}
	return line, certificateErr, nil
}

// rehearsalTLSLx is config for a connection that carries nothing: the same
// ClientHello, no certificate of the client, and the one of the server is
// judged but not refused.
func rehearsalTLSLx(config *tls.Config, certificateErr *error) *tls.Config {
	verifyPeer, verifyConnection, verifyChain := config.VerifyPeerCertificate, config.VerifyConnection, !config.InsecureSkipVerify
	config = config.Clone()
	config.Certificates = nil
	config.GetClientCertificate = nil
	config.ClientSessionCache = nil
	config.InsecureSkipVerify = true
	config.VerifyPeerCertificate = nil
	config.VerifyConnection = func(state tls.ConnectionState) error {
		var err error
		if verifyChain {
			options := x509.VerifyOptions{Roots: config.RootCAs, DNSName: config.ServerName, Intermediates: x509.NewCertPool()}
			if config.Time != nil {
				options.CurrentTime = config.Time()
			}
			for _, certificate := range state.PeerCertificates[1:] {
				options.Intermediates.AddCert(certificate)
			}
			_, err = state.PeerCertificates[0].Verify(options)
		}
		if err == nil && verifyPeer != nil {
			var certificates [][]byte
			for _, certificate := range state.PeerCertificates {
				certificates = append(certificates, certificate.Raw)
			}
			err = verifyPeer(certificates, nil)
		}
		if err == nil && verifyConnection != nil {
			err = verifyConnection(state)
		}
		*certificateErr = err
		return nil
	}
	return config
}

// rehearsalSourceLx gives the source connection IDs of one connection. All of
// them, the ones of NEW_CONNECTION_ID too, differ in the last byte alone.
type rehearsalSourceLx struct {
	first uint64
	count atomic.Uint32
}

const rehearsalSourceSizeLx = 8

func newRehearsalSourceLx() *rehearsalSourceLx {
	var first [rehearsalSourceSizeLx]byte
	_, _ = rand.Read(first[:])
	return &rehearsalSourceLx{first: binary.BigEndian.Uint64(first[:])}
}

func (s *rehearsalSourceLx) GenerateConnectionID() (quic.ConnectionID, error) {
	id := binary.BigEndian.AppendUint64(nil, s.first)
	id[rehearsalSourceSizeLx-1] += byte(s.count.Add(1) - 1)
	return quic.ConnectionIDFromBytes(id), nil
}

func (s *rehearsalSourceLx) ConnectionIDLen() int { return rehearsalSourceSizeLx }

// rehearsalConnLx is the socket under the connection. It loses everything after
// the datagram with the Finished message, and the CONNECTION_CLOSE of a
// handshake that failed.
type rehearsalConnLx struct {
	net.Conn
	isUsed   atomic.Bool // a datagram has left
	isCut    atomic.Bool
	once     sync.Once
	finished chan struct{} // closed when the Finished message has left
}

func (c *rehearsalConnLx) Write(p []byte) (int, error) {
	if c.isCut.Load() {
		return len(p), nil
	}
	n, err := c.Conn.Write(p)
	if err == nil {
		c.isUsed.Store(true)
	}
	if err == nil && holdsFinishedLx(p) {
		c.isCut.Store(true)
		c.once.Do(func() { close(c.finished) })
	}
	return n, err
}

// The journal of QUIC tells the end of the connection before the
// CONNECTION_CLOSE is written.

func (c *rehearsalConnLx) trace(context.Context, bool, quic.ConnectionID) qlogwriter.Trace {
	return rehearsalTraceLx{c}
}

type rehearsalTraceLx struct{ socket *rehearsalConnLx }

func (t rehearsalTraceLx) AddProducer() qlogwriter.Recorder { return t }

func (t rehearsalTraceLx) RecordEvent(event qlogwriter.Event) {
	if _, isClosed := event.(qlog.ConnectionClosed); isClosed {
		t.socket.isCut.Store(true)
	}
}

func (t rehearsalTraceLx) Close() error { return nil }

// finishedSizeLx is between the Handshake packets of a client without a Finished
// message, an ACK of a few ranges in about 35 bytes, and with one, 36 bytes of
// the message and 21 more at least.
const finishedSizeLx = 50

// holdsFinishedLx tells whether a datagram of a client on QUIC version 1 has the
// Finished message: a Handshake packet of its size. The type and the length of a
// packet with a long header are not encrypted.
func holdsFinishedLx(datagram []byte) bool {
	for len(datagram) > 5 && datagram[0]&0x80 != 0 && binary.BigEndian.Uint32(datagram[1:]) == uint32(quic.Version1) {
		kind, rest := datagram[0]>>4&3, datagram[5:]
		for range 2 { // the connection IDs
			if len(rest) == 0 || len(rest) < 1+int(rest[0]) {
				return false
			}
			rest = rest[1+int(rest[0]):]
		}
		if kind == 0 { // Initial: the token
			size, n, err := quicvarint.Parse(rest)
			if err != nil || uint64(len(rest)-n) < size {
				return false
			}
			rest = rest[n+int(size):]
		}
		size, n, err := quicvarint.Parse(rest)
		if err != nil || uint64(len(rest)-n) < size {
			return false
		}
		if kind == 2 && size >= finishedSizeLx {
			return true
		}
		datagram = rest[n+int(size):]
	}
	return false
}

// rehearsedLineLx reads the socket without what the server still sends to the
// connection that was left. A datagram of the connection after it, whose own ID
// is empty, has seven encrypted bytes in the place compared.
type rehearsedLineLx struct {
	net.Conn
	source uint64
}

func (c *rehearsedLineLx) Read(p []byte) (int, error) {
	for {
		n, err := c.Conn.Read(p)
		if err != nil || !c.isLate(p[:n]) {
			return n, err
		}
	}
}

func (c *rehearsedLineLx) isLate(datagram []byte) bool {
	const longHeader = 6 // the type, the version and the length of the ID
	if len(datagram) < longHeader+rehearsalSourceSizeLx {
		return false
	}
	id := datagram[1:]
	if datagram[0]&0x80 != 0 {
		if datagram[longHeader-1] != rehearsalSourceSizeLx {
			return false
		}
		id = datagram[longHeader:]
	}
	return (binary.BigEndian.Uint64(id)^c.source)>>8 == 0
}
