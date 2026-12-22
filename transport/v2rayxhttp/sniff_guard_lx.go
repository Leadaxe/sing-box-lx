package v2rayxhttp

// lx: SPEC 060 — the requests of an XHTTP conn ride a context under the
// transport lifetime (SPEC 072), so the TLS handshake of a pooled HTTP
// connection the dial raises would not see the lx.sniff_guard attempt and the
// carrier record of the dial. They are carried over the way the connection
// test trace is.

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/common/tls"
	M "github.com/sagernet/sing/common/metadata"
)

// sniffGuardRequestContext returns parent with the sniff guard attempt and
// the carrier record of the dial context dialCtx, when it has them.
func sniffGuardRequestContext(dialCtx, parent context.Context) context.Context {
	parent = lxsniffguard.ContextWithAttempt(parent, lxsniffguard.AttemptFromContext(dialCtx))
	return adapter.ContextWithExistingCarrierRecord(parent, adapter.CarrierRecordFromContext(dialCtx))
}

// sniffGuardTLSDialer raises a pooled HTTP/2 or HTTP/1.1 connection inside
// lx.sniff_guard's own Node.Dial, as the HTTP/3 seam does: the dial of the node
// may return before the handshake (packet-up) or after more than it.
type sniffGuardTLSDialer struct {
	tls.Dialer
	node *lxsniffguard.Node
}

func newSniffGuardTLSDialer(ctx context.Context, dialer tls.Dialer) tls.Dialer {
	node := lxsniffguard.FromContext(ctx).Node(adapter.OutboundTagFromContext(ctx))
	if node == nil {
		return dialer
	}
	return &sniffGuardTLSDialer{dialer, node}
}

func (d *sniffGuardTLSDialer) DialTLSContext(ctx context.Context, destination M.Socksaddr) (tls.Conn, error) {
	var conn tls.Conn
	err := d.node.Dial(ctx, func(ctx context.Context) error {
		ctx, _ = adapter.ContextWithCarrierRecord(ctx)
		var err error
		conn, err = d.Dialer.DialTLSContext(ctx, destination)
		return err
	})
	if err != nil {
		return nil, err
	}
	return conn, nil
}
