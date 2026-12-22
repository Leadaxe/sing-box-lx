//go:build with_quic

package masque

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 199 — a network change forgets that HTTP/3 failed before the
// tunnel client reconnects: the endpoint that fell back to HTTP/2 tries
// HTTP/3 again on the new network.
func TestRestartSessionRetriesHTTP3(t *testing.T) {
	t.Parallel()
	stand := newMTUStand(t, 1280, 3, blockUDP)
	stand.requireSession(t, "h2", 1280)
	stand.dialer.udpBlocked.Store(false)
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.requireSession(t, "h3", 1280)
}

// stuckPath makes writes of the QUIC sockets wait, as a datagram conn carried
// in a stream does when the TCP connection under it stopped draining.
type stuckPath struct {
	N.Dialer
	access  sync.Mutex
	release chan struct{} // nil: writes pass
	entered chan struct{}
}

func (p *stuckPath) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	conn, err := p.Dialer.DialContext(ctx, network, destination)
	if err != nil || N.NetworkName(network) != N.NetworkUDP {
		return conn, err
	}
	return &stuckConn{Conn: conn, path: p}, nil
}

func (p *stuckPath) stick() {
	p.access.Lock()
	defer p.access.Unlock()
	p.release = make(chan struct{})
}

func (p *stuckPath) unstick() {
	p.access.Lock()
	defer p.access.Unlock()
	if p.release != nil {
		close(p.release)
		p.release = nil
	}
}

type stuckConn struct {
	net.Conn
	path *stuckPath
}

func (c *stuckConn) Write(b []byte) (int, error) {
	c.path.access.Lock()
	release := c.path.release
	c.path.access.Unlock()
	if release != nil {
		select {
		case c.path.entered <- struct{}{}:
		default:
		}
		<-release
	}
	return c.Conn.Write(b)
}

// lx: SPEC 199 — closing the old QUIC connection waits for its last write. On
// a path that stopped draining that wait must not hold the client's lock: every
// packet of the tunnel takes it. The reconnect still waits for the close.
func TestRestartSessionStuckCloseKeepsPacketPath(t *testing.T) {
	t.Parallel()
	path := &stuckPath{entered: make(chan struct{}, 1)}
	stand := newMTUStand(t, 1280, 3, func(stand *mtuStand) {
		path.Dialer = stand.dialer.Dialer
		stand.dialer.Dialer = path
	})
	t.Cleanup(path.unstick)
	stand.requireSession(t, "h3", 1280)

	path.stick()
	restarted := make(chan struct{})
	go func() {
		defer close(restarted)
		stand.endpoint.InterfaceUpdated(context.Background())
	}()
	select {
	case <-path.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the close of the old connection never wrote")
	}
	time.Sleep(100 * time.Millisecond)
	select {
	case <-restarted:
		t.Fatal("the stand must keep the close waiting")
	default:
	}

	written := make(chan struct{})
	go func() {
		defer close(written)
		_ = stand.endpoint.WritePackets([][]byte{mtuPacket(100)})
	}()
	select {
	case <-written:
	case <-time.After(2 * time.Second):
		path.unstick()
		t.Fatal("a packet waited for the close of the old connection")
	}
	require.Empty(t, stand.device.mtus, "no new tunnel before the old connections are closed")

	path.unstick()
	stand.requireSession(t, "h3", 1280)
}
