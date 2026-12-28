package openvpn

import (
	"context"
	"encoding/hex"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/device"
	ovpn "github.com/sagernet/sing-openvpn"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 198 — the `tools` commands wait for the OpenVPN tunnel after
// post-start. A static_key tunnel is up as soon as its connection is, so a
// dialer in memory with a delay stands in for the server; the clock is the
// fake one of testing/synctest.

type toolsReadyDialer struct {
	N.Dialer
	delay time.Duration
}

func (d *toolsReadyDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	select {
	case <-time.After(d.delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	client, server := net.Pipe()
	go io.Copy(io.Discard, server)
	return client, nil
}

type toolsReadyDevice struct {
	device.Device
}

func (d *toolsReadyDevice) Start() error                                   { return nil }
func (d *toolsReadyDevice) UpdateConfiguration(device.Configuration) error { return nil }
func (d *toolsReadyDevice) WriteInboundBuffers([]*buf.Buffer) error        { return nil }

func toolsReadyStaticKey() []string {
	lines := []string{"-----BEGIN OpenVPN Static key V1-----"}
	for i := range 16 {
		lines = append(lines, hex.EncodeToString([]byte(strings.Repeat(string(rune('a'+i)), 16))))
	}
	return append(lines, "-----END OpenVPN Static key V1-----")
}

func runToolsReady(t *testing.T, onDemand bool, delay time.Duration, test func(t *testing.T, endpoint *ClientEndpoint)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		loopContext, cancelLoop := context.WithCancel(context.Background())
		endpoint := &ClientEndpoint{
			endpointBase:   endpointBase{logger: log.NewNOPFactory().NewLogger("openvpn")},
			ctx:            context.Background(),
			loopContext:    loopContext,
			cancelLoop:     cancelLoop,
			outboundDialer: &toolsReadyDialer{delay: delay},
			device:         &toolsReadyDevice{},
			statusUpdated:  make(chan struct{}),
			onDemand:       onDemand,
		}
		endpoint.state.Store(&clientState{})
		clientOptions, err := endpoint.buildClientOptions(option.OpenVPNClientEndpointOptions{
			Mode:          ovpn.ModeStaticKey,
			ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1194},
			Network:       N.NetworkTCP,
			Cipher:        "AES-256-CBC",
			StaticKey:     toolsReadyStaticKey(),
			Address:       badoption.Listable[netip.Prefix]{netip.MustParsePrefix("10.8.0.2/24")},
			PeerAddress:   common.Ptr(badoption.Addr(netip.MustParseAddr("10.8.0.1"))),
		})
		require.NoError(t, err)
		endpoint.client, err = ovpn.NewClient(clientOptions)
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

func toolsReadyDial(ctx context.Context, endpoint *ClientEndpoint) error {
	_, err := endpoint.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("10.8.0.1:80"))
	return err
}

// Right after post-start a delay measurement is refused (SPEC 110 §15); the
// wait returns once the tunnel
// is up and the endpoint accepts dials.
func TestToolsWaitEndpointReady(t *testing.T) {
	t.Parallel()
	runToolsReady(t, false, 400*time.Millisecond, func(t *testing.T, endpoint *ClientEndpoint) {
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
	runToolsReady(t, true, 400*time.Millisecond, func(t *testing.T, endpoint *ClientEndpoint) {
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
