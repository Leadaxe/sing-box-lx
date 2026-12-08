//go:build with_utls

package tls

// lx:begin SPEC 122 tests — what the upstream wrapper does for a uTLS connection
// must reach the wire through lxUTLSConn: the ALPS filter and the ECH rejection
// error.

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	stdtls "crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"

	utls "github.com/metacubex/utls"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/cryptobyte"
)

const (
	lxExtensionALPN    = 16
	lxExtensionALPS    = 17513
	lxExtensionALPSNew = 17613
)

// lxFirstRecord reads the first TLS record the client writes and hangs up.
func lxFirstRecord(conn net.Conn) []byte {
	defer conn.Close()
	header := make([]byte, 5)
	_, err := io.ReadFull(conn, header)
	if err != nil {
		return nil
	}
	payload := make([]byte, binary.BigEndian.Uint16(header[3:]))
	_, err = io.ReadFull(conn, payload)
	if err != nil {
		return nil
	}
	return payload
}

// lxHelloExtensions parses the extensions of a marshalled ClientHello.
func lxHelloExtensions(t *testing.T, raw []byte) map[uint16][]byte {
	t.Helper()
	require.Greater(t, len(raw), 4+2+32+1)
	p := raw[4+2+32:]
	p = p[1+int(p[0]):]
	p = p[2+int(binary.BigEndian.Uint16(p)):]
	p = p[1+int(p[0]):]
	p = p[2 : 2+int(binary.BigEndian.Uint16(p))]
	extensions := make(map[uint16][]byte)
	for len(p) >= 4 {
		id := binary.BigEndian.Uint16(p)
		length := int(binary.BigEndian.Uint16(p[2:]))
		extensions[id] = p[4 : 4+length]
		p = p[4+length:]
	}
	return extensions
}

func lxProtocolList(t *testing.T, body []byte) []string {
	t.Helper()
	require.GreaterOrEqual(t, len(body), 2)
	p := body[2 : 2+int(binary.BigEndian.Uint16(body))]
	var protocols []string
	for len(p) > 0 {
		n := int(p[0])
		protocols = append(protocols, string(p[1:1+n]))
		p = p[1+n:]
	}
	return protocols
}

// The ClientHello on the wire offers application settings only for a protocol
// it offers in ALPN (upstream ac752224f). Before, lxUTLSConn overrode the ALPN
// alone and a Chrome hello with ALPN http/1.1 still carried ALPS for h2.
func TestLxUTLSALPSFollowsALPNOnWire(t *testing.T) {
	for _, c := range []struct {
		name       string
		id         utls.ClientHelloID
		nextProtos []string
		alpn       []string
		alps       []string
	}{
		{"chrome-http1", utls.HelloChrome_Auto, []string{"http/1.1"}, []string{"http/1.1"}, nil},
		{"chrome120-http1", utls.HelloChrome_120, []string{"http/1.1"}, []string{"http/1.1"}, nil},
		{"chrome-h2-http1", utls.HelloChrome_Auto, []string{"h2", "http/1.1"}, []string{"h2", "http/1.1"}, []string{"h2"}},
		{"chrome120-h2", utls.HelloChrome_120, []string{"h2"}, []string{"h2"}, []string{"h2"}},
		{"chrome-preset", utls.HelloChrome_Auto, nil, []string{"h2", "http/1.1"}, []string{"h2"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			client, server := lxReleasePair(t)
			record := make(chan []byte, 1)
			go func() { record <- lxFirstRecord(server) }()
			conn := lxReleaseClient(client, c.id, c.nextProtos)
			defer conn.Close()
			require.Error(t, conn.HandshakeContext(context.Background()))

			extensions := lxHelloExtensions(t, <-record)
			require.Equal(t, c.alpn, lxProtocolList(t, extensions[lxExtensionALPN]))
			var alps []string
			for _, id := range []uint16{lxExtensionALPS, lxExtensionALPSNew} {
				if body, loaded := extensions[id]; loaded {
					alps = append(alps, lxProtocolList(t, body)...)
				}
			}
			require.Equal(t, c.alps, alps)
		})
	}
}

// lxECHConfig is one ECHConfig (draft-ietf-tls-esni, version 0xfe0d) for an
// X25519 key, and the private key it belongs to.
func lxECHConfig(t *testing.T, id uint8, publicName string) (config []byte, privateKey []byte) {
	t.Helper()
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	var builder cryptobyte.Builder
	builder.AddUint16(0xfe0d)
	builder.AddUint16LengthPrefixed(func(contents *cryptobyte.Builder) {
		contents.AddUint8(id)
		contents.AddUint16(0x0020) // DHKEM(X25519, HKDF-SHA256)
		contents.AddUint16LengthPrefixed(func(b *cryptobyte.Builder) { b.AddBytes(key.PublicKey().Bytes()) })
		contents.AddUint16LengthPrefixed(func(b *cryptobyte.Builder) {
			b.AddUint16(0x0001) // HKDF-SHA256
			b.AddUint16(0x0001) // AES-128-GCM
		})
		contents.AddUint8(uint8(len(publicName)))
		contents.AddUint8LengthPrefixed(func(b *cryptobyte.Builder) { b.AddBytes([]byte(publicName)) })
		contents.AddUint16(0) // extensions
	})
	config, err = builder.Bytes()
	require.NoError(t, err)
	return config, key.Bytes()
}

func lxECHConfigList(t *testing.T, config []byte) []byte {
	t.Helper()
	var builder cryptobyte.Builder
	builder.AddUint16LengthPrefixed(func(b *cryptobyte.Builder) { b.AddBytes(config) })
	list, err := builder.Bytes()
	require.NoError(t, err)
	return list
}

// A server that cannot open the client's ECH answers with its own retry
// configs. The handshake error must be crypto/tls's ECHRejectionError with that
// list: the dialer's retry reads this type (upstream 0cdfc45e2). Before,
// lxUTLSConn returned the uTLS error as is and the retry never ran.
func TestLxUTLSECHRejectionCarriesRetryConfigs(t *testing.T) {
	const publicName = "public.example.com"
	certificate := lxReleaseCert(t, publicName)
	leaf, err := x509.ParseCertificate(certificate.Certificate[0])
	require.NoError(t, err)
	roots := x509.NewCertPool()
	roots.AddCert(leaf)

	staleConfig, _ := lxECHConfig(t, 1, publicName)
	serverConfig, serverKey := lxECHConfig(t, 2, publicName)

	client, server := lxReleasePair(t)
	go func() {
		tlsServer := stdtls.Server(server, &stdtls.Config{
			Certificates: []stdtls.Certificate{certificate},
			MinVersion:   stdtls.VersionTLS13,
			EncryptedClientHelloKeys: []stdtls.EncryptedClientHelloKey{{
				Config:      serverConfig,
				PrivateKey:  serverKey,
				SendAsRetry: true,
			}},
		})
		defer tlsServer.Close()
		_ = tlsServer.Handshake()
	}()

	conn := newLXUTLSConn(utls.UClient(client, &utls.Config{
		// The fork verifies the certificate of a rejecting server against
		// ServerName, not the public name, so the two are the same here.
		ServerName:                     publicName,
		RootCAs:                        roots,
		MinVersion:                     utls.VersionTLS13,
		EncryptedClientHelloConfigList: lxECHConfigList(t, staleConfig),
	}, utls.HelloChrome_Auto), nil)
	defer conn.Close()

	err = conn.HandshakeContext(context.Background())
	var rejection *stdtls.ECHRejectionError
	require.True(t, errors.As(err, &rejection), "handshake error: %v", err)
	require.Equal(t, lxECHConfigList(t, serverConfig), rejection.RetryConfigList)
}

// lx:end SPEC 122 tests
