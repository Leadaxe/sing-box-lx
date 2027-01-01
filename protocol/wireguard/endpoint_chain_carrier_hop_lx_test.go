//go:build with_lx_chain

package wireguard_test

import "testing"

// The way of `inner` is a hop of an outbound `chain`, not `outer` itself.
func TestWGChain_lowerLosesHandshakeInChain(t *testing.T) {
	relays := &chainRelays{chain: true}
	newWGChainTo(t, "", "10.90.0.1", relays).losesHandshake(relays, 3)
}
