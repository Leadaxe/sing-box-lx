//go:build !android && with_pkcs11 && (386 || amd64 || arm || arm64 || loong64 || ppc64le || riscv64 || s390x)

// Copyright (c) 2022 NetBird GmbH & AUTHORS
// SPDX-License-Identifier: BSD-3-Clause

package clientcert

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/asn1"
	"io"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	E "github.com/sagernet/sing/common/exceptions"

	"github.com/ebitengine/purego"
)

const (
	pkcs11DefaultModule = "p11-kit-proxy.so"

	ckfOSLockingOK   = 0x2
	ckfSerialSession = 0x4
	ckuUser          = 0x1

	ckoCertificate = 0x1
	ckoPublicKey   = 0x2
	ckoPrivateKey  = 0x3
	ckkRSA         = 0x0
	ckkEC          = 0x3

	ckaClass          = 0x0
	ckaValue          = 0x11
	ckaKeyType        = 0x100
	ckaID             = 0x102
	ckaModulus        = 0x120
	ckaPublicExponent = 0x122
	ckaECParams       = 0x180
	ckaECPoint        = 0x181

	ckmRSAPKCSPSS = 0xd
	ckmSHA256     = 0x250
	ckmECDSA      = 0x1041
	ckgMGF1SHA256 = 0x2

	ckrPINIncorrect               = 0xa0
	ckrPINLocked                  = 0xa4
	ckrUserAlreadyLoggedIn        = 0x100
	ckrCryptokiAlreadyInitialized = 0x191

	pkcs11MaxValueLen = 1024 * 1024
)

type pkcs11Error uintptr

func (e pkcs11Error) Error() string {
	return "PKCS#11 error 0x" + strconv.FormatUint(uint64(e), 16)
}

func pkcs11Result(result uintptr) error {
	if result != 0 {
		return pkcs11Error(result)
	}
	return nil
}

type pkcs11Attribute struct {
	attributeType uintptr
	value         unsafe.Pointer
	valueLen      uintptr
}

type pkcs11Mechanism struct {
	mechanism    uintptr
	parameter    unsafe.Pointer
	parameterLen uintptr
}

type pkcs11PSSParameters struct {
	hash    uintptr
	mgf     uintptr
	saltLen uintptr
}

type pkcs11InitializeArguments struct {
	mutexFunctions [4]uintptr
	flags          uintptr
	reserved       uintptr
}

type pkcs11TokenInfo struct {
	label        [32]byte
	manufacturer [32]byte
	model        [16]byte
	serialNumber [16]byte
	numbers      [11]uintptr
	versions     [4]byte
	time         [16]byte
}

type pkcs11FunctionList struct {
	version   [unsafe.Sizeof(uintptr(0))]byte
	functions [68]uintptr
}

type pkcs11Module struct {
	initialize        func(arguments *pkcs11InitializeArguments) uintptr
	getSlotList       func(tokenPresent byte, slots *uintptr, count *uintptr) uintptr
	getTokenInfo      func(slot uintptr, info *pkcs11TokenInfo) uintptr
	openSession       func(slot uintptr, flags uintptr, application uintptr, notify uintptr, session *uintptr) uintptr
	closeSession      func(session uintptr) uintptr
	login             func(session uintptr, userType uintptr, pin *byte, pinLen uintptr) uintptr
	logout            func(session uintptr) uintptr
	getAttributeValue func(session uintptr, object uintptr, attributes *pkcs11Attribute, count uintptr) uintptr
	findObjectsInit   func(session uintptr, attributes *pkcs11Attribute, count uintptr) uintptr
	findObjects       func(session uintptr, objects *uintptr, maxCount uintptr, count *uintptr) uintptr
	findObjectsFinal  func(session uintptr) uintptr
	signInit          func(session uintptr, mechanism *pkcs11Mechanism, key uintptr) uintptr
	sign              func(session uintptr, data *byte, dataLen uintptr, signature *byte, signatureLen *uintptr) uintptr
}

var (
	// The login state is shared by all sessions of a process, so sessions never overlap.
	pkcs11Access  sync.Mutex
	pkcs11Modules = make(map[string]*pkcs11Module)
)

func loadPKCS11Module(path string) (*pkcs11Module, error) {
	module := pkcs11Modules[path]
	if module != nil {
		return module, nil
	}
	library, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, E.Cause(err, "load PKCS#11 module")
	}
	symbol, err := purego.Dlsym(library, "C_GetFunctionList")
	if err != nil {
		purego.Dlclose(library)
		return nil, E.Cause(err, "load PKCS#11 module")
	}
	var (
		getFunctionList func(functionList **pkcs11FunctionList) uintptr
		functionList    *pkcs11FunctionList
	)
	purego.RegisterFunc(&getFunctionList, symbol)
	err = pkcs11Result(getFunctionList(&functionList))
	if err == nil && (functionList == nil || functionList.version[0] < 2) {
		err = E.New("unsupported PKCS#11 version")
	}
	if err != nil {
		purego.Dlclose(library)
		return nil, E.Cause(err, "load PKCS#11 module")
	}
	module = new(pkcs11Module)
	for index, function := range map[int]any{
		0:  &module.initialize,
		4:  &module.getSlotList,
		6:  &module.getTokenInfo,
		12: &module.openSession,
		13: &module.closeSession,
		18: &module.login,
		19: &module.logout,
		24: &module.getAttributeValue,
		26: &module.findObjectsInit,
		27: &module.findObjects,
		28: &module.findObjectsFinal,
		42: &module.signInit,
		43: &module.sign,
	} {
		purego.RegisterFunc(function, functionList.functions[index])
	}
	result := module.initialize(&pkcs11InitializeArguments{flags: ckfOSLockingOK})
	if result != 0 && result != ckrCryptokiAlreadyInitialized {
		purego.Dlclose(library)
		return nil, E.Cause(pkcs11Error(result), "initialize PKCS#11 module")
	}
	pkcs11Modules[path] = module
	return module, nil
}

type pkcs11Token struct {
	label       string
	modulePath  string
	pin         *string
	pinSource   string
	pinRejected bool
	certificate func() (tls.Certificate, error)
}

// PKCS11 returns the certificates of the token selected by an RFC 7512 URI, or only the one
// returned by certificate, if not nil, with its private key on the token.
func PKCS11(uri string, certificate func() (tls.Certificate, error)) (Source, error) {
	token := &pkcs11Token{modulePath: pkcs11DefaultModule, certificate: certificate}
	content, isPKCS11 := strings.CutPrefix(uri, "pkcs11:")
	if !isPKCS11 {
		return nil, E.New("missing scheme `pkcs11:`")
	}
	path, query, _ := strings.Cut(content, "?")
	err := rangeURIAttributes(path, ";", func(name string, value string) error {
		if name != "token" {
			return E.New("unsupported attribute: ", name)
		}
		token.label = value
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = rangeURIAttributes(query, "&", func(name string, value string) error {
		switch name {
		case "module-path":
			if !filepath.IsAbs(value) {
				return E.New("module-path is not absolute: ", value)
			}
			token.modulePath = value
		case "module-name":
			token.modulePath = "lib" + filepath.Base(value) + ".so"
		case "pin-value":
			token.pin = &value
		case "pin-source":
			token.pinSource = strings.TrimPrefix(value, "file:")
			if !filepath.IsAbs(token.pinSource) {
				return E.New("pin-source is not an absolute path: ", value)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if token.label == "" && (token.pin != nil || token.pinSource != "") {
		// Otherwise the PIN would be sent to whichever token is listed first, which may lock it.
		return nil, E.New("missing token for the PIN")
	}
	return token.load, nil
}

func rangeURIAttributes(content string, separator string, block func(name string, value string) error) error {
	if content == "" {
		return nil
	}
	for attribute := range strings.SplitSeq(content, separator) {
		name, value, _ := strings.Cut(attribute, "=")
		value, err := url.PathUnescape(value)
		if err != nil {
			return err
		}
		err = block(name, value)
		if err != nil {
			return err
		}
	}
	return nil
}

func (t *pkcs11Token) load() ([]tls.Certificate, []*x509.Certificate, error) {
	var identities []tls.Certificate
	var intermediates []*x509.Certificate
	err := t.withSession(func(session *pkcs11Session) error {
		if t.certificate != nil {
			identity, err := t.pairCertificate(session)
			if err != nil {
				return err
			}
			identities = []tls.Certificate{identity}
			return nil
		}
		objects, err := session.findObjects(ckoCertificate, nil)
		if err != nil {
			return E.Cause(err, "find certificates")
		}
		for _, object := range objects {
			content, err := session.attribute(object, ckaValue)
			if err != nil {
				return E.Cause(err, "read certificate")
			}
			certificate, err := x509.ParseCertificate(content)
			if err != nil {
				continue
			}
			intermediates = append(intermediates, certificate)
			keyID, err := session.attribute(object, ckaID)
			if err != nil || len(keyID) == 0 {
				continue
			}
			keys, err := session.findObjects(ckoPrivateKey, keyID)
			if err != nil {
				return E.Cause(err, "find private key")
			}
			if len(keys) > 0 {
				identities = append(identities, t.newIdentity([][]byte{certificate.Raw}, certificate, keyID))
			}
		}
		return nil
	})
	return identities, intermediates, err
}

func (t *pkcs11Token) newIdentity(chain [][]byte, certificate *x509.Certificate, keyID []byte) tls.Certificate {
	return tls.Certificate{
		Certificate: chain,
		PrivateKey:  &pkcs11Signer{t, certificate, keyID},
		Leaf:        certificate,
	}
}

func (t *pkcs11Token) pairCertificate(session *pkcs11Session) (tls.Certificate, error) {
	certificate, err := t.certificate()
	if err != nil {
		return tls.Certificate{}, err
	}
	objects, err := session.findObjects(ckoPublicKey, nil)
	if err != nil {
		return tls.Certificate{}, E.Cause(err, "find public keys")
	}
	for _, object := range objects {
		keyID, err := session.attribute(object, ckaID)
		if err != nil || len(keyID) == 0 {
			continue
		}
		publicKey, err := session.publicKey(object)
		if err != nil {
			continue
		}
		if samePublicKey(publicKey, certificate.Leaf.PublicKey) {
			return t.newIdentity(certificate.Certificate, certificate.Leaf, keyID), nil
		}
	}
	return tls.Certificate{}, E.New("no private key found for the certificate")
}

func (t *pkcs11Token) withSession(block func(session *pkcs11Session) error) error {
	pkcs11Access.Lock()
	defer pkcs11Access.Unlock()
	module, err := loadPKCS11Module(t.modulePath)
	if err != nil {
		return err
	}
	slot, err := t.findSlot(module)
	if err != nil {
		return err
	}
	session := &pkcs11Session{module: module}
	err = pkcs11Result(module.openSession(slot, ckfSerialSession, 0, 0, &session.handle))
	if err != nil {
		return E.Cause(err, "open PKCS#11 session")
	}
	defer module.closeSession(session.handle)
	pin := t.pin
	if pin == nil && t.pinSource != "" {
		content, err := os.ReadFile(t.pinSource)
		if err != nil {
			return E.Cause(err, "read PIN")
		}
		pin = new(strings.TrimRight(string(content), "\r\n"))
	}
	if pin != nil {
		if t.pinRejected {
			return E.New("the PIN was rejected by the PKCS#11 token")
		}
		pinContent := append([]byte(*pin), 0)
		result := module.login(session.handle, ckuUser, &pinContent[0], uintptr(len(*pin)))
		if result != 0 && result != ckrUserAlreadyLoggedIn {
			// Every rejected attempt counts towards locking the token.
			t.pinRejected = result >= ckrPINIncorrect && result <= ckrPINLocked
			return E.Cause(pkcs11Error(result), "login to PKCS#11 token")
		}
		defer module.logout(session.handle)
	}
	return block(session)
}

func (t *pkcs11Token) findSlot(module *pkcs11Module) (uintptr, error) {
	var count uintptr
	err := pkcs11Result(module.getSlotList(1, nil, &count))
	if err != nil {
		return 0, E.Cause(err, "list PKCS#11 tokens")
	}
	if count > 0 {
		slots := make([]uintptr, count)
		err = pkcs11Result(module.getSlotList(1, &slots[0], &count))
		if err != nil {
			return 0, E.Cause(err, "list PKCS#11 tokens")
		}
		for _, slot := range slots[:count] {
			var info pkcs11TokenInfo
			if module.getTokenInfo(slot, &info) == 0 && (t.label == "" || strings.TrimRight(string(info.label[:]), " \x00") == t.label) {
				return slot, nil
			}
		}
	}
	return 0, E.New("PKCS#11 token not found: ", t.label)
}

type pkcs11Session struct {
	module *pkcs11Module
	handle uintptr
}

func (s *pkcs11Session) findObjects(class uintptr, id []byte) ([]uintptr, error) {
	var pinner runtime.Pinner
	defer pinner.Unpin()
	pinner.Pin(&class)
	attributes := []pkcs11Attribute{{ckaClass, unsafe.Pointer(&class), unsafe.Sizeof(class)}}
	if len(id) > 0 {
		pinner.Pin(&id[0])
		attributes = append(attributes, pkcs11Attribute{ckaID, unsafe.Pointer(&id[0]), uintptr(len(id))})
	}
	err := pkcs11Result(s.module.findObjectsInit(s.handle, &attributes[0], uintptr(len(attributes))))
	if err != nil {
		return nil, err
	}
	defer s.module.findObjectsFinal(s.handle)
	var objects []uintptr
	for {
		var (
			batch [32]uintptr
			count uintptr
		)
		err = pkcs11Result(s.module.findObjects(s.handle, &batch[0], uintptr(len(batch)), &count))
		if err != nil {
			return nil, err
		}
		if count == 0 {
			return objects, nil
		}
		objects = append(objects, batch[:min(count, uintptr(len(batch)))]...)
	}
}

func (s *pkcs11Session) attribute(object uintptr, attributeType uintptr) ([]byte, error) {
	attribute := pkcs11Attribute{attributeType: attributeType}
	err := pkcs11Result(s.module.getAttributeValue(s.handle, object, &attribute, 1))
	if err != nil {
		return nil, err
	}
	if attribute.valueLen == 0 {
		return nil, nil
	}
	if attribute.valueLen > pkcs11MaxValueLen {
		return nil, E.New("invalid attribute length")
	}
	value := make([]byte, attribute.valueLen)
	var pinner runtime.Pinner
	defer pinner.Unpin()
	pinner.Pin(&value[0])
	attribute.value = unsafe.Pointer(&value[0])
	err = pkcs11Result(s.module.getAttributeValue(s.handle, object, &attribute, 1))
	if err != nil {
		return nil, err
	}
	return value[:min(attribute.valueLen, uintptr(len(value)))], nil
}

func (s *pkcs11Session) publicKey(object uintptr) (crypto.PublicKey, error) {
	keyType, err := s.attribute(object, ckaKeyType)
	if err != nil {
		return nil, err
	}
	if len(keyType) != int(unsafe.Sizeof(uintptr(0))) {
		return nil, E.New("invalid key type")
	}
	switch *(*uintptr)(unsafe.Pointer(&keyType[0])) {
	case ckkRSA:
		modulus, err := s.attribute(object, ckaModulus)
		if err != nil {
			return nil, err
		}
		exponent, err := s.attribute(object, ckaPublicExponent)
		if err != nil {
			return nil, err
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(modulus), E: int(new(big.Int).SetBytes(exponent).Int64())}, nil
	case ckkEC:
		parameters, err := s.attribute(object, ckaECParams)
		if err != nil {
			return nil, err
		}
		point, err := s.attribute(object, ckaECPoint)
		if err != nil {
			return nil, err
		}
		var (
			curveOID asn1.ObjectIdentifier
			curve    elliptic.Curve
		)
		_, err = asn1.Unmarshal(parameters, &curveOID)
		if err != nil {
			return nil, err
		}
		switch curveOID.String() {
		case "1.2.840.10045.3.1.7":
			curve = elliptic.P256()
		case "1.3.132.0.34":
			curve = elliptic.P384()
		default:
			return nil, E.New("unsupported curve: ", curveOID.String())
		}
		// Some modules omit the required DER wrapper.
		if len(point) != 1+2*((curve.Params().BitSize+7)/8) {
			_, err = asn1.Unmarshal(point, &point)
			if err != nil {
				return nil, err
			}
		}
		return ecdsa.ParseUncompressedPublicKey(curve, point)
	default:
		return nil, E.New("unsupported key type")
	}
}

type pkcs11Signer struct {
	token       *pkcs11Token
	certificate *x509.Certificate
	keyID       []byte
}

func (s *pkcs11Signer) Public() crypto.PublicKey {
	return s.certificate.PublicKey
}

func (s *pkcs11Signer) Sign(_ io.Reader, digest []byte, options crypto.SignerOpts) (signature []byte, err error) {
	scheme, err := schemeFor(s.certificate.PublicKey, options)
	if err != nil {
		return nil, err
	}
	var pinner runtime.Pinner
	defer pinner.Unpin()
	mechanism := &pkcs11Mechanism{mechanism: ckmECDSA}
	if scheme == schemeRSAPSSSHA256 {
		parameters := &pkcs11PSSParameters{hash: ckmSHA256, mgf: ckgMGF1SHA256, saltLen: sha256.Size}
		pinner.Pin(parameters)
		mechanism = &pkcs11Mechanism{ckmRSAPKCSPSS, unsafe.Pointer(parameters), unsafe.Sizeof(*parameters)}
	}
	err = s.token.withSession(func(session *pkcs11Session) error {
		keys, err := session.findObjects(ckoPrivateKey, s.keyID)
		if err != nil {
			return E.Cause(err, "find private key")
		}
		if len(keys) == 0 {
			return E.New("private key not found")
		}
		err = pkcs11Result(session.module.signInit(session.handle, mechanism, keys[0]))
		if err != nil {
			return E.Cause(err, "sign with PKCS#11 token")
		}
		// Large enough for RSA-16384.
		signature = make([]byte, 2048)
		signatureLen := uintptr(len(signature))
		err = pkcs11Result(session.module.sign(session.handle, &digest[0], uintptr(len(digest)), &signature[0], &signatureLen))
		if err != nil {
			return E.Cause(err, "sign with PKCS#11 token")
		}
		signature = bytes.Clone(signature[:min(signatureLen, uintptr(len(signature)))])
		return nil
	})
	if err != nil || scheme == schemeRSAPSSSHA256 {
		return signature, err
	}
	if len(signature) == 0 || len(signature)%2 != 0 {
		return nil, E.New("invalid ECDSA signature length: ", len(signature))
	}
	half := len(signature) / 2
	return asn1.Marshal(ecdsaSignature{new(big.Int).SetBytes(signature[:half]), new(big.Int).SetBytes(signature[half:])})
}
