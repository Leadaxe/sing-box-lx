//go:build !linux || android

package clientcert

import (
	"crypto"

	E "github.com/sagernet/sing/common/exceptions"
)

func parseTPMKey(content []byte) (crypto.Signer, error) {
	return nil, E.New("TPM keys are only supported on Linux")
}
