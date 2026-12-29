package masque

import (
	"strings"
	"testing"

	"github.com/sagernet/sing-box/option"
)

// TestLxMASQUECertificateSHA256Rejected — lx: SPEC 217. masque does not read the
// pin, so a config with it must not load.
func TestLxMASQUECertificateSHA256Rejected(t *testing.T) {
	t.Parallel()
	options := standardOptions("h3", "https://example.com/.well-known/masque/ip/*/*/")
	options.TLS = &option.OutboundTLSOptions{CertificateSHA256: [][]byte{make([]byte, 32)}}
	err := buildMASQUEOutbound(t, options)
	if err == nil || !strings.Contains(err.Error(), "`tls.certificate_sha256` is not supported") {
		t.Fatalf("expected the certificate_sha256 error, got %v", err)
	}
}
