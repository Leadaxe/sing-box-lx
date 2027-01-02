package masque

import (
	"sync"
	"sync/atomic"
	"time"

	transportHTTP "github.com/sagernet/sing-box/transport/http"
)

// lx: SPEC 221 — a tunnel that died while the device slept. The monotonic clock
// of Go stands still during a sleep (linux, android, darwin), and the keep-alive
// and the idle timeout of QUIC stand with it: the server has forgotten the
// connection, the client takes it for an open one and loses up to 30 s more of
// its own time in it. The sign of a sleep is the one of round_robin (SPEC 168,
// N3): the wall clock has gone further than the monotonic one. The pause manager
// does not do: an application may send it nothing, and L×Box does so by default.

const (
	// wakeDriftLx is the sleep that is worth a check: the value of rrClockJump.
	wakeDriftLx = 10 * time.Second
	// wakeAnswerLx is how long the server may leave the first packets after a
	// sleep without an acknowledgement: what the opening gives HTTP/3.
	wakeAnswerLx = http3FallbackTimeoutLx
	wakeLookLx   = 250 * time.Millisecond
)

var wakeClockBaseLx = time.Now()

type wakeLx struct {
	access   sync.Mutex
	known    bool
	wall     int64
	mono     time.Duration
	watching atomic.Bool
	again    atomic.Bool // a sleep during the check
	slept    atomic.Bool // a sleep since the last opening with AroundOpen
}

// look returns by how much the wall clock has outrun the monotonic one since
// the last look.
func (w *wakeLx) look(wallNow func() time.Time) time.Duration {
	now := time.Now()
	wall, mono := now.UnixNano(), now.Sub(wakeClockBaseLx)
	if wallNow != nil {
		wall = wallNow().UnixNano()
	}
	w.access.Lock()
	defer w.access.Unlock()
	var drift time.Duration
	if w.known {
		drift = time.Duration(wall-w.wall) - (mono - w.mono)
	}
	w.known, w.wall, w.mono = true, wall, mono
	if drift >= wakeDriftLx {
		w.slept.Store(true)
	}
	return drift
}

// openAfterSleepLx is called before an opening with AroundOpen and tells it of a
// sleep since the one before, whoever has noticed it (lx: SPEC 204, O17).
func (c *Client) openAfterSleepLx() {
	c.lxWake.look(c.lx.WallNow)
	if !c.lxWake.slept.Swap(false) {
		return
	}
	c.access.Lock()
	c.lxReset.freshBackoff = true
	c.access.Unlock()
	if c.lx.Slept != nil {
		c.lx.Slept()
	}
}

// CheckAfterSleepLx is called for every new connection, before its first packet.
// The connection is not held: if the device has slept, its packets are the
// question, and any packet of the server is the answer. Without one the tunnel is
// opened again. Nothing is sent for the check, and nothing happens without a sleep.
func (c *Client) CheckAfterSleepLx() {
	if c.lxWake.look(c.lx.WallNow) < wakeDriftLx {
		return
	}
	current := c.activeSession()
	if current == nil {
		return
	}
	if !c.lxWake.watching.CompareAndSwap(false, true) {
		c.lxWake.again.Store(true)
		return
	}
	go c.watchAfterSleepLx(current)
}

// watchAfterSleepLx counts from its first look, not from the wake-up: what the
// server sent before the sleep may have waited in the socket, and by then QUIC
// has read it. A question lost before that look is repeated by QUIC itself. A
// sleep during the check begins it anew.
func (c *Client) watchAfterSleepLx(current *clientSession) {
	defer c.lxWake.watching.Store(false)
	ticker := time.NewTicker(wakeLookLx)
	defer ticker.Stop()
	var (
		before  transportHTTP.PacketsLx
		askedAt time.Time // the first look that saw a packet sent
	)
	for askedAt.IsZero() || time.Since(askedAt) < wakeAnswerLx {
		select {
		case <-ticker.C:
		case <-current.ctx.Done():
			return
		}
		packets, isHTTP3 := c.httpClient.HTTP3PacketsLx()
		if !isHTTP3 {
			return
		}
		slept := c.lxWake.look(c.lx.WallNow) >= wakeDriftLx
		if c.lxWake.again.Swap(false) || slept {
			before, askedAt = transportHTTP.PacketsLx{}, time.Time{}
			continue
		}
		switch {
		case before.Conn == nil:
			before = packets
		case packets.Conn != before.Conn || packets.Received != before.Received:
			return
		case askedAt.IsZero() && packets.Sent != before.Sent:
			askedAt = time.Now()
		}
	}
	if c.activeSession() != current {
		return
	}
	c.logger.Info("no answer from the server after a sleep of the device, reopening the tunnel")
	c.RestartSession()
}
