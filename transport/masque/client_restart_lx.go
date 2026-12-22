package masque

import "sync"

// lx: SPEC 199 — after a network change the reconnect loop waits until the
// connections of the old network are closed and the HTTP client has forgotten
// the failures it met there. The wait is outside Client.access: closing a QUIC
// connection flushes its last packets, which on a path that stopped draining
// lasts as long as the path does, and every packet of the tunnel takes that
// lock.

type connectionResetLx struct {
	restart sync.Mutex    // one RestartSession at a time
	done    chan struct{} // guarded by Client.access; nil when no reset is running
}

// holdReconnectLx keeps the loop from opening a tunnel until release is called.
func (c *Client) holdReconnectLx() (release func()) {
	c.lxReset.restart.Lock()
	done := make(chan struct{})
	c.access.Lock()
	c.lxReset.done = done
	c.access.Unlock()
	return func() {
		c.access.Lock()
		c.lxReset.done = nil
		c.access.Unlock()
		close(done)
		c.lxReset.restart.Unlock()
	}
}

// lockAfterResetLx takes Client.access once no reset is running; false, with
// the lock not taken, when the client is closed.
func (c *Client) lockAfterResetLx() bool {
	for {
		c.access.Lock()
		done := c.lxReset.done
		if done == nil {
			return true
		}
		c.access.Unlock()
		select {
		case <-done:
		case <-c.ctx.Done():
			return false
		}
	}
}
