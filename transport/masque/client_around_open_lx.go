package masque

import (
	"context"
	"io"
)

// lx: SPEC 204 — an opening that takes several steps of its own
// (handshake_detour of the masque-client endpoint). Upstream lets an opening
// cut by a network change or a pause run to its end and drops the result; here
// it holds a second tunnel and has to end at once (ALGORITHM O10).

func (c *Client) openAroundLx(ctx context.Context) (io.ReadWriteCloser, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go c.cancelInterruptedLx(ctx, cancel)
	stream, err := c.lx.AroundOpen(ctx, func(ctx context.Context) (io.ReadWriteCloser, error) {
		return c.httpClient.OpenTunnel(ctx, c.request)
	})
	if err != nil {
		// No connection of a failed opening is left for the next one.
		c.httpClient.ResetConnections()
		return nil, err
	}
	return stream, nil
}

// cancelInterruptedLx cancels an opening once the loop is going to drop its
// result: the tunnel is suspended or restarting.
func (c *Client) cancelInterruptedLx(ctx context.Context, cancel context.CancelFunc) {
	for {
		c.access.Lock()
		interrupted := (c.suspended || c.restarting) && ctx.Err() == nil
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
