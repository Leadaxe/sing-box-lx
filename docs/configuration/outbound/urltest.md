### Structure

```json
{
  "type": "urltest",
  "tag": "auto",
  
  "outbounds": [
    "proxy-a",
    "proxy-b",
    "proxy-c"
  ],
  "url": "",
  "interval": "",
  "tolerance": 0,
  "idle_timeout": "",
  "interrupt_exist_connections": false,

  "mode": "fastest",
  "balancer": {
    "pool": 3,
    "pool_tolerance": 0,
    "sticky_hash": ["process|source_ip", "base_domain|process|dest_ip"]
  }
}
```

### Fields

#### outbounds

==Required==

List of outbound tags to test.

#### url

The URL to test. `https://www.gstatic.com/generate_204` will be used if empty.

#### interval

The test interval. `3m` will be used if empty.

#### tolerance

The test tolerance in milliseconds. `50` will be used if empty.

!!! quote "sing-box-lx"

    In sing-box-lx `tolerance` also accepts `false` ([SPEC 116](../../../SPECS/TASKS/019-URLTEST/HISTORY.md#task-116),
    [SPEC 168](../../../SPECS/TASKS/019-URLTEST/HISTORY.md#task-168)): in `mode: fastest` the group never
    switches by speed and holds the node until it dies or collects penalties, testing only that node each `interval`
    ([lx-urltest.md §2](../../../docs-lx/lx-urltest.md#holding-a-node-tolerance-false)). `true` is a
    startup error. Outside `fastest` the field is not used, and a startup warning says so.

#### idle_timeout

The idle timeout. `30m` will be used if empty.

#### interrupt_exist_connections

Interrupt existing connections when the selected outbound has changed.

Only inbound connections are affected by this setting, internal connections will always be interrupted.

#### mode

!!! quote "sing-box-lx"

    An `lx` extension ([SPEC 019](../../../SPECS/TASKS/019-URLTEST/HISTORY.md#task-019),
    [SPEC 168](../../../SPECS/TASKS/019-URLTEST/HISTORY.md#task-168)), not present in upstream sing-box.

Load-balancing mode — how a node is chosen per connection:

- `fastest` (default, also when empty): pick the lowest-delay node, as upstream does; the
  selected node is tested first. A connection error does not erase the node's delay record: the
  connection is opened once more through another node, and if it opens there, the first node
  gets a penalty. A node with 3 or more penalties ranks below the others; the count halves every
  `interval`. If the selected node has no delay record during a test, the group
  moves at once to the fastest node that has answered so far, without waiting for the end of the
  test ([lx-urltest.md §2](../../../docs-lx/lx-urltest.md#2-fastest--fastest-node)).
  With `tolerance: false` the group holds the node until it dies or collects penalties.
  `balancer` must not be set.
- `balancer`: rotate over a fixed-size **pool** of nodes (see `balancer`). Selection
  happens once per connection; a UDP/QUIC session stays on one node. Only the pool is
  health-checked, not every node, so the mode suits large node lists
  ([lx-urltest.md §3](../../../docs-lx/lx-urltest.md#3-balancer--pool-with-stickiness)).
- `failover`: use the first live node in the order of `outbounds`, one node for TCP and UDP.
  Each `interval` the current node and every node above it are tested; nodes below are not.
  The current node stays while it answers its test, however slowly; it is dead after a
  refusal or the 15-second probe timeout. While it is silent, the group looks for a
  replacement: after 5 seconds it tests the next node, then one more below every second, and
  a node that answers stops the descent. When the current node is dead, the group moves to the
  topmost node that answered. A node above that answers twice, 2 seconds apart, takes over at
  once. A connection error through the current node starts its test (after a TCP error at most
  once every 15 seconds); only the test changes the selection. A TCP connection that failed to
  open is retried once through another node: the replacement already found, otherwise the next
  node in the list; UDP is not retried. While the current node does not support UDP, UDP
  through the group fails. `tolerance` is not used (a startup warning); `balancer` must not be set
  ([lx-urltest.md §4](../../../docs-lx/lx-urltest.md#4-failover--first-live-node-in-list-order)).

The former names `least_test` (`fastest`) and `round_robin` (`balancer`) are accepted with a
startup warning. A config with the former `mode: failover`, which held the fastest node, starts
and works by list order; the former behaviour is `mode: fastest` with `tolerance: false`.

`least_connection` is rejected at load: `balancer` already spreads connections evenly.
Which mode to pick: [lx-urltest.md §6](../../../docs-lx/lx-urltest.md#6-choosing-a-mode).

#### balancer

!!! quote "sing-box-lx"

    An `lx` extension ([SPEC 019](../../../SPECS/TASKS/019-URLTEST/HISTORY.md#task-019)), not present in upstream sing-box.

`balancer` mode parameters. Only valid with `mode: balancer` (an error otherwise); when
omitted, defaults apply. The upstream `tolerance` field is **ignored** in `balancer` (a
warning is logged) — use `pool_tolerance` instead.

##### balancer.pool

The rotation pool size — how many nodes are in rotation at once. `0` or omitted uses the
default `3`; a negative value is an error. The effective size is
`min(pool, number of outbounds)`. Only the pool is health-checked each interval, so a list
of hundreds/thousands of nodes does not mean hundreds/thousands of URL tests.

##### balancer.pool_tolerance

In milliseconds. Controls how the pool is filled and maintained:

- `0` (default): keep the pool full of **live** nodes, delay is not ranked. The core stops
  testing once it has found `pool` live nodes plus a reserve of `max(ceil(pool/2), 1)` — the
  cheap mode for large lists. Reserve nodes carry no traffic; they are taken first for a
  replacement.
- `> 0`: test all nodes and keep the **fastest** `pool` of them. A pool member is replaced
  only when an outside node beats it by more than `pool_tolerance` ms (hysteresis against
  churn); the slot's keys move to the new node. Testing all nodes is more expensive —
  suitable for smaller lists.

The number of slots never changes: a dead node's slot stays empty until a live replacement is
found. While the pool has a live node, new connections skip the slot of a node that failed its
last health-check: with stickiness the keys of dead slots spread evenly over the live slots
and come back once the slot is filled again, without stickiness the rotation runs over the
live slots. When every slot is dead, selection is unchanged. A quarantined node (one that
fails connections more often than the rest of the pool) is skipped the same way.

A `balancer` pool handles node failures between checks on its own. A node that dies
between two runs of `interval` is replaced at once, and the connection that hit it opens
through the next node. A node is struck out only when it stays silent on its own probe while
a control node answers; when nobody answers, nothing is concluded. A node that accepts
connections and stays silent is skipped after 5 s and replaced in about 41 s; a node that
refuses connections is struck out in under a second. Only a node that answered its own probe
fills an empty slot, and a node struck out twice between scheduled checks is quarantined. A
site closed to one node (a geo-restriction, the site bans the node's address) moves to another
pool node at once on an explicit refusal, otherwise on its second failure on that node, while
the rest of the traffic stays on its nodes. A lost local network (device sleep, a network
switch) strikes out no node; while nobody answers, the pause between checks grows from 15 s to
120 s. This works only in `balancer` and has no config keys. The scenarios and limits are
in [lx-urltest.md](../../../docs-lx/lx-urltest.md#pool-self-heal).

Liveness is the node's shared URL test history. A manual delay test with a short timeout
(Clash API `/proxies/{name}/delay`) that does not complete, or a failed TCP dial of a
`fastest` group sharing the node, also takes the node out of the rotation until the next pool
health-check, at most `interval` plus the probe time. The daemon's `URLTestOutbound` neither
writes nor erases that history.

##### balancer.sticky_hash

Binds one flow to one node, so the same key (e.g. the same site) always
reaches the same pool node. Key components, concatenated in order. **Omitted (or `[]`) →
defaults to `["process|source_ip", "base_domain|process|dest_ip"]`** (stickiness on). To **disable** stickiness (pure
round-robin) use the sentinel **`["none"]`** — a bare `[]` cannot be used because the config
decoder collapses an empty array to "omitted" (see the note below). An absent component
contributes an empty string; when all are empty the key is `""`, which maps to a single fixed
slot (so keyless flows do not rotate). An element is a component or a chain of components joined
by `|`: the first one with a value is taken, e.g. `base_domain|dest_ip` is the site, or the
address for a destination without a domain. An empty or unknown component is an error. Allowed
values:

- `process`: the source process (Android package name, else executable path).
- `domain`: the destination domain from the original (sniffed) request — read from
  `metadata.Domain`, which survives the router's domain→IP resolve, so it is populated
  for normal domain traffic. Only truly empty for raw-IP destinations (no domain to sniff).
- `base_domain`: the site of that domain — the longest ending found in the built-in Public
  Suffix List plus one label: `auth.example.com` → `example.com`, `a.example.co.uk` →
  `example.co.uk`. The subdomains of a site share a node, and after a refusal the site moves to
  another node as a whole. Empty for raw-IP destinations.
- `source_ip`: the source IP.
- `dest_ip`: the destination IP — **empty until the destination is resolved**, so for
  domain-based traffic (socks5h / sniffed) it is `""` when the key is built.
- `dest_port`: the destination port.
- `none`: **disables** stickiness. Must be the only component (mixing it with a real component
  is an error).

!!! note

    `["none"]` rather than `[]` is required to turn stickiness off: the sing-box config decoder
    re-marshals each outbound and an empty JSON array does not survive that round-trip (it
    becomes indistinguishable from an omitted field, which means *default*). The `"none"`
    sentinel is unambiguous.

Binding is to a fixed **slot index** (`slot[hash(key) % pool]`), not a node position. Since
slots never move and a replacement takes the exact slot it evicts, a node that stays in its
slot keeps all its keys when other slots change — no needless reconnects, no per-key state
([lx-urltest.md](../../../docs-lx/lx-urltest.md#slot-hash-binding)).

!!! note

    Keep `base_domain` or `domain` in the key for domain traffic: it stays filled after the router
    resolves the domain to an IP. `dest_ip` is `""` until then, so a key of only
    `source_ip` / `dest_ip` / `dest_port` puts every unresolved flow of one source on one
    slot. For raw-IP destinations, which have no domain, use `dest_ip`.

!!! tip

    For a large node list, `mode: balancer` with `pool_tolerance: 0` and a small `pool`
    (e.g. 3) is the recommended setup: a handful of live nodes in rotation, minimal testing.
    A longer `interval` (e.g. `15m`) further reduces background testing.
