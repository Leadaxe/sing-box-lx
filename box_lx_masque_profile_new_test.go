package box_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	stdjson "encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 110 — box.New is the entry of run, check, the daemon (start and
// CheckConfig) and libbox: `profile: cloudflare` builds a working endpoint
// there, a bad one fails naming the node, and the trace log of a box that
// tries to connect has no secret. The server is a closed loopback port.
func TestApplyLXOptionsMASQUEProfileBox(t *testing.T) {
	t.Chdir(t.TempDir())
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	privateDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	privateKey := base64.StdEncoding.EncodeToString(privateDER)
	logPath := filepath.Join(t.TempDir(), "box.log")
	config := func(profile, extra string) string {
		content, err := stdjson.Marshal(map[string]any{
			"log":       map[string]any{"level": "trace", "output": logPath},
			"outbounds": []any{map[string]any{"type": "direct", "tag": "direct"}},
		})
		require.NoError(t, err)
		node := `{"type": "masque-client", "tag": "warp", "server": "127.0.0.1", "server_port": 1, "version": 2,
			"profile": "` + profile + `", "private_key": "` + privateKey + `",
			"public_key": "` + base64.StdEncoding.EncodeToString(publicDER) + `", "address": ["172.16.0.2/32"], "mtu": 1280` + extra + `}`
		return strings.TrimSuffix(string(content), "}") + `, "endpoints": [` + node + `]}`
	}
	newBoxFrom := func(content string) (*box.Box, error) {
		ctx, cancel := context.WithCancel(include.Context(context.Background()))
		t.Cleanup(cancel)
		options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(content))
		require.NoError(t, err)
		return box.New(box.Options{Context: ctx, Options: options})
	}
	newBox := func(profile, extra string) (*box.Box, error) {
		return newBoxFrom(config(profile, extra))
	}

	_, err = newBox("other", "")
	require.ErrorContains(t, err, "endpoint[warp]: unknown profile: other")
	_, err = newBox("cloudflare", `, "tls": {"client_key": ["x"]}`)
	require.ErrorContains(t, err, "endpoint[warp]: private_key conflicts")
	_, err = newBoxFrom(strings.Replace(config("cloudflare", ""), `"version": 2`, `"version": 1`, 1))
	require.EqualError(t, err, "endpoint[warp]: masque profile cloudflare has no HTTP/1.1 tunnel: use version 3 or 2")

	instance, err := newBox("cloudflare", "")
	require.NoError(t, err)
	defer instance.Close()
	require.NoError(t, instance.Start())
	var content []byte
	require.Eventually(t, func() bool {
		content, _ = os.ReadFile(logPath)
		return strings.Contains(string(content), "endpoint/masque-client[warp]")
	}, 10*time.Second, 20*time.Millisecond, "the endpoint logs its failed connection")
	require.NotContains(t, string(content), privateKey)
	require.NotContains(t, string(content), "PRIVATE KEY")
	require.NotContains(t, string(content), "CERTIFICATE")

	ctx := include.Context(context.Background())
	service := daemon.NewStartedService(daemon.ServiceOptions{Context: ctx})
	defer service.Close()
	require.NoError(t, service.CheckConfig(ctx, config("cloudflare", "")))
	require.ErrorContains(t, service.CheckConfig(ctx, config("other", "")), "endpoint[warp]: unknown profile: other")
	formatted, err := service.FormatConfig(ctx, config("cloudflare", ""))
	require.NoError(t, err)
	require.Contains(t, formatted, `"profile": "cloudflare"`, "format keeps the short form")
	require.NoError(t, service.StartOrReloadService(ctx, config("cloudflare", ""), nil))
	require.NoError(t, service.CloseService())
}
