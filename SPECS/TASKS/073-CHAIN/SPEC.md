# SPEC: 073 — CHAIN

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [CHAIN](../../FEATURES/015-CHAIN/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — the client outbound `chain`: a multi-hop path of nodes and groups, switching positions off on the fly, the common `lx.detour` block and knobs of the final config |
| Status | D (done) — the `detour` rewrite model in `lx` since 2026-11-26, in releases since `v1.14.4-lx.37`; the fix of `GetOutboundConfig` on a config with comments — since `v1.14.4-lx.40`. Unit tests, the `lx-test/chain` stands (shadowsocks hops, a live WireGuard on a position) are green; there is no field check of the model on a device in the records |
| Build tag | `with_lx_chain` (the `chain` type, hops, the rewrite) · `with_lx_command` (RPC). The `lx.detour` block and MTU alignment — without a tag |
| Related | [FEATURE 015](../../FEATURES/015-CHAIN/FEATURE.md) · [ALGORITHM.md](ALGORITHM.md) (the rules, the source of truth) · [120 MTU_ALIGN](../120-MTU_ALIGN/SPEC.md) (MTU alignment) · [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) (`lx.sniff_guard`) · [037](../037-RUNNING_CONFIG_RPC/SPEC.md) (`GetRunningConfig`) · [017](../017-CONNECTION_DETOUR_CHAIN/SPEC.md) (`detourList`) · [139](../139-CONNECTION_TEST/SPEC.md) (connection test) · [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) (datagrams through a stream `detour`) · [029](../029-ENDPOINT_DETOUR_START_ORDER/SPEC.md) (endpoint start order) · [FEATURE 006](../../FEATURES/006-OBSERVABILITY/FEATURE.md) |
| Assembled from | [073](HISTORY.md#task-073) (2026-08) · [075](HISTORY.md#task-075) (2026-08) · [165](HISTORY.md#task-165) (2026-11) |

The task gathers everything that was done on the chain: the first model on runtime links ([073](HISTORY.md#task-073)), switching positions off ([075](HISTORY.md#task-075)) and the current model — rewriting `detour` at load ([165](HISTORY.md#task-165)). New edits of the area go here too: new behaviour is an edit of this SPEC.md and an entry in [HISTORY.md](HISTORY.md), not a new number (the owner's decision 2026-12-08).

The rules, invariants and scenarios are in [ALGORITHM.md](ALGORITHM.md); it applies as is, this file is the contract on top of it. The link model and the reason it was dropped are in the entry [073](HISTORY.md#task-073-history).

## Contents

- [1. What the core does](#1-what-the-core-does)
- [2. Config](#2-config)
- [3. Load errors](#3-load-errors)
- [4. RPC and status](#4-rpc-and-status)
- [5. What the client sees](#5-what-the-client-sees)
- [6. Guarantees](#6-guarantees)
- [7. Limits](#7-limits)
- [8. What verified it](#8-what-verified-it)
- [9. Open](#9-open)

## 1. What the core does

A chain is an outbound of type `chain` with a list of positions in packet order: `[0]` is the entry, it is the first to reach the network, the last one is the node whose address the target sees. A position is a node, an endpoint or a group of any nesting.

**At load** (the lx preprocessing in `applyLXOptions`, `box_lx.go`, before the nodes are created) chains rewrite the config ([165 §2](HISTORY.md#task-165)):

1. Hops `<chain>#<i>` are added to the common list of outbounds — the internal type `chain-hop` with the fields `chain`, `position`, `outbound` and, for `i ≥ 1`, `below` (rule П1 — [ALGORITHM](ALGORITHM.md)).
2. Every node that a position `i ≥ 1` reaches — the position itself or all leaves of a group of any nesting, except `direct` and `block` — gets `detour` = hop `i−1`. The node's own `detour` is overridden (П2). The entry is not rewritten (П3), groups neither — only leaves change (П4). The chain's `rewrite` by the node's type is applied to the intercepted node (П5).
3. Conflicts are checked (К1–К5, §3).

Further in the same pass: the check of `lx.detour.except_outbounds`, the removal of the fields that `detour` does not apply (Д1), MTU alignment ([120](../120-MTU_ALIGN/SPEC.md)), the `sniff_guard` carrier graph. The order is ALGORITHM §7.1. The final config and the list of changes per node are saved for `GetEffectiveConfig` and `GetOutboundConfig`. The options the user wrote do not change: a rewritten node gets a new options structure.

**At run time** the chain dials through its top hop `<chain>#<n−1>` (П6). A hop goes to its position, the position's node goes with its `detour` to the hop below. There are no copies of nodes: a node has one instance and one path (И1), a group on a position probes the instances that carry traffic (И3). What a hop does in each state of its position is the rules Х1–Х8: a switched-off position `i ≥ 1` — the hop below, a switched-off entry — the core's direct dialer, `direct` on a position `i ≥ 1` (as a position or as a group's choice) — the hop below, `block` — a refusal.

**Switching a position off** ([075](HISTORY.md#task-075), in hops by [165](HISTORY.md#task-165)): any combination is allowed, all switched off — the chain behaves as `direct`. The set of switched-off positions is stored in the cache file (bucket `chain_disabled_lx`, by position tags, not indexes: a moved position stays off, a tag that left the chain is ignored). Without a cache file the state lives until restart, like `selected` of a selector. The set is read at the first access to the chain — the first dial of a hop, a status or a switch — not at start: nodes on positions dial through hops before the chain itself starts. A switch breaks connections by the selector model: the sockets that nodes hold through hops — always, user connections through the chain — with `interrupt_exist_connections`. A repeated call with the same state does nothing.

## 2. Config

### 2.1 Outbound `chain`

```json
{
  "type": "chain",
  "tag": "c-proton",
  "outbounds": ["o-direct", "o-proton"],
  "rewrite": { "wireguard": { "mtu": 1200 } },
  "interrupt_exist_connections": false
}
```

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `outbounds` | list of tags, ≥ 2, no repeats | required | Positions in packet order. A nested chain is allowed only on position 0 (К4) |
| `rewrite` | an object "node type → JSON merge-patch (RFC 7396)" | none | Applied to every intercepted node of this type before MTU alignment. The patch is an object, `detour` cannot be changed, the connection fields are skipped ([220](../220-OPTION_LIMITS/SPEC.md)); the result passes the type's decoder, an unknown field is an error |
| `interrupt_exist_connections` | bool | `false` | On a position switch, break the user connections through the chain too |

An unknown key is a decoder error. The keys of the link model `idle_timeout`, `strip_evasion`, `strip` are load errors at any value, including `null` (П7, §3).

### 2.2 The `lx.detour` block

What the core does with any node under `detour` — its own or from a chain: MTU alignment and the `strip` filters. One list of exceptions for both mechanisms. The user reference is [lx-block.md](../../../docs-lx/lx-block.md#lxdetour--what-the-core-does-to-a-node-under-detour).

```json
"lx": { "detour": {
  "mtu_align": "clamp",
  "strip": { "filters": { "tls": { "fragment": true, "spoof": true, "kernel": true, "engine": true } } },
  "except_outbounds": ["foreign-node"]
} }
```

| Entry | `mtu_align` | `strip` |
|-------|-------------|---------|
| no key / `true` | `clamp` | the core catalogue: all four filters |
| `false` | `off` | off — upstream behaviour |
| an object | what is written; without the key — `clamp` | what is written; without the key — the core catalogue |

The parsing is rules Р1–Р9. `strip` and `strip.filters` accept `true`, `false` or an object; the `filters` object overwrites the catalogue entirely: a filter not named is off, `"filters": {}` removes nothing. `except_outbounds` is a list of outbound or endpoint tags; a single string is also accepted as a list of one tag. `mtu_align` is `off`, `fill`, `clamp`; what each mode does and how the capacity is counted is in [120 MTU_ALIGN](../120-MTU_ALIGN/SPEC.md), not repeated here. The chain adds one rule: the hop's capacity is `min(position, hop below)` (М2).

In the final config the block is written expanded: all subkeys and all filters explicitly (Р9).

### 2.3 The `strip` filters

A filter does not let a node apply a mechanism when there is no core socket under the connection. The decision is at every handshake (С2), a node without `detour` and a node from `except_outbounds` are not affected (С1). The node's options do not change, filters do not get into `changes`; what was removed is written to the log as an Info line `<node>: strip <filter>: no kernel socket under detour`, once per node and filter for the life of the box (С4).

| Filter | What is not applied without a core socket | The price in the tunnel |
|--------|-------------------------------------------|-------------------------|
| `tls.fragment` | the ClientHello split into TCP segments from the node config (`fragment: "segment"` or `"disorder"`, `fragment_fallback_delay`); `fragment: "record"` is not touched | a 500 ms pause between pieces, 0.5–1.5 s per handshake |
| `tls.spoof` | a fake ClientHello by a raw TCP packet | through ws, grpc, xhttp, httpupgrade, mux, QUIC, WireGuard it fails the handshake; through vless/trojan over TLS it throws a decoy into the relay's stream |
| `tls.kernel` | kTLS (`kernel_tx`, `kernel_rx`) | fails the handshake |
| `tls.engine` | the `apple` engine is replaced by `go`, the fingerprint by the Go fingerprint | the system TLS of macOS/iOS needs a socket and fails the handshake |

The `lx.sniff_guard` decision is stronger than a filter: the handshake shape chosen by the guard is not cancelled by the filter (С3, И7). uTLS, the multiplexer padding and XHTTP are not in the catalogue: behind the tunnel they are seen by the relay and the network to the server.

### 2.4 What already works under `detour` and does not change

- **The node's socket fields.** With `detour` set, upstream builds the hop's dialer and does not build the node's dialer, so `bind_interface`, `routing_mark`, `tcp_fast_open`, keepalive and the other fields from the Д1 list silently have no effect, and there is no parallel dial by addresses. The core does not change the behaviour, it shows it: every such field is a `changes` entry with `by.type: lx.detour` and without `to`, it is removed from `effective`. There is no key and no switch (Д4). The exceptions, where upstream applies the field itself or rejects it, are Д2, Д3. The Д1 list is checked against `common/dialer` at every upstream merge (Д5).
- **QUIC over a tunnel.** The packet size and switching PMTUD off are set by MTU alignment ([120](../120-MTU_ALIGN/SPEC.md)); datagrams larger than a stream `detour` passes are truncated ([150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md)). Hops are part of the same `detour` graph.
- **`sniff_guard`** ([060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)) decides by the connection path and builds the carrier graph by `detour` from the options — so the chain rewrite goes before it is built.

## 3. Load errors

All texts are from the code. The rules are in [ALGORITHM](ALGORITHM.md).

| What is rejected | Text | Rule |
|------------------|------|------|
| `idle_timeout` in a chain | `chain idle_timeout is removed: a chain no longer creates link instances, every node on a position >= 1 dials through the hop below as itself` | П7 |
| `strip_evasion`, `strip` in a chain | `chain strip_evasion is moved to lx.detour.strip` / `chain strip is moved to lx.detour.strip` | П7 |
| root `lx.mtu_align` | `lx.mtu_align is moved to lx.detour.mtu_align (lx.mtu_align.except is lx.detour.except_outbounds)` | Р8 |
| an unknown key in `lx.detour` at any level, including the former `tls.utls`, `multiplex.padding`, `xhttp.padding` | `lx.detour: unknown key <k>`, `lx.detour.strip: unknown key <k>`, `lx.detour.strip.filters: unknown key <k>`, `lx.detour.strip.filters.tls: unknown key <k>` | Р8 |
| a wrong shape of a value | `<path> must be true, false or an object`; `lx.detour.strip.filters.tls.<k> must be true or false`; `lx.detour.mtu_align must be "off", "fill" or "clamp"`; `lx.detour.except_outbounds must be a list of tags`; `lx.detour.except_outbounds: empty tag` | Р4–Р6 |
| an unknown tag in `except_outbounds` | `lx.detour.except_outbounds: unknown outbound/endpoint tag: <tag>` | Р8 |
| the `chain-hop` type in a config | `outbound <tag>: type chain-hop is internal and cannot be used in a config` | К3 |
| fewer than two positions, an empty tag, a chain in itself, a tag not found | `chain <C>: at least 2 outbounds required`; `chain <C>: empty outbound tag at position <i>`; `chain <C>: position <i> is the chain itself`; `chain <C>: position <i>: outbound not found: <tag>`; `chain <C>: position <i>: group <g>: member not found: <tag>` | — |
| a repeated tag in `outbounds` of one chain | `chain <C>: duplicate outbound <tag> (position <i>): one node or group has one path` | К1 |
| a node or group is needed by two places: two chains (at least one place is a position ≥ 1) or two positions ≥ 1 of one chain | `<tag> is needed on chain <C1> position <i> and on chain <C2> position <j>: one node or group has one path` | К1 |
| the hop tag is taken by the user | `chain <C>: tag <C>#<i> is reserved for the chain hop but already used` | П1 |
| a group on a position contains the chain itself; a nested chain above position 0 | `chain <C>: position <i> contains the chain itself`; `chain <C>: position <i> (<tag>): a nested chain is only allowed on position 0` | К4 |
| a node of position ≥ 1 without dial fields | `chain <C>: position <i>: node <N> (<type>) cannot dial through detour` | К5 |
| a fixed local port on a node of position ≥ 1: WireGuard/AWG `listen_port`, Tailscale `listen_port` and `relay_server_port`, OpenConnect `dtls_local_port` | `chain <C>: position <i>: node <N> has <fields>: a fixed local port does not work with detour, and the chain gives the node one` | К5 |
| `rewrite` is not an object, touches `detour`, does not pass the type's decoder | `chain <C>: rewrite[<type>] must be a JSON object`; `chain <C>: rewrite[<type>] cannot change detour`; `chain <C>: position <i>: <N>: decode <type> options: …` | П5 |
| a `detour` ring after the rewrite (`[A, Dir{A, X}]`, `[A, N]` with `A.detour = N`) | the upstream `circular outbound dependency: <a> -> <b> -> … -> <tag>`, with hop tags | К1 |
| `type: chain` in a build without `with_lx_chain` | `chain outbound is not included in this build, rebuild with -tags with_lx_chain` | — |

A common entry of two chains (`[A, B]` and `[A, C]`) is not a conflict: position 0 is not intercepted. `direct` and `block` have no paths and are not counted in conflicts. The core does not analyse rings itself (К1).

## 4. RPC and status

The knobs are in the lx block of `daemon.StartedService` and in `libbox` (`command_client_chain_lx.go`). Without `with_lx_command` the four knobs of this task answer `Unimplemented`. There are no `sing-box api` commands for them.

| Knob | What it returns |
|------|-----------------|
| `GetRunningConfig` | the config as written, before preprocessing ([037](../037-RUNNING_CONFIG_RPC/SPEC.md); Н1) |
| `GetEffectiveConfig` → `RunningConfig` | the config after all preprocessing in the same canonical form: hops, rewritten `detour`, aligned MTU, the expanded `lx.detour`, without the Д1 fields (Н2) |
| `GetOutboundConfig(tag)` → `OutboundConfig.content` | a JSON object `tag`, `original`, `effective`, `changes` (Н3). Accepts the tags of outbounds, endpoints, groups and hops. A hop has only `effective` (Н4). A snapshot with comments (`//`, `/* */`, the launcher's markers) is parsed by the core's decoder; if it did not parse — only `original` is missing |
| `GetChainStatus(tag)` → `ChainState` | the state of one chain, unary by tag |
| `SetChainPositionEnabled(chainTag, position, enabled)` | switching a position (an index in packet order, 0 is the entry); the answer is empty, in `libbox` — only an error |

**`changes`** — entries `{field, from, to, by}` in the order of application: `chain` (П2) → `chain_rewrite` (П5) → `lx.detour` (Д1) → `mtu_align` (М4). `field` is a dotted path to the leaf (`tls.server_name`); a removed field is an entry without `to`. `by.type` is a closed list `chain`, `chain_rewrite`, `lx.detour`, `mtu_align`; the other fields of `by` depend on the type: `chain`, `position` (for the first two), `node_type` (for `chain_rewrite`), `mode`, `below`, `overhead`, `reason` (for `mtu_align`), `reason` (for `lx.detour`). One field changed twice is two entries, the `from` of the second equals the `to` of the first. Applied to `original`, the entries give `effective` (И4). An example is [165 §2.2](HISTORY.md#task-165).

**`ChainState`:** `tag`, `positions[]`, the chain's `dials` and `errors`. **`ChainPosition`:** `tag` (the position tag), `isGroup`, `now` (the node the position will choose now, by the groups' `Now()`; empty if the group has no selection), `transparent` (on a position ≥ 1 `direct` is selected, the dial goes to the hop below), `disabled` (the position is switched off, `now` is still filled), `errors` (dial errors through the position's hop; a failure below is counted on the positions above too). The field numbers of links are reserved. The same status is in the Clash API, the `chain` field in `/proxies/<tag>`, keys in snake_case (`is_group`).

**Status errors:** `FailedPrecondition` — the service is not running; `NotFound` — `outbound not found: <tag>`; `InvalidArgument` — `outbound is not a chain: <tag>` and, for the switch, `position <i> out of range [0, <n−1>]`; the config knobs also have `Unavailable` — `effective config was not captured for this service` (a box without a preprocessing snapshot) and `Internal` on a serialization failure.

**The connection path.** In `detourList` ([017](../017-CONNECTION_DETOUR_CHAIN/SPEC.md)) for a chain is the resolved path by positions: switched-off positions and `direct` on positions ≥ 1 are skipped, all switched off — the path is empty. For a connection routed to a node of a position or to its group the path goes on through the hops, by the same rules: a switched-off position leaves only its hop, a `direct` on a position ≥ 1 is replaced with the hop below, a nested group shows the member it selected. The connection carrier is marked by the group at selection and by the hop with the node on the position; a hop is never a carrier itself (Х7, scenario Т13). A dial error names the position and what is under it: `chain[<C>] #<i> (<node>) via #<i−1> (<node>)`, for the entry — `chain[<C>] #0 (<node>)`, for a switched-off entry — `chain[<C>] #0 (direct fallback)`.

## 5. What the client sees

The list for config generators and UI ([165 §5](HISTORY.md#task-165)); it is also the breaking changes in the release notes of [v1.14.4-lx.37](../../../docs-lx/releases/v1.14.4-lx.37.md):

- **Load errors that a generator must not produce:** `idle_timeout`, `strip`, `strip_evasion` in a chain; the root `lx.mtu_align` (now `lx.detour.mtu_align`, `except` → `lx.detour.except_outbounds`); a fixed local port on a node of position ≥ 1 (§3).
- **Default behaviour:** without the `lx.detour` key the `strip` filters act on any node whose connection came through a `detour` without a core socket, not only on chains; MTU alignment is `clamp`. The upstream behaviour is `"lx": {"detour": false}`.
- **The path of nodes on positions ≥ 1:** such a node goes by the chain's path everywhere, including direct routes to it and manual diagnostics; its own `detour` is overridden.
- **Chains without rings and conflicts are assembled by the client; the core answers them with technical errors** (§3). For a generator: for the top position — a copy of the group without the nodes that stand below; a node or group in two chains — copies under their own tags (for WireGuard — different keys).
- **Outbound lists:** hops of the `chain-hop` type with tags `<chain>#<i>` appear in them; the tags are a public contract, the UI hides the type.
- **Knobs:** `GetChainCloneConfig` and `GetChains` are removed; there are `GetEffectiveConfig`, `GetOutboundConfig(tag)`, `GetChainStatus(tag)`; there are no link fields in the status; `SetChainPositionEnabled` does not return `warmupError`.
- **Socket fields under `detour`** (`bind_interface`, `routing_mark`, `tcp_fast_open` and others) do not become an error: on any node with `detour` they are visible in `changes` with `by.type: lx.detour`.

## 6. Guarantees

- Every node has one instance and one `detour` for the whole run of the box (И1); a node is intercepted by at most one chain and at one position (И2).
- A group on a position ≥ 1 probes its members by the path the traffic takes (И3): a node dead by the chain's path leaves the pool even if it is alive by its own `detour` (scenario Т1, LxBox#233).
- `direct` on a position ≥ 1 — as a position or as a group's choice on a specific connection — goes to the hop below; traffic does not bypass the lower positions (Х3, Х8). The Х8 mark lives only until the group chooses a node: the node's own dials (the DNS of its server) do not belong to the chain (Т16).
- A node above a hop works with the position switched on and off and with `direct` selected: the hop's capacity for alignment is the minimum over these states (М2).
- `changes` applied to `original` give `effective` for every node (И4).
- `"detour": false` — the behaviour under `detour` as in upstream (И5); a filter does not cancel the `sniff_guard` handshake shape (И7).
- Without `with_lx_chain` the build has neither the rewrite nor the `chain-hop` type; `type: chain` is rejected (§3).

## 7. Limits

- **A `direct` probe in a group on a position ≥ 1** goes by the direct path, while the traffic with `direct` selected goes through the hop below: a group may choose `direct` by a latency that the traffic path does not have. The probe can be brought to the traffic path only by an insertion into the upstream probe code; we do not do it (Л1).
- **A loop through DNS:** if the `detour` of a DNS server leads to an intercepted node, and the node of a lower position resolves its server through this DNS, a loop appears at run time; the start-order check does not see it (Л2).
- **A group on a position ≥ 1 is entirely in the chain:** a route straight to it also goes by the chain's path. At load there is one Warn line with a list of such groups (Л3, Т5).
- The core does not look for rings itself; user-readable explanations and assembling chains without rings and conflicts are the clients' task (К1).
- The UDP capability of the hop below is not checked statically: the dial error names the positions.
- `rewrite` does not change the address, the credentials and the check of the server ([220](../220-OPTION_LIMITS/SPEC.md)); what has no effect under `detour` is shown by Д1 (К5а).
- Whether there is DPI between the lower hop and the node's server and how many sessions per account the server allows, the core does not see (ALGORITHM §1).
- There is no server side: a chain is a client outbound.

## 8. What verified it

- **Unit tests of `protocol/chain`** (in lx-ci, `-race`): the rewrite П1–П7, conflicts К1 (two chains, an entry and a position, a common entry, rings before the upstream check, a ring through the node's own `detour`), К3, К4, К5 (a type without a dial, local ports), the hop Х1–Х8 (including the choice of `direct` on every connection and a mark that does not reach the node's dials), the UDP path, a switch with a break and keeping the set through the switched-off positions store, an error with positions, a dial before the chain starts.
- **Preprocessing** (`box_lx_detour_test.go`): Н1, Н2, И4 per node; Т1; Т14 (`rewrite`, then alignment — also М4: two entries for `mtu`); Р8 (an unknown tag in `except_outbounds`), Р9; М3; Д1, Д3; И5; Л3 (a Warn line with nested groups).
- **`option`** (in lx-ci): Р1–Р7, the Р8 errors. **`common/tls`** (in lx-ci, `-run Lx`): С1, С2 (the split is removed in the tunnel, `fragment: "record"` stays), С2/С5 for spoof, kTLS and `engine`, С3 (the guard is stronger, an explicit `record` or `record_fragment: false`), С4. **`common/lxmtu`**: М2 for a hop. **`daemon`** (in lx-ci): Н3–Н5 and the snapshot with comments ([the entry of 2026-11-30](HISTORY.md#task-165-history)).
- **The `lx-test/chain` stand** (local): three shadowsocks hops with end-to-end traffic; a position switch on live traffic; a failure on one position; a ring is caught by the upstream check; С2 on a live trojan over TLS with fragmentation behind shadowsocks — 300 ms of pauses with `"detour": false`, not one by default; WireGuard on a position (Т1) and criterion 1 from [165 §4](HISTORY.md#task-165) — a group on position 1 measures the path through position 0, a live WireGuard.

## 9. Open

- **Field check.** The rewrite model has not been run on a device; for switching positions off ([075 §7](HISTORY.md#task-075)) a run on live WG hops has not been done either.
- **Power-consumption counters and the ClientHello split** (ALGORITHM §7.15): by reading the code, the counters wrapper on the direct path may hide the TCP socket from the split, and then the split sleeps 500 ms each time even without a tunnel. Not reproduced; if confirmed — a separate bug.
- **An issue to clients about the pin bump** ([165 §4](HISTORY.md#task-165) item 6): the records note that L×Box writes the new `lx.detour` keys; for singbox-launcher (it wrote the chain's `idle_timeout` from the editor) there is no note.
- **Tests outside lx-ci.** The preprocessing tests in the root (`box_lx_detour_test.go`: Н1/Н2/И4, Т1, Т14, Р8, Р9, М3, Д1, Д3, И5, Л3), `common/lxmtu` and the `lx-test/chain` stand are not in lx-ci: the root package is run there only with `-run 'SniffGuard|ApplyLXOptions'`. Without a separate line in lx-ci they run only locally.
- **Rules without a separate test** (by test names): Д2, Д4, Н6.
