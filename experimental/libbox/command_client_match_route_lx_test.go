package libbox

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/daemon"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// lx: SPEC 139 §3.7 — CommandClient.MatchRoute forwards every field both ways.

type matchRouteClient struct {
	daemon.StartedServiceClient
	request  *daemon.MatchRouteRequest
	response *daemon.MatchRouteResponse
	err      error
}

func (c *matchRouteClient) MatchRoute(ctx context.Context, request *daemon.MatchRouteRequest, opts ...grpc.CallOption) (*daemon.MatchRouteResponse, error) {
	c.request = request
	return c.response, c.err
}

func TestCommandClientMatchRoute_LX(t *testing.T) {
	fake := &matchRouteClient{response: &daemon.MatchRouteResponse{
		Error: "e", RuleIndex: 3, Rule: "r", Action: "route", Outbound: "o", Chain: []string{"o", "n"},
		RuleSet: "s", RuleSets: []string{"s", "t"}, Addresses: []string{"192.0.2.1"},
		DnsServer: "d", DnsRule: "final", DnsError: "de",
		NotEvaluated: []*daemon.MatchRouteNotEvaluated{{RuleIndex: 1, Rule: "x", Reason: "y"}},
	}}
	client := NewCommandClient(nil, &CommandClientOptions{})
	client.grpcClient = fake

	request := NewMatchRouteRequest()
	request.SetTarget("example.org")
	request.SetNetwork("udp")
	request.SetPort(8443)
	request.SetAppDNS(true)
	request.SetDomain("a.example")
	request.SetProtocol("quic")
	request.SetClient("chromium")
	request.SetInbound("tun-in")
	request.SetPackageName("com.example")
	request.SetUID(1000)
	request.SetUser("user")
	request.SetProcessPath("/bin/app")
	request.SetSourceIP("192.168.1.20")
	request.SetSourcePort(5000)
	request.SetSourceMAC("00:11:22:33:44:55")
	request.SetSourceHostname("tv")
	request.SetAuthUser("alice")
	result, err := client.MatchRoute(request)
	require.NoError(t, err)
	want := &daemon.MatchRouteRequest{
		Target: "example.org", Network: "udp", Port: 8443, AppDNS: true,
		Domain: "a.example", Protocol: "quic", Client: "chromium",
		SourcePort: 5000, SourceHostname: "tv", User: "user",
		Source: &daemon.ConnectionTestSource{
			Inbound: "tun-in", PackageName: "com.example", Uid: 1000, ProcessPath: "/bin/app",
			SourceIP: "192.168.1.20", SourceMAC: "00:11:22:33:44:55", AuthUser: "alice",
		},
	}
	require.True(t, proto.Equal(want, fake.request), fake.request)
	require.Equal(t, "e", result.ErrorMessage())
	require.Equal(t, int32(3), result.RuleIndex())
	require.Equal(t, "r", result.Rule())
	require.Equal(t, "route", result.Action())
	require.Equal(t, "o", result.Outbound())
	require.Equal(t, []string{"o", "n"}, iteratorToArray[string](result.Chain()))
	require.Equal(t, "s", result.RuleSet())
	require.Equal(t, []string{"s", "t"}, iteratorToArray[string](result.RuleSets()))
	require.Equal(t, []string{"192.0.2.1"}, iteratorToArray[string](result.Addresses()))
	require.Equal(t, "d", result.DNSServer())
	require.Equal(t, "final", result.DNSRule())
	require.Equal(t, "de", result.DNSError())
	notEvaluated := result.NotEvaluated()
	require.Equal(t, int32(1), notEvaluated.Len())
	open := notEvaluated.Next()
	require.Equal(t, int32(1), open.RuleIndex())
	require.Equal(t, "x", open.Rule())
	require.Equal(t, "y", open.Reason())
	require.False(t, notEvaluated.HasNext())

	fake.response, fake.err = nil, status.Error(codes.FailedPrecondition, "service is not started")
	result, err = client.MatchRoute(NewMatchRouteRequest())
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	require.Nil(t, result)
	require.Nil(t, fake.request.Source)
	_, err = client.MatchRoute(nil)
	require.Error(t, err)
}
