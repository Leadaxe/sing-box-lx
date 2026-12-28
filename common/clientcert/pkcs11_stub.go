//go:build !(linux && !android && with_pkcs11 && (386 || amd64 || arm || arm64 || loong64 || ppc64le || riscv64 || s390x))

package clientcert

import (
	"crypto/tls"

	E "github.com/sagernet/sing/common/exceptions"
)

func PKCS11(uri string, certificate func() (tls.Certificate, error)) (Source, error) {
	return nil, E.New("PKCS#11 is not included in this build, rebuild with -tags with_pkcs11 (only Linux is supported)")
}
