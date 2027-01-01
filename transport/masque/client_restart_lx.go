package masque

import (
	"context"
	"sync"

	E "github.com/sagernet/sing/common/exceptions"
)

// errNetworkChangedLx is the cause of the context of an opening a network
// change has ended.
var errNetworkChangedLx = E.New("network changed")

// errSuspendedLx is the cause of the context of an opening a pause has ended.
var errSuspendedLx = E.New("suspended")

// lx: SPEC 199 — after a network change the reconnect loop waits until the
// connections of the old network are closed and the HTTP client has forgotten
// the failures it met there. The wait is outside Client.access: closing a QUIC
// connection flushes its last packets, which on a path that stopped draining
// lasts as long as the path does, and every packet of the tunnel takes that
// lock.

type connectionResetLx struct {
	restart sync.Mutex    // one RestartSession at a time
	done    chan struct{} // guarded by Client.access; nil when no reset is running
	// opening cancels the opening of a tunnel that is running; guarded by
	// Client.access.
	opening context.CancelCauseFunc
	pauses  int // counts Suspend; guarded by Client.access (SPEC 204)
	// keepsBackoff is the mark of ErrReopenLx, freshBackoff the one of a network change
	// or a sleep with AroundOpen; guarded by Client.access.
	keepsBackoff bool
	freshBackoff bool
}

// openingLx makes the opening of a tunnel end with a network change (lx: SPEC
// 110 §15, G12), whatever versions it tries: the reset closes its HTTP/2, and an
// HTTP/3 handshake of the old network would hold the attempt until its own end.
func (c *Client) openingLx(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	c.access.Lock()
	c.lxReset.opening = cancel
	if c.restarting { // since the loop has started this attempt
		cancel(errNetworkChangedLx)
	}
	c.access.Unlock()
	return ctx, func() {
		c.access.Lock()
		c.lxReset.opening = nil
		c.access.Unlock()
		cancel(nil)
	}
}

// holdReconnectLx keeps the loop from opening a tunnel until release is called,
// and ends the opening that is running. It ends before the reset, so that what
// the reset does to its connections is not taken for a failure of HTTP/3; and it
// ends as a restart, which the loop does not count as a failed attempt.
func (c *Client) holdReconnectLx() (release func()) {
	c.lxReset.restart.Lock()
	done := make(chan struct{})
	c.access.Lock()
	c.lxReset.done = done
	c.restarting = true
	c.lxReset.freshBackoff = c.lx.AroundOpen != nil // lx: SPEC 204
	if c.lxReset.opening != nil {
		c.lxReset.opening(errNetworkChangedLx)
	}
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
