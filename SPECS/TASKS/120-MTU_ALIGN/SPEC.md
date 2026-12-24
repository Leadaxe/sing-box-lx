# SPEC: 120 — MTU_ALIGN

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [CHAIN](../../FEATURES/015-CHAIN/FEATURE.md) · [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — aligning the `mtu` and the QUIC packet size of a node that sits above an IP tunnel with the `detour` path |
| Status | D (done) — in releases: the mechanism since lx.14, the stream-protocol boundary, the 1280 floor and `s4` since lx.26, the key in the `lx.detour` block since lx.37. The field case [144](HISTORY.md#task-144) (criterion 10) is not verified on a device; the tail of issue #37 waits for the reporter's log |
| Build tag | none: the `common/lxmtu` package and the pre-pass in `box_lx.go` are always in the build; `chain` hops are behind `with_lx_chain` |
| Request | [Leadaxe/sing-box-lx#37](https://github.com/Leadaxe/sing-box-lx/issues/37) — hysteria2 through a `detour` to masque (WARP) is silent with an IPv6 server |
| Related | [FEATURE 015](../../FEATURES/015-CHAIN/FEATURE.md) · [FEATURE 009](../../FEATURES/009-MASQUE_WARP/FEATURE.md) (masque below) · [165](../073-CHAIN/HISTORY.md#task-165) (the `lx.detour` block, chain hops, change records) · [073](../073-CHAIN/HISTORY.md#task-073) (the first chain MTU logic) · [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md) (the outer QUIC of masque) · [028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) (DF cleared on the outer socket) · [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md) (the root `lx` block) · [107](../107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md) · [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) · [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) (not this line: receiving through a stream `detour`) |
| Consolidated from | [120](HISTORY.md#task-120) (2026-10) · [144](HISTORY.md#task-144) (2026-10) |

This consolidated task collects everything done on path MTU alignment: the common mechanism ([120](HISTORY.md#task-120)) and the corrections to the capacity model ([144](HISTORY.md#task-144)). New changes in this area go here too: new behavior is an edit of this SPEC.md plus a record in [HISTORY.md](HISTORY.md), not a new number (owner's decision 2026-12-08).

## Contents

- [1. What the core does](#1-what-the-core-does)
- [2. The config knob](#2-the-config-knob)
- [3. Capacity of the node below](#3-capacity-of-the-node-below)
- [4. What the node above receives](#4-what-the-node-above-receives)
- [5. Groups and dynamics](#5-groups-and-dynamics)
- [6. masque below](#6-masque-below)
- [7. Observability](#7-observability)
- [8. Limits](#8-limits)
- [9. How it was verified](#9-how-it-was-verified)
- [10. Open](#10-open)

## 1. What the core does

A node can sit above an IP tunnel: through `detour`, through a group under `detour`, or as a node at a `chain` position whose `detour` the chain rewrote to its hop. Such a node gets a packet size that fits into that tunnel: for a tunnel, `mtu`; for a QUIC proxy, `initial_packet_size` together with `disable_path_mtu_discovery: true`. Without this, quic-go inside hysteria2 sends 1328-byte packets over IPv6 into a tunnel with `mtu` 1280, the tunnel cuts them into fragments, and WARP loses them ([120 §1.1](HISTORY.md#task-120)).

The computation runs once at start, from the config, before the nodes are created. The order in `applyLXOptions` (`box_lx.go`): parsing the `lx` block, rewriting `detour` by chains ([165](../073-CHAIN/HISTORY.md#task-165)), checking `except_outbounds`, alignment (`alignPathMTU`), then the `sniff_guard` graph. Alignment edits copies of the option structs (`copyAlignable`): the upstream constructors of hysteria2, tuic, hysteria, wireguard and masque read the already aligned values, while the config "as written" for `GetRunningConfig` stays untouched. The mechanism touches no upstream files.

Values are only lowered; the one exception is the packet size of hysteria2 with the Chrome imitation, which the profile fixes (§4). Every changed field is visible in the start log and in `GetOutboundConfig` (§7).

## 2. The config knob

The key lives in the `lx.detour` block, shared with the `strip` filters ([165](../073-CHAIN/HISTORY.md#task-165); reference — [lx-block.md](../../../docs-lx/lx-block.md#lxdetourmtu_align--path-mtu--packet-size-alignment)):

```jsonc
"lx": { "detour": { "mtu_align": "clamp", "except_outbounds": ["my-wg"] } }
```

| `lx.detour` | `mtu_align` |
|---|---|
| absent / `true` | `clamp` |
| `false` | `off` |
| object | as written; without the key — `clamp` |

`mtu_align` is a string, one of the modes:

| Mode | Field not set | Set explicitly and above the limit | Set explicitly and fits |
|---|---|---|---|
| `off` | untouched | untouched | untouched |
| `fill` | the limit is filled in | untouched; Warn "does not fit" | untouched |
| `clamp` (default) | the limit is filled in | lowered to the limit; the log has was → became and the reason | untouched |

No mode raises values ([120 §2.3](HISTORY.md#task-120)). Hysteria2 with the Chrome imitation has rules of its own in all three modes (§4). A tunnel without `mtu` carries the type default (WG 1408, WG with `s4` 1280, masque 1280, 1300 with `profile: cloudflare`) as a non-explicit value: in `fill` such a default is lowered if it does not fit, and if it fits it is not written into the config ([report 120, deviations](HISTORY.md#task-120-implementation-report)).

`except_outbounds` is a list of tags (or one tag as a string) that are not aligned in any mode and not filtered by `strip`.

Load errors:

- an unknown mode — `lx.detour.mtu_align must be "off", "fill" or "clamp"`;
- an unknown tag in `except_outbounds` — `lx.detour.except_outbounds: unknown outbound/endpoint tag: …`, in any mode, `off` too;
- the root `lx.mtu_align` in any form — an error pointing to the new place. The earlier object form `{mode, except}` is in the record [120 §2.3](HISTORY.md#task-120).

## 3. Capacity of the node below

Capacity is how many bytes of an IP packet a node will carry for the node above it. Only IP tunnels, groups and chain hops pass capacity upward; any other node is a boundary, whatever lies under its `detour` ([144 §2.1](HISTORY.md#task-144)). There is no classification by protocol: a new type from upstream is automatically a boundary.

| Node below | Capacity |
|---|---|
| the endpoints `wireguard`, `masque-client`, `openvpn-client`, `openconnect` | the effective `mtu` — after its own alignment, recursively downward. For `openvpn-client` and `openconnect` without `mtu` — no limit: what value they negotiate is unknown. A `masque-client` that may use HTTP/3 (`version` not set or 3) carries at most 1408 ([196 R7](../196-MASQUE_H3_MTU_LIMIT/SPEC.md)) |
| `tailscale` endpoint | `system_interface_mtu`, otherwise 1280 |
| `selector`, `urltest` | the minimum over all members, recursively (§5) |
| chain hop `<chain>#<i>` | the minimum of its own position and the hop below: a position may be disabled or select `direct`, and the node above must fit in any state; hop 0 — its position |
| `chain` as a `detour` target | the same as its top hop |
| everything else: `direct`, any proxy with or without `detour` | no limit |

Why a proxy is a boundary. Stream proxies (`vless`, `vmess`, `trojan`, `anytls`, `trusttunnel`, `tuic` in `quic`, UoT, `multiplex`) deliver the datagram of the node above whole, and the TCP under them takes its own MSS; `hysteria`, `hysteria2`, `tuic` in `native` cut and reassemble themselves. The earlier model passed capacity through any node with a `detour` and squeezed a tunnel below 1280 where there is no restriction — the field case [144 §1](HISTORY.md#task-144).

An unknown tag and a `detour` loop give "no limit": the regular dependency check rejects them at start.

## 4. What the node above receives

`ipudp` = 28 for an IPv4 server, 48 for IPv6. The family is taken from `server`, for a WG endpoint from `peers[0].address`; a domain or an unparsed address counts as IPv6.

| Node above | Field | Limit | Overhead v4 / v6 |
|---|---|---|---|
| `wireguard` endpoint | `mtu` | `capacity − 32 − s4 − ipudp` | 60 / 80, plus `s4` |
| `masque-client` | `mtu` | `capacity − 51 − ipudp` | 79 / 99 |
| `tuic`, `hysteria`, `hysteria2` with `disable_chrome_parrot: true` | `initial_packet_size` and `disable_path_mtu_discovery: true` | `capacity − ipudp − obfs`, clamp [1200, 1452] | 28 / 48, plus `obfs` |
| `hysteria2` with the Chrome imitation (the default) | the same | the size of the profile: 1250 for an IPv4 server, 1230 for IPv6 | — |
| `openvpn-client`, `openconnect` | — | not derived; Warn if there is capacity under the node | unknown |

- **`s4`.** In AmneziaWG 2.0 the transport padding `s4` goes before every data packet and is part of the overhead; `h1`–`h4`, `jc`/`jmin`/`jmax`, `s1`–`s3`, I1–I5 do not change the size of data packets ([144 §1.3, §2.3](HISTORY.md#task-144)). A WG endpoint with `s4` and without `mtu` runs at 1280, and the computation takes the same number: one constant, `lxmtu.DefaultAWGMTU`, serves the endpoint and the alignment.
- **`obfs`.** An obfuscation puts its salt before every packet: `salamander` and `gecko` of hysteria2 8 bytes, `obfs` of hysteria 16; TUIC has none. The salt is part of the overhead, for the Chrome profile too. The numbers are unexported in sing-quic; `TestObfsOverheadMatchesLibrary` compares ours with what the library sends.
  - `gecko` also cuts every handshake packet into 2–8 pieces and pads each up to `max_packet_size` (1200 by default). That is the whole size of a piece without the IP and UDP headers, not an addition, and `initial_packet_size` does not change it. If it is above `capacity − ipudp`, `fill` and `clamp` log a Warn; the value stays.
  - The largest packet quic-go sends is 1452 bytes; the library of the 1.15 line takes the salt of `salamander` and of hysteria out of it (1444 and 1436), and the upper bound there is lowered the same way.
- **51 for masque** — the QUIC header, the AEAD tag, the DATAGRAM frame and the context-id; upstream has the same number (`QUICPacketOverhead` in `transport/masque/session.go`) ([120 §2.2](HISTORY.md#task-120)).
- **The IPv6 floor.** A tunnel that carries IPv6 inside is not aligned below 1280: it is the minimum MTU of IPv6, and a narrower tunnel breaks it — on the 1.15 line sing-tun forwards no IPv6 flow into such a tunnel (`flow_dispatch.go`), on 1.14 gVisor silently does not bring up an IPv6 endpoint — and dead IPv6 inside a tunnel is worse than fragments ([144 §2.2](HISTORY.md#task-144)). A WG endpoint with an IPv6 prefix in `address` carries IPv6, and `masque-client` always does. If the path leaves less than 1280, the tunnel gets 1280 and a Warn: the outer packets will be cut. A tunnel with only IPv4 inside is aligned below 1280 too. An explicit `mtu` below 1280 is never raised.
- **The QUIC minimum.** If the limit of a QUIC node without the Chrome imitation is below 1200 (a tunnel with `mtu` < 1248 under an IPv6 server), 1200 is set and a Warn is logged: the packet will not fit, but QUIC cannot go below the minimum.
- **PMTUD.** quic-go can only do the starting size and a search upward to 1452. Under a tunnel over IPv6 the probes are lost, over IPv4 they "pass" through fragmentation, and every packet travels as two. So PMTUD is turned off together with the written `initial_packet_size`. An explicit `initial_packet_size` that fits is not touched, nor is PMTUD; one that does not fit is lowered in `clamp` and PMTUD is turned off ([120 §2.4, §6.2](HISTORY.md#task-120)).
- **Hysteria2 and the Chrome imitation.** With `disable_chrome_parrot` not set, quic-go puts the size of the Chrome profile in place of `initial_packet_size`, whatever is configured: 1250 for an IPv4 server, 1230 for IPv6, 1278 bytes on the wire in both cases, 1286 with `salamander` or `gecko`. An explicit `initial_packet_size` of such a node is not in force, so it counts as not set, in `fill` too.
  - The profile fits the tunnel (capacity 1278 and more, with `obfs` 1286): the size of the profile is written as the effective one, with the reason `chrome parrot`. For a domain it is 1230, and the reason adds that it is 1250 if the domain resolves to IPv4.
  - It does not fit: `fill` and `clamp` turn the imitation off (`disable_chrome_parrot: true`) and set the computed limit, or the explicit size if that is lower; a Warn goes to the log. `off` changes nothing and only warns. If the limit is below the QUIC minimum, 1200, no packet fits without the imitation either: `fill` and `clamp` leave the node as is, too, with the same single Warn. A node in `except_outbounds` is not touched, without a Warn.
  - PMTUD is turned off for such a node for the same reason as above; it stays on only where the limit is not below the largest packet of quic-go (1452), since the search cannot go past it.
  - TUIC and Hysteria have no such imitation on either line. The numbers are unexported in quic-go; `TestChromeParrotPacketSizeMatchesLibrary` compares ours with the first packet the library sends.
- If the capacity is less than the overhead, the node is not aligned and a Warn goes to the log.

For default WARP (`profile: cloudflare` without `mtu`, 1300) TUIC gets 1252 with an IPv6 server and 1272 with IPv4; with `mtu` 1280, 1232 and 1252. Hysteria2 with the Chrome imitation is at 1230 and 1250.

## 5. Groups and dynamics

Under a group the minimum over all members is taken at start; when a `selector` or `urltest` switches, the value is not recomputed. The QUIC packet size is fixed when the client is created in sing-quic, the WG device MTU when the device is created, and a live connection does not move to the new path. The minimum is the only value with which a node works in any group state without being recreated ([120 §2.5](HISTORY.md#task-120)). The cost on a wide group member is up to 200 bytes per packet (1452 → 1252) and PMTUD off. The way out for those it bothers: an explicit value in `fill`, a tag in `except_outbounds`, or `off`.

## 6. masque below

The outer QUIC of masque starts with `InitialPacketSize` = `mtu + 51`, computed from the already aligned `mtu` (`protocol/masque/client.go`); `initial_packet_size` in the node wins. With the earlier constant 1242 the quic-go datagram budget (1205) did not hold an inner packet of 1280 with a context-id, and for the first ≈ 6 RTT after the tunnel came up such packets were silently lost ([120 §1.3, §2.6](HISTORY.md#task-120)).

ICMP Packet Too Big names the actual datagram budget minus the context-id (`writePackets` in `transport/masque/session.go`), and over HTTP/3 a packet above 1408 gets 1408 ([196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md)). A budget below 1280 ends the session with an error: the IPv6 stack will not go below the minimum.

This is `masque-client` of the 1.15 line; the `masque` outbound of 1.14 clamps the initial size to [1200, 1452] and never names less than 1280.

## 7. Observability

At start there is one Info line per changed field, warnings are Warn. The reason names the tunnel below, the group through which the minimum came, the overhead, `s4`, `obfs` and the floor:

```
mtu_align: tuic initial_packet_size → 1232 (detour warp[masque] mtu 1280 − 48 ipv6; pmtud off)
mtu_align: hy2 initial_packet_size → 1230 (chrome parrot; detour warp[masque] mtu 1280 − 48 ipv6; pmtud off)
mtu_align: hy2 initial_packet_size 1400 → 1242 replaced (detour wg-in[wireguard] mtu 1270 − 28 ipv4; chrome parrot off, 1400 was not in force with it; pmtud off)
mtu_align: hy2 chrome parrot turned off: its packet of 1250 bytes does not fit (detour wg-in[wireguard] mtu 1270 − 28 ipv4; limit 1242); initial_packet_size 1242
mtu_align: hy2-obfs initial_packet_size → 1244 (detour warp[masque] mtu 1280 − 36 ipv4 (obfs salamander 8); pmtud off)
mtu_align: wg-exit mtu 1420 → 1328 clamped (detour wg-in[wireguard] mtu 1408 − 80 ipv4 (s4 20))
mtu_align: wg-exit mtu 1408 → 1280 (default) (detour wg-in[wireguard] mtu 1280 − 60 ipv4; floor 1280)
mtu_align: wg-exit mtu 1280 is above the path: detour wg-in[wireguard] mtu 1280 − 60 ipv4; floor 1280 leaves 1220 bytes, below the IPv6 minimum 1280; outer packets will be fragmented
```

An explicit value lowered in `clamp` is marked `clamped`; one that was not in force because of the Chrome imitation is `replaced` when the imitation is turned off, in `fill` too; a filled-in default is `(default)`. Through a boundary (§3) there is no decision, so no lines either. In `off` the log is silent, except for one Warn per node: the packet of a hysteria2 with the Chrome imitation does not fit the tunnel (`… chrome parrot packet of 1250 bytes does not fit …`).

Every changed field is an entry in `changes` of `GetOutboundConfig(tag)` with `by.type: mtu_align`, the mode, the node below (`below`), the overhead and the same reason as in the log line; a QUIC node has up to three entries, one per changed field: `initial_packet_size`, `disable_path_mtu_discovery` and, when the imitation was turned off, `disable_chrome_parrot`; with an explicit size equal to the one of the profile there is one, `disable_path_mtu_discovery` ([165](../073-CHAIN/HISTORY.md#task-165)). A node at a chain position gets the rewrite entry `chain_rewrite` first, then `mtu_align`.

## 8. Limits

- The "server → client" direction is not controlled from our side; receiving is not limited by `mtu` (measurement [120 §9](HISTORY.md#task-120): a downstream IPv6 packet of 1367 bytes arrives with `mtu` 1280).
- Passing the restriction through `shadowsocks` and `socks` over UDP with their own `detour` to a tunnel is not aligned: they pass datagrams as is, and a class table for all protocols with a check on every sync does not pay off. The way out is an explicit `mtu` on the upper tunnel (owner's decision 2026-10-31, [144 §5](HISTORY.md#task-144)).
- Dynamic MTU on a group switch is not done (owner's decision 2026-10-31): return to it when there is a live case.
- Not aligned: xhttp over h3 and naive (cronet) — their own QUIC transport; `openvpn-client`, `openconnect` and `tailscale` as upper nodes; the legacy `wireguard` outbound (a stub in the tree, only the endpoint is aligned).
- The TUN inbound is not part of the computation: the core opens TCP from applications anew with its own MSS, and the UDP size is set by the application.
- The server side is out of scope.

## 9. How it was verified

- Units of `common/lxmtu`: formulas and families (`TestTable`), modes (`TestParseMode`, `TestApply`, `TestResolverExplicitModes`), log lines (`TestDecisionString`), QUIC over a tunnel, tunnel over a tunnel, groups, the proxy boundary with the field case [144 §1](HISTORY.md#task-144) (`TestResolverProxyBoundary`), the floor (`TestResolverFloor`), `s4` (`TestResolverAWGPadding`, `TestResolverAWGDefaultMTU`), the Chrome imitation (`TestResolverChromeParrot…`, `TestChromeParrotPacketSizeMatchesLibrary`), `obfs` (`TestResolverObfs`, `TestResolverObfsCeiling`, `TestObfsOverheadMatchesLibrary`), a loop, warnings, chain hops (`TestResolverМ2ChainHop`).
- The pre-pass: `box_lx_mtu_test.go` — the config of #37 (IPv6 server → 1230 of the profile with PMTUD off and the exact log line; without the imitation 1232, IPv4 → 1252, explicit 1300 in `clamp`/`fill`), the imitation turned off over a tunnel of 1270, the graph, WG over masque; `box_lx_detour_test.go` — rewrite by a chain, then alignment, `except_outbounds`, an unknown tag.
- masque: on the 1.15 line `common/lxmtu/masque_h3_test.go` and `client_mtu_lx_test.go` ([196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md)); on 1.14 `outer_packet_size_lx_test.go` (1280 → 1331, 1420 → 1452), `icmp_mtu_lx_test.go`.
- The GL stand (Amsterdam) 2026-10-09: hysteria2 through WARP got 1252, traffic flows; the first 1280-byte packet right after the tunnel came up — 0/5 with 1242, 5/6 with `mtu + 51` ([report 120](HISTORY.md#task-120-implementation-report)). There was no end-to-end hysteria2 over IPv6 through masque — no IPv6 server.
- A measurement on 2026-11-02 through WARP with `mtu` 1280: a downstream IPv6 packet of 1367 bytes arrives ([120 §9](HISTORY.md#task-120)).

## 10. Open

- **The tail of #37.** For the reporter on lx.14, hysteria2 with an IPv6 server does not work with `mtu: 1280` and the derived 1232, and works with `mtu: 1340`. The size of downstream packets cannot be the cause (measurement 2026-11-02); candidates are a `detour` to a masque group with switches, and port hopping. Waiting for a debug log on a current core ([120 §9](HISTORY.md#task-120)).
- **The field case [144](HISTORY.md#task-144) on a device** (criterion 10): the config "Warp chain" through `Warp relay` without edits, URLTest over IPv4 and IPv6 — not run.
- **Outer IPv6 fragments to WARP** under the 1280 floor on a narrow path were not checked; over IPv4 the fragments pass.
- **`InitialPacketSize` 1331 on a mobile network** was not measured; question No. 8 from [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) is closed only for the GL link.
