# SPEC: 222 — DHT_SNIFFER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [SNIFF](../../FEATURES/016-SNIFF/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — Mainline DHT KRPC (BEP 5) over UDP is recognised under the upstream name `bittorrent` |
| Status | I (implemented) — in releases since `v1.15.0-lx.1-rc.19`; code, unit tests and tests of the default order. The live runs (a `direct` inbound, a VM with Transmission behind `tun`) were made before the sniffer took the name `bittorrent`, when it set `dht`; not run on a router |
| Branch | `lx-1.15` |
| Base | `dae81feb1` |
| Related | [016 SNIFF](../../FEATURES/016-SNIFF/FEATURE.md), [078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.md), [079](../079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md) |

**Touches:** two upstream files.

| File | What | Merge touch zone |
|------|------|------------------|
| `route/route.go` | `sniff.DHT` in `defaultPacketSniffers` before `UTP` | inside `lx:begin sniff-lx` |
| `route/rule/rule_action.go` | `sniff.DHT` in upstream's `case C.ProtocolBitTorrent` | one line with a `// lx:` marker |

New files: `common/sniff/dht_lx.go`, `common/sniff/dht_lx_test.go`,
`route/rule/rule_action_sniff_lx_test.go` and this task folder. `constant/protocol.go`,
`common/sniff/bittorrent.go`, every other upstream sniffer and upstream's documentation are not
changed: there is no new protocol name. Promises of other features are not affected.

## Why

Upstream's `bittorrent` sniffer covers the TCP handshake, uTP (BEP 29) and the UDP tracker
(BEP 15). Mainline DHT (KRPC, BEP 5), the peer search of torrent clients, had no name: on a router
its packets missed a `protocol: bittorrent` rule and went to the final outbound.

The fork gives these packets the name `bittorrent`. A separate name `dht` was considered and
refused:

- A DHT node gives other peers the address a packet came from as the address to download from.
  With DHT direct and the data through a VPN peers get the home address, so DHT and the data must
  take one route. A separate name invites the opposite.
- A torrent client usually sends DHT and uTP from one UDP port. With the default
  `udp_mapping: endpoint_independent` the `tun` inbound keeps everything from one source port as
  one flow and routes it by its first packet: with two names the route would depend on which
  packet came first.
- A `protocol: bittorrent` rule of an existing config catches DHT without an edit.
- The fork already extends an upstream name this way: `wireguard` runs upstream's sniffer and
  `sniff.WireGuardLx`.
- If upstream names DHT itself, the fork's sniffer is removed and configs do not change.

The price: a rule cannot separate DHT from the rest of the torrent traffic.

## Requirements

- R1. New file `common/sniff/dht_lx.go` with the packet sniffer
  `func DHT(ctx context.Context, metadata *adapter.InboundContext, packet []byte) error`,
  setting `metadata.Protocol = C.ProtocolBitTorrent`. No constant is added.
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
- R4. The sniffer runs in two places. By default: `sniff.DHT` in `defaultPacketSniffers` of
  `route/route.go`, inside `lx:begin sniff-lx`, before `UTP`. By name: `"sniffer": ["bittorrent"]`
  runs it next to upstream's `UTP` and `UDPTracker`, one marked line in
  `case C.ProtocolBitTorrent` of `route/rule/rule_action.go`. `"sniffer": ["dht"]` is an unknown
  sniffer and fails the load. Collisions: `'d'` = 0x64 does not pass uTP (`0x64 & 0x0F == 4`,
  version must be 1) nor UDPTracker (8-byte magic).
- R5. Upstream sniffers are not edited (P2 of FEATURE 016).
- R6. Tests and checks: `go test ./common/sniff/ ./route/...`, `go vet` of the touched packages,
  `gofmt`, `make -f Makefile.lx lx-build`; a KRPC datagram gets `bittorrent` in the default order
  and through the explicit name; non-DHT UDP (tracker bencode, QUIC, DNS) does not get it from this
  sniffer; witness and mutation are recorded by the rules of FEATURE 016.

## Acceptance criteria

- [x] Unit positives cover all KRPC forms; negatives cover tracker bencode, random `'d'`,
  truncations, invalid lengths, trailing bytes and non-dict; fuzz-style random check and zero
  allocation check pass.
- [x] Cross-order tests show the default packet list names DHT `bittorrent` and keeps WireGuard,
  uTP, UDPTracker, DNS and the other sniffers intact.
- [x] `TestSniffActionBitTorrentRunsDHT`: the explicit name `bittorrent` runs the DHT sniffer, the
  name `dht` is refused.
- [x] `go test ./common/sniff/ ./route/...` is green; `go vet ./common/sniff/ ./route/... ./constant/` is clean; `gofmt` is clean.
- [x] FEATURE 016, task docs, `docs-lx/lx-sniff.md`, `docs-lx/lx-config.md`, README and changelog
  are updated; `lx-docs-check` is clean.
- [ ] A live run with the name `bittorrent`: a torrent client behind a router, DHT and the data
  match one `protocol: bittorrent` rule.
