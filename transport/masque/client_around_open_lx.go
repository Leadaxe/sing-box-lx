package masque

import (
	"context"
	"io"

	E "github.com/sagernet/sing/common/exceptions"
)

// ErrReopenLx is what AroundOpen returns to open the tunnel once more, with a
// deadline of its own and without the pause after a failed attempt.
var ErrReopenLx = E.New("reopen the tunnel")

// lx: SPEC 204 — an opening that takes several steps of its own
// (handshake_detour of the masque-client endpoint). It holds a second tunnel and
// has to end at once with a network change or a pause (ALGORITHM O10). openingLx
// ends every opening with a network change, pausedLx with a pause; a pause between
// the start of the attempt and the opening is seen by the watch here.

func (c *Client) openAroundLx(ctx context.Context) (io.ReadWriteCloser, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c.access.Lock()
	pauses := c.lxReset.pauses
	c.access.Unlock()
	go c.cancelInterruptedLx(ctx, cancel, pauses)
	stream, err := c.lx.AroundOpen(ctx, c.openUnderGuardLx)
	if err != nil {
		// No connection of a failed opening is left for the next one.
		c.httpClient.ResetConnections()
		if err == ErrReopenLx {
			// As after a network change: the loop does not count the attempt as
			// a failed one.
			c.access.Lock()
			c.restarting = true
			c.access.Unlock()
		}
		return nil, err
	}
	c.lxTunnel.around = true
	return stream, nil
}

// pausedLx is Suspend as an opening sees it, under Client.access. The opening ends
// here, ahead of upstream's cancellation of the attempt, with a cause that says it
// is no outcome of the path; the mark outlives a Resume that follows at once.
func (c *Client) pausedLx() {
	c.lxReset.pauses++
	c.restarting = true
	if c.lxReset.opening != nil {
		c.lxReset.opening(errSuspendedLx)
	}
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
