//go:build with_lx_command

package daemon

import (
	"context"
	"os"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/common/urltest"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// lx: SPEC 106 — SetEndpointEnabled is a bridge to adapter.EndpointToggle:
// status codes and the state in the response.

type toggleEndpoint struct {
	listedEndpoint
	enabled bool
	err     error
}

func (e *toggleEndpoint) Enabled() bool { return e.enabled }

func (e *toggleEndpoint) SetEnabled(enabled bool) error {
	if e.err != nil {
		return e.err
	}
	e.enabled = enabled
	if enabled {
		e.state.State = adapter.EndpointStateUp
	} else {
		e.state.State = adapter.EndpointStateDisabled
	}
	return nil
}

func newToggleService(endpoints ...adapter.Outbound) *StartedService {
	return &StartedService{
		serviceStatus: &ServiceStatus{Status: ServiceStatus_STARTED},
		instance: &Instance{
			ctx:                   context.Background(),
			urlTestHistoryStorage: urltest.NewHistoryStorage(),
			outboundManager:       &listingOutboundManager{outbounds: endpoints},
		},
	}
}

func TestSetEndpointEnabled_LX(t *testing.T) {
	wg := &toggleEndpoint{listedEndpoint: listedEndpoint{tag: "wg", state: adapter.IdleState{State: adapter.EndpointStateUp}}, enabled: true}
	plain := &listedEndpoint{tag: "tailscale"}
	service := newToggleService(wg, plain)

	response, err := service.SetEndpointEnabled(context.Background(), &SetEndpointEnabledRequest{Tag: "wg", Enabled: false})
	if err != nil || wg.enabled || response.State != adapter.EndpointStateDisabled {
		t.Fatalf("disable: response=%v err=%v enabled=%v", response, err, wg.enabled)
	}
	response, err = service.SetEndpointEnabled(context.Background(), &SetEndpointEnabledRequest{Tag: "wg", Enabled: true})
	if err != nil || !wg.enabled || response.State != adapter.EndpointStateUp {
		t.Fatalf("enable: response=%v err=%v", response, err)
	}

	cases := []struct {
		name string
		tag  string
		err  error
		code codes.Code
	}{
		{"unknown tag", "missing", nil, codes.NotFound},
		{"not a toggle", "tailscale", nil, codes.InvalidArgument},
		{"closing", "wg", os.ErrClosed, codes.FailedPrecondition},
		{"wake failed", "wg", E.New("bind: operation not permitted"), codes.Unavailable},
	}
	for _, tc := range cases {
		wg.err = tc.err
		_, err := service.SetEndpointEnabled(context.Background(), &SetEndpointEnabledRequest{Tag: tc.tag, Enabled: true})
		if status.Code(err) != tc.code {
			t.Fatalf("%s: got %v, want %v", tc.name, err, tc.code)
		}
	}

	stopped := &StartedService{serviceStatus: &ServiceStatus{Status: ServiceStatus_IDLE}}
	if _, err := stopped.SetEndpointEnabled(context.Background(), &SetEndpointEnabledRequest{Tag: "wg"}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("not started: got %v", err)
	}
}

// An endpoint takes connections in as well: a connection test may come from it.
func TestConnectionTestFromEndpoint(t *testing.T) {
	ctx := service.ContextWith[adapter.InboundManager](context.Background(), inbound.NewManager(nil))
	instance := &Instance{ctx: ctx, outboundManager: &listingOutboundManager{outbounds: []adapter.Outbound{
		&listedOutbound{tag: "proxy"}, &listedEndpoint{tag: "wg"},
	}}}
	for tag, want := range map[string]bool{"wg": true, "proxy": false, "absent": false} {
		_, err := connectionTestMetadata(instance, &ConnectionTestSource{Inbound: tag}, "tcp")
		if (err == nil) != want {
			t.Errorf("%s: %v", tag, err)
		}
	}
}
