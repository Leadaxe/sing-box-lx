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
	err := newBox(t, option.Options{Outbounds: []option.Outbound{{
		Type: C.TypeNaive,
		Tag:  "naive",
		Options: &option.NaiveOutboundOptions{
			ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 443},
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
				TLS: &option.OutboundTLSOptions{Enabled: true, CertificateSHA256: [][]byte{make([]byte, 32)}},
			},
		},
	}}})
	require.ErrorContains(t, err, "certificate_sha256 is not supported on naive outbound")
}
