package masque

import (
	"github.com/sagernet/sing-box/common/lxmtu"
	"github.com/sagernet/sing/common/buf"
)

// lx: SPEC 196 — the MTU of a tunnel over HTTP/3. One inner packet travels as
// one QUIC datagram, which bounds its size; lxmtu.MASQUEHTTP3MTU counts the
// bound. Over HTTP/2 and HTTP/1.1 packets go as capsules in a stream, without
// that limit.

// HTTP3MTULx is the largest inner packet a tunnel over HTTP/3 carries. The
// alignment of the nodes above the tunnel (lx.detour.mtu_align) uses the same
// number.
const HTTP3MTULx = lxmtu.MASQUEHTTP3MTU

// TunnelHandlerLx is a ClientHandler that follows the HTTP version of each
// opened tunnel. TunnelOpenedLx runs once per session, after the tunnel opens
// and before the session's configuration reaches UpdateConfiguration; vhttp is
// "h3", "h2" or "h1".
type TunnelHandlerLx interface {
	TunnelOpenedLx(vhttp string)
}

// TunnelMTULx is the MTU of a tunnel over the HTTP version vhttp for the
// configured mtu.
func TunnelMTULx(mtu uint32, vhttp string) uint32 {
	if vhttp == "h3" && mtu > HTTP3MTULx {
		return HTTP3MTULx
	}
	return mtu
}

// refuseTooBigLx answers a packet above the limit of a tunnel over HTTP/3 with
// an ICMP "packet too big" that names the limit, and takes the packet. Such a
// packet comes from a forwarded flow that began over HTTP/2: the flow keeps the
// MTU of that time. quic-go would drop it without an error, or refuse it with a
// size that does not fit either.
func (s *clientSession) refuseTooBigLx(packetBuffer *buf.Buffer) bool {
	if s.datagrams == nil || packetBuffer.Len() <= HTTP3MTULx {
		return false
	}
	s.handlePacketTooBig(packetBuffer, HTTP3MTULx)
	return true
}
