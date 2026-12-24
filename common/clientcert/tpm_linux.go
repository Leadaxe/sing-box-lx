//go:build !android

// Copyright (c) 2022 NetBird GmbH & AUTHORS
// SPDX-License-Identifier: BSD-3-Clause

package clientcert

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"encoding/asn1"
	"io"
	"math"

	E "github.com/sagernet/sing/common/exceptions"

	"github.com/google/go-tpm/legacy/tpm2"
	"github.com/google/go-tpm/tpmutil"
)

var tpmLoadableKeyOID = asn1.ObjectIdentifier{2, 23, 133, 10, 1, 3}

// tpmStorageRootTemplate derives the parent of keys which are wrapped by a hierarchy, and must
// match the primary key created by tpm2-openssl and tpm2-tss-engine.
var tpmStorageRootTemplate = tpm2.Public{
	Type:       tpm2.AlgECC,
	NameAlg:    tpm2.AlgSHA256,
	Attributes: tpm2.FlagStorageDefault | tpm2.FlagNoDA,
	ECCParameters: &tpm2.ECCParams{
		Symmetric: &tpm2.SymScheme{Alg: tpm2.AlgAES, KeyBits: 128, Mode: tpm2.AlgCFB},
		Sign:      &tpm2.SigScheme{Alg: tpm2.AlgNull},
		CurveID:   tpm2.CurveNISTP256,
	},
}

// tpmKeyFile is TPMKey of draft-bottomley-tpm2-keys. EmptyAuth is not decoded as a boolean
// because OpenSSL encodes true as 0x01, which is invalid in DER.
type tpmKeyFile struct {
	Type       asn1.ObjectIdentifier
	EmptyAuth  asn1.RawValue   `asn1:"optional,explicit,tag:0"`
	Policy     []asn1.RawValue `asn1:"optional,explicit,tag:1"`
	Secret     []byte          `asn1:"optional,explicit,tag:2"`
	AuthPolicy []asn1.RawValue `asn1:"optional,explicit,tag:3"`
	Parent     int64
	PublicKey  []byte
	PrivateKey []byte
}

type tpmSigner struct {
	parent    tpmutil.Handle
	public    []byte
	private   []byte
	publicKey crypto.PublicKey
}

func parseTPMKey(content []byte) (crypto.Signer, error) {
	var file tpmKeyFile
	remaining, err := asn1.Unmarshal(content, &file)
	if err != nil {
		return nil, err
	}
	switch {
	case len(remaining) > 0:
		return nil, E.New("trailing data")
	case !file.Type.Equal(tpmLoadableKeyOID):
		return nil, E.New("unsupported key type: ", file.Type.String())
	case len(file.Policy) > 0 || len(file.AuthPolicy) > 0 || len(file.Secret) > 0:
		return nil, E.New("keys with a policy or a secret are not supported")
	case !isEmptyAuth(file.EmptyAuth):
		return nil, E.New("keys with an authorization value are not supported")
	case file.Parent < 0 || file.Parent > math.MaxUint32:
		return nil, E.New("invalid parent: ", file.Parent)
	}
	public, err := unwrapSizedBuffer(file.PublicKey)
	if err != nil {
		return nil, E.Cause(err, "decode public area")
	}
	private, err := unwrapSizedBuffer(file.PrivateKey)
	if err != nil {
		return nil, E.Cause(err, "decode private area")
	}
	publicArea, err := tpm2.DecodePublic(public)
	if err != nil {
		return nil, E.Cause(err, "decode public area")
	}
	publicKey, err := publicArea.Key()
	if err != nil {
		return nil, E.Cause(err, "decode public key")
	}
	return &tpmSigner{
		parent:    tpmutil.Handle(file.Parent),
		public:    public,
		private:   private,
		publicKey: publicKey,
	}, nil
}

func isEmptyAuth(value asn1.RawValue) bool {
	var boolean asn1.RawValue
	_, err := asn1.Unmarshal(value.Bytes, &boolean)
	return err == nil && boolean.Tag == asn1.TagBoolean && len(boolean.Bytes) == 1 && boolean.Bytes[0] != 0
}

func unwrapSizedBuffer(content []byte) ([]byte, error) {
	var buffer tpmutil.U16Bytes
	_, err := tpmutil.Unpack(content, &buffer)
	return buffer, err
}

func (s *tpmSigner) Public() crypto.PublicKey {
	return s.publicKey
}

func (s *tpmSigner) Sign(_ io.Reader, digest []byte, options crypto.SignerOpts) ([]byte, error) {
	scheme, err := schemeFor(s.publicKey, options)
	if err != nil {
		return nil, err
	}
	device, err := openTPM()
	if err != nil {
		return nil, E.Cause(err, "open TPM")
	}
	defer device.Close()
	parent := s.parent
	if parent>>24 != tpmutil.Handle(tpm2.HandleTypePersistent) {
		parent, _, err = tpm2.CreatePrimary(device, parent, tpm2.PCRSelection{}, "", "", tpmStorageRootTemplate)
		if err != nil {
			return nil, E.Cause(err, "create TPM primary key")
		}
		defer tpm2.FlushContext(device, parent)
	}
	key, _, err := tpm2.Load(device, parent, "", s.public, s.private)
	if err != nil {
		return nil, E.Cause(err, "load TPM key")
	}
	defer tpm2.FlushContext(device, key)
	signatureScheme := &tpm2.SigScheme{Alg: tpm2.AlgECDSA, Hash: tpm2.AlgSHA256}
	switch scheme {
	case schemeECDSASHA384:
		signatureScheme.Hash = tpm2.AlgSHA384
	case schemeRSAPSSSHA256:
		signatureScheme.Alg = tpm2.AlgRSAPSS
	}
	signature, err := tpm2.Sign(device, key, "", digest, nil, signatureScheme)
	if err != nil {
		return nil, E.Cause(err, "sign with TPM")
	}
	switch s.publicKey.(type) {
	case *ecdsa.PublicKey:
		if signature.ECC != nil {
			return asn1.Marshal(ecdsaSignature{signature.ECC.R, signature.ECC.S})
		}
	case *rsa.PublicKey:
		if signature.RSA != nil {
			return signature.RSA.Signature, nil
		}
	}
	return nil, E.New("unexpected TPM signature algorithm")
}

func openTPM() (io.ReadWriteCloser, error) {
	device, err := tpmutil.OpenTPM("/dev/tpmrm0")
	if err == nil {
		return device, nil
	}
	device, rawErr := tpmutil.OpenTPM("/dev/tpm0")
	if rawErr == nil {
		return device, nil
	}
	return nil, E.Errors(err, rawErr)
}
