# PLAN: 222 — DHT_SNIFFER

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## Decision

Do not edit upstream `common/sniff/bittorrent.go` (P2 of FEATURE 016). Add a separate
`common/sniff/dht_lx.go` with a strict KRPC envelope check and place `sniff.DHT` in the
default UDP list after `sniff.SIP` and before `sniff.UTP`.

## Parser

The parser works on the datagram in place and allocates nothing:

1. Require `len >= 2` and `packet[0] == 'd'`.
2. Walk the top-level bencode dictionary: parse each byte-string key with bounded length,
   validate and skip the value (`dhtSkipValue`: int, bytes, list, dict; depth limit 16),
   remember spans for `t`, `y`, `a`, `q`, `r`, `e` and reject duplicate top-level keys.
3. Require the dictionary to end exactly at `len(packet)` (no trailing bytes).
4. Require non-empty bytes `t`, and `y` of one byte: `q`, `r` or `e`.
5. For `y=q`: require non-empty bytes `q` and dictionary `a` with exactly one 20-byte `id`.
6. For `y=r`: require dictionary `r` with exactly one 20-byte `id`.
7. For `y=e`: require error list `e` of exactly two elements: an integer code and a byte-string message.

All failures return `os.ErrInvalid`. The method name `q` is not whitelisted; the 20-byte `id` in
`a`/`r` separates KRPC from other bencoded UDP such as tracker responses, and key order is
arbitrary.

## Order and collisions

`defaultPacketSniffers`: `DomainNameQuery`, `QUICClientHello`, `STUNMessage`, `WireGuard`,
`TailscaleDisco`, `WireGuardLx`, `OpenVPN`, `IKE`, `SIP`, **`DHT`**, `UTP`, `UDPTracker`,
`DTLSRecord`, `NTP`.

DHT starts with `'d'` (0x64):

- uTP reads the low nibble as version and requires 1 (`0x64 & 0x0F == 4`), so uTP rejects it;
- UDPTracker requires the 8-byte magic of BEP 15, not a bencode dictionary;
- DNS is earlier in the default order (a DNS ID may start with 0x64) and QUIC is earlier too;
- a bencoded tracker response starts with `'d'` as well, but lacks `t`/`y` and is rejected by DHT.

## Upstream touch points (all under `lx:begin sniff-lx`)

| File | What | Why it cannot be done otherwise |
|------|------|---------------------------------|
| `constant/protocol.go` | `ProtocolDHT` | list of protocol names |
| `route/route.go` | `sniff.DHT` in `defaultPacketSniffers` before `UTP` | order dispatcher |
| `route/rule/rule_action.go` | `case C.ProtocolDHT` | dispatcher by sniffer name |
| `docs/configuration/route/sniff{,.zh}.md` | table row `dht` | upstream user documentation |

## Risks

- A valid bencoded non-DHT UDP dictionary with `t`, `y` and a 20-byte `id` in `a`/`r` would be
  named `dht`; other bencoded UDP (tracker response) does not have the KRPC envelope. The check
  is still intentionally strict about the whole packet and the id length.
- An upstream merge may reorder `defaultPacketSniffers`; the marked block and its comment in
  `route.go` hold the position (before `UTP`).
