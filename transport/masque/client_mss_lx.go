package masque

import (
	"github.com/sagernet/sing-box/common/lxmss"
	"github.com/sagernet/sing/common/buf"
)

// limitMSSLx lowers the MSS of the TCP SYNs over IPv6 among the packets on
// their way into the tunnel, while its QUIC connection is not known to be wide
// (lx: SPEC 197, S4, S5). Over HTTP/2 and HTTP/1.1 nothing changes (S7).
func (s *clientSession) limitMSSLx(packetBuffers []*buf.Buffer) {
	widePath := s.client.lx.WidePath
	if widePath == nil || s.datagrams == nil || widePath.Load() {
		return
	}
	for _, packetBuffer := range packetBuffers {
		lxmss.LowerIPv6(packetBuffer.Bytes(), lxmss.NarrowMSS)
	}
}
