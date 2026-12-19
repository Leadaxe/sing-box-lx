package sniff

// lx: SPEC 078 — the WireGuard shapes upstream's sniffer (wireguard.go) does
// not take, kept so a flow is named as it was before upstream had one:
//
//	type 1/2 with non-zero reserved bytes — Cloudflare WARP writes a client id
//	         there; upstream requires the whole first word to be the type;
//	type 4   transport data, >= 32 B, (len-32) % 16 == 0 — upstream takes it
//	         only inside a Tailscale peer relay.
//
// Runs after upstream's WireGuard sniffer, so whatever that one names is
// left to it. AmneziaWG with non-default H1–H4 or S1–S4 deliberately does
// not match — hiding the shape is what those knobs are for.

import (
	"context"
	"os"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
)

const wireGuardTransportMinSizeLx = 32 // 16-byte header + empty padded payload + 16-byte tag

// WireGuardLx detects a plain-WireGuard datagram by message type and size,
// the reserved bytes ignored.
func WireGuardLx(_ context.Context, metadata *adapter.InboundContext, packet []byte) error {
	if len(packet) < 4 {
		return os.ErrInvalid
	}
	switch packet[0] {
	case wireGuardInitiationType:
		if len(packet) != wireGuardInitiationSize {
			return os.ErrInvalid
		}
	case wireGuardResponseType:
		if len(packet) != wireGuardResponseSize {
			return os.ErrInvalid
		}
	case wireGuardCookieReplyType:
		if len(packet) != wireGuardCookieReplySize {
			return os.ErrInvalid
		}
	case wireGuardTransportType:
		if len(packet) < wireGuardTransportMinSizeLx || (len(packet)-wireGuardTransportMinSizeLx)%16 != 0 {
			return os.ErrInvalid
		}
	default:
		return os.ErrInvalid
	}
	metadata.Protocol = C.ProtocolWireGuard
	return nil
}
