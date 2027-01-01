package masque

import (
	"errors"
	"net"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/sagernet/sing-box/common/lxmss"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/pipe"
)

const (
	movableQueueLx  = 256
	movableBufferLx = 2048
	// carrierDrainLx is how long the last datagrams, the close of the
	// connection among them, may take to leave through the carrier.
	carrierDrainLx = time.Second
	// carrierFlushLx is for the last of them to leave the buffer of HTTP/2,
	// which a write does not wait for.
	carrierFlushLx = 100 * time.Millisecond
	// directLargeLx is how many large datagrams of the direct line are
	// reported: the first decides (W2), the rest are for the journal.
	directLargeLx = 5
	// quicMinimumPacketLx is what QUIC takes for a smaller initial_packet_size.
	quicMinimumPacketLx = 1200
	// largeHoldLx is how long a large datagram waits for the move: the whole time
	// of the handshake before it (O17) and half a second for the rest.
	largeHoldLx = rehearseTimeLx + 500*time.Millisecond
)

// movableConnLx is the UDP socket under the main connection (lx: SPEC 204
// ALGORITHM M5, O12). It starts inside the temporary tunnel (`carried`), then
// sends from the direct line and reads both (`moving`), then is the direct line
// alone (`direct`). QUIC above does not see the change.
type movableConnLx struct {
	server netip.AddrPort
	local  netip.AddrPort // inside the temporary tunnel, of the family of server
	// leastAnswer is pathAnswerSizeLx for that family.
	leastAnswer int

	// largestCarried is the size QUIC starts with. Above it are only its probes
	// of the packet size: the carrier is a stream and would pass any, and the
	// size found there would stay in force on the direct line.
	largestCarried int

	carrier     *masque.Client
	carrierHTTP *transportHTTP.Client
	upward      chan *buf.Buffer // to the carrier
	released    chan struct{}    // the carrier is no longer needed
	releaseOnce sync.Once
	giveUp      *time.Timer // cuts a carrier that does not drain; set before released

	received  chan movableDatagramLx
	large     chan struct{} // closed with the first large datagram of the carrier
	largeOnce sync.Once
	// wide is the result of the wait for it (O5): WARP has measured the path
	// before the move and chose large packets. bind takes it back when the ACK
	// for that size may have left through the carrier.
	wide bool
	// held are the first large datagram of the carrier and those after it, until
	// the direct line is bound (O5, O6). Its ACK then comes from the direct line.
	// QUIC sends it within 25 ms, bound or not, and on the board TCP over IPv6 was
	// dead only in tunnels where it had left through the carrier.
	heldAccess sync.Mutex
	held       [][]byte
	heldTimer  *time.Timer
	heldOver   bool // released: by bind, by the timer, or with the conn; or never held
	ackCarried bool // QUIC may have sent the ACK into the carrier
	replied    bool // the server has opened the tunnel
	// carriedAt is when QUIC got the carrier, carriedTrip the time from then to the
	// first datagram of the server.
	carriedAt   time.Time
	carriedTrip time.Duration
	// narrow is an opening for a line known to be narrow (O13): QUIC sees no
	// large datagram of the carrier at all.
	narrow bool

	// early is set in the early order (O18), before the first datagram.
	early *earlyMoveLx
	// shaken tells that QUIC had a packet with a short header for the carrier: the
	// server has answered its handshake. The request of the tunnel is one of these.
	shaken atomic.Bool

	// directProven is closed with the first large datagram of the direct line,
	// after directLarge has taken it (O9).
	directProven chan struct{}
	// directLarge takes the size of the first large datagrams read from the
	// direct line (W2). The count belongs to the pump and then to the reader,
	// one after the other.
	directLarge      func(size int)
	directLargeCount int

	// line is the direct line in use, nil while the carrier is.
	line atomic.Pointer[directLineLx]
	// lastDirect tells where the last datagram able to hold an answer came
	// from; written by the reader.
	lastDirect atomic.Bool
	settled    chan struct{} // closed once Read reads the line itself
	reading    *directLineLx // the reader's alone: the line after settled

	access       sync.Mutex // the deadline against settle
	readDeadline time.Time
	deadline     pipe.Deadline

	life      *lineLifeLx                 // set before the first read (O17)
	boundAt   time.Time                   // set by bind
	lineTrip  time.Duration               // of the handshake before the move (O17), 0 when it is not done; set before bind
	watch     atomic.Pointer[pathWatchLx] // O16; nil but from bind to the end of the opening
	closed    chan struct{}
	closeOnce sync.Once
	onClose   func()
}

type movableDatagramLx struct {
	payload []byte
	direct  bool
}

type directLineLx struct {
	net.Conn
	pumped chan struct{} // closed when the pump has ended
}

func newMovableConnLx(server netip.AddrPort, local netip.AddrPort, initialPacketSize int) *movableConnLx {
	return &movableConnLx{
		server:         server,
		local:          local,
		leastAnswer:    pathAnswerSizeLx(local.Addr()),
		largestCarried: max(initialPacketSize, quicMinimumPacketLx),
		upward:         make(chan *buf.Buffer, movableQueueLx),
		released:       make(chan struct{}),
		received:       make(chan movableDatagramLx, movableQueueLx),
		large:          make(chan struct{}),
		directProven:   make(chan struct{}),
		settled:        make(chan struct{}),
		deadline:       pipe.MakeDeadline(),
		closed:         make(chan struct{}),
		life:           new(lineLifeLx),
	}
}

func isClosedLx(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

// carry hands the conn an open temporary tunnel.
func (c *movableConnLx) carry(carrier *masque.Client, httpClient *transportHTTP.Client) {
	c.carrier, c.carrierHTTP = carrier, httpClient
	c.heldAccess.Lock()
	c.carriedAt = time.Now()
	c.heldAccess.Unlock()
	go c.loopUpward()
}

// loopUpward writes into the carrier, apart from the connection: a carrier that
// stopped draining must not hold the send loop or the close of QUIC.
func (c *movableConnLx) loopUpward() {
	for {
		select {
		case packet := <-c.upward:
			_ = c.carrier.WritePacketBuffers([]*buf.Buffer{packet}, false)
		case <-c.released:
			c.closeCarrier()
			return
		}
	}
}

func (c *movableConnLx) closeCarrier() {
	defer c.giveUp.Stop()
	for {
		select {
		case packet := <-c.upward:
			_ = c.carrier.WritePacketBuffers([]*buf.Buffer{packet}, false)
		default:
			time.Sleep(carrierFlushLx)
			c.carrier.Close()
			return
		}
	}
}

func (c *movableConnLx) releaseCarrier() {
	c.releaseOnce.Do(func() {
		if c.carrierHTTP != nil {
			// Before the writer hears of it: it may be stuck in a write.
			c.giveUp = time.AfterFunc(carrierDrainLx, c.carrierHTTP.ResetConnections)
		}
		close(c.released)
	})
}

// The carrier delivers here (masque.ClientHandler).

func (c *movableConnLx) UpdateConfiguration(configuration masque.Configuration) error { return nil }

func (c *movableConnLx) FrontHeadroom() int { return 0 }

func (c *movableConnLx) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	for _, packetBuffer := range packetBuffers {
		if payload, matched := decodeUDPLx(packetBuffer.Bytes(), c.server, c.local); matched {
			if c.early != nil {
				c.early.noteCarried(len(payload) > 0 && payload[0]&0x80 == 0)
			}
			c.takeCarried(payload)
			if len(payload) >= lxmss.WideDatagram {
				c.largeOnce.Do(func() { close(c.large) })
			}
		}
		packetBuffer.Release()
	}
	return nil
}

func (c *movableConnLx) WaitWriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	return c.WriteInboundBuffers(packetBuffers)
}

// takeCarried gives QUIC a datagram of the carrier or keeps it for bind: the
// first large one and all that come after it. The later ones may not go ahead:
// once the server has acknowledged an ACK for them, QUIC takes the packets before
// them for repeated ones and drops the large one without an ACK. After the move,
// and in an opening for a narrow line, QUIC gets no large ones (O6, O13): it would
// acknowledge them from the direct line, and the server would take their size for
// one that line carries.
//
// A large one that comes before the reply to the tunnel request, as from a server
// on IPv6, is not held: the reply behind it would wait too, and the move with it.
// Its ACK leaves through the carrier, so the connection keeps the small MSS (W3).
func (c *movableConnLx) takeCarried(payload []byte) {
	isLarge := len(payload) >= lxmss.WideDatagram
	c.heldAccess.Lock()
	defer c.heldAccess.Unlock()
	if c.carriedTrip == 0 && !c.carriedAt.IsZero() {
		c.carriedTrip = time.Since(c.carriedAt)
	}
	if isLarge && (c.narrow || c.heldOver && !c.ackCarried) {
		return
	}
	if isLarge && !c.replied {
		c.heldOver, c.ackCarried = true, true
	}
	datagram := append([]byte(nil), payload...)
	if c.heldOver || c.held == nil && !isLarge {
		c.push(movableDatagramLx{payload: datagram})
		return
	}
	if len(c.held) == movableQueueLx {
		return // lost, as push loses it
	}
	c.held = append(c.held, datagram)
	if c.heldTimer == nil {
		// A server may have put more than a probe into it.
		c.heldTimer = time.AfterFunc(largeHoldLx, func() { c.releaseHeld(true) })
	}
}

// silentTime is how long the direct line may bring nothing at all after the bind
// (O8). The way through the carrier is another one, so it counts for less than the
// line's own time.
func (c *movableConnLx) silentTime() time.Duration {
	if c.lineTrip > 0 {
		return max(silentMoveTimeLx, silentMoveRoundsLx*c.lineTrip)
	}
	c.heldAccess.Lock()
	defer c.heldAccess.Unlock()
	return max(silentMoveTimeLx, silentCarriedRoundsLx*c.carriedTrip)
}

// noteReply tells that the server has opened the tunnel.
func (c *movableConnLx) noteReply() {
	c.heldAccess.Lock()
	defer c.heldAccess.Unlock()
	c.replied = true
}

func (c *movableConnLx) hasReply() bool {
	c.heldAccess.Lock()
	defer c.heldAccess.Unlock()
	return c.replied
}

// releaseHeld gives QUIC what hold has kept: late when the move has not come in
// time, so that nothing waits for ever.
func (c *movableConnLx) releaseHeld(late bool) {
	c.heldAccess.Lock()
	defer c.heldAccess.Unlock()
	if c.heldOver {
		return
	}
	c.heldOver, c.ackCarried = true, late
	if c.heldTimer != nil {
		c.heldTimer.Stop()
	}
	for _, payload := range c.held {
		c.push(movableDatagramLx{payload: payload})
	}
	c.held = nil
}

// push drops the datagram when the reader is behind, as a socket does.
func (c *movableConnLx) push(datagram movableDatagramLx) {
	select {
	case c.received <- datagram:
	default:
	}
}

// bind sends from conn from now on and reads it next to the carrier (O6).
func (c *movableConnLx) bind(conn net.Conn) {
	line := &directLineLx{Conn: conn, pumped: make(chan struct{})}
	c.boundAt = time.Now()
	c.watch.Store(newPathWatchLx())
	c.line.Store(line)
	if isClosedLx(c.closed) {
		line.Close()
	}
	c.releaseHeld(false)
	c.heldAccess.Lock()
	if c.ackCarried {
		c.wide, c.ackCarried = false, false // small segments (W3) instead of lost ones
	}
	c.heldAccess.Unlock()
	go c.pump(line)
}

func (c *movableConnLx) pump(line *directLineLx) {
	defer close(line.pumped)
	buffer := make([]byte, movableBufferLx)
	for {
		n, err := line.Read(buffer)
		if err != nil {
			if errors.Is(err, syscall.ECONNREFUSED) {
				continue // an ICMP answer to one datagram; the line may still work
			}
			return
		}
		c.countDirect(n)
		c.push(movableDatagramLx{payload: append([]byte(nil), buffer[:n]...), direct: true})
	}
}

func (c *movableConnLx) countDirect(size int) {
	if size < lxmss.WideDatagram || c.directLargeCount == directLargeLx {
		return
	}
	c.directLargeCount++
	if c.directLarge != nil {
		c.directLarge(size)
	}
	if c.directLargeCount == 1 {
		close(c.directProven)
	}
}

// readLine is Read once the conn is the direct line alone.
func (c *movableConnLx) readLine(p []byte) (int, error) {
	n, err := c.reading.Read(p)
	c.countDirect(n)
	c.watch.Load().noteReceived(n)
	c.life.noteReceived(n)
	return n, err
}

// unbind goes back to the carrier after a move that failed: the close of the
// connection reaches the server through it. After settle there is no way back
// and no need: the direct line works.
func (c *movableConnLx) unbind() {
	if isClosedLx(c.settled) {
		return
	}
	line := c.line.Swap(nil)
	if line != nil {
		line.Close()
	}
}

// settle ends the move (O7): the carrier is closed and Read reads the direct
// line itself, without the pump and its copy of every datagram.
func (c *movableConnLx) settle() {
	line := c.line.Load()
	_ = line.SetReadDeadline(time.Unix(1, 0))
	<-line.pumped
	c.access.Lock()
	_ = line.SetReadDeadline(c.readDeadline)
	close(c.settled)
	c.access.Unlock()
	c.releaseCarrier()
}

// The socket as QUIC sees it.

func (c *movableConnLx) Read(p []byte) (int, error) {
	if c.reading != nil {
		return c.readLine(p)
	}
	var datagram movableDatagramLx
	select {
	case datagram = <-c.received:
	default:
		select {
		case datagram = <-c.received:
		case <-c.settled:
			// What the pump took before it ended is still ahead of the line.
			select {
			case datagram = <-c.received:
			default:
				c.reading = c.line.Load()
				return c.readLine(p)
			}
		case <-c.closed:
			return 0, net.ErrClosed
		case <-c.deadline.Wait():
			return 0, os.ErrDeadlineExceeded
		}
	}
	return c.deliver(p, datagram), nil
}

func (c *movableConnLx) deliver(p []byte, datagram movableDatagramLx) int {
	if datagram.direct {
		c.watch.Load().noteReceived(len(datagram.payload))
	}
	if len(datagram.payload) >= c.leastAnswer {
		c.lastDirect.Store(datagram.direct)
	}
	return copy(p, datagram.payload)
}

func (c *movableConnLx) Write(p []byte) (int, error) {
	if isClosedLx(c.closed) {
		return 0, net.ErrClosed
	}
	line := c.line.Load()
	if line == nil {
		if len(p) > c.largestCarried {
			return len(p), nil // lost, as on a path that does not carry it
		}
		if !c.shaken.Load() && shortPacketLx(p) >= 0 {
			c.shaken.Store(true)
		}
		carried := p
		if c.early != nil {
			carried = c.early.hold(p)
			if carried == nil {
				return len(p), nil
			}
		}
		headerSize := udpHeaderSizeLx(c.local.Addr())
		packet := buf.NewSize(masque.PacketHeadroom + headerSize + len(carried))
		packet.Resize(masque.PacketHeadroom, 0)
		content := packet.Extend(headerSize + len(carried))
		copy(content[headerSize:], carried)
		encodeUDPLx(content, c.local, c.server)
		select {
		case c.upward <- packet:
		default:
			packet.Release()
		}
		return len(p), nil
	}
	if c.watch.Load().holdsProbe(len(p), c.largestCarried) {
		return len(p), nil
	}
	n, err := line.Write(p)
	if err != nil && !isClosedLx(c.settled) {
		// The direct line is not proven yet: a refusal ends the move by its
		// time, not the connection.
		return len(p), nil
	}
	return n, err
}

func (c *movableConnLx) Close() error {
	c.closeOnce.Do(func() {
		close(c.closed)
		c.releaseHeld(false) // nobody reads them any more, the timer ends
		if c.onClose != nil {
			c.onClose()
		}
		if line := c.line.Load(); line != nil {
			line.Close()
		}
		c.releaseCarrier()
	})
	return nil
}

func (c *movableConnLx) LocalAddr() net.Addr {
	return net.UDPAddrFromAddrPort(c.local)
}

func (c *movableConnLx) RemoteAddr() net.Addr {
	return net.UDPAddrFromAddrPort(c.server)
}

func (c *movableConnLx) SetDeadline(t time.Time) error {
	return c.SetReadDeadline(t)
}

func (c *movableConnLx) SetReadDeadline(t time.Time) error {
	c.access.Lock()
	defer c.access.Unlock()
	c.readDeadline = t
	if isClosedLx(c.settled) {
		return c.line.Load().SetReadDeadline(t)
	}
	c.deadline.Set(t)
	return nil
}

func (c *movableConnLx) SetWriteDeadline(t time.Time) error { return nil }
