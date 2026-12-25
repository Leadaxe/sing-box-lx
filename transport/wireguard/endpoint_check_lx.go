package wireguard

import (
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/wireguard-go/device"
)

// checkKeys refuses a key the device would refuse at the start — one of a
// wrong length — when the endpoint is built (SPEC 207), by the device's own
// parser.
func checkKeys(privateKeyHex string, peers []peerConfig) error {
	var privateKey device.NoisePrivateKey
	if err := privateKey.FromMaybeZeroHex(privateKeyHex); err != nil {
		return E.Cause(err, "parse private key")
	}
	for peerIndex, peer := range peers {
		var publicKey device.NoisePublicKey
		if err := publicKey.FromHex(peer.publicKeyHex); err != nil {
			return E.Cause(err, "parse public key for peer ", peerIndex)
		}
		if peer.preSharedKeyHex == "" {
			continue
		}
		var preSharedKey device.NoisePresharedKey
		if err := preSharedKey.FromHex(peer.preSharedKeyHex); err != nil {
			return E.Cause(err, "parse pre shared key for peer ", peerIndex)
		}
	}
	return nil
}
