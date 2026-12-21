package http

// lx: SPEC 197 — a tunnel client that found HTTP/3 set up but unusable opens
// its next tunnels below HTTP/3. Unlike the mark of a failed HTTP/3 setup this
// one does not expire: whoever set it clears it.

// AvoidHTTP3Lx makes OpenTunnel skip HTTP/3 and closes the HTTP/3 connection.
func (c *Client) AvoidHTTP3Lx() {
	c.avoidHTTP3Lx.Store(true)
	if c.http3 != nil {
		// HTTP/3 did not fail: the journal line of the next tunnel must not
		// repeat an error of the past.
		c.http3FailureLx.err.Store(nil)
		c.http3.ResetConnection()
	}
}

// AllowHTTP3Lx takes AvoidHTTP3Lx back.
func (c *Client) AllowHTTP3Lx() {
	c.avoidHTTP3Lx.Store(false)
}
