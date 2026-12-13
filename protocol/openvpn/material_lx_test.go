package openvpn

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func testPEMPair(t *testing.T) (string, string) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "t"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	return certPEM, keyPEM
}

func pemLines(text string, lineEnd string) []string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for i := range lines {
		lines[i] += lineEnd
	}
	return lines
}

func TestJoinInlineMaterial_CRLineEndsLoad(t *testing.T) {
	certPEM, keyPEM := testPEMPair(t)
	cases := []struct {
		name string
		cert []string
		key  []string
	}{
		{"array of lines each ending in CR", pemLines(certPEM, "\r"), pemLines(keyPEM, "\r")},
		{"one string with CRLF", []string{strings.ReplaceAll(certPEM, "\n", "\r\n")}, []string{strings.ReplaceAll(keyPEM, "\n", "\r\n")}},
		{"one string with bare CR", []string{strings.ReplaceAll(certPEM, "\n", "\r")}, []string{strings.ReplaceAll(keyPEM, "\n", "\r")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := tls.X509KeyPair([]byte(strings.Join(c.cert, "\n")), []byte(strings.Join(c.key, "\n")))
			if c.name != "one string with CRLF" {
				require.Error(t, err, "plain join should fail on this input, or the test does not cover the bug")
			}
			cert, err := materialSource("tls.client_certificate", c.cert, "")
			require.NoError(t, err)
			key, err := materialSource("tls.client_key", c.key, "")
			require.NoError(t, err)
			_, err = tls.X509KeyPair(cert.Content, key.Content)
			require.NoError(t, err)
		})
	}
}

func TestJoinInlineMaterial_UnchangedWithoutCR(t *testing.T) {
	certPEM, _ := testPEMPair(t)
	lines := pemLines(certPEM, "")
	require.Equal(t, strings.Join(lines, "\n"), string(joinInlineMaterial(lines)))
	require.Equal(t, certPEM, string(joinInlineMaterial([]string{certPEM})))
}

func TestMaterialSource_PathNotRead(t *testing.T) {
	material, err := materialSource("tls.client_certificate", nil, "/nonexistent/client.crt")
	require.NoError(t, err)
	require.Equal(t, "/nonexistent/client.crt", material.Path)
	require.Empty(t, material.Content)
}
