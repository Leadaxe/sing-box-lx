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
	c.idleLx.wake()
	err := c.client.WaitRetriesLx(ctx)
	c.idleLx.waitEnd(err == nil)
	return err
}

// EndpointProgress implements adapter.EndpointProgressReporter. HTTP/3 and HTTP/2 go to
// the same address, so it names both. A server given by name is not said to be silent:
// the name may still be resolving.
func (c *ClientEndpoint) EndpointProgress() string {
	if c.client.StatusLx().State != adapter.EndpointStateConnecting {
		return ""
	}
	if c.client.SessionOpenLx() {
		return "waiting for the tunnel addresses"
	}
	if !c.serverLx.IsValid() {
		return ""
	}
	// Either end of the path may be the silent one: both are named.
	server := c.serverLx.String()
	if c.handshakeDetour != nil {
		return "waiting for the handshake with " + server + " through " + c.handshakeDetour.helper
	}
	if detour := c.Dependencies(); len(detour) > 0 {
		server += " through " + detour[0]
	}
	if c.serverLx.IsDomain() {
		return "still connecting to " + server
	}
	return "no answer from " + server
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
