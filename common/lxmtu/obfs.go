package lxmtu

import (
	"strconv"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
)

// The salt an obfuscation puts before every datagram: salamanderSaltLen of
// hysteria2 (gecko sends through salamander) and xplusSaltLen of hysteria,
// unexported in github.com/sagernet/sing-quic. A test compares them with what
// the pinned library sends.
const (
	salamanderOverhead = 8
	xplusOverhead      = 16
)

// obfs is the obfuscation of a QUIC proxy, the zero value for none.
type obfs struct {
	name     string
	overhead int
	// maxFrame is gecko's max_packet_size when set: the whole UDP payload of a
	// piece of a handshake packet, whatever initial_packet_size is. Its default,
	// 1200, is not above the QUIC minimum and needs no check of its own.
	maxFrame int
}

// obfsOf returns the obfuscation of a node. tuic has none.
func obfsOf(n *node) obfs {
	switch options := n.options.(type) {
	case *option.Hysteria2OutboundOptions:
		if options.Obfs == nil {
			return obfs{}
		}
		switch options.Obfs.Type {
		case C.Hysteria2ObfsTypeSalamander:
			return obfs{name: options.Obfs.Type, overhead: salamanderOverhead}
		case C.Hysteria2ObfsTypeGecko:
			return obfs{name: options.Obfs.Type, overhead: salamanderOverhead, maxFrame: options.Obfs.GeckoOptions.MaxPacketSize}
		}
	case *option.HysteriaOutboundOptions:
		if options.Obfs != "" {
			return obfs{overhead: xplusOverhead}
		}
	}
	return obfs{}
}

// String renders the obfuscation in a reason: " (obfs salamander 8)", or ""
// without one.
func (o obfs) String() string {
	if o.overhead == 0 {
		return ""
	}
	text := " (obfs "
	if o.name != "" {
		text += o.name + " "
	}
	return text + strconv.Itoa(o.overhead) + ")"
}

// quicSizeCeiling is the largest packet quic-go sends, by size or by search.
// The 1.15 library takes the obfuscation out of its 1452 bytes, except gecko's.
func quicSizeCeiling(o obfs) int {
	if o.name == C.Hysteria2ObfsTypeGecko {
		return QUICMaxPacketSize
	}
	return QUICMaxPacketSize - o.overhead
}

// frameWarning is the Warn of a gecko max_packet_size above what the tunnel
// below carries, "" when it fits.
func (o obfs) frameWarning(tag, below, server string, capacity int) string {
	limit := capacity - IPUDP(server)
	if o.maxFrame <= limit {
		return ""
	}
	return tag + " obfs " + o.name + " max_packet_size " + strconv.Itoa(o.maxFrame) + " does not fit (" + quicReason(below, server, obfs{}) + "; limit " + strconv.Itoa(limit) + "): some handshake packets will be fragmented"
}
