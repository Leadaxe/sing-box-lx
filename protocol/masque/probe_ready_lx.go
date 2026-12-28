package masque

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
)

var (
	_ adapter.EndpointUpWaiter         = (*ClientEndpoint)(nil)
	_ adapter.EndpointProgressReporter = (*ClientEndpoint)(nil)
)

// WaitEndpointUp implements adapter.EndpointUpWaiter (lx: SPEC 015). A tunnel
// asleep by lx.masque.idle_timeout is woken as by a dial.
func (c *ClientEndpoint) WaitEndpointUp(ctx context.Context) error {
	c.idleLx.waitBegin()
	defer c.idleLx.waitEnd()
	c.idleLx.wake()
	return c.client.WaitRetriesLx(ctx)
}

// EndpointProgress implements adapter.EndpointProgressReporter. HTTP/3 and HTTP/2 go to
// the same address, so it names both. A server given by name is not said to be silent:
// the name may still be resolving.
func (c *ClientEndpoint) EndpointProgress() string {
	if c.client.StatusLx().State != adapter.EndpointStateConnecting {
		return ""
	}
	switch {
	case c.client.SessionOpenLx():
		return "waiting for the tunnel addresses"
	case c.handshakeDetour != nil:
		return "waiting for the handshake through " + c.handshakeDetour.helper
	case !c.serverLx.IsValid():
		return ""
	case c.serverLx.IsDomain():
		return "still connecting to " + c.serverLx.String()
	default:
		return "no answer from " + c.serverLx.String()
	}
}

// wake wakes a tunnel its own timer has put to sleep, unless the reference
// manager wants it asleep.
func (i *idleLx) wake() {
	if i == nil {
		return
	}
	i.active()
	i.access.Lock()
	var woken bool
	if !i.held {
		woken, _ = i.useLocked()
	}
	i.access.Unlock()
	if woken {
		i.logger.Info("tunnel resumed by a measurement")
	}
}
