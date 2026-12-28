// Copyright (c) 2022 NetBird GmbH & AUTHORS
// SPDX-License-Identifier: BSD-3-Clause

package clientcert

import (
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"

	E "github.com/sagernet/sing/common/exceptions"
)

const tpmKeyPEMType = "TSS2 PRIVATE KEY"

type Source = func() (identities []tls.Certificate, intermediates []*x509.Certificate, err error)

// ParseCertificates parses a PEM encoded certificate chain without a private key.
func ParseCertificates(certificatePEM []byte) (tls.Certificate, error) {
	var certificate tls.Certificate
	for {
		var block *pem.Block
		block, certificatePEM = pem.Decode(certificatePEM)
		if block == nil {
			break
		}
		if block.Type == "CERTIFICATE" {
			certificate.Certificate = append(certificate.Certificate, block.Bytes)
		}
	}
	if len(certificate.Certificate) == 0 {
		return tls.Certificate{}, E.New("no certificate found")
	}
	var err error
	certificate.Leaf, err = x509.ParseCertificate(certificate.Certificate[0])
	return certificate, err
}

// ParseKeyPair is tls.X509KeyPair with support for TPM 2.0 key files.
func ParseKeyPair(certificatePEM []byte, keyPEM []byte) (tls.Certificate, error) {
	for remaining := keyPEM; ; {
		var block *pem.Block
		block, remaining = pem.Decode(remaining)
		if block == nil {
			return tls.X509KeyPair(certificatePEM, keyPEM)
		}
		if block.Type != tpmKeyPEMType {
			continue
		}
		certificate, err := ParseCertificates(certificatePEM)
		if err != nil {
			return tls.Certificate{}, err
		}
		signer, err := parseTPMKey(block.Bytes)
		if err != nil {
			return tls.Certificate{}, E.Cause(err, "parse TPM key")
		}
		if !samePublicKey(signer.Public(), certificate.Leaf.PublicKey) {
			return tls.Certificate{}, E.New("private key does not match public key")
		}
		certificate.PrivateKey = signer
		return certificate, nil
	}
}

func samePublicKey(first crypto.PublicKey, second crypto.PublicKey) bool {
	comparable, isComparable := first.(interface{ Equal(crypto.PublicKey) bool })
	return isComparable && comparable.Equal(second)
}
