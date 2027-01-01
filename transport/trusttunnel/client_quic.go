//go:build with_quic

package trusttunnel

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/congestion"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-quic"
	congestion_meta1 "github.com/sagernet/sing-quic/congestion_meta1"
	congestion_meta2 "github.com/sagernet/sing-quic/congestion_meta2"
	E "github.com/sagernet/sing/common/exceptions"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/ntp"
)

// QUICIncluded reports whether the build carries the HTTP/3 half (with_quic).
const QUICIncluded = true

// maxClientIdleTimeout is the QUIC idle timeout of the client: the official
// endpoint closes a session after client_listener_timeout_secs (600) anyway.
const maxClientIdleTimeout = 600 * time.Second

func init() {
	quicAuthenticationError = isQUICAuthenticationError
}

func isQUICAuthenticationError(err error) bool {
	var applicationError *quic.ApplicationError
	if errors.As(err, &applicationError) && applicationError.ErrorCode == errorCodeAuthenticationRequired {
		return true
	}
	var http3Error *http3.Error
	return errors.As(err, &http3Error) && http3Error.ErrorCode == errorCodeAuthenticationRequired
}

func validateCongestionControl(name string) error {
	_, err := congestionControlFunc(context.Background(), name)
	return err
}

func congestionControlFunc(ctx context.Context, name string) (func(conn *quic.Conn) congestion.CongestionControl, error) {
	timeFunc := ntp.TimeFuncFromContext(ctx)
	if timeFunc == nil {
		timeFunc = time.Now
	}
	switch name {
	case "", "bbr":
		return func(conn *quic.Conn) congestion.CongestionControl {
			return congestion_meta2.NewBbrSenderWithProfile(conn.InitialPacketSize(), congestion_meta2.ProfileStandard)
		}, nil
	case "cubic":
		return func(conn *quic.Conn) congestion.CongestionControl {
			return congestion_meta1.NewCubicSender(congestion_meta1.DefaultClock{TimeFunc: timeFunc}, conn.InitialPacketSize(), false)
		}, nil
	case "new_reno", "reno":
		return func(conn *quic.Conn) congestion.CongestionControl {
			return congestion_meta1.NewCubicSender(congestion_meta1.DefaultClock{TimeFunc: timeFunc}, conn.InitialPacketSize(), true)
		}, nil
	default:
		return nil, E.New("trusttunnel: unknown QUIC congestion control: ", name)
	}
}

func (c *Client) connectQUIC(ctx context.Context) (sessionConn, error) {
	congestionControl, err := congestionControlFunc(c.ctx, c.congestion)
	if err != nil {
		return nil, err
	}
	if c.quicDialHook == nil {
		return c.connectQUICOnce(ctx, congestionControl)
	}
	var session sessionConn
	err = c.quicDialHook.Dial(ctx, func(ctx context.Context) error {
		var err error
		session, err = c.connectQUICOnce(ctx, congestionControl)
		return err
	})
	return session, err
}

// connectQUICOnce is one attempt to open the session.
func (c *Client) connectQUICOnce(ctx context.Context, congestionControl func(*quic.Conn) congestion.CongestionControl) (sessionConn, error) {
	udpConn, err := c.dialer.DialContext(ctx, N.NetworkUDP, c.server)
	if err != nil {
		return nil, E.Cause(err, "dial udp")
	}
	handshakeConn := net.Conn(udpConn)
	handshakeDone := func() {}
	if c.quicDialHook != nil {
		handshakeConn, handshakeDone = c.quicDialHook.Handshake(ctx, udpConn)
	}
	// No keepalive: the session may time out silently while idle and is
	// reopened by the next request. The idle window of the client is applied
	// by idleWatcher, which spares a session with open streams; the QUIC idle
	// timeout counts packets, not streams, so it stays at the server's figure
	// to keep a silent stream (an idle TCP connection) alive as long as HTTP/2
	// would.
	quicConn, err := qtls.Dial(ctx, handshakeConn, c.tlsConfig, &quic.Config{
		MaxIncomingStreams: -1,
		MaxIdleTimeout:     maxClientIdleTimeout,
	}, nil)
	handshakeDone()
	if err != nil {
		udpConn.Close()
		return nil, E.Cause(err, "QUIC handshake")
	}
	if negotiated := quicConn.ConnectionState().TLS.NegotiatedProtocol; negotiated != http3.NextProtoH3 {
		quicConn.CloseWithError(0, "")
		udpConn.Close()
		return nil, E.New("server negotiated ALPN ", strconv.Quote(negotiated), ", expected h3")
	}
	quicConn.SetCongestionControl(congestionControl(quicConn))
	transport := &http3.Transport{
		DisableCompression: true,
		// The same bound the HTTP/2 session advertises as MAX_HEADER_LIST_SIZE.
		MaxResponseHeaderBytes: chromeMaxHeaderListSize,
	}
	clientConn := transport.NewClientConn(quicConn)
	// quic-go does not own the socket: release it when the connection ends.
	go func() {
		<-quicConn.Context().Done()
		udpConn.Close()
	}()
	return &http3Session{
		quicConn:   quicConn,
		clientConn: clientConn,
		closeSocket: func() {
			udpConn.Close()
		},
	}, nil
}

type http3Session struct {
	quicConn    *quic.Conn
	clientConn  *http3.ClientConn
	closeSocket func()
}

func (s *http3Session) roundTrip(ctx context.Context, authority string, header http.Header, withBody bool) (*rawStream, error) {
	stream, err := s.clientConn.OpenRequestStream(ctx)
	if err != nil {
		return nil, qtls.WrapError(err)
	}
	abort := func() {
		stream.CancelRead(quic.StreamErrorCode(http3.ErrCodeRequestCanceled))
		stream.CancelWrite(quic.StreamErrorCode(http3.ErrCodeRequestCanceled))
	}
	err = stream.SendRequestHeader(&http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Host: authority},
		Host:   authority,
		Header: header,
	})
	if err != nil {
		abort()
		return nil, qtls.WrapError(err)
	}
	if !withBody {
		stream.Close()
	}
	stop := context.AfterFunc(ctx, abort)
	response, err := stream.ReadResponse()
	if !stop() {
		err = ctx.Err()
	}
	if err != nil {
		abort()
		return nil, qtls.WrapError(err)
	}
	writer := &http3Writer{stream: stream}
	return &rawStream{
		response: response,
		reader:   stream,
		writer:   writer,
		closeFunc: func() {
			writer.close()
			stream.CancelRead(quic.StreamErrorCode(http3.ErrCodeNoError))
		},
		deadline:  stream,
		wrapError: qtls.WrapError,
	}, nil
}

// http3Writer is the send side of a request stream. net.Conn allows Close next
// to a Write, quic-go does not.
type http3Writer struct {
	stream *http3.RequestStream
	// access is held for the length of a Write.
	access sync.Mutex
}

func (w *http3Writer) Write(p []byte) (int, error) {
	w.access.Lock()
	defer w.access.Unlock()
	return w.stream.Write(p)
}

// close ends the send side: with a FIN, or, when a Write is in progress, with a
// reset. The reset is allowed next to a Write and makes it return, so close
// never waits for the server to read.
func (w *http3Writer) close() {
	if !w.access.TryLock() {
		w.stream.CancelWrite(quic.StreamErrorCode(http3.ErrCodeRequestCanceled))
		return
	}
	defer w.access.Unlock()
	w.stream.Close()
}

func (s *http3Session) alive() bool {
	return s.quicConn.Context().Err() == nil
}

// close drops the socket before the connection, so that no CONNECTION_CLOSE
// leaves: an idle teardown is local, the server times the session out itself.
func (s *http3Session) close() error {
	s.closeSocket()
	return s.quicConn.CloseWithError(0, "")
}
