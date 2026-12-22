package masque

// lx: SPEC 021 B1 — the sleep of the tunnel, end to end through ensureSession:
// a silent tunnel is taken down after the window, traffic keeps it up, the next
// dial builds a new one.

import (
	"context"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/transport/masque"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// countingIpConn is a tunnel that only counts the packets sent into it.
type countingIpConn struct {
	*blockingIpConn
	written atomic.Int32
}

func (c *countingIpConn) WritePacket([]byte) ([]byte, error) {
	c.written.Add(1)
	return nil, nil
}

func waitTrue(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("timeout: ", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestIdleSuspendTakesSilentTunnelDown(t *testing.T) {
	t.Parallel()
	requireUserspaceStack(t)
	var dials atomic.Int32
	closer := &countingCloser{}
	conn := &countingIpConn{blockingIpConn: newBlockingIpConn()}
	o := newCloseTestOutbound(&connectLegs{
		h3: func(context.Context, time.Duration) (io.Closer, masque.IpConn, error) {
			if dials.Add(1) == 1 {
				return closer, conn, nil
			}
			return stubCloser{}, newBlockingIpConn(), nil
		},
		h2: failH2,
	})
	defer o.Close()
	o.idleTimeout = time.Second

	first, err := o.ensureSession(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// Traffic for three windows: every datagram leaves the stack through
	// pumpToTunnel and moves the activity mark.
	socket, err := first.device.DialContext(context.Background(), N.NetworkUDP, M.ParseSocksaddr("1.1.1.1:53"))
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	const datagrams = 15
	for range datagrams {
		if _, err = socket.Write([]byte("ping")); err != nil {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if readSession(o) != first {
		t.Fatal("a tunnel with traffic must not be suspended")
	}
	if got := conn.written.Load(); got < datagrams {
		t.Fatalf("tunnel got %d packets, want at least %d", got, datagrams)
	}

	waitTrue(t, "a silent tunnel must be suspended", func() bool { return readSession(o) == nil })
	waitTrue(t, "the suspended tunnel must be closed", func() bool { return closer.closed.Load() == 1 })
	select {
	case <-conn.done:
	default:
		t.Fatal("the ip conn of the suspended tunnel must be closed")
	}

	second, err := o.ensureSession(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if second == first || dials.Load() != 2 {
		t.Fatalf("the next dial must build a new tunnel, dials %d", dials.Load())
	}
}

// failingWriteIpConn refuses the first packet.
type failingWriteIpConn struct {
	*blockingIpConn
}

func (c *failingWriteIpConn) WritePacket([]byte) ([]byte, error) { return nil, net.ErrClosed }

// A failed write into the tunnel ends the session, so the next dial rebuilds.
func TestPumpToTunnelWriteFailureTearsDown(t *testing.T) {
	t.Parallel()
	requireUserspaceStack(t)
	conn := &failingWriteIpConn{newBlockingIpConn()}
	o := newCloseTestOutbound(&connectLegs{
		h3: func(context.Context, time.Duration) (io.Closer, masque.IpConn, error) {
			return stubCloser{}, conn, nil
		},
		h2: failH2,
	})
	defer o.Close()
	s, err := o.ensureSession(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	socket, err := s.device.DialContext(context.Background(), N.NetworkUDP, M.ParseSocksaddr("1.1.1.1:53"))
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	if _, err = socket.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	waitTrue(t, "a failed write must end the session", func() bool { return readSession(o) == nil })
	<-conn.done
}

// A dial whose time ran out in the queue for the tunnel dials nothing.
func TestEnsureSessionExpiredCallerDoesNotDial(t *testing.T) {
	t.Parallel()
	var dials atomic.Int32
	o := newCloseTestOutbound(&connectLegs{
		h3: func(context.Context, time.Duration) (io.Closer, masque.IpConn, error) {
			dials.Add(1)
			return nil, nil, errors.New("unexpected")
		},
		h2: failH2,
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := o.ensureSession(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if dials.Load() != 0 {
		t.Fatal("an expired caller must not dial")
	}
}
