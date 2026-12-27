//go:build with_quic

package http

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"io"
	"math/big"
	"net"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-quic"
	aTLS "github.com/sagernet/sing/common/tls"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 204 — the certificate of the server is judged as the config says and
// never refused, the one of the client is not there.
func TestRehearsalTLS(t *testing.T) {
	t.Parallel()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(time.Hour), DNSNames: []string{"example.com"}}
	content, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	certificate, err := x509.ParseCertificate(content)
	require.NoError(t, err)
	known := x509.NewCertPool()
	known.AddCert(certificate)
	for name, test := range map[string]struct {
		roots    *x509.CertPool
		insecure bool
		pin      error
		isWrong  bool
	}{
		"known":       {roots: known},
		"unknown":     {roots: x509.NewCertPool(), isWrong: true},
		"insecure":    {roots: x509.NewCertPool(), insecure: true},
		"another pin": {insecure: true, pin: x509.ErrUnsupportedAlgorithm, isWrong: true},
	} {
		var wrong error
		config := rehearsalTLSLx(&tls.Config{
			ServerName: "example.com", RootCAs: test.roots, InsecureSkipVerify: test.insecure,
			Certificates: []tls.Certificate{{Certificate: [][]byte{content}, PrivateKey: key}},
			VerifyPeerCertificate: func(certificates [][]byte, _ [][]*x509.Certificate) error {
				require.Equal(t, [][]byte{content}, certificates)
				return test.pin
			},
		}, &wrong)
		require.Empty(t, config.Certificates)
		require.NoError(t, config.VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{certificate}}))
		require.Equal(t, test.isWrong, wrong != nil, "%s: %v", name, wrong)
	}
}

type rehearsalECHConfig struct {
	aTLS.Config
	rehearsalDialer
}

type rehearsalDialer interface{ qtls.Config }

type rehearsalSTDConfig struct {
	aTLS.Config
	err error
}

func (c rehearsalSTDConfig) STDConfig() (*tls.Config, error) {
	return &tls.Config{ServerName: "example.com", NextProtos: []string{"h3"}}, c.err
}

type unwritableConn struct{ net.Conn }

func (unwritableConn) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// Nothing has left the socket: it comes back as it was.
func TestRehearsalNotMade(t *testing.T) {
	t.Parallel()
	peer, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer peer.Close()
	socket, err := net.Dial("udp4", peer.LocalAddr().String())
	require.NoError(t, err)
	defer socket.Close()
	conn := unwritableConn{socket}
	for name, config := range map[string]aTLS.Config{
		"ECH":       rehearsalECHConfig{},
		"no config": rehearsalSTDConfig{err: io.ErrNoProgress},
		"no route":  rehearsalSTDConfig{},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		line, certificateErr, err := (&http3ClientImpl{tlsConfig: config, quicConfig: &quic.Config{}}).rehearseLx(ctx, conn)
		cancel()
		require.ErrorIs(t, err, ErrNotRehearsedLx, name)
		require.NoError(t, certificateErr, name)
		require.Equal(t, net.Conn(conn), line, name)
	}
}
