# sing-box-lx — urltest node selection modes

> 🌐 Русская версия: **[lx-urltest.ru.md](lx-urltest.ru.md)** · Feature: [URLTEST_BALANCE](../SPECS/FEATURES/007-URLTEST_BALANCE/FEATURE.md)

A `urltest` group probes its nodes and sends traffic through a live one. Upstream has one rule: the
lowest-delay node. sing-box-lx adds three more: hold one node, spread connections over a pool, keep a
reserve in list order.

Without `mode` the group works as `fastest` and always goes for the fastest node. Change the mode
when something else matters more:

| Situation | What to pick |
|---|---|
| the fastest node matters, and the list is small enough to probe whole | `fastest`, the default |
| a stable address and few probes matter more than speed: a phone, a site that dislikes a new IP | `fastest` with `tolerance: false` |
| one node is not enough, or the list has hundreds of nodes | `balancer` |
| there are main nodes and a spare one, a paid one for example | `failover` |

What each mode does:

| `mode` | Selection | Switches | Checked each `interval` |
|---|---|---|---|
| `fastest` (default) | the fastest good node, that is one with fewer than 3 [penalties](#connection-errors-and-penalties) | at the end of a check, to a node faster by more than `tolerance`; at once, away from a node that died or collected penalties | every node, the selected one first |
| `fastest` with `tolerance: false` | the fastest good node at selection time | only when the current one dies or collects penalties; the next one is again the fastest | only the current node |
| `balancer` | a pool of live nodes | connections are spread over the pool | the pool and a small reserve; every node with `pool_tolerance > 0` |
| `failover` | the first live node in the `outbounds` order | down the list when the current one fails, back up when a node above it comes back | the current node and every node above it |

The modes work in every build. The pool state for a UI (`GetPool`,
[lx-observability.md](lx-observability.md#nodes-and-groups)) needs a build with `with_lx_command`.

> ⚠️ A node that does not pass the probe address `url`, by a refusal or by silence, is dead for the
> group, even if other traffic goes through it; upstream does the same. Pick a `url` that every node
> can reach.

## Contents

- [1. Common fields](#1-common-fields)
- [2. fastest — fastest node](#2-fastest--fastest-node)
  - [Connection errors and penalties](#connection-errors-and-penalties)
  - [How a check moves the selection](#how-a-check-moves-the-selection)
  - [Holding a node: `tolerance: false`](#holding-a-node-tolerance-false)
  - [Limits of `fastest`](#limits-of-fastest)
- [3. balancer — pool with stickiness](#3-balancer--pool-with-stickiness)
  - [`balancer` fields](#balancer-fields)
  - [Slot-hash binding](#slot-hash-binding)
  - [Pool self-heal](#pool-self-heal)
  - [Example — urltest with balancer](#example--urltest-with-balancer)
- [4. failover — first live node in list order](#4-failover--first-live-node-in-list-order)
  - [Example — two main nodes and a reserve](#example--two-main-nodes-and-a-reserve)
- [5. How a group checks its nodes](#5-how-a-group-checks-its-nodes)
- [6. Choosing a mode](#6-choosing-a-mode)
- [7. Former names and migration](#7-former-names-and-migration)

---

## 1. Common fields

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `mode` | string | `fastest` | `fastest` — the fastest node, as upstream; `balancer` — a pool; `failover` — the first live node in list order. The former names `least_test` and `round_robin` are accepted with a startup warning ([§7](#7-former-names-and-migration)). Any other value is a startup error: `unknown urltest mode: …` |
| `tolerance` | int (ms) or `false` | `50` | in `fastest`: a number is the switch threshold in ms, omitted or `0` — `50`; `false` — never switch by speed, hold the node until it fails ([§2](#holding-a-node-tolerance-false)). `true` is a load error. Outside `fastest` the key is not used, and a startup warning says so (in `balancer` — see [§3](#3-balancer--pool-with-stickiness)) |
| `balancer` | object | — | `balancer` parameters; only with `mode: balancer`, with another `mode` it is a startup error: `urltest: balancer is only valid with mode: balancer`. The fields are in [§3](#3-balancer--pool-with-stickiness) |

The rest of the keys are upstream's and mean the same in every mode:

| Key | Default | Meaning |
|-----|---------|---------|
| `url` | `https://www.gstatic.com/generate_204` | the probe address |
| `interval` | `3m` | how often the group probes its nodes. With `fastest` and 100 nodes, `3m` is 2000 probes an hour, `15m` is 400 |
| `idle_timeout` | `30m` | without traffic through the group for this long the scheduled probes stop; the next connection starts them again. An `interval` above `idle_timeout` is a startup error |
| `interrupt_exist_connections` | `false` | whether a change of the selected node closes the open connections that came in through an inbound; the core's own connections are closed in any case |

## 2. fastest — fastest node

Every `interval` the group checks every node, the selected one first. At the end of the check it
moves to another node if that node is faster than the current one by more than `tolerance` ms
(default `50`). A group without `mode` does the same.

The fork adds a reaction to connection errors, in `fastest` with `tolerance: false` too. Three
terms describe it:

| Term | What it means | What it changes |
|---|---|---|
| dead | the node did not answer a check | the node's delay record is erased; it cannot be selected until it answers again |
| penalty | a connection through the node failed to open, and through another node it opened | the node is alive; from 3 penalties it is *bad* and ranks below the good nodes |
| complaint | a request to check a node out of turn | nothing by itself; the check decides |

Only a check makes a node dead. A connection error never erases a delay record.

### Connection errors and penalties

A TCP or UDP connection that fails to open through a node, for any reason except the client
leaving:

- does not erase the node's delay record and does not change the selection by itself;
- is opened once more through another node: the best of the other nodes that have a delay record
  and support the network. With no such node there is no second attempt;
- if it opens there, the application works through the second node, and the first node gets a
  penalty. The selection does not move to the second node;
- if it fails there too, nobody gets a penalty, and the application gets the first error: two nodes
  in a row point to the site or the local network;
- in every case the first node gets a complaint: it is checked out of turn, at most once every
  15 s (after a UDP error, at most once a minute). If it does not answer, its record is erased and
  the group selects again; if it answers, the penalty stays. After a double failure both nodes are
  checked, so a dead node with an old record loses it and stops being a candidate for second
  attempts.

The second attempt names the culprit. The kind of error and the type of the node (a proxy,
`direct`, WireGuard) play no part.

Penalties:

- A node with 3 or more penalties is bad. The group selects the fastest good node. A bad node is
  selected only when no good node with a record is left: then the one with the fewest penalties,
  the faster one on a tie.
- When the selected node becomes bad, the selection of that network leaves it at once. Open
  connections stay: the node is alive, and the rest of the traffic through it works. The node
  comes back by the usual choice at the end of a check, once its penalties have gone down.
- A penalty adds 1, up to 12. For every full `interval` since the node's last penalty the count
  halves, rounded down: 12 → 6 → 3 → 1 → 0. A node with 3 penalties stays bad for one `interval`,
  with 12 for three.
- A check answer and connections that open do not lower the count: they show that the node is
  alive, not that it works well.
- Every count of the group goes to zero on a manual re-check of the group or its parent (UI, CLI,
  Clash API), on a network change, on a core restart or config reload, and when every node with a
  record is bad. In the last case the group also runs a forced check, at most once every
  2 minutes.
- Each group keeps its own counts: a node in two groups has a count in each.

A delay test through the group (a parent group's check, a delay test from an app) gets no second
attempt and gives no penalties. The connection test gets a second attempt, but gives no penalties
or complaints and does not change the selection.

### How a check moves the selection

- The selected nodes are checked first: the TCP one and, if it differs, the UDP one. The other
  nodes follow in list order, 10 probes at a time.
- While the selected node has a delay record and is good, the selection does not change during the
  check. At the end of the check the group selects the fastest good node, with `tolerance`.
- **Urgent switch.** If the selected node has no record — its check failed, its record was erased
  earlier, or nothing is selected yet after start — the group does not wait for the end of the
  check. It moves at once to the fastest node that has already answered in this check, good nodes
  before bad ones; if nobody has answered yet, to the first node that answers. A node with a fresh
  record that a scheduled check skips counts as answered.
- From the first urgent switch on, the answers of the check go to the delay records as they come,
  not in one batch at the end.
- An urgent switch is an ordinary change of the selection: open connections are closed or kept by
  `interrupt_exist_connections`, at startup too (until then traffic goes through the first node of
  the list).
- A manual re-check that comes during a forced check joins it; one that comes during a scheduled
  check waits for its end and then runs ([§5](#5-how-a-group-checks-its-nodes)).

How long the selection stays on a dead node does not depend on the size of the group. Counted from
the start of the check, it leaves at once if the node refuses, after the 15-second probe timeout if
it is silent, and at startup as soon as the first node answers. The whole check takes longer the more
nodes there are: probes go 10 at a time.

The status of a group in the daemon API carries the penalties of each node, the check state and the
group settings ([lxd-grpc-api.md](lxd-grpc-api.md#message-field-reference)).

### Holding a node: `tolerance: false`

With `tolerance: false` a `fastest` group never switches by speed. It takes the fastest node and
stays on it while it answers and is good: a stable choice and one probe per `interval` instead of
checking every node.

**Selection.** The fastest live good node at the moment of choice; the order of the `outbounds`
list does not matter. Before the first check result it is the first node of the list. TCP and UDP
are held separately, as upstream; usually it is one node.

**Hold.** While the node answers and is good, the group stays on it, even if another one becomes
faster and even if the current one answers slowly. There is no return to the former best node.
Each `interval` only the held node is checked.

**Leaving the node.** Two cases:

- the node does not answer a probe → the same check tests the other nodes. The group moves at once
  by the urgent switch, and at the end of the check to the fastest live good node;
- the node becomes bad → the selection moves at once to the fastest good node by its record, and
  open connections stay. The records of the other nodes can be older than `interval`, so the new
  held node is checked at once; if it does not answer, as in the first case.

Connection errors, second attempts and penalties work as in
[Connection errors and penalties](#connection-errors-and-penalties). After a move the group holds
the new node.

**Forced check.** A group test from the UI, CLI (`sing-box api group urltest <tag>`) or Clash API,
and the check after a network change, test every node, the held one first, with the urgent switch,
and pick the fastest. This is the only way back to the fastest node while the current one is alive
and good.

The UI shows the delays of the other nodes as of the last check of every node.

```json
{
  "type": "urltest",
  "tag": "auto",
  "outbounds": ["proxy-a", "proxy-b", "proxy-c", "proxy-d", "proxy-e"],
  "url": "https://www.gstatic.com/generate_204",
  "interval": "15m",
  "mode": "fastest",
  "tolerance": false
}
```

How many probes this saves is in [lx-energy.md §6](lx-energy.md#6-urltest-probes-wake-sleepers-so-five-mechanisms-bound-them).

### Limits of `fastest`

These hold with a number in `tolerance` and with `false`.

- **A dead node that stays silent, with little traffic.** Three or more connections through it move
  the selection by penalties when their timeouts run out, in 15 s. One or two connections do
  not: the selection leaves with the complaint check, up to 30 s after the first connection.
- **A site that does not open only through the selected node.** Each such connection waits for its
  own error, up to 15 s, and goes to the second attempt, until the node has 3 penalties. One
  `interval` later it has 1 penalty and can come back, and two new errors move the selection away
  again: two delayed connections per `interval`.
- **A burst of connections to one site gives as many penalties as it has connections.** A page
  with six connections to a host unreachable through the node makes the node bad in a second, for
  two `interval`s; twelve connections, for three. Penalties are not counted per destination.
- **Up to two connection drops per check and network.** The urgent switch picks the first node that
  answered, not the best one, and the final choice at the end of the check can move away from it.
  Both follow `interrupt_exist_connections`.
- **The local network is down.** Connections fail through every node, so nobody gets penalties.
  Complaint checks take selected nodes off one by one, one every 15 s, until a network change or a
  scheduled check.
- **Nested groups multiply attempts.** Each group has its own second attempt: a connection through
  a `fastest` parent whose member is a `fastest` group can be opened up to four times.
- **A penalty belongs to the node the member resolves to.** A member group that changed its
  selection does not carry the penalties of its former node.
- **A failure after the connection has opened is not seen.** A site that closes the stream without
  data gives no second attempt and no penalty.
- **A node whose TCP works and UDP does not is not detected**: the check is TCP only.

Every rule and constant is in [ALGORITHM.md §5.1–§5.2 and §7](../SPECS/TASKS/019-URLTEST/ALGORITHM.md#51-fastest).

## 3. balancer — pool with stickiness

`balancer` spreads connections over a pool of live nodes, 3 by default. With the default
`pool_tolerance: 0` each `interval` checks the pool and a small reserve, not every node, so the mode
suits lists of hundreds of nodes. A node is picked once per connection; a UDP/QUIC session stays on
its node. The upstream `tolerance` field does not apply here; `pool_tolerance` takes its place. If
`tolerance` is set and `pool_tolerance` is not, a startup warning says so.

### `balancer` fields

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `pool` | int | `3` | how many nodes the pool holds. `0` or omitted — `3`; negative is an error. The pool holds no more nodes than `outbounds` has |
| `pool_tolerance` | int (ms) | `0` | `0` — the pool is filled with live nodes without comparing delays, and the check stops once it has found `pool` live nodes plus a reserve of `max(⌈pool/2⌉, 1)`; the mode for large lists. `> 0` — every node is checked and the pool keeps the fastest `pool`; a pool node is replaced only when an outside node beats it by more than `pool_tolerance` ms. The maximum is `15000`, the probe timeout: a larger value is a startup error |
| `sticky_hash` | string[] | `["process\|source_ip", "base_domain\|process\|dest_ip"]` | what the binding key is built from (see [Slot-hash binding](#slot-hash-binding)): `process`, `domain`, `base_domain`, `source_ip`, `dest_ip`, `dest_port`, or a chain of them with `\|`. Omitted or `[]` — the default. Only `["none"]` turns the binding off. An unknown component is a startup error: `unknown urltest sticky_hash component: …` |

> ⚠️ `"sticky_hash": []` does not turn the binding off. The sing-box config decoder reads an
> empty array as an omitted field, that is, as the default. `["none"]` turns the
> binding off; `none` together with another component is an error.

The number of slots does not change: a dead node's slot stays empty until a live replacement is
found, and the live nodes stay in their slots. While the pool has a live node, new connections
skip the empty slot: its sticky keys spread evenly over the live nodes and come back once the
slot is filled again; without the binding the rotation runs over the live nodes. A quarantined
node is skipped the same way. A failed connection starts
the [self-heal](#pool-self-heal).

A node is live or dead by its delay record, which every group of the core shares. So a failed
check of the node in another group, and a manual delay test of one node in the Clash API
(`/proxies/{name}/delay`) with a short timeout that does not complete, also take it out of
rotation until the next pool check (at most `interval` plus the probe time). A connection error in
a `fastest` group does not erase the record ([§2](#connection-errors-and-penalties)). The daemon's
`URLTestOutbound` neither writes nor erases the record ([§5](#5-how-a-group-checks-its-nodes)).

### Slot-hash binding

A flow's key is bound not to a node but to a slot number: `slot[hash(key) % pool]`. When the
node in a slot changes, the replacement takes the same slot. So the keys of the other slots stay
on their nodes, and their connections are not reopened. With `pool_tolerance > 0` the scheduled
check can swap a slot's live node for a faster one — that is the point of the mode; the slot's
keys move to the new node.

By default the key is the program and the site: `["process|source_ip", "base_domain|process|dest_ip"]`.
`|` joins a chain, and the first component of it that has a value is taken. So a connection with no
known program (a router serving its local network) is told apart by the address of the device, and one
with no domain — by the program, then by the destination address.

`base_domain` is the site: `auth.example.com` and `api.example.com` give `example.com`, so the
subdomains of a site go through one node and the site sees one address. The ending is looked up in the
Public Suffix List built into the core: `shop.example.co.uk` gives `example.co.uk`, and
`alice.github.io` and `bob.github.io` stay different sites. `domain` is the full name: subdomains may
go through different nodes.

Both take the domain from the original request, and it stays filled after the router resolves the
domain to an IP. Keep one of them in the key for domain traffic: `dest_ip` is empty until the resolve,
so a key of only `source_ip`/`dest_ip`/`dest_port` puts every such flow of one source on one slot.

With `base_domain` a site moves as a whole. A host refused on the node of the site goes to the next
node; once it gets an answer there, the whole site moves after it. A host refused everywhere goes round
alone and returns, and the site stays. Between two checks of the group a site moves at most `pool`
times, then it stands until the next check ([a site moves as a whole](../SPECS/TASKS/019-URLTEST/HISTORY.md#sticky-base-domain-2026-12-20)).

### Pool self-heal

The pool recovers from a node failure without waiting for `interval`. It is always on and has no
config keys.

With an `interval` of 15 minutes, a node that dies right after a check would keep its share of new
connections until the next one. So the recovery is driven by the connections themselves. A
connection that does not open through the dead node opens through the next one, and a live node
takes the dead one's slot. A site closed to one node moves to another node of the pool, while the
rest of the traffic stays on its nodes by stickiness.

One error decides nothing: silence, a node's refusal or a client leaving give only a retry
through another slot, a probe of the node and a count. A node is struck out only when it stayed
silent on its own probe while a control node in the same check answered. If nobody answered,
there is no conclusion and the pool does not change. After a strike-out the slot stays empty until
there is a replacement, and only a node that answered its own probe takes it. The replacement is
looked for among the nodes outside the pool; the live pool nodes are left alone.

With `pool_tolerance: 0` the scheduled check looks for live nodes not only for the pool but also
for a reserve of `max(⌈pool/2⌉, 1)` nodes. Reserve nodes carry no traffic, but they are taken
first for a replacement, so a slot is usually filled within a fraction of a second.

While nobody answers, checks get rarer. If every candidate has been asked and none answered, the
pause between checks grows: 15 → 30 → 60 → 120 s. Any probe answer or platform signal (a wake, a
network change) brings it back to 15 s, and a connection opened during a long pause gives one
extra check. The whole core runs at most 16 self-heal probes at once, and a node with the same
probe URL is checked with one probe for all groups.

If `balancer` groups are nested (one is a node's `detour` or a member of another), only the
outer group retries a connection, so retries do not multiply.

#### What the application sees when a node fails

| What happened | What the group does | What the application sees |
|---|---|---|
| A pool node died between checks: the server process stopped, the host went down | A connection that does not open through the node is retried through another slot, and the node gets a probe. Silent while the control answered — it is struck out, in under a second on a connection refusal; its slot gets a replacement | No failed connection. If the host is down rather than the process, the first connection waits for the failure and goes to the retry; from the fifth second of waiting new connections skip the slot |
| A node accepts connections and stays silent | After 5 s new connections skip its slot, and the node gets a probe. 41 s after the silence began the node is struck out and replaced. Connections still opening through it are retried through another node; open connections still waiting for a first byte are closed | Connections that reached the node in its first 5 s are lost; the application repeats a closed one |
| A destination is unreachable through one node: a geo-restriction, the site bans the node's address | An explicit refusal from the node or the site — the connection is retried through another slot at once, and the destination moves to the next slot. A close without a code or a site silent for over 15 s — the destination moves on the second such case on the same node, if the node answered other sites in between. A SOCKS "general failure" reply and a client leaving before the answer do not move the destination. Other destinations stay on their nodes | On an explicit refusal — nothing; otherwise the first request can fail (see the limits), the next ones go through another node |
| A node answers probes but fails a noticeable share of connections | A node goes to quarantine when it has had at least 8 connections, at least 3 of them failed, and the share of failures is at least 5 % and more than twice the pool median: its slot is skipped and gets a replacement until the next scheduled check or network change. A node struck out twice between scheduled checks goes to quarantine the same way. The scheduled check always probes quarantined nodes | Fewer failed connections |
| The local network is gone: device sleep, a Wi-Fi or mobile network switch, an ISP outage | The group does not conclude "the network is down" from probes: when nobody answers, nobody is struck out. A wake, a network change or a clock jump over 10 s freezes the group for 15 s: the retry through another slot works, there are no conclusions and no records | The same pool once the network is back |

Limits:

- Only `mode: balancer` recovers this way. `fastest`, with `tolerance: false` too, gives a
  connection that failed to open a second attempt and the node a penalty
  ([§2](#connection-errors-and-penalties)); in
  `failover` a TCP connection that failed to open is retried once through another node and starts
  a check of the current node, and the selection stays ([§4](#4-failover--first-live-node-in-list-order)).
- The first request to a destination closed to a node without an explicit refusal can fail.
  Through VLESS, Trojan, VMess and Shadowsocks such a failure shows only after the connection has
  opened, so the group does not retry it; the application does, and the destination moves to
  another node from the second failure.
- On nodes that close connections en masse without an answer, destinations occasionally move
  once too often.
- A node that takes longer than 15 s on half of its probes is struck out as silent.
- If the reserve is struck out or empty, a large group with a small pool can take minutes to find
  a replacement.
- A destination stays on its new slot until the core restarts. The table holds 8000 hosts and
  sites, 1 MB of memory, and the oldest drops out when it is full. A destination closed through every
  pool node returns to its own slot until the next check or network change.
- A site whose hosts need different nodes changes its node up to `pool` times after each check. An
  answer is the first byte from the destination: a page saying "access denied" is an answer too.
- While the core sees no default route, or the device sleeps, the scheduled check does not run, and the
  count of moves stays; a manual check or a network change resets it.
- With stickiness off (`sticky_hash: ["none"]`) destinations do not move; dead and quarantined
  nodes are still skipped.
- UDP is covered in part: a flow that fails to open is retried and a dead node is struck out for
  UDP too, but UDP failures move no keys and do not count toward quarantine.
- A network change the platform does not report (Windows Modern Standby included) can strike out
  a live node once. It comes back by itself at the next replacement or check.
- Each connection costs a little extra work when it opens. Download and upload speed stay at the
  level of a build without self-heal; the difference shows only in a synthetic run of thousands
  of very short connections in a row ([measurements](../SPECS/TASKS/019-URLTEST/HISTORY.md#task-138-implementation-report)).

`sing-box api group pool <tag>` (a build with `with_lx_command`) shows the state: three lines for the
group and a slot table with `STATE`, `CONNECTIONS` and `FAILURES`:

- `live` — the node answered its last probe;
- `dead` — it did not, and no replacement has taken the slot yet;
- `empty` — the node was struck out, and no replacement has answered yet;
- `quarantined` — the node fails connections more often than the rest or was struck out twice; new
  connections skip it until the next check or network change;
- `Shifted keys` — sites closed to their node that have moved to the next pool node;
- `Address problems` — sites that did not open through any pool node and went back to their own node
  until the next check or network change;
- `Frozen` — for 15 s after the device wakes, the network changes or the clock jumps, the group
  draws no conclusions; the retry through another slot works.

The daemon's `GetPool` carries the same: per slot `quarantined`, `connections` and
`confirmedFailures`, per group `shiftedKeys`, `markedKeys`, `frozen` and `frozenSeconds`. In
libbox the group fields come with `GetPoolState` ([lx-observability.md](lx-observability.md#nodes-and-groups)).
The connection list shows the node each connection went through, including a retry. The full
rules are in [the dead-slot skip spec](../SPECS/TASKS/019-URLTEST/HISTORY.md#task-138), the exact
definitions and constants in [ALGORITHM_BALANCER.md](../SPECS/TASKS/019-URLTEST/ALGORITHM_BALANCER.md).

### Example — urltest with balancer

```jsonc
{
  "type": "urltest",
  "tag": "auto",
  "outbounds": ["proxy-a", "proxy-b", "proxy-c", "proxy-d", "proxy-e"],
  "interval": "15m",
  "mode": "balancer",
  "balancer": {
    "pool": 3,
    "pool_tolerance": 0,
    "sticky_hash": ["process|source_ip", "base_domain|process|dest_ip"]   // the default; ["none"] to disable stickiness
  }
}
```

For a large node list, `pool_tolerance: 0`, a small `pool` and a longer `interval` give the
fewest checks.

> 📖 [Field reference](../docs/configuration/outbound/urltest.md): every field and the binding key
> components.

## 4. failover — first live node in list order

`failover` is for a reserve: traffic goes through the main nodes, and a spare node (a paid one,
for example) carries traffic only while every node above it is silent. The group comes back up as
soon as a node above answers again. The order of `outbounds` is the order of preference.

**Selection.** The first live node from the top of the list works, one node for TCP and UDP.
Before the first check ends it is the first node of the list. Speed plays no part.

**What is checked.** Each `interval` the group checks the current node and every node above it,
at once. Nodes below the current one are not checked while it answers; the exceptions are the
search for a replacement and the connection retry below.

**The current node is waited for until its check ends.** If it answers, it stays, however long the
answer took. It is dead only when its check ends with a refusal or the 15-second probe timeout runs
out.

**A replacement is searched for while the current node is silent.** After 5 seconds of silence the
group checks the next node in the list, then one more node below every second; the checks already
started go on. A node that answers stops the descent: nobody below it is checked. If the current
node refused at once (a refused connection), the search starts at once, and a node that refuses
makes the next one start without waiting. A group runs one such search at a time.

**Choice.** When the current node is found dead, the group moves to the topmost node that answered,
above the former current one or below it. A silent node above the one that answered keeps its
priority for 5 seconds from the start of its check: until then the group waits for its answer.
Checks that have not ended by then are cancelled and record nothing: the node becomes neither live
nor dead. If nobody answered, the group goes back to the first node of the list.

**Back up.** A node above the current one answered: 2 seconds later it is checked again. If it
answered both times, the group moves to it at once; if several nodes answered both times, to the
topmost of them. A single answer changes nothing.

**Forced check.** A group test from the UI, CLI (`sing-box api group urltest <tag>`) or Clash API,
and the check after a network change, are the same run as the scheduled check: the current node and
every node above it, at once. The nodes below the current one are checked only in the search for a
replacement.

**Connection errors.** An error opening a connection through the current node does not change the
selection and does not erase the node's delay record. It starts a check of the current node: after
a TCP error at most once every 15 seconds, after a UDP error at most once a minute
([§5](#5-how-a-group-checks-its-nodes)); only the check changes the selection. A TCP connection
that failed to open for any reason except the client leaving is opened once more through another
node: through the replacement the search has already found, otherwise through the next node in
the list. If that fails too, the application gets the first error. UDP is not retried. The
penalties of [§2](#connection-errors-and-penalties) do not apply in this mode: the order of the list
is the user's, and a node does not drop for errors.

**UDP.** UDP goes through the current node. While the current node does not support UDP by its
type, UDP through the group does not work: the router refuses the flow, as upstream, with an
`ERROR` line `UDP is not supported by outbound: <tag>`, and the group does not switch because of
it. At startup a `WARN` line names the nodes of the group that do not support UDP.

**Switching.** Whether old connections are closed when the group switches is decided by
`interrupt_exist_connections`.

**What does not apply.** `tolerance` is not used, and a startup warning says so. `balancer` is a
startup error.

How long a switch takes:

- nodes that answer with a refusal are passed in a fraction of a second;
- the group leaves a silent current node after its 15-second timeout, and by then the search has
  found the replacement, however many silent nodes stand between them: with three silent nodes and
  a live fourth one, about 15 s;
- if the current node refused at once and `n` nodes below it are silent in a row, about
  5 + n − 1 seconds.

The way back up costs 2 s and one more probe of the nodes that answered.

### Example — two main nodes and a reserve

```json
{
  "type": "urltest",
  "tag": "auto",
  "outbounds": ["main-a", "main-b", "reserve"],
  "url": "https://www.gstatic.com/generate_204",
  "interval": "3m",
  "mode": "failover"
}
```

- Normally `main-a` works. Each `interval` only `main-a` is checked; while it answers and
  connections through it open, `main-b` and `reserve` get neither traffic nor probes.
- The `main-a` server stops and refuses connections. A connection that hit the refusal opens once
  more through `main-b`, and the error starts a check of `main-a`. It refuses, the search checks
  `main-b` at once, `main-b` answers, and traffic goes through `main-b`. From now on each
  `interval` checks `main-b` and `main-a`, but not `reserve`.
- The `main-b` host goes silent. The group waits for its check up to 15 s; from the 5th second it
  checks `reserve`, which answers. When the check of `main-b` times out, the group moves to
  `reserve`. Each `interval` now checks all three nodes.
- `main-a` comes back: it answers a check, answers again 2 s later, and the group returns to
  `main-a`. If only `main-b` came back, the group would return to `main-b` the same way.
- A site that does not open through `main-a` alone opens through the retry via `main-b`; the check
  of `main-a` answers, and the rest of the traffic stays on `main-a`.

Limits:

- `failover` does not tell a dead node from an unreachable site. A node that answers probes but
  breaks connections stays current: a complaint starts a probe, and the probe answers. Connections
  that failed to open go through the retry via the next node; a site that is unreachable not at
  opening but later (the stream closes without data) is neither seen nor retried by the group.
- A silent current node is replaced only after its 15-second timeout. Until then the group stays on
  it, and the retry saves connections: through the next node, and once the search has found a
  replacement, through it.
- Nodes below the current one get single connections and probes while it is alive: the retry sends
  a failed connection to the next node, and a current node silent for over 5 seconds starts a check
  of the next one. A reserve at the end of the list is touched only when every node above it is
  silent or when the current node stands right before it.
- A slow but live node on the way down can lose: a node that takes longer than 5 s to answer loses
  its priority to a node below it that answered. The group returns to it by the usual way back up
  if it answers twice on later checks.
- Nodes below the current one can also get probes that do not come from this group: from another
  group they also belong to, from the own timer of a nested group, from delay tests of an app.
- A forced check does not refresh the delays of the nodes below the current one; in the UI their
  delays are as of their last check.

## 5. How a group checks its nodes

These rules hold in every mode.

- **Scheduled check.** The group timer runs it each `interval`, and it checks only the nodes the
  mode names (the table at the top). After `idle_timeout` without traffic through the group the timer
  stops until the next connection. A check that lasts longer than `interval` is followed by at least
  half an `interval` of quiet.
- **Forced check.** A group test from the UI, CLI or Clash API, a network change, the emergency run
  of penalties. `fastest` and `balancer` check every member, `failover` — the current one and
  every one above it, and goes lower only for a replacement.
- **A member that is a group is checked with one request through it.** The parent does not go
  inside a nested group: the nested `urltest` checks its own members by its own mode. The exception
  is a forced check: a nested `urltest` group that the forced check reached runs its own forced
  check; one it did not reach is left alone.
- **A selector is never expanded.** A selector in the list gets one request through its active
  item; the items that are not selected are not checked. A test of the selector itself from the
  API checks all its items.
- **Forced checks of one group merge into one.** A request that comes during a forced check
  joins it. One that comes less than 5 seconds after the end of a forced check gets its result. One
  that comes during a scheduled check waits for its end and then runs. A re-test from an app follows
  the same rules. A check cut short by the timeout of whoever asked for it, and a check started
  before the latest network change, give their result to nobody else: a new check runs.
- **A tunnel node that is not ready yet is checked again.** The nodes `masque-client` (WARP),
  `openvpn-client`, `openconnect`, `sstp-client`, `ikev2-client` and `netbird` bring their tunnel up in the
  background — after the core starts, the network changes, the device wakes up — and refuse a
  delay measurement at once until then ([a user connection](lx-connection-path.md#while-a-tunnel-is-coming-up-a-connection-waits) is held until the tunnel
  is ready meanwhile, for up to 15 seconds, by every one of them but `netbird`). A check of the group in those fractions of a second does not wait
  for them and ends as usual, and such a node, and only it, is checked again 5, 15 and 30 seconds
  after it. The first answer cancels the remaining rechecks; a node not ready at the third one
  waits for the next scheduled check. An answer to a recheck is an ordinary check result: `fastest`
  moves to the node if it is faster than the selected one by more than `tolerance`; `failover`
  returns to a node higher in the list after the second answer; `balancer` gives it only an empty
  or a dead slot; holding (`tolerance: false`) does not change its node. Connections at such a
  change are broken or kept per `interrupt_exist_connections`. The numbers are not configurable.
  A node with `on_demand` that sleeps when the group checks it, Tailscale included, gets the same rechecks. WireGuard, AWG and
  Tailscale without `on_demand` get none: a connection through them waits for the tunnel itself
  ([the rules of the recheck](../SPECS/TASKS/019-URLTEST/ALGORITHM.md#47-a-member-that-is-not-ready)).

  The log has these lines at INFO:

  | Line | What it means |
  |---|---|
  | `urltest: <group> <node> is not ready, rechecks follow` | the tunnel of the node is not up yet, rechecks will come |
  | `urltest: <group> <node> is ready: 286ms` | the node answered a recheck, this is its delay |
  | `urltest: <group> <node> is still not ready, it waits for the next run` | all three rechecks are over and there is no tunnel |

- **Only a TCP probe decides whether a node is alive.** An error opening UDP is a complaint: the
  node's delay record is not erased, the error itself does not change the selection, and the node
  gets an ordinary TCP check, at most once a minute per node; that check decides. In `fastest` the
  connection also gets a second attempt through another node that supports UDP, and the node a
  penalty if it opens there ([§2](#connection-errors-and-penalties)). A node that does not support UDP
  by its type is not a complaint and gets no check: the router refuses the flow, as upstream, with
  an `ERROR` line `UDP is not supported by outbound: <tag>`. `balancer` reacts to UDP by its own rules (the
  [limits of the self-heal](#pool-self-heal)).
- **UDP in `fastest`** has its own selection among the nodes that support UDP, and it can differ
  from the TCP node; the daemon shows it in the group status as `selected_udp`
  ([lxd-grpc-api.md](lxd-grpc-api.md)).
- **A delay test from an app does not change liveness.** The daemon's `URLTestOutbound` neither
  writes nor erases the delay record of the core: the delay comes only in the call's reply. A
  single-node delay test in the Clash API is upstream code and still writes the record.

A node whose TCP works and UDP does not is not detected in any mode: there is no UDP check.

## 6. Choosing a mode

The table of situations is at the top of this document. If two modes fit, the number of probes
decides: a probe wakes a sleeping WireGuard node and spends the battery of a phone. For a group of
20 nodes with one live node on top of the list and `pool: 3`:

| Mode | Probes per `interval` |
|---|---|
| `fastest` | 20, every node |
| `fastest` with `tolerance: false` | 1, the held node |
| `balancer`, `pool_tolerance: 0` | 5: the pool of 3 and a reserve of 2 |
| `balancer`, `pool_tolerance > 0` | 20, every node |
| `failover` | 1 while the first node of the list is alive; otherwise the current node and every node above it |

What this means for the battery is in [lx-energy.md §6](lx-energy.md#6-urltest-probes-wake-sleepers-so-five-mechanisms-bound-them).

## 7. Former names and migration

| Former config | Now |
|---|---|
| `mode: least_test` | `mode: fastest` or no `mode`; the former name is accepted with a startup warning |
| `mode: round_robin` | `mode: balancer`; the former name is accepted with a startup warning |
| `mode: failover` that held the fastest node until it failed | `mode: fastest` with `tolerance: false`. A config with `mode: failover` still starts, but works by list order ([§4](#4-failover--first-live-node-in-list-order)) |

A node that answers is alive, however slowly. The rules are in [the group mode policies spec](../SPECS/TASKS/019-URLTEST/HISTORY.md#task-168),
the exact definitions and constants in [ALGORITHM.md](../SPECS/TASKS/019-URLTEST/ALGORITHM.md).
