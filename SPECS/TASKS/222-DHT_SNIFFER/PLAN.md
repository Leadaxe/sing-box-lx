# PLAN: 222 — DHT_SNIFFER

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## Decision

Do not edit upstream `common/sniff/bittorrent.go` (P2 of FEATURE 016). Add a separate
`common/sniff/dht_lx.go` with a strict KRPC envelope check that sets the upstream name
`bittorrent`, and run it next to upstream's `UTP` and `UDPTracker`: in the default UDP list before
`sniff.UTP` and under the explicit sniffer name `bittorrent`. No protocol name is added; the
reasons are in the [SPEC](SPEC.md#why).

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

DHT, uTP and UDPTracker set the same name, so their order among themselves does not change a
route.

## Upstream touch points

| File | What | Why it cannot be elsewhere |
|------|------|----------------------------|
| `route/route.go` | `sniff.DHT` in `defaultPacketSniffers` before `UTP`, inside `lx:begin sniff-lx` | the dispatcher of the default order |
| `route/rule/rule_action.go` | `sniff.DHT` in `case C.ProtocolBitTorrent`, one line with a `// lx:` marker | the dispatcher by sniffer name |

## Risks

- A valid non-DHT bencode dictionary over UDP with `t`, `y` and a 20-byte `id` in `a`/`r` would be
  named `bittorrent`; other bencoded UDP (a tracker response) has no KRPC envelope. The check is
  deliberately strict about the whole packet and the id length.
- A config that rejects `bittorrent` begins to reject DHT too. This is the intended meaning of the
  name and is written in the changelog.
- An upstream merge may reorder `defaultPacketSniffers` or rewrite `case C.ProtocolBitTorrent`; the
  marked block, the marked line and `TestSniffActionBitTorrentRunsDHT` hold both places.
