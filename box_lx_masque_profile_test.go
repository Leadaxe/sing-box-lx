package box

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	stdjson "encoding/json"
	"testing"

	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 110 — `profile: cloudflare` of masque-client in the pre-pass. The
// names start with TestApplyLXOptions: lx-ci picks the tests of this package
// by name.

func warpProfileKeys(t *testing.T) (privateKey string, publicKey string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	privateDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(privateDER), base64.StdEncoding.EncodeToString(publicDER)
}

func warpProfileNode(privateKey, publicKey, extra string) string {
	return `{"type": "masque-client", "tag": "warp", "server": "162.159.198.2", "server_port": 443, "profile": "cloudflare",
		"private_key": "` + privateKey + `", "public_key": "` + publicKey + `",
		"address": ["172.16.0.2/32", "2001:db8::2/128"], "mtu": 1280` + extra + `}`
}

// The rest of the pre-pass sees upstream keys, the caller's options stay as
// written, and the changes give the effective node except for the secrets.
func TestApplyLXOptionsMASQUEProfile(t *testing.T) {
	privateKey, publicKey := warpProfileKeys(t)
	run := runPrePass(t, `{
		"outbounds": [
			{"type": "direct", "tag": "direct"},
			{"type": "hysteria2", "tag": "hy2", "server": "1.2.3.4", "server_port": 443, "password": "x",
			 "tls": {"enabled": true, "server_name": "a.example"}, "detour": "warp"}
		],
		"endpoints": [
			`+warpProfileNode(privateKey, publicKey, "")+`,
			{"type": "masque-client", "tag": "own", "server": "a.example", "server_port": 443, "tls": {"enabled": true}}
		]
	}`)
	warp := endpointOptions[option.MASQUEClientEndpointOptions](t, run.options, "warp")
	require.Zero(t, warp.MASQUEClientLXOptions)
	require.Equal(t, "cf-connect-ip", warp.Protocol)
	require.NotEmpty(t, warp.TLS.ClientKey)
	info, covered := sniffGuardNodeInfo("masque-client", warp)
	require.True(t, covered)
	require.True(t, info.SNIMismatch, "lx.sniff_guard recognises WARP")
	require.EqualValues(t, 1252, outboundOptions[option.Hysteria2OutboundOptions](t, run.options, "hy2").InitialPacketSize, "mtu_align sees the tunnel")
	require.Empty(t, run.effective.Changes("own"))
	require.Contains(t, run.original, `"profile": "cloudflare"`)

	content, err := run.effective.Content()
	require.NoError(t, err)
	effective := decodeNodes(t, content)["warp"]
	effectiveTLS := effective["tls"].(map[string]any)
	require.Contains(t, effectiveTLS, "client_key")
	delete(effectiveTLS, "client_key")
	delete(effectiveTLS, "client_certificate")
	applied := normalize(t, decodeNodes(t, run.original)["warp"]).(map[string]any)
	data, err := stdjson.Marshal(run.effective.Changes("warp"))
	require.NoError(t, err)
	require.NotContains(t, string(data), privateKey)
	require.NotContains(t, string(data), "BEGIN")
	var changes []option.LXConfigChange
	require.NoError(t, stdjson.Unmarshal(data, &changes))
	option.ApplyLXConfigChanges(applied, changes)
	require.Equal(t, normalize(t, effective), normalize(t, applied))
}

// The chain rewrite works on the node as written: what it sets is explicit
// for the profile.
func TestApplyLXOptionsMASQUEProfileUnderChain(t *testing.T) {
	privateKey, publicKey := warpProfileKeys(t)
	run := runPrePass(t, `{
		"outbounds": [
			{"type": "direct", "tag": "direct"},
			{"type": "selector", "tag": "entry", "outbounds": ["direct"]},
			{"type": "chain", "tag": "c", "outbounds": ["entry", "warp"], "rewrite": {"masque-client": {"tls": {"server_name": "s.example"}}}}
		],
		"endpoints": [`+warpProfileNode(privateKey, publicKey, "")+`]
	}`)
	warp := endpointOptions[option.MASQUEClientEndpointOptions](t, run.options, "warp")
	require.Equal(t, "c#0", warp.Detour)
	require.Equal(t, "s.example", warp.TLS.ServerName)
	require.Equal(t, "cf-connect-ip", warp.Protocol)
	require.NotEmpty(t, warp.TLS.ClientCertificate)
}
