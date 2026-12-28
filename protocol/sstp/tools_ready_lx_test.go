package sstp

import (
	"bytes"
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-sstp"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 198 — the `tools` commands wait for the SSTP tunnel after
// post-start. The server is the library's own over TLS in memory, the clock is
// the fake one of testing/synctest.

// toolsReadyListener is the client's dialer and the server's listener at once.
type toolsReadyListener struct {
	N.Dialer
	delay time.Duration
	conns chan net.Conn
	done  chan struct{}
	close sync.Once
}

func newToolsReadyListener(delay time.Duration) *toolsReadyListener {
	return &toolsReadyListener{delay: delay, conns: make(chan net.Conn), done: make(chan struct{})}
}

func (l *toolsReadyListener) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	select {
	case <-time.After(l.delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	client, server := net.Pipe()
	serverConn := newToolsReadyConn(server, l.Addr(), toolsReadyClientAddr)
	select {
	case l.conns <- serverConn:
		return newToolsReadyConn(client, toolsReadyClientAddr, l.Addr()), nil
	case <-l.done:
	case <-ctx.Done():
	}
	_ = serverConn.Close()
	return nil, net.ErrClosed
}

func (l *toolsReadyListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *toolsReadyListener) Close() error {
	l.close.Do(func() { close(l.done) })
	return nil
}

func (l *toolsReadyListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 443}
}

var toolsReadyClientAddr net.Addr = &net.TCPAddr{IP: net.IPv4(192, 0, 2, 2), Port: 40000}

// toolsReadyConn is an end of a net.Pipe whose writes are buffered as those of
// a socket are, so both sides may write at once.
type toolsReadyConn struct {
	net.Conn
	local   net.Addr
	remote  net.Addr
	pending chan []byte
	done    chan struct{}
	close   sync.Once
}

func newToolsReadyConn(pipe net.Conn, local net.Addr, remote net.Addr) *toolsReadyConn {
	conn := &toolsReadyConn{Conn: pipe, local: local, remote: remote, pending: make(chan []byte, 1024), done: make(chan struct{})}
	go func() {
		for {
			select {
			case content := <-conn.pending:
				_, err := pipe.Write(content)
				if err != nil {
					return
				}
			case <-conn.done:
				return
			}
		}
	}()
	return conn
}

func (c *toolsReadyConn) Write(content []byte) (int, error) {
	select {
	case c.pending <- bytes.Clone(content):
		return len(content), nil
	case <-c.done:
		return 0, net.ErrClosed
	}
}

func (c *toolsReadyConn) Close() error {
	c.close.Do(func() { close(c.done) })
	return c.Conn.Close()
}

func (c *toolsReadyConn) LocalAddr() net.Addr  { return c.local }
func (c *toolsReadyConn) RemoteAddr() net.Addr { return c.remote }

type toolsReadyQueue struct{}

func (toolsReadyQueue) SetMTU(uint32)              {}
func (toolsReadyQueue) WriteBuffers([]*buf.Buffer) {}
func (toolsReadyQueue) Close() error               { return nil }

type toolsReadyDevice struct {
	device.Device
}

func (d *toolsReadyDevice) Start() error { return nil }

func (d *toolsReadyDevice) UpdateConfiguration(device.Configuration) error { return nil }

func (d *toolsReadyDevice) WriteInboundBuffers([]*buf.Buffer) error { return nil }

func (d *toolsReadyDevice) WaitWriteInboundBuffers([]*buf.Buffer) error { return nil }

func (d *toolsReadyDevice) FrontHeadroom() int { return 0 }

func runToolsReady(t *testing.T, onDemand bool, delay time.Duration, test func(t *testing.T, endpoint *ClientEndpoint)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		logger := log.NewNOPFactory().NewLogger("sstp")
		key, certificate, err := tls.GenerateCertificate(nil, nil, time.Now, "vpn.example", time.Now().Add(24*time.Hour))
		require.NoError(t, err)
		serverTLS, err := tls.NewServer(ctx, logger, option.InboundTLSOptions{
			Enabled:     true,
			ServerName:  "vpn.example",
			Certificate: []string{string(certificate)},
			Key:         []string{string(key)},
		})
		require.NoError(t, err)
		clientTLS, err := tls.NewClient(ctx, logger, "vpn.example", option.OutboundTLSOptions{
			Enabled:     true,
			ServerName:  "vpn.example",
			Certificate: []string{string(certificate)},
		})
		require.NoError(t, err)
		listener := newToolsReadyListener(delay)
		server, err := sstp.NewServer(sstp.ServerOptions{
			Context:                ctx,
			Logger:                 logger,
			TLS:                    serverTLS,
			LocalAddress:           []netip.Prefix{netip.MustParsePrefix("10.8.0.1/24")},
			IncomingPacketHeadroom: func() int { return 0 },
			NewOutboundQueue:       func(func([]*buf.Buffer)) sstp.OutboundQueue { return toolsReadyQueue{} },
			OnRejectedPackets:      func([]sstp.RejectedPacket) {},
		})
		require.NoError(t, err)
		require.NoError(t, server.Start(listener))
		endpoint := &ClientEndpoint{
			endpointBase: &endpointBase{ctx: ctx, logger: logger, device: &toolsReadyDevice{}},
			onDemand:     onDemand,
		}
		endpoint.client, err = sstp.NewClient(sstp.ClientOptions{
			Context:                ctx,
			Logger:                 logger,
			Server:                 M.SocksaddrFromNet(listener.Addr()),
			Dialer:                 listener,
			TLS:                    clientTLS,
			IncomingPacketHeadroom: func() int { return 0 },
			OnTunnelConfiguration:  endpoint.configureTunnel,
			OnTunnelClosed:         func() {},
		})
		require.NoError(t, err)
		scope := adapter.NewScope(ctx, logger)
		if onDemand {
			endpoint.client.Suspend()
		}
		require.NoError(t, endpoint.Start(adapter.StartStatePostStart, scope))
		test(t, endpoint)
		require.NoError(t, scope.Close())
		require.NoError(t, server.Close())
		require.NoError(t, listener.Close())
		synctest.Wait()
	})
}

// Right after post-start a delay measurement is refused (SPEC 110 §15); the
// wait returns once the tunnel
// is up and the endpoint accepts dials.
func TestToolsWaitEndpointReady(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, 400*time.Millisecond, func(t *testing.T, endpoint *ClientEndpoint) {
		require.EqualError(t, endpoint.waitForTunnel(urltest.WithMeasureLx(t.Context())), "endpoint is not ready yet")
		start := time.Now()
		require.NoError(t, endpoint.WaitEndpointReady(t.Context()))
		require.Equal(t, 400*time.Millisecond, time.Since(start))
		require.True(t, endpoint.client.Ready())
	})
}

// An on_demand endpoint is resumed by the wait.
func TestToolsWaitEndpointReadyOnDemand(t *testing.T) {
	t.Parallel()
	runToolsReady(t, true, 400*time.Millisecond, func(t *testing.T, endpoint *ClientEndpoint) {
		time.Sleep(time.Minute)
		require.False(t, endpoint.client.Ready())
		require.True(t, endpoint.EndpointNotReady(), "asleep by the order of the reference manager (SPEC 019, K1)")
		require.NoError(t, endpoint.WaitEndpointReady(t.Context()))
		require.False(t, endpoint.EndpointNotReady())
		require.True(t, endpoint.client.Ready())
	})
}

// A tunnel that does not come up ends the wait at the caller's deadline.
func TestToolsWaitEndpointReadyTimeout(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, time.Hour, func(t *testing.T, endpoint *ClientEndpoint) {
		ctx, cancel := context.WithTimeout(t.Context(), C.TCPTimeout)
		defer cancel()
		start := time.Now()
		require.ErrorIs(t, endpoint.WaitEndpointReady(ctx), context.DeadlineExceeded)
		require.Equal(t, C.TCPTimeout, time.Since(start))
	})
}

// A closed client ends the wait at once with its error.
func TestToolsWaitEndpointReadyClosed(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, time.Hour, func(t *testing.T, endpoint *ClientEndpoint) {
		time.AfterFunc(time.Second, func() { _ = endpoint.client.Close() })
		start := time.Now()
		require.Error(t, endpoint.WaitEndpointReady(t.Context()))
		require.Equal(t, time.Second, time.Since(start))
	})
}
