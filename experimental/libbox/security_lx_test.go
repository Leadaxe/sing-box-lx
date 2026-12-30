//go:build with_openconnect && with_tailscale

package libbox

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 219 — the policy of an Android app over a live box. The tests run on
// Linux, so the platform is an argument.

const securityConfigLx = `{
	"log": {"level": "warn"},
	"ntp": {"enabled": true, "server": "127.0.0.1", "server_port": 1, "write_to_system": true},
	"endpoints": [
		{"type": "tailscale", "tag": "ts", "state_directory": "STATE", "ssh_server": {"enabled": true}},
		{"type": "openconnect", "tag": "oc", "server": "127.0.0.1:1", "cookie": "c",
			"csd": {"wrapper_path": "/nonexistent/csd"}}
	],
	"outbounds": [
		{"type": "direct", "tag": "direct"},
		{"type": "tor", "tag": "tor", "executable_path": "/nonexistent/tor"},
		{"type": "selector", "tag": "select", "outbounds": ["tor", "direct"]}
	]
}`

type securityLogLx struct {
	access   sync.Mutex
	messages []string
}

func (l *securityLogLx) WriteMessage(level log.Level, message string) {
	if level != log.LevelWarn {
		return
	}
	l.access.Lock()
	defer l.access.Unlock()
	l.messages = append(l.messages, message)
}

func (l *securityLogLx) all() string {
	l.access.Lock()
	defer l.access.Unlock()
	return strings.Join(l.messages, "\n")
}

func newSecurityBoxLx(t *testing.T, ctx context.Context, content string, writer log.PlatformWriter) (context.Context, *box.Box, error) {
	t.Helper()
	ctx, cancel := context.WithCancel(service.ExtendContext(ctx))
	t.Cleanup(cancel)
	content = strings.ReplaceAll(content, "STATE", t.TempDir())
	options, err := parseConfig(ctx, content)
	require.NoError(t, err)
	instance, err := box.New(box.Options{Context: ctx, Options: options, PlatformLogWriter: writer})
	return ctx, instance, err
}

func TestAndroidSecurityPolicyKeepsTheConfigLx(t *testing.T) {
	ctx, instance, err := newSecurityBoxLx(t, securityContextLx(baseContext(nil), true), securityConfigLx, nil)
	require.NoError(t, err)
	defer instance.Close()

	outbounds := service.FromContext[adapter.OutboundManager](ctx)
	tor, loaded := outbounds.Outbound("tor")
	require.True(t, loaded)
	require.Equal(t, "tor", tor.Type())
	_, err = tor.DialContext(ctx, "tcp", M.ParseSocksaddr("127.0.0.1:1"))
	require.EqualError(t, err, "Tor outbound is not allowed on Android")
	_, err = tor.ListenPacket(ctx, M.ParseSocksaddr("127.0.0.1:1"))
	require.EqualError(t, err, "Tor outbound is not allowed on Android")

	// Real endpoints, not the stand-in of a refused one.
	endpoints := service.FromContext[adapter.EndpointManager](ctx)
	openConnect, loaded := endpoints.Get("oc")
	require.True(t, loaded)
	require.Implements(t, (*adapter.VPNEndpoint)(nil), openConnect)
	tailscale, loaded := endpoints.Get("ts")
	require.True(t, loaded)
	require.Implements(t, (*adapter.TailscaleStatusProvider)(nil), tailscale)
}

// The box starts, the refused outbound keeps its place in a group, and the log
// names every node.
func TestAndroidSecurityPolicyStartsLx(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	content := strings.Replace(securityConfigLx, `{"type": "tailscale", "tag": "ts", "state_directory": "STATE", "ssh_server": {"enabled": true}},`, "", 1)
	content = strings.Replace(content, `"log"`, `"experimental": {"cache_file": {"path": "STATE/cache.db"}}, "log"`, 1)
	// What Setup does in an app: files belong to the user of the process.
	userID, groupID := sUserID, sGroupID
	sUserID, sGroupID = os.Getuid(), os.Getgid()
	t.Cleanup(func() { sUserID, sGroupID = userID, groupID })
	journal := new(securityLogLx)
	ctx, instance, err := newSecurityBoxLx(t, securityContextLx(baseContext(nil), true), content, journal)
	require.NoError(t, err)
	defer instance.Close()
	require.NoError(t, instance.Start())

	outbounds := service.FromContext[adapter.OutboundManager](ctx)
	group, loaded := outbounds.Outbound("select")
	require.True(t, loaded)
	_, err = group.DialContext(ctx, "tcp", M.SocksaddrFromNet(listener.Addr()))
	require.ErrorContains(t, err, "Tor outbound is not allowed on Android")
	direct, _ := outbounds.Outbound("direct")
	conn, err := direct.DialContext(ctx, "tcp", M.SocksaddrFromNet(listener.Addr()))
	require.NoError(t, err)
	conn.Close()

	require.Eventually(t, func() bool {
		messages := journal.all()
		return strings.Contains(messages, "outbound/tor[tor]: Tor outbound is not allowed on Android") &&
			strings.Contains(messages, "endpoint/openconnect[oc]: OpenConnect `csd.wrapper_path` is not allowed on Android") &&
			strings.Contains(messages, "ntp: NTP `write_to_system` is not allowed on Android")
	}, 10*time.Second, 10*time.Millisecond, "%s", journal.all())

	endpoints := service.FromContext[adapter.EndpointManager](ctx)
	openConnect, _ := endpoints.Get("oc")
	require.Eventually(t, func() bool {
		status := openConnect.(adapter.VPNEndpoint).VPNStatus()
		return strings.Contains(status.LastError+status.Error, "`csd.wrapper_path` is not allowed on Android")
	}, 30*time.Second, 50*time.Millisecond)
}

// The list of the app counts for the next config, in a context made before too.
func TestSetAllowedSecurityFeaturesLx(t *testing.T) {
	t.Cleanup(func() { require.NoError(t, SetAllowedSecurityFeatures("")) })
	ctx := securityContextLx(baseContext(nil), true)
	require.Error(t, adapter.CheckSecurityFeature(ctx, adapter.SecurityFeatureTailscaleSSHLx))

	require.NoError(t, SetAllowedSecurityFeatures("tailscale.ssh_server, tor"))
	require.NoError(t, adapter.CheckSecurityFeature(ctx, adapter.SecurityFeatureTailscaleSSHLx))
	require.Error(t, adapter.CheckSecurityFeature(ctx, adapter.SecurityFeatureNTPWriteLx))
	boxContext, instance, err := newSecurityBoxLx(t, ctx, securityConfigLx, nil)
	require.NoError(t, err)
	tor, _ := service.FromContext[adapter.OutboundManager](boxContext).Outbound("tor")
	require.Implements(t, (*adapter.Lifecycle)(nil), tor) // the real one
	instance.Close()

	require.ErrorContains(t, SetAllowedSecurityFeatures("tailscale.ssh"), "unknown security feature")
	require.NoError(t, adapter.CheckSecurityFeature(ctx, adapter.SecurityFeatureTailscaleSSHLx))

	require.NoError(t, SetAllowedSecurityFeatures(""))
	require.Error(t, adapter.CheckSecurityFeature(ctx, adapter.SecurityFeatureTailscaleSSHLx))
}

// Elsewhere libbox registers no policy, and an answer of upstream's kind still
// fails the config.
func TestSecurityPolicyElsewhereLx(t *testing.T) {
	require.Nil(t, service.FromContext[adapter.SecurityPolicy](securityContextLx(baseContext(nil), false)))

	ctx, instance, err := newSecurityBoxLx(t, baseContext(nil), securityConfigLx, nil)
	require.NoError(t, err)
	tor, _ := service.FromContext[adapter.OutboundManager](ctx).Outbound("tor")
	require.Implements(t, (*adapter.Lifecycle)(nil), tor)
	instance.Close()

	ctx = service.ContextWith[adapter.SecurityPolicy](baseContext(nil), refuseConfigPolicyLx{})
	for _, content := range []string{
		`{"ntp": {"enabled": true, "server": "127.0.0.1", "write_to_system": true}}`,
		`{"outbounds": [{"type": "tor", "tag": "tor"}]}`,
		`{"endpoints": [{"type": "tailscale", "tag": "ts", "state_directory": "STATE", "ssh_server": {"enabled": true}}]}`,
		`{"endpoints": [{"type": "openconnect", "tag": "oc", "server": "127.0.0.1", "csd": {"wrapper_path": "/x"}}]}`,
		`{"endpoints": [{"type": "openconnect", "tag": "oc", "server": "127.0.0.1", "hip": {"wrapper_path": "/x"}}]}`,
		`{"endpoints": [{"type": "openconnect", "tag": "oc", "server": "127.0.0.1", "tncc": {"wrapper_path": "/x"}}]}`,
	} {
		_, _, err = newSecurityBoxLx(t, ctx, content, nil)
		require.ErrorContains(t, err, "refused by upstream's policy", content)
	}
}

type refuseConfigPolicyLx struct{}

func (refuseConfigPolicyLx) CheckFeature(ctx context.Context, feature string) error {
	return errors.New("refused by upstream's policy: " + feature)
}
