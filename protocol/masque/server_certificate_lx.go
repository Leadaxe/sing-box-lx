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
