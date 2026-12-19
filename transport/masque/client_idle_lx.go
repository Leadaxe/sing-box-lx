package masque

// lx: SPEC 110 — what the idle sleep of the masque-client endpoint
// (protocol/masque/idle_lx.go) needs from the tunnel client beyond upstream's
// Suspend, Resume and WaitReady.

import "context"

// ResumeLx is Resume for a tunnel that may have been suspended a moment ago.
// Upstream's loop tells a suspended session from a failed one by the state it
// finds after the session has ended: resumed before that, it would take the
// suspension for a connect error and back off. Marking the session as
// restarting makes the loop connect again at once; the loop drops the mark on
// its next turn.
func (c *Client) ResumeLx() {
	c.access.Lock()
	if c.suspended {
		c.restarting = true
	}
	c.access.Unlock()
	c.Resume()
}

// WaitSessionLx waits for a session that is ready and not being torn down
// (Ready and WaitReady still report a session that Suspend has just
// cancelled). With stopOnError the wait ends with the last connect error, as
// WaitReady's does; without it the wait outlives failed attempts.
func (c *Client) WaitSessionLx(ctx context.Context, stopOnError bool) error {
	for {
		c.access.Lock()
		current := c.current
		lastError := c.lastError
		stateUpdated := c.stateUpdated
		c.access.Unlock()
		if current != nil {
			current.access.Lock()
			ready := current.ready
			current.access.Unlock()
			if ready && current.session.ctx.Err() == nil {
				return nil
			}
		} else if stopOnError && lastError != nil {
			return lastError
		}
		select {
		case <-stateUpdated:
		case <-ctx.Done():
			return ctx.Err()
		case <-c.ctx.Done():
			return c.ctx.Err()
		}
	}
}
