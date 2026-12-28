//go:build with_lx_command

package daemon_test

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/include"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

// SPEC 019, K1 — the first run of a group is earlier than the first pass of the
// reference manager, which wakes the on_demand members. Such a member is not ready
// yet, not dead: it is probed again long before the next scheduled run.
func TestLxURLTestOnDemandMemberAtStart(t *testing.T) {
	target := newReadyStand(t, masqueNodes(t, ""), wireGuardNodes(t, "127.0.0.1", "")) // for the port of its target only
	ctx, cancel := context.WithCancel(include.Context(context.Background()))
	defer cancel()
	service := daemon.NewStartedService(daemon.ServiceOptions{Context: ctx})
	defer service.Close()
	require.NoError(t, service.StartOrReloadService(ctx, `{"log": {"disabled": true},
"endpoints": [`+masqueNodes(t, `,"on_demand":true`)+`],
"outbounds": [{"type": "direct", "tag": "direct"},
 {"type": "urltest", "tag": "auto", "outbounds": ["peer"], "url": "http://`+masqueTarget+`:`+target.port+`", "interval": "3m"}],
"route": {"final": "auto", "rules": [{"inbound": "masque-server", "ip_cidr": ["127.0.0.0/8"], "outbound": "direct"}]}}`, nil))
	defer service.CloseService()
	require.Eventually(t, func() bool {
		list, err := service.GetOutbounds(ctx, &emptypb.Empty{})
		require.NoError(t, err)
		for _, node := range list.Outbounds {
			if node.Tag == "peer" {
				return node.UrlTestTime > 0
			}
		}
		return false
	}, 20*time.Second, 50*time.Millisecond, "the member is left without a record until the next run")
}
