//go:build with_utls && with_naive_outbound

// lx: SPECS/TASKS/217-CERTIFICATE_SHA256_114
//
// naive checks the certificate inside Chromium's network stack and cannot apply
// a pin of ours: a config with one must not load.
package initerr

import (
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

func TestNaiveCertificateSHA256Rejected_LX(t *testing.T) {
	pin := [][]byte{make([]byte, 32)}
	for name, tlsOptions := range map[string]option.OutboundTLSOptions{
		"certificate_sha256":            {Enabled: true, CertificateSHA256: pin},
		"certificate_public_key_sha256": {Enabled: true, CertificatePublicKeySHA256: pin},
	} {
		t.Run(name, func(t *testing.T) {
			err := newBox(t, option.Options{Outbounds: []option.Outbound{{
				Type: C.TypeNaive,
				Tag:  "naive",
				Options: &option.NaiveOutboundOptions{
					ServerOptions:               option.ServerOptions{Server: "127.0.0.1", ServerPort: 443},
					OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: &tlsOptions},
				},
			}}})
			require.ErrorContains(t, err, name+" is not supported on naive outbound")
		})
	}
}
