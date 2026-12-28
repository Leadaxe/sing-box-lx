# SPEC: 019 — URLTEST

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [URLTEST_BALANCE](../../FEATURES/007-URLTEST_BALANCE/FEATURE.md) · [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — `urltest` group modes: `fastest`, hold, ordered `failover`, `balancer` with a pool and sticky; a shared check layer. A standing task for the area |
| Status | I (implemented) — in releases: balancer self-healing since `v1.14.4-lx.37`, modes and the shared layer since `v1.14.4-lx.40`, the `fastest` revision of 2026-12-07 in `v1.14.7-lx.49`; the light group list and `GetGroup` since `v1.14.8-lx.51`, `base_domain` and chains since `v1.14.10-lx.58`. Only the pool and sticky are verified on a device (2026-07-15); the rest is unit tests and loopback stands, not run on a device or in the field |
| Build tag | — for group logic (`protocol/group`); group status fields, `GetGroup`, `GetPool`, `sing-box api group pool` — under `with_lx_command` |
| Algorithm | [ALGORITHM.md](ALGORITHM.md) — the shared layer and the `fastest`, hold and `failover` policies; [ALGORITHM_BALANCER.md](ALGORITHM_BALANCER.md) — `balancer` pool self-healing. The selection rules live there, this file is the contract |
| Related | [FEATURE 007](../../FEATURES/007-URLTEST_BALANCE/FEATURE.md); [FEATURE 004](../../FEATURES/004-HOTFIXES/FEATURE.md) (register of behaviour changes without a knob); [FEATURE 006](../../FEATURES/006-OBSERVABILITY/FEATURE.md) (group status); [015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) (`URLTestOutbound`, group RPC); [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (node idle suspend, reachability gate); [050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) (run cancellation on close); [052](../052-NETSTACK_CONNECT_DEADLINE/SPEC.md) (15-second open errors); [139](../139-CONNECTION_TEST/SPEC.md) (connection test); [161](../161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) (handshake deadline of proxy nodes); [164](../164-IMPAIR_OUTBOUND/SPEC.md) (`impair` for stands) |
| Consolidated from | [019](HISTORY.md#task-019) (2026-07, pool and sticky), [054](HISTORY.md#task-054) (2026-08, connection errors and penalties), [116](HISTORY.md#task-116) (2026-10, hold), [125](HISTORY.md#task-125) (2026-10, tick freshness), [126](HISTORY.md#task-126) (2026-10, leaving by speed — removed), [138](HISTORY.md#task-138) (2026-10, pool self-healing), [168](HISTORY.md#task-168) (2026-11, modes and the shared layer; revisions of 2026-12-07) |

The task collects everything done in the `urltest` area, and new changes to the area go here too. New
behaviour goes in by editing this file (and, if the rules change, editing ALGORITHM first) and by an
entry in [HISTORY.md](HISTORY.md), not by a new task number (owner's decision 2026-12-08).
The texts of earlier tasks, analyses and rejected options are in the HISTORY.md entries.

## Contents

- [1. Modes](#1-modes)
- [2. `balancer`: pool and sticky](#2-balancer-pool-and-sticky)
- [3. Config](#3-config)
- [4. Shared check layer](#4-shared-check-layer)
- [5. Error opening a live connection](#5-error-opening-a-live-connection)
- [6. What the group exposes](#6-what-the-group-exposes)
- [7. Guarantees](#7-guarantees)
- [8. Limits](#8-limits)
- [9. Differences from upstream without a knob and the cost of a merge](#9-differences-from-upstream-without-a-knob-and-the-cost-of-a-merge)
- [10. How it is verified](#10-how-it-is-verified)
- [11. Owner's decisions that are not reopened](#11-owners-decisions-that-are-not-reopened)
- [12. Open](#12-open)

## 1. Modes

| `mode` | Selection | Switching | What is checked every `interval` | Rules |
|---|---|---|---|---|
| `fastest` (default) | the fastest of the good ones | at the end of a check — to a node faster than the current one by `tolerance`; immediately — away from a node with no record or one that became bad | all nodes picked first | [ALGORITHM §5.1](ALGORITHM.md#51-fastest) |
| `fastest` with `tolerance: false` (hold) | the fastest of the good ones at the moment of selection | only when the current one died or became bad | only the held nodes | [ALGORITHM §5.2](ALGORITHM.md#52-hold-fastest-with-tolerance-false) |
| `failover` | the first live one in the order of `outbounds` | down on failure of the current one, up when a node above comes alive | the current one and all above it | [ALGORITHM §5.3](ALGORITHM.md#53-failover) |
| `balancer` | a pool of live nodes, sticky slots | rotation over the pool | pool nodes, lazily | §2, [ALGORITHM_BALANCER](ALGORITHM_BALANCER.md) |

- **`fastest`** — the upstream selection plus its own reaction to errors of live connections: death,
  penalty and complaint kept apart, a second attempt, penalties with halving, an urgent switch away
  from a selected node with no record (S1–S11). Selection is kept separately for TCP and UDP.
- **Hold** — not a separate mode but `fastest` with `tolerance: false`: the group keeps a node while
  it answers and has not become bad, however slowly it answers; there is no return to the former
  best; a forced check reselects the fastest one (H1–H7).
- **`failover`** — one node for TCP and UDP; a silent current node is waited out until its own probe
  ends, the ladder looks for a replacement in advance; return upwards after two answers 2 s apart;
  no penalties, no valve, no urgent switch (F1–F11).
- **`balancer`** — a pool of fixed size, sticky by slot number, self-healing on connection failures
  (§2). Does not use penalties.

The former names `least_test` and `round_robin` are accepted as `fastest` and `balancer` with a
warning at start. A config with `mode: failover` from releases before `v1.14.4-lx.40` starts but
works by list order; the former behaviour of that name is given by `fastest` with `tolerance: false`.

## 2. `balancer`: pool and sticky

The pool contract on which [ALGORITHM_BALANCER](ALGORITHM_BALANCER.md) stands. The detailed analysis
and the decision log are in the [019](HISTORY.md#task-019) entry.

- **Slots are fixed.** The pool is an array of `min(pool, len(outbounds))` slots. Nodes change inside
  a slot, slots are not reordered; a live node never changes its slot number. Ranking by delay is a
  separate computation to find the worst one, not a reordering.
- **Sticky is `slot[hash64(key) % pool]`**, FNV-64a, no table and no memory. The key is the values
  of the `sticky_hash` elements in array order joined with `\x00`. An element is one component or a
  chain of components through `|`; the value of a chain is the first non-empty value of its
  components, left to right. The components: `process` (Android package name or process path),
  `domain` (the full host name of the original request, not the IP), `base_domain` (the same name cut
  down to its base domain, see below), `source_ip`, `dest_ip`, `dest_port`. An empty element is an
  empty string; all empty is one fixed slot. Without sticky it is a `uint64` counter modulo `pool`,
  reduced in `uint64` before narrowing.
- **The default is `["process|source_ip", "base_domain|process|dest_ip"]`.** The first element says who opens the
  connection, the second — where to:

  | Where the core runs | Connection with a host name | Connection without a name |
  |---|---|---|
  | A phone or a computer: the core knows the program | program + site | program + program: everything of one program that has no name goes through one node |
  | A router forwarding the traffic of other devices: no program | address of the device + site | address of the device + destination address |

  The same list is what L×Box, the launcher and a router config are recommended to write.
- **`base_domain` puts a site with all its subdomains on one slot**
  ([issue #95](https://github.com/Leadaxe/sing-box-lx/issues/95)). The name is taken where `domain` takes it, in lower case,
  without the trailing dot, an internationalized name in its ASCII form (`xn--…`). The base domain
  is the longest ending of the name found in the Public Suffix List built into the core, its
  section of private suffixes included, plus one label to the left of it:

  | Name in the connection | Value of `base_domain` |
  |---|---|
  | `example.com`, `www.example.com`, `auth.example.com` | `example.com` |
  | `api.shop.example.co.uk` | `example.co.uk` |
  | `user.github.io`, `docs.user.github.io` | `user.github.io` |
  | `localhost`, `co.uk`, `github.io` — one label, or the name is itself a public suffix | the name itself |
  | not a valid host name (an empty label, a label longer than 63 characters) | the name as it came, not normalized |
  | no name, or an IP address in its place | empty: a chain goes on to its next component |

  `_` in a label does not make a name invalid. `domain` and `base_domain` in one list are accepted:
  the full name then separates the subdomains again, and the group keeps no record of a site.
- **With `base_domain` a site moves to another node as a whole**
  ([ALGORITHM_BALANCER §4.4](ALGORITHM_BALANCER.md#44-the-destination-is-unavailable-through-the-node),
  K6–K7). The hosts of a site start on one slot. A host that is refused there is shifted to the next
  slot alone, as any key is. When a connection of such a host gets an answer — the first byte from
  the destination, on the automatic retry through another node as well — the whole site moves to
  the node of that answer, and what the group remembered about the hosts of the site (shifts,
  counters, "the problem is in the address" marks) is erased. A host that answers nowhere never moves
  the site: it goes round the pool alone, gets the mark and returns to the slot of the site. A site
  moves no more than `pool` times between two checks of the group (the scheduled one, a manual one,
  a network change signal), and answers do not reset this count. After that it stays on the node of
  the last answer; its hosts go on each on its own by the rules of a single key, where an answer
  does reset the count. A group whose keys take no value from `base_domain` keeps no record of a
  site, and nothing changes for it.
- **Selection is for a new connection only.** Existing connections stay on their node; a UDP/QUIC
  session stays whole on one node.
- **A dead, quarantined and empty slot is bypassed by selection** while the pool has a live one: with
  sticky the keys of live slots do not move, the keys of skipped ones spread over the live ones
  evenly and deterministically, the hosts of one site together; a key with a shift of its own takes
  the next live slot; without sticky the rotation goes over the live ones. No live ones —
  selection as without the bypass. A slot under suspicion is bypassed only while there is a slot
  without suspicion ([ALGORITHM_BALANCER §4.3](ALGORITHM_BALANCER.md#43-suspicion-of-a-slot)).
- **A slot node without the needed network** (a TCP-only node for UDP) — the connection goes to the
  best node of the group by delay, past the pool and sticky; neighbouring slots are not tried.
- **Start.** With history the slots are taken by the best by it; a cold start takes the first `pool`
  nodes of the config. During any run a node outside the pool that answered a probe immediately
  takes an empty slot or the slot of a node without history. The slot of a node that answered in the
  same batch of probes is not given away: the batch history is written at its end, and a node counts
  as live in the slot from its answer.
- **A scheduled run with `pool_tolerance: 0`** is lazy: pool nodes, then nodes outside the pool in
  config order, until `pool + max(⌈pool/2⌉, 1)` live ones are found. The reserve does not take a
  slot but is taken first as a replacement. Quarantined nodes are always probed by the run.
- **A scheduled run with `pool_tolerance > 0`** takes all nodes; the slot occupant is replaced by a
  node outside the pool if it is faster by more than `pool_tolerance`, in the same slot.
- **A run with no answer at all changes nothing**: not the layout, not the emptiness of slots, not
  the count, not the quarantine; a batch with no answer does not erase history
  ([ALGORITHM_BALANCER §5](ALGORITHM_BALANCER.md#5-actions)).
- **A manual group test** checks all nodes, rebuilds the pool and erases the history of those that did
  not answer even with no answer at all. Pool nodes that did not answer such a test during an outage
  are unverified: their slots are not given to the replacement search or to the run fill until a
  check with a control.
- **A replacement into a slot is only a candidate that answered its own probe.** A connection error
  does not change the pool by itself; the composition is changed by the run and the self-healing
  verdicts.
- **Self-healing** — a retry of a connection that did not open through another slot, a liveness
  probe, a pool check against a control, striking out, a key shift, quarantine by the pool median, a
  round pause of 15 → 120 s, a shared core probe queue (no more than 16 in flight), a 15 s freeze
  only on a platform signal. Rules —
  [ALGORITHM_BALANCER §4–§5](ALGORITHM_BALANCER.md#4-inference-rules), constants —
  [§10](ALGORITHM_BALANCER.md#10-constants); there are no config keys.

## 3. Config

The block of an outbound with `type: urltest`.

| Key | Values | Default | Note |
|------|----------|--------------|------------|
| `outbounds` | list of tags | — | a member is a node or a group (`urltest`, `selector`); in `failover` the order is the order of preference |
| `mode` | `fastest` \| `balancer` \| `failover` | `fastest` | `least_test`, `round_robin` — former names with a warning; anything else is a start error |
| `tolerance` | number of ms \| `false` | 50 | `0` and a missing key mean 50, as in upstream; `false` — hold in `fastest`; `true` — start error |
| `balancer` | object | — | only with `mode: balancer`, otherwise a start error; with `balancer` and no object — defaults |
| `balancer.pool` | integer ≥ 1 | 3 | `0` and missing mean 3; negative is a start error |
| `balancer.pool_tolerance` | 0…15000 ms | 0 | `0` — keep `pool` live ones, the first found; `> 0` — the best by delay with displacement; above 15000 is a start error |
| `balancer.sticky_hash` | list of elements; an element is `process`, `domain`, `base_domain`, `source_ip`, `dest_ip`, `dest_port` or a chain of them through `\|` | `["process\|source_ip", "base_domain\|process\|dest_ip"]` | `[]` and missing mean the default; `["none"]` — sticky off; `none` together with anything else, an unknown component and an empty component of a chain are a start error |
| `url` | URL | `https://www.gstatic.com/generate_204` | probe address; a node that does not pass it is dead for the group |
| `interval` | duration | 3m | period of the scheduled check and of penalty halving |
| `idle_timeout` | duration | 30m | the group timer stops without traffic; not less than `interval` |
| `interrupt_exist_connections` | bool | false | whether to break connections when the selection changes |

Warnings at start: a former mode name; `tolerance` in `failover`; `tolerance: false` in `balancer`; a
numeric `tolerance` in `balancer` while `pool_tolerance` is not set; a `failover` group member
without UDP (`WARN` with the node name).

A core older than the release with `base_domain` and chains does not start with them (unknown
component): a program that writes the config uses the new form only after checking the core version.
A list written before, `["process","domain"]` included, works as it did.

`[]` in `sticky_hash` does not turn sticky off: config parsing collapses an empty list into "key not
set", so the only way to turn it off is `["none"]`. Check the semantics of list keys with a live
start, not with direct parsing. `passive_check` is removed: a config with it does not start (unknown
field error).

## 4. Shared check layer

The same for all modes; the mode policy only decides whom to probe, whom to select and what to do
with a connection error.

- **Scheduled and forced runs** — [ALGORITHM §4.1](ALGORITHM.md#41-runs). A scheduled run counts a
  record as fresh only if it was made after the end of the previous scheduled run, so nodes are
  probed every `interval`, not every other tick; a scheduled tick sooner than `interval/2` after the
  end of the previous one is skipped. The balancer has neither the freshness nor the pause: its
  scheduled run probes the pool nodes every time. A forced run is a recheck from the daemon API or the clash API,
  a network change signal, the penalty valve, a cascade from a parent.
- **A member that is not ready** — a tunnel node (`masque-client`, `openvpn`, `openconnect`, `sstp`,
  `ikev2`, `netbird`, and a node behind a `detour` to one) that refused a probe because its
  tunnel was not up, or because it sleeps by `on_demand` (Tailscale too), is probed again 5, 15 and 30 s later; the first answer ends the series, and
  the selection is revised by the rules of the mode. No run waits for it; the numbers are
  constants. On line 1.14 these are `openvpn`
  and `openconnect` — [ALGORITHM §4.7](ALGORITHM.md#47-a-member-that-is-not-ready).
- **A member group** — one request through it in a scheduled run and in a complaint run; a forced
  cascade run rechecks only the auto group that the parent's policy reached; a selector is never
  expanded — [ALGORITHM §4.2](ALGORITHM.md#42-member-group).
- **Storm protection** — one run in flight per group; a forced request joins a forced one in
  progress, waits for the end of a scheduled one, and within 5 s after the end of a forced one takes
  the ready result. A run cut short by its requester and a run started before the last network change
  signal answer nobody else: a new one goes. Closing the group ends any run of it — [ALGORITHM §4.3](ALGORITHM.md#43-storm-protection).
- **Network change** — a forced run of every auto group; a group outside the active tree skips it
  when idle suspend is on; penalties are zeroed in any case —
  [ALGORITHM §4.4](ALGORITHM.md#44-network-change).
- **UDP** — liveness is determined only by the TCP probe; a UDP open error is a complaint, a node
  without UDP is not counted as a complaint, no more than once per 60 s per node —
  [ALGORITHM §4.5](ALGORITHM.md#45-udp-error). The balancer follows its own rules.
- **A measurement from the app** (`URLTestOutbound`) does not write to the record store and does not
  erase records; a measurement through a group gets no second attempt and no penalty —
  [ALGORITHM §4.6](ALGORITHM.md#46-measurement-from-the-app).
- **Reachability.** A group unreachable from the active tree (the selector moved away from it) skips
  scheduled runs when node idle suspend is on ([020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)).

The constants of the shared layer and of the policies — [ALGORITHM §12](ALGORITHM.md#12-constants);
they have no config keys.

## 5. Error opening a live connection

| Mode | Reaction | Rules |
|-------|---------|---------|
| `fastest`, hold | the record is not erased, the selection does not change by itself; one second attempt through another node (TCP and UDP); if it succeeds — a penalty to the first node, if it fails — no penalty; a complaint (15 s TCP, 60 s UDP), on a double failure — against both. From 3 penalties a node is bad and the selection leaves it without a break; ceiling 12, halving for each `interval` after the last penalty; they are zeroed by a manual recheck of the group or the parent, a network change, the "all bad" valve (no more than once per 2 min), restart and config apply | [ALGORITHM §5.1](ALGORITHM.md#51-fastest), S5–S8, S11 |
| `failover` | the record is not erased, the selection does not change; TCP is retried once through the ladder replacement or the next node in the list; UDP is not retried; a complaint against the current one no more than once per 15 s | [ALGORITHM §5.3](ALGORITHM.md#53-failover), F8–F9 |
| `balancer` | a retry through another slot; a liveness probe, a pool check, a key shift, the count and quarantine — by the kinds of outcomes | [ALGORITHM_BALANCER §4](ALGORITHM_BALANCER.md#4-inference-rules) |

A client leaving gives nothing in any mode. The connection test
([139](../139-CONNECTION_TEST/SPEC.md)) gets a second attempt or a retry but causes no penalties,
complaints, records or selection changes.

## 6. What the group exposes

Everything below is the `lx_command` block in `daemon/started_service.proto`, built with `with_lx_command`.

### 6.1. Group list: `GetGroups` and `SubscribeGroups` frames

A light list for the client's shared panel; one function builds it for both calls.

| Field | What |
|------|-----|
| `tag`, `type`, `selectable`, `isExpand` | as in upstream |
| `mode` | `fastest`, `balancer`, `failover`; empty for a selector |
| `selected` | the selected node; in `balancer` — the node of the last selection |
| `selected_udp` | the node for UDP, only in `fastest` and only when it differs from `selected` |
| `items` | no more than 10 nodes: `selected`, then `selected_udp`, then in config order; per node — tag, type, time and delay of the last measurement |
| `items_total` | number of nodes in the group |
| `pool_size` | `balancer` — nodes in the rotation pool now; otherwise 0 |

The limit of 10 nodes applies to all groups, selectors too. The fields of §6.2, except `items`, are
not filled in the list: the check state and penalties change without a measurement record, and the
subscription sends a frame only for a measurement record ([168 §6.1](HISTORY.md#task-168)).

### 6.2. One group: `GetGroup(tag)`

A unary request, the reply is the same `Group` message with the full set.

| Field | Where | What |
|------|-----|-----|
| everything from §6.1 | group | `items` — all nodes in config order, no limit |
| `tolerance` | group | threshold in ms; 0 outside `fastest` and in hold |
| `hold` | group | hold (`tolerance: false`) |
| `interval_seconds` | group | period of the check and of penalty halving |
| `check_running`, `check_forced`, `check_urgent` | group | a check is running; it is forced; an urgent switch happened in it |
| `last_check_time` | group | end of the last check, unix seconds, 0 — none. In `fastest` — of the run over all nodes; in hold — of the same or of a scheduled check of the held nodes, whichever ended later; in `failover` and `balancer` — of a scheduled or forced one. A skipped tick and a complaint run do not count |
| `penalties` | node | the node's penalties in this group with halving applied; 0 outside `fastest` |

Errors: an empty tag — `InvalidArgument`; no such group — `NotFound`; the core is not running —
`FailedPrecondition`; a build without `with_lx_command` — `Unimplemented` (there `GetGroups` returns
the full set). libbox — `CommandClient.GetGroup(tag)`, `OutboundGroup.ItemsTotal`, `PoolSize`.
`sing-box api group show` reads the group through `GetGroup`.

### 6.3. Pool: `GetPool(group_tag)`

A unary snapshot; for a group that is not `balancer` — an empty list, not an error.

- Per slot: `slot` (number, fixed), `tag`, `delay` (ms; 0 — no history, at least 1 for a live node),
  `quarantined`, `connections`, `confirmedFailures`.
- Per group: `shiftedKeys`, `markedKeys`, `frozen`, `frozenSeconds`.
- libbox — `GetPool(tag)` and `GetPoolState(groupTag)` (the slots and the group state in one call).
- CLI — `sing-box api group pool <tag>`: shifted keys, problems in the address, freeze, and the table
  `SLOT TAG DELAY STATE CONNECTIONS FAILURES`, `STATE` is `live`, `dead`, `quarantined`. Suspicion is
  not shown.

### 6.4. Other

- **The connection list** shows the node through which the connection went; after a retry —
  the retry node; the daemon repeats the "new connection" event when the node is selected.
- **`URLTestOutbound`** (a measurement of one item or a group from the app) returns the result only in
  the reply to the call.
- **Log.** `fastest`: `INFO` — an urgent switch, leaving a bad node, a change of the selection at the
  end of a check and after a complaint (`urltest: <group> switch (tcp): A [142ms] -> B [90ms]`, a node
  without a record — `[no record]`); `DEBUG` — every penalty.
  `failover`: `WARN` at start about a node without UDP. UDP through a node without UDP via the router
  — the router's `ERROR`, as in upstream. `balancer`: the self-healing lines —
  [138](HISTORY.md#task-138), "Status and logs".

## 7. Guarantees

The full lists are [ALGORITHM §6](ALGORITHM.md#6-what-must-hold) and
[ALGORITHM_BALANCER §6](ALGORITHM_BALANCER.md#6-what-must-hold). For a consumer:

- in `fastest` and hold a node's record is erased only by a probe; a connection error never does (I8);
- one connection gets no more than one second attempt from the group, and it does not move the
  selection (I9);
- a selection change caused by connection penalties does not break connections; one caused by a node
  death and by the final selection of a run does, per `interrupt_exist_connections` (I13);
- in `failover` there is one node for both networks, a node below the current one gets probes only on
  the ladder and traffic only in a retry, a move upwards needs two answers (I1–I3a);
- one run in flight per group, no more than one whole forced run per 5 s, except one more after a
  network change signal (I4);
- a UDP error does not change a record in any mode except the balancer (I5);
- a measurement from the app does not change liveness (I7);
- in `balancer` a live node does not change its slot, the keys of live slots do not move other than
  by the rules of a refused destination (a key shift, a move of a site, §2), a
  replacement is only by a candidate that answered, "the network is down" is not derived from probes,
  a freeze is only on a platform signal;
- in `balancer` with `base_domain` a host that answers through no node does not move its site, and a
  site moves no more than `pool` times between two checks of the group (I12, I13).

## 8. Limits

- There is no UDP check (STUN): a node with live TCP and dead UDP is not detected in any mode.
- There is no leaving a slow but live node: if it answers, it is alive. For selection by speed there is
  `fastest` with a numeric `tolerance`.
- Penalties are counted per connection, not per destination: a burst to one site gives as many
  penalties as it has connections.
- `failover` does not tell a dead node from an unreachable site; UDP in it has no second attempt, a
  measurement through the group is retried per F8.
- `balancer` over UDP: no key shift and no count, no pool selection by UDP ability.
- Balancing is by slots, not by load; `least_connection`, weights and a separate `loadbalance` type
  are not done.
- Self-healing sees only connections through the group; a close without a byte is not retried.
- An answer is the first byte from the destination. The core does not see what is inside: a page
  with a refusal is an answer, and a site follows a host that got one.
- A site that no pool node serves for all its hosts changes its node up to `pool` times after each
  check of the group, then stands until the next one.
- The group remembers up to 8000 hosts and sites with refusals, about 1 MB. When the table is full
  the record created first goes, in use or not: its site returns to the starting node, and the count
  of its moves starts anew.
- Without a scheduled check the count of moves and the marks are not lifted by time: the core sees no
  default route (it takes the network for absent and stops the timer of the group), the device sleeps,
  the group has had no connections for `idle_timeout`, the group is out of the active tree with idle
  suspend on, or no probe of the check answered. A manual check with an answer and a network change
  signal lift them in any case.
- `source_ip` on a router with IPv6 in the local network: one device comes from several addresses,
  an IPv4 one and IPv6 ones, and its connections to one site can get different keys.
- A connection whose program the core did not find gets the sender's address in place of it
  (`process|source_ip`) and can land on another node than the rest of that program.
- A measurement of one item in the clash API stays upstream and writes to the store.
- Huge groups are a config matter: the core does not introduce a ceiling or segmentation.
- Showing modes, penalties, the pool and the check state is a task of L×Box and the launcher.
- The cost and the accepted damage in numbers — [ALGORITHM §7](ALGORITHM.md#7-limits) (L1–L15)
  and [138](HISTORY.md#task-138), "Limits".

## 9. Differences from upstream without a knob and the cost of a merge

A config without lx keys behaves unlike upstream in three rows of the
[HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) register: [054](HISTORY.md#task-054) (the
`fastest` reaction to open errors), [125](HISTORY.md#task-125) (tick freshness and pause),
[168](HISTORY.md#task-168) (a selector member and a group member in one request, a UDP error as a
complaint, merging of forced runs, a network change for an unreachable group, the urgent switch, the
selected node first, the light group list). The removal condition of each row is in the register.

The logic is in the lx files `protocol/group/urltest_*_lx.go`: the mode policy
(`urltest_policy_lx.go`), `failover` (`urltest_ordered_lx.go`), hold (`urltest_hold_lx.go`),
penalties (`urltest_penalty_lx.go`), complaints (`urltest_complaint_lx.go`), runs and member group
(`urltest_runs_lx.go`), the urgent switch (`urltest_urgent_lx.go`), the tick (`urltest_tick_lx.go`),
the pool and self-healing (`urltest_balance_lx.go`, `urltest_pool_lx.go`, `urltest_rr_*_lx.go`),
status (`urltest_status_lx.go`), one-line entry points (`urltest_hooks_lx.go`). The `tolerance` type
is `option/urltest_tolerance_lx.go`, the mode names are `constant/urltest_lx.go`.

`// lx:` insertions into upstream files: `protocol/group/urltest.go` (entry points into lx code, no
branching by mode), `option/group.go` (the `tolerance` type, the
`balancer` block), `daemon/started_service.proto` and `daemon/started_service.go` (the `Group` and
`GroupItem` fields, `GetGroup`, `GetPool`, the call of the light list in `SubscribeGroups`),
`cmd/sing-box/cmd_api_group_show.go`, `experimental/libbox/command_types.go`,
`adapter/inbound.go`, `route/route.go`, `route/conn.go`, `common/trafficcontrol/tracker.go`,
`common/urltest/urltest.go`, `protocol/socks/outbound.go`,
`docs/configuration/outbound/urltest.md`. The list of self-healing insertions is the plan of
[138](HISTORY.md#task-138-plan). On a merge, check the upstream reaction to an open error in
`urltest.go` and `route/conn.go` and the freshness condition in `urlTestBatch.test`
([054](HISTORY.md#task-054-history), sync 2026-11-26; [125](HISTORY.md#task-125)).

## 10. How it is verified

- **Unit tests of `protocol/group`** under `LX_TAGS` and `-race` in lx-ci; every ALGORITHM rule has a
  test with the rule number in its name: `urltest_ordered_lx_test.go` (F1–F11, U1–U3, mode names,
  `tolerance`), `urltest_runs_lx_test.go` (R1–R5, G1–G3), `urltest_penalty_lx_test.go`,
  `urltest_urgent_lx_test.go` and `urltest_hold_lx_test.go` (§5.1–§5.2), `urltest_tick_lx_test.go`,
  `urltest_last_check_time_lx_test.go`, `urltest_dial_reselect_lx_test.go`; the balancer —
  `urltest_balance_lx_test.go`, `urltest_rr_*_lx_test.go` (the ALGORITHM_BALANCER rules one by one in
  `urltest_rr_algorithm_lx_test.go` and `urltest_rr_coverage_lx_test.go`); outside the package —
  `daemon` (W1, group status), `protocol/socks`, `protocol/http`, `protocol/masque`, `route`,
  `common/trafficcontrol`.
- **Modes stand** — the built core on loopback, NanoPi and Mac, 2026-11-30: order, return, ladder,
  retry, a selector and a nested group in the list, hold, merging of forced checks, a node without
  UDP ([168, report](HISTORY.md#task-168-implementation-report)).
- **Balancer stands** — A/B of bypassing a dead slot on the router 2026-10-22; stands 8–10 on NanoPi
  and checks through `impair` 2026-11-25…26; live subscriptions of about 300 nodes
  ([138, "How it was verified"](HISTORY.md#task-138)).
- **Device** — pool and sticky on CPH2411 2026-07-15, L×Box v2.15.4 + `v1.14.0-lx.5`
  ([019](HISTORY.md#task-019)).

## 11. Owner's decisions that are not reopened

- Three modes `fastest`, `balancer`, `failover`; hold is `fastest` with `tolerance: false`, with no
  separate key; the move in one release of the core, L×Box and the launcher (2026-11-29;
  [ALGORITHM §9](ALGORITHM.md#9-owners-decisions)).
- `failover` is by list order, a separate policy; it probes the current node and all above it; the
  current one is waited out until the end of its probe, the ladder is 5 s + 1 s; one connection
  retry, and only a check changes the selection; one node for both networks (2026-11-29…30;
  [ALGORITHM §9–§10](ALGORITHM.md#10-proposed-during-writing)).
- There is no leaving by speed in hold, the 2× / 1.5× rule is removed (2026-11-30;
  [126](HISTORY.md#task-126-history)).
- The `fastest` error model: a record is erased only by a probe; the second attempt names the guilty
  one; penalties 3 / 12 with halving per `interval`, neither a probe nor successful connections
  remove them; the urgent switch; `failover` and the balancer do not change, the P7 and P12
  divergences are left (2026-12-07; [168, chronology](HISTORY.md#task-168-history) §1). Rejected:
  the urgent switch once per run, a lifetime for penalties, counting by destinations, exempting
  tunnel nodes from penalties.
- Status: group details by an active `GetGroup` request, not by pushing subscription frames; the list
  is no more than 10 nodes; new clients do not support old cores (2026-12-07;
  [168, chronology](HISTORY.md#task-168-history)).
- Tick freshness from the end of the previous run and an `interval/2` pause in all modes except the balancer (2026-10-11;
  [125](HISTORY.md#task-125)).
- Balancer: slots are fixed, sticky by slot number, turning sticky off is `["none"]`;
  `least_connection` and `ttl_map` rejected ([019](HISTORY.md#task-019), log).
- Balancer self-healing: soft signs one by one give no conclusions; a freeze only on a platform
  signal, a retry in it is allowed; the lazy run reserve; the probe address determines node life; a
  network change without a signal (Modern Standby) and striking out a slow node are accepted limits
  ([ALGORITHM_BALANCER §9](ALGORITHM_BALANCER.md#9-owners-decisions); rejected —
  [138, chronology](HISTORY.md#task-138-history)).
- A manual balancer test erases the history of those that did not answer even with no answer; slots
  after it in an outage stay with the pool nodes until a check with a control (2026-11-26;
  [019, chronology](HISTORY.md#task-019-history)).
- `passive_check` is removed with no compatibility period (2026-10-07; [116](HISTORY.md#task-116)).
- `base_domain`, chains through `|` and the default `["process|source_ip", "base_domain|process|dest_ip"]`
  (2026-12-20; [chronology](HISTORY.md#sticky-base-domain-2026-12-20)): the starting slot is by the
  site; a host with a shift that got an answer moves the whole site, the answer on a retry counts,
  the records of all hosts of the site are erased on a move; a site has one circle of moves that
  answers do not reset, lifted by a check of the group; a single host keeps its rules, an answer
  resets its count; a refusal page is an answer. Rejected: one record of refusals per site without
  host records, a common ceiling for single hosts, lifting the ceiling only on a pool change, `?` as
  the chain sign.
- Huge groups are a config matter, not the core's.

## 12. Open

- **Device and field.** The 168 modes and the revision of 2026-12-07 on L×Box and the launcher,
  including an emulator with a 983-node subscription; a stand with live nodes and a network change
  with a nested backup group (N1, N2); a probe longer than 5 s on a ladder node (L7); a field check
  of balancer self-healing per [issue #76](https://github.com/Leadaxe/sing-box-lx/issues/76) on a
  router with a subscription (the issue was closed without it).
- **`last_check_time` in hold** (change of 2026-12-08, [chronology](HISTORY.md#hold-last-check-2026-12-08)) is not verified on an emulator and a device: the L×Box group screen must stop showing "Paused" under traffic.
- **Fill during a balancer run** (change of 2026-12-09, [chronology](HISTORY.md#balancer-fill-batch-2026-12-09)) is not verified on an emulator and a device: the core log must no longer contain a "takes the dead slot of" line about a node that itself took the slot in the same batch.
- **No unit tests** for skipping a run on a network change (N2), the `selected_udp` fill and the
  `WARN` at `failover` start (the last one is confirmed by a stand).
- **`base_domain`, chains and the new default** (2026-12-20,
  [chronology](HISTORY.md#sticky-base-domain-2026-12-20)) are in the code with unit tests
  per rule; scenarios 39–44 were run on a board with refusals of chosen nodes. Not checked: live
  traffic. Left: the forms of L×Box and the launcher
  know five component names, drop an unknown one on save and cannot write a chain.
- **Consumers.** L×Box and the launcher: the new mode names in generators, the `failover` form with a
  node order, `selected_udp`, the move to `GetGroup` together with the `lx.51` pin, `GetPoolState`
  and the pool self-healing fields.
