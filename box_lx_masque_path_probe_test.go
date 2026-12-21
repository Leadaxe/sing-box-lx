package box

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 197 — the path probe keys read from a whole config, the way box.New
// gets it: the node options pass a re-marshal on the way. The names start with
// TestApplyLXOptions: lx-ci picks the tests of this package by name.

const sharedPathProbe = `"path_probe": {"targets": ["10.0.0.1", "172.16.0.1", "2606:4700:4700::1111"]}`

func pathProbeConfig(masque string, node string) string {
	return `{
		"lx": {"masque": {` + masque + `}},
		"endpoints": [{"type": "masque-client", "tag": "node", "server": "a.example", "server_port": 443, "tls": {"enabled": true}` + node + `}],
		"outbounds": [{"type": "direct", "tag": "direct"}]
	}`
}

func pathProbeTargets(t *testing.T, options option.Options) []string {
	t.Helper()
	resolved, err := option.ResolveLX(&options)
	require.NoError(t, err)
	node := endpointOptions[option.MASQUEClientEndpointOptions](t, options, "node")
	targets, err := node.ResolvePathProbeTargetsLX(resolved.MASQUEOrZero().PathProbeTargets, node.ResolvedVersion())
	require.NoError(t, err)
	var result []string
	for _, target := range targets {
		result = append(result, target.String())
	}
	return result
}

// Acceptance 6 and 7, W1 and W2: which list the endpoint pings. The same comes
// out after the config is written back and read again.
func TestApplyLXOptionsMASQUEPathProbeTargets(t *testing.T) {
	shared := []string{"10.0.0.1", "172.16.0.1", "2606:4700:4700::1111"}
	off := strings.Replace(sharedPathProbe, `{"targets"`, `{"enabled": false, "targets"`, 1)
	on := strings.Replace(sharedPathProbe, `{"targets"`, `{"enabled": true, "targets"`, 1)
	for _, testCase := range []struct {
		name   string
		masque string
		node   string
		want   []string
	}{
		{"no list", ``, ``, nil},
		{"shared list", sharedPathProbe, ``, shared},
		{"shared list, enabled", on, ``, shared},
		{"shared list, version 3", sharedPathProbe, `, "version": 3`, shared},
		{"shared list, version 3, fallback forbidden", sharedPathProbe, `, "version": 3, "disable_version_fallback": true`, nil},
		{"shared list, disabled", off, ``, nil},
		{"shared list, empty", `"path_probe": {"targets": []}`, ``, nil},
		{"shared list, absent", `"path_probe": {}`, ``, nil},
		{"own list", sharedPathProbe, `, "path_probe": {"targets": ["10.9.0.1"]}`, []string{"10.9.0.1"}},
		{"own list without a shared one", ``, `, "path_probe": {"targets": ["10.9.0.1"]}`, []string{"10.9.0.1"}},
		{"own list, the shared one disabled", off, `, "path_probe": {"targets": ["10.9.0.1"]}`, []string{"10.9.0.1"}},
		{"own list, empty", sharedPathProbe, `, "path_probe": {"targets": []}`, nil},
		{"own list, absent", sharedPathProbe, `, "path_probe": {}`, nil},
		{"false in the node", sharedPathProbe, `, "path_probe": false`, nil},
		{"version 2", sharedPathProbe, `, "version": 2`, nil},
		{"version 2, own list", ``, `, "version": 2, "path_probe": {"targets": ["10.9.0.1"]}`, nil},
		{"fallback forbidden", sharedPathProbe, `, "disable_version_fallback": true`, nil},
		{"mapped IPv4", ``, `, "path_probe": {"targets": ["::ffff:10.9.0.1"]}`, []string{"10.9.0.1"}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			run := runPrePass(t, pathProbeConfig(testCase.masque, testCase.node))
			require.Equal(t, testCase.want, pathProbeTargets(t, run.options))
			var again option.Options
			require.NoError(t, json.UnmarshalContext(detourTestContext(), []byte(run.original), &again), run.original)
			require.Equal(t, testCase.want, pathProbeTargets(t, again), run.original)
		})
	}
}

// The profile leaves path_probe of the node alone.
func TestApplyLXOptionsMASQUEPathProbeWithProfile(t *testing.T) {
	privateKey, publicKey := warpProfileKeys(t)
	run := runPrePass(t, `{"lx": {"masque": {`+sharedPathProbe+`}}, "endpoints": [`+
		warpProfileNode(privateKey, publicKey, `, "path_probe": {"targets": ["10.9.0.1"]}`)+`]}`)
	warp := endpointOptions[option.MASQUEClientEndpointOptions](t, run.options, "warp")
	require.Empty(t, warp.Profile)
	require.NotNil(t, warp.PathProbe)
	require.Equal(t, []netip.Addr{netip.MustParseAddr("10.9.0.1")}, []netip.Addr(warp.PathProbe.Targets))
}

// Acceptance 8: a wrong value is a config error that names the key.
func TestApplyLXOptionsMASQUEPathProbeErrors(t *testing.T) {
	nine := `"10.0.0.1", "10.0.0.2", "10.0.0.3", "10.0.0.4", "10.0.0.5", "10.0.0.6", "10.0.0.7", "10.0.0.8", "10.0.0.9"`
	for _, testCase := range []struct {
		name    string
		masque  string
		node    string
		message string
	}{
		{"shared, a name", `"path_probe": {"targets": ["one.one.one.one"]}`, ``, "lx.masque.path_probe.targets"},
		{"shared, an empty string", `"path_probe": {"targets": ["10.0.0.1", ""]}`, ``, "lx.masque.path_probe.targets[1]"},
		{"shared, a prefix", `"path_probe": {"targets": ["10.0.0.1/32"]}`, ``, "lx.masque.path_probe.targets"},
		{"shared, nine", `"path_probe": {"targets": [` + nine + `]}`, ``, "lx.masque.path_probe.targets must have at most 8 addresses, got 9"},
		{"shared, nine, disabled", `"path_probe": {"enabled": false, "targets": [` + nine + `]}`, ``, "lx.masque.path_probe.targets must have"},
		{"shared, unknown key", `"path_probe": {"target": ["10.0.0.1"]}`, ``, "target"},
		{"shared, false", `"path_probe": false`, ``, "lx.masque.path_probe"},
		{"node, a name", ``, `, "path_probe": {"targets": ["one.one.one.one"]}`, "path_probe"},
		{"node, an empty string", ``, `, "path_probe": {"targets": [""]}`, "path_probe.targets[0]"},
		{"node, a zone", ``, `, "path_probe": {"targets": ["fe80::1%en0"]}`, "path_probe.targets[0] must be an IP address"},
		{"node, nine", ``, `, "path_probe": {"targets": [` + nine + `]}`, "path_probe.targets must have at most 8 addresses, got 9"},
		{"node, true", ``, `, "path_probe": true`, "path_probe must be false or an object with targets"},
		{"node, an empty list", ``, `, "path_probe": []`, "path_probe must be false or an object with targets"},
		{"node, a list", ``, `, "path_probe": ["10.0.0.1"]`, "path_probe must be false or an object with targets"},
		{"node, enabled", ``, `, "path_probe": {"enabled": true, "targets": ["10.0.0.1"]}`, "enabled"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			var options option.Options
			err := json.UnmarshalContext(detourTestContext(), []byte(pathProbeConfig(testCase.masque, testCase.node)), &options)
			if err == nil {
				_, err = option.ResolveLX(&options)
			}
			require.ErrorContains(t, err, testCase.message)
			t.Log(err)
		})
	}
}
