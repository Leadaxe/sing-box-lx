//go:build with_quic

package masque

import (
	"testing"
)

// lx: SPEC 199 — a network change forgets that HTTP/3 failed before the
// tunnel client reconnects: the endpoint that fell back to HTTP/2 tries
// HTTP/3 again on the new network.
func TestRestartSessionRetriesHTTP3(t *testing.T) {
	t.Parallel()
	stand := newMTUStand(t, 1280, 3)
	stand.dialer.udpBlocked.Store(true)
	stand.requireSession(t, "h2", 1280)
	stand.dialer.udpBlocked.Store(false)
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.requireSession(t, "h3", 1280)
}
