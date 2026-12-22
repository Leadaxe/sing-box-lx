# FEATURE 015 — CHAIN — a multi-hop path of groups and nodes

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|-------|-------|
| Type | Product feature |
| Build tag | `with_lx_chain` (chain state and the config handles — behind `with_lx_command`, see [OBSERVABILITY](../006-OBSERVABILITY/FEATURE.md)) |
| State | ✅ Model rewritten by [165](../../TASKS/073-CHAIN/HISTORY.md#task-165): in `lx` since 2026-11-26, in releases since `v1.14.4-lx.37`; unit tests and the live stands `lx-test/chain` (shadowsocks hops, WireGuard on a position) green. Before: [073](../../TASKS/073-CHAIN/HISTORY.md#task-073) (link instances, see its HISTORY), [075](../../TASKS/073-CHAIN/HISTORY.md#task-075) |

## Purpose

A multi-hop route `client → hop 1 → hop 2 → … → destination` by hand means giving every node a
`detour` onto the one below, and a group (`selector`, `urltest`) cannot be "the hop below" for a
whole set of nodes at once. An outbound of type `chain` is an ordered list of positions, each a
node, an endpoint **or a group**; switching a group on any position changes the path without a
restart. From the outside a chain is an ordinary outbound.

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
| `outbounds` | list of tags, ≥ 2, all distinct | required | Positions **in packet order**: `[0]` is the entry (it touches the real network), the last one is the node whose address the destination sees |
| `rewrite` | map node type → JSON merge-patch | `{}` | Applied to every node a position ≥ 1 takes over; it cannot touch `detour` |
| `interrupt_exist_connections` | bool | `false` | On a position toggle, also cut the user connections through the chain (selector semantics); the sockets the nodes keep through the hops are always cut |

`idle_timeout`, `strip_evasion` and `strip` of the old link model fail the load and say what
replaced them. What the core does to a node under `detour` — the MTU alignment and the strip
filters — lives in the root block `lx.detour` ([SPEC 165 §2.1](../../TASKS/073-CHAIN/HISTORY.md#task-165)):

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

## How it works

```
config load (lx pre-pass, before any node is created)
   chain C = [P0, P1, …, Pn−1]
   ├─ hops C#0 … C#n−1 appended as outbounds of type chain-hop
   ├─ every node reached on Pi, i ≥ 1 (group members of any depth, not direct/block)
   │    gets detour = C#(i−1); its own detour is overridden; rewrite by type applied
   ├─ conflicts fail the load (node taken over twice, taken over and on an entry,
   │    nested chain above position 0, node without detour support,
   │    WireGuard with listen_port; a ring is upstream's circular dependency)
   └─ then path-MTU alignment (lx.detour.mtu_align), then the sniff guard graph
runtime
   C ──► C#(n−1) ──► Pn−1 (node: dials itself, its detour is C#(n−2);
                          group: picks by its own logic, the pick goes its detour)
        C#i: position disabled → C#(i−1); P0 disabled → the kernel's direct dialer;
             direct on Pi (i ≥ 1) → C#(i−1); block → refused
```

At config load, before the nodes are created, the chain appends hops `<chain>#<i>` (type
`chain-hop`) and gives every node that position `i ≥ 1` reaches (group members of any depth,
except `direct` and `block`) a `detour` onto the hop of the position below; the node's own `detour`
is overridden, `rewrite` is applied by type. Conflicts fail the load. Then come the MTU alignment
and the `sniff_guard` carrier graph. At runtime the chain dials through the top hop; a hop goes to
its position, the position's node goes through its `detour` into the hop below. A disabled position
is skipped, a disabled entry uses the kernel's direct dialer, `direct` on a position ≥ 1 passes to
the hop below, `block` refuses.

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
- **MTU.** The alignment of [SPEC 120](../../TASKS/120-MTU_ALIGN/HISTORY.md#task-120) /
  [144](../../TASKS/120-MTU_ALIGN/HISTORY.md#task-144) applies to taken-over nodes like to any
  `detour`; a hop carries `min(position, hop below)`, so a node above fits whether the position
  is on, off or picks `direct`.
- **Strip filters** act on any node with `detour`, per handshake, only when its conn is not a
  kernel socket: `tls.fragment` (the node's `"fragment": "segment"` sleeps 500 ms between the
  pieces inside a tunnel, `"disorder"` needs a direct TCP socket; both are dropped, `"record"` stays), `tls.spoof`, `tls.kernel` (kTLS), `tls.engine` (`apple` → `go`).
  The decision of `lx.sniff_guard` is stronger than the filter.
- **Runtime toggle** of any position (`SetChainPositionEnabled`), persisted in the cache file.
- **Hop tags** `<chain>#<i>` are a public contract; UIs hide the `chain-hop` type.

## Boundaries

- A chain has no rings: a ring is a plain detour cycle after the rewrite, and upstream's
  start-order check fails the load (`circular outbound dependency`, hop tags included);
  `[A, Dir{A, X}]` is one. The core itself checks only rewrite conflicts — a node or a group in
  two chains or on two positions >= 1 of one chain. Clients build chains without either.
- A taken-over node cannot carry a fixed local port: the load fails (ALGORITHM К5). Socket
  options upstream ignores under any `detour` (`bind_interface`, `routing_mark`,
  `tcp_fast_open`, …) do nothing here too; `GetOutboundConfig` shows them as `lx.detour` changes
  (Д1).
- UDP capability of the hop below is not checked statically: a dial error names the positions.
- A nested chain is allowed only on position 0.

## Tasks of the feature

| Task | What it delivers |
|------|------------------|
| [073 — CHAIN](../../TASKS/073-CHAIN/SPEC.md) | Consolidated task (2026-12-08): the chain area, current state and [ALGORITHM.md](../../TASKS/073-CHAIN/ALGORITHM.md); rows 073, 075, 165 below are its HISTORY.md entries |
| [073](../../TASKS/073-CHAIN/HISTORY.md#task-073) | First model: runtime link instances per position; replaced by 165, see its HISTORY |
| [075](../../TASKS/073-CHAIN/HISTORY.md#task-075) | Runtime enable/disable of any position, cache-file persistence, selector-style interrupt |
| [120 — MTU_ALIGN](../../TASKS/120-MTU_ALIGN/SPEC.md) | Consolidated task (2026-12-08): path-MTU alignment; rows 120 and 144 below are its HISTORY.md entries |
| [120](../../TASKS/120-MTU_ALIGN/HISTORY.md#task-120) | Path-MTU alignment under `detour` (now `lx.detour.mtu_align`) |
| [144](../../TASKS/120-MTU_ALIGN/HISTORY.md#task-144) | Only IP tunnels and groups carry a capacity upwards; IPv6 floor 1280; AWG `s4` |
| [165](../../TASKS/073-CHAIN/HISTORY.md#task-165) | Chain as a rewrite of `detour`, `lx.detour` (mtu_align + strip filters), `GetEffectiveConfig` / `GetOutboundConfig` |
