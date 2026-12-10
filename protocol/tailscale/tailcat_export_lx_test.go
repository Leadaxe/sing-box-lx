//go:build with_tailscale

package tailscale

import (
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/tailscale/net/packet"
	"github.com/sagernet/tailscale/wgengine/filter"
)

// SetTailcatUDPTimeoutForTestLx shortens the idle timeout of tailcat UDP
// sessions and returns the function that restores it. Test-only (SPEC 179).
func SetTailcatUDPTimeoutForTestLx(timeout time.Duration) func() {
	previous := tailcatUDPTimeoutLx
	tailcatUDPTimeoutLx = timeout
	return func() { tailcatUDPTimeoutLx = previous }
}

// InjectTailcatPacketForTestLx hands one raw IP packet to the netstack of a
// started tailcat inbound, where WireGuard delivers decrypted packets, with an
// allow-all packet filter. Test-only (SPEC 179).
func InjectTailcatPacketForTestLx(inbound adapter.Inbound, raw []byte, logf func(string, ...any)) {
	node := inbound.(*TailcatInbound).node.Load()
	wrapper := node.sys.Tun.Get()
	wrapper.SetFilter(filter.NewAllowAllForTest(logf))
	var parsed packet.Parsed
	parsed.Decode(raw)
	wrapper.PostFilterPacketInboundFromWireGuard(&parsed, wrapper)
}
