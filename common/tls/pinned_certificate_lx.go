package tls

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"slices"

	E "github.com/sagernet/sing/common/exceptions"
)

// VerifyPinnedCertificate is upstream's function of the 1.15 line
// (da47aa9483, there in std_client.go), carried here as is. lx: SPEC 217.
// Remove this file when the base has it.
func VerifyPinnedCertificate(certificateHashes [][]byte, publicKeyHashes [][]byte, rawCerts [][]byte) error {
	if len(rawCerts) == 0 {
		return E.New("missing peer certificate")
	}
	certificateHash := sha256.Sum256(rawCerts[0])
	if slices.ContainsFunc(certificateHashes, func(value []byte) bool { return bytes.Equal(value, certificateHash[:]) }) {
		return nil
	}
	leafCertificate, err := x509.ParseCertificate(rawCerts[0])
	if err != nil {
		return E.Cause(err, "parse leaf certificate")
	}
	publicKeyBytes, err := x509.MarshalPKIXPublicKey(leafCertificate.PublicKey)
	if err != nil {
		return E.Cause(err, "marshal public key")
	}
	publicKeyHash := sha256.Sum256(publicKeyBytes)
	if slices.ContainsFunc(publicKeyHashes, func(value []byte) bool { return bytes.Equal(value, publicKeyHash[:]) }) {
		return nil
	}
	return E.New("unrecognized peer certificate: sha256 ", base64.StdEncoding.EncodeToString(certificateHash[:]),
		", public key sha256 ", base64.StdEncoding.EncodeToString(publicKeyHash[:]))
}
