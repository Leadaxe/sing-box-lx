package masque

// lx: SPEC 110 §15 — a connection through a masque-client endpoint without
// on_demand waits for a tunnel that is coming up instead of being refused at
// once. The rules G1–G10 are in §15 of
// SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md; the numbers below
// refer to them.

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"
)

// readyWaitTimeoutLx is how long a dial waits for the tunnel (G3): the wait of
// upstream's on_demand path and of the wake from the idle sleep.
var readyWaitTimeoutLx = C.TCPTimeout // a variable for the tests of the package

// postStartLx starts what the fork adds to the endpoint, right before the
// loop of the tunnel client.
func (c *ClientEndpoint) postStartLx(scope *adapter.Scope) {
	c.idleLx.start(scope)
	c.client.MarkStartedLx()
}

// waitReadyLx is waitReady behind the idle sleep and the wait for a tunnel
// that is coming up.
func (c *ClientEndpoint) waitReadyLx(ctx context.Context) error {
	if !urltest.IsMeasureLx(ctx) {
		c.client.CutPauseLx() // lx: SPEC 221
	}
	handled, err := c.idleLx.dial(ctx) // G7
	if handled {
		return err
	}
	if c.onDemand || urltest.IsMeasureLx(ctx) { // G1, G6
		return c.waitReady(ctx)
	}
	return c.waitUpLx(ctx)
}

// waitUpLx is G2–G5 and G8.
func (c *ClientEndpoint) waitUpLx(ctx context.Context) error {
	if c.client.UpLx() { // G2
		return nil
	}
	c.idleLx.waitBegin()
	waitCtx, cancel := context.WithTimeout(ctx, readyWaitTimeoutLx)
	down, cause, err := c.client.WaitUpLx(waitCtx)
	cancel()
	c.idleLx.waitEnd(err == nil && !down)
	switch {
	case down && cause != nil:
		// Text, not a wrapped error: the refusal is not the timeout the
		// attempt may have ended with.
		return E.New("endpoint is not ready yet: ", cause)
	case down:
		return E.New("endpoint is not ready yet")
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	default: // the bound of the wait, or the endpoint is closing
		return E.New("endpoint is not ready yet")
	}
}
