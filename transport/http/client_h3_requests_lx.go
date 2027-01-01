//go:build with_quic

package http

// lx: SPEC 196 — a QUIC connection carries at most http3MaxRequestsLx
// requests; the next one opens a new connection. An HTTP/3 datagram starts
// with the quarter stream ID of its request, the request number on the
// connection, as a varint: 1 byte below 64, 2 bytes below 16384, 4 bytes
// above. Kept below 16384, the header never takes more than 2 bytes, so the
// MTU limit of a masque-client tunnel over HTTP/3 always fits.

const http3MaxRequestsLx = 16384

// takeRequestLx counts a request about to be opened on the connection, or
// reports that the connection has carried all it may. Called under the client
// lock.
func (c *http3Conn) takeRequestLx() bool {
	if c.requests >= http3MaxRequestsLx {
		return false
	}
	c.requests++
	return true
}

// packetsLx is for HTTP3PacketsLx (lx: SPEC 221).
func (c *http3ClientImpl) packetsLx() (PacketsLx, bool) {
	c.access.Lock()
	conn := c.conn
	c.access.Unlock()
	if conn == nil {
		return PacketsLx{}, false
	}
	stats := conn.quicConn.ConnectionStats()
	return PacketsLx{Conn: conn.quicConn, Sent: stats.PacketsSent, Received: stats.PacketsReceived}, true
}
