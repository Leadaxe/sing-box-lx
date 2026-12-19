package option

// lx: SPEC 110 — the short form of a Cloudflare WARP node on the masque-client
// endpoint: `profile: cloudflare` with the keys of the WARP registration. It is
// expanded into the upstream keys before the box creates anything
// (applyLXOptions), so nothing below the pre-pass knows about the profile.

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"

	E "github.com/sagernet/sing/common/exceptions"
)

// MASQUEProfileCloudflare is the only value of `profile` of masque-client.
const MASQUEProfileCloudflare = "cloudflare"

// MASQUEClientLXOptions is the fork's part of the masque-client endpoint,
// embedded into its upstream options.
type MASQUEClientLXOptions struct {
	// Profile fills in what Cloudflare WARP needs and the config leaves unset.
	// Empty means no profile: upstream behaviour.
	Profile string `json:"profile,omitempty" enum:"cloudflare"`
	// PrivateKey is the WARP registration key (base64 of the DER EC private
	// key): the self-signed client certificate is issued from it at load.
	PrivateKey string `json:"private_key,omitempty"`
	// PublicKey is the key of the WARP server (base64 of the DER PKIX public
	// key): the server is authenticated by it.
	PublicKey string `json:"public_key,omitempty"`
}

// ParseMASQUEPrivateKey parses `private_key` of a WARP node: base64 of the DER
// EC private key. Shared with the masque outbound.
func ParseMASQUEPrivateKey(content string) (*ecdsa.PrivateKey, error) {
	der, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		return nil, err
	}
	return x509.ParseECPrivateKey(der)
}

// ParseMASQUEPublicKey parses `public_key` of a WARP node: base64 of the DER
// PKIX public key. Shared with the masque outbound.
func ParseMASQUEPublicKey(content string) (*ecdsa.PublicKey, error) {
	der, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		return nil, err
	}
	publicKey, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	ecPublicKey, isEC := publicKey.(*ecdsa.PublicKey)
	if !isEC {
		return nil, E.New("public_key is not an ECDSA key")
	}
	return ecPublicKey, nil
}
