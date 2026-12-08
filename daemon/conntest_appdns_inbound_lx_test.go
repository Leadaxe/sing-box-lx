//go:build with_lx_command

package daemon

import (
	"context"
	"net"
	"testing"

	"github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/certificate"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/adapter/outbound"
	boxservice "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/common/urltest"
	boxDNS "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/direct"
	"github.com/sagernet/sing-box/protocol/mixed"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 139 — with appDNS the test enters the router with an IP, as an
// app's connection does. A domain rule then matches only through sniffing,
// and a sniff rule bound to an inbound applies only when the request names
// that inbound.

func appDNSInboundService(t *testing.T) *StartedService {
	t.Helper()
	host, port, err := net.SplitHostPort(appDNSServer(t))
	require.NoError(t, err)
	inboundRegistry := inbound.NewRegistry()
	mixed.RegisterInbound(inboundRegistry)
	outboundRegistry := outbound.NewRegistry()
	direct.RegisterOutbound(outboundRegistry)
	dnsRegistry := boxDNS.NewTransportRegistry()
	transport.RegisterUDP(dnsRegistry)
	ctx := box.Context(context.Background(), inboundRegistry, outboundRegistry, endpoint.NewRegistry(), dnsRegistry, boxservice.NewRegistry(), certificate.NewRegistry())
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(`{
		"log": {"disabled": true},
		"dns": {
			"servers": [{"type": "udp", "tag": "remote", "server": "`+host+`", "server_port": `+port+`}],
			"final": "remote"
		},
		"inbounds": [{"type": "mixed", "tag": "app-in", "listen": "127.0.0.1", "listen_port": 0}],
		"outbounds": [
			{"type": "direct", "tag": "direct"},
			{"type": "direct", "tag": "node"}
		],
		"route": {
			"rules": [
				{"inbound": "app-in", "action": "sniff"},
				{"domain": "net.test", "outbound": "node"}
			],
			"final": "direct"
		}
	}`))
	require.NoError(t, err)
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err)
	require.NoError(t, instance.Start())
	t.Cleanup(func() { instance.Close() })
	return &StartedService{
		serviceStatus: &ServiceStatus{Status: ServiceStatus_STARTED},
		instance: &Instance{
			ctx:                   ctx,
			urlTestHistoryStorage: urltest.NewHistoryStorage(),
			outboundManager:       service.FromContext[adapter.OutboundManager](ctx),
			endpointManager:       service.FromContext[adapter.EndpointManager](ctx),
			router:                service.FromContext[adapter.Router](ctx),
		},
	}
}

func appDNSRouteStage(t *testing.T, startedService *StartedService, source *ConnectionTestSource, appDNS bool) *ConnectionTestStage {
	t.Helper()
	stream := newRecordingStream(context.Background())
	require.NoError(t, startedService.StartConnectionTest(&ConnectionTestRequest{
		Link:   "http://net.test/",
		AppDNS: appDNS,
		Depth:  ConnectionTestDepth_DEPTH_ROUTE,
		Source: source,
	}, stream))
	require.NotNil(t, stream.result())
	stage := findStage(stream.finalStages(), stageRoute)
	require.NotNil(t, stage, "no route stage in %v", kindsOf(stream.finalStages()))
	return stage
}

func TestStartConnectionTest_AppDNSDomainRuleNeedsInbound_LX(t *testing.T) {
	startedService := appDNSInboundService(t)

	// Without appDNS the destination is the domain itself.
	byName := appDNSRouteStage(t, startedService, nil, false)
	require.Equal(t, "node", attrOf(byName, "outbound"), byName.Attrs)

	// appDNS, the inbound named: the sniff rule applies, the domain comes
	// from the request the test itself sends.
	onInbound := appDNSRouteStage(t, startedService, &ConnectionTestSource{Inbound: "app-in"}, true)
	require.Equal(t, "node", attrOf(onInbound, "outbound"), onInbound.Attrs)

	// appDNS, no inbound: the sniff rule is for another inbound, the router
	// sees an IP and no domain, the domain rule does not match.
	noInbound := appDNSRouteStage(t, startedService, nil, true)
	require.Equal(t, "direct", attrOf(noInbound, "outbound"), noInbound.Attrs)
}
