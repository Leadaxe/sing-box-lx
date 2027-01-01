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
	return drift
}

// CheckAfterSleepLx is called for every new connection, before its first packet.
// The connection is not held: if the device has slept, its packets are the
// question, and any packet of the server is the answer. Without one the tunnel is
// opened again. Nothing is sent for the check, and nothing happens without a sleep.
func (c *Client) CheckAfterSleepLx() {
	slept := c.lxWake.look(c.lx.WallNow)
	if slept < wakeDriftLx {
		return
	}
	current := c.activeSession()
	if current == nil {
		return
	}
	before, isHTTP3 := c.httpClient.HTTP3PacketsLx()
	if !isHTTP3 || !c.lxWake.watching.CompareAndSwap(false, true) {
		return
	}
	go c.watchAfterSleepLx(current, before, slept)
}

func (c *Client) watchAfterSleepLx(current *clientSession, before transportHTTP.PacketsLx, slept time.Duration) {
	defer c.lxWake.watching.Store(false)
	ticker := time.NewTicker(wakeLookLx)
	defer ticker.Stop()
	var askedAt time.Time // the first look that saw a packet sent
	for askedAt.IsZero() || time.Since(askedAt) < wakeAnswerLx {
		select {
		case <-ticker.C:
		case <-current.ctx.Done():
			return
		}
		packets, isHTTP3 := c.httpClient.HTTP3PacketsLx()
		if !isHTTP3 || packets.Conn != before.Conn || packets.Received != before.Received {
			return
		}
		if askedAt.IsZero() && packets.Sent != before.Sent {
			askedAt = time.Now()
		}
	}
	if c.activeSession() != current {
		return
	}
	c.logger.Info("no answer from the server after a sleep of ", slept.Round(time.Second), ", reopening the tunnel")
	c.RestartSession()
}
