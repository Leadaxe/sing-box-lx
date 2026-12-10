//go:build with_tailscale

package tailscale

// lx: SPEC 179 — UDP sessions of the tailcat inbound close after C.UDPTimeout
// of silence.
//
// The tailcat server node runs the same tailscale netstack as the endpoint,
// and it hands every UDP flow to TailcatInbound.NewPacketConnectionEx with the
// timeout of its NAT entry turned off (natConn.SetTimeout(0) in
// wgengine/netstack). The connection manager sets an idle timer only for a
// timeout from the route rule or for a known protocol, so any other flow from
// a tailcat client kept its two copy goroutines and both sockets until the
// box closed. The inbound has no udp_timeout option, so the timeout is the
// default of the core, set on the connection as on the endpoint: the router
// keeps the shorter of its own protocol timeout and this one.

import (
	"context"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/canceler"
	N "github.com/sagernet/sing/common/network"
)

// tailcatUDPTimeoutLx is a variable only so that tests can shorten it.
var tailcatUDPTimeoutLx = C.UDPTimeout

func withTailcatUDPTimeoutLx(ctx context.Context, conn N.PacketConn) (context.Context, N.PacketConn) {
	if tailcatUDPTimeoutLx <= 0 {
		return ctx, conn
	}
	return canceler.NewPacketConn(ctx, conn, tailcatUDPTimeoutLx)
}
