# ALGORITHM: 073 — a chain as a `detour` rewrite, the common `lx.detour`

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

**Feature:** [015-CHAIN](../../FEATURES/015-CHAIN/FEATURE.md) · the contract is [SPEC.md](SPEC.md) · written in task [165](HISTORY.md#task-165)

The source of truth for the task. The code is written by the rules below, every rule has a test
with its number in the name. A finding of a stand or a review first edits this document.

## Contents

- [1. Model](#1-model)
- [2. Axioms](#2-axioms)
- [3. Definitions](#3-definitions)
- [4. Rules](#4-rules)
- [5. Invariants](#5-invariants)
- [6. Scenarios](#6-scenarios)
- [7. What to check in the code](#7-what-to-check-in-the-code)
- [8. The owner's decisions](#8-the-owners-decisions)
- [9. Constants](#9-constants)

## 1. Model

The core sees:

- the config: outbounds, endpoints, groups, chains, the `lx` block;
- at run time: what each group has chosen now, which chain positions are switched off,
  what the connection turned out to be after dialing through `detour` — a real core socket or
  a stream inside a tunnel.

The core does not see:

- whether there is DPI between the lower hop and the node's server;
- how many sessions per account the server allows.

## 2. Axioms

- **А1.** A WireGuard key has one session on the server. Two instances of a node with the same key
  on two paths interfere with each other. For other stateful protocols it may be the same.
- **А2.** A node's `detour` is resolved once and does not change until the config is reloaded
  (the dialer remembers the target; WG resolves at start).
- **А3.** The start order of outbounds is built only from the common list of outbounds.
  A tag that is not there is "dependency not found".
- **А4.** A group probes its members with the instances that lie in the common list.

## 3. Definitions

- **Position** `i` of a chain — the element `outbounds[i]`: a node, an endpoint or a group.
- **Reachable nodes of a position** — the position itself if it is a node, or all leaves of a group
  of any nesting, except `direct` and `block`.
- **Interception** — the entry "node N gets `detour` = hop `<C>#<i−1>`, by position `i`
  of chain `C`".
- **Hop** `<C>#<i>` — an internal outbound of type `chain-hop` with the fields `chain`, `position`,
  `outbound` (the tag of position `i`) and, for `i ≥ 1`, `below` (hop `<C>#<i−1>`).

## 4. Rules

### 4.1 Rewrite at load

Executed in the lx preprocessing of options before nodes are created, before MTU alignment and
before the `sniff_guard` assembly.

- **П1. Hops.** For each chain `C` with positions `0..n−1`, hops `<C>#0 … <C>#n−1` are added
  to the common list of outbounds. A hop tag taken by the user is an error.
- **П2. Interception.** For each position `i ≥ 1`, each reachable node gets
  `detour = <C>#<i−1>`. The node's previous `detour` (including its absence) is overridden and
  written to `changes` with `by = {type: chain, chain: C, position: i}`.
- **П3. Position 0** is not intercepted: its nodes go by their own paths.
- **П4. Groups are not intercepted.** Only leaves change; the group stays one and
  probes the same instances that carry traffic.
- **П5. `rewrite`.** For an intercepted node the chain's `rewrite` by its type is applied.
  Each changed field is a `changes` entry with `by = {type: chain_rewrite, chain,
  position, node_type}`. The entry's field is a dotted path to the leaf (`tls.server_name`);
  a field removed by a `null` patch is an entry without `to`. The patch does not change where
  the node connects, what it logs in with and how it checks the server: such fields are skipped (К5а).
- **П6. The chain's entry.** The outbound `C` dials through hop `<C>#<n−1>`.
- **П7. Removed chain keys.** `idle_timeout`, `strip_evasion`, `strip` in a chain's config
  are an error at start with a text saying what replaced them (like the removed
  `awg_masquerade` and `quic_sniff_decoy`).

### 4.2 Conflicts (errors at start)

- **К1. No rings; the core catches only a rewrite conflict.** The owner's decision 2026-11-26,
  replaces the former К1, К2, К6 and their variants.
  - **A ring** — a node or group that after the rewrite closes `detour` on itself:
    `[A, Dir{A, X}]`, `[Dir{A}, A]`, `[Dir1{A, X}, B, Dir2{A, Y}]`, `[A, N]` with
    `A`'s own `detour: N`. The core does no ring analysis of its own: it is an ordinary `detour`
    cycle, and the upstream start-order check catches it (`circular outbound
    dependency`, `adapter/outbound/manager.go`, a toposort by `Dependencies()` — `detour` and
    all members of groups of any nesting). The error has the tags of nodes and hops `<chain>#<i>`.
    The rewrite does not mask a ring: a node reachable at position 0 is intercepted at a higher
    position like any other.
  - **A rewrite conflict** — what upstream will not see, because one node or group
    needs two different paths: a node or group is reachable in two chains if at least one
    place is a position ≥ 1 (the entry of one chain and a position of another too), or at two positions
    ≥ 1 of one chain. A common entry of two chains (`[A, B]` and `[A, C]`, Direction at the entry
    of two chains) is not a conflict: position 0 is not intercepted, the node has one path of its own and no
    controller. *The owner's decision 2026-11-26 ("a node has one controller"; a common entry of two
    chains is not a conflict).*
    a tag put in a chain's `outbounds` twice (`[A, B, A]`, `[Dir, A, Dir]`).
    Reachability is by all members of groups of any nesting, the groups' choice is not taken into account;
    `direct` and `block` have no paths and are not counted. The error is short and technical: which
    tag and to which two places (chain, position) it is needed.
  - User-readable explanations and assembling chains without rings and conflicts are the
    clients' task.
- **К3.** The `chain-hop` type in the input config.
- **К4.** A cycle: a group on a position contains the chain itself or a chain that
  intercepts it. A nested chain is allowed only on position 0.
- **К5.** A node on a position ≥ 1 cannot work through `detour` (the owner's decision
  2026-11-26: a load error, keys are not silently removed, as links did):
  - a type without dial fields;
  - a fixed local port: WireGuard/AWG `listen_port` (upstream also rejects it
    with `detour`, the rewrite error is earlier and names the chain), Tailscale `listen_port` and
    `relay_server_port`, OpenConnect `dtls_local_port`. MASQUE, hysteria, hysteria2,
    tuic, TrustTunnel and the OpenVPN client have no local port in the config;
  The error names the chain, the position, the node and the fields.
- **К5а.** The chain's `rewrite` leaves the connection fields alone
  ([220](../220-OPTION_LIMITS/SPEC.md)): the address, the credentials and the check of the server, nested ones
  and `null` included, are skipped with one warning per chain and node type, the rest is applied. `detour`
  in `rewrite` is a load error. What has no effect under `detour` is shown by Д1 for any node.

### 4.3 A hop at run time

- **Х1.** Hop `i`, the position is switched on, the position is a node — a dial through this node.
- **Х2.** Hop `i`, the position is switched on, the position is a group — a dial through the group; the group
  chooses by its own logic, the chosen member goes by its own `detour` (= hop `i−1`).
- **Х3.** `direct` is chosen (the position is `direct` or the group chose `direct`), `i ≥ 1` —
  a dial through hop `i−1`.
- **Х4.** Position `i ≥ 1` is switched off — a dial through hop `i−1`.
- **Х5.** Position 0 is switched off — a dial into the network directly, by the core's ordinary dialer.
- **Х6.** `block` — a refusal.
- **Х7.** A group, dialing through the chosen member, marks the connection's carrier,
  as now; removing the node substitution does not touch this mark. A hop is never a carrier:
  the mark skips `chain-hop`, a hop with a node on the position marks this node.
- **Х8. How a hop performs Х3 for a group.** A group's choice is made on every connection
  (`balancer`, sticky, a failover retry), so checking the choice in the hop before the dial
  is wrong. The hop of position `i ≥ 1` puts "`direct` = hop `i−1`" into the dial context, the
  choice points in groups where the carrier mark stands today replace the chosen `direct`
  with this hop. Hop 0 erases the mark, a higher hop overwrites it with its own. There are no other substitutions:
  the chosen node goes by itself, by its own `detour`. `direct` inside a chain means "at this
  level without an extra jump", not "bypassing the chain". The owner's decision 2026-11-26.

### 4.4 `lx.detour.strip`

A filter does not let a node apply its mechanism when there is no real core socket under the
connection. The catalogue has four filters, each has a measurable price in the tunnel and no use
on the stretch from the relay to the server:

- `tls.fragment` — a ClientHello split into packets. Without a core socket it cannot wait for
  the acknowledgement of the pieces and sleeps `fragment_fallback_delay` (500 ms by default) between
  them: 0.5–1.5 s per handshake;
- `tls.spoof` — a fake ClientHello by a raw TCP packet. Through ws, grpc, xhttp,
  httpupgrade, mux, QUIC, WireGuard it fails every handshake; through vless/trojan over
  TLS it throws a decoy into the relay's stream;
- `tls.kernel` — kTLS (`kernel_tx`, `kernel_rx`). Fails every handshake;
- `tls.engine` — the `apple` engine (the system TLS of macOS/iOS). Needs a socket and fails
  every handshake.

uTLS, the multiplexer padding and the XHTTP padding are not in the catalogue: behind the tunnel they are seen by the
relay and the network from the relay to the server, and they have no price that removal would take away.

- **С1.** A node without `detour` or from `except_outbounds` — filters do not apply.
- **С2.** The decision is made at every handshake. A connection from `detour` is a real
  core socket (the check is the same as in [SPEC 150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md)/[151](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md#quic-приманка-lxquic_sniff_decoy-до-2026-11-13--отдельная-задача-151)/[153](../153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md), including a group with `direct`
  chosen) — the node's mechanisms work as in the config. A stream inside a tunnel — the enabled
  filters act:
  - `tls.fragment` — the split into TCP segments from the node's config is not done (`fragment: "segment"`
    or `"disorder"`, `fragment_fallback_delay`); `fragment: "record"` is not touched;
  - `tls.spoof` — neither a wrapper nor a raw packet;
  - `tls.kernel` — kTLS is not enabled, TLS stays in user space;
  - `tls.engine` — `apple` is replaced by `go` for this handshake; the fingerprint changes
    to the Go fingerprint.
- **С3. The `sniff_guard` decision is stronger than a filter.** If `sniff_guard` itself shapes this
  handshake (suspects a sniffing relay on the path), its shape is applied. A filter
  removes only the split that came from the node's config and does not cancel the protection that
  the guard added. A split removed by a filter at this handshake is, for the guard, not the node's
  choice: if the node did not choose the record split explicitly (`fragment: "record"` or `record_fragment`), the guard may shape the ClientHello
  itself. Otherwise the removal would leave the ClientHello bare on a sniffing relay.
- **С4.** The node's options do not change, filters do not get into `changes`. What was removed is visible in the
  connection's observability and in one line in the log: the node, the filter, the reason.
- **С5.** A switched-off filter or `"detour": false` — the upstream behaviour: the mechanism
  is tried on a connection without a core socket and, except the split, fails.

### 4.4б What `detour` does not apply

With `detour` set, upstream builds the hop's dialer and does not build the node's dialer
(`common/dialer/dialer.go`, `NewWithOptions`: with `Detour != ""` — `NewDetour`, without
`NewDefault`). The socket fields are read only by `NewDefault` (`common/dialer/default.go`), so under
`detour` they silently have no effect. `lx.detour` does not change this behaviour, it makes it visible.

- **Д1.** On any node with `detour` (its own or from a chain) the fields `bind_interface`,
  `inet4_bind_address`, `inet6_bind_address`, `bind_address_no_port`, `protect_path`,
  `routing_mark`, `reuse_addr`, `netns`, `connect_timeout`, `tcp_fast_open`,
  `tcp_multi_path`, `disable_tcp_keep_alive`, `tcp_keep_alive`, `tcp_keep_alive_interval`,
  `udp_fragment`, `network_strategy`, `network_type`, `fallback_network_type`,
  `fallback_delay` are removed from the representation of the final config (`effective` in
  `GetEffectiveConfig` / `GetOutboundConfig`); the options that go into upstream code do not
  change, the behaviour is wholly upstream's. Each field is a `changes` entry
  `{field, from, by: {type: lx.detour, reason}}` without `to`. `fallback_delay` formally goes to
  the resolver, but with `detour` there is no parallel dial and the value is not used.
- **Д2.** Applied under `detour` and not touched: `domain_resolver`, the deprecated
  `domain_strategy` (through the same resolver).
- **Д3.** Where upstream is not silent, the field stays as is: anytls `tcp_fast_open` (a load
  error always, `protocol/anytls/outbound.go`), openconnect `disable_tcp_keep_alive`,
  `tcp_keep_alive`, `tcp_keep_alive_interval` (the protocol applies them itself,
  `protocol/openconnect/client.go`), impair `connect_timeout` (`protocol/impair/outbound.go`).
- **Д4.** No key and no switch: `"detour": false` and `except_outbounds` do not affect Д1,
  the field would not work under any settings. There are no warnings in the log, the runtime does not
  change. The owner's decision 2026-11-26.
- **Д5.** The Д1 list is checked against `common/dialer` at every upstream merge
  (`docs-lx/lx-release-runbook.md` §3). An outdated list errs only in display:
  the behaviour stays upstream's.

### 4.5 `lx.detour.mtu_align`

- **М1.** The alignment rule is as in [SPEC 120](../120-MTU_ALIGN/SPEC.md)/[144](../120-MTU_ALIGN/HISTORY.md#task-144), unchanged.
- **М2.** The hop for alignment is a path with the capacity
  `min(capacity of position i, capacity of hop i−1)`: a position may be switched off or choose
  `direct` (Х3, Х4), and a node above a hop must work in any of these states.
  For hop 0 — the capacity of position 0 and of the direct network.
- **М3.** A node from `except_outbounds` is not aligned.
- **М4.** Each changed field is a `changes` entry with `by = {type: mtu_align, mode,
  below, overhead, reason}`; `reason` matches the log line. A QUIC node changes two
  fields — `initial_packet_size` and `disable_path_mtu_discovery`, these are two entries.

### 4.6 Parsing `lx.detour`

- **Р1.** No key — the same as `true` (the default value).
- **Р2.** `true` → `mtu_align: clamp`, `strip` = the core catalogue.
- **Р3.** `false` → `mtu_align: off`, `strip` off — the upstream behaviour.
- **Р4.** An object → each subkey by its own rules; no `mtu_align` → `clamp`; no
  `strip` → the core catalogue.
- **Р5.** `strip`: `true` → the core catalogue; `false` → off; an object → only
  `filters`; no `filters` → the core catalogue.
- **Р6.** `filters`: `true` → the core catalogue; `false` → nothing; an object → a full
  overwrite: a filter not named is off.
- **Р7.** The core catalogue: `tls.fragment`, `tls.spoof`, `tls.kernel`, `tls.engine` — all
  on.
- **Р8.** Errors at start: an unknown key at any level; an unknown tag in
  `except_outbounds`; `lx.mtu_align` — with a text saying where the key moved. The keys of the former
  chain catalogue (`tls.utls`, `multiplex.padding`, `xhttp.padding`) in `filters` are
  unknown keys.
- **Р9.** In the final config `lx.detour` is written expanded: all subkeys and all
  filters explicitly.

### 4.7 Config knobs

- **Н1.** `GetRunningConfig` — a snapshot before preprocessing, as now.
- **Н2.** `GetEffectiveConfig` — a snapshot after all preprocessing, in the same canonical
  form.
- **Н3.** `GetOutboundConfig(tag)` — `original` (the node from Н1), `effective` (from Н2),
  `changes` in the order of application: П2 → П5 → Д1 → М4. One field changed twice is two
  entries, the `from` of the second equals the `to` of the first. The Н1 snapshot keeps the config's comments
  (`//`, `/* */`, `#`), so the node is taken from it by the same parsing by which the core reads the
  config. If the snapshot still did not parse, there is no `original`, `effective` and `changes` are present.
- **Н4.** A hop has only `effective`.
- **Н5.** An unknown tag is a "not found" error.
- **Н6.** The knobs are in the daemon and in `libbox`. `GetChainCloneConfig` is removed everywhere.

## 5. Invariants

- **И1.** Every node has one instance and one `detour` for the whole run of the box.
- **И2.** A node is intercepted by at most one chain and at one position.
- **И3.** A group on a position ≥ 1 probes its members by the path the traffic takes.
- **И4.** `changes` applied to `original` give `effective` — for every node.
- **И5.** `"detour": false` — the behaviour under `detour` as in upstream. Without the key —
  MTU alignment as today, and the `strip` filters act on any node with `detour`,
  not only on former chain links.
- **И6.** In upstream files the lx insertions of links are removed: the WG links walk in the router,
  the options memory and the internal outbounds in the managers. Short insertions stay: the choice
  hook in the selector (the connection carrier and Х8, the same call as it was) and one line each for the filters
  `tls.spoof`, `tls.kernel`, `tls.engine` (§7.14). There are no other new insertions.
- **И7.** A `strip` filter never cancels the handshake shape chosen by `sniff_guard`.

## 6. Scenarios

**Т1. LxBox#233.** `c-proton = [o-direct, o-proton]`, `o-proton` is a urltest of WG nodes
with `detour: o-ru`. П1 adds `c-proton#0`, `c-proton#1`. П2: each member of `o-proton`
gets `detour = c-proton#0`, in `changes` — `o-ru → c-proton#0`. The group's probes
go through `o-direct` (И3). A node dead by this path turns red and leaves the pool. There is one WG
session (И1).

**Т2. A selector with `direct` on position 1.** `[A, S, C]`, `S` chooses `direct`. The node `C`
goes through hop 1 → Х3 → hop 0 → `A`. Traffic does not bypass `A`.

**Т3. A switched-off position.** `[A, B, C]`, position 1 is switched off. `C` → hop 1 → Х4 →
hop 0 → `A`. The MTU of node `C` is aligned by М2 and fits both paths.

**Т4. A group in two chains.** `X = [A, g]`, `Y = [B, g]`, `g` is a group of vless. К1:
an error with the names `g`, `X`, `Y` and the positions.

**Т5. A node outside chains.** A route leads straight to the intercepted node `N`. The connection
goes through the chain's hop. Not an error: `N` has one path.

**Т6. strip through a selector.** A node `N` (TLS with `fragment`) with `detour: S`,
`S` = [`direct`, `wg-relay`]. `S` chose `direct` → a handshake with the split (С2).
`S` switched to `wg-relay` → the next handshake without the split, without 500 ms pauses.

**Т6а. guard and filter.** A node `N` with `detour: wg-relay`, `sniff_guard` marked the relay
as sniffing and shapes the handshake itself. The guard's shape is applied (С3), the filter does not
cancel it (И7). The mark is removed — the next handshake by С2, without the split.

**Т6б. spoof through ws.** A node `N` with `tls.spoof` and the ws transport, `detour: wg-relay`.
There is no core socket under ws — С2, a handshake without a decoy, a line in the log. The same node with
`detour: S`, `S` chose `direct` — a core socket, the decoy goes out.

**Т6в. kTLS on a router.** A node with `kernel_tx: true` behind a WG relay — С2, TLS without kTLS,
the handshake passes. With `"detour": false` — the upstream behaviour, the handshake fails (С5).

**Т6г. apple behind a tunnel.** A node with `tls.engine: apple` on macOS, `detour: wg-relay` — С2,
a handshake by the `go` engine, a line in the log. `"filters": {"tls": {"fragment": true}}` —
`engine` is not named, the handshake fails with the upstream error (Р6, С5).

**Т7. An exception.** `foreign-node` in `except_outbounds`: no filter is applied
(С1), the MTU is not aligned (М3).

**Т11. A node at the entry and at a position.** `X = [N, B]`, `Y = [A, N]`. `N` has two places — К1,
an error with the names `X`, `Y`, `N`.

**Т12. A switched-off entry.** `[A, B]`, position 0 is switched off. The node `B` → hop 0 → Х5 →
the core's direct dialer. The filter sees a real core socket and leaves the split (С2).

**Т13. The connection carrier and path.** `c-proton = [o-direct, o-proton]`, the group chose
`NL-FREE#114`. A connection routed to the chain shows the nodes of the positions, without groups and
hops: `c-proton → NL-FREE#114 → o-direct`. A connection routed to the group `o-proton` shows the way
of its node, hops included: `o-proton → NL-FREE#114 → c-proton#0 → o-direct`. The carrier is a node in
both cases, never a hop (Х7).

**Т14. rewrite and alignment.** A chain has `rewrite: {wireguard: {mtu: 1200}}`, below it
a WG tunnel. The node gets two `changes` entries for the `mtu` field: `1420 → 1200` from
`chain_rewrite` and `1200 → 1120` from `mtu_align`; the `from` of the second equals the `to` of the first (Н3, И4).
The numbers are illustrative.

**Т15. A cycle through interception.** `[A, N]`, `A` has its own `detour: N`. `N` is intercepted with
`detour = <C>#0`, hop 0 leads to `A`, `A` leads to `N` — a ring (К1): the upstream error
`circular outbound dependency` with the tags `A`, `N`, `C#0`.

**Т8. A `filters` object without keys.** `"strip": {"filters": {}}` — nothing is removed
(Р6).

**Т9. A hop knob.** `GetOutboundConfig("c-proton#0")` — only `effective` with
`type: chain-hop`, `outbound: o-direct`, without `below` (Н4).

**Т10. An old key.** A config with `lx.mtu_align: "fill"` — the error "moved to
`lx.detour.mtu_align`" (Р8).

**Т16. The DNS of a position's node.** The node of position 1 resolves its server through a DNS server
with `detour: dns-sel`, `dns-sel` chose `direct`. The request goes directly: the Х8 mark lives only
until the group chooses a node (the choice hook returns the context without the mark), a hop with a node on the position
erases it. Review 2026-11-26.

### 6.1 Limits

- **Л1. A `direct` probe in a group on a position ≥ 1.** urltest measures the `direct` member by the direct
  path: the group's probe goes past the choice hook and without the Х8 mark, while traffic with
  `direct` chosen goes through the hop below. The group may choose `direct` by a latency that the
  real path does not have. The probe can be brought to the traffic path only by an insertion into the upstream code of
  probes; we do not do it.
- **Л2. A loop through DNS.** If the `detour` of a DNS server leads to an intercepted node, and the node of a
  lower position resolves its server through this DNS, a loop appears at run time.
  The start-order check does not see it: the `detour` graph from the DNS servers' options does not contain it. Before, the node's original
  went by its own path, and there was no loop.
- **Л3. A group on a position ≥ 1 is entirely in the chain.** A route straight to such a group (a rule,
  `final`, another group) also goes by the chain's path (Т5). At load — one Warn line with a
  list of such groups.

## 7. What to check in the code

1. The order of preprocessing steps: chain rewrite → MTU alignment → the `sniff_guard`
   assembly (it builds carriers by the `detour` graph from the options and must see the hops).
2. MTU alignment handles the `chain-hop` type by М2.
3. The registration of `chain-hop` in the registry and its prohibition in the user config (К3) do not
   conflict: hops are added after the input config is parsed.
4. The start order: node → the hop below → position; the WG endpoint resolves `detour` at start
   ([SPEC 029](../029-ENDPOINT_DETOUR_START_ORDER/SPEC.md)) and sees the started hop.
5. Five node substitution points in groups: the substitution goes away, the carrier mark (Х7) stays.
6. The router: a separate walk of chain links for a network change and reachability goes away;
   intercepted WG nodes are ordinary endpoints in the common walk.
7. The switched-off positions store ([SPEC 075](../073-CHAIN/HISTORY.md#task-075)) works with hops without links.
8. The ClientHello split (С2) is built into the same path by which `sniff_guard` shapes the
   handshake: the decision travels with the connection, no insertions into the upstream TLS layer.
   The check "a real core socket" is available at this point for stream connections.
10. The chain status for UI: the link fields (state, connections, MTU, removed) go away;
    per position what stays is the chosen node, the switch-off and the error counters.
11. The canonical record of the final config matches `GetRunningConfig` in form, so that the
    difference `original` / `effective` consists only of `changes`.
12. The rewrite step lives behind `with_lx_chain`: the common lx preprocessing calls it through an
    include file, as the `chain` type itself is registered now. Without the tag the build has neither
    the rewrite nor the `chain-hop` type.
13. The final config is taken from the box after preprocessing: the daemon now takes
    `GetRunningConfig` before the box is created, so `GetEffectiveConfig` and
    `GetOutboundConfig` read the snapshot that the box saves itself. The same in `libbox`.
14. The filters `tls.spoof`, `tls.kernel`, `tls.engine` — one lx line each: in the application of
    spoof and in the choice of the `apple` engine (`common/tls/client.go`, a file that already has lx insertions) and in the
    kTLS handshake (`common/tls/ktls.go`). The decision about a core socket travels on the conn from the same
    seam where `sniff_guard` shapes the handshake. A handshake handed to the `go` engine
    asks the guard once — at the outer seam; the inner call goes without a guard attempt.
15. The traffic counters for the power consumption report wrap the socket on the direct path.
    By reading the code, the wrapper is not transparent for finding the TCP socket in the ClientHello split, and
    then the split sleeps 500 ms even without a tunnel. Not reproduced; check, and if so —
    it is a separate bug, not this task. The С2 check must bypass these counters.
16. The links that do not change (SPEC §2.4): the node's network options under `detour` are not
    applied by upstream; QUIC over a tunnel is closed by MTU alignment and datagram
    truncation ([tasks 120](../120-MTU_ALIGN/SPEC.md)/[144](../120-MTU_ALIGN/HISTORY.md#task-144)/[150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md)); `sniff_guard` decides by the path. The rewrite tests
    check that hops get into both graphs — of alignment and of the guard's carriers.

## 8. The owner's decisions

Made 2026-11-25/26:

- a chain intercepts the `detour` of any node on a position ≥ 1, the node's own `detour` is
  overridden without an error;
- two cannot intercept one node — an error at start;
- a hop is an ordinary outbound in the config, an internal type, clients filter by type;
- `strip` and `mtu_align` are inside `lx.detour`, one `except_outbounds` at the level of
  `lx.detour`; `filters` are nested; an object is a full overwrite;
- the default value is `"detour": true`: MTU alignment and the whole `strip` catalogue;
  `false` — everything off, the upstream behaviour;
- the knobs `GetRunningConfig`, `GetEffectiveConfig`, `GetOutboundConfig`; the answer has
  `original`, `effective`, `changes`; `by` is an object with `type`;
- `GetChainCloneConfig` is removed entirely;
- a new task instead of edits to the old ones, with links from the old ones.
- the chain's `idle_timeout`, `strip_evasion`, `strip` — a load error with an explanation (П7);
  the changes are conveyed to clients by an issue on the pin bump after the release (SPEC §5);
- the `sniff_guard` decision is stronger than the `strip` filter (С3, И7);
- the `strip` catalogue: `tls.fragment`, `tls.spoof`, `tls.kernel`, `tls.engine`; there is no separate
  key for mechanisms that need a core socket — they are the same filters; uTLS and both
  paddings are removed: behind the tunnel they are seen by the relay and the network to the server;
- `direct` in a group on a position ≥ 1 — the hop below through a mark in the dial context (Х8); of
  the chain mark only this remains;
- К5: a fixed local port of a node on a position ≥ 1 is a load error; connection fields
  that upstream quietly ignores under `detour` are a property of `detour`, visible in `changes`
  on any node (Д1–Д4), not an error and not a chain rule;
- the chain status is unary by tag, like endpoint statuses: positions, the chosen node on
  each, the switch-off, error counters; the common list `GetChains` goes away.

## 9. Constants

None new. The `mtu_align` modes are as before; the `strip` catalogue — `tls.fragment`, `tls.spoof`, `tls.kernel`, `tls.engine`.
