//go:build with_awg

package wireguard

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/wireguard"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

type configWarnLogger struct {
	log.ContextLogger
	warnings []string
	errors   []string
}

func (l *configWarnLogger) Warn(args ...any) { l.warnings = append(l.warnings, F.ToString(args...)) }

func (l *configWarnLogger) Error(args ...any) { l.errors = append(l.errors, F.ToString(args...)) }

// SPEC 207: a lazy endpoint with parameters the device refuses does not stop
// the start: one warning names the field. A dial fails without a build: the
// only slot of the budget stays with the live node, and nothing is logged.
func TestLazyEndpointWithWrongConfig(t *testing.T) {
	counter := countDeviceBuilds(t)
	budget := NewBuildBudget(context.Background(), option.LXWGResolved{BuildMax: 1})
	live := newLazyTestEndpoint(t, "live", budget)
	startLazy(t, live)
	require.True(t, live.resumeOnDial(context.Background()))
	w := newLazyTestEndpoint(t, "awg-bad", budget)
	transport, err := wireguard.NewEndpoint(wireguard.EndpointOptions{
		Context:    context.Background(),
		Logger:     logger.NOP(),
		Address:    []netip.Prefix{netip.MustParsePrefix("10.0.0.2/32")},
		PrivateKey: "iOx8sYFBnQjKMkTfTBaLZ5+DEHU4S3vzcSLp+HDaOWc=",
		AmneziaWG:  option.AmneziaWGOptions{I3: "<wt 10>"},
		Peers: []wireguard.PeerOptions{{
			Endpoint:   M.ParseSocksaddr("192.0.2.1:51820"),
			PublicKey:  "eBpqZlJmSVBGNW9BOEZ4S3lRZTNQd0RhbWFnZTBTNTA=",
			AllowedIPs: []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")},
		}},
		LazyDevice: true,
	})
	require.NoError(t, err)
	w.endpoint = transport
	recorder := &configWarnLogger{ContextLogger: logger.NOP()}
	w.logger = recorder
	startLazy(t, w)
	require.Len(t, recorder.warnings, 1)
	require.Contains(t, recorder.warnings[0], "failed to parse I3: unknown tag <wt>")
	require.False(t, w.resumeOnDial(context.Background()))
	require.EqualValues(t, 1, counter.builds.Load(), "only the live node")
	require.False(t, live.torndown.Load(), "the live node keeps its slot")
	require.Empty(t, recorder.errors)
	require.Equal(t, adapter.EndpointStateNeverBuilt, w.IdleState().State)
}
