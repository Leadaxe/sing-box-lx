//go:build with_quic

package masque

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 221 — a tunnel after a sleep of the device, over a real HTTP/3 server
// on loopback. The sleep is the wall clock moved ahead of the monotonic one; a
// server that has forgotten the connection is a socket whose datagrams are lost.

type forgetfulDialer struct {
	N.Dialer
	access sync.Mutex
	conns  []*forgottenConn
}

type forgottenConn struct {
	net.Conn
	forgotten atomic.Bool
}

func (c *forgottenConn) Write(p []byte) (int, error) {
	if c.forgotten.Load() {
		return len(p), nil
	}
	return c.Conn.Write(p)
}

func (d *forgetfulDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	conn, err := d.Dialer.DialContext(ctx, network, destination)
	if err != nil || N.NetworkName(network) != N.NetworkUDP {
		return conn, err
	}
	wrapped := &forgottenConn{Conn: conn}
	d.access.Lock()
	defer d.access.Unlock()
	d.conns = append(d.conns, wrapped)
	return wrapped, nil
}

func (d *forgetfulDialer) forget() {
	d.access.Lock()
	defer d.access.Unlock()
	for _, conn := range d.conns {
		conn.forgotten.Store(true)
	}
}

func (d *forgetfulDialer) dials() int {
	d.access.Lock()
	defer d.access.Unlock()
	return len(d.conns)
}

func TestCheckAfterSleepLx(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		slept     time.Duration
		forgotten bool
		send      bool
		reopened  bool
	}{
		"forgotten":                 {5 * time.Minute, true, true, true},
		"alive":                     {5 * time.Minute, false, true, false},
		"forgotten without a sleep": {0, true, true, false},
		"nothing sent":              {5 * time.Minute, true, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			address := startVersionServer(t, true)
			dialer := &forgetfulDialer{Dialer: N.SystemDialer}
			httpClient, err := transportHTTP.NewClientWithTLS(t.Context(), log.NewNOPFactory().Logger(), dialer,
				option.ServerOptions{Server: address.AddrString(), ServerPort: address.Port},
				option.OutboundTLSOptions{Enabled: true, ServerName: "example.com", Insecure: true},
				nil, transportHTTP.ClientOptions{Version: 3})
			require.NoError(t, err)
			var slept atomic.Int64
			client, err := NewClient(ClientOptions{
				Context:    t.Context(),
				Logger:     logger.NOP(),
				HTTPClient: httpClient,
				Path:       "/",
				Address:    []netip.Prefix{netip.MustParsePrefix("172.16.0.2/32")},
				Handler:    newTestClientHandler(),
				LX:         ClientLXOptions{WallNow: func() time.Time { return time.Now().Add(time.Duration(slept.Load())) }},
			})
			require.NoError(t, err)
			client.Start()
			t.Cleanup(func() { client.Close() })
			require.Eventually(t, client.UpLx, 10*time.Second, 5*time.Millisecond)
			time.Sleep(200 * time.Millisecond) // the last packets of the opening

			slept.Store(int64(test.slept))
			if test.forgotten {
				dialer.forget()
			}
			client.CheckAfterSleepLx()
			if test.send {
				packet := buf.NewSize(PacketHeadroom + 1500)
				packet.Resize(PacketHeadroom, 0)
				_, err = packet.Write(testIPv4Packet(netip.MustParseAddr("172.16.0.2"), netip.MustParseAddr("1.1.1.1")))
				require.NoError(t, err)
				require.NoError(t, client.WritePacketBuffers([]*buf.Buffer{packet}, false))
			}
			reopened := func() bool { return dialer.dials() == 2 && client.UpLx() }
			if test.reopened {
				require.Eventually(t, reopened, wakeAnswerLx+2*time.Second, 20*time.Millisecond)
				return
			}
			time.Sleep(wakeAnswerLx + time.Second)
			require.Equal(t, 1, dialer.dials())
			require.True(t, client.UpLx())
		})
	}
}
