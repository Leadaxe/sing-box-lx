package option_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	stdtls "crypto/tls"
	"crypto/x509"
	"encoding/base64"
	stdjson "encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/schema"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badoption"

	"github.com/stretchr/testify/require"
)

type warpKeys struct {
	private     *ecdsa.PrivateKey
	privateKey  string
	publicKey   string
	fingerprint string
}

// newWARPKeys returns one generated key in both roles.
func newWARPKeys(t *testing.T) warpKeys {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	privateDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	fingerprint := sha256.Sum256(publicDER)
	return warpKeys{
		private:     key,
		privateKey:  base64.StdEncoding.EncodeToString(privateDER),
		publicKey:   base64.StdEncoding.EncodeToString(publicDER),
		fingerprint: base64.StdEncoding.EncodeToString(fingerprint[:]),
	}
}

// node is the approved short form; extra goes before the closing brace.
func (k warpKeys) node(extra string) string {
	return `{"server": "162.159.198.2", "server_port": 443, "profile": "cloudflare",
		"private_key": "` + k.privateKey + `", "public_key": "` + k.publicKey + `",
		"address": ["172.16.0.2/32", "2001:db8::2/128"], "mtu": 1280` + extra + `}`
}

func decodeMASQUEClient(t *testing.T, content string) *option.MASQUEClientEndpointOptions {
	t.Helper()
	var options option.MASQUEClientEndpointOptions
	require.NoError(t, json.UnmarshalContext(context.Background(), []byte(content), &options), content)
	return &options
}

func expandMASQUEClient(t *testing.T, content string) (*option.MASQUEClientEndpointOptions, []option.LXConfigChange) {
	t.Helper()
	expanded, changes, err := decodeMASQUEClient(t, content).ExpandLXProfile()
	require.NoError(t, err)
	require.NotNil(t, expanded)
	return expanded, changes
}

// The short form gives the options of the node written with upstream keys in
// full; the same set as the samples of SPEC 110 §13, which
// TestMASQUEClientProfileEqualsSPECSamples holds to it.
func TestMASQUEClientProfileEqualsUpstreamKeys(t *testing.T) {
	keys := newWARPKeys(t)
	expanded, _ := expandMASQUEClient(t, keys.node(""))

	certificate, clientKey := expanded.TLS.ClientCertificate, expanded.TLS.ClientKey
	expanded.TLS.ClientCertificate = badoption.Listable[string]{"CERTIFICATE"}
	expanded.TLS.ClientKey = badoption.Listable[string]{"KEY"}
	expanded.WARP = false // not a key of the node
	require.Equal(t, decodeMASQUEClient(t, `{
		"server": "162.159.198.2", "server_port": 443,
		"tls": {
			"enabled": true, "server_name": "www.cloudflare.com",
			"client_certificate": ["CERTIFICATE"], "client_key": ["KEY"],
			"certificate_public_key_sha256": ["`+keys.fingerprint+`"]
		},
		"headers": { "Host": "cloudflareaccess.com", "Cf-Connect-Proto": "cf-connect-ip", "Pq-Enabled": "false" },
		"protocol": "cf-connect-ip",
		"disable_capsule_context_id": true,
		"http2_connect_mode": "plain",
		"address": ["172.16.0.2/32", "2001:db8::2/128"],
		"mtu": 1280,
		"keep_alive_period": "30s"
	}`), expanded)

	pair, err := stdtls.X509KeyPair([]byte(strings.Join(certificate, "\n")), []byte(strings.Join(clientKey, "\n")))
	require.NoError(t, err)
	require.Len(t, pair.Certificate, 1)
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	require.NoError(t, err)
	require.True(t, keys.private.PublicKey.Equal(leaf.PublicKey))
	require.NoError(t, leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature))
	require.Zero(t, leaf.SerialNumber.Cmp(big.NewInt(1)))
	require.Equal(t, 10*365*24*time.Hour, leaf.NotAfter.Sub(leaf.NotBefore))
	require.WithinDuration(t, time.Now(), leaf.NotBefore, time.Minute)
}

// specSamples returns the two JSON samples of SPEC 110 §13, the short form
// and the node with upstream keys in full, without type and tag.
func specSamples(t *testing.T, path string) (short map[string]any, full map[string]any) {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	_, section, found := strings.Cut(string(content), "\n## 13. ")
	require.True(t, found, "%s: no §13", path)
	section, _, _ = strings.Cut(section, "\n## ")
	var samples []map[string]any
	for _, block := range strings.Split(section, "```json\n")[1:] {
		block, _, found = strings.Cut(block, "```")
		require.True(t, found, "%s: an unclosed json block in §13", path)
		var sample map[string]any
		require.NoError(t, stdjson.Unmarshal([]byte(block), &sample), "%s: %s", path, block)
		delete(sample, "type")
		delete(sample, "tag")
		samples = append(samples, sample)
	}
	require.Len(t, samples, 2, "%s: §13 has the short form and the full node", path)
	return samples[0], samples[1]
}

// The samples of SPEC 110 §13 in both languages: the short form expands into
// the full node. The placeholders of the secrets and of the IPv6 address are
// replaced by their keys, not by their text, which is translated.
func TestMASQUEClientProfileEqualsSPECSamples(t *testing.T) {
	keys := newWARPKeys(t)
	address := []any{"172.16.0.2/32", "2001:db8::2/128"}
	encode := func(sample map[string]any) string {
		content, err := stdjson.Marshal(sample)
		require.NoError(t, err)
		return string(content)
	}
	for _, path := range []string{
		"../SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md",
		"../SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md",
	} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			short, full := specSamples(t, path)
			require.Contains(t, short, "private_key", path)
			require.Contains(t, short, "public_key", path)
			short["private_key"], short["public_key"], short["address"] = keys.privateKey, keys.publicKey, address
			tlsOptions, isObject := full["tls"].(map[string]any)
			require.True(t, isObject, "%s: the full node has a tls object", path)
			for _, key := range []string{"client_certificate", "client_key", "certificate_public_key_sha256"} {
				require.Contains(t, tlsOptions, key, path)
			}
			tlsOptions["client_certificate"], tlsOptions["client_key"] = []any{"CERTIFICATE"}, []any{"KEY"}
			tlsOptions["certificate_public_key_sha256"] = []any{keys.fingerprint}
			full["address"] = address

			expanded, _ := expandMASQUEClient(t, encode(short))
			expanded.TLS.ClientCertificate = badoption.Listable[string]{"CERTIFICATE"}
			expanded.TLS.ClientKey = badoption.Listable[string]{"KEY"}
			expanded.MTUByProfile, expanded.WARP = false, false // not keys of the node
			require.Equal(t, decodeMASQUEClient(t, encode(full)), expanded, path)
		})
	}
}

// The profile leaves the HTTP version to upstream; of the options of the HTTP
// version it sets the keepalive alone.
func TestMASQUEClientProfileLeavesUpstreamDefaults(t *testing.T) {
	expanded, changes := expandMASQUEClient(t, newWARPKeys(t).node(""))
	require.Zero(t, expanded.Version)
	require.False(t, expanded.DisableVersionFallback)
	require.Zero(t, expanded.HTTP2Options)
	require.Equal(t, option.QUICOptions{HTTP2Options: option.HTTP2Options{KeepAlivePeriod: badoption.Duration(30 * time.Second)}}, expanded.HTTP3Options)
	for _, change := range changes {
		require.NotEqual(t, "version", change.Field)
	}
}

// SPEC 196: the profile fills in mtu 1300 over HTTP/3 and HTTP/2; any written
// value stays, 1280 included.
func TestMASQUEClientProfileMTU(t *testing.T) {
	keys := newWARPKeys(t)
	for _, version := range []string{"", `, "version": 3`, `, "version": 2`} {
		for written, want := range map[string]uint32{"": 1300, `, "mtu": 1280`: 1280, `, "mtu": 1300`: 1300, `, "mtu": 1440`: 1440} {
			t.Run(written+version, func(t *testing.T) {
				expanded, changes := expandMASQUEClient(t, strings.Replace(keys.node(version), `, "mtu": 1280`, written, 1))
				require.Equal(t, want, expanded.MTU)
				require.Equal(t, written == "", expanded.MTUByProfile)
				var recorded []any
				for _, change := range changes {
					if change.Field == "mtu" {
						require.Nil(t, change.From)
						recorded = append(recorded, change.To)
					}
				}
				if written == "" {
					require.Equal(t, []any{uint32(1300)}, recorded)
				} else {
					require.Empty(t, recorded)
				}
			})
		}
	}
}

// A key written in the config wins over the profile, each on its own: the
// rest is still filled in.
func TestMASQUEClientProfileExplicitWins(t *testing.T) {
	keys := newWARPKeys(t)
	defaults := func() *option.MASQUEClientEndpointOptions {
		expanded, _ := expandMASQUEClient(t, keys.node(""))
		return expanded
	}
	for _, testCase := range []struct {
		name  string
		extra string
		field string
		apply func(want *option.MASQUEClientEndpointOptions)
	}{
		{"protocol", `"protocol": "connect-ip"`, "protocol", func(want *option.MASQUEClientEndpointOptions) { want.Protocol = "connect-ip" }},
		{"connect mode", `"http2_connect_mode": "extended"`, "http2_connect_mode", func(want *option.MASQUEClientEndpointOptions) { want.HTTP2ConnectMode = "extended" }},
		{"host", `"headers": {"Host": "h.example"}`, "headers.Host", func(want *option.MASQUEClientEndpointOptions) {
			want.Headers["Host"] = badoption.Listable[string]{"h.example"}
		}},
		{"host in lower case", `"headers": {"host": "h.example"}`, "headers.Host", func(want *option.MASQUEClientEndpointOptions) {
			delete(want.Headers, "Host")
			want.Headers["host"] = badoption.Listable[string]{"h.example"}
		}},
		{"cf-connect-proto", `"headers": {"cf-connect-proto": "x"}`, "headers.Cf-Connect-Proto", func(want *option.MASQUEClientEndpointOptions) {
			delete(want.Headers, "Cf-Connect-Proto")
			want.Headers["cf-connect-proto"] = badoption.Listable[string]{"x"}
		}},
		{"pq-enabled", `"headers": {"Pq-Enabled": "true"}`, "headers.Pq-Enabled", func(want *option.MASQUEClientEndpointOptions) {
			want.Headers["Pq-Enabled"] = badoption.Listable[string]{"true"}
		}},
		{"another header", `"headers": {"X-Own": "1"}`, "", func(want *option.MASQUEClientEndpointOptions) {
			want.Headers["X-Own"] = badoption.Listable[string]{"1"}
		}},
		{"server name", `"tls": {"server_name": "s.example"}`, "tls.server_name", func(want *option.MASQUEClientEndpointOptions) { want.TLS.ServerName = "s.example" }},
		{"another tls key", `"tls": {"enabled": true, "min_version": "1.3"}`, "tls.enabled", func(want *option.MASQUEClientEndpointOptions) { want.TLS.MinVersion = "1.3" }},
		{"version", `"version": 2`, "", func(want *option.MASQUEClientEndpointOptions) {
			want.Version = 2
			want.HTTP2Options, want.HTTP3Options = want.HTTP3Options.HTTP2Options, option.QUICOptions{}
		}},
		{"keepalive", `"keep_alive_period": "7s"`, "keep_alive_period", func(want *option.MASQUEClientEndpointOptions) {
			want.HTTP3Options.KeepAlivePeriod = badoption.Duration(7 * time.Second)
		}},
		{"keepalive, version 2", `"version": 2, "keep_alive_period": "7s"`, "keep_alive_period", func(want *option.MASQUEClientEndpointOptions) {
			want.Version = 2
			want.HTTP3Options = option.QUICOptions{}
			want.HTTP2Options.KeepAlivePeriod = badoption.Duration(7 * time.Second)
		}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			expanded, changes := expandMASQUEClient(t, keys.node(", "+testCase.extra))
			want := defaults()
			testCase.apply(want)
			// Issued anew at every load.
			want.TLS.ClientCertificate = expanded.TLS.ClientCertificate
			require.Equal(t, want, expanded)
			for _, change := range changes {
				require.NotEqual(t, testCase.field, change.Field, "an explicit key is not a change")
			}
		})
	}
}

func TestMASQUEClientProfileRejects(t *testing.T) {
	keys := newWARPKeys(t)
	drop := func(key string) string {
		var node map[string]any
		require.NoError(t, stdjson.Unmarshal([]byte(keys.node("")), &node))
		require.Contains(t, node, key)
		delete(node, key)
		content, err := stdjson.Marshal(node)
		require.NoError(t, err)
		return string(content)
	}
	rsaKey := base64.StdEncoding.EncodeToString([]byte("nope"))
	for _, testCase := range []struct {
		name    string
		content string
		message string
	}{
		{"unknown profile", strings.Replace(keys.node(""), `"cloudflare"`, `"standard"`, 1), "unknown profile: standard"},
		{"no private_key", drop("private_key"), "requires private_key"},
		{"no public_key", drop("public_key"), "requires public_key"},
		{"no address", drop("address"), "requires address"},
		{"version 1", keys.node(`, "version": 1`), "masque profile cloudflare has no HTTP/1.1 tunnel: use version 3 or 2"},
		{"handshake.detour without profile", `{"server": "162.159.198.2", "handshake": {"detour": "de"}}`, "handshake.detour requires profile: cloudflare"},
		{"handshake.detour with detour", keys.node(`, "handshake": {"detour": "de"}, "detour": "nl"`), "handshake.detour conflicts with detour"},
		{"handshake.detour with version 1", keys.node(`, "handshake": {"detour": "de"}, "version": 1`), "handshake.detour requires HTTP/3: remove version 1"},
		{"handshake.detour with version 2", keys.node(`, "handshake": {"detour": "de"}, "version": 2`), "handshake.detour requires HTTP/3: remove version 2"},
		{"handshake.detour with an IPv6 server and no IPv6 address", keys.node(`, "handshake": {"detour": "de"}, "server": "2606:4700:103::2", "address": "172.16.0.2/32"`), "handshake.detour with an IPv6 server requires an IPv6 address in address: 2606:4700:103::2"},
		{"private_key without profile", `{"server": "a.example", "private_key": "` + keys.privateKey + `"}`, "require profile"},
		{"public_key without profile", `{"server": "a.example", "public_key": "` + keys.publicKey + `"}`, "require profile"},
		{"client_certificate", keys.node(`, "tls": {"client_certificate": ["x"]}`), "private_key conflicts"},
		{"client_key", keys.node(`, "tls": {"client_key": ["x"]}`), "private_key conflicts"},
		{"client_certificate_path", keys.node(`, "tls": {"client_certificate_path": "x"}`), "private_key conflicts"},
		{"client_key_path", keys.node(`, "tls": {"client_key_path": "x"}`), "private_key conflicts"},
		{"fingerprint", keys.node(`, "tls": {"certificate_public_key_sha256": ["` + keys.fingerprint + `"]}`), "public_key conflicts"},
		{"private_key garbage", strings.Replace(keys.node(""), keys.privateKey, "!!!!", 1), "parse private_key"},
		{"private_key is a public key", strings.Replace(keys.node(""), keys.privateKey, keys.publicKey, 1), "parse private_key"},
		{"public_key garbage", strings.Replace(keys.node(""), keys.publicKey, rsaKey, 1), "parse public_key"},
		{"public_key is a private key", strings.Replace(keys.node(""), keys.publicKey, keys.privateKey, 1), "parse public_key"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			expanded, changes, err := decodeMASQUEClient(t, testCase.content).ExpandLXProfile()
			require.ErrorContains(t, err, testCase.message)
			require.NotContains(t, err.Error(), keys.privateKey)
			require.Nil(t, expanded)
			require.Empty(t, changes)
		})
	}
}

// Without a profile nothing is touched, the upstream-key WARP node included.
func TestMASQUEClientNoProfile(t *testing.T) {
	for _, content := range []string{
		`{"server": "a.example", "server_port": 443, "tls": {"enabled": true}}`,
		`{"server": "162.159.198.2", "server_port": 443, "protocol": "cf-connect-ip", "disable_capsule_context_id": true,
		  "http2_connect_mode": "plain", "headers": {"Host": "cloudflareaccess.com"}, "address": ["172.16.0.2/32"],
		  "tls": {"enabled": true, "client_certificate": ["C"], "client_key": ["K"]}}`,
	} {
		options := decodeMASQUEClient(t, content)
		expanded, changes, err := options.ExpandLXProfile()
		require.NoError(t, err)
		require.Nil(t, expanded)
		require.Empty(t, changes)
		require.Equal(t, decodeMASQUEClient(t, content), options)
		encoded, err := json.Marshal(options)
		require.NoError(t, err)
		for _, key := range []string{`"profile"`, `"private_key"`, `"public_key"`} {
			require.NotContains(t, string(encoded), key)
		}
	}
}

// The options of the caller (the running config, a second box) stay as
// written, the maps and the TLS block included.
func TestMASQUEClientProfileKeepsCallerOptions(t *testing.T) {
	content := newWARPKeys(t).node(`, "headers": {"X-Own": "1"}, "tls": {"min_version": "1.3"}`)
	options := decodeMASQUEClient(t, content)
	expanded, _, err := options.ExpandLXProfile()
	require.NoError(t, err)
	require.Equal(t, decodeMASQUEClient(t, content), options)
	require.Equal(t, option.MASQUEClientLXOptions{WARP: true}, expanded.MASQUEClientLXOptions)
	again, changes, err := expanded.ExpandLXProfile()
	require.NoError(t, err)
	require.Nil(t, again, "expanded options are upstream options")
	require.Empty(t, changes)
}

// SPEC 204: handshake.detour is a key of the node, not of the profile: it stays
// in the expanded options, and the same keys written in full do not load.
func TestMASQUEClientHandshakeDetour(t *testing.T) {
	keys := newWARPKeys(t)
	for _, extra := range []string{``, `, "version": 3`, `, "server": "engage.example"`} {
		expanded, changes := expandMASQUEClient(t, keys.node(`, "handshake": {"detour": "de"}`+extra))
		require.Equal(t, option.MASQUEClientLXOptions{MTUByProfile: expanded.MTUByProfile, Handshake: &option.MASQUEHandshakeOptions{Detour: "de"}, WARP: true}, expanded.MASQUEClientLXOptions)
		for _, change := range changes {
			require.NotEqual(t, "handshake", change.Field)
		}
		_, _, err := expanded.ExpandLXProfile()
		require.EqualError(t, err, "handshake.detour requires profile: cloudflare")
	}
}

// The changes name every key the profile replaced and filled in, and carry
// every value, the secrets included.
func TestMASQUEClientProfileChangesCarryValues(t *testing.T) {
	keys := newWARPKeys(t)
	expanded, changes := expandMASQUEClient(t, keys.node(""))
	var fields []string
	for _, change := range changes {
		fields = append(fields, change.Field)
		require.Equal(t, option.LXChangeByMASQUEProfile, change.By.Type)
		require.NotEmpty(t, change.By.Reason)
		switch change.Field {
		case "profile", "public_key":
			require.NotNil(t, change.From, change.Field)
			require.Nil(t, change.To, change.Field)
		case "private_key":
			require.Equal(t, keys.privateKey, change.From)
			require.Nil(t, change.To)
		case "tls.client_certificate":
			require.Equal(t, expanded.TLS.ClientCertificate[0], change.To)
		case "tls.client_key":
			require.Equal(t, expanded.TLS.ClientKey[0], change.To)
		default:
			require.NotNil(t, change.To, change.Field)
		}
	}
	require.Equal(t, []string{
		"profile", "private_key", "public_key",
		"protocol", "disable_capsule_context_id", "http2_connect_mode", "keep_alive_period",
		"headers.Host", "headers.Cf-Connect-Proto", "headers.Pq-Enabled",
		"tls.enabled", "tls.server_name", "tls.client_certificate", "tls.client_key", "tls.certificate_public_key_sha256",
	}, fields)
}

// The embedded keys are seen by the decoder for every HTTP version, by the
// encoder and by the schema.
func TestMASQUEClientProfileEncoding(t *testing.T) {
	keys := newWARPKeys(t)
	for _, version := range []string{"", `, "version": 1`, `, "version": 2`, `, "version": 3`} {
		options := decodeMASQUEClient(t, keys.node(version))
		require.Equal(t, option.MASQUEClientLXOptions{Profile: "cloudflare", PrivateKey: keys.privateKey, PublicKey: keys.publicKey}, options.MASQUEClientLXOptions)
		content, err := json.Marshal(options)
		require.NoError(t, err)
		require.Equal(t, options, decodeMASQUEClient(t, string(content)))

		var unknown option.MASQUEClientEndpointOptions
		require.Error(t, json.UnmarshalContext(context.Background(), []byte(keys.node(version+`, "profiles": "x"`)), &unknown))
	}
}

func TestMASQUEClientProfileSchema(t *testing.T) {
	content, err := schema.Generate(context.Background(), reflect.TypeFor[option.MASQUEClientEndpointOptions]())
	require.NoError(t, err)
	for _, key := range []string{`"profile"`, `"private_key"`, `"public_key"`, `"protocol"`} {
		require.Contains(t, string(content), key)
	}
}

// jsonKeys collects the JSON keys of a struct with the fields that carry them,
// through every embedded struct: a key on two depths is a duplicate too,
// encoding/json silently drops the deeper one.
func jsonKeys(structType reflect.Type, keys map[string][]string) {
	for structType.Kind() == reflect.Pointer {
		structType = structType.Elem()
	}
	for field := range structType.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if field.Anonymous && name == "" {
			jsonKeys(field.Type, keys)
			continue
		}
		if !field.IsExported() {
			continue
		}
		if name == "" {
			name = field.Name
		}
		keys[name] = append(keys[name], structType.Name()+"."+field.Name)
	}
}

func duplicateJSONKeys(structTypes ...reflect.Type) map[string][]string {
	keys := make(map[string][]string)
	for _, structType := range structTypes {
		jsonKeys(structType, keys)
	}
	for name, fields := range keys {
		if len(fields) == 1 {
			delete(keys, name)
		}
	}
	return keys
}

// The guard of upstream syncs: if upstream gives masque-client a `profile`,
// `private_key` or `public_key` of its own, or an automatic merge leaves a key
// twice (`address`, 2026-12-12), this fails. The base struct is read with the
// version options of each HTTP version; QUICOptions embeds HTTP2Options.
func TestMASQUEClientNoDuplicateKeys(t *testing.T) {
	base := reflect.TypeFor[option.MASQUEClientEndpointOptions]()
	require.Empty(t, duplicateJSONKeys(base, reflect.TypeFor[option.HTTP2Options]()))
	require.Empty(t, duplicateJSONKeys(base, reflect.TypeFor[option.QUICOptions]()))

	type upstreamWithProfile struct {
		option.MASQUEClientEndpointOptions
		Profile string `json:"profile,omitempty"`
	}
	require.Contains(t, duplicateJSONKeys(reflect.TypeFor[upstreamWithProfile]()), "profile", "the guard sees a shadowed key")
	type versionOptions struct {
		PrivateKey string `json:"private_key,omitempty"`
	}
	require.Contains(t, duplicateJSONKeys(base, reflect.TypeFor[versionOptions]()), "private_key")
}

// lx: SPEC 204 C8 — the key keeps "not set" and false apart, stays in the
// expanded options and asks for nothing.
func TestHandshakeDetourWarmup(t *testing.T) {
	t.Parallel()
	keys := newWARPKeys(t)
	auto, always, never := option.HandshakeDetourWarmupAuto, option.HandshakeDetourWarmupAlways, option.HandshakeDetourWarmupNever
	require.Equal(t, auto, (*option.HandshakeDetourWarmup)(nil).Mode())
	for written, want := range map[string]*option.HandshakeDetourWarmup{``: nil, `"warmup":"auto"`: &auto, `"warmup":true`: &always, `"warmup":false`: &never} {
		for _, detour := range []string{``, `"detour":"de"`} {
			block := `{` + detour + `}`
			if written != "" {
				block = `{` + strings.TrimPrefix(detour+`,`+written, `,`) + `}`
			}
			options := decodeMASQUEClient(t, keys.node(`, "handshake": `+block))
			expanded, changes, err := options.ExpandLXProfile()
			require.NoError(t, err)
			for _, change := range changes {
				require.NotEqual(t, "handshake", change.Field)
			}
			for _, options := range []*option.MASQUEClientEndpointOptions{options, expanded} {
				require.Equal(t, want, options.Handshake.Warmup)
				require.Equal(t, strings.TrimSuffix(block, `{}`), handshakeInJSON(t, options)) // an empty block is not printed
			}
		}
		// Nor without the profile.
		plain := &option.MASQUEClientEndpointOptions{MASQUEClientLXOptions: option.MASQUEClientLXOptions{Handshake: &option.MASQUEHandshakeOptions{Warmup: want}}}
		_, _, err := plain.ExpandLXProfile()
		require.NoError(t, err)
	}
	for _, wrong := range []string{`"on"`, `""`, `1`, `{}`} {
		var warmup option.HandshakeDetourWarmup
		require.ErrorContains(t, json.Unmarshal([]byte(wrong), &warmup), "handshake.warmup", wrong)
	}
}

// handshakeInJSON is the block as the core prints it. No old key is printed.
func handshakeInJSON(t *testing.T, options *option.MASQUEClientEndpointOptions) string {
	t.Helper()
	content, err := json.Marshal(options)
	require.NoError(t, err)
	var fields map[string]stdjson.RawMessage
	require.NoError(t, stdjson.Unmarshal(content, &fields))
	require.NotContains(t, fields, "handshake_detour")
	require.NotContains(t, fields, "handshake_detour_warmup")
	return string(fields["handshake"])
}

// decodeMASQUEClientError is the error of a node that does not load.
func decodeMASQUEClientError(content string) error {
	var options option.MASQUEClientEndpointOptions
	return json.UnmarshalContext(context.Background(), []byte(content), &options)
}

// lx: SPEC 204 C9.
func TestHandshakeDetourMode(t *testing.T) {
	t.Parallel()
	keys := newWARPKeys(t)
	for written, want := range map[string]option.HandshakeDetourMode{
		``: option.HandshakeDetourModeAuto, `"mode":"auto"`: option.HandshakeDetourModeAuto,
		`"mode":"h3"`: option.HandshakeDetourModeH3, `"mode":"h2"`: option.HandshakeDetourModeH2,
	} {
		options := decodeMASQUEClient(t, keys.node(`, "handshake": {`+written+`}`))
		expanded, _, err := options.ExpandLXProfile()
		require.NoError(t, err)
		require.Equal(t, want, expanded.Handshake.Mode.Value())
		require.Equal(t, strings.TrimSuffix(`{`+written+`}`, `{}`), handshakeInJSON(t, expanded))
	}
	for _, wrong := range []string{`"udp"`, `"H3"`, `""`, `3`, `true`} {
		require.ErrorContains(t, decodeMASQUEClientError(keys.node(`, "handshake": {"mode": `+wrong+`}`)), `handshake.mode: "auto", "h3" or "h2"`, wrong)
	}
}

// lx: SPEC 204 C10 — the old keys are those of the block, under both versions
// of the decoder; with the block they do not load.
func TestHandshakeDetourOldKeys(t *testing.T) {
	t.Parallel()
	keys := newWARPKeys(t)
	detour := option.RenamedKeyLx{Old: "handshake_detour", New: "handshake.detour"}
	warmup := option.RenamedKeyLx{Old: "handshake_detour_warmup", New: "handshake.warmup"}
	for _, test := range []struct {
		written string
		want    string
		renamed []option.RenamedKeyLx
	}{
		{``, ``, nil},
		{`, "handshake": {"detour": "de"}`, `{"detour":"de"}`, nil},
		{`, "handshake_detour": "de"`, `{"detour":"de"}`, []option.RenamedKeyLx{detour}},
		{`, "handshake_detour": "de", "version": 3`, `{"detour":"de"}`, []option.RenamedKeyLx{detour}},
		{`, "handshake_detour_warmup": false`, `{"warmup":false}`, []option.RenamedKeyLx{warmup}},
		{`, "handshake_detour": "de", "handshake_detour_warmup": true`, `{"detour":"de","warmup":true}`, []option.RenamedKeyLx{detour, warmup}},
	} {
		options := decodeMASQUEClient(t, keys.node(test.written))
		require.Equal(t, test.renamed, options.OldHandshakeKeys)
		require.Equal(t, test.want, handshakeInJSON(t, options))
		expanded, _, err := options.ExpandLXProfile()
		require.NoError(t, err)
		require.Equal(t, test.want, handshakeInJSON(t, expanded))
	}
	for _, old := range []string{`"handshake_detour": "de"`, `"handshake_detour": ""`, `"handshake_detour_warmup": true`} {
		for _, block := range []string{`{}`, `{"detour": "de"}`, `{"mode": "h2"}`} {
			err := decodeMASQUEClientError(keys.node(`, ` + old + `, "handshake": ` + block))
			require.ErrorContains(t, err, "conflict with handshake: move them into the block as handshake.detour and handshake.warmup")
		}
	}
	require.ErrorContains(t, decodeMASQUEClientError(keys.node(`, "handshake_detour_warmup": "on"`)), "handshake.warmup: ")
	_, _, err := decodeMASQUEClient(t, `{"server": "162.159.198.2", "handshake_detour": "de"}`).ExpandLXProfile()
	require.EqualError(t, err, "handshake.detour requires profile: cloudflare")
}

// lx: SPEC 204 C2 — an IPv6 server needs an IPv6 address of the tunnel.
func TestHandshakeDetourServer6(t *testing.T) {
	t.Parallel()
	keys := newWARPKeys(t)
	expanded, _, err := decodeMASQUEClient(t, keys.node(`, "handshake": {"detour": "de"}, "server": "2606:4700:103::2"`)).ExpandLXProfile()
	require.NoError(t, err)
	require.Equal(t, "2606:4700:103::2", expanded.Server)
}
