package masque

import (
	"context"
	"io"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
)

// ErrReopenLx is what AroundOpen returns to open the tunnel once more, with a
// deadline of its own and without the pause after a failed attempt. It leaves the
// pauses as long as they have grown: such an opening may come between two failed ones
// again and again.
var ErrReopenLx = E.New("reopen the tunnel")

// lx: SPEC 204 — an opening that takes several steps of its own
// (handshake_detour of the masque-client endpoint). It holds a second tunnel and
// has to end at once with a network change or a pause (ALGORITHM O10). openingLx
// ends every opening with a network change and Suspend with a pause; the watch here
// leaves the mark of a pause that is taken back at once.

func (c *Client) openAroundLx(ctx context.Context) (io.ReadWriteCloser, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c.access.Lock()
	pauses := c.lxReset.pauses
	c.access.Unlock()
	go c.cancelInterruptedLx(ctx, cancel, pauses)
	c.openAfterSleepLx()
	stream, err := c.lx.AroundOpen(ctx, c.openUnderGuardLx)
	if err != nil {
		// No connection of a failed opening is left for the next one.
		c.httpClient.ResetConnections()
		if err == ErrReopenLx {
			// As after a network change: the loop does not count the attempt as
			// a failed one.
			c.access.Lock()
			c.restarting = true
			c.lxReset.keepsBackoff = true
			c.access.Unlock()
		}
		return nil, err
	}
	c.lxTunnel.around = true
	return stream, nil
}

// backoffLx is the pause after the next failed attempt when this one is no failure.
// The loop alone calls it.
func (c *Client) backoffLx(backoff time.Duration) time.Duration {
	isFresh := c.freshBackoffLx()
	c.access.Lock()
	defer c.access.Unlock()
	if !c.lxReset.keepsBackoff || isFresh {
		backoff = reconnectBackoffInitial
	}
	c.lxReset.keepsBackoff = false
	return backoff
}

// freshBackoffLx tells once that the network has changed or the device has slept: the
// pauses begin anew, also when it was during one of them. The loop alone calls it.
func (c *Client) freshBackoffLx() bool {
	c.access.Lock()
	defer c.access.Unlock()
	isFresh := c.lxReset.freshBackoff
	c.lxReset.freshBackoff = false
	return isFresh
}

// pausedLx is Suspend as an opening sees it, under Client.access. The mark says that
// the attempt is cut and has not failed, also when a Resume follows at once.
func (c *Client) pausedLx() {
	c.lxReset.pauses++
	c.restarting = true
	if c.lx.Paused != nil {
		c.lx.Paused()
	}
}

// cancelInterruptedLx cancels an opening once the loop is going to drop its
// result: the tunnel is suspended or restarting. pauses is the count of Suspend
// before the opening: a Resume may come before this sees the pause itself.
func (c *Client) cancelInterruptedLx(ctx context.Context, cancel context.CancelFunc, pauses int) {
	for {
		c.access.Lock()
		interrupted := (c.suspended || c.restarting || c.lxReset.pauses != pauses) && ctx.Err() == nil
		if interrupted {
			// The loop judges the end of the opening by these marks, and a
			// quick Resume takes the first one off before that.
			c.restarting = true
		}
		stateUpdated := c.stateUpdated
		c.access.Unlock()
		if interrupted {
			cancel()
			return
		}
		select {
		case <-stateUpdated:
		case <-ctx.Done():
			return
		}
	}
}
