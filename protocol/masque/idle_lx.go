package masque

// lx: SPEC 110 — the idle sleep of the masque-client endpoint. The rules R1–R9
// are SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.md; the numbers
// below refer to them.

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/service"
)

const (
	idleWakeTimeoutLx = C.TCPTimeout
	idleWakeQueueLx   = 512
)

// idleLx is the sleep state of one endpoint. A nil *idleLx is a sleep that is
// off: every method is a no-op that leaves the packet or the dial to
// upstream's code (R1).
type idleLx struct {
	logger  log.ContextLogger
	client  *masque.Client
	timeout time.Duration

	base     time.Time
	activity atomic.Int64 // since base
	// pending is asleep || waking, readable without the lock: the packet path
	// takes the lock only while it is set. The timer also sets it for the
	// moment of its decision (see expire).
	pending atomic.Bool

	access  sync.Mutex
	timer   *time.Timer
	closed  bool
	asleep  bool // our timer paused the tunnel
	held    bool // upstream ordered a pause
	waking  bool // woken by us, not yet seen ready
	waiters int  // dials waiting for the wake
	queue   *idleQueueLx
}

// idleQueueLx holds the packets of one wake (R6). It grows with the packets it
// takes and exists only while they wait: the send and every drop give the
// buffers back to the pool and let the slice go.
type idleQueueLx struct {
	cancel  context.CancelFunc
	packets []idlePacketLx
}

type idlePacketLx struct {
	buffer    *buf.Buffer
	forwarded bool
}

// newIdleLx returns the sleep of an endpoint, or nil when lx.masque.idle_timeout
// is off.
func newIdleLx(ctx context.Context, logger log.ContextLogger, client *masque.Client) *idleLx {
	timeout := service.PtrFromContext[option.LXResolved](ctx).MASQUEOrZero().IdleTimeout
	if timeout <= 0 {
		return nil
	}
	return &idleLx{
		logger:  logger,
		client:  client,
		timeout: timeout,
		base:    time.Now(),
	}
}

// start sets the first activity and the timer; the scope stops them (R9).
func (i *idleLx) start(scope *adapter.Scope) {
	if i == nil {
		return
	}
	i.access.Lock()
	i.active()
	i.timer = time.AfterFunc(i.timeout, i.expire)
	i.access.Unlock()
	scope.Add(i.close)
}

// close leaves the endpoint to upstream's code: no flag stays set.
func (i *idleLx) close() error {
	i.access.Lock()
	defer i.access.Unlock()
	i.closed = true
	if i.timer != nil {
		i.timer.Stop()
	}
	i.asleep = false
	i.waking = false
	i.publishLocked()
	i.dropQueueLocked()
	return nil
}

// active marks the activity (R2).
func (i *idleLx) active() {
	if i != nil {
		i.activity.Store(int64(time.Since(i.base)))
	}
}

// isPending reports a tunnel that sleeps or is waking up.
func (i *idleLx) isPending() bool {
	return i != nil && i.pending.Load()
}

func (i *idleLx) publishLocked() {
	i.pending.Store(i.asleep || i.waking)
}

// expire is the timer (R3). A packet stores the activity and then reads
// pending; the timer sets pending and then reads the activity. So either the
// timer sees the packet, or the packet takes the lock and finds the sleep.
func (i *idleLx) expire() {
	i.access.Lock()
	if i.closed || i.asleep {
		i.access.Unlock()
		return
	}
	if i.held || i.waiters > 0 { // held: asleep already, and not by us
		i.timer.Reset(i.timeout)
		i.access.Unlock()
		return
	}
	i.pending.Store(true)
	idle := time.Since(i.base) - time.Duration(i.activity.Load())
	if idle < i.timeout {
		i.publishLocked()
		i.timer.Reset(i.timeout - idle)
		i.access.Unlock()
		return
	}
	i.asleep = true
	i.waking = false
	i.dropQueueLocked()
	i.client.Suspend()
	i.access.Unlock()
	i.logger.Info("idle for ", idle.Round(time.Millisecond), ", tunnel suspended")
}

// useLocked wakes a sleeping tunnel (R4) and reports whether the caller has to
// wait for it: in waking, woken now or before. Not called while held.
func (i *idleLx) useLocked() (woken bool, waking bool) {
	if i.asleep {
		i.asleep = false
		i.waking = true
		i.publishLocked()
		i.active()
		i.timer.Reset(i.timeout)
		i.client.ResumeLx()
		woken = true
	}
	return woken, i.waking
}

// dial marks the activity of a dial or a packet-connection open, wakes the
// tunnel and waits for it (R4, R5). With handled unset the dial is upstream's.
func (i *idleLx) dial(ctx context.Context) (handled bool, err error) {
	if i == nil {
		return false, nil
	}
	i.active()
	if !i.pending.Load() {
		return false, nil
	}
	i.access.Lock()
	if i.held { // the reference manager wants it asleep: upstream refuses the use
		i.access.Unlock()
		return false, nil
	}
	woken, waking := i.useLocked()
	if !waking {
		i.access.Unlock()
		return false, nil
	}
	i.waiters++
	i.access.Unlock()
	if woken {
		i.logger.InfoContext(ctx, "tunnel resumed by dial")
	}
	waitCtx, cancel := context.WithTimeout(ctx, idleWakeTimeoutLx)
	err = i.client.WaitSessionLx(waitCtx, true)
	cancel()
	i.access.Lock()
	i.waiters--
	if err == nil {
		i.active() // T counts from the end of the wait, R5
		i.waking = false
		i.publishLocked()
	}
	i.access.Unlock()
	return true, err
}

// holdBuffers marks the activity of packets the device sends and, while the
// tunnel sleeps or wakes up, takes them into the wake queue.
func (i *idleLx) holdBuffers(packetBuffers []*buf.Buffer) bool {
	taken, held := i.hold(len(packetBuffers), false, func(index int) *buf.Buffer {
		return packetBuffers[index]
	})
	if held {
		buf.ReleaseMulti(packetBuffers[taken:])
	}
	return held
}

// holdPackets is holdBuffers for packets forwarded from tun: their memory is
// the caller's, the queue keeps copies.
func (i *idleLx) holdPackets(packets [][]byte) bool {
	_, held := i.hold(len(packets), true, func(index int) *buf.Buffer {
		packet := packets[index]
		packetBuffer := buf.NewSize(masque.PacketHeadroom + len(packet))
		packetBuffer.Resize(masque.PacketHeadroom, 0)
		common.Must1(packetBuffer.Write(packet))
		return packetBuffer
	})
	return held
}

// hold takes as many of count packets as the queue has room for (R6). With
// held unset nothing is taken and the packets are upstream's.
func (i *idleLx) hold(count int, forwarded bool, packetAt func(index int) *buf.Buffer) (taken int, held bool) {
	if i == nil || count == 0 {
		return 0, false
	}
	i.active()
	if !i.pending.Load() {
		return 0, false
	}
	i.access.Lock()
	if i.held { // the reference manager wants it asleep: upstream refuses the use
		i.access.Unlock()
		return 0, false
	}
	woken, waking := i.useLocked()
	if !waking {
		i.access.Unlock()
		return 0, false
	}
	if i.queue == nil {
		ctx, cancel := context.WithTimeout(context.Background(), idleWakeTimeoutLx)
		i.queue = &idleQueueLx{cancel: cancel}
		go i.flush(ctx, i.queue)
	}
	for taken < count && len(i.queue.packets) < idleWakeQueueLx {
		i.queue.packets = append(i.queue.packets, idlePacketLx{packetAt(taken), forwarded})
		taken++
	}
	i.access.Unlock()
	if woken {
		i.logger.Info("tunnel resumed by packet")
	}
	return taken, true
}

// flush sends the queue once the tunnel is ready, or drops it when its time is
// over. The attempts that fail meanwhile are the client loop's to repeat.
func (i *idleLx) flush(ctx context.Context, queue *idleQueueLx) {
	defer queue.cancel()
	err := i.client.WaitSessionLx(ctx, false)
	i.access.Lock()
	if i.queue != queue { // dropped by the sleep or by the close
		i.access.Unlock()
		return
	}
	if err != nil {
		dropped := len(queue.packets)
		i.dropQueueLocked()
		i.access.Unlock()
		i.logger.Debug("tunnel is not ready, ", dropped, " waiting packets dropped")
		return
	}
	packets := queue.packets
	queue.packets = nil
	i.queue = nil
	i.waking = false
	i.publishLocked()
	i.access.Unlock()
	for start := 0; start < len(packets); {
		forwarded := packets[start].forwarded
		end := start
		var packetBuffers []*buf.Buffer
		for ; end < len(packets) && packets[end].forwarded == forwarded; end++ {
			packetBuffers = append(packetBuffers, packets[end].buffer)
		}
		err = i.client.WritePacketBuffers(packetBuffers, forwarded)
		if err != nil {
			i.logger.Debug("write waiting packets: ", err)
		}
		start = end
	}
}

func (i *idleLx) dropQueueLocked() {
	if i.queue == nil {
		return
	}
	for _, packet := range i.queue.packets {
		packet.buffer.Release()
	}
	i.queue.packets = nil
	i.queue.cancel()
	i.queue = nil
}

// order takes a pause or a resume order of upstream's reference manager (R7).
// With handled unset the order is upstream's to execute.
func (i *idleLx) order(keep bool) (handled bool) {
	if i == nil {
		return false
	}
	i.access.Lock()
	defer i.access.Unlock()
	i.held = !keep
	if i.held {
		// A wake under way is off, and its packets with it.
		i.waking = false
		i.publishLocked()
		i.dropQueueLocked()
		i.client.Suspend()
	} else if !i.asleep {
		if !i.closed && i.timer != nil && time.Since(i.base)-time.Duration(i.activity.Load()) >= i.timeout {
			// Held for longer than the window: it would sleep again at once.
			i.active()
			i.timer.Reset(i.timeout)
		}
		i.client.ResumeLx()
	}
	return true
}

// waitBegin and waitEnd bracket a dial that waits for a tunnel that is coming
// up (§15 of the SPEC, G7): like a dial that waits for a wake, it keeps the
// timer from putting the tunnel to sleep. T counts anew from a wait that ended with
// the tunnel up.
func (i *idleLx) waitBegin() {
	if i == nil {
		return
	}
	i.access.Lock()
	i.waiters++
	i.access.Unlock()
}

func (i *idleLx) waitEnd(up bool) {
	if i == nil {
		return
	}
	i.access.Lock()
	i.waiters--
	if up {
		i.active()
	}
	i.access.Unlock()
}
