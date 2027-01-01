// lx: SPEC 030 — Router.QuiesceForShutdown must reach every endpoint that can
// release its socket ahead of the close pass. The broadcast it used to rely on
// (DevicePause → device.Down) is gone upstream (6364d9a5f), so the walk over
// the endpoints is the only thing that closes sockets up front.
package route

import (
	"context"
	"slices"
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

// quiesceStub is a WG/AWG stand-in: an endpoint that implements
// adapter.ShutdownQuiescer and counts the calls.
type quiesceStub struct {
	adapter.Endpoint
	calls int
}

func (s *quiesceStub) QuiesceForShutdown() { s.calls++ }

// plainStub is an endpoint without a pre-pass (masque, tailscale, …).
type plainStub struct {
	adapter.Endpoint
}

func TestQuiesceForShutdownWalksEndpoints(t *testing.T) {
	first := &quiesceStub{}
	second := &quiesceStub{}
	router := &Router{
		outbound: &referenceOutboundManager{outbounds: []adapter.Outbound{first, &plainStub{}, second}},
	}
	router.QuiesceForShutdown()
	if first.calls != 1 || second.calls != 1 {
		t.Fatalf("every quiescable endpoint must be reached exactly once, got %d and %d", first.calls, second.calls)
	}
}

// A router built without an outbound manager or pause manager (tests, a router
// outside box.New) quiesces as a no-op.
func TestQuiesceForShutdownWithoutManagers(t *testing.T) {
	router := &Router{}
	router.QuiesceForShutdown()
}

// resetStub notes when it was told of a change of the network.
type resetStub struct {
	adapter.Outbound
	name   string
	events *[]string
}

func (s *resetStub) InterfaceUpdated(context.Context) { *s.events = append(*s.events, s.name) }

type resetEndpointStub struct{ *resetStub }

func (resetEndpointStub) IsEndpoint()                                    {}
func (resetEndpointStub) Start(adapter.StartStage, *adapter.Scope) error { return nil }

type resetRouterStub struct{ adapter.Router }

func (resetRouterStub) ResetNetwork() {}

// The endpoints are told of a change of the network ahead of the groups, each
// once: a group starts a run on it, and its probe must not go into a tunnel that
// is about to be reset.
func TestResetNetworkEndpointsFirst(t *testing.T) {
	var events []string
	node := func(name string) *resetStub { return &resetStub{name: name, events: &events} }
	manager := &NetworkManager{
		ctx:     context.Background(),
		router:  resetRouterStub{},
		inbound: &referenceInboundManager{},
		outbound: &referenceOutboundManager{outbounds: []adapter.Outbound{
			node("group"), resetEndpointStub{node("wg")}, node("proxy"), resetEndpointStub{node("vpn")},
		}},
	}
	manager.ResetNetwork(t.Context())
	if !slices.Equal(events, []string{"wg", "vpn", "group", "proxy"}) {
		t.Fatalf("told in the order %q", events)
	}
}
