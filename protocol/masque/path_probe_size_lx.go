package masque

// lx: SPEC 197 — the size of the full-size ping of the path probe and the size
// of the QUIC packets the ping needs. The sizes are worked out in ALGORITHM.md,
// section 2.1.

import (
	"net/netip"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common"
)

const (
	// pathProbeWARPProtocolLx is the protocol token of Cloudflare WARP.
	pathProbeWARPProtocolLx = "cf-connect-ip"
	// pathProbeWARPReserveLx is how much larger the ping is than the IPv6
	// segment it stands for. WARP drops a TCP segment when it and 53 bytes do not
	// fit the UDP payload of the path; an echo reply takes 23 or 24 bytes there
	// and is dropped by the path alone.
	pathProbeWARPReserveLx = 53 - 23
	// pathProbeQUICOverheadLx is what a QUIC packet adds to the ping on a fresh
	// connection: 1 byte of the header, 20 of the connection ID, 2 of the packet
	// number, 16 of the tag, the type of the frame, the request number and the
	// context ID.
	pathProbeQUICOverheadLx = 1 + 20 + 2 + 16 + 1 + 1 + 1
)

// pathProbeSizesLx returns the size of the full-size ping and the initial
// packet size of the QUIC connection, 0 for the default of the endpoint.
//
// The ping is the MTU of the tunnel over HTTP/3. For WARP with IPv6 it is no
// smaller than what finds a path that hangs TCP over IPv6: WARP makes the
// servers send segments that fit the path, but over IPv6 not below 1280 bytes,
// and the segments of 1280 it then drops itself. So the ping follows 1280 and
// not a larger mtu. An initial_packet_size from the config stays, and when it is
// too small for the larger ping, so does the ping.
func pathProbeSizesLx(options option.MASQUEClientEndpointOptions) (pingSize uint32, initialPacketSize int) {
	mtu := masque.TunnelMTULx(options.MTU, "h3")
	initialPacketSize = options.HTTP3Options.InitialPacketSize
	if options.Protocol != pathProbeWARPProtocolLx || !common.Any(options.Address, func(prefix netip.Prefix) bool { return prefix.Addr().Is6() }) {
		return mtu, initialPacketSize
	}
	pingSize = min(mtu, header.IPv6MinimumMTU) + pathProbeWARPReserveLx
	if pingSize <= mtu {
		return mtu, initialPacketSize
	}
	required := int(pingSize) + pathProbeQUICOverheadLx
	if initialPacketSize == 0 {
		return pingSize, max(required, int(mtu)+masque.QUICPacketOverhead)
	}
	if initialPacketSize < required {
		return mtu, initialPacketSize
	}
	return pingSize, initialPacketSize
}
