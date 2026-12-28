# FEATURE 007 — URLTEST_BALANCE — load balancing in urltest

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|-------|-------|
| Type | Product feature |
| Build tag | — (`with_lx_command` exposes the pool state to the client) |
| State | ✅ In releases. The pool and sticky are checked on a device; the modes, self-recovery and penalties — by unit tests and stands |

## Contents

- [Purpose](#purpose)
- [Controlled parameters](#controlled-parameters)
  - [Mode](#mode)
  - [`tolerance`](#tolerance)
  - [Balancer](#balancer)
- [Inputs](#inputs)
- [Outputs](#outputs)
- [Data flow](#data-flow)
- [Rules and guarantees](#rules-and-guarantees)
  - [Checks (all modes)](#checks-all-modes)
  - [Holding: `fastest` with `tolerance: false`](#holding-fastest-with-tolerance-false)
  - [`failover` mode](#failover-mode)
  - [Connection errors and penalties (`fastest`)](#connection-errors-and-penalties-fastest)
  - [Urgent switch (`fastest`)](#urgent-switch-fastest)
- [Boundaries](#boundaries)
- [Tasks of the feature](#tasks-of-the-feature)
- [Documentation](#documentation)
- [Maintenance notes](#maintenance-notes)

## Purpose

The feature extends the `urltest` group, which in upstream sends all traffic to the one fastest node,
with three capabilities:

- **load distribution** across several nodes with sticky: related
  connections stay on one node, so that the distribution does not break application
  sessions;
- **holding a node**: stay on a working node until it fails, checking
  only that node;
- **reserve by order**: the first live node of the list works, a spare
  is switched on when the nodes above it do not answer, and the group returns to the top as
  soon as a node above is alive again.

The `mode` key selects the capability. In releases before `v1.14.4-lx.40` the modes were called
`least_test`, `round_robin` and `failover`, and `failover` meant holding a node
([SPEC 168](../../TASKS/019-URLTEST/HISTORY.md#task-168)).

## Controlled parameters

Inside the block of an outbound of type `urltest`.

### Mode

| `mode` | Selection | Switching | What is checked every `interval` |
|---|---|---|---|
| `fastest` (default) | the fastest of the good ones | at the end of a check — to a node faster than the current one by `tolerance`; immediately — away from a node that died or collected penalties | all nodes, the selected one first |
| `fastest` with `tolerance: false` | the fastest of the good ones at the moment of selection | only when the current one died or collected penalties; the next one is again the fastest | only the current node |
| `balancer` | the pool of live ones | rotation over the pool | the pool nodes (lazily) |
| `failover` | the first live one by list order | down when the current one fails, up when a node above comes alive | the current node and all above it |

The former names `least_test` (`fastest`) and `round_robin` (`balancer`)
are accepted with a warning at startup.

### `tolerance`

| Value | Meaning |
|-------|---------|
| number, ms | the speed switching threshold in `fastest`; without the key and at `0` — 50 |
| `false` | in `fastest` — do not switch by speed at all: hold the node until it fails |
| `true` | a startup error |

Outside `fastest` the key is not used and gives a warning at startup.

### Balancer

The `balancer` block, applicable only with `mode: balancer`; with another
mode its presence is an error.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `pool` | integer, negative is an error | 3, also for `0` | How many nodes to hold in the pool at the same time |
| `pool_tolerance` | integer 0…15000, ms | 0 | `0` — fill the pool with the first live nodes; `> 0` — take the best by delay and displace those worse than the threshold. More than 15000 is a startup error: delays of live nodes hit the 15-second probe timeout anyway |
| `sticky_hash` | list | `["process\|source_ip", "base_domain\|process\|dest_ip"]` | What the sticky key is made of |

Components of `sticky_hash`: `process`, `domain`, `base_domain`, `source_ip`, `dest_ip`,
`dest_port`. An element of the list is one component or a chain through `|`, which gives the
first non-empty value: `process|source_ip` is the program, and where the core does not know it,
the address of the sender. `base_domain` is `domain` cut down to the base domain of the site:
`auth.example.com` and `www.example.com` both give `example.com`. To turn sticky off, set
`["none"]`.

> ⚠️ An empty list `[]` does not turn sticky off: it is indistinguishable from an omitted key and means
> the default. Set `["none"]`.

Plus the standard `urltest` keys: `outbounds`, `url`, `interval`,
`idle_timeout`, `interrupt_exist_connections`. In `failover` the order of
`outbounds` is the order of preference.

## Inputs

- **Config** of the group: the list of members and the parameters above. A member is a node or
  another group (`urltest`, selector).
- **Connections from applications** with their attributes: the initiating process, the domain
  of the request, the source and destination addresses.
- **Results of liveness checks** of nodes.
- **Errors of opening live connections**, TCP and UDP, in all modes.
- **Outcome of live connections** of `balancer`: an explicit refusal with a code, an open
  failure, a close without a single byte, the first byte, a wait longer than 5 and 15 s,
  the client leaving.
- **Platform signals**: device wake-up, network change, a divergence
  of wall and monotonic clocks of more than 10 s.

## Outputs

- **Node selection** for every connection.
- **Group status**: the mode, the selected node and, in `fastest`, the node for UDP
  when it differs from the selected one; the `tolerance` threshold, holding, the check
  period, the check state (running, forced, whether there was an urgent
  switch, the end of the last one) and the penalties of each node
  ([SPEC 168 §6](../../TASKS/019-URLTEST/HISTORY.md#6-наблюдаемость-и-лог)).
- **Pool state** — occupied slots and their nodes, for `balancer` also the quarantine
  and slot counters, the number of shifted and marked keys and the freeze;
  available to the client through [OBSERVABILITY](../006-OBSERVABILITY/FEATURE.md)
  (`GetPool`, `sing-box api group pool`).
- **The connection's node** in the connection list — the one through which the connection
  actually went, including after a retry.

## Data flow

The scheme below is the `balancer` mode. In the other modes a connection goes through
the selected node of the group; how the selection changes is described in the mode sections.

```
connection → collect attributes (process, domain, addresses)
           → sticky key from the sticky_hash components
           → hash of the key (+ key shift) → slot number in the pool
           → the node occupying this slot
                    │
      slot node dead or in quarantine → a live pool slot (the slot itself does not change)
      slot under suspicion → another slot, as long as there is a slot without suspicion
                    │
           open → first byte → success
                    │
      did not open → one retry through another slot
                   → quick refusal: liveness probe of the node (it stayed silent → bypass and check)
      explicit refusal by the node or the site → retry + the key at once to the next slot
      closed without a byte / site silent > 15 s → a key mark on the node;
                   a second mark when the node answered others in between → key shift
      wait > 5 s → suspicion on the slot + liveness probe (silent → check)
                    │
      pool check (after a round pause): probes of all pool nodes,
        nobody within 5 s — candidates outside the pool in batches; the first answer is the control
        a node is silent on the deciding probe, the control answered before and after →
             the node is struck off: history erased, its opens go to retry,
             connections without a first byte are closed, the slot is empty until replaced;
             struck off a second time within a run interval → quarantine until a run
        the control did not answer → no verdict, nothing is touched
        replacement into a slot — only a candidate that answered its own probe
        a key shifted as many times as there are slots → "problem in the address"
      empty slot at selection → search for a replacement among candidates, the pool is not touched
      a round with no answer when all candidates were polled → pause 15 → 30 → 60 → 120 s;
        an answer to any probe or a platform signal → 15 s again

confirmed node failures ≥ 5 % and > 2× the pool median → quarantine until a run

platform signal (wake-up, network change, clock > 10 s) → freeze for 15 s:
        only a retry through another slot works; no conclusions and no records

top-up test: a slot is empty or the node is dead → fill the slot with a candidate that answered;
        lazy — up to pool + max(⌈pool/2⌉, 1) live ones: the reserve does not take a slot,
        but is taken first as a replacement; quarantined nodes are always probed;
        clear the "problem in the address" marks and the quarantine
```

The pool is a set of slots of a fixed size. Nodes change inside a slot,
the slots themselves are not rearranged: the same key always comes to the same
slot (a shifted key — to the slot with its own shift). The liveness check of a node
is done lazily — on access, not on a schedule for the whole list;
between scheduled checks `balancer` learns of a node's death from the failures of
live connections.

## Rules and guarantees

- **The sticky key is computed from the domain of the original request**, not from the address
  it resolved to. A repeated DNS resolve and a change of the node's IP
  do not break sticky.
- **With `base_domain` a site with all its subdomains goes through one node** and moves to another
  node as a whole: a subdomain that was refused goes to the next node alone, and once it gets an
  answer there, the whole site follows it. A subdomain that answers nowhere does not move the site.
  A site moves no more than `pool` times between two checks of the group.
- **The same key goes to the same slot.** The binding of a key to a slot is computed from
  a hash, so reconnects and restarts do not blur the distribution.
  The exceptions are a key shift, through whose node the site is unreachable
  (the rule below), and a move of a site with `base_domain` (the rule above); shifts live in memory
  until a restart.
- **Replacing a dead node does not touch neighboring slots** — the other
  flows stay on their nodes. The exception is `pool_tolerance > 0`: a run
  may replace a live node of a slot with a faster one (by more than the threshold), which is
  the point of the mode; the slot's keys move to the new node.
- **A dead node gets no new connections while the pool has live ones.** The slot of a node that did not
  answer the last probe or was struck off stays empty until replaced; the number of slots does not
  change, and selection bypasses the empty slot. With sticky the keys of dead slots are spread over the
  live slots equally, each key always to the same one, and return as soon as the slot is occupied again;
  the keys of live slots do not move. Without sticky the rotation goes over the live slots equally. If
  all are dead, the slot is selected as if they were alive. The bypass begins with the failure of a
  scheduled probe or earlier, with the verdict of a pool check.
- **A hung node is bypassed before a verdict.** A connection or open that waits
  longer than 5 s puts suspicion on the slot and starts a liveness probe of the node; selection
  bypasses such a slot as long as the pool has a slot without suspicion. If the probe stayed silent,
  the group starts a pool check, and the node is struck off about 41 s after
  the start of the silence; a node that refuses connections — in under a second. Suspicion is not a conclusion: it does not touch history, shifts and counters
  and clears itself.
- **Soft signs prove nothing by themselves.** Silence, a break without a code,
  a node refusal and the client leaving give only the harmless: a retry through another slot,
  a probe and a count. A connection that did not open is retried once through another
  slot — the application does not lose the connection. The client leaving gives nothing. A
  SOCKS "general failure" is a node refusal, not a site refusal: it does not shift the site.
  In a chain of nested `balancer` groups only the outer group retries a connection.
- **A conclusion is made in three ways**: quarantine, striking off, a key shift.
  - *Quarantine* — by statistics against the pool median (the rule below).
  - *Striking off* — by the node's own probe against the control: the node was silent on the deciding
    probe, and the control node answered before and after. History is erased, the node's in-flight opens
    go to retry, connections without a first byte are closed, the slot gets a replacement. If nobody
    answered, there is no verdict and nothing is touched.
  - *A key shift* to the next slot — on a second failure of the same key on the same node, when the node
    answered others between the attempts; an answer that comes later returns the shift. An explicit
    refusal with a code (SOCKS, HTTP CONNECT; for `direct` and endpoints, `masque-client` included, — the site refusing the
    connection) shifts the key at once and retries the connection.
- **A key that no node answers returns to its own slot.** Shifted as many times as there are slots in the
  pool, without a single answer, it is marked "problem in the address".
- **"The network is down" is not concluded from probes.** A network break without a platform signal
  does not become a freeze: every connection is retried once and fails,
  the checks end without a verdict, and there are no strikes off, shifts or counts.
- **Replacement into a slot is only a candidate that answered its own probe** in this
  check: first candidates with live history by delay (among them the run's reserve
  nodes), then the rest from the cursor. Live pool nodes are not touched by a replacement.
  Nobody answered — the slot stays empty, selection skips it.
- **Checks are cheap.** One round (a pool check or a replacement search) per
  group, not earlier than the end of the pause after the previous one; a hundred simultaneous failures
  give one check. The pause is 15 s; if a round got no answer from anyone and all
  candidates have been polled since the last answer, it grows 15 → 30 → 60 → 120 s.
  An answer to any probe of the group or a platform signal returns it to 15 s;
  a connection opened during a long pause gives one extraordinary round.
  A liveness probe is no more often than once per 3 s per node and no more than 4 per 15 s per group,
  and there is none in a long pause. For the whole core no more than 16 self-recovery probes are in flight;
  a node with a single probe URL is probed with one probe for all
  groups.
- **Freeze only on a platform signal.** Wake-up, a network change or
  a clock divergence of more than 10 s freeze the group for 15 s: a connection that did not
  open through a node is still retried through another slot, while conclusions
  (striking off, shift, count, quarantine) and writing state are forbidden; a running
  check is aborted without a verdict.
- **Quarantine by comparison with neighbors.** A node that answers a probe but
  breaks verifiably more connections than twice the pool median (from 8
  connections, 3 counted failures and a share of 5 %) is taken out of rotation and
  replaced until the nearest scheduled or manual run or a network-change signal. Its history is not erased.
  A node struck off twice within a run interval (a "flapping" one) goes to the same
  quarantine. A run always probes quarantined nodes.
- **A connection test and a delay measurement do not change the state** of the group: the test
  does a retry, but does not probe nodes and records nothing; a measurement through
  the group bypasses self-recovery.
- **Node liveness is shared by all groups.** There is one delay record per node for the
  core: a failed check of a node in one group takes it out of rotation in the
  others too. A delay measurement from the app does not write to this record and does not change the node's
  liveness.
- **`balancer` outside `mode: balancer` is a config error.**
- **`pool_tolerance` above 15000 ms is a startup error.** Delays of live nodes
  hit the 15-second probe timeout anyway, so a larger threshold
  would never act.

### Checks (all modes)

- **A scheduled check** runs on the group's timer every `interval` and touches
  only the nodes due under the mode.
- **A forced check** is a recheck of the group from the app, a network
  change signal, an emergency penalty run. `fastest` and `balancer` check
  all members, `failover` goes from the top and stops at the first live one.
- **A group member is checked with one request through it.** The parent does not go inside a nested
  group: it checks its own members itself under its own mode.
  The exception is a forced check: a nested auto-group that it
  reached rechecks itself; one it did not reach is not touched.
- **A selector is never expanded**: one request through its active item,
  the unselected items are not checked.
- **Forced checks of one group converge into one.** A request that
  arrives during such a check joins it; one that arrives less
  than 5 seconds after its end takes the ready result. A recheck from the app
  obeys the same rule. A check cut short by its requester and a check started
  before a new network change signal are not handed out: one more check goes.
- **A tunnel node that was not ready is checked again 5, 15 and 30 seconds later** (line 1.15).
  A `masque-client`, `openvpn-client`, `openconnect`, `sstp-client`, `ikev2-client` or `netbird` node refuses a delay measurement at once while its tunnel comes up — after a start, a network change, a wake of the
  device — and while it sleeps by `on_demand`, Tailscale too. A check that falls into that window no longer leaves the node without a record until the
  next scheduled check: the node alone is checked again, the first answer ends the series, and the
  selection is revised by the rules of the mode. The check itself waits for nobody. Holding and the
  balancer do not return to such a node while its replacement is alive
  ([ALGORITHM §4.7](../../TASKS/019-URLTEST/ALGORITHM.md#47-a-member-that-is-not-ready)).
- **Liveness is determined only by a TCP check.** A UDP open error is a
  complaint: the node's record is not erased, the node is checked over TCP, and that
  check decides. A node that cannot do UDP by type is not counted as a complaint; on UDP
  complaints a node is checked no more than once a minute. In `fastest` a connection
  also gets a second attempt through another node with UDP, and the node gets a penalty if it
  succeeds (the section below). `balancer` reacts to UDP by its own rules
  (the "Boundaries" section).

### Holding: `fastest` with `tolerance: false`

- **The selection is the fastest good node** at the moment of selection, regardless of order
  in the list; before the first check result — the first node of the list. TCP and UDP
  are held separately.
- **While the node answers and stays good, the selection does not change**, even if
  another has become faster and even if the current one answers slowly; there is no return to
  the former best.
- **Every `interval` only the held node is checked.** If it did not answer —
  the same run checks the others; the selection leaves at once by an urgent
  switch, at the end of the run — to the fastest live good one.
- **If it became bad — the selection leaves at once** for the fastest good one by its
  record, without dropping connections, and the new held node is checked
  at once: the records of the others in holding may be older than `interval`.
- **Connection errors and penalties** — as in `fastest` (the section below).
- **A forced check measures everyone**, the held one first, with an urgent
  switch, and reselects the fastest — the only standard
  way to return to the best node while the current one is alive and good.

### `failover` mode

- **The first live member by list order works**, one for TCP and UDP.
  Before the first check — the first member of the list.
- **The current member and all above it are checked.** Members below are not checked
  while the current one answers; the exceptions are the ladder and the connection retry below.
- **The current member is awaited until its check ends.** If it answered, it stays, however
  long it took; if it refused or the 15-second check timeout expired, it is dead.
- **A replacement is sought by a ladder while the current one is silent.** After 5 seconds of silence
  the next one in the list is checked, then one more below it every second; a member
  that answered stops the descent. If the current one refused at once, the ladder
  starts at once. A group runs one ladder at a time.
- **The group moves to the topmost of those that answered** when the current one is recognized
  as dead. A silent member above one that answered keeps the lead for 5 seconds.
  Checks that have not finished by this moment are cancelled and record nothing.
  If nobody answered, the group returns to the first member of the list.
- **Return to the top — after two answers.** A member above answered, is checked once more
  after 2 seconds; if it answered both times, the group switches
  to it at once.
- **A forced check goes in the same order** and does not touch members below the first
  live one.
- **A live connection error does not change the selection.** It starts a check
  of the current member, no more often than once per 15 seconds; only a check changes the selection.
  A TCP connection that failed is retried once through another member:
  through the replacement found by the ladder, otherwise through the next one in the list.
- **A node without UDP.** While the current member cannot do UDP, UDP through the group does not
  work; the group does not switch because of that. Such a node in a group
  is reported by a warning at startup.
- **Whether to drop old connections on a switch** is decided by
  `interrupt_exist_connections`.
- **Speed does not take part in the selection**; penalties and the urgent switch
  (the section below) do not apply in this mode: the order was set by the user, and
  a replacement for a silent current member is sought by the ladder. UDP is not retried.

### Connection errors and penalties (`fastest`)

Applies in `fastest`, including with `tolerance: false`. The rules are
[ALGORITHM.md](../../TASKS/019-URLTEST/ALGORITHM.md#51-fastest),
§5.1–§5.2; the penalty mechanics are [SPEC 054](../../TASKS/019-URLTEST/HISTORY.md#task-054).

- **Death, penalty and complaint are kept apart.** Death — the node did not answer a
  check; only a check erases a node's record. A penalty — the node is alive, but a
  connection through it did not open, and through another it did. A complaint —
  an out-of-turn check of the node, no more often than once per 15 s (for a UDP error — per 60 s).
- **A connection open error does not erase the record and does not change the selection by itself.**
  TCP or UDP, any reason except the client leaving. The connection is opened once
  through the best of the other nodes with a record that can do this network.
  If it opened, the first node gets a penalty, and the selection does not move to the second. If it
  did not open, nobody gets a penalty, and the first error goes to the application. A complaint goes to the first
  node in any case; on a double failure — to both, so that
  a dead node with an old record loses it and stops being a candidate.
- **The second attempt names the culprit.** There is no splitting of errors by kind or by node type
  (proxy, `direct`, tunnel).
- **From three penalties a node is bad.** The selection is the fastest of the good ones; a bad one
  is chosen only when there are no good ones with a record: then the one with the fewest
  penalties, and on a tie the faster. If the selected node became bad, the selection
  of this network leaves it at once, without dropping connections: the node is alive.
- **Penalties melt over time.** The ceiling is 12; for every full `interval` after
  the node's last penalty the number is halved: 12 → 6 → 3 → 1 → 0. A node
  stays bad from one `interval` (3 penalties) to three (12). An answer to a
  check and connections that opened do not remove penalties: they speak of the node's
  life, not of quality.
- **All counters of the group are zeroed by**: a manual recheck of the group or its
  parent, a network change signal, a core restart and a config apply, the valve.
  A cascade from the parent's valve does not touch the penalties of a nested group.
- **The valve: all nodes with a record are bad** — the penalties are zeroed
  and a forced run goes, no more often than once per 2 minutes from the end of the previous such
  run.
- **Each group has its own counter**, kept against the member's leaf; one for TCP
  and UDP.
- **A delay measurement through the group** (a parent's check, an app measurement)
  gets no second attempt and gives no penalties. A connection test gets the second
  attempt, but causes no penalties, complaints or selection changes.

### Urgent switch (`fastest`)

- **Selected nodes are checked first** — for TCP and, if different, for
  UDP; the rest in list order.
- **While the selected one has a record and is good, the selection within a run does not
  change.** The final selection is at the end of the run: the fastest of the
  good ones taking `tolerance` into account.
- **A selected node without a record is an urgent switch.** There is no selection yet
  (cold start), its probe in this run did not answer, or the record was erased
  earlier — the selection leaves at once for the fastest of those that answered in this
  run, good ones before bad ones; until nobody has answered — for the first one that
  answers. A fresh record because of which the scheduled run did not probe the node
  counts as an answer. Connections are dropped per `interrupt_exist_connections`, on
  a cold start too.
- **From the first urgent switch the answers are written to the store at once**, not
  in a batch at the end of the run.
- **The time to leave a dead selected node does not depend on the group size**:
  from the start of the run — at once on a refusal, 15 s on silence, on a cold
  start — the time of the first answer.
- `balancer` and `failover` have no urgent switch: in a balancer
  a node that answered takes an empty slot during a run, in `failover` the ladder
  seeks the replacement. `balancer` does not use penalties — it has its own
  self-recovery (the section above).

## Boundaries

- **Balancing goes by slots, not by load.** The number of active
  connections and the occupied bandwidth are not taken into account in the selection, so that the state
  stays minimal: the group remembers only
  key shifts, slot failure counters and quarantine.
- **Self-recovery sees only connections through the group.** Flows
  that the router sends past the group's selection do not take part in it; a close without a
  byte is not retried — the application retries the request. UDP gets a retry and
  a liveness probe, but does not shift keys and does not enter the count.
- **A network change without a platform signal** (including Modern Standby on
  Windows) that fit between the control before and after may once
  strike off a live node for all groups through the shared history. The node returns
  by itself on the nearest replacement or run. On nodes
  that mass-break connections without an answer, rare extra key shifts are possible;
  a node that answers half of the probes after more than 15 s is struck off. The full list of
  limitations is in [SPEC 138](../../TASKS/019-URLTEST/HISTORY.md#ограничения).
- **There is no guarantee of evenness on short intervals**: the distribution is
  even statistically, with a small number of flows a skew is normal.
- **Holding and `failover` make checks cheaper at the cost of the accuracy**
  of displayed delays: for nodes that the group does not check, the numbers in the UI are
  as of their last check. A forced `failover` check
  does not update the delays of members below the first live one.
- **UDP is not checked.** A node whose TCP works and UDP does not is
  not detected in any mode. In `fastest` the node for UDP is selected
  separately among nodes that can do UDP and may differ from the node for TCP; in
  `balancer` a UDP connection that drew a slot with a node without UDP goes
  through the best-by-delay node of the group, past the pool and sticky, and one that did not open
  is retried once through another slot without a key shift.
- **The cost of the penalty model in `fastest`.** A dead silent node with one or two
  connections is left by a probe on a complaint, up to 30 s; with three or more — by penalties,
  in 15 s. A site unreachable only through the selected node delays two
  connections per `interval`: a node with one remaining penalty comes back, and
  two errors are enough for it to become bad again. A batch of connections to one
  site gives as many penalties as there are connections in it: there is no counting
  by destination. Per run — up to two connection drops per network: on an urgent
  switch and on the final selection. If your own network went down — there are no penalties,
  complaints take the selected nodes off one by one. Nested groups multiply the second
  attempts: each group has its own. The full list —
  [ALGORITHM.md](../../TASKS/019-URLTEST/ALGORITHM.md#7-limits), §7, L9–L15.
- **`failover` does not tell a dead node from an unreachable site.** A node
  that answers a check but breaks live connections stays
  current.
- **Members below the current one in `failover` may receive probes not from the group**:
  from another group where they are also members, from the own timer of a nested
  group and from app measurements. The full list of limitations is in
  [ALGORITHM.md](../../TASKS/019-URLTEST/ALGORITHM.md#7-limits), §7.

## Tasks of the feature

| Task | Role | Status |
|------|------|--------|
| [019 — URLTEST](../../TASKS/019-URLTEST/SPEC.md) | Consolidated task (2026-12-08): the `urltest` modes, the shared check layer, [ALGORITHM.md](../../TASKS/019-URLTEST/ALGORITHM.md) and [ALGORITHM_BALANCER.md](../../TASKS/019-URLTEST/ALGORITHM_BALANCER.md); the rows below are its records in HISTORY.md | I |
| [019 — URLTEST_MODE_STICKY](../../TASKS/019-URLTEST/HISTORY.md#task-019) | The whole feature: modes, pool, sticky, state exposure | C |
| [054 — URLTEST_PENALTY_FAILOVER](../../TASKS/019-URLTEST/HISTORY.md#task-054) | Connection errors in `fastest` and in holding: one second attempt through another node, a complaint, penalties; from 3 penalties a node is bad and the selection leaves it without dropping connections | I |
| [116 — URLTEST_FAILOVER_MODE](../../TASKS/019-URLTEST/HISTORY.md#task-116) | Holding a node until it fails (probe of the current node only, moving to the fastest), `fastest` with `tolerance: false` (before [SPEC 168](../../TASKS/019-URLTEST/HISTORY.md#task-168) — `mode: failover`); removal of `passive_check` | D (under `fastest` — I) |
| [125 — URLTEST_TICK_SKIP](../../TASKS/019-URLTEST/HISTORY.md#task-125) | A tick run probes nodes every `interval`, not once per 2×`interval` (`fastest`, holding): the freshness threshold is counted from the end of the previous tick run | D |
| [126 — URLTEST_FAILOVER_DEGRADATION](../../TASKS/019-URLTEST/HISTORY.md#task-126) | Leaving a node that answers twice as slowly as its neighbors; removed by [SPEC 168](../../TASKS/019-URLTEST/HISTORY.md#task-168) | D (removal — I) |
| [138 — URLTEST_RR_SKIP_DEAD_SLOT](../../TASKS/019-URLTEST/HISTORY.md#task-138) | `balancer`: selection bypasses dead and quarantined slots while the pool has live ones; self-recovery — a retry through another slot, liveness probes, striking off against a control, key shift, quarantine, freeze on a platform signal; the fields of `GetPool` and `sing-box api group pool` | I |
| [168 — URLTEST_MODE_POLICIES](../../TASKS/019-URLTEST/HISTORY.md#task-168) | The `failover` mode by list order; the names `fastest` and `balancer`; the shared check layer and a policy for each mode; the urgent switch; a measurement from the app does not write to the records; the full group status | I |

Cancellation of a running check by the group's `Close()` comes from [SPEC 050](../../TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md), tracked in
[HOTFIXES](../004-HOTFIXES/FEATURE.md).

The analysis of rejected distribution schemes is in the
[record of SPEC 019](../../TASKS/019-URLTEST/HISTORY.md#task-019).

## Documentation

A user guide to the modes with examples — [docs-lx/lx-urltest.md](../../../docs-lx/lx-urltest.md); the
key reference — [docs/configuration/outbound/urltest.md](../../../docs/configuration/outbound/urltest.md).

## Maintenance notes

- **Evenness is measured on a device.** On a stand the distribution looks even and hides defects of
  domain attribution: they show up only on real traffic.
- **Check the semantics of list keys with a live run.** Config parsing
  collapses an empty list into "key not set" — a unit test on direct parsing
  does not show this.
- **A profiler does not show what the code saw at the moment of selection.** Look at the values where
  the decision is made.
