package masque

import (
	std_bufio "bufio"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/device"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 110 — the idle sleep of the masque-client endpoint, ALGORITHM §8.
// The tests run on the fake clock of testing/synctest, so the windows are the
// real ones (5 minutes, 15 seconds).

const idleTestWindow = 5 * time.Minute

// idleServer is the dialer of the endpoint and the server behind it: every
// dial gives an HTTP/1.1 Upgrade tunnel whose packets are recorded.
type idleServer struct {
	access   sync.Mutex
	delay    time.Duration // before a dial completes
	fail     bool
	dials    int
	tunnels  []net.Conn
	open     int
	received []idleReceived
}

type idleReceived struct {
	id       uint16
	hopLimit byte
}

func (s *idleServer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	s.access.Lock()
	s.dials++
	delay, fail := s.delay, s.fail
	s.access.Unlock()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if fail {
		return nil, E.New("server unreachable")
	}
	clientConn, serverConn := net.Pipe()
	go s.serve(serverConn)
	return clientConn, nil
}

func (s *idleServer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

func (s *idleServer) serve(conn net.Conn) {
	defer conn.Close()
	reader := std_bufio.NewReader(conn)
	request, err := http.ReadRequest(reader)
	if err != nil {
		return
	}
	_, err = conn.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: " + request.Header.Get("Upgrade") + "\r\n\r\n"))
	if err != nil {
		return
	}
	s.access.Lock()
	s.tunnels = append(s.tunnels, conn)
	s.open++
	s.access.Unlock()
	defer func() {
		s.access.Lock()
		s.open--
		s.access.Unlock()
	}()
	for {
		_, _, err = transportHTTP.ReadVarint(reader)
		if err != nil {
			return
		}
		length, _, lengthErr := transportHTTP.ReadVarint(reader)
		if lengthErr != nil {
			return
		}
		capsule := make([]byte, length)
		_, err = io.ReadFull(reader, capsule)
		if err != nil {
			return
		}
		packet := capsule[1:] // context ID 0
		s.access.Lock()
		s.received = append(s.received, idleReceived{id: binary.BigEndian.Uint16(packet[4:]), hopLimit: packet[8]})
		s.access.Unlock()
	}
}

func (s *idleServer) set(delay time.Duration, fail bool) {
	s.access.Lock()
	defer s.access.Unlock()
	s.delay, s.fail = delay, fail
}

func (s *idleServer) dialCount() int {
	s.access.Lock()
	defer s.access.Unlock()
	return s.dials
}

func (s *idleServer) openCount() int {
	s.access.Lock()
	defer s.access.Unlock()
	return s.open
}

func (s *idleServer) packets() []idleReceived {
	s.access.Lock()
	defer s.access.Unlock()
	return slices.Clone(s.received)
}

func (s *idleServer) ids() []uint16 {
	ids := []uint16{}
	for _, packet := range s.packets() {
		ids = append(ids, packet.id)
	}
	return ids
}

// send delivers one packet of the server through the current tunnel.
func (s *idleServer) send(t *testing.T, packet []byte) {
	t.Helper()
	s.access.Lock()
	tunnel := s.tunnels[len(s.tunnels)-1]
	s.access.Unlock()
	_, err := tunnel.Write(append([]byte{0x00, byte(len(packet) + 1), 0x00}, packet...))
	require.NoError(t, err)
}

type idleDevice struct {
	device.Device
	access  sync.Mutex
	inbound int
	closed  bool
}

func (d *idleDevice) UpdateConfiguration(configuration device.Configuration) error { return nil }
func (d *idleDevice) Start() error                                                 { return nil }
func (d *idleDevice) FrontHeadroom() int                                           { return 0 }

func (d *idleDevice) WriteInboundBuffers(packetBuffers []*buf.Buffer) error { return nil }

func (d *idleDevice) WaitWriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	d.access.Lock()
	defer d.access.Unlock()
	d.inbound += len(packetBuffers)
	return nil
}

func (d *idleDevice) Close() error {
	d.access.Lock()
	defer d.access.Unlock()
	d.closed = true
	return nil
}

type idleStand struct {
	*ClientEndpoint
	server *idleServer
	device *idleDevice
	looks  atomic.Int64 // at the wall clock, lx: SPEC 221
}

// runIdle runs the test against a started endpoint with the given
// lx.masque.idle_timeout; the tunnel is up when the test begins.
func runIdle(t *testing.T, window time.Duration, onDemand bool, test func(t *testing.T, s *idleStand)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		server := &idleServer{}
		httpClient, err := transportHTTP.NewClient(transportHTTP.ClientOptions{
			Dialer:  server,
			Server:  M.ParseSocksaddr("127.0.0.1:443"),
			Version: 1,
		})
		require.NoError(t, err)
		ctx := service.ContextWithPtr(context.Background(), &option.LXResolved{MASQUE: option.LXMASQUEResolved{IdleTimeout: window}})
		s := &idleStand{server: server, device: &idleDevice{}}
		s.ClientEndpoint = &ClientEndpoint{
			endpointBase: endpointBase{logger: log.NewNOPFactory().NewLogger("masque")},
			ctx:          ctx,
			device:       s.device,
			mtu:          masque.DefaultMTU,
			onDemand:     onDemand,
		}
		s.state.Store(&clientState{})
		s.client, err = masque.NewClient(masque.ClientOptions{
			Context:    ctx,
			Logger:     logger.NOP(),
			HTTPClient: httpClient,
			Path:       "/",
			Address:    []netip.Prefix{netip.MustParsePrefix("172.16.0.2/32")},
			Handler:    s.ClientEndpoint,
			LX:         masque.ClientLXOptions{WallNow: func() time.Time { s.looks.Add(1); return time.Now() }},
		})
		require.NoError(t, err)
		s.idleLx = newIdleLx(ctx, s.logger, s.client)
		scope := adapter.NewScope(ctx, s.logger)
		scope.Add(s.client.Close)
		require.NoError(t, s.Start(adapter.StartStatePostStart, scope))
		if onDemand { // starts suspended, the reference manager wakes it
			s.SetKeepIdleConnections(true)
		}
		synctest.Wait()
		require.True(t, s.client.Ready())
		test(t, s)
		require.False(t, s.device.closed, "the sleep closed the device")
		require.NoError(t, scope.Close())
		synctest.Wait()
		require.Zero(t, server.openCount())
	})
}

// idlePacket is an IPv4/UDP packet with the given identification.
func idlePacket(id uint16, source string, destination string) []byte {
	packet := make([]byte, 28)
	packet[0] = 0x45
	binary.BigEndian.PutUint16(packet[2:], uint16(len(packet)))
	binary.BigEndian.PutUint16(packet[4:], id)
	packet[8] = 64
	packet[9] = 17
	copy(packet[12:], netip.MustParseAddr(source).AsSlice())
	copy(packet[16:], netip.MustParseAddr(destination).AsSlice())
	return packet
}

// emit sends a packet of the device.
func (s *idleStand) emit(t *testing.T, id uint16) {
	t.Helper()
	packetBuffer := buf.NewSize(masque.PacketHeadroom + 28)
	packetBuffer.Resize(masque.PacketHeadroom, 0)
	_, err := packetBuffer.Write(idlePacket(id, "172.16.0.2", "1.1.1.1"))
	require.NoError(t, err)
	require.NoError(t, s.writePacketBuffers([]*buf.Buffer{packetBuffer}))
}

// forward sends a packet of the tun inbound; its memory is reused at once, as
// tun does.
func (s *idleStand) forward(t *testing.T, id uint16) {
	t.Helper()
	packet := idlePacket(id, "172.16.0.2", "1.1.1.1")
	require.NoError(t, s.WritePackets([][]byte{packet}))
	clear(packet)
}

func (s *idleStand) requireAsleep(t *testing.T) {
	t.Helper()
	synctest.Wait()
	s.idleLx.access.Lock()
	defer s.idleLx.access.Unlock()
	require.True(t, s.idleLx.asleep)
	require.False(t, s.client.Ready())
	require.Zero(t, s.server.openCount())
}

func (s *idleStand) requireAwake(t *testing.T) {
	t.Helper()
	synctest.Wait()
	s.idleLx.access.Lock()
	defer s.idleLx.access.Unlock()
	require.False(t, s.idleLx.asleep)
	require.False(t, s.idleLx.waking)
	require.True(t, s.client.Ready())
}

// queue is the wake queue and the buffers in it. The lock orders the reading
// before the flush goroutine, which clears them under the same lock.
func (s *idleStand) queue() (queue *idleQueueLx, packetBuffers []*buf.Buffer, capacity int) {
	s.idleLx.access.Lock()
	defer s.idleLx.access.Unlock()
	queue = s.idleLx.queue
	if queue == nil {
		return nil, nil, 0
	}
	for _, packet := range queue.packets {
		if packet.buffer.RawCap() > 0 {
			packetBuffers = append(packetBuffers, packet.buffer)
		}
	}
	return queue, packetBuffers, cap(queue.packets)
}

func (s *idleStand) requireNoQueue(t *testing.T) {
	t.Helper()
	queue, _, _ := s.queue()
	require.Nil(t, queue)
}

// sleepNow lets the window pass.
func (s *idleStand) sleepNow(t *testing.T) {
	t.Helper()
	time.Sleep(idleTestWindow)
	s.requireAsleep(t)
}

// R3, I2: the tunnel sleeps T after the start, not earlier, and stays asleep.
func TestIdleSleep(t *testing.T) {
	t.Parallel()
	runIdle(t, idleTestWindow, false, func(t *testing.T, s *idleStand) {
		time.Sleep(idleTestWindow - time.Millisecond)
		s.requireAwake(t)
		time.Sleep(time.Millisecond)
		s.requireAsleep(t)
		time.Sleep(time.Hour)
		s.requireAsleep(t)
		require.Equal(t, 1, s.server.dialCount())
	})
}

// R2, I2: each kind of traffic alone keeps the tunnel awake, and the sleep
// comes T after the last of it.
func TestIdleTrafficKeepsAwake(t *testing.T) {
	t.Parallel()
	for _, traffic := range []struct {
		name string
		use  func(t *testing.T, s *idleStand)
	}{
		{"device packet", func(t *testing.T, s *idleStand) { s.emit(t, 1) }},
		{"forwarded packet", func(t *testing.T, s *idleStand) { s.forward(t, 1) }},
		{"inbound packet", func(t *testing.T, s *idleStand) {
			s.server.send(t, idlePacket(1, "1.1.1.1", "172.16.0.2"))
		}},
		{"dial", func(t *testing.T, s *idleStand) { require.NoError(t, s.waitReadyTracedLx(t.Context())) }},
	} {
		t.Run(traffic.name, func(t *testing.T) {
			t.Parallel()
			runIdle(t, idleTestWindow, false, func(t *testing.T, s *idleStand) {
				for range 10 {
					time.Sleep(idleTestWindow - time.Second)
					traffic.use(t, s)
				}
				time.Sleep(idleTestWindow - time.Millisecond)
				s.requireAwake(t)
				time.Sleep(time.Millisecond)
				s.requireAsleep(t)
				require.Equal(t, 1, s.server.dialCount())
			})
		})
	}
}

// R2: an ICMP error the endpoint builds itself is not activity. The packet the
// server sends to a foreign address is answered by the tunnel client and never
// reaches the device.
func TestIdleOwnICMPIsNotActivity(t *testing.T) {
	t.Parallel()
	runIdle(t, idleTestWindow, false, func(t *testing.T, s *idleStand) {
		time.Sleep(idleTestWindow - time.Second)
		s.server.send(t, idlePacket(1, "1.1.1.1", "172.16.0.77"))
		require.NoError(t, s.WriteInboundBuffers([]*buf.Buffer{buf.As(idlePacket(2, "1.1.1.1", "172.16.0.2"))}))
		synctest.Wait()
		require.Zero(t, s.device.inbound)
		time.Sleep(time.Second)
		s.requireAsleep(t)
	})
}

// R4, R5: a dial wakes the tunnel and waits for it.
func TestIdleWakeByDial(t *testing.T) {
	t.Parallel()
	runIdle(t, idleTestWindow, false, func(t *testing.T, s *idleStand) {
		s.sleepNow(t)
		s.server.set(400*time.Millisecond, false)
		start := time.Now()
		require.NoError(t, s.waitReadyTracedLx(t.Context()))
		require.Equal(t, 400*time.Millisecond, time.Since(start))
		s.requireAwake(t)
		time.Sleep(idleTestWindow)
		s.requireAsleep(t)
	})
}

// R5, I5: a failed wake returns the connect error; the next dial tries again,
// and the sleep comes T after the last use.
func TestIdleWakeByDialFails(t *testing.T) {
	t.Parallel()
	runIdle(t, idleTestWindow, false, func(t *testing.T, s *idleStand) {
		s.sleepNow(t)
		s.server.set(time.Second, true)
		require.ErrorContains(t, s.waitReadyTracedLx(t.Context()), "server unreachable")
		require.True(t, s.idleLx.isPending(), "waking stays")
		time.Sleep(idleTestWindow)
		s.requireAsleep(t)

		s.server.set(time.Hour, false)
		start := time.Now()
		require.Error(t, s.waitReadyTracedLx(t.Context()))
		require.Equal(t, idleWakeTimeoutLx, time.Since(start))
	})
}

// I5: a window shorter than the wake does not put the tunnel back to sleep
// under a dial that waits for it.
func TestIdleDialPostponesSleep(t *testing.T) {
	t.Parallel()
	runIdle(t, 2*time.Second, false, func(t *testing.T, s *idleStand) {
		time.Sleep(2 * time.Second)
		s.requireAsleep(t)
		s.server.set(7*time.Second, false)
		require.NoError(t, s.waitReadyTracedLx(t.Context()))
		require.Equal(t, 2, s.server.dialCount())
		time.Sleep(4 * time.Second)
		s.requireAsleep(t)
	})
}

// R4, R6: the packet that wakes the tunnel is delivered after the wake, on
// both paths, in the order of arrival; only the forwarded ones lose a hop.
func TestIdleWakeByPacket(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		send []func(s *idleStand, t *testing.T, id uint16)
	}{
		{"device", []func(*idleStand, *testing.T, uint16){(*idleStand).emit}},
		{"forwarded", []func(*idleStand, *testing.T, uint16){(*idleStand).forward}},
		{"mixed", []func(*idleStand, *testing.T, uint16){(*idleStand).emit, (*idleStand).forward, (*idleStand).forward}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			runIdle(t, idleTestWindow, false, func(t *testing.T, s *idleStand) {
				s.sleepNow(t)
				s.server.set(time.Second, false)
				var expected []idleReceived
				for index := range 10 {
					path := index % len(test.send)
					test.send[path](s, t, uint16(index))
					hopLimit := byte(64)
					if test.name == "forwarded" || path > 0 {
						hopLimit--
					}
					expected = append(expected, idleReceived{uint16(index), hopLimit})
				}
				synctest.Wait()
				require.Empty(t, s.server.packets())
				time.Sleep(time.Second)
				s.requireAwake(t)
				require.Equal(t, expected, s.server.packets())
				s.forward(t, 100)
				synctest.Wait()
				require.Len(t, s.server.packets(), 11)
			})
		})
	}
}

// R6: the queue holds 512 packets, the 513th is dropped without an error.
func TestIdleQueueLimit(t *testing.T) {
	t.Parallel()
	runIdle(t, idleTestWindow, false, func(t *testing.T, s *idleStand) {
		s.sleepNow(t)
		s.server.set(time.Second, false)
		var packets [][]byte
		var expected []uint16
		for id := range uint16(idleWakeQueueLx + 1) {
			packets = append(packets, idlePacket(id, "172.16.0.2", "1.1.1.1"))
			expected = append(expected, id)
		}
		require.NoError(t, s.WritePackets(packets[:500]))
		require.NoError(t, s.WritePackets(packets[500:]))
		s.emit(t, 10000)
		time.Sleep(time.Second)
		s.requireAwake(t)
		require.Equal(t, expected[:idleWakeQueueLx], s.server.ids())
	})
}

// R6: the queue outlives failed attempts, is dropped whole after 15 s, and the
// next packet starts a new one.
func TestIdleQueueTimeout(t *testing.T) {
	t.Parallel()
	runIdle(t, idleTestWindow, false, func(t *testing.T, s *idleStand) {
		s.sleepNow(t)
		s.server.set(0, true)
		s.emit(t, 1)
		time.Sleep(2 * time.Second)
		s.server.set(0, false)
		time.Sleep(10 * time.Second)
		s.requireAwake(t)
		require.Equal(t, []uint16{1}, s.server.ids(), "a failed attempt lost the queue")

		s.sleepNow(t)
		s.server.set(time.Hour, false)
		s.emit(t, 2)
		s.forward(t, 3)
		time.Sleep(idleWakeTimeoutLx - time.Millisecond)
		synctest.Wait()
		queue, _, _ := s.queue()
		require.NotNil(t, queue)
		time.Sleep(time.Millisecond)
		synctest.Wait()
		s.requireNoQueue(t)
		require.True(t, s.idleLx.isPending(), "waking stays")
		s.server.set(0, false)
		s.forward(t, 4)
		time.Sleep(idleWakeTimeoutLx - time.Millisecond)
		s.requireAwake(t)
		require.Equal(t, []uint16{1, 4}, s.server.ids())
	})
}

// R3, R6: the sleep drops the queue.
func TestIdleSleepDropsQueue(t *testing.T) {
	t.Parallel()
	runIdle(t, 2*time.Second, false, func(t *testing.T, s *idleStand) {
		time.Sleep(2 * time.Second)
		s.requireAsleep(t)
		s.server.set(3*time.Second, false)
		s.emit(t, 1)
		time.Sleep(2 * time.Second)
		s.requireAsleep(t)
		s.requireNoQueue(t)
		time.Sleep(time.Minute)
		s.requireAsleep(t)
		require.Empty(t, s.server.ids())
	})
}

// R6: the queue takes memory only for the packets in it, and the send and each
// drop give the buffers back and leave no slice behind.
func TestIdleQueueMemory(t *testing.T) {
	t.Parallel()
	for _, end := range []struct {
		name string
		end  func(t *testing.T, s *idleStand)
	}{
		{"sent", func(t *testing.T, s *idleStand) {
			time.Sleep(time.Second)
			s.requireAwake(t)
			require.Len(t, s.server.ids(), 3)
		}},
		{"timeout", func(t *testing.T, s *idleStand) {
			time.Sleep(idleWakeTimeoutLx)
		}},
		{"sleep", func(t *testing.T, s *idleStand) {
			s.idleLx.activity.Store(-int64(idleTestWindow))
			s.idleLx.expire()
		}},
		{"close", func(t *testing.T, s *idleStand) { require.NoError(t, s.idleLx.close()) }},
	} {
		t.Run(end.name, func(t *testing.T) {
			t.Parallel()
			runIdle(t, idleTestWindow, false, func(t *testing.T, s *idleStand) {
				s.requireNoQueue(t)
				s.sleepNow(t)
				s.requireNoQueue(t)
				s.server.set(time.Second, end.name == "timeout")
				s.emit(t, 1)
				s.forward(t, 2)
				s.forward(t, 3)
				queue, packetBuffers, capacity := s.queue()
				require.Len(t, packetBuffers, 3)
				require.Less(t, capacity, 16, "memory reserved in advance")
				end.end(t, s)
				synctest.Wait()
				s.requireNoQueue(t)
				require.Nil(t, queue.packets)
				for _, packetBuffer := range packetBuffers {
					require.Zero(t, packetBuffer.RawCap(), "a buffer is kept")
				}
			})
		})
	}
}

// A use right after the sleep, while the old session is still being torn down,
// neither goes into that session nor fails with its suspension.
func TestIdleWakeDuringTeardown(t *testing.T) {
	t.Parallel()
	for range 50 {
		runIdle(t, idleTestWindow, false, func(t *testing.T, s *idleStand) {
			s.idleLx.activity.Store(-int64(idleTestWindow))
			s.idleLx.expire()
			s.emit(t, 1)
			start := time.Now()
			require.NoError(t, s.waitReadyTracedLx(t.Context()))
			s.requireAwake(t)
			require.Zero(t, time.Since(start), "the wake waited for a backoff")
			require.Equal(t, []uint16{1}, s.server.ids())
		})
	}
}

// R3, A2: the sleep stops the reconnect loop of a dead server.
func TestIdleStopsReconnects(t *testing.T) {
	t.Parallel()
	runIdle(t, idleTestWindow, false, func(t *testing.T, s *idleStand) {
		s.server.set(0, true)
		s.server.access.Lock()
		s.server.tunnels[0].Close()
		s.server.access.Unlock()
		time.Sleep(idleTestWindow)
		s.requireAsleep(t)
		dials := s.server.dialCount()
		require.Greater(t, dials, 3)
		time.Sleep(time.Hour)
		synctest.Wait()
		require.Equal(t, dials, s.server.dialCount())
	})
}

// R7, I1: the tunnel is paused exactly while asleep or held, in both orders; a
// resume order neither wakes a sleeping tunnel nor counts as activity.
func TestIdleOrders(t *testing.T) {
	t.Parallel()
	t.Run("asleep then held", func(t *testing.T) {
		t.Parallel()
		runIdle(t, idleTestWindow, true, func(t *testing.T, s *idleStand) {
			s.sleepNow(t)
			s.SetKeepIdleConnections(false)
			s.requireAsleep(t)
			s.SetKeepIdleConnections(true)
			time.Sleep(time.Hour)
			s.requireAsleep(t)
			require.NoError(t, s.waitReadyTracedLx(t.Context()))
			s.requireAwake(t)
		})
	})
	t.Run("held then asleep", func(t *testing.T) {
		t.Parallel()
		runIdle(t, idleTestWindow, true, func(t *testing.T, s *idleStand) {
			s.SetKeepIdleConnections(false)
			synctest.Wait()
			require.False(t, s.client.Ready())
			time.Sleep(3 * idleTestWindow)
			s.idleLx.access.Lock()
			require.False(t, s.idleLx.asleep, "the sleep is the order's, not ours")
			s.idleLx.access.Unlock()
			s.SetKeepIdleConnections(true)
			s.requireAwake(t)
			s.sleepNow(t)
		})
	})
	t.Run("held and resumed before the sleep", func(t *testing.T) {
		t.Parallel()
		runIdle(t, idleTestWindow, true, func(t *testing.T, s *idleStand) {
			time.Sleep(time.Minute)
			s.SetKeepIdleConnections(false)
			time.Sleep(time.Minute)
			s.SetKeepIdleConnections(true)
			s.requireAwake(t)
			time.Sleep(3*time.Minute - time.Millisecond)
			s.requireAwake(t)
			time.Sleep(time.Millisecond)
			s.requireAsleep(t)
		})
	})
	t.Run("use while held", func(t *testing.T) {
		t.Parallel()
		runIdle(t, idleTestWindow, true, func(t *testing.T, s *idleStand) {
			s.sleepNow(t)
			s.SetKeepIdleConnections(false)
			s.emit(t, 1)
			start := time.Now()
			require.Error(t, s.waitReadyTracedLx(t.Context()))
			require.Zero(t, time.Since(start), "the refusal does not wait")
			s.requireNoQueue(t)
			s.requireAsleep(t)
			s.SetKeepIdleConnections(true)
			s.requireAsleep(t)
			s.emit(t, 2)
			time.Sleep(time.Second)
			s.requireAwake(t)
			require.Equal(t, []uint16{2}, s.server.ids())
		})
	})
	t.Run("held during the wake", func(t *testing.T) {
		t.Parallel()
		runIdle(t, idleTestWindow, true, func(t *testing.T, s *idleStand) {
			s.sleepNow(t)
			s.server.set(time.Second, false)
			s.emit(t, 1)
			s.SetKeepIdleConnections(false)
			s.requireNoQueue(t)
			synctest.Wait()
			require.False(t, s.client.Ready())
			s.SetKeepIdleConnections(true)
			time.Sleep(2 * time.Second)
			s.requireAwake(t)
			require.Empty(t, s.server.ids())
		})
	})
}

// R8: lx.fast_fail reads the addresses of a sleeping endpoint without waking
// it and without counting as activity.
func TestIdleFastFailReadsAsleep(t *testing.T) {
	t.Parallel()
	runIdle(t, idleTestWindow, false, func(t *testing.T, s *idleStand) {
		time.Sleep(idleTestWindow - time.Second)
		requireFastFailFactsLx(t, s.ClientEndpoint, true, "172.16.0.2", "")
		time.Sleep(time.Second)
		s.requireAsleep(t)
		requireFastFailFactsLx(t, s.ClientEndpoint, true, "172.16.0.2", "")
		s.requireAsleep(t)
		require.Equal(t, 1, s.server.dialCount())
	})
}

// R9: after the close nothing sleeps, waits or wakes.
func TestIdleClose(t *testing.T) {
	t.Parallel()
	runIdle(t, idleTestWindow, false, func(t *testing.T, s *idleStand) {
		s.sleepNow(t)
		s.server.set(time.Second, false)
		s.emit(t, 1)
		require.NoError(t, s.idleLx.close())
		s.requireNoQueue(t)
		require.False(t, s.idleLx.isPending())
		time.Sleep(time.Hour)
		synctest.Wait()
		require.False(t, s.idleLx.isPending())
		require.Empty(t, s.server.ids())
	})
}

// R1: without lx.masque.idle_timeout there is no timer and no state, and
// every path behaves as upstream's: no sleep, a dial and a forwarded packet
// fail while the tunnel is down, a packet of the device is dropped, the orders
// of the reference manager go straight to the tunnel.
func TestIdleOff(t *testing.T) {
	t.Parallel()
	require.Nil(t, newIdleLx(context.Background(), nil, nil))
	runIdle(t, 0, false, func(t *testing.T, s *idleStand) {
		require.Nil(t, s.idleLx)
		time.Sleep(24 * time.Hour)
		synctest.Wait()
		require.True(t, s.client.Ready())
		require.Equal(t, 1, s.server.dialCount())
		s.forward(t, 1)
		s.emit(t, 2)
		synctest.Wait()
		require.Equal(t, []uint16{1, 2}, s.server.ids())

		s.SetKeepIdleConnections(false)
		synctest.Wait()
		require.False(t, s.client.Ready())
		require.EqualError(t, s.waitReadyTracedLx(t.Context()), "endpoint is not ready yet")
		require.EqualError(t, s.WritePackets([][]byte{idlePacket(3, "172.16.0.2", "1.1.1.1")}), "endpoint is not ready yet")
		s.emit(t, 4)
		s.SetKeepIdleConnections(true)
		synctest.Wait()
		require.True(t, s.client.Ready())
		require.Equal(t, []uint16{1, 2}, s.server.ids())
	})
}

// The packet path, the timer and the dials race on the real state: no dial
// fails because of the sleep (I5), and no packet is taken twice or kept.
func TestIdleConcurrentUse(t *testing.T) {
	t.Parallel()
	runIdle(t, 10*time.Millisecond, false, func(t *testing.T, s *idleStand) {
		s.server.set(time.Millisecond, false)
		var group sync.WaitGroup
		for worker := range 4 {
			group.Go(func() {
				for round := range 200 {
					time.Sleep(time.Duration((worker*7+round*3)%23) * time.Millisecond)
					switch worker {
					case 0:
						_ = s.waitReadyTracedLx(context.Background())
					case 1:
						s.emit(t, uint16(round))
					case 2:
						_ = s.WritePackets([][]byte{idlePacket(uint16(1000+round), "172.16.0.2", "1.1.1.1")})
					default:
						if err := s.idleLx.dialErrorForTest(); err != nil {
							t.Error(err)
						}
					}
				}
			})
		}
		group.Wait()
		time.Sleep(time.Second)
		s.requireAsleep(t)
		seen := make(map[uint16]bool)
		for _, id := range s.server.ids() {
			require.False(t, seen[id], "packet sent twice")
			seen[id] = true
		}
	})
}

// dialErrorForTest is the error of a dial the sleep has handled.
func (i *idleLx) dialErrorForTest() error {
	_, err := i.dial(context.Background())
	return err
}
