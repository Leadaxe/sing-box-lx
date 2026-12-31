# SPEC: 222 — DHT_SNIFFER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [SNIFF](../../FEATURES/016-SNIFF/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — a new UDP sniffer `dht` for Mainline DHT KRPC (BEP 5) |
| Status | I (implemented) — code, unit tests, `lx-build`, `sing-box check` and a live run through the binary's `direct` inbound; not run on a router |
| Branch | `lx-1.15` |
| Base | `dae81feb1` |
| Related | [016 SNIFF](../../FEATURES/016-SNIFF/FEATURE.md), [078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.md), [079](../079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md) |

**Touches:** only marked `// lx:begin sniff-lx` blocks in upstream files and the upstream
sniff table:

| File | What | Merge touch zone |
|------|------|------------------|
| `constant/protocol.go` | add `ProtocolDHT = "dht"` | inside `lx:begin sniff-lx` |
| `route/rule/rule_action.go` | add `case C.ProtocolDHT` with `sniff.DHT` | inside `lx:begin sniff-lx` |
| `route/route.go` | add `sniff.DHT` to `defaultPacketSniffers` after `SIP`, before `UTP` | inside `lx:begin sniff-lx` |
| `docs/configuration/route/sniff.md` | table row `dht` | one table row near the other fork sniffers |
| `docs/configuration/route/sniff.zh.md` | table row `dht` | one table row near the other fork sniffers |

New files only: `common/sniff/dht_lx.go`, `common/sniff/dht_lx_test.go`, this task folder and
documentation updates. `common/sniff/bittorrent.go` and every other upstream sniffer are not
changed. Promises of other features are not affected.

## Why

Upstream's `bittorrent` sniffer covers only the TCP handshake, uTP (BEP 29) and the UDP tracker
(BEP 15). Mainline DHT (KRPC, BEP 5) is bencode over UDP and had no name: on a router its packets
went to the final outbound instead of a `protocol: dht` rule (for example, direct). The fork
needs a separate protocol name `dht` so a rule `{"protocol": "dht"}` can route DHT traffic
directly without catching other bencoded UDP such as tracker responses.

## Requirements

- R1. New file `common/sniff/dht_lx.go` with the packet sniffer signature
  `func DHT(ctx context.Context, metadata *adapter.InboundContext, packet []byte) error`,
  setting `metadata.Protocol = C.ProtocolDHT` (`ProtocolDHT = "dht"`).
- R2. Strict detection, no panics, no allocations or regular expressions on the hot path:
  - the first byte is `'d'` (bencode dictionary); every length prefix is checked against the
    packet boundary;
  - only the top-level bencode dictionary is interpreted, correctly skipping int/bytes/list/dict
    values with a depth limit;
  - mandatory keys: non-empty bytes `t`, and `y` exactly `q`/`r`/`e`;
  - for `y=q`: dictionary `a` with a 20-byte `id`, and non-empty string/method `q` (no method
    whitelist); for `y=r`: dictionary `r` with a 20-byte `id`; for `y=e`: error list `e` of exactly two elements, an integer code and a byte-string message;
  - key order is arbitrary, unknown top-level keys are skipped as valid bencode;
  - any mismatch, truncation, garbage or trailing bytes returns `os.ErrInvalid` (a UDP sniffer
    sees the whole first datagram).
- R3. Positive vectors: ping, find_node, get_peers, announce_peer, responses with token/values/nodes,
  error. Negative vectors: tracker bencode response (`d8:interval...`), random bytes starting
  with `'d'`, truncated packets, bad lengths, trailing bytes, non-dict.
- R4. Register the name and default order per fork rules: `constant/protocol.go`,
  `route/rule/rule_action.go`, `route/route.go` inside `lx:begin sniff-lx`. DHT stands after the
  strong-shape sniffers (`dns`, `quic`, `stun`, `wireguard`, `tailscale-disco`, `openvpn`, `ike`,
  `sip`) and before `bittorrent`/`UTP`; collisions: `'d'` = 0x64 does not pass uTP (`0x64 & 0x0F == 4`,
  version must be 1) nor UDPTracker (8-byte magic).
- R5. Upstream sniffers are not edited (P2 of FEATURE 016); DHT is not mixed into
  `bittorrent` and has its own name `dht`.
- R6. Tests and checks: `go test ./common/sniff/ ./route/...`, `go vet ./...`, `gofmt`,
  `make -f Makefile.lx lx-build`, `sing-box check` accepts `{"action":"sniff","sniffer":["dht"]}`
  and `{"protocol":"dht",...}`; a live UDP KRPC packet through an inbound yields the debug line
  `sniffed packet protocol: dht` and matches the `protocol=dht` rule; non-DHT UDP (QUIC/DNS) is
  not labelled `dht`; witness and mutation are recorded by the rules of FEATURE 016.

## Acceptance criteria

- [x] Unit positives cover all KRPC forms; negatives cover tracker bencode, random `'d'`,
  truncations, invalid lengths, trailing bytes and non-dict; fuzz-style random check and zero
  allocation check pass.
- [x] Cross-order tests show the default packet list names DHT and keeps WireGuard, uTP,
  UDPTracker, DNS and the other sniffers intact.
- [x] `go test ./common/sniff/ ./route/...` is green; `go vet ./common/sniff/ ./route/...` is clean (`go vet ./...` has only two pre-existing `unsafe.Pointer` findings outside the touched packages); `gofmt` is clean.
- [x] `make -f Makefile.lx lx-build` builds; `sing-box check` accepts the explicit `dht` sniffer
  and `protocol: dht` rule.
- [x] Live run through a `direct` inbound: a KRPC ping is logged as `sniffed packet protocol: dht`
  and hits `protocol=dht`; DNS and QUIC datagrams are not labelled `dht`.
- [x] FEATURE 016, task docs, `docs-lx/lx-sniff.md`, `docs/configuration/route/sniff.md`,
  `docs-lx/lx-config.md`, README and changelog are updated; `lx-docs-check` is clean.
