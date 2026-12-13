package masque

// lx: SPEC 060 — the fork's part of the tunnel client options of the
// masque-client endpoint: the lx.sniff_guard dial of the node.

import (
	"context"

	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/transport/masque"
)

// applyLXClientOptions hands the endpoint's lx.sniff_guard node, if the
// guard covers it, to the tunnel client.
func applyLXClientOptions(ctx context.Context, tag string, clientOptions masque.ClientOptions) masque.ClientOptions {
	if node := lxsniffguard.FromContext(ctx).Node(tag); node != nil {
		clientOptions.LX.SniffGuardDial = node.Dial
	}
	return clientOptions
}
