//go:build with_quic

package masque

import "testing"

// Every credit an address may have left, every size a server may send.
func TestForcedDeafLeak(t *testing.T) {
	leaks := 0
	for credit := 0; credit <= 1452; credit += 3 {
		for size := 20; size <= 1200; size++ {
			c := &limitedConn{server: &detourServer{exits: map[string]bool{}}, peers: map[string]*limitedPeer{"x": {credit: credit, deaf: true}}}
			if packet, passes := c.limit(make([]byte, size), "x"); passes && len(packet) <= smallDatagramLx {
				leaks++
				if leaks < 12 {
					t.Errorf("credit %d: %d bytes leave as %d", credit, size, len(packet))
				}
			}
		}
	}
	t.Log(leaks, "leaks")
}
