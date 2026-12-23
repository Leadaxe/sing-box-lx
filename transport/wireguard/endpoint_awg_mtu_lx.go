package wireguard

import (
	"fmt"

	"github.com/sagernet/sing-box/common/lxmtu"
)

// awgMTU returns the configured MTU of the endpoint adjusted for AmneziaWG's
// s4: an unset one becomes 1280, a set one is kept and warned about when it is
// too high. Without s4 it returns options.MTU as is and NewEndpoint applies
// upstream's default. lx: awg.
//
// No build tag: without with_awg an endpoint with s4 never gets here, as
// awgIpcLines has rejected it.
func awgMTU(options EndpointOptions) uint32 {
	// AmneziaWG's s4 prepends junk bytes to every transport (data) message, so an
	// AWG endpoint needs a lower MTU than plain WireGuard (see docs-lx/lx-config.md
	// §2). s3 pads only cookie-reply messages (device.paddings.cookie), never data
	// packets, so it is NOT part of the per-transport overhead (SPEC 022 #8).
	// awgJunk = the per-transport-packet overhead = s4.
	awgJunk := options.AmneziaWG.S4
	if options.MTU == 0 {
		// When AWG junk is active the plain 1408 default already overflows the
		// path, so fall back to the recommended AWG client MTU instead of shipping
		// (and then warning about) a value we picked ourselves.
		if awgJunk > 0 {
			options.MTU = lxmtu.DefaultAWGMTU // lx: SPEC 120 — the alignment counts from the same number
		}
	}
	// Warn when an explicitly-set MTU is still too high for the junk overhead: the
	// handshake succeeds but transport packets fail with EMSGSIZE ("sendmsg:
	// message too long"). The path budget assumes a conservative 1492-byte (PPPoE)
	// path; raw Ethernet is 1500.
	if awgJunk > 0 {
		const pathMTU = 1492
		const wgOverhead = 28 + 32 // UDP/IP + WireGuard transport header
		if budget := pathMTU - wgOverhead - int(awgJunk); int(options.MTU) > budget {
			options.Logger.Warn(fmt.Sprintf(
				"amneziawg: mtu %d may be too high for s4 junk (%d bytes); "+
					"transport packets can exceed a %d-byte path and fail with "+
					"\"message too long\". Consider mtu <= %d (or 1280). See docs-lx/lx-config.md",
				options.MTU, awgJunk, pathMTU, budget,
			))
		}
	}
	return options.MTU
}
