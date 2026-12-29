# FEATURE 015 — CHAIN — a multi-hop path of groups and nodes

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|-------|-------|
| Type | Product feature |
| Build tag | `with_lx_chain` (chain state and the config handles — behind `with_lx_command`, see [OBSERVABILITY](../006-OBSERVABILITY/FEATURE.md)) |
| State | ✅ In releases since `v1.14.4-lx.37` and `v1.15.0-lx.1-rc.2`. Unit tests and the live stands `lx-test/chain` (shadowsocks hops, WireGuard on a position) pass |

## Contents

- [Purpose](#purpose)
- [Controlled parameters](#controlled-parameters)
- [Inputs](#inputs)
- [Outputs](#outputs)
- [Data flow](#data-flow)
- [Rules and guarantees](#rules-and-guarantees)
- [Boundaries](#boundaries)
- [Tasks of the feature](#tasks-of-the-feature)
- [Documentation](#documentation)
- [Maintenance notes](#maintenance-notes)

## Purpose

An outbound of type `chain` leads a connection through an ordered list of positions
`client → hop 1 → hop 2 → … → destination`. A position is a node, an endpoint or a group, and
switching the group on any position changes the path without a restart. From the outside a chain is
an ordinary outbound.

Without it the same path is a `detour` written on every node, and a group (`selector`, `urltest`)
cannot be the hop below for a set of nodes at once.

## Controlled parameters

```json
{
  "type": "chain",
  "tag": "virtualisation",
  "outbounds": ["selector-in", "selector-mid", "selector-exit"],
  "rewrite": { "wireguard": { "mtu": 1200 } },
  "interrupt_exist_connections": false
}
```

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `outbounds` | list of tags, ≥ 2, all distinct | required | Positions in packet order: `[0]` is the entry (it touches the real network), the last one is the node whose address the destination sees |
| `rewrite` | map node type → JSON merge-patch | `{}` | Applied to every node a position ≥ 1 takes over; it cannot touch `detour`, and the address, the credentials and the check of the server stay as in the node |
| `interrupt_exist_connections` | bool | `false` | On a position toggle, also cut the user connections through the chain (selector semantics); the sockets the nodes keep through the hops are always cut |

`idle_timeout`, `strip_evasion` and `strip` on a chain are load errors that name the replacement.

What the core does to any node under `detour` — the MTU alignment and the `strip` filters — is set
in the root block `lx.detour` ([073 — CHAIN](../../TASKS/073-CHAIN/SPEC.md)):

```json
"lx": { "detour": {
  "mtu_align": "clamp",
  "strip": { "filters": { "tls": { "fragment": true, "spoof": true, "kernel": true, "engine": true } } },
  "except_outbounds": ["foreign-node"]
} }
```

| `lx.detour` | `mtu_align` | `strip` |
|-------------|-------------|---------|
| absent / `true` | `clamp` | the whole catalog |
| `false` | `off` | none — upstream behaviour |
| object | as written, absent → `clamp` | as written, absent → the catalog; an object of `filters` replaces the catalog whole |

## Inputs

- **Config**: outbounds of type `chain`, the nodes and groups on their positions, the `lx.detour` block.
- **Connections** of the router, a group or another node that dials through the chain.
- **Client commands**: switch a position off or on, read the chain state and the effective config.

## Outputs

- **A connection** to the destination through every enabled position; the destination sees the address
  of the last one.
- **The chain state** (`GetChainStatus`): the positions, the node selected on each, dial and error
  counters.
- **The effective config** with the hops and the list of changes for every node.
- **A load error** on a rewrite conflict.

## Data flow

**At load**, before any node is created:

1. The chain adds hops `<chain>#<i>` (type `chain-hop`) to the outbounds, one per position.
2. Every node that position `i ≥ 1` reaches — members of groups of any depth, except `direct` and
   `block` — gets `detour` onto the hop of the position below. The node's own `detour` is
   overridden, and the chain's `rewrite` for the node's type is applied.
3. Conflicts fail the load: a node taken over twice; a node taken over and standing on an entry; a
   nested chain above position 0; a node that does not support `detour`; WireGuard with
   `listen_port`. A ring is upstream's circular dependency error.
4. The MTU alignment runs, then the graph of carriers for
   [`lx.sniff_guard`](../019-SNIFF_GUARD/FEATURE.md).

**At runtime** the chain dials through the top hop. The hop goes to its position: a node dials
through its `detour` into the hop below, a group picks a node by its own logic. The exceptions:

| Position | Where the dial goes |
|----------|---------------------|
| disabled, `i ≥ 1` | the hop below |
| disabled entry (`0`) | the kernel's direct dialer |
| `direct` on `i ≥ 1` | the hop below |
| `block` | refused |

## Rules and guarantees

- **One instance, one path.** A node has one instance; a route straight to a taken-over node goes
  the chain's path. A group on a position checks the very instances that carry its traffic: a
  node dead on the chain's path leaves the pool even if it is alive on its own `detour`
  (LxBox#233).
- **Position 0 is not rewritten**: its nodes go their own way.
- **Groups are not rewritten**, only their leaves; all selection logic stays with the group.
- **`direct` on a position ≥ 1** — a position or a group pick — passes the dial to the hop below:
  no traffic leaves past the positions below.
- **Every change is recorded.** `GetOutboundConfig(tag)` returns `original` (as written),
  `effective` (after the pre-pass) and `changes` (`chain`, `chain_rewrite`, `masque_profile`, `lx.detour`, `mtu_align`, in that
  order); applied to `original` they give `effective`. `GetEffectiveConfig` returns the whole
  effective config, hops included.
- **MTU.** The alignment ([120 — MTU_ALIGN](../../TASKS/120-MTU_ALIGN/SPEC.md)) applies to
  taken-over nodes like to any `detour`; a hop carries `min(position, hop below)`, so a node above
  fits whether the position is on, off or picks `direct`.
- **Strip filters** act on any node with `detour`, per handshake, only when its conn is not a
  kernel socket: `tls.fragment` (the node's `"fragment": "segment"` sleeps 500 ms between the
  pieces inside a tunnel, `"disorder"` needs a direct TCP socket; both are dropped, `"record"` stays), `tls.spoof`, `tls.kernel` (kTLS), `tls.engine` (`apple` → `go`).
  The decision of `lx.sniff_guard` is stronger than the filter.
- **Runtime toggle** of any position (`SetChainPositionEnabled`), persisted in the cache file.
- **Hop tags** `<chain>#<i>` are a public contract; UIs hide the `chain-hop` type.

## Boundaries

- A chain has no rings. After the rewrite a ring is a plain detour cycle, and upstream's start-order
  check fails the load with `circular outbound dependency`, hop tags included. An example of a ring
  is `[A, Dir{A, X}]`.
- A node or a group cannot stand in two chains, or on two positions ≥ 1 of one chain: this is a
  rewrite conflict, and the core fails the load.
- A taken-over node cannot carry a fixed local port: the load fails ([ALGORITHM](../../TASKS/073-CHAIN/ALGORITHM.md) К5). Socket
  options upstream ignores under any `detour` (`bind_interface`, `routing_mark`,
  `tcp_fast_open`, …) do nothing here too; `GetOutboundConfig` shows them as `lx.detour` changes
  (Д1).
- UDP capability of the hop below is not checked statically: a dial error names the positions.
- A nested chain is allowed only on position 0.

## Tasks of the feature

| Task | What it delivers | Status |
|------|------------------|--------|
| [073 — CHAIN](../../TASKS/073-CHAIN/SPEC.md) | The chain itself: the `detour` rewrite, disabling positions at runtime, `lx.detour`, `GetEffectiveConfig` and `GetOutboundConfig`; the rules are in its [ALGORITHM.md](../../TASKS/073-CHAIN/ALGORITHM.md). Merged records: [073](../../TASKS/073-CHAIN/HISTORY.md#task-073) (the first model), [075](../../TASKS/073-CHAIN/HISTORY.md#task-075) (the runtime toggle), [165](../../TASKS/073-CHAIN/HISTORY.md#task-165) (the rewrite) | D |
| [120 — MTU_ALIGN](../../TASKS/120-MTU_ALIGN/SPEC.md) | The MTU alignment along the `detour` path (`lx.detour.mtu_align`). Merged records: [120](../../TASKS/120-MTU_ALIGN/HISTORY.md#task-120) (the mechanism), [144](../../TASKS/120-MTU_ALIGN/HISTORY.md#task-144) (only IP tunnels and groups pass a capacity up; the IPv6 floor of 1280; AWG `s4`) | D |
| [220 — OPTION_LIMITS](../../TASKS/220-OPTION_LIMITS/SPEC.md) | What `rewrite` leaves alone: the address, the credentials and the check of the server | I |

## Documentation

[docs-lx/lx-chain.md](../../../docs-lx/lx-chain.md) — the chain with examples;
[docs-lx/lx-block.md](../../../docs-lx/lx-block.md) — every key of `lx.detour`.

## Maintenance notes

- **The feature touches upstream files with marked inserts**: the type names, the registration in the
  shared outbound list and the call of the config preprocessing. The preprocessing must run before the first node is
  created: otherwise the nodes keep their former `detour`, and the chain silently does nothing.
- **The ring check is upstream's.** The core relies on its circular dependency error; if upstream
  changes the start order, check a ring in a chain again.
- **The logic is written down as rules** in [ALGORITHM.md](../../TASKS/073-CHAIN/ALGORITHM.md): a change starts there,
  then goes to the code.
- **The `lx-test/chain` stands do not run in CI**: run them by hand on a merge.
