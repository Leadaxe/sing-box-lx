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
	held      atomic.Pointer[chan struct{}] // datagrams of the server wait in the socket
}

func (c *forgottenConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if held := c.held.Load(); held != nil {
		<-*held
	}
	return n, err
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

// hold keeps what the server sends from now on in the socket until release.
func (d *forgetfulDialer) hold() (release func()) {
	d.access.Lock()
	defer d.access.Unlock()
	held := make(chan struct{})
	conn := d.conns[len(d.conns)-1]
	conn.held.Store(&held)
	return func() {
		conn.held.Store(nil)
		close(held)
	}
}

type wakeStand struct {
	*Client
	dialer *forgetfulDialer
	slept  atomic.Int64
}

func newWakeStand(t *testing.T) *wakeStand {
	t.Helper()
	address := startVersionServer(t, true)
	s := &wakeStand{dialer: &forgetfulDialer{Dialer: N.SystemDialer}}
	httpClient, err := transportHTTP.NewClientWithTLS(t.Context(), log.NewNOPFactory().Logger(), s.dialer,
		option.ServerOptions{Server: address.AddrString(), ServerPort: address.Port},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.com", Insecure: true},
		nil, transportHTTP.ClientOptions{Version: 3})
	require.NoError(t, err)
	s.Client, err = NewClient(ClientOptions{
		Context:    t.Context(),
		Logger:     logger.NOP(),
		HTTPClient: httpClient,
		Path:       "/",
		Address:    []netip.Prefix{netip.MustParsePrefix("172.16.0.2/32")},
		Handler:    newTestClientHandler(),
		LX:         ClientLXOptions{WallNow: func() time.Time { return time.Now().Add(time.Duration(s.slept.Load())) }},
	})
	require.NoError(t, err)
	s.Start()
	t.Cleanup(func() { s.Close() })
	require.Eventually(t, s.UpLx, 10*time.Second, 5*time.Millisecond)
	time.Sleep(200 * time.Millisecond) // the last packets of the opening
	return s
}

func (s *wakeStand) send(t *testing.T) {
	t.Helper()
	packet := buf.NewSize(PacketHeadroom + 1500)
	packet.Resize(PacketHeadroom, 0)
	_, err := packet.Write(testIPv4Packet(netip.MustParseAddr("172.16.0.2"), netip.MustParseAddr("1.1.1.1")))
	require.NoError(t, err)
	require.NoError(t, s.WritePacketBuffers([]*buf.Buffer{packet}, false))
}

// requireReopened leaves a loaded machine time enough; the idle timeout, which
// would reopen the tunnel too, is 30 s.
func (s *wakeStand) requireReopened(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool { return s.dialer.dials() == 2 && s.UpLx() }, 15*time.Second, 20*time.Millisecond)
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
			s := newWakeStand(t)
			s.slept.Store(int64(test.slept))
			if test.forgotten {
				s.dialer.forget()
			}
			s.CheckAfterSleepLx()
			if test.send {
				s.send(t)
			}
			if test.reopened {
				s.requireReopened(t)
				return
			}
			time.Sleep(wakeAnswerLx + 2*time.Second)
			require.Equal(t, 1, s.dialer.dials())
			require.True(t, s.UpLx())
		})
	}
}

// A packet the server sent before the sleep is read after it. It is no answer,
// neither to a check that begins nor to one the sleep has found running.
func TestCheckAfterSleepBufferedPacket(t *testing.T) {
	t.Parallel()
	for name, running := range map[string]bool{"first check": false, "check running": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newWakeStand(t)
			if running {
				s.slept.Store(int64(time.Minute))
				s.CheckAfterSleepLx()
				time.Sleep(3 * wakeLookLx)
			}
			release := s.dialer.hold()
			s.send(t)
			time.Sleep(50 * time.Millisecond) // the server has acknowledged it
			s.dialer.forget()
			s.slept.Add(int64(5 * time.Minute))
			s.CheckAfterSleepLx()
			s.send(t)
			release()
			s.requireReopened(t)
		})
	}
}
