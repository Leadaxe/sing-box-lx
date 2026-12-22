package masque

import (
	"context"
	"encoding/binary"
	"io"
	"net/netip"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/stretchr/testify/require"
)

// libraryDatagramQueue is streamDatagramQueueLen of quic-go/http3.
const libraryDatagramQueue = 32

// queueTestStream is an HTTP/3 request stream with the datagram queue of
// quic-go: 32 places, a datagram beyond them is dropped.
type queueTestStream struct {
	datagrams   chan []byte
	dropped     int
	failed      chan struct{} // closed: the receive side has failed
	receiveErr  error
	closed      chan struct{}
	closeOnce   sync.Once
	exitDelay   time.Duration // ReceiveDatagram returns this late after a cancel
	receiveOver chan struct{} // closed when ReceiveDatagram has returned an error
}

func newQueueTestStream() *queueTestStream {
	return &queueTestStream{
		datagrams:   make(chan []byte, libraryDatagramQueue),
		failed:      make(chan struct{}),
		closed:      make(chan struct{}),
		receiveOver: make(chan struct{}),
	}
}

func (s *queueTestStream) Read([]byte) (int, error) {
	<-s.closed
	return 0, io.EOF
}

func (s *queueTestStream) Write(p []byte) (int, error) { return len(p), nil }

func (s *queueTestStream) Close() error {
	s.closeOnce.Do(func() { close(s.closed) })
	return nil
}

func (s *queueTestStream) SendDatagram([]byte) error { return nil }

func (s *queueTestStream) ReceiveDatagram(ctx context.Context) ([]byte, error) {
	select {
	case datagram := <-s.datagrams:
		return datagram, nil
	default:
	}
	var err error
	select {
	case datagram := <-s.datagrams:
		return datagram, nil
	case <-s.failed:
		err = s.receiveErr
	case <-ctx.Done():
		time.Sleep(s.exitDelay)
		err = context.Cause(ctx)
	}
	close(s.receiveOver)
	return nil, err
}

// arrive puts datagrams number from..to-1 into the library queue the way the
// network brings them: whoever reads it gets to run between two groups.
func (s *queueTestStream) arrive(from int, to int) {
	for i := from; i < to; i++ {
		if (i-from)%libraryDatagramQueue == 0 {
			synctest.Wait()
		}
		select {
		case s.datagrams <- numberedDatagram(i):
		default:
			s.dropped++
		}
	}
	synctest.Wait()
}

func numberedDatagram(number int) []byte {
	packet := testIPv4Packet(netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("172.16.0.2"))
	binary.BigEndian.PutUint16(packet[20:], uint16(number))
	return append([]byte{0}, packet...)
}

// queueTestHandler is the device: it records the packets and takes its time.
type queueTestHandler struct {
	*testClientHandler
	access    sync.Mutex
	delivered []int
	delay     time.Duration
	gate      chan struct{} // not nil: every packet waits for it to close
}

func (h *queueTestHandler) WaitWriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	for _, buffer := range packetBuffers {
		number := int(binary.BigEndian.Uint16(buffer.Bytes()[20:]))
		buffer.Release()
		h.access.Lock()
		h.delivered = append(h.delivered, number)
		h.access.Unlock()
		if h.gate != nil {
			<-h.gate
		}
		time.Sleep(h.delay)
	}
	return nil
}

func (h *queueTestHandler) numbers() []int {
	h.access.Lock()
	defer h.access.Unlock()
	return append([]int{}, h.delivered...)
}

func numbersUpTo(count int) []int {
	numbers := make([]int, count)
	for i := range numbers {
		numbers[i] = i
	}
	return numbers
}

// startQueueTest runs a client session; its error comes over the channel.
func startQueueTest(t *testing.T, queueSize int, handler *queueTestHandler, stream *queueTestStream) (*clientSession, <-chan error) {
	t.Helper()
	handler.testClientHandler = newTestClientHandler()
	client := newTestClient(ClientLXOptions{ReceiveQueue: queueSize}, handler)
	current := newTestClientSession(client, stream)
	require.NoError(t, current.setAddresses([]netip.Prefix{netip.MustParsePrefix("172.16.0.2/32")}))
	done := make(chan error, 1)
	go func() { done <- current.run() }()
	return current, done
}

func requireRunning(t *testing.T, done <-chan error) {
	t.Helper()
	synctest.Wait()
	select {
	case err := <-done:
		t.Fatal("session ended: ", err)
	default:
	}
}

// TestDatagramQueueBurst: a burst that comes faster than the device takes it
// arrives whole and in order.
func TestDatagramQueueBurst(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		stream := newQueueTestStream()
		handler := &queueTestHandler{delay: time.Millisecond}
		current, done := startQueueTest(t, 512, handler, stream)
		stream.arrive(0, 500)
		time.Sleep(time.Second)
		require.Equal(t, numbersUpTo(500), handler.numbers())
		require.Zero(t, stream.dropped)

		// A foreign context ID and an empty packet are skipped, as before.
		stream.datagrams <- append([]byte{1}, numberedDatagram(900)[1:]...)
		stream.datagrams <- []byte{0}
		stream.datagrams <- numberedDatagram(500)
		time.Sleep(time.Second)
		require.Equal(t, numbersUpTo(501), handler.numbers())

		requireRunning(t, done)
		current.cancel(io.EOF)
		require.ErrorIs(t, <-done, io.EOF)
	})
}

// TestDatagramQueueOverflow: with the device stuck the datagrams are still
// taken from the library, the ones over 512 are dropped, the session lives on.
func TestDatagramQueueOverflow(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		stream := newQueueTestStream()
		handler := &queueTestHandler{gate: make(chan struct{})}
		current, done := startQueueTest(t, 512, handler, stream)
		stream.arrive(0, 1)
		stream.arrive(1, 1000)
		require.Equal(t, []int{0}, handler.numbers())
		require.Zero(t, stream.dropped)
		require.Empty(t, stream.datagrams)
		requireRunning(t, done)

		// One packet was with the device, 512 were waiting; the newest are lost.
		close(handler.gate)
		synctest.Wait()
		require.Equal(t, numbersUpTo(1+512), handler.numbers())
		stream.arrive(1000, 1001)
		require.Equal(t, append(numbersUpTo(1+512), 1000), handler.numbers())

		requireRunning(t, done)
		current.cancel(io.EOF)
		require.ErrorIs(t, <-done, io.EOF)
	})
}

// TestDatagramQueueShutdown: whatever ends the session, run returns its cause
// after both goroutines have ended, and nothing from the queue is delivered
// afterwards. A goroutine left behind fails synctest.Test.
func TestDatagramQueueShutdown(t *testing.T) {
	t.Parallel()
	cause := E.New("session is over")
	for _, end := range []struct {
		name  string
		end   func(current *clientSession, stream *queueTestStream)
		cause error
	}{
		// Suspend, RestartSession, a write error.
		{"cancel", func(current *clientSession, _ *queueTestStream) { current.cancel(cause) }, cause},
		// Close.
		{"client context", func(current *clientSession, _ *queueTestStream) { current.client.cancel() }, context.Canceled},
		{"receive error", func(_ *clientSession, stream *queueTestStream) {
			stream.receiveErr = cause
			close(stream.failed)
		}, cause},
		{"stream end", func(_ *clientSession, stream *queueTestStream) { stream.Close() }, io.EOF},
	} {
		for _, queued := range []struct {
			name  string
			count int
		}{{"empty", 0}, {"part", 100}, {"full", 600}} {
			t.Run(end.name+"/"+queued.name, func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					stream := newQueueTestStream()
					stream.exitDelay = time.Second
					handler := &queueTestHandler{gate: make(chan struct{})}
					current, done := startQueueTest(t, 512, handler, stream)
					stream.arrive(0, queued.count)
					end.end(current, stream)
					if queued.count > 0 {
						// The device holds the packet: run waits for it, as it
						// did without the queue.
						requireRunning(t, done)
						require.Equal(t, []int{0}, handler.numbers())
						close(handler.gate)
					}
					// After a cancel the receive call is still on its way out: run
					// waits for it.
					if stream.receiveErr == nil {
						requireRunning(t, done)
					}
					require.ErrorIs(t, <-done, end.cause)
					select {
					case <-stream.receiveOver:
					default:
						t.Fatal("run returned before the receiving goroutine ended")
					}
					require.Equal(t, numbersUpTo(min(queued.count, 1)), handler.numbers())
				})
			})
		}
	}
}

// TestDatagramQueueStuckDevice: the receiving goroutine ends even while the
// device holds a packet.
func TestDatagramQueueStuckDevice(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		stream := newQueueTestStream()
		handler := &queueTestHandler{gate: make(chan struct{})}
		current, done := startQueueTest(t, 512, handler, stream)
		stream.arrive(0, 600)
		current.cancel(io.EOF)
		requireRunning(t, done)
		select {
		case <-stream.receiveOver:
		default:
			t.Fatal("the receiving goroutine waits for the device")
		}
		close(handler.gate)
		require.ErrorIs(t, <-done, io.EOF)
	})
}

// blockingSessionHandler is a session handler that is not a client.
type blockingSessionHandler struct {
	testSessionHandler
	gate chan struct{}
}

func (h *blockingSessionHandler) handlePacket(buffer *buf.Buffer) {
	<-h.gate
	h.testSessionHandler.handlePacket(buffer)
}

// goroutineInBubble tells whether a goroutine of the test's bubble has the
// function on its stack.
func goroutineInBubble(function string) bool {
	stacks := make([]byte, 1<<20)
	stacks = stacks[:runtime.Stack(stacks, true)]
	all := strings.Split(string(stacks), "\n\n")
	own := bubblePattern.FindString(all[0])
	for _, stack := range all {
		header, _, _ := strings.Cut(stack, "\n")
		if own != "" && bubblePattern.FindString(header) == own && strings.Contains(stack, function) {
			return true
		}
	}
	return false
}

var bubblePattern = regexp.MustCompile(`synctest bubble \d+`)

// TestDatagramQueueSize: lx.masque.receive_queue is the number of places; with 0
// one loop reads the library queue, as upstream does, and run starts one
// goroutine, not two.
func TestDatagramQueueSize(t *testing.T) {
	t.Parallel()
	for _, size := range []int{0, 32, 512, 1024} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				stream := newQueueTestStream()
				handler := &queueTestHandler{gate: make(chan struct{})}
				current, done := startQueueTest(t, size, handler, stream)
				synctest.Wait()
				require.Equal(t, size > 0, goroutineInBubble("masque.(*datagramQueueLx)"))
				require.True(t, goroutineInBubble("masque.(*session).loopDatagram("))
				stream.arrive(0, 1)
				stream.arrive(1, 2000)
				waiting := size
				if size == 0 {
					waiting = libraryDatagramQueue
					require.Equal(t, 1999-waiting, stream.dropped)
				} else {
					require.Zero(t, stream.dropped)
				}
				close(handler.gate)
				synctest.Wait()
				require.Equal(t, numbersUpTo(1+waiting), handler.numbers())
				current.cancel(io.EOF)
				require.ErrorIs(t, <-done, io.EOF)
			})
		})
	}
}

// TestDatagramQueueClientOnly: a session of the server has no queue of ours,
// the datagrams stay in the library.
func TestDatagramQueueClientOnly(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		stream := newQueueTestStream()
		handler := &blockingSessionHandler{gate: make(chan struct{})}
		current := newSession(context.Background(), stream, handler, func() int { return PacketHeadroom })
		done := make(chan error, 1)
		go func() { done <- current.run() }()
		stream.arrive(0, 1)
		stream.arrive(1, 101)
		require.Len(t, stream.datagrams, libraryDatagramQueue)
		require.Equal(t, 100-libraryDatagramQueue, stream.dropped)
		close(handler.gate)
		synctest.Wait()
		require.Len(t, handler.packets, 1+libraryDatagramQueue)
		current.cancel(io.EOF)
		require.ErrorIs(t, <-done, io.EOF)
	})
}

// repeatingStream always has a datagram.
type repeatingStream struct {
	*queueTestStream
	datagram []byte
}

func (s *repeatingStream) ReceiveDatagram(ctx context.Context) ([]byte, error) {
	return s.datagram, context.Cause(ctx)
}

// TestDatagramQueueAllocations: the queue passes the datagram on without an
// allocation or a copy.
func TestDatagramQueueAllocations(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	stream := &repeatingStream{newQueueTestStream(), numberedDatagram(0)}
	queue := &datagramQueueLx{DatagramStream: stream, queue: make(chan []byte, 512)}
	go queue.fill(ctx, cancel)
	var received []byte
	require.Zero(t, testing.AllocsPerRun(1000, func() {
		received, _ = queue.ReceiveDatagram(ctx)
	}))
	require.Same(t, &stream.datagram[0], &received[0])
	cancel(io.EOF)
	for range queue.queue {
	}
}
