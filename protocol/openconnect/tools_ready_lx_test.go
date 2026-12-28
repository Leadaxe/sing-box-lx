package openconnect

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-box/adapter"
	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-openconnect"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 198 — the `tools` commands wait for the OpenConnect tunnel after
// post-start. The gateway is in memory and accepts the CSTP CONNECT of a
// client that already has a cookie; the clock is the fake one of
// testing/synctest.

type toolsReadyGateway struct {
	N.Dialer
	delay       time.Duration
	certificate *tls.Certificate
}

func (g *toolsReadyGateway) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	select {
	case <-time.After(g.delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	client, server := net.Pipe()
	go g.serve(tls.Server(server, &tls.Config{
		Certificates:           []tls.Certificate{*g.certificate},
		SessionTicketsDisabled: true,
	}))
	return client, nil
}

func (g *toolsReadyGateway) serve(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	_, err := http.ReadRequest(reader)
	if err != nil {
		return
	}
	_, err = io.WriteString(conn, "HTTP/1.1 200 OK\r\n"+
		"X-CSTP-Version: 1\r\n"+
		"X-CSTP-Address: 10.9.0.2\r\n"+
		"X-CSTP-Netmask: 255.255.255.0\r\n"+
		"X-CSTP-MTU: 1400\r\n\r\n")
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, reader)
}

type toolsReadyDevice struct {
	device.Device
}

func (d *toolsReadyDevice) Start() error { return nil }

func (d *toolsReadyDevice) UpdateConfiguration(device.Configuration) error { return nil }

func (d *toolsReadyDevice) WriteInboundBuffers([]*buf.Buffer) error { return nil }

func runToolsReady(t *testing.T, onDemand bool, delay time.Duration, test func(t *testing.T, endpoint *Endpoint)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		certificate, err := boxTLS.GenerateKeyPair(nil, nil, time.Now, "vpn.example")
		require.NoError(t, err)
		loopContext, cancelLoop := context.WithCancel(context.Background())
		endpoint := &Endpoint{
			endpointBase:  endpointBase{logger: log.NewNOPFactory().NewLogger("openconnect")},
			loopContext:   loopContext,
			cancelLoop:    cancelLoop,
			device:        &toolsReadyDevice{},
			statusUpdated: make(chan struct{}),
			onDemand:      onDemand,
		}
		endpoint.state.Store(&clientState{})
		endpoint.client, err = openconnect.NewClient(openconnect.ClientOptions{
			Context:               loopContext,
			Server:                "https://vpn.example",
			Flavor:                openconnect.FlavorAnyConnect,
			Cookie:                "webvpn=token",
			NoUDP:                 true,
			TLSConfig:             openconnect.ClientTLSOptions{Config: &tls.Config{InsecureSkipVerify: true}},
			Dialer:                &toolsReadyGateway{delay: delay, certificate: certificate},
			ProxiedDialer:         true,
			Logger:                endpoint.logger,
			OnTunnelConfiguration: endpoint.handleTunnelConfiguration,
		})
		require.NoError(t, err)
		scope := adapter.NewScope(context.Background(), endpoint.logger)
		scope.Add(func() error {
			cancelLoop()
			return nil
		})
		if onDemand {
			endpoint.client.Suspend()
		}
		require.NoError(t, endpoint.Start(adapter.StartStatePostStart, scope))
		test(t, endpoint)
		require.NoError(t, scope.Close())
		synctest.Wait()
	})
}

func toolsReadyDial(ctx context.Context, endpoint *Endpoint) error {
	_, err := endpoint.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("10.9.0.1:80"))
	return err
}

// Right after post-start a delay measurement is refused (SPEC 110 §15); the
// wait returns once the tunnel
// is up and the endpoint accepts dials.
func TestToolsWaitEndpointReady(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, 400*time.Millisecond, func(t *testing.T, endpoint *Endpoint) {
		require.EqualError(t, toolsReadyDial(urltest.WithMeasureLx(t.Context()), endpoint), "endpoint is not ready yet")
		start := time.Now()
		require.NoError(t, endpoint.WaitEndpointReady(t.Context()))
		require.Equal(t, 400*time.Millisecond, time.Since(start))
		require.True(t, endpoint.ready())
	})
}

// An on_demand endpoint is resumed by the wait.
func TestToolsWaitEndpointReadyOnDemand(t *testing.T) {
	t.Parallel()
	runToolsReady(t, true, 400*time.Millisecond, func(t *testing.T, endpoint *Endpoint) {
		time.Sleep(time.Minute)
		require.False(t, endpoint.client.Ready())
		require.True(t, endpoint.EndpointNotReady(), "asleep by the order of the reference manager (SPEC 019, K1)")
		require.NoError(t, endpoint.WaitEndpointReady(t.Context()))
		require.False(t, endpoint.EndpointNotReady())
		require.True(t, endpoint.ready())
	})
}

// A tunnel that does not come up ends the wait at the caller's deadline.
func TestToolsWaitEndpointReadyTimeout(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, time.Hour, func(t *testing.T, endpoint *Endpoint) {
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
	runToolsReady(t, false, time.Hour, func(t *testing.T, endpoint *Endpoint) {
		time.AfterFunc(time.Second, func() { _ = endpoint.client.Close() })
		start := time.Now()
		require.Error(t, endpoint.WaitEndpointReady(t.Context()))
		require.Equal(t, time.Second, time.Since(start))
	})
}
