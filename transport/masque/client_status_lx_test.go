//go:build with_quic

package masque

import (
	"context"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 203 — the status of a tunnel over real HTTP/3 and HTTP/2 servers on
// loopback, on a network that can be cut.

// statusDialer refuses UDP or TCP on demand. A held dial waits for release.
type statusDialer struct {
	N.Dialer
	udpBlocked atomic.Bool
	tcpBlocked atomic.Bool
	hold       chan struct{}
}

func (d *statusDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if d.hold != nil {
		select {
		case <-d.hold:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if N.NetworkName(network) == N.NetworkUDP {
		if d.udpBlocked.Load() {
			return nil, E.New("udp blocked")
		}
	} else if d.tcpBlocked.Load() {
		return nil, E.New("tcp blocked")
	}
	return d.Dialer.DialContext(ctx, network, destination)
}

func newStatusClient(t *testing.T, dialer *statusDialer) *Client {
	t.Helper()
	address := startVersionServer(t, true)
	dialer.Dialer = N.SystemDialer
	httpClient, err := transportHTTP.NewClientWithTLS(t.Context(), log.NewNOPFactory().Logger(), dialer,
		option.ServerOptions{Server: address.AddrString(), ServerPort: address.Port},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.com", Insecure: true},
		nil, transportHTTP.ClientOptions{Version: 3})
	require.NoError(t, err)
	client, err := NewClient(ClientOptions{
		Context:          t.Context(),
		Logger:           logger.NOP(),
		HTTPClient:       httpClient,
		Path:             "/",
		HTTP2ConnectMode: "plain",
		Address:          []netip.Prefix{netip.MustParsePrefix("172.16.0.2/32")},
		Handler:          newTestClientHandler(),
	})
	require.NoError(t, err)
	client.Start()
	t.Cleanup(func() { client.Close() })
	return client
}

func requireState(t *testing.T, client *Client, state string) adapter.MASQUEStatus {
	t.Helper()
	var status adapter.MASQUEStatus
	require.Eventually(t, func() bool {
		status = client.StatusLx()
		return status.State == state
	}, 10*time.Second, 5*time.Millisecond, "state %s", state)
	return status
}

func TestStatusConnectingThenUp(t *testing.T) {
	t.Parallel()
	dialer := &statusDialer{hold: make(chan struct{})}
	client := newStatusClient(t, dialer)
	require.Equal(t, adapter.MASQUEStatus{State: adapter.EndpointStateConnecting}, client.StatusLx())

	close(dialer.hold)
	status := requireState(t, client, adapter.EndpointStateUp)
	require.Equal(t, "h3", status.Transport)
	require.WithinDuration(t, time.Now(), status.ConnectedSince, 10*time.Second)
	require.Empty(t, status.LastError)
	require.Empty(t, status.HTTP3Error)

	client.Suspend()
	require.Equal(t, adapter.MASQUEStatus{State: adapter.EndpointStateAsleep}, client.StatusLx(),
		"a pause is not a failure, and the call does not end it")
	client.ResumeLx()
	requireState(t, client, adapter.EndpointStateUp)
	client.RestartSession()
	require.Empty(t, requireState(t, client, adapter.EndpointStateUp).LastError, "a network change is not a failure")

	require.NoError(t, client.Close())
	require.Equal(t, adapter.EndpointStateDown, client.StatusLx().State)
}

// The tunnel that came up over HTTP/2 has no failed attempt at all: the reason
// is in HTTP3Error, and it stays after HTTP/3 is back.
func TestStatusHTTP3Fallback(t *testing.T) {
	t.Parallel()
	dialer := &statusDialer{}
	dialer.udpBlocked.Store(true)
	client := newStatusClient(t, dialer)
	status := requireState(t, client, adapter.EndpointStateUp)
	require.Equal(t, "h2", status.Transport)
	require.Empty(t, status.LastError)
	require.Contains(t, status.HTTP3Error, "udp blocked")
	require.False(t, status.HTTP3ErrorTime.After(status.ConnectedSince))

	dialer.udpBlocked.Store(false)
	client.RestartSession()
	var back adapter.MASQUEStatus
	require.Eventually(t, func() bool {
		back = client.StatusLx()
		return back.Transport == "h3"
	}, 10*time.Second, 5*time.Millisecond)
	require.Equal(t, status.HTTP3Error, back.HTTP3Error)
	require.Equal(t, status.HTTP3ErrorTime, back.HTTP3ErrorTime)
}

// A failed attempt shows both versions' errors, and they outlive the next,
// successful one.
func TestStatusFailedAttempt(t *testing.T) {
	t.Parallel()
	dialer := &statusDialer{}
	dialer.udpBlocked.Store(true)
	dialer.tcpBlocked.Store(true)
	client := newStatusClient(t, dialer)
	status := requireState(t, client, adapter.EndpointStateDown)
	require.Contains(t, status.LastError, "tcp blocked")
	require.WithinDuration(t, time.Now(), status.LastErrorTime, 10*time.Second)
	require.Contains(t, status.HTTP3Error, "udp blocked")
	require.Empty(t, status.Transport)
	require.Zero(t, status.ConnectedSince)

	dialer.tcpBlocked.Store(false)
	up := requireState(t, client, adapter.EndpointStateUp)
	require.Equal(t, "h2", up.Transport)
	require.Contains(t, up.LastError, "tcp blocked")
	require.False(t, up.LastErrorTime.After(up.ConnectedSince))
}

// The break of an open tunnel is a failure with its reason.
func TestStatusBrokenTunnel(t *testing.T) {
	t.Parallel()
	client := newStatusClient(t, &statusDialer{})
	opened := requireState(t, client, adapter.EndpointStateUp)
	client.activeSession().cancel(E.New("peer gone"))
	require.NotEqual(t, adapter.EndpointStateUp, client.StatusLx().State)
	status := requireState(t, client, adapter.EndpointStateDown)
	require.Equal(t, "peer gone", status.LastError)
	require.False(t, status.LastErrorTime.Before(opened.ConnectedSince))
}

// A server that does not answer at all: the failed attempt names the address
// and both versions, not the bare end of the context.
func TestStatusSilentServerNamesAddress(t *testing.T) {
	t.Parallel()
	dialer := &statusDialer{hold: make(chan struct{})}
	client := newStatusClient(t, dialer)
	var status adapter.MASQUEStatus
	require.Eventually(t, func() bool {
		status = client.StatusLx()
		return status.LastError != ""
	}, 2*C.TCPTimeout, 50*time.Millisecond)
	server := client.httpClient.ServerLx()
	require.Contains(t, server, "127.0.0.1:")
	// HTTP/3 ends with its own time at the same moment: either of its two
	// errors may be the last one.
	require.Contains(t, status.LastError, "open tunnel to "+server+": HTTP/3 unavailable: ")
	require.Contains(t, status.LastError, "; HTTP/2 TCP connection: context deadline exceeded")
}

// A server that accepts TCP and says nothing more: the error names the TLS
// handshake as the step the time ran out at.
func TestStatusSilentTLSNamesStep(t *testing.T) {
	t.Parallel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { conn.Close() })
		}
	}()
	address := M.SocksaddrFromNet(listener.Addr())
	dialer := &statusDialer{Dialer: N.SystemDialer}
	dialer.udpBlocked.Store(true)
	httpClient, err := transportHTTP.NewClientWithTLS(t.Context(), log.NewNOPFactory().Logger(), dialer,
		option.ServerOptions{Server: address.AddrString(), ServerPort: address.Port},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.com", Insecure: true},
		nil, transportHTTP.ClientOptions{Version: 3})
	require.NoError(t, err)
	client, err := NewClient(ClientOptions{
		Context:          t.Context(),
		Logger:           logger.NOP(),
		HTTPClient:       httpClient,
		Path:             "/",
		HTTP2ConnectMode: "plain",
		Address:          []netip.Prefix{netip.MustParsePrefix("172.16.0.2/32")},
		Handler:          newTestClientHandler(),
	})
	require.NoError(t, err)
	client.Start()
	t.Cleanup(func() { client.Close() })
	var status adapter.MASQUEStatus
	require.Eventually(t, func() bool {
		status = client.StatusLx()
		return status.LastError != ""
	}, 2*C.TCPTimeout, 50*time.Millisecond)
	t.Log(status.LastError)
	require.Contains(t, status.LastError, "open tunnel to "+address.String()+": ")
	require.Contains(t, status.LastError, "udp blocked; HTTP/2 TLS handshake: context deadline exceeded")
}
