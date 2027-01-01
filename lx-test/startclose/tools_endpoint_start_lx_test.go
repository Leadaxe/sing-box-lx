//go:build with_wireguard

// lx: SPECS/TASKS/198-TOOLS_ENDPOINT_START
//
// The `tools` commands stop after PreStart, and a WireGuard endpoint brings
// its device up only at post-start, so `tools fetch -o <endpoint>` was refused
// as "WireGuard is not ready yet". Box.StartToolsEndpoint brings the endpoint
// of -o and its detour endpoints up after PreStart, and nothing else.
//
// The peers point at dead loopback ports: the device comes up without a
// handshake, and a packet socket on the netstack needs none, so the check is
// whether the endpoint still refuses as not ready. No traffic leaves the host.
package startclose

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

func toolsTestEndpoint(t *testing.T, tag, address, detour string, port uint16) option.Endpoint {
	privateKey, _ := genKeyPair(t)
	_, peerPublicKey := genKeyPair(t)
	options := &option.WireGuardEndpointOptions{
		MTU:        1408,
		Address:    badoption.Listable[netip.Prefix]{netip.MustParsePrefix(address)},
		PrivateKey: privateKey,
		Peers: []option.WireGuardPeer{{
			Address:    "127.0.0.1",
			Port:       port,
			PublicKey:  peerPublicKey,
			AllowedIPs: option.LegacyListable[netip.Prefix]{netip.MustParsePrefix("0.0.0.0/0")},
		}},
	}
	options.Detour = option.OutboundReference{Tag: detour}
	return option.Endpoint{Type: C.TypeWireGuard, Tag: tag, Options: options}
}

// notReady reports whether the endpoint refuses a packet socket as not ready.
func notReady(t *testing.T, instance *box.Box, tag string) bool {
	t.Helper()
	outbound, loaded := instance.Outbound().Outbound(tag)
	require.True(t, loaded, tag)
	conn, err := outbound.ListenPacket(context.Background(), M.ParseSocksaddrHostPort("10.99.0.1", 53))
	if err != nil {
		require.Contains(t, err.Error(), "not ready", tag)
		return true
	}
	conn.Close()
	return false
}

func TestToolsEndpointStart_LX(t *testing.T) {
	ctx, cancel := context.WithCancel(include.Context(context.Background()))
	defer cancel()
	instance, err := box.New(box.Options{
		Context: ctx,
		Options: option.Options{
			Log: &option.LogOptions{Level: "warning"},
			Endpoints: []option.Endpoint{
				toolsTestEndpoint(t, "wg-top", "10.81.0.2/32", "wg-base", 21001),
				toolsTestEndpoint(t, "wg-base", "10.81.1.2/32", "", 21002),
				toolsTestEndpoint(t, "wg-other", "10.81.2.2/32", "", 21003),
			},
			Outbounds: []option.Outbound{{Type: C.TypeDirect, Tag: "direct"}},
		},
	})
	require.NoError(t, err)
	require.NoError(t, instance.PreStart())
	defer instance.Close()

	for _, tag := range []string{"wg-top", "wg-base", "wg-other"} {
		require.True(t, notReady(t, instance, tag), "%s is up after PreStart alone", tag)
	}

	// An outbound tag and an empty tag start nothing and are not an error.
	require.NoError(t, instance.StartToolsEndpoint(""))
	require.NoError(t, instance.StartToolsEndpoint("direct"))
	require.NoError(t, instance.StartToolsEndpoint("no-such-tag"))
	for _, tag := range []string{"wg-top", "wg-base", "wg-other"} {
		require.True(t, notReady(t, instance, tag), "%s was started by an outbound or empty tag", tag)
	}

	// The named endpoint and its detour endpoint come up; the other one does not.
	require.NoError(t, instance.StartToolsEndpoint("wg-top"))
	require.False(t, notReady(t, instance, "wg-top"), "the -o endpoint is still not ready")
	require.False(t, notReady(t, instance, "wg-base"), "the detour endpoint of -o is still not ready")
	require.True(t, notReady(t, instance, "wg-other"), "an endpoint outside the -o chain was started")
}

// handshakeDetourEndpoint is a WARP node whose server does not exist.
func handshakeDetourEndpoint(t *testing.T, tag, helper string) option.Endpoint {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	privateKey, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	publicKey, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	options := &option.MASQUEClientEndpointOptions{Address: badoption.Listable[netip.Prefix]{netip.MustParsePrefix("172.16.0.2/32")}}
	options.Server, options.ServerPort = "192.0.2.1", 443
	options.Profile, options.Handshake = "cloudflare", &option.MASQUEHandshakeOptions{Detour: helper}
	options.PrivateKey, options.PublicKey = base64.StdEncoding.EncodeToString(privateKey), base64.StdEncoding.EncodeToString(publicKey)
	return option.Endpoint{Type: C.TypeMASQUEClient, Tag: tag, Options: options}
}

// lx: SPEC 204 — the core does not put to sleep the on_demand node a tunnel is
// opened through, directly or as the pick of a group, while the endpoint with
// handshake.detour is there. The control is a node nothing refers to.
func TestHandshakeDetourHelperKeptAwake_LX(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "box.log")
	onDemand := func(tag, address string, port uint16) option.Endpoint {
		endpoint := toolsTestEndpoint(t, tag, address, "", port)
		endpoint.Options.(*option.WireGuardEndpointOptions).OnDemand = true
		return endpoint
	}
	ctx, cancel := context.WithCancel(include.Context(context.Background()))
	defer cancel()
	instance, err := box.New(box.Options{
		Context: ctx,
		Options: option.Options{
			Log: &option.LogOptions{Level: "debug", Output: logPath},
			Endpoints: []option.Endpoint{
				handshakeDetourEndpoint(t, "warp", "wg-base"),
				handshakeDetourEndpoint(t, "warp-group", "group"),
				onDemand("wg-base", "10.81.1.2/32", 21002),
				onDemand("wg-member", "10.81.2.2/32", 21003),
				onDemand("wg-other", "10.81.3.2/32", 21004),
			},
			Outbounds: []option.Outbound{
				{Type: C.TypeDirect, Tag: "direct"},
				{Type: C.TypeSelector, Tag: "group", Options: &option.SelectorOutboundOptions{Outbounds: []option.OutboundReference{{Tag: "wg-member"}}}},
			},
			Route: &option.RouteOptions{Final: option.OutboundReference{Tag: "direct"}},
		},
	})
	require.NoError(t, err)
	defer instance.Close()
	require.NoError(t, instance.Start())
	// The nodes are judged in one pass, in the order of the config.
	var content []byte
	require.Eventually(t, func() bool {
		content, _ = os.ReadFile(logPath)
		return strings.Contains(string(content), "endpoint/wireguard[wg-other] is unreferenced, suspending")
	}, 10*time.Second, 10*time.Millisecond)
	require.NotContains(t, string(content), "[wg-base] is unreferenced")
	require.NotContains(t, string(content), "[wg-member] is unreferenced")
}

// lx: SPEC 204 — a masque-client endpoint opens its tunnel through the node of
// handshake.detour, so that node is brought up with it, though it is not a
// dependency of the endpoint.
func TestToolsEndpointStartHandshakeDetour_LX(t *testing.T) {
	ctx, cancel := context.WithCancel(include.Context(context.Background()))
	defer cancel()
	instance, err := box.New(box.Options{
		Context: ctx,
		Options: option.Options{
			Log: &option.LogOptions{Level: "panic"},
			Endpoints: []option.Endpoint{
				handshakeDetourEndpoint(t, "warp", "wg-base"),
				toolsTestEndpoint(t, "wg-base", "10.81.1.2/32", "", 21002),
				toolsTestEndpoint(t, "wg-other", "10.81.2.2/32", "", 21003),
			},
			Outbounds: []option.Outbound{{Type: C.TypeDirect, Tag: "direct"}},
		},
	})
	require.NoError(t, err)
	require.NoError(t, instance.PreStart())
	require.True(t, notReady(t, instance, "wg-base"))
	// The peer is dead: the tunnel of warp never opens and the command waits.
	started := make(chan error, 1)
	go func() { started <- instance.StartToolsEndpoint("warp") }()
	require.Eventually(t, func() bool { return !notReady(t, instance, "wg-base") }, 10*time.Second, 10*time.Millisecond)
	require.True(t, notReady(t, instance, "wg-other"))
	require.Error(t, <-started)
	require.NoError(t, instance.Close())
}

// The endpoint may stand behind an outbound: `-o <proxy>` with a detour to an
// endpoint, and an endpoint whose detour is such a proxy. A group is not
// entered: its members stay down.
func TestToolsEndpointStartThroughOutbound_LX(t *testing.T) {
	proxy := func(tag, detour string) option.Outbound {
		options := &option.SOCKSOutboundOptions{}
		options.Server = "127.0.0.1"
		options.ServerPort = 21010
		options.Detour = option.OutboundReference{Tag: detour}
		return option.Outbound{Type: C.TypeSOCKS, Tag: tag, Options: options}
	}
	start := func(t *testing.T) *box.Box {
		ctx, cancel := context.WithCancel(include.Context(context.Background()))
		t.Cleanup(cancel)
		instance, err := box.New(box.Options{
			Context: ctx,
			Options: option.Options{
				Log: &option.LogOptions{Level: "warning"},
				Endpoints: []option.Endpoint{
					toolsTestEndpoint(t, "wg-top", "10.82.0.2/32", "proxy", 21011),
					toolsTestEndpoint(t, "wg-base", "10.82.1.2/32", "", 21012),
				},
				Outbounds: []option.Outbound{
					proxy("proxy", "wg-base"),
					{Type: C.TypeSelector, Tag: "group", Options: &option.SelectorOutboundOptions{Outbounds: []option.OutboundReference{{Tag: "wg-base"}}}},
				},
			},
		})
		require.NoError(t, err)
		require.NoError(t, instance.PreStart())
		t.Cleanup(func() { instance.Close() })
		return instance
	}

	instance := start(t)
	require.NoError(t, instance.StartToolsEndpoint("group"))
	require.True(t, notReady(t, instance, "wg-base"), "a member was started for a group")
	require.NoError(t, instance.StartToolsEndpoint("proxy"))
	require.False(t, notReady(t, instance, "wg-base"), "the endpoint behind the -o outbound is still not ready")
	require.True(t, notReady(t, instance, "wg-top"), "an endpoint outside the chain was started")

	instance = start(t)
	require.NoError(t, instance.StartToolsEndpoint("wg-top"))
	require.False(t, notReady(t, instance, "wg-top"), "the -o endpoint is still not ready")
	require.False(t, notReady(t, instance, "wg-base"), "the endpoint behind the outbound of the chain is still not ready")
}
