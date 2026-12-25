package wireguard

import (
	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/wireguard-go/device"
)

// SPEC 207 — the parameters the device reads at its start are checked when the
// endpoint is built, by the device's own parsers.

// checkDeviceConfig returns the error the start of the device would end with as
// err, which refuses the endpoint. A lazy endpoint never stopped the start of
// the core, so there it is configErr: the endpoint is built and stays dead. A
// check of the config refuses both.
func checkDeviceConfig(options EndpointOptions, awgLines string, privateKeyHex string, peers []peerConfig) (configErr error, err error) {
	err = checkAWGLines(options.AmneziaWG, awgLines)
	if err == nil {
		err = checkKeys(privateKeyHex, peers)
	}
	if err != nil && options.LazyDevice && !adapter.IsConfigCheck(options.Context) {
		return err, nil
	}
	return nil, err
}

// ConfigError is the reason a lazy endpoint can never come up, or nil.
func (e *Endpoint) ConfigError() error {
	return e.configErr
}

// checkKeys refuses a key of a wrong length.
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
