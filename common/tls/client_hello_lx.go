package tls

import (
	"context"
	"net"
	"time"

	tf "github.com/sagernet/sing-box/common/tlsfragment"
	"github.com/sagernet/sing-box/common/tlsspoof"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
)

// lx: SPEC 060/165 — the ClientHello wrappers of a node under lx.sniff_guard
// and lx.detour. Upstream builds them in clientHelloOptions.wrapConn; here the
// node's own split is left out when the guard or the detour filter already
// shaped the handshake (sniffGuardShapedLx), and tls.spoof is left out under a
// detour without a kernel socket (SPEC 165 Я1).

func (o clientHelloOptions) wrapConnLx(ctx context.Context, conn net.Conn) (net.Conn, error) {
	if sniffGuardShapedLx(conn) {
		o.fragment = ""
	}
	if skipSpoofLx(conn, o.spoof.ServerName) {
		o.spoof = tlsspoof.Options{}
	}
	return o.wrapConn(ctx, conn)
}

// sniffGuardNodeLx is what the node asked of its own ClientHello. The
// segment and disorder methods both split the hello into TCP segments and
// need a kernel socket to wait for or reorder them; record splits it into TLS
// records inside one write.
func (o clientHelloOptions) sniffGuardNodeLx(ctx context.Context, chosen bool) sniffGuardNode {
	return sniffGuardNode{
		fragment:       o.fragment == C.TLSFragmentSegment || o.fragment == C.TLSFragmentDisorder,
		recordFragment: o.fragment == C.TLSFragmentRecord,
		chosen:         chosen,
		fallbackDelay:  o.fragmentFallbackDelay,
		ctx:            ctx,
	}
}

// newFragmentConnLx wraps conn in the record or segment writer the guard or
// lx.detour chose; neither method fails on a conn.
func newFragmentConnLx(conn net.Conn, ctx context.Context, method option.TLSFragment, fallbackDelay time.Duration) net.Conn {
	fragmentConn, err := tf.NewConn(conn, ctx, method, fallbackDelay)
	if err != nil {
		return conn
	}
	return fragmentConn
}
