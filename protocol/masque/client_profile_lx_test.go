//go:build with_quic

package masque

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"reflect"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

type keepAliveTestNetwork struct {
	adapter.NetworkManager
}

func (keepAliveTestNetwork) InterfaceFinder() control.InterfaceFinder { return nil }
func (keepAliveTestNetwork) DefaultOptions() adapter.NetworkOptions   { return adapter.NetworkOptions{} }
func (keepAliveTestNetwork) AutoDetectInterface() bool                { return false }
func (keepAliveTestNetwork) AutoRedirectOutputMarkFunc() control.Func { return nil }

// lx: SPEC 110 — the keepalive period that reaches the HTTP client: 30 s with
// `profile: cloudflare`, the written value when there is one, upstream's 10 s
// without the profile. Read from the built clients by reflection: QUIC for h3,
// the HTTP/2 client for h2, the fallback of version 3 included.
func TestClientProfileKeepAlive(t *testing.T) {
	t.Parallel()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	privateDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	profile := `, "profile": "cloudflare", "private_key": "` + base64.StdEncoding.EncodeToString(privateDER) +
		`", "public_key": "` + base64.StdEncoding.EncodeToString(publicDER) + `"`
	for _, testCase := range []struct {
		name  string
		extra string
		want  time.Duration
	}{
		{"profile", profile, 30 * time.Second},
		{"profile, explicit", profile + `, "keep_alive_period": "7s"`, 7 * time.Second},
		{"no profile", `, "tls": {"enabled": true}`, 10 * time.Second},
		{"no profile, explicit", `, "tls": {"enabled": true}, "keep_alive_period": "7s"`, 7 * time.Second},
	} {
		for version, hasHTTP3 := range map[string]bool{"": true, `, "version": 3`: true, `, "version": 2`: false} {
			t.Run(testCase.name+version, func(t *testing.T) {
				ctx := service.ContextWith[adapter.NetworkManager](context.Background(), keepAliveTestNetwork{})
				var options option.MASQUEClientEndpointOptions
				require.NoError(t, json.UnmarshalContext(ctx, []byte(`{"server": "127.0.0.1", "server_port": 1, "address": ["172.16.0.2/32"]`+testCase.extra+version+`}`), &options))
				expanded, _, err := options.ExpandLXProfile()
				require.NoError(t, err)
				if expanded != nil {
					options = *expanded
				}
				created, err := NewClientEndpoint(ctx, nil, log.NewNOPFactory().Logger(), "warp", options)
				require.NoError(t, err)
				client := created.(*ClientEndpoint).client
				defer client.Close()

				httpClient := reflect.ValueOf(client).Elem().FieldByName("httpClient").Elem()
				http2 := httpClient.FieldByName("http2").Elem().FieldByName("config").FieldByName("SendPingTimeout")
				require.Equal(t, testCase.want, time.Duration(http2.Int()), "h2")
				http3 := httpClient.FieldByName("http3")
				require.Equal(t, hasHTTP3, !http3.IsNil())
				if hasHTTP3 {
					quicConfig := http3.Elem().Elem().FieldByName("quicConfig").Elem()
					require.Equal(t, testCase.want, time.Duration(quicConfig.FieldByName("KeepAlivePeriod").Int()), "h3")
				}
			})
		}
	}
}
