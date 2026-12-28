package masque

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
)

var _ adapter.EndpointUpWaiter = (*ClientEndpoint)(nil)

// WaitEndpointUp implements adapter.EndpointUpWaiter (lx: SPEC 015). A tunnel
// asleep by lx.masque.idle_timeout is woken as by a dial.
func (c *ClientEndpoint) WaitEndpointUp(ctx context.Context) error {
	c.idleLx.waitBegin()
	defer c.idleLx.waitEnd()
	c.idleLx.wake()
	return c.client.WaitRetriesLx(ctx)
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
