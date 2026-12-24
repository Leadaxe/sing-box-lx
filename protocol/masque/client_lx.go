package masque

// lx: SPEC 060 — the fork's part of the tunnel client options of the
// masque-client endpoint: the lx.sniff_guard dial of the node and the receive
// queue of SPEC 110.

import (
	"context"

	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/service"
)

// applyLXClientOptions hands the endpoint's lx.sniff_guard node, if the
// guard covers it, and lx.masque.receive_queue to the tunnel client.
func applyLXClientOptions(ctx context.Context, tag string, clientOptions masque.ClientOptions) masque.ClientOptions {
	// The opening of a node with handshake_detour is HTTP/3 without a socket of
	// its own; its temporary tunnel asks the guard itself (SPEC 204, O15).
	if node := lxsniffguard.FromContext(ctx).Node(tag); node != nil && clientOptions.LX.AroundOpen == nil {
		clientOptions.LX.SniffGuardDial = node.Dial
	}
	clientOptions.LX.ReceiveQueue = service.PtrFromContext[option.LXResolved](ctx).MASQUEOrZero().ReceiveQueue
	return clientOptions
}
