//go:build linux && !android

// Copyright (c) 2022 NetBird GmbH & AUTHORS
// SPDX-License-Identifier: BSD-3-Clause

package clientcert

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"math/big"

	E "github.com/sagernet/sing/common/exceptions"
)

type ecdsaSignature struct {
	R *big.Int
	S *big.Int
}

type signatureScheme int

const (
	schemeECDSASHA256 signatureScheme = iota
	schemeECDSASHA384
	schemeRSAPSSSHA256
)

func schemeFor(publicKey crypto.PublicKey, options crypto.SignerOpts) (signatureScheme, error) {
	switch publicKey.(type) {
	case *ecdsa.PublicKey:
		switch options.HashFunc() {
		case crypto.SHA256:
			return schemeECDSASHA256, nil
		case crypto.SHA384:
			return schemeECDSASHA384, nil
		}
	case *rsa.PublicKey:
		pssOptions, isPSS := options.(*rsa.PSSOptions)
		if isPSS && pssOptions.Hash == crypto.SHA256 && pssOptions.SaltLength == rsa.PSSSaltLengthEqualsHash {
			return schemeRSAPSSSHA256, nil
		}
	}
	return 0, E.New("unsupported signature scheme")
}
