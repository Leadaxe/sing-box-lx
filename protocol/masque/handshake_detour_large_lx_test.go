//go:build with_quic

package masque

import (
	"context"
	"net"
	"net/netip"
	"os"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/quic-go/qlog"
	"github.com/sagernet/quic-go/qlogwriter"
	"github.com/sagernet/quic-go/quicvarint"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/buf"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 204 — the large datagram of WARP that comes through the temporary
// tunnel (O5, O6, M7).

// measuredConn is the socket of the server. It measures the path as WARP does: a
// large datagram the client acknowledges, and the size is in use after the move
// only when the ACK has come from the direct line.
type measuredConn struct {
	net.PacketConn
	server *detourServer

	access sync.Mutex
	to     string            // where the probe goes, until it has gone
	number qlog.PacketNumber // of the packet with it, -1 before
	last   map[int]string    // where the last datagram of each size came from
	by     string            // where the ACK came from
	kinds  map[string][]byte // the first byte of every datagram from past the temporary tunnel
	// network, when set, is a filter on the direct lines: it tells which of their
	// datagrams pass.
	network func(flow *directFlow, datagram []byte, isReply bool) bool
	flows   map[string]*directFlow
}

// directFlow is what a filter knows of one address and port.
type directFlow struct {
	number  int // from 1
	begun   bool
	isMuted bool
}

func (c *measuredConn) setNetwork(network func(flow *directFlow, datagram []byte, isReply bool) bool) {
	c.access.Lock()
	defer c.access.Unlock()
	c.network = network
}

// passes is asked under access.
func (c *measuredConn) passes(address string, datagram []byte, isReply bool) bool {
	if c.network == nil {
		return true
	}
	flow := c.flows[address]
	if flow == nil {
		if c.flows == nil {
			c.flows = make(map[string]*directFlow)
		}
		flow = &directFlow{number: len(c.flows) + 1}
		c.flows[address] = flow
	}
	return c.network(flow, datagram, isReply)
}

// probe sends a datagram in a real packet, so that QUIC acknowledges it.
func (c *measuredConn) probe(stream *http3.Stream, to string) {
	c.access.Lock()
	c.to, c.number, c.by, c.last = to, -1, "", make(map[int]string)
	c.access.Unlock()
	_ = stream.SendDatagram([]byte{0x3f, 0}) // a context nobody knows
	// Enough for the client to ask for an ACK of its ACKs, which come alone.
	for i := 0; c.server.talks && i < 80; i++ {
		time.Sleep(2 * time.Millisecond)
		_ = stream.SendDatagram([]byte{0x3f, 0})
	}
}

func (c *measuredConn) WriteTo(p []byte, address net.Addr) (int, error) {
	isExit := c.server.isExit(address.String())
	c.access.Lock()
	if !isExit && !c.passes(address.String(), p, true) {
		c.access.Unlock()
		return len(p), nil
	}
	isProbe := c.to == address.String() && c.number >= 0
	if isProbe {
		c.to = ""
	}
	c.access.Unlock()
	if !isProbe {
		return c.PacketConn.WriteTo(p, address)
	}
	// A Handshake packet in front: its keys are gone, QUIC goes on to the next
	// packet of the datagram.
	padding := 1350 - len(p)
	packet := []byte{0xe0, 0, 0, 0, 1, 0, 0}
	packet = quicvarint.AppendWithLen(packet, uint64(padding-len(packet)-2), 2)
	packet = append(append(packet, make([]byte, padding-len(packet))...), p...)
	_, err := c.PacketConn.WriteTo(packet, address)
	return len(p), err
}

func (c *measuredConn) ReadFrom(p []byte) (int, net.Addr, error) {
	n, address, err := c.PacketConn.ReadFrom(p)
	if err == nil && n > 0 && !c.server.isExit(address.String()) {
		c.access.Lock()
		if c.kinds == nil {
			c.kinds = make(map[string][]byte)
		}
		c.kinds[address.String()] = append(c.kinds[address.String()], p[0])
		isLost := !c.passes(address.String(), p[:n], false)
		c.access.Unlock()
		if isLost {
			return 0, address, nil
		}
	}
	if err == nil {
		c.access.Lock()
		if c.last != nil {
			c.last[n] = address.String()
		}
		c.access.Unlock()
	}
	return n, address, err
}

// The journal of QUIC tells the number of the packet with the probe and the
// datagram that acknowledges it.

func (c *measuredConn) trace(context.Context, bool, quic.ConnectionID) qlogwriter.Trace { return c }
func (c *measuredConn) AddProducer() qlogwriter.Recorder                                { return measuredRecorder{c} }

type measuredRecorder struct{ *measuredConn }

func (measuredRecorder) Close() error { return nil }

func (r measuredRecorder) RecordEvent(event qlogwriter.Event) {
	r.access.Lock()
	defer r.access.Unlock()
	switch event := event.(type) {
	case qlog.PacketSent:
		for _, frame := range event.Frames {
			if _, isDatagram := frame.Frame.(*qlog.DatagramFrame); isDatagram && r.to != "" && r.number < 0 {
				r.number = event.Header.PacketNumber
			}
		}
	case qlog.PacketReceived:
		for _, frame := range event.Frames {
			ack, isACK := frame.Frame.(*qlog.AckFrame)
			if !isACK || r.last == nil || r.number < 0 || r.by != "" || event.Header.PacketType != qlog.PacketType1RTT {
				continue
			}
			for _, part := range ack.AckRanges {
				if part.Smallest <= r.number && r.number <= part.Largest {
					r.by = r.last[event.Raw.Length]
				}
			}
		}
	}
}

func (c *measuredConn) acked() string {
	c.access.Lock()
	defer c.access.Unlock()
	return c.by
}

// O5: where the ACK of the large datagram comes from. The
// socket of the line is late by more than the 25 ms QUIC keeps an ACK for; when it
// is later than the datagram may wait, the segments over IPv6 stay small.
func TestHandshakeDetourLargeAcknowledged(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		late   time.Duration
		direct bool
		talks  bool // the server goes on sending after the large one
	}{
		"at once":               {0, true, false},
		"after the ACK is due":  {60 * time.Millisecond, true, false},
		"a quarter of a second": {250 * time.Millisecond, true, false},
		"packets behind it":     {250 * time.Millisecond, true, true},
		"too late":              {largeHoldLx + 200*time.Millisecond, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stand := newDetourStand(t, detourOptions{probe: true, prepare: func(stand *detourStand) {
				stand.direct.onDial = func(*movableConnLx) { time.Sleep(test.late) }
				stand.server.talks = test.talks
			}})
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			require.NoError(t, stand.endpoint.client.WaitSessionLx(ctx, false), "%s", stand.journal.all())
			port, _ := stand.direct.last()
			var by string
			require.Eventually(t, func() bool { by = stand.server.measured.acked(); return by != "" }, 5*time.Second, time.Millisecond)
			_, isExit := stand.server.exits[by]
			require.Equal(t, !test.direct, isExit, "acknowledged by %s", by)
			want, late := uint16(1220), 0
			if test.direct {
				require.Equal(t, port, by)
			} else {
				want, late = narrowMSSLx, 1
			}
			require.Equal(t, want, stand.forward(t, header.TCPFlagSyn, 1220))
			require.Equal(t, late, stand.journal.count("was acknowledged before the move"))
			require.Equal(t, 1, stand.server.connCount())
			stand.requireEcho(t)
		})
	}
}

// The move fails after the large datagram has come: the next opening works.
func TestHandshakeDetourLargeMoveFails(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{probe: true, prepare: blockedLine})
	stand.waitMoving(t)
	require.Equal(t, detourMoveError, stand.requireFailed(t))
	stand.direct.blocked.Store(false)
	stand.requireUp(t)
	port, _ := stand.direct.last()
	require.Eventually(t, func() bool { return stand.server.measured.acked() == port }, 5*time.Second, time.Millisecond)
}

type largeCarrier struct {
	*movableConnLx
	t *testing.T
}

func newLargeCarrier(t *testing.T, narrow bool) largeCarrier {
	conn := newMovableConnLx(netip.MustParseAddrPort("192.0.2.1:443"), netip.MustParseAddrPort("172.16.0.2:20000"), 1331)
	conn.narrow = narrow
	conn.noteReply()
	return largeCarrier{conn, t}
}

func (c largeCarrier) carried(sizes ...int) {
	c.t.Helper()
	for _, size := range sizes {
		packet := make([]byte, udp4HeaderSizeLx+size)
		encodeUDP4Lx(packet, c.server, c.local)
		require.NoError(c.t, c.WriteInboundBuffers([]*buf.Buffer{buf.As(packet)}))
	}
}

// requireRead reads these sizes and nothing after them.
func (c largeCarrier) requireRead(sizes ...int) {
	c.t.Helper()
	for _, size := range sizes {
		n, err := c.Read(make([]byte, 2048))
		require.NoError(c.t, err)
		require.Equal(c.t, size, n)
	}
	require.NoError(c.t, c.SetReadDeadline(time.Now().Add(-time.Second)))
	_, err := c.Read(make([]byte, 2048))
	require.ErrorIs(c.t, err, os.ErrDeadlineExceeded)
	require.NoError(c.t, c.SetReadDeadline(time.Time{}))
}

// O6, O13: when QUIC reads the large datagrams of the carrier.
func TestMovableConnLargeCarried(t *testing.T) {
	t.Parallel()
	bind := func(conn largeCarrier) *chanConn {
		line := &chanConn{sizes: make(chan int, 1)}
		conn.bind(line)
		return line
	}
	run := func(name string, test func(t *testing.T)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, test)
		})
	}
	run("held until the move", func(t *testing.T) {
		conn := newLargeCarrier(t, false)
		conn.wide = true
		conn.carried(1332, 100, 1333, 101, 1452, 102)
		require.True(t, isClosedLx(conn.large))
		conn.requireRead(1332, 100) // what comes after the large one waits too
		time.Sleep(largeHoldLx - time.Millisecond)
		conn.requireRead()
		line := bind(conn)
		conn.requireRead(1333, 101, 1452, 102)
		conn.carried(1332, 1333, 1452, 100)
		conn.requireRead(1332, 100)
		time.Sleep(time.Second)
		conn.requireRead()
		require.True(t, conn.wide)
		line.sizes <- 1452
		synctest.Wait()
		require.True(t, isClosedLx(conn.directProven))
		conn.requireRead(1452)
		close(line.sizes) // ends the pump
		conn.Close()
	})
	run("the move is late", func(t *testing.T) {
		conn := newLargeCarrier(t, false)
		conn.wide = true
		conn.carried(1333, 100)
		time.Sleep(largeHoldLx + time.Millisecond)
		conn.requireRead(1333, 100)
		conn.carried(1334, 101) // as they come now
		conn.requireRead(1334, 101)
		line := bind(conn)
		require.False(t, conn.wide)
		conn.carried(1335)
		conn.requireRead()
		close(line.sizes)
		conn.Close()
	})
	run("before the reply", func(t *testing.T) {
		conn := newLargeCarrier(t, false)
		conn.replied = false
		conn.carried(1333, 100)
		conn.requireRead(1333, 100) // the reply may be behind it
		conn.noteReply()
		require.True(t, conn.waitLarge(t.Context(), 0))
		conn.wide = true
		conn.carried(1334, 101)
		conn.requireRead(1334, 101)
		line := bind(conn)
		require.False(t, conn.wide, "its ACK has left through the carrier")
		conn.carried(1335)
		conn.requireRead()
		close(line.sizes)
		conn.Close()
	})
	run("none has come", func(t *testing.T) {
		conn := newLargeCarrier(t, false)
		conn.carried(100)
		line := bind(conn)
		conn.carried(1333)
		conn.requireRead(100)
		close(line.sizes)
		conn.Close()
	})
	run("a narrow line", func(t *testing.T) {
		conn := newLargeCarrier(t, true)
		conn.carried(1332, 1333, 100)
		time.Sleep(time.Second)
		conn.requireRead(1332, 100)
		line := bind(conn)
		conn.requireRead()
		close(line.sizes)
		conn.Close()
	})
	run("more than may wait", func(t *testing.T) {
		conn := newLargeCarrier(t, false)
		for range movableQueueLx + 5 {
			conn.carried(1400)
		}
		require.Len(t, conn.held, movableQueueLx)
		conn.Close()
	})
	run("closed while it waits", func(t *testing.T) {
		conn := newLargeCarrier(t, false)
		conn.carried(1333)
		conn.Close()
		require.Nil(t, conn.held)
		conn.carried(1333)
		require.Nil(t, conn.held)
		// The bubble ends only when the timer and every goroutine do.
	})
}
