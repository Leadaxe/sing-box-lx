//go:build with_utls

package tls

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	stdtls "crypto/tls"
	"encoding/base64"
	"io"
	"net"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 053 guards for `reality.client_version` — the version the REALITY
// ClientHello declares to the server's minClientVer / maxClientVer. Unset keeps
// 26.3.27; a malformed value is a load error, never a handshake-time surprise.

func lxRealityClientVersionOptions(version *string) option.OutboundTLSOptions {
	options := lxRealityOptions("chrome", "", false, false)
	options.Reality.ClientVersion = version
	return options
}

func lxStringPointer(value string) *string {
	return &value
}

// lxRealityDeclaredVersion builds the ClientHello and opens the sealed session
// id the way the REALITY server does: AES-GCM under the AuthKey, nonce =
// random[20:], additional data = the raw hello with the session id zeroed.
// Returns the first three plaintext bytes — the declared client version.
func lxRealityDeclaredVersion(t *testing.T, client *RealityClientConfig) [3]byte {
	t.Helper()
	conn, peer := net.Pipe()
	t.Cleanup(func() {
		conn.Close()
		peer.Close()
	})
	uConn, verifier, err := client.prepareClientHello(conn)
	require.NoError(t, err)
	hello := uConn.HandshakeState.Hello
	require.Len(t, hello.SessionId, 32)
	require.Equal(t, hello.SessionId, hello.Raw[39:71], "the sealed session id is what goes on the wire")
	additionalData := append([]byte(nil), hello.Raw...)
	copy(additionalData[39:71], make([]byte, 32))
	block, err := aes.NewCipher(verifier.authKey)
	require.NoError(t, err)
	aead, err := cipher.NewGCM(block)
	require.NoError(t, err)
	plainText, err := aead.Open(nil, hello.Random[20:], hello.SessionId, additionalData)
	require.NoError(t, err)
	var version [3]byte
	copy(version[:], plainText)
	return version
}

func TestLxRealityClientVersionOnWire(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value *string
		want  [3]byte
	}{
		{nil, [3]byte{26, 3, 27}},
		{lxStringPointer("0.0.0"), [3]byte{0, 0, 0}},
		{lxStringPointer("0.0.1"), [3]byte{0, 0, 1}},
		{lxStringPointer("1.8.1"), [3]byte{1, 8, 1}},
		{lxStringPointer("255.255.255"), [3]byte{255, 255, 255}},
	} {
		name := "unset"
		if tc.value != nil {
			name = *tc.value
		}
		t.Run(name, func(t *testing.T) {
			config, err := NewRealityClient(context.Background(), logger.NOP(), "www.example.com", lxRealityClientVersionOptions(tc.value))
			require.NoError(t, err)
			client := config.(*RealityClientConfig)
			require.Equal(t, tc.want, lxRealityDeclaredVersion(t, client))
			require.Equal(t, tc.want, lxRealityDeclaredVersion(t, client.Clone().(*RealityClientConfig)), "Clone() must carry the version")
		})
	}
}

func TestLxRealityClientVersionRejected(t *testing.T) {
	t.Parallel()
	for _, value := range []string{
		"", " ", "256.0.1", "1.2", "1.2.3.4", "1..2", ".1.2", "1.2.",
		" 1.2.3", "1.2.3 ", "1. 2.3", "+1.2.3", "-1.2.3", "1.+2.3",
		"01.2.3", "1.2.03", "00.0.0", "0x1.2.3", "a.b.c", "1.2.3a", "1_0.2.3",
		"1000.0.0", "1.2.3\n", "١.٢.٣",
	} {
		_, err := NewRealityClient(context.Background(), logger.NOP(), "www.example.com", lxRealityClientVersionOptions(lxStringPointer(value)))
		require.Error(t, err, "%q", value)
		require.Contains(t, err.Error(), "invalid reality client_version", "%q", value)
		require.Contains(t, err.Error(), "26.3.27", "%q: the message shows the expected form", value)
	}
}

// An explicit "client_version": "" in JSON is an error, not the default: the
// field is a pointer, so it is told apart from an absent key.
func TestLxRealityClientVersionJSON(t *testing.T) {
	t.Parallel()
	var absent, empty, set option.OutboundRealityOptions
	require.NoError(t, json.Unmarshal([]byte(`{"enabled":true}`), &absent))
	require.Nil(t, absent.ClientVersion)
	require.NoError(t, json.Unmarshal([]byte(`{"enabled":true,"client_version":""}`), &empty))
	require.NotNil(t, empty.ClientVersion)
	_, err := parseRealityClientVersion(empty.ClientVersion)
	require.ErrorContains(t, err, `invalid reality client_version: ""`)
	require.NoError(t, json.Unmarshal([]byte(`{"enabled":true,"client_version":"0.0.1"}`), &set))
	version, err := parseRealityClientVersion(set.ClientVersion)
	require.NoError(t, err)
	require.Equal(t, [3]byte{0, 0, 1}, version)
}

// The in-tree REALITY server (the utls fork carries XTLS/REALITY's version
// check) with minClientVer / maxClientVer bounds: the table from issue #88,
// replayed on loopback.
func TestLxRealityClientVersionAgainstServerBounds(t *testing.T) {
	target, err := stdtls.Listen("tcp", "127.0.0.1:0", &stdtls.Config{Certificates: []stdtls.Certificate{lxReleaseCert(t, "www.example.com")}})
	require.NoError(t, err)
	defer target.Close()
	go func() {
		for {
			conn, err := target.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _ = io.Copy(io.Discard, conn)
			}()
		}
	}()
	privateKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)

	startServer := func(minVer, maxVer []byte) string {
		serverConfig, err := NewRealityServer(context.Background(), logger.NOP(), option.InboundTLSOptions{
			Enabled:    true,
			ServerName: "www.example.com",
			Reality: &option.InboundRealityOptions{
				Enabled: true,
				Handshake: option.InboundRealityHandshakeOptions{
					ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: uint16(target.Addr().(*net.TCPAddr).Port)},
				},
				PrivateKey: base64.RawURLEncoding.EncodeToString(privateKey.Bytes()),
				ShortID:    badoption.Listable[string]{"0123abcd"},
			},
		})
		require.NoError(t, err)
		realityConfig := serverConfig.(*RealityServerConfig).config
		realityConfig.MinClientVer = minVer
		realityConfig.MaxClientVer = maxVer
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		t.Cleanup(func() { listener.Close() })
		go func() {
			for {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				go func() {
					tlsConn, err := ServerHandshake(context.Background(), conn, serverConfig)
					if err != nil {
						conn.Close()
						return
					}
					defer tlsConn.Close()
					_, _ = io.Copy(tlsConn, tlsConn)
				}()
			}
		}()
		return listener.Addr().String()
	}

	handshake := func(address string, version *string) error {
		options := lxRealityClientVersionOptions(version)
		options.Reality.PublicKey = base64.RawURLEncoding.EncodeToString(privateKey.PublicKey().Bytes())
		clientConfig, err := NewRealityClient(context.Background(), logger.NOP(), "www.example.com", options)
		require.NoError(t, err)
		tcpConn, err := net.Dial("tcp", address)
		require.NoError(t, err)
		defer tcpConn.Close()
		conn, err := ClientHandshake(context.Background(), tcpConn, clientConfig)
		if conn != nil {
			conn.Close()
		}
		return err
	}

	minDefault := startServer([]byte{26, 3, 27}, nil)
	bounded := startServer([]byte{0, 0, 1}, []byte{0, 0, 1})
	for _, tc := range []struct {
		name    string
		address string
		version *string
		pass    bool
	}{
		{"min 26.3.27, unset", minDefault, nil, true},
		{"min 26.3.27, 0.0.1", minDefault, lxStringPointer("0.0.1"), false},
		{"bounded 0.0.1, unset", bounded, nil, false},
		{"bounded 0.0.1, 0.0.1", bounded, lxStringPointer("0.0.1"), true},
		{"bounded 0.0.1, 0.0.0", bounded, lxStringPointer("0.0.0"), false},
		{"bounded 0.0.1, 0.0.2", bounded, lxStringPointer("0.0.2"), false},
	} {
		err := handshake(tc.address, tc.version)
		if tc.pass {
			require.NoError(t, err, tc.name)
		} else {
			// The server fell back to its dest: the client sees the dest's own
			// certificate. Here dest is self-signed, so the error is x509; with a
			// public dest it is "reality verification failed".
			require.ErrorContains(t, err, "certificate signed by unknown authority", tc.name)
		}
	}
}
