package lxmtu

import (
	"net/netip"
	"strconv"

	"github.com/sagernet/sing-box/option"
)

// ChromeParrotPacketSizeIPv4 / ChromeParrotPacketSizeIPv6 are the UDP payload
// of the packets a Chrome-parroting QUIC client sends to a v4 / v6 server:
// chromeInitialPacketSize and chromeInitialPacketSizeIPv6, unexported in
// chrome_parrot.go of github.com/sagernet/quic-go. With ChromeParrot quic-go
// puts them in place of the configured size. A test compares them with what
// the pinned library sends.
const (
	ChromeParrotPacketSizeIPv4 = 1250
	ChromeParrotPacketSizeIPv6 = 1230
)

// ChromeParrotPacketSize returns the packet size of a Chrome-parroting client
// towards server. With the outer IP+UDP headers it is 1278 for both families,
// plus the obfuscation, so whether it fits does not depend on what a domain resolves to.
func ChromeParrotPacketSize(server string) int {
	if Family(server) == FamilyIPv4 {
		return ChromeParrotPacketSizeIPv4
	}
	return ChromeParrotPacketSizeIPv6
}

// chromeParrotOptions returns the options of a node that imitates Chrome, nil
// for any other node. Of the QUIC proxies only hysteria2 can.
func chromeParrotOptions(n *node) *option.Hysteria2OutboundOptions {
	options, isHysteria2 := n.options.(*option.Hysteria2OutboundOptions)
	if !isHysteria2 || options.DisableChromeParrot {
		return nil
	}
	return options
}

// alignChromeParrot aligns a Chrome-parroting node over a tunnel that leaves
// it limit bytes. quic-go ignores the configured initial_packet_size of such
// a node, so an explicit one counts as absent, in fill too.
//
// The profile's packet fits: its size is written down as the effective one.
// It does not fit: the parrot is turned off and the limit applied, or the
// explicit size if it is lower. Below the QUIC minimum no packet fits, with
// the parrot or without, so the node is left alone with a Warn. PMTUD goes off as for any QUIC node, except
// where its search, which ends at quicSizeCeiling, cannot pass the limit.
func (r *Resolver) alignChromeParrot(n *node, options *option.Hysteria2OutboundOptions, limit int, reason string, decision Decision) Decision {
	if r.policy.Excepted(n.tag) {
		decision.Reason = "kept (excepted)"
		return decision
	}
	profile := ChromeParrotPacketSize(options.Server)
	size := profile
	if limit < profile {
		if limit < QUICMinPacketSize {
			decision.Reason = "kept (below the QUIC minimum)"
			decision.Warning = chromeParrotWarning(n.tag, profile, limit, reason)
			return decision
		}
		size = limit
		if decision.Explicit && int(decision.Configured) < size {
			size = int(decision.Configured)
		}
		options.DisableChromeParrot = true
		decision.ParrotDisabled = true
		decision.Reason = reason + "; chrome parrot off"
		if decision.Explicit && size != int(decision.Configured) {
			decision.Reason += ", " + strconv.Itoa(int(decision.Configured)) + " was not in force with it"
		}
		decision.Warning = n.tag + " chrome parrot turned off: its packet of " + strconv.Itoa(profile) + " bytes does not fit (" + reason + "; limit " + strconv.Itoa(limit) + "); initial_packet_size " + strconv.Itoa(size)
	} else {
		decision.ChromeParrot = true
		decision.Reason = "chrome parrot"
		if _, err := netip.ParseAddr(options.Server); err != nil {
			decision.Reason += ", " + strconv.Itoa(ChromeParrotPacketSizeIPv4) + " if the domain resolves to ipv4"
		}
		decision.Reason += "; " + reason
	}
	decision.Effective = uint32(size)
	options.InitialPacketSize = size
	if limit < quicSizeCeiling(obfsOf(n)) {
		decision.PMTUDDisabled = !options.DisablePathMTUDiscovery
		options.DisablePathMTUDiscovery = true
		decision.Reason += "; pmtud off"
	}
	decision.Changed = decision.Effective != decision.Configured || decision.PMTUDDisabled || decision.ParrotDisabled
	return decision
}

// chromeParrotWarnings is all ModeOff reports: the nodes whose Chrome packet
// does not fit the tunnel below, which leaves them silent. Nothing is written.
func (r *Resolver) chromeParrotWarnings() []Decision {
	var decisions []Decision
	for _, tag := range r.order {
		n := r.nodes[tag]
		options := chromeParrotOptions(n)
		if options == nil || r.policy.Excepted(tag) {
			continue
		}
		detour := detourOf(n.options)
		if detour == "" {
			continue
		}
		value, reason, _ := r.Capacity(detour)
		if value == Unlimited {
			continue
		}
		obfuscation := obfsOf(n)
		overhead := IPUDP(options.Server) + obfuscation.overhead
		limit, profile := value-overhead, ChromeParrotPacketSize(options.Server)
		if limit >= profile {
			continue
		}
		configured := uint32(options.InitialPacketSize)
		decisions = append(decisions, Decision{
			Tag: tag, Field: "initial_packet_size", Configured: configured, Effective: configured, Explicit: configured != 0,
			Below: detour, Overhead: overhead,
			Warning: chromeParrotWarning(tag, profile, limit, quicReason(reason, options.Server, obfuscation)),
		})
	}
	return decisions
}

// chromeParrotWarning is the Warn of a node left with a packet that does not fit.
func chromeParrotWarning(tag string, profile, limit int, reason string) string {
	return tag + " chrome parrot packet of " + strconv.Itoa(profile) + " bytes does not fit (" + reason + "; limit " + strconv.Itoa(limit) + ")"
}

// quicReason is the limit of a QUIC node in words: "detour warp[masque] mtu 1280
// − 36 ipv4 (obfs salamander 8)".
func quicReason(below, server string, o obfs) string {
	return "detour " + below + " − " + strconv.Itoa(IPUDP(server)+o.overhead) + " " + Family(server) + o.String()
}

func quicMinimumWarning(tag string, size, limit int) string {
	return tag + " initial_packet_size " + strconv.Itoa(size) + " will not fit: path limit " + strconv.Itoa(limit) + " is below the QUIC minimum " + strconv.Itoa(QUICMinPacketSize)
}
