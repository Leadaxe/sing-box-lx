package http

// lx: SPEC 199 — forgetting the versions a client fell back from, without
// touching its connections. Upstream's ResetConnections does both, and the
// masque tunnel client calls it after it has already woken its loop for a
// reconnect: that loop could still see HTTP/3 as broken and open the tunnel
// over HTTP/2 on a network where HTTP/3 works.

// ForgetVersionFailuresLx drops the marks that make the client skip HTTP/3
// or HTTP/2: the next tunnel or connection tries the configured order again.
func (c *Client) ForgetVersionFailuresLx() {
	c.http2Unsupported.Store(false)
	c.http2ExtendedConnectUnsupported.Store(false)
	if c.http3 != nil {
		c.clearHTTP3Broken()
		c.http3ExtendedConnectUnsupported.Store(false)
	}
}
