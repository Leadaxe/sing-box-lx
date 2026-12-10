//go:build with_tailscale

package tailscale

// lx: SPEC 179 — UDP sessions from the tailnet close after udp_timeout of
// silence.
//
// The netstack of tsnet hands every UDP flow from the tailnet to
// NewPacketConnectionEx with the timeout of its NAT entry turned off
// (natConn.SetTimeout(0) in wgengine/netstack). The connection manager sets
// an idle timer only for a timeout from the route rule or for a known
// protocol (DNS, QUIC, STUN by port or by sniffing); any other flow from the
// tailnet kept its two copy goroutines and both sockets until the box
// closed. Upstream reads udp_timeout from the options of the endpoint and
// uses it nowhere.
//
// The timeout is set on the connection, not in metadata.UDPTimeout: a value
// there would override the protocol timeouts of the router (DNS 10 s) with
// udp_timeout. canceler.NewPacketConn on the router side finds this
// connection and keeps the shorter of the two timeouts, so a DNS flow still
// closes after 10 s, and a route rule can shorten the timeout but not extend
// it past udp_timeout. A packet in either direction restarts the timer.

import (
	"context"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/canceler"
	N "github.com/sagernet/sing/common/network"
)

func udpTimeoutLx(options option.TailscaleEndpointOptions) time.Duration {
	if options.UDPTimeout != 0 {
		return time.Duration(options.UDPTimeout)
	}
	return C.UDPTimeout
}

func (t *Endpoint) withUDPTimeoutLx(ctx context.Context, conn N.PacketConn) (context.Context, N.PacketConn) {
	if t.udpTimeoutLx <= 0 {
		return ctx, conn
	}
	return canceler.NewPacketConn(ctx, conn, t.udpTimeoutLx)
}
