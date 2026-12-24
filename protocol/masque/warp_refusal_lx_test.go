package masque

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/lx-test/warprefusal"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/masque"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 021 — a refusal of WARP. The servers refuse as the live one does; the
// waits are either far longer than a test may last or as good as none, so what
// runs when is set by events and not by the speed of the machine.

const refusalText = "WARP refused the registration: it is deleted, or the key is not its own: "

func requireRefused(t *testing.T, err error, cause string) {
	t.Helper()
	// Not ErrorIs: testify panics on the nil in the chain of a quic error.
	require.True(t, errors.Is(err, ErrRegistrationRefusedLx), "%v", err)
	require.Regexp(t, "^"+refusalText, err.Error())
	require.ErrorContains(t, err, cause)
}

type quicConnKey struct{}

// startRefusalServer is an HTTP/3 server whose handlers see their connection.
func startRefusalServer(t *testing.T, onConn func(conn *quic.Conn), onRequest func(writer http.ResponseWriter, request *http.Request, conn *quic.Conn)) M.Socksaddr {
	t.Helper()
	packetConn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	server := &http3.Server{
		TLSConfig:       http3.ConfigureTLSConfig(&tls.Config{Certificates: testServerCertificates(t)}),
		EnableDatagrams: true,
		ConnContext: func(ctx context.Context, conn *quic.Conn) context.Context {
			if onConn != nil {
				onConn(conn)
			}
			return context.WithValue(ctx, quicConnKey{}, conn)
		},
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			onRequest(writer, request, request.Context().Value(quicConnKey{}).(*quic.Conn))
		}),
	}
	go server.Serve(packetConn)
	t.Cleanup(func() {
		_ = server.Close()
		_ = packetConn.Close()
	})
	return M.SocksaddrFromNet(packetConn.LocalAddr())
}

func closeStale(conn *quic.Conn) {
	_ = conn.CloseWithError(registrationStaleLx, "registration-stale")
}

// closeAfterHandshake refuses as soon as the client certificate is there. An
// earlier close goes out without the code of the application.
func closeAfterHandshake(conn *quic.Conn) {
	go func() {
		<-conn.HandshakeComplete()
		closeStale(conn)
	}()
}

func answerStale(_ http.ResponseWriter, _ *http.Request, conn *quic.Conn) { closeStale(conn) }

// legDialer sends the UDP and the TCP of a node to servers of their own and
// counts the dials.
type legDialer struct {
	udp, tcp           M.Socksaddr
	udpDials, tcpDials atomic.Int32
	err                error
}

func (d *legDialer) DialContext(ctx context.Context, network string, _ M.Socksaddr) (net.Conn, error) {
	destination := d.tcp
	if N.NetworkName(network) == N.NetworkUDP {
		d.udpDials.Add(1)
		destination = d.udp
	} else {
		d.tcpDials.Add(1)
	}
	if d.err != nil {
		return nil, d.err
	}
	return N.SystemDialer.DialContext(ctx, network, destination)
}

func (d *legDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, errors.New("unexpected ListenPacket")
}

// newRefusalOutbound is a WARP node in `auto` over dialer. HTTP/2 does not start
// by the clock.
func newRefusalOutbound(t *testing.T, dialer *legDialer) *Outbound {
	t.Helper()
	h2TLSConfig, _ := prepared(t, true)
	h2TLSClient, err := buildH2TLSClient(t.Context(), discardLogger{}, option.MASQUEOutboundOptions{}, h2TLSConfig.ServerName, h2TLSConfig)
	require.NoError(t, err)
	o := newH3BoundTestOutbound(t, M.ParseSocksaddr("162.159.198.2:443"))
	o.dialer = dialer
	o.profile = masque.ProfileCloudflare()
	o.uri = masque.CloudflareConnectURI
	o.network, o.autoMode, o.autoH3Delay = "h3", true, time.Hour
	o.h2TLSClient = h2TLSClient
	return o
}

func listenAlert(t *testing.T) M.Socksaddr {
	t.Helper()
	listener, err := warprefusal.ListenAlert(testServerCertificates(t)[0], warprefusal.CertificateUnknown, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	return M.SocksaddrFromNet(listener.Addr())
}

// connectBounded fails the test instead of hanging it.
func connectBounded(t *testing.T, o *Outbound, network string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	closer, _, network, err := o.connect(ctx, network)
	if closer != nil {
		_ = closer.Close()
	}
	return network, err
}

// A refused registration over HTTP/3 ends the bring-up, whatever moment it comes
// at: HTTP/2 is not dialed and is not remembered.
func TestWARPRefusedOverH3(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name      string
		onConn    func(*quic.Conn)
		onRequest func(http.ResponseWriter, *http.Request, *quic.Conn)
	}{
		{"before CONNECT", closeAfterHandshake, answerStale},
		{"after CONNECT", nil, answerStale},
	} {
		for _, autoMode := range []bool{true, false} {
			t.Run(fmt.Sprint(test.name, ", auto ", autoMode), func(t *testing.T) {
				t.Parallel()
				dialer := &legDialer{udp: startRefusalServer(t, test.onConn, test.onRequest), tcp: listenAlert(t)}
				o := newRefusalOutbound(t, dialer)
				o.autoMode = autoMode
				for range 3 {
					network, err := connectBounded(t, o, o.effectiveNetwork())
					require.Equal(t, "h3", network)
					requireRefused(t, err, "registration-stale")
				}
				require.EqualValues(t, 3, dialer.udpDials.Load())
				require.Zero(t, dialer.tcpDials.Load(), "HTTP/2 is not tried")
				require.Nil(t, o.autoNetwork.Load())
			})
		}
	}
}

// HTTP/2 alone, or remembered by `auto`: HTTP/3 is not tried, and HTTP/2 is not
// to blame.
func TestWARPRefusedOverH2(t *testing.T) {
	t.Parallel()
	for _, autoMode := range []bool{true, false} {
		t.Run(fmt.Sprint("auto ", autoMode), func(t *testing.T) {
			t.Parallel()
			dialer := &legDialer{udp: startRefusalServer(t, nil, answerStale), tcp: listenAlert(t)}
			o := newRefusalOutbound(t, dialer)
			o.network, o.autoMode = "h2", autoMode
			o.rememberNetwork("h2")
			for range 3 {
				network, err := connectBounded(t, o, o.effectiveNetwork())
				require.Equal(t, "h2", network)
				requireRefused(t, err, "remote error: tls: unknown certificate")
			}
			require.EqualValues(t, 3, dialer.tcpDials.Load())
			require.Zero(t, dialer.udpDials.Load(), "HTTP/3 is not tried")
			require.Equal(t, "h2", o.autoNetwork.Load().network)
		})
	}
}

// HTTP/2 has started after a silent HTTP/3 and brings the refusal: HTTP/3 is
// cancelled and not waited for.
func TestWARPRefusedOverH2AfterSilentH3(t *testing.T) {
	t.Parallel()
	o := newRefusalOutbound(t, &legDialer{tcp: listenAlert(t)})
	o.autoH3Delay = time.Millisecond
	cancelled := make(chan struct{})
	o.legsForTest = &connectLegs{
		h3: func(ctx context.Context, _ time.Duration) (io.Closer, masque.IpConn, error) {
			<-ctx.Done()
			close(cancelled)
			return nil, nil, ctx.Err()
		},
		h2: o.connectH2,
	}
	network, err := connectBounded(t, o, "h3")
	require.Equal(t, "h2", network)
	requireRefused(t, err, "remote error: tls: unknown certificate")
	require.Nil(t, o.autoNetwork.Load())
	<-cancelled
}

// HTTP/2 has failed for a reason of its own, HTTP/3 brings the refusal later:
// it is the whole error.
func TestWARPRefusedOverLateH3(t *testing.T) {
	t.Parallel()
	for _, start := range []string{"h3", "h2"} {
		t.Run("from "+start, func(t *testing.T) {
			t.Parallel()
			o := newRefusalOutbound(t, &legDialer{udp: startRefusalServer(t, nil, answerStale)})
			o.autoH3Delay = time.Millisecond
			h2Failed := make(chan struct{})
			o.legsForTest = &connectLegs{
				h3: func(ctx context.Context, _ time.Duration) (io.Closer, masque.IpConn, error) {
					<-h2Failed
					return o.connectH3WithBudget(ctx, 0)
				},
				h2: func(context.Context) (io.Closer, masque.IpConn, error) {
					close(h2Failed)
					return nil, nil, errors.New("tcp refused")
				},
			}
			network, err := connectBounded(t, o, start)
			require.Equal(t, "h3", network)
			requireRefused(t, err, "registration-stale")
			require.NotContains(t, err.Error(), "tcp refused")
			require.Nil(t, o.autoNetwork.Load())
		})
	}
}

// Any other answer over HTTP/3 leads to HTTP/2, as before.
func TestWARPOtherAnswerFallsBackToH2(t *testing.T) {
	t.Parallel()
	dialer := &legDialer{udp: startRefusalServer(t, nil, func(writer http.ResponseWriter, _ *http.Request, _ *quic.Conn) {
		writer.WriteHeader(http.StatusForbidden)
	}), tcp: listenAlert(t)}
	o := newRefusalOutbound(t, dialer)
	network, err := connectBounded(t, o, "h3")
	require.Equal(t, "h2", network)
	requireRefused(t, err, "remote error: tls: unknown certificate")
	require.EqualValues(t, 1, dialer.tcpDials.Load())
}

// A server that is not WARP: the code means nothing.
func TestStandardProfileHasNoWARPRefusal(t *testing.T) {
	t.Parallel()
	o := newH3BoundTestOutbound(t, startRefusalServer(t, nil, answerStale))
	_, _, err := o.connectH3Once(t.Context(), 0)
	require.ErrorContains(t, err, "registration-stale")
	require.False(t, errors.Is(err, ErrRegistrationRefusedLx), "%v", err)
}

// An open tunnel that WARP closes with the same code names the reason too.
func TestWARPRefusalClosesOpenTunnel(t *testing.T) {
	t.Parallel()
	opened := make(chan *quic.Conn, 1)
	o := newRefusalOutbound(t, &legDialer{udp: startRefusalServer(t, nil, func(writer http.ResponseWriter, request *http.Request, conn *quic.Conn) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		opened <- conn
		<-request.Context().Done()
	})})
	journal := &warnRecorder{}
	o.logger = journal
	closer, ipConn, err := o.connectH3Once(t.Context(), 0)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	closeStale(<-opened)
	o.pumpFromTunnel(&session{ctx: ctx, cancel: cancel, ipConn: ipConn, closer: closer})
	require.Len(t, journal.warns, 1)
	require.Contains(t, journal.warns[0], "masque: tunnel died: read from tunnel: "+refusalText)
	require.Contains(t, journal.warns[0], "registration-stale")
}

// The registration of a WARP node in the detour is not ours: both legs are tried,
// the text stays.
func TestWARPRefusalOfDetour(t *testing.T) {
	t.Parallel()
	dialer := &legDialer{err: E.Cause1(ErrRegistrationRefusedLx, errors.New("registration-stale"))}
	_, err := connectBounded(t, newRefusalOutbound(t, dialer), "h3")
	require.False(t, errors.Is(err, ErrRegistrationRefusedLx), "%v", err)
	require.ErrorContains(t, err, refusalText)
	require.EqualValues(t, 1, dialer.udpDials.Load())
	require.EqualValues(t, 1, dialer.tcpDials.Load())
}

// lx.sniff_guard: a refusal is neither retried with the opposite decision nor
// counted against the path, and a pair that waits for the next dial stays.
func TestWARPRefusalIsNoFailureOfPath(t *testing.T) {
	t.Parallel()
	refused := E.Cause1(ErrRegistrationRefusedLx, errors.New("registration-stale"))
	for _, network := range []string{"h3", "h2"} {
		t.Run(network, func(t *testing.T) {
			t.Parallel()
			o, node := sniffGuardOutbound(t)
			o.autoH3Delay = time.Hour
			var calls []string
			o.legsForTest = guardLegs(&calls,
				func(context.Context, bool) error { return refused },
				func(bool) error { return refused })
			for range 2 {
				_, err := connectBounded(t, o, network)
				require.ErrorIs(t, err, ErrRegistrationRefusedLx)
			}
			require.Equal(t, []string{network + ":false", network + ":false"}, calls)
			for _, proto := range []lxsniffguard.Proto{lxsniffguard.ProtoQUIC, lxsniffguard.ProtoTLS} {
				require.False(t, node.Peek(proto, lxsniffguard.Path{Direct: true}).Protect)
			}
		})
	}
}

type testAlert uint8

func (a testAlert) Error() string { return fmt.Sprint("tls: alert ", uint8(a)) }

func TestWARPRefusalForms(t *testing.T) {
	t.Parallel()
	o := &Outbound{profile: masque.ProfileCloudflare()}
	stale := &quic.ApplicationError{Remote: true, ErrorCode: registrationStaleLx, ErrorMessage: "registration-stale"}
	alert := func(code uint8) error { return &net.OpError{Op: "remote error", Err: testAlert(code)} }
	for _, test := range []struct {
		name string
		err  error
		want bool
	}{
		{"QUIC", E.Cause(stale, "dial quic"), true},
		{"HTTP/3", E.Cause(&http3.Error{Remote: true, ErrorCode: registrationStaleLx}, "read response"), true},
		{"another code", &quic.ApplicationError{Remote: true, ErrorCode: 0x100, ErrorMessage: "registration-stale"}, false},
		{"our own close", &quic.ApplicationError{ErrorCode: registrationStaleLx}, false},
		{"our own HTTP/3 error", &http3.Error{ErrorCode: registrationStaleLx}, false},
		{"the QUIC under the socket", errors.Join(quic.ErrTransportClosed, stale), false},
		{"alert 46", E.Cause(alert(46), "read response"), true},
		{"alert 42", alert(42), false},
		{"alert 46 of ours", &net.OpError{Op: "local error", Err: testAlert(46)}, false},
		{"the text alone", errors.New("remote error: tls: unknown certificate"), false},
	} {
		err := o.refusalLx(test.err)
		if test.want {
			requireRefused(t, err, "")
		} else {
			require.Equal(t, test.err, err, test.name)
		}
	}
	require.NoError(t, o.refusalLx(nil))
}

// alertInHandshakeDialer answers the ClientHello with the alert in the clear, as
// anyone on the path can.
type alertInHandshakeDialer struct{ N.Dialer }

func (alertInHandshakeDialer) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		_, _ = server.Read(make([]byte, 16384))
		_, _ = server.Write([]byte{21, 3, 3, 0, 2, 2, warprefusal.CertificateUnknown})
	}()
	return client, nil
}

func TestWARPAlertInHandshakeIsNoRefusal(t *testing.T) {
	t.Parallel()
	o := newRefusalOutbound(t, nil)
	o.dialer = alertInHandshakeDialer{}
	_, _, err := o.connectH2Once(t.Context())
	require.ErrorContains(t, err, "remote error: tls: unknown certificate")
	require.False(t, errors.Is(err, ErrRegistrationRefusedLx), "%v", err)
}
