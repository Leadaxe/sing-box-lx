//go:build with_gvisor

package tailscale

// lx: SPEC 179 — UDP sessions from the tailnet close after udp_timeout of
// silence.
//
// The UDP flows that netstack hands to GetUDPHandlerForFlow go to the router
// as they are. The connection manager sets an idle timer only for a timeout
// from the route rule or for a known protocol (DNS, QUIC, STUN by port or by
// sniffing); any other flow from the tailnet kept its two copy goroutines and
// both sockets until the box closed. The udp_timeout of the endpoint was read
// from the options and never used.
//
// The timeout is set on the connection, not in metadata.UDPTimeout: a value
// there would override the protocol timeouts of the router (DNS 10 s) with
// udp_timeout. canceler.NewPacketConn on the router side finds this
// connection and keeps the shorter of the two timeouts, so a DNS flow still
// closes after 10 s, and a route rule can shorten the timeout but not extend
// it past udp_timeout. A packet in either direction restarts the timer.

import (
	"context"

	"github.com/sagernet/sing/common/canceler"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

func (t *Endpoint) newInboundPacketConnectionLx(ctx context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr) {
	if t.udpTimeout > 0 {
		ctx, conn = canceler.NewPacketConn(ctx, conn, t.udpTimeout)
	}
	t.NewPacketConnectionEx(ctx, conn, source, destination, nil)
}
