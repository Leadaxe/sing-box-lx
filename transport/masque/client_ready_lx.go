package masque

// lx: SPEC 110 §15 — what the wait of the masque-client endpoint for a tunnel
// that is coming up (protocol/masque/ready_wait_lx.go) needs from the tunnel
// client.

import (
	"context"
	"errors"
	"time"

	transportHTTP "github.com/sagernet/sing-box/transport/http"
)

// http3FallbackTimeoutLx is how long the opening of a tunnel waits for HTTP/3
// before HTTP/2 starts next to it (G9, G12): the value of the fork's masque
// outbound, removed in 1.15.0-lx.1-rc.9. Upstream's is C.TCPConnectTimeout,
// 5 s; a user connection waits for the tunnel all that time.
const http3FallbackTimeoutLx = 3 * time.Second

// MarkStartedLx tells the client that its loop is about to be started. A wait
// before that would wait for attempts nobody makes.
func (c *Client) MarkStartedLx() {
	c.lxTunnel.started.Store(true)
}

// attemptEndedLx takes the end of an attempt that no pause and no network
// change has cut, under Client.access: the failure for the status call (lx:
// SPEC 203) and whether a working session has dropped (G10). The pause after
// such a drop is the first one: a retry that fails ends without a session.
func (c *Client) attemptEndedLx(established bool, err error) {
	c.pauseBeganLx() // lx: SPEC 221
	c.lxFailures.attemptFailed(err)
	c.lxTunnel.dropped = established && err != nil
	if c.lx.Broken != nil && c.lxTunnel.around && err != nil && !errors.Is(err, transportHTTP.ErrRegistrationRefusedLx) {
		c.lx.Broken()
	}
}

// UpLx reports a session that is ready and not being torn down. Upstream's
// Ready still reports a session that a network change has just cancelled.
func (c *Client) UpLx() bool {
	current := c.activeSession()
	if current == nil {
		return false
	}
	current.access.Lock()
	defer current.access.Unlock()
	return current.ready && current.session.ctx.Err() == nil
}

// WaitUpLx waits while the tunnel is coming up: an attempt to connect is
// running, or a session is open and not ready yet, or a session that a network
// change has cancelled is being replaced. It returns nil once a session is
// ready and not being torn down.
//
// down is set, with a nil err, when nothing is coming up: the loop is not
// started, the tunnel is suspended, or the last attempt has failed and the
// next one has not begun — cause is the error of that attempt. An attempt that
// fails during the wait ends it the same way. The pause after a working
// session dropped is waited through (G10). err is the end of ctx or of the
// client.
func (c *Client) WaitUpLx(ctx context.Context) (down bool, cause error, err error) {
	if !c.lxTunnel.started.Load() {
		return true, nil, nil
	}
	for {
		c.access.Lock()
		current := c.current
		suspended := c.suspended
		lastError := c.lastError
		dropped := c.lxTunnel.dropped
		stateUpdated := c.stateUpdated
		c.access.Unlock()
		switch {
		case current != nil:
			current.access.Lock()
			ready := current.ready
			current.access.Unlock()
			if ready && current.session.ctx.Err() == nil {
				return false, nil, nil
			}
		case suspended:
			return true, nil, nil
		case lastError != nil && !dropped:
			return true, lastError, nil
		}
		select {
		case <-stateUpdated:
		case <-ctx.Done():
			return false, nil, ctx.Err()
		case <-c.ctx.Done():
			return false, nil, c.ctx.Err()
		}
	}
}

// WaitRetriesLx waits for a session that is ready and not being torn down,
// through failed attempts and pauses between them (lx: SPEC 015). It ends early
// only with a refusal of the registration, which no retry will change.
func (c *Client) WaitRetriesLx(ctx context.Context) error {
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
		} else if errors.Is(lastError, transportHTTP.ErrRegistrationRefusedLx) {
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

// SessionOpenLx reports that the server has opened a session, ready or not.
func (c *Client) SessionOpenLx() bool {
	return c.activeSession() != nil
}
