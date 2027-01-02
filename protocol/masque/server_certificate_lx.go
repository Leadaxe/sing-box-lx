// lx: SPEC 230 — how the `standard` profile checks the certificate of the
// server. QUIC takes the TLS config as it is, past the shared TLS client, so
// the keys of the `tls` block that decide the check are applied here. The
// `cloudflare` profile checks the key of the endpoint and no certificate chain.
package masque

import (
	"context"
	stdtls "crypto/tls"
	"crypto/x509"
	"strings"

	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/service/filemanager"
)

// applyServerRootsLx puts `certificate` or `certificate_path` in place of the
// system store. These keys did nothing before SPEC 230, so a value that cannot
// be used keeps the system store with a warning, and the config still loads.
func applyServerRootsLx(ctx context.Context, logger interface {
	WarnContext(ctx context.Context, args ...any)
}, tlsConfig *stdtls.Config, pinned bool, tlsOptions *option.OutboundTLSOptions,
) {
	if len(tlsOptions.Certificate) == 0 && tlsOptions.CertificatePath == "" {
		return
	}
	if pinned {
		logger.WarnContext(ctx, "masque: `tls.certificate` and `tls.certificate_path` are ignored: the `cloudflare` profile checks the server by `public_key`")
		return
	}
	roots, err := serverRootsLx(ctx, tlsOptions)
	if err != nil {
		logger.WarnContext(ctx, "masque: the server is checked against the system store: ", err)
		return
	}
	tlsConfig.RootCAs = roots
}

func serverRootsLx(ctx context.Context, tlsOptions *option.OutboundTLSOptions) (*x509.CertPool, error) {
	source, certificate := "`tls.certificate`", []byte(strings.Join(tlsOptions.Certificate, "\n"))
	if len(tlsOptions.Certificate) == 0 {
		source = "`tls.certificate_path`"
		content, err := filemanager.ReadFile(ctx, tlsOptions.CertificatePath)
		if err != nil {
			return nil, E.Cause(err, "read ", source)
		}
		certificate = content
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(certificate) {
		return nil, E.New("no certificate in ", source)
	}
	return roots, nil
}

// verifyWithoutSNILx makes the check of a handshake that carries no SNI.
// crypto/tls takes the name to check from ServerName, which is what it would
// send, and refuses to start without one; the chain and serverName are checked
// here instead.
func verifyWithoutSNILx(tlsConfig *stdtls.Config, serverName string) {
	roots := tlsConfig.RootCAs
	tlsConfig.InsecureSkipVerify = true
	tlsConfig.VerifyConnection = func(state stdtls.ConnectionState) error {
		if len(state.PeerCertificates) == 0 {
			return E.New("masque: the server presented no certificate")
		}
		intermediates := x509.NewCertPool()
		for _, certificate := range state.PeerCertificates[1:] {
			intermediates.AddCert(certificate)
		}
		_, err := state.PeerCertificates[0].Verify(x509.VerifyOptions{
			DNSName:       serverName,
			Roots:         roots,
			Intermediates: intermediates,
		})
		return err
	}
}

// clientCertificateKeysLx names the client certificate keys that are set: the
// certificate masque presents is made from `private_key` on every `vhttp`.
func clientCertificateKeysLx(tlsOptions *option.OutboundTLSOptions) []string {
	return keysSetLx([]tlsKeyLx{
		{"`client_certificate`", len(tlsOptions.ClientCertificate) > 0},
		{"`client_certificate_path`", tlsOptions.ClientCertificatePath != ""},
		{"`client_key`", len(tlsOptions.ClientKey) > 0},
		{"`client_key_path`", tlsOptions.ClientKeyPath != ""},
	})
}

// h3IgnoredKeysLx names the keys that are set and that only the shared TLS
// client applies: HTTP/2 goes through it, QUIC does not.
func h3IgnoredKeysLx(tlsOptions *option.OutboundTLSOptions) []string {
	return keysSetLx([]tlsKeyLx{
		{"`certificate_public_key_sha256`", len(tlsOptions.CertificatePublicKeySHA256) > 0},
		{"`min_version`", tlsOptions.MinVersion != ""},
		{"`max_version`", tlsOptions.MaxVersion != ""},
		{"`cipher_suites`", len(tlsOptions.CipherSuites) > 0},
		{"`curve_preferences`", len(tlsOptions.CurvePreferences) > 0},
		{"`handshake_timeout`", tlsOptions.HandshakeTimeout != 0},
		{"`spoof`", tlsOptions.Spoof != ""},
	})
}

type tlsKeyLx struct {
	name string
	set  bool
}

func keysSetLx(keys []tlsKeyLx) []string {
	var names []string
	for _, key := range keys {
		if key.set {
			names = append(names, key.name)
		}
	}
	return names
}
