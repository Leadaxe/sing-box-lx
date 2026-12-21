package masque

import "github.com/sagernet/sing-box/common/lxmtu"

// lx: SPEC 196 — the MTU of a tunnel over HTTP/3. One inner packet travels as
// one QUIC datagram, and the QUIC library sends no packet above 1452 bytes:
// after the QUIC overhead, the quarter stream ID (2 bytes, the HTTP client
// opens no request numbered 16384 or more on a connection) and the context ID
// (1 byte), an inner packet takes at most 1412 bytes. Over HTTP/2 and
// HTTP/1.1 packets go as capsules in a stream, without that limit.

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
