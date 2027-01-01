//go:build with_openconnect && with_openvpn

package vpnclient_test

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/daemon/vpnclient"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// lx: the cancel of a VPN authentication challenge, which upstream dropped
// from the clients and kept in the service.

type cancelableEndpoint struct {
	vpnEndpoint
	canceled *[]string
}

func (e cancelableEndpoint) CancelAuthChallenge(challengeID string) error {
	if challengeID != e.challenge.ID {
		return adapter.ErrNoPendingVPNAuthChallenge
	}
	*e.canceled = append(*e.canceled, challengeID)
	return nil
}

func (m vpnOutbounds) Outbound(tag string) (adapter.Outbound, bool) {
	for _, outbound := range m.outbounds {
		if outbound.Tag() == tag {
			return outbound, true
		}
	}
	return nil, false
}

// The cancel reaches the endpoint through both generations of the API, with a
// form, a browser or a link pending.
func TestCancelReachesEndpoint(t *testing.T) {
	var canceled []string
	ctx := service.ContextWith[adapter.OutboundManager](t.Context(), vpnOutbounds{outbounds: []adapter.Outbound{
		cancelableEndpoint{vpnEndpoint{kind: C.TypeOpenConnect, challenge: adapter.VPNAuthChallenge{
			ID: "form", Form: &adapter.VPNAuthForm{},
		}}, &canceled},
		cancelableEndpoint{vpnEndpoint{kind: C.TypeOpenVPNClient, challenge: adapter.VPNAuthChallenge{
			ID: "links", Links: &adapter.VPNAuthLinks{URLs: []adapter.VPNAuthURL{{URL: "https://vpn.example"}}},
		}}, &canceled},
	}})
	ctx = service.ContextWith[log.Factory](ctx, log.NewNOPFactory())
	ctx = service.ContextWithPtr(ctx, urltest.NewHistoryStorage())
	server := daemon.NewAttachedService(ctx)
	t.Cleanup(server.Close)
	client := statusClient(t, server)
	for _, version := range []int32{4, daemon.APIVersion} {
		canceled = nil
		vpnClient := vpnclient.New(client, version)
		require.NoError(t, vpnclient.Cancel(ctx, vpnClient, C.TypeOpenConnect, &daemon.VPNAuthTarget{EndpointTag: "form", ChallengeID: "form"}))
		require.NoError(t, vpnclient.Cancel(ctx, vpnClient, C.TypeOpenVPNClient, &daemon.VPNAuthTarget{EndpointTag: "links", ChallengeID: "links"}))
		require.Equal(t, []string{"form", "links"}, canceled)
		err := vpnclient.Cancel(ctx, vpnClient, C.TypeOpenVPNClient, &daemon.VPNAuthTarget{EndpointTag: "links", ChallengeID: "answered"})
		require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
	}
}

// The endpoints of a started core. The OpenConnect gateway is asked for a new
// form after the cancel; OpenVPN gives up, both as before the sync.
func TestCancelOnStartedCore(t *testing.T) {
	t.Chdir(t.TempDir()) // the started core writes its cache file into the working directory
	var forms atomic.Int32
	gateway := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		forms.Add(1)
		w.Header().Set("Content-Type", "text/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<config-auth client="vpn" type="auth-request"><auth id="main"><message>Code</message>
<form method="post" action="/auth"><input type="password" name="answer" label="Code:"/></form></auth></config-auth>`))
	}))
	defer gateway.Close()
	certificate, err := json.Marshal(strings.Split(strings.TrimSpace(string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: gateway.Certificate().Raw}))), "\n"))
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(include.Context(context.Background()))
	defer cancel()
	server := daemon.NewStartedService(daemon.ServiceOptions{Context: ctx})
	defer server.Close()
	require.NoError(t, server.StartOrReloadService(ctx, `{"log": {"disabled": true}, "endpoints": [
{"type": "openconnect", "tag": "oc", "server": "`+gateway.URL+`", "tls": {"insecure": true}},
{"type": "openvpn-client", "tag": "ovpn", "server": "127.0.0.1", "server_port": 9, "network": "tcp", "static_challenge": "Code",
 "tls": {"certificate": `+string(certificate)+`}}
]}`, nil))
	defer server.CloseService()
	client := statusClient(t, server)
	streamCtx, stopStream := context.WithTimeout(ctx, 30*time.Second)
	defer stopStream()
	stream, err := client.SubscribeVPNStatus(streamCtx, &emptypb.Empty{})
	require.NoError(t, err)
	waitStatus := func(tag string, accept func(*daemon.VPNEndpointStatus) bool) *daemon.VPNEndpointStatus {
		t.Helper()
		for {
			update, recvErr := stream.Recv()
			require.NoError(t, recvErr, tag)
			for _, endpoint := range update.Endpoints {
				if endpoint.EndpointTag == tag && accept(endpoint) {
					return endpoint
				}
			}
		}
	}
	vpnClient := vpnclient.New(client, daemon.APIVersion)

	pending := func(endpoint *daemon.VPNEndpointStatus) bool { return endpoint.AuthChallenge != nil }
	first := waitStatus("oc", pending).AuthChallenge
	require.NotNil(t, first.GetForm())
	asked := forms.Load()
	require.NoError(t, vpnclient.Cancel(ctx, vpnClient, C.TypeOpenConnect, &daemon.VPNAuthTarget{EndpointTag: "oc", ChallengeID: first.Id}))
	second := waitStatus("oc", func(endpoint *daemon.VPNEndpointStatus) bool {
		return pending(endpoint) && endpoint.AuthChallenge.Id != first.Id
	}).AuthChallenge
	require.NotNil(t, second.GetForm())
	require.Greater(t, forms.Load(), asked, "the gateway was not asked again")

	current, err := client.SubscribeVPNStatus(streamCtx, &emptypb.Empty{}) // the state of now
	require.NoError(t, err)
	stream = current
	challenge := waitStatus("ovpn", pending).AuthChallenge
	require.NoError(t, vpnclient.Cancel(ctx, vpnClient, C.TypeOpenVPNClient, &daemon.VPNAuthTarget{EndpointTag: "ovpn", ChallengeID: challenge.Id}))
	stopped := waitStatus("ovpn", func(endpoint *daemon.VPNEndpointStatus) bool { return endpoint.State == adapter.VPNStateError })
	require.Contains(t, stopped.Error, "canceled")
}
