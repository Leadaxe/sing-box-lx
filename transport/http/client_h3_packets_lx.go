package http

// PacketsLx counts the QUIC packets of the HTTP/3 connection in use (lx: SPEC
// 221). Conn tells one connection from another.
type PacketsLx struct {
	Conn     any
	Sent     uint64
	Received uint64
}

// HTTP3PacketsLx is false without an open HTTP/3 connection.
func (c *Client) HTTP3PacketsLx() (PacketsLx, bool) {
	counter, isCounter := c.http3.(interface{ packetsLx() (PacketsLx, bool) })
	if !isCounter {
		return PacketsLx{}, false
	}
	return counter.packetsLx()
}
