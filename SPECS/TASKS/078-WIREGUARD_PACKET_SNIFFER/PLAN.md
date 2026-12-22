# PLAN: 078 — WIREGUARD_PACKET_SNIFFER

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

> 🔀 The plan of the first implementation. On the 1.15 line upstream has its own `sniff.WireGuard`; our file holds `WireGuardLx` for the shapes it does not take ([SPEC.md](SPEC.md)).

## Decision

Do not touch upstream `bittorrent.go` (P2 of the SNIFF feature): put our own
sniffer with a stronger check in front of uTP. The shape of plain WG is fixed
by the protocol, so no heuristic is needed.

```go
// common/sniff/wireguard_lx.go
func WireGuard(_ context.Context, metadata *adapter.InboundContext, packet []byte) error {
	switch packet[0] {
	case 1: len == 148
	case 2: len == 92
	case 3: len == 64
	case 4: len >= 32 && (len-32)%16 == 0
	}
	metadata.Protocol = C.ProtocolWireGuard
}
```

## Upstream touch points (all under `lx:begin sniff-wireguard`)

| File | What | Why it cannot be done otherwise |
|------|------|---------------------------------|
| `constant/protocol.go` | `ProtocolWireGuard` | list of constants |
| `route/route.go` | `sniff.WireGuard` before `sniff.UTP` in `defaultPacketSniffers` | order dispatcher |
| `route/rule/rule_action.go` | `case C.ProtocolWireGuard` | dispatcher by name |
| `docs/configuration/route/sniff{,.zh}.md` | table row | upstream user documentation |

## Order

QUIC and STUN come earlier: they have a cryptographic/magic-cookie check,
and the `ip=quic` decoy ([SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md)) must win over any size. uTP comes right
after us: the only overlap of forms is `01 00` with length 148, and we take it.

## Risks

- Type 4 without a check of the reserved bytes: any packet `04 …` of length
  `32+16k` gets the name `wireguard`. The other sniffers of the default set do
  not claim `0x04` (uTP rejects version 4), so such a packet used to stay
  without a name; there is no regression.
- An upstream merge may reorder `defaultPacketSniffers` — the marker and the
  comment in `route.go` hold the order; see "Watch" in FEATURE 016.
