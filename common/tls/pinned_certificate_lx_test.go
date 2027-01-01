//go:build with_utls

package tls

import (
	"context"
	"crypto/sha256"
	stdtls "crypto/tls"
	"encoding/base64"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

// lxPinnedOptions reads the tls block from JSON, as a config gives it.
func lxPinnedOptions(t *testing.T, content string, uTLS bool) option.OutboundTLSOptions {
	t.Helper()
	var options option.OutboundTLSOptions
	require.NoError(t, json.Unmarshal([]byte(content), &options))
	if uTLS {
		options.UTLS = &option.OutboundUTLSOptions{Enabled: true, Fingerprint: "chrome"}
	}
	return options
}

// TestLxCertificateSHA256 — lx: SPEC 217. The std and the uTLS clients take the
// pin as a string or a list, do not check chain, name and expiry on a match,
// and refuse on a mismatch.
func TestLxCertificateSHA256(t *testing.T) {
	t.Parallel()
	privateKeyPEM, certificatePEM, err := GenerateCertificate(nil, nil, time.Now, "localhost", time.Now().Add(-time.Minute))
	require.NoError(t, err)
	expired, err := stdtls.X509KeyPair(certificatePEM, privateKeyPEM)
	require.NoError(t, err)
	serverConfig := &stdtls.Config{Certificates: []stdtls.Certificate{expired}}
	rightHash := sha256.Sum256(expired.Certificate[0])
	wrongHash := sha256.Sum256([]byte("not the certificate"))
	right := base64.StdEncoding.EncodeToString(rightHash[:])
	wrong := base64.StdEncoding.EncodeToString(wrongHash[:])
	for _, test := range []struct {
		name    string
		content string
		message string
	}{
		{"string", `{"enabled": true, "server_name": "localhost", "certificate_sha256": "` + right + `"}`, ""},
		{"list", `{"enabled": true, "server_name": "localhost", "certificate_sha256": ["` + wrong + `", "` + right + `"]}`, ""},
		{"other name", `{"enabled": true, "server_name": "other.invalid", "certificate_sha256": "` + right + `"}`, ""},
		{"disable_sni", `{"enabled": true, "server_name": "localhost", "disable_sni": true, "certificate_sha256": "` + right + `"}`, ""},
		{"disable_sni wrong", `{"enabled": true, "server_name": "localhost", "disable_sni": true, "certificate_sha256": "` + wrong + `"}`, "unrecognized peer certificate: sha256 " + right},
		{"disable_sni no pin", `{"enabled": true, "server_name": "localhost", "disable_sni": true}`, "certificate"},
		{"wrong", `{"enabled": true, "server_name": "localhost", "certificate_sha256": "` + wrong + `"}`, "unrecognized peer certificate: sha256 " + right},
		{"no pin", `{"enabled": true, "server_name": "localhost"}`, "certificate"},
	} {
		for _, uTLS := range []bool{false, true} {
			name := test.name + "/std"
			if uTLS {
				name = test.name + "/utls"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				err := dialPinnedTestServer(t, serverConfig, lxPinnedOptions(t, test.content, uTLS))
				if test.message == "" {
					require.NoError(t, err)
				} else {
					require.ErrorContains(t, err, test.message)
				}
			})
		}
	}
}

// TestLxCertificateSHA256LoadErrors — lx: SPEC 217. The field is refused at load
// where it conflicts or where it would not be checked.
func TestLxCertificateSHA256LoadErrors(t *testing.T) {
	t.Parallel()
	pin := base64.StdEncoding.EncodeToString(make([]byte, sha256.Size))
	for _, uTLS := range []bool{false, true} {
		for _, key := range []string{`"certificate": "x"`, `"certificate_path": "x.pem"`} {
			_, err := NewClientWithOptions(ClientOptions{
				Context: context.Background(),
				Logger:  logger.NOP(),
				Options: lxPinnedOptions(t, `{"enabled": true, "server_name": "localhost", "certificate_sha256": "`+pin+`", `+key+`}`, uTLS),
			})
			require.ErrorContains(t, err, "certificate_sha256 or certificate_public_key_sha256 is conflict with certificate or certificate_path")
		}
	}
	for _, engine := range []string{C.TLSEngineApple, C.TLSEngineWindows} {
		_, err := ValidateSystemTLSOptions(context.Background(), lxPinnedOptions(t, `{"enabled": true, "certificate_sha256": "`+pin+`"}`, false), engine)
		require.ErrorContains(t, err, "certificate_sha256 is unsupported in "+engine)
	}
}
