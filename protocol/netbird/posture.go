//go:build with_netbird

package netbird

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"os"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/clientcert"
	"github.com/sagernet/sing-box/common/process"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-netbird"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/service/filemanager"
)

func (e *Endpoint) setPosture(host *netbird.Host) {
	if C.IsLinux && !C.IsAndroid || C.IsDarwin && !C.IsIos || C.IsWindows {
		host.RunningProcesses = func(_ context.Context, paths []string) ([]string, error) {
			return process.FindRunning(paths)
		}
	}
	host.ClientCertificates = e.certificates
}

func newPostureCertificates(ctx context.Context, options []option.NetBirdPostureCertificateOptions) ([]clientcert.Source, error) {
	sources := make([]clientcert.Source, 0, len(options))
	for index, certificateOptions := range options {
		source, err := newPostureCertificate(ctx, certificateOptions)
		if err != nil {
			return nil, E.Cause(err, "initialize posture_certificates[", index, "]")
		}
		sources = append(sources, source)
	}
	return sources, nil
}

func newPostureCertificate(ctx context.Context, options option.NetBirdPostureCertificateOptions) (clientcert.Source, error) {
	if len(options.Certificate) > 0 && options.CertificatePath != "" {
		return nil, E.New("`certificate` conflicts with `certificate_path`")
	}
	if len(options.Key) > 0 && options.KeyPath != "" {
		return nil, E.New("`key` conflicts with `key_path`")
	}
	hasCertificate := len(options.Certificate) > 0 || options.CertificatePath != ""
	hasKey := len(options.Key) > 0 || options.KeyPath != ""
	if options.PKCS11URI != "" {
		if hasKey {
			return nil, E.New("`pkcs11_uri` conflicts with `key` and `key_path`")
		}
		err := adapter.CheckSecurityFeature(ctx, "NetBird `posture_certificates.pkcs11_uri`")
		if err != nil {
			return nil, err
		}
		if !hasCertificate {
			return clientcert.PKCS11(options.PKCS11URI, nil)
		}
		loadCertificate := func() (tls.Certificate, error) {
			certificate, err := readMaterial(ctx, options.Certificate, options.CertificatePath)
			if err != nil {
				return tls.Certificate{}, E.Cause(err, "read certificate")
			}
			return clientcert.ParseCertificates(certificate)
		}
		_, err = loadCertificate()
		if err != nil {
			return nil, err
		}
		return clientcert.PKCS11(options.PKCS11URI, loadCertificate)
	}
	if !hasCertificate {
		return nil, E.New("missing certificate")
	}
	source := func() ([]tls.Certificate, []*x509.Certificate, error) {
		certificate, err := readMaterial(ctx, options.Certificate, options.CertificatePath)
		if err != nil {
			return nil, nil, E.Cause(err, "read certificate")
		}
		key := certificate
		if hasKey {
			key, err = readMaterial(ctx, options.Key, options.KeyPath)
			if err != nil {
				return nil, nil, E.Cause(err, "read key")
			}
		}
		identity, err := clientcert.ParseKeyPair(certificate, key)
		if err != nil {
			return nil, nil, E.Cause(err, "parse key pair")
		}
		return []tls.Certificate{identity}, nil, nil
	}
	_, _, err := source()
	if err != nil {
		return nil, err
	}
	return source, nil
}

func readMaterial(ctx context.Context, content []string, path string) ([]byte, error) {
	if len(content) > 0 {
		return []byte(strings.Join(content, "\n")), nil
	}
	return filemanager.ReadFile(ctx, filemanager.BasePath(ctx, os.ExpandEnv(path)))
}
