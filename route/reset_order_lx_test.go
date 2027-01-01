package route

// lx: a network change reaches the endpoints before the outbounds. The group
// starts a check from its InterfaceUpdated; a tunnel reset under that check
// would count as a dead node. Since v1.14.13 both are in one list, the
// endpoints last.

import (
	"context"
	"slices"
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

type resetListener struct {
	tag   string
	order *[]string
}

func (l resetListener) InterfaceUpdated(context.Context) { *l.order = append(*l.order, l.tag) }

type resetOutbound struct {
	adapter.Outbound
	resetListener
}

type resetEndpoint struct {
	adapter.Endpoint
	resetListener
}

type resetInbounds struct{ adapter.InboundManager }

func (resetInbounds) Inbounds() []adapter.Inbound { return nil }

type resetOutbounds struct {
	adapter.OutboundManager
	outbounds []adapter.Outbound
}

func (m resetOutbounds) Outbounds() []adapter.Outbound { return m.outbounds }

type resetRouter struct{ adapter.Router }

func (resetRouter) ResetNetwork() {}

func TestResetNetwork_endpointsFirst(t *testing.T) {
	var order []string
	manager := &NetworkManager{
		ctx:     context.Background(),
		router:  resetRouter{},
		inbound: resetInbounds{},
		outbound: resetOutbounds{outbounds: []adapter.Outbound{
			&resetOutbound{resetListener: resetListener{"group", &order}},
			&resetOutbound{resetListener: resetListener{"proxy", &order}},
			&resetEndpoint{resetListener: resetListener{"wg-1", &order}},
			&resetEndpoint{resetListener: resetListener{"wg-2", &order}},
		}},
	}
	manager.ResetNetwork(context.Background())
	if !slices.Equal(order, []string{"wg-1", "wg-2", "group", "proxy"}) {
		t.Fatalf("reached in the order %v", order)
	}
}
