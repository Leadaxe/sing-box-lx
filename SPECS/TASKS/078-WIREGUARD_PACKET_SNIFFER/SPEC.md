# SPEC: 078 — WIREGUARD_PACKET_SNIFFER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [SNIFF](../../FEATURES/016-SNIFF/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — a new sniffer; also closes a false positive of the upstream uTP sniffer |
| Status | D (done) — code, unit tests, `lx-build` build, live run through the binary; not run on the router, in the field since `v1.14.0-lx.33` without complaints, closed by the owner 2026-09-24 |
| Branch | `lx` |
| Base | `3f1e8d710` (v1.14.0-lx.31) |
| Related | [009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) (found while checking `ip=quic` through the router 2026-09-05) |

**Touches:** `route/route.go` (default order, marker `lx:begin sniff-lx`),
`route/rule/rule_action.go` (one marked line in the `wireguard` branch);
`common/sniff/wireguard_lx.go` + test. The constant, the branch by name and the row in
`docs/configuration/route/sniff{,.zh}.md` are upstream's on the 1.15 line.
Promises of other features are not affected.

## Why

Before this task the first WireGuard packet was detected as `bittorrent`: that is what the upstream set of sniffers calls it, and
the flow followed the torrent rule. On a router running our core (RouteRich,
lx.29, `sniff(1s)` on `tun-in`) a plain-WireGuard handshake initiation from a
Mac to Proton gave `sniffed packet protocol: bittorrent` in the log and hit the
rule `protocol=bittorrent => direct-out`. The cause is the upstream `sniff.UTP`
(`common/sniff/bittorrent.go`): it accepts any packet of 20 bytes or more whose
first byte is `0x01` (uTP v1, ST_DATA) and whose second byte is `0x00` (no
extensions). A handshake initiation starts with `01 00 00 00` and at 148 bytes
always passes the check. The response (`02`) and the cookie (`03`) fail on
version, transport (`04`) too; the error happens only on the first packet of a
flow, and the sniffer decides the route by that packet.

The user also has no name by which to route the WireGuard of a device in the
LAN. A rule on port 51820 covers only the standard port and loses to the
bittorrent rule placed above it.

## What was done

Upstream has had its own WireGuard sniffer since `986559c54` (`sniff.WireGuard`, `common/sniff/wireguard.go`):
the handshake shapes, the hybrid ones included, with the first four bytes equal to the type. Ours,
`sniff.WireGuardLx`, stands after it and names the shapes upstream's does not take: types 1–3 with
non-zero reserved bytes (Cloudflare WARP) and transport data. It judges by datagram type and size
(the replacement — [155 §5a](../155-UPSTREAM_MIGRATION_1_15/SPEC.md), 2026-12-19):

| type | message | condition |
|------|---------|-----------|
| 1 | handshake initiation | `len == 148` |
| 2 | handshake response | `len == 92` |
| 3 | cookie reply | `len == 64` |
| 4 | transport data | `len >= 32 && (len-32) % 16 == 0` |

The rule for type 4 follows from the layout: a 16-byte header + a payload
padded to a multiple of 16 + a 16-byte Poly1305 tag; a keepalive is 32 bytes.
Type 4 is needed so that a flow started before the core restarted on the router
still gets a name. The reserved bytes after the type are not checked:
Cloudflare WARP writes a client id into them, and the shape is unambiguous
without them.

- Both sniffers set the protocol `wireguard` (`C.ProtocolWireGuard`).
- Default order: `DomainNameQuery, QUICClientHello, STUNMessage, WireGuard,
  TailscaleDisco, WireGuardLx, OpenVPN, IKE, SIP, UTP, …` — earlier than uTP,
  later than QUIC/STUN (their checks are stronger). The order is the default and
  has no option: with `sniff` without `sniffer: [...]`, a WireGuard handshake
  initiation gets `wireguard`, not `bittorrent`; the difference from upstream is
  the WARP and transport shapes ([FEATURE 016](../../FEATURES/016-SNIFF/FEATURE.md#difference-from-upstream-by-default)).
- `sniffer: ["wireguard"]` in the `sniff` action turns on both sniffers; `protocol: wireguard` in rules.
- AmneziaWG with non-default H1–H4 or S1–S4 is not recognised. If junk or a
  decoy comes first, the sniffer checks it: junk matches nothing, `ip=quic` is
  recognised as `quic` with the SNI from `id`.

## Acceptance criteria

- [x] Unit tests: 8 positive forms (incl. the WARP reserved bytes), 10 negative
  (uTP SYN/STATE, STUN, size shifts, a foreign type); a test that documents the
  uTP false positive and its removal by the order.
- [x] `go test ./common/sniff/ ./route/...` is green; `go vet` is clean.
- [x] `make -f Makefile.lx lx-build` builds; `sing-box check` accepts
  `sniffer: ["wireguard"]` and `protocol: wireguard`.
- [x] Live run: a `direct` inbound (udp) → `sniff` → an initiation to a live WG
  server: log `sniffed packet protocol: wireguard`, `match[1]
  protocol=wireguard`, the 92-byte handshake response came back; a uTP SYN
  through the same path — `bittorrent`.
- [x] Field run on the router: a WG flow from a LAN device hits the rule
  `protocol: wireguard` — not done; in the field since `v1.14.0-lx.33` without
  complaints, dropped by the owner 2026-09-24.

## Evidence (2026-09-05)

The router log with three flows from a Mac to `169.150.218.80:51820`:

```
sniffed packet protocol: quic, domain: telemost.yandex.ru → match[19] ru-domains → direct-out
sniffed packet protocol: quic, domain: apteka.ru          → match[19] ru-domains → direct-out
sniffed packet protocol: bittorrent                        → match[6] protocol=bittorrent → direct-out
```

The third line is a plain-WG initiation. The route did not change, because both
rules led to `direct-out`.
