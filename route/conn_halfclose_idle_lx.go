package route

// lx:begin SPEC 186 idle limit for a half-closed TCP connection
//
// Upstream finishes one direction of a TCP connection with a half-close and then
// waits for the other direction without any limit. A peer that is alive and never
// closes its half keeps the copy goroutine, its buffers and both sockets forever.
//
// Every TCP connection gets a watcher on the outbound side: a counter wrapper that
// the copy unwraps first, so splice, read waiters and the counters of the traffic
// trackers stay as they are. It costs one atomic load per copied chunk until one
// direction finishes cleanly. Then a runtime timer is armed: when no byte has
// passed in either direction for lxHalfCloseIdleTimeout, both sides are closed. The
// remaining copy wakes up with a closed error and calls onClose as before.

import (
	"context"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing/common"
	N "github.com/sagernet/sing/common/network"
)

// lxHalfCloseIdleTimeout is how long a half-closed connection may stay without a
// byte in either direction. Read once when the timer is armed.
var lxHalfCloseIdleTimeout = 2 * time.Minute

const (
	lxHalfCloseIdle uint8 = iota
	lxHalfCloseArmed
	lxHalfCloseExpired
	lxHalfCloseClosed
)

type lxHalfCloseConn struct {
	net.Conn
	counter [1]N.CountFunc

	// hot path: touch reads armed, writes lastActive (nanoseconds since armedAt)
	armed      atomic.Bool
	lastActive atomic.Int64

	access    sync.Mutex
	state     uint8
	armedAt   time.Time
	timeout   time.Duration
	timer     *time.Timer
	manager   *ConnectionManager
	ctx       context.Context
	peer      net.Conn
	direction bool
}

// lxHalfCloseWatch wraps the outbound side of a TCP connection before the copy starts.
func lxHalfCloseWatch(conn net.Conn) net.Conn {
	watch := &lxHalfCloseConn{Conn: conn}
	watch.counter[0] = watch.touch
	return watch
}

func (c *lxHalfCloseConn) touch(int64) {
	if !c.armed.Load() {
		return
	}
	c.lastActive.Store(int64(time.Since(c.armedAt)))
}

// lxHalfCloseArm is called when one direction finished cleanly and its destination
// was half-closed; the other direction gets the idle limit.
func (m *ConnectionManager) lxHalfCloseArm(ctx context.Context, source net.Conn, destination net.Conn, direction bool, isDuplex bool) {
	if !isDuplex {
		return
	}
	watch, peer := lxHalfCloseOf(source, destination)
	if watch == nil {
		return
	}
	watch.access.Lock()
	defer watch.access.Unlock()
	if watch.state != lxHalfCloseIdle {
		return
	}
	watch.state = lxHalfCloseArmed
	watch.manager = m
	watch.ctx = ctx
	watch.peer = peer
	watch.direction = direction
	watch.timeout = lxHalfCloseIdleTimeout
	watch.armedAt = time.Now()
	watch.lastActive.Store(0)
	watch.armed.Store(true)
	watch.timer = time.AfterFunc(watch.timeout, watch.expire)
}

func lxHalfCloseOf(source net.Conn, destination net.Conn) (*lxHalfCloseConn, net.Conn) {
	if watch, isWatch := destination.(*lxHalfCloseConn); isWatch {
		return watch, source
	}
	if watch, isWatch := source.(*lxHalfCloseConn); isWatch {
		return watch, destination
	}
	return nil, nil
}

func (c *lxHalfCloseConn) expire() {
	c.access.Lock()
	if c.state != lxHalfCloseArmed {
		c.access.Unlock()
		return
	}
	idle := time.Since(c.armedAt) - time.Duration(c.lastActive.Load())
	if idle < c.timeout {
		c.timer.Reset(c.timeout - idle)
		c.access.Unlock()
		return
	}
	c.state = lxHalfCloseExpired
	c.access.Unlock()
	if !c.direction {
		c.manager.logger.DebugContext(c.ctx, "connection upload finished, download idle for ", c.timeout, ": closing")
	} else {
		c.manager.logger.DebugContext(c.ctx, "connection download finished, upload idle for ", c.timeout, ": closing")
	}
	common.Close(c, c.peer)
}

func (c *lxHalfCloseConn) Close() error {
	c.access.Lock()
	armed := c.state == lxHalfCloseArmed
	c.state = lxHalfCloseClosed
	timer := c.timer
	c.access.Unlock()
	if armed {
		timer.Stop()
	}
	return c.Conn.Close()
}

func (c *lxHalfCloseConn) UnwrapReader() (io.Reader, []N.CountFunc) {
	return c.Conn, c.counter[:]
}

func (c *lxHalfCloseConn) UnwrapWriter() (io.Writer, []N.CountFunc) {
	return c.Conn, c.counter[:]
}

func (c *lxHalfCloseConn) Upstream() any {
	return c.Conn
}

func (c *lxHalfCloseConn) ReaderReplaceable() bool {
	return true
}

func (c *lxHalfCloseConn) WriterReplaceable() bool {
	return true
}

var (
	_ N.ReadCounter  = (*lxHalfCloseConn)(nil)
	_ N.WriteCounter = (*lxHalfCloseConn)(nil)
)

// lx:end SPEC 186
