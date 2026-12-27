package wireguard

// lx: SPEC 210 — bringing the device down ends the dial of its detour socket.
//
// The device closes its bind under the lock every sender holds while it sends, and
// a sender without a socket is dialing one: Close, which would cancel the dial, is
// not reached before the dial has run out, and each sender in the queue may dial
// once more. So the dial is ended first.

// stopDial ends the dial in progress and refuses new ones until the next Open.
func (c *ClientBind) stopDial() {
	c.stopped.Store(true)
	if cancel := c.dialCancel.Load(); cancel != nil {
		(*cancel)()
	}
}

// stopDetourDial comes before every Down and BindUpdate of the device.
func (e *Endpoint) stopDetourDial() {
	if bind := e.clientBind.Load(); bind != nil {
		bind.stopDial()
	}
}
