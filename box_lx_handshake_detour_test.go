package box

import (
	"strings"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 204 — `handshake.detour` of masque-client against the rest of the
// config.

func TestApplyLXOptionsHandshakeDetourRejects(t *testing.T) {
	privateKey, publicKey := warpProfileKeys(t)
	node := func(tag, extra string) string {
		return strings.Replace(warpProfileNode(privateKey, publicKey, extra), `"tag": "warp"`, `"tag": "`+tag+`"`, 1)
	}
	helper := func(tag string) string { return node("warp", `, "handshake": {"detour": "`+tag+`"}`) }
	socks := func(tag, detour string) string {
		return `{"type": "vless", "tag": "` + tag + `", "server": "192.0.2.1", "server_port": 443, "uuid": "00000000-0000-0000-0000-000000000000", "detour": "` + detour + `"}`
	}
	for _, testCase := range []struct {
		name      string
		outbounds string
		endpoints string
		message   string
	}{
		{
			"no profile", ``, `{"type": "masque-client", "tag": "warp", "server": "162.159.198.2", "server_port": 443, "protocol": "cf-connect-ip", "handshake": {"detour": "direct"}}`,
			"endpoint[warp]: handshake.detour requires profile: cloudflare",
		},
		{"unknown tag", ``, helper("nope"), "endpoint[warp]: handshake.detour: unknown outbound/endpoint tag: nope"},
		{"itself", ``, helper("warp"), "endpoint[warp]: handshake.detour is the endpoint itself"},
		{"by detour", socks("a", "b") + `, ` + socks("b", "warp"), helper("a"), "endpoint[warp]: handshake.detour goes through the endpoint itself: a -> b -> warp"},
		{
			"a member of a group", `{"type": "selector", "tag": "s", "outbounds": ["direct", "u"]}, {"type": "urltest", "tag": "u", "outbounds": ["direct", "warp"]}`, helper("s"),
			"endpoint[warp]: handshake.detour goes through the endpoint itself: s -> u -> warp",
		},
		{"a chain", `{"type": "chain", "tag": "c", "outbounds": ["direct", "warp"]}`, helper("c"), "endpoint[warp]: handshake.detour goes through the endpoint itself: c -> warp"},
		{
			"by a chain", socks("a", "") + `, {"type": "chain", "tag": "c", "outbounds": ["warp", "a"]}`, helper("a"),
			"endpoint[warp]: handshake.detour goes through the endpoint itself: a -> c#0 -> warp",
		},
		{"each other", ``, helper("other") + `, ` + node("other", `, "handshake": {"detour": "warp"}`), "endpoint[warp]: handshake.detour goes through the endpoint itself: other -> warp"},
		{"with detour", socks("a", ""), node("warp", `, "handshake": {"detour": "a"}, "detour": "a"`), "endpoint[warp]: handshake.detour conflicts with detour"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			outbounds := `{"type": "direct", "tag": "direct"}`
			if testCase.outbounds != "" {
				outbounds += `, ` + testCase.outbounds
			}
			ctx := detourTestContext()
			var options option.Options
			require.NoError(t, json.UnmarshalContext(ctx, []byte(`{"outbounds": [`+outbounds+`], "endpoints": [`+testCase.endpoints+`]}`), &options))
			_, err := applyLXOptions(ctx, &options, &mtuTestLog{})
			require.ErrorContains(t, err, testCase.message)
		})
	}
}

// C7: every way the core gives a node a `detour` passes the endpoint by, and
// the changes of the config say so. The chain is the one that writes it; the
// global lx.detour acts on the nodes that have one.
func TestApplyLXOptionsHandshakeDetourLeftOut(t *testing.T) {
	privateKey, publicKey := warpProfileKeys(t)
	plain := strings.Replace(warpProfileNode(privateKey, publicKey, ""), `"tag": "warp"`, `"tag": "plain"`, 1)
	for _, position := range []string{`"group"`, `"warp"`} {
		run := runPrePass(t, `{
			"lx": {"detour": true},
			"outbounds": [
				{"type": "vless", "tag": "de", "server": "192.0.2.1", "server_port": 443, "uuid": "00000000-0000-0000-0000-000000000000"},
				{"type": "selector", "tag": "group", "outbounds": ["warp", "plain"]},
				{"type": "chain", "tag": "c", "outbounds": ["de", `+position+`], "rewrite": {"masque-client": {"mtu": 1290}}},
				{"type": "chain", "tag": "c2", "outbounds": ["de", "warp"]}
			],
			"endpoints": [`+warpProfileNode(privateKey, publicKey, `, "handshake": {"detour": "de"}`)+`, `+plain+`]
		}`)
		warp := endpointOptions[option.MASQUEClientEndpointOptions](t, run.options, "warp")
		require.Empty(t, warp.Detour)
		require.Equal(t, "de", warp.HandshakeDetour())
		require.EqualValues(t, 1280, warp.MTU)
		require.False(t, detourNodes(&run.options, (*option.LXDetour)(nil).Resolve())["warp"])
		var chains []string
		for _, change := range run.effective.Changes("warp") {
			if change.Field == "detour" {
				require.Nil(t, change.From)
				require.Nil(t, change.To)
				require.Equal(t, option.LXChangeByChain, change.By.Type)
				require.Contains(t, change.By.Reason, "left out of the chain")
				chains = append(chains, change.By.Chain)
			}
		}
		require.Equal(t, []string{"c", "c2"}, chains)
		if position == `"group"` {
			require.Equal(t, "c#0", endpointOptions[option.MASQUEClientEndpointOptions](t, run.options, "plain").Detour.Tag)
		}
		content, err := run.effective.Content()
		require.NoError(t, err)
		require.Equal(t, map[string]any{"detour": "de"}, decodeNodes(t, content)["warp"]["handshake"])
	}
}

// C10: a node with the old keys loads, and one WARN line names each of them with
// its new name. The config of the core has the block.
func TestApplyLXOptionsOldHandshakeKeys(t *testing.T) {
	privateKey, publicKey := warpProfileKeys(t)
	run := runPrePass(t, `{
		"outbounds": [{"type": "direct", "tag": "de"}],
		"endpoints": [`+warpProfileNode(privateKey, publicKey, `, "handshake_detour": "de", "handshake_detour_warmup": false`)+`]
	}`)
	warp := endpointOptions[option.MASQUEClientEndpointOptions](t, run.options, "warp")
	require.Equal(t, "de", warp.HandshakeDetour())
	content, err := run.effective.Content()
	require.NoError(t, err)
	require.Equal(t, map[string]any{"detour": "de", "warmup": false}, decodeNodes(t, content)["warp"]["handshake"])
	require.NotContains(t, string(content), "handshake_detour")
	require.Equal(t, []string{
		"endpoint[warp]: handshake_detour is renamed to handshake.detour, the old name will be a load error in a later release",
		"endpoint[warp]: handshake_detour_warmup is renamed to handshake.warmup, the old name will be a load error in a later release",
	}, run.logger.warn)
}
