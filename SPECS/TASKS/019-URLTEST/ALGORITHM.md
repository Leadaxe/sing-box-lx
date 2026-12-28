# ALGORITHM: 019 — `urltest` modes: the shared check layer and the mode policies

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

**Feature:** [007-URLTEST_BALANCE](../../FEATURES/007-URLTEST_BALANCE/FEATURE.md) · contract — [SPEC.md](SPEC.md) · written in task [168](HISTORY.md#task-168); "ALGORITHM 138" in the text means [ALGORITHM_BALANCER.md](ALGORITHM_BALANCER.md)

A formal description: what the group observes, what it may conclude from that, and what it does. The
implementation is not part of it. The document is the basis for checking the code: every action of
the code must be an application of one rule from §4–§5.

**Status: implemented, accepted by the owner as a whole on 2026-11-30.** The owner's decisions of
2026-11-29 and 2026-11-30 are collected in §9 and put into the rules. What was added during writing
is collected in §10: the owner read the section and accepted it as a whole; he reconsidered item П1,
and the result is rules F6 and F8. Any further finding from a stand or a review edits this document
first, then the code.

**Revision of 2026-12-07: accepted by the owner on 2026-12-07, implemented, released in `v1.14.7-lx.49`.** What was added during
writing is at the end of §10 (П7–П14), and the owner accepted it. The revision changes `fastest` and
hold: a connection error no longer erases the record, every open error has a second attempt,
penalties build up and melt with time, and the selection urgently leaves a member with no record
without waiting for the end of the run (§5.1, §5.2; decisions — §9; the former state —
[HISTORY.md](HISTORY.md#task-168-history)). In the shared layer C4, G1, U1 are changed and А6, N3, W4
are added. The rules of `failover` and the balancer are not changed: §5.3 and §5.4 only add why the
urgent switch and penalties are not needed there.

**Revision of 2026-12-22 (line 1.15; line 1.14 since 2026-12-24): a member that is not ready.** The owner's decision of
2026-12-22, the text accepted by the AI PM the same day; decisions — §9, what was added during
writing — §10 (П17–П22). The shared layer gets §4.7 (K1–K6): a member whose tunnel was not up
at the moment of a probe is probed again 5, 15 and 30 s later instead of waiting for the next
scheduled run. C1, R4, I11 are changed, I14–I16, L16–L21 and scenarios 39–48 are added.

The balancer (`mode: balancer`) is described in the [ALGORITHM of task 138](ALGORITHM_BALANCER.md)
and is not changed by this document. Only the shared-layer rules §4.2–§4.4, §4.6 and §4.7 apply to it.

## Contents

- [1. Model](#1-model)
- [2. Observations](#2-observations)
- [3. Axioms](#3-axioms)
- [4. Shared layer](#4-shared-layer)
- [5. Mode policies](#5-mode-policies)
- [6. What must hold](#6-what-must-hold)
- [7. Limits](#7-limits)
- [8. Check by scenarios](#8-check-by-scenarios)
- [9. Owner's decisions](#9-owners-decisions)
- [10. Proposed during writing](#10-proposed-during-writing)
- [11. What to check in the code](#11-what-to-check-in-the-code)
- [12. Constants](#12-constants)

## 1. Model

A `urltest` group is an ordered list of members `M = [m1 … mk]` in the order of the `outbounds` key.
A member is a node (outbound, endpoint) or a group (`urltest`, `selector`).

What the group has:

- **A delay record** `rec(m)`. There is one record store per core. The record key is the leaf of the
  member: the node itself, and for a member-group the node it expands to by its current selection.
  All groups of the core and the manual clash-API test write records.
- **Liveness**: `alive(m) ⇔ rec(m)` exists. The group has no other sign of liveness.
- **A probe** `P(m)`: an HTTP request over TCP to the group's `url` through `m`, timeout `T` = 15 s.
  An answer writes `rec(m)`, a refusal or silence erases it. A run erases at its end, and by then
  another group may have measured the member: a record made after the probe failed is not erased
  (А4).
- **Declared networks** `net(m) ⊆ {tcp, udp}` — by node type. A group declares both.
- **The outcome of a live connection** through the selected member: it opened or an open error.
- **A penalty** `p(m)` — an integer from 0 to `P_max` = 12, only in `fastest` and hold. Each group
  has its own counter, kept against the member's leaf. A member with `p(m) ≥ P_bad` = 3 is *bad*, the
  rest are *good*. A penalty speaks of the quality of a member, not of its liveness (S7).

What the group does not see:

- whether UDP passes through a node: there is one probe, and it is over TCP;
- the cause of a live connection error: the node, the destination or its own network;
- the state of a member it did not probe: "unknown" and "dead" are not told apart by the record.

Notation: `T` = 15 s — the probe timeout; `δ` = 2 s — the pause before a confirming probe;
`ω` = 5 s — how long the current member may stay silent before the ladder starts, and how long a
silent ladder member holds the lead; `σ` = 1 s — the ladder step;
`R` = 5 s — the validity period of a forced run's result; `G_udp` = 60 s and `G_tcp` = 15 s — the
least interval between probes of one node on complaints; `P_bad` = 3 — the number of penalties from
which a member is bad; `P_max` = 12 — the penalty ceiling; `G_valve` = 2 min — the least interval
between runs of the S11 valve; `κ1` = 5 s, `κ2` = 15 s, `κ3` = 30 s — the moments of the
re-probes of a member that was not ready, counted from the probe that found it not ready; `cur` — the selected member; `pos(m)` — the member's place in the
list, "above" means a smaller number.

## 2. Observations

| Observation | Source | What it gives |
|------------|--------|----------|
| a probe answer | group run, complaint | `rec(m)` is written: the member is alive at the moment of the answer |
| a probe refusal or silence | same | `rec(m)` is erased: the member is dead for the group |
| someone else's record | another group, clash-API | the same knowledge as the group's own probe (А4) |
| a TCP open error | live connection | a second attempt and a complaint; in `fastest` also a penalty if the second attempt succeeded (S5, F8) |
| a UDP open error | live connection | a complaint (U1) or nothing (U2); in `fastest` also a second attempt and a penalty (S6) |
| the outcome of the second attempt | live connection | it opened through another member — the first one works badly; it did not open — nothing is known about the members (А6) |
| a network change signal | platform | a forced run (N1) |
| a probe refused at once while the tunnel of the node is not up | group run | `rec(m)` is erased as on any refusal; the member gets re-probes (K1, K2) |

## 3. Axioms

- **А1. Node liveness is an answer to a TCP probe to the group's address.** As in upstream. A node
  that does not pass the probe address is dead for the group, even if other traffic goes through it.
- **А2. A UDP error proves nothing about node liveness.** There is no UDP check, so for UDP the group
  can only ask for a TCP check.
- **А3. A live TCP connection open error is ambiguous**: the node is dead, the destination is
  unreachable, or its own network went down. One error is a sign, not a conclusion
  ([SPEC 054](HISTORY.md#task-054)).
- **А4. The record is shared.** A record made by another group is acceptable knowledge about the
  member's liveness. A record made by an app measurement against its own target is not such knowledge
  (W1).
- **А5. In `failover` the list order is the user's will.** A member lower in the list must get
  neither traffic nor probes while a member above it is alive, except the cases listed in §7.
- **А6. The second attempt tells the guilty one.** A connection did not open through one member and
  opened through another — a sign that the first one works badly: that is a penalty. It did not open
  through either — the destination or its own network is at fault, which says nothing about the
  members. Neither outcome makes a member dead: only a probe declares it dead (А1).

## 4. Shared layer

The rules of this section are the same for all modes. The mode policy (§5) answers only three
questions: whom to probe in a run, whom to select, what to do with a live connection error.

### 4.1 Runs

- **C1. Two kinds of run.** A *scheduled* run is started by the group timer every `interval`.
  A *forced* run is started by: a recheck of the group from the daemon API or the clash API, a
  network change signal (N1), the penalty emergency valve ([SPEC 054](HISTORY.md#task-054)), a
  cascade from a parent group (G2). A re-probe of a member that was not ready (K3) is an
  unscheduled run, as the run on a complaint (C4).
- **C2. A scheduled run** probes the members the policy named. A member with a fresh record is not
  probed and counts as answered; freshness and the pause between runs are per
  [SPEC 125](HISTORY.md#task-125): a record is fresh if it was made after the end of the previous
  scheduled run, and a run that comes sooner than `interval/2` after the end of the previous one is
  skipped. The balancer has neither the freshness nor the pause: its scheduled run probes the pool
  nodes every time ([ALGORITHM 138](ALGORITHM_BALANCER.md), §5).
- **C3. A forced run** probes the members the policy named, in the order it set. The freshness of
  records and the pause of C2 do not apply to it.
- **C4. An unscheduled run on a complaint** (U1, S5, F9) goes without the pause of C2 and without
  regard to record freshness. In `failover` and hold it probes the same members as the mode's
  scheduled run; in `fastest` — only the members the complaint came against. A complaint against the
  second-attempt member (S5) adds it to the probed ones in hold too. A complaint that comes during
  any run of the group starts nothing and spends nothing: the limits F9 and U3 count from a probe
  that started.

### 4.2 Member group

- **G1. A scheduled run and a complaint run: one request through the group.** A member-group is
  probed like a node: `P(m)` is one connection through it. The parent does not go inside the group and
  does not start its run. For the nested group itself this request is an ordinary connection:
  - it marks activity, that is, its timer is started if it was stopped, and extended;
  - the node is chosen by its policy;
  - its reaction to a connection error is per its mode. In `fastest` and hold it is a complaint;
    the request gets no second attempt and no penalty (W4): it measures the node the group selected,
    not the group with a safety net. In `failover` — a complaint and the retry F8, as for any
    traffic;
  - the answer is written to the record of the leaf the group expands to after the request: in that
    time it could have changed the selection, and `failover` could have answered through another
    member with its own retry;
  - a refusal erases the record of the leaf the group expanded to before the request: a group that
    erased the record itself on the error and reselected the node points after the request to a node
    the request did not go through.

  A member-group is probed the same way, by one request, in the confirming probe F4 of any run — its
  own forced run would hand back the result of the first answer (R3) — and on the ladder F6 if the
  run is not forced. The balancer's scheduled run ignores the age of the records but is not a forced
  one: a member-group gets one request in it too.
- **G2. A forced run: a cascade only into the auto group the policy reached.** If the parent's policy
  named a member that is an auto group, it performs its own forced run by its own policy (subject to
  R1–R3), after which the parent reads the record of its current leaf. A member the parent's policy
  did not name is not touched.
- **G3. A selector is never expanded.** A member-selector is probed in any run by one request through
  its active item. Unselected items are not probed.
- **G4. A recheck of the selector itself from the API** (a "check the group" call for a selector,
  the daemon and the clash API) probes all its items, as now. An item that is itself a group is probed
  per G2 or G3.

### 4.3 Storm protection

No more than one run in flight per group.

- **R1. Joining.** A forced run request that comes while a forced run of this group is in progress
  does not start a new one: it waits for the end of the running one and takes its result. The result
  answers the request only if the run is *whole* — it was not cut short by the term or the
  cancellation of the request that started it — and *current*: it started after the last network
  change signal known to the request (N1). Otherwise the waiting ones start one new forced run, common
  for all of them.
- **R2. A queue behind a scheduled one.** A forced run request that comes while a scheduled or an
  unscheduled one is in progress waits for its end and then starts a forced run.
- **R3. A ready result.** A forced run request that comes less than `R` = 5 s after the end of the
  previous forced run of this group makes no probes and takes its result, if that run is whole and
  current (R1). There is no exception by source: a recheck from the app obeys the same rule.
- **R4. A scheduled tick** that comes during any run is skipped; a tick that comes during a
  re-probe (K3) waits for its end.
- **R5. The wait and the run are bounded** by the request context and the closing of the group: closing
  the core releases the waiting ones, who start nothing, and ends a run in progress, whoever asked for
  it.

### 4.4 Network change

- **N1.** On a network change signal every auto group performs a forced run by its own policy.
  Requests from several parents and the direct signal converge into one run per R1–R3. A run started
  before the signal probed members in the previous network and does not answer it: after such a run
  one more goes, one for all the signals that came during it. The cascade G2 carries into the nested
  group the number of the signal the parent's run answers, so one signal does not give the nested
  group two runs, whichever comes first — the cascade or the signal itself.
- **N2 (proposal П2, §10).** An auto group unreachable from the active routing tree skips the run on
  a network change signal — by the same condition by which it skips scheduled runs
  ([FEATURE 008](../../FEATURES/008-ENERGY/FEATURE.md)). The condition applies only when node idle
  suspend is on.
- **N3.** A network change signal zeroes the group's penalties (S7) — also when the run is skipped
  per N2: the penalties were collected in the previous network.

### 4.5 UDP error

Applies in `fastest` and `failover`. The balancer keeps its behaviour
([ALGORITHM 138](ALGORITHM_BALANCER.md), UDP).

- **U1. A complaint.** A UDP open error (packet or connected) through a member that declared `udp`
  does not erase the record and does not change the selection by itself. It starts an unscheduled run
  (C4) in which this member is probed over TCP. Did not answer — the member is dead, the policy
  decides further. Answered — the member is alive. In `failover` the application gets its own error;
  in `fastest` the connection gets a second attempt (S6).
- **U2. A node without UDP is not counted as a complaint.** UDP through a member that did not declare
  `udp` does not open and starts nothing. A flow that came through the router is rejected by the
  router itself, as in upstream, with an `ERROR` line "UDP is not supported by outbound"; a call
  bypassing the router is rejected by the group without addressing the node, with an `INFO` line.
- **U3. Limiters.** On UDP complaints one member is probed no more than once per `G_udp` = 60 s, and
  while its probe is in flight a new one does not start.

### 4.6 Measurement from the app

- **W1.** A measurement of one item from the daemon API (`URLTestOutbound`) does not write to the
  record store and does not erase records. The result goes only into the reply to the call.
- **W2.** A measurement through a group stays an ordinary connection through it (G1, except the
  record): the group marks activity and selects a node. The balancer excludes such a measurement from
  self-healing, as now.
- **W3.** A measurement of one item in the clash API is upstream code, it still writes to the store.
- **W4.** A delay measurement through a group in `fastest` or hold — the parent's probe (G1), an app
  measurement (W2) — gets no second attempt and gives no penalties; it gives a complaint. A measurement
  whose term ran out before the member answered is a client leaving (S5): it gives no complaint. The balancer
  excludes such a measurement from self-healing; `failover` retries it per F8 (П7, §10). The
  connection test ([SPEC 139](../139-CONNECTION_TEST/SPEC.md)) gets a second attempt but causes no
  penalties, complaints or selection changes, as before.

### 4.7 A member that is not ready

A tunnel node brings its tunnel up in the background after the start, after a network change and
after the device wakes up. Until the tunnel is up the node refuses a connection at once, without
sending anything to the network (the measurement; a user connection is held by such a node
until the tunnel is ready, [SPEC 110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md), §15). A run that fell into this window (0.3–0.8 s for `masque-client`
on a start) left the member without a record until the next scheduled run, `interval` later.

- **K1. Not ready.** A probe of member `m` ended with a refusal — not with silence for `T` — and
  right after the refusal a tunnel node on the path of the probe reports that it refuses
  connections because its tunnel is not up: the leaf of `m`, or a node the leaf dials through
  (`detour`). The sign is the state the node reports; the text of the error is not looked at. The
  nodes that report it are the client endpoints `masque-client`, `openvpn`, `openconnect`, `sstp`,
  `ikev2` and `netbird`; on line 1.14, which does not have the other ones, `openvpn` and `openconnect`.
  With `on_demand` they and Tailscale report it for a node that sleeps by the order of the reference
  manager too: the first run of a group is earlier than the manager's first pass, which wakes the
  members. The `masque` outbound of line 1.14 opens its tunnel
  inside the connection itself and is never "not ready". After the node's own idle sleep a
  connection wakes the tunnel and waits for it instead of being refused: such a node is never "not
  ready". Neither is a node whose client stopped with a terminal error, such as rejected
  credentials. WireGuard, AWG and Tailscale without `on_demand` do not have this window: they are started before the
  first run, and a probe through them waits for the handshake; a sleeping WireGuard node wakes for the probe; their refusals (switched off by
  hand, a failed start, the build budget) are not "not ready". The probe result itself is
  ordinary: the record is erased and the policy reacts as to any probe that did not answer.
- **K2. A series of re-probes.** A not-ready outcome of a probe of the group — in a scheduled,
  forced or unscheduled run, on the ladder F6, in the confirming probe F4 — starts a series for `m`:
  re-probes `κ1` = 5 s, `κ2` = 15 s and `κ3` = 30 s after that probe. A member has at most one
  series; a not-ready outcome that comes while the series goes neither starts another one nor moves
  it. A re-probe never starts a series. No run waits for a member that is not ready: the run ends
  as before.
- **K3. A re-probe** is an unscheduled run of the group, without the pause of C2 and without regard
  to record freshness. It probes the members whose re-probe is due at that moment, and nobody else;
  a member-group gets one request through it (G1). In `failover` it is the run of K5.
  - It obeys §4.3: a group has one run in flight. A re-probe that falls due during a run waits for
    its end; re-probes that became overdue meanwhile merge into one, and the next re-probe of the
    series is the first of `κ1…κ3` still ahead.
  - A scheduled tick that comes during a re-probe waits for its end instead of being skipped (R4);
    a forced request waits per R2; a complaint — per C4.
  - A re-probe is not a forced run: R1–R3 do not see it, penalties are not zeroed, the limits
    `G_tcp` and `G_udp` are not spent, the group's activity is not marked.
  - When a re-probe falls due, the series of `m` ends without a probe if `rec(m)` already exists,
    if the device is paused, or if the group skips its runs as unreachable from the active routing
    tree (the condition of N2).
- **K4. The outcome.**
  - `m` answered → `rec(m)` is written, the series ends, the selection is revised per K5.
  - `m` is not ready again (K1) → the series goes on; after the third re-probe it ends and `m` waits
    for the next run of the group.
  - `m` did not answer for another reason — in a re-probe or in any other run of the group that
    probes it meanwhile — → the series ends: this is an ordinary death.
  - A re-probe cut short by the closing of the group says nothing.
- **K5. The selection after a re-probe that answered** follows the rules of the mode; there is no
  rule of its own. A change is an ordinary selection change: connections are broken or kept per
  `interrupt_exist_connections`.
  - `fastest`: if the selection of a network has no record or is bad — S2 over the records.
    Otherwise only `m` is compared with it: the selection moves to `m` if `m` is good, declared the
    network and is faster than the selection by more than `tolerance`. No third member is selected
    by a re-probe.
  - Hold: per H1 and H4: a held member that is alive and good stays, however much faster `m` is; a
    network whose held member has no record or is bad moves to the fastest of the live good ones.
  - `failover`: the re-probe of `m` is an ordinary unscheduled run F2–F7: `cur` and all above it are
    probed, a return upwards needs the second answer after `δ` (F4, I3), a silent `cur` is left by
    the ladder (F6). It is not made, and the series ends, if `m` stands below `cur` and `cur` has a
    record (А5).
  - `balancer`: `rec(m)` is written, and `m` takes an empty slot or the slot of a dead node by the
    fill rule of the balancer, as a node that answers a probe; live slots stay as they are. A
    re-probe that did not answer erases nothing and changes no mark of the balancer.
- **K6. A network change signal** ends every series of the group started before it: the forced run
  of N1 starts new ones for the members it finds not ready. A series started by the run that
  answers the signal — the cascade of a parent may reach the group before the signal does (N1) —
  stays. Closing the group ends them all.

## 5. Mode policies

### 5.1 `fastest`

The upstream selection — the fastest of the live ones — plus its own reaction to live connection
errors ([SPEC 054](HISTORY.md#task-054)). Three notions are kept apart: *death* — the member did not
answer a probe; *penalty* — the member is alive but connections through it do not open; *complaint* —
a request to check the member out of turn.

- **S1. A scheduled run** — all members. The selected members are probed first (the TCP selection,
  then the UDP selection if it is different), the rest go in list order.
- **S2. Selection.** Members with a record are divided into good and bad (`p(m) ≥ P_bad`). The
  selection is the fastest of the good ones. The current selection, if it is alive and good, is
  replaced only when the new one is faster than it by more than `tolerance`. No good ones — the bad
  one with the fewest penalties is selected, at a tie the faster one. Before the first record — the
  first member of the list that declared the network. This selection is made at the end of every run
  over all members: it is final for the run.
- **S3. A forced run** — all members in the order of S1, then the selection per S2.
- **S4. Two selections.** For TCP and for UDP the selection is kept separately; only members that
  declared `udp` take part for UDP. Usually it is one member. The penalty counter is one per member for
  both networks.
- **S5. A connection open error.** A connection that did not open through member `m` for any reason
  except the client leaving:
  - does not erase the record of `m` and does not change the selection by itself;
  - is opened once through another member `m′` — the first in the order of S2 among the other members
    with a record that declared the network (without `tolerance`). If there is none — there is no
    second attempt;
  - opened through `m′` → the application works through `m′`, `m` gets a penalty (S7). The selection
    does not move to `m′`;
  - did not open through `m′` or there was no second attempt → no penalty to anyone, the application
    gets the first error;
  - in all cases a complaint goes against `m`: `m` is probed out of turn (C4), no more than once per
    `G_tcp` = 15 s. Did not answer — the record is erased, selection per S2. Answered — `m` is alive,
    the penalty stays;
  - did not open through `m′` either → the complaint goes against both, and they are probed by one
    unscheduled run, each with its own `G_tcp` term. This way the second-attempt member that died
    with an old record loses it and stops being a candidate: otherwise second attempts would go
    through it again and again, and `m` would get no penalties.

  There is no division of errors into "the path is dead" and "the site's answer": the second attempt
  names the guilty one (А6). A client leaving — no attempt, no penalty, no complaint. A client
  leaving is the client cancelling the connection, or the term the client itself gave the open
  running out before the member answered: the client no longer waits for the result. A term the
  member itself puts on the open is not a client leaving.
- **S6. UDP.** A UDP open error through a member that declared `udp` goes per S5: a second attempt
  through a member that declared `udp`, a penalty if it succeeds, a complaint. The complaint probe is
  over TCP, no more than once per `G_udp` = 60 s (U1, U3). A member that did not declare `udp` — per
  U2.
- **S7. Penalties.**
  - `p(m)` grows by 1 per S5 and does not grow above `P_max` = 12.
  - For every full `interval` that has passed since the member's last penalty, the counter is halved,
    rounded down: 12 → 6 → 3 → 1 → 0. A new penalty starts the count again. A member stays bad for no
    less than one `interval` after the last penalty, with the penalty ceiling — three.
  - A probe answer and opened connections do not change the counter: they speak of liveness.
  - All counters of the group are zeroed by: the start of a manual recheck of this group or its parent
    (from the daemon API or the clash API), a network change signal (N3), the group's own valve (S11),
    a core restart and a config apply. A forced run that came by a cascade from the parent's valve
    (G2) does not touch penalties.
  - Time is counted by a monotonic clock, without a timer: the halving is done on access.
- **S8. Leaving by penalties.** The selected member became bad → the selection of this network
  immediately moves per S2. Connections are not broken: the member is alive. It returns by the
  ordinary selection S2 at the end of a run, when the penalties have melted.
- **S9. The urgent switch.** Works in a run over all members (S1, S3). A network is in the urgent
  state while its selected member has no record: there is no selection yet (cold start), its probe in
  this run did not answer, or the record was erased earlier. In the urgent state the selection of the
  network moves to the fastest of the members that answered in this run and declared the network, good
  ones before bad ones; until anyone has answered — to the first one that answers. A member with a
  fresh record that the scheduled run did not probe (C2) counts as answered. The move is an ordinary
  selection change: connections are broken or kept per `interrupt_exist_connections`, on a cold start
  too (the traffic before that went through the first member of the list). While the selected member
  has a record, the selection does not change by speed until the end of the run; at the end — S2.
- **S10. Early records.** The record of a selected member that did not answer a probe is erased
  immediately, not at the end of the run. At the first urgent state in a run, the answers collected
  by that moment are written to the store at once, and after that each answer is written as it
  arrives. In a run without the urgent state the records are written in one batch at the end, as in upstream.
- **S11. The valve.** All members with a record are bad → the group's penalties are zeroed and a
  forced run (S3) goes, no more than once per `G_valve` = 2 min from the end of the previous such run.

### 5.2 Hold: `fastest` with `tolerance: false`

- **H1. Selection** — the fastest of the live good ones at the moment of selection, without
  `tolerance`; no good ones — as in S2. Before the first record — the first member of the list that
  declared the network. Two selections, as in S4.
- **H2. A scheduled run** — only the held members (the TCP selection and, if different, the UDP
  selection).
- **H3. A held member did not answer.** In the same run the other members are probed; the network
  whose member did not answer moves urgently per S9 and S10, and at the end of the run — to the
  fastest of the live good ones. A network whose member answered keeps it.
- **H4. The group does not leave by speed.** A member that answers and has not become bad is held,
  however slowly it answers. There is no return to the former best.
- **H5. A forced run** — all members in the order of S1, with the urgent switch S9–S10, then the
  selection of the fastest one.
- **H6. Connection errors and penalties** — as S5–S7 and S11.
- **H7. Leaving by penalties.** The held member became bad → the selection of this network
  immediately moves to the fastest of the live good ones, without breaking connections (S8). The
  records of the other members in hold may be older than `interval` (H2), so the new held member is
  probed at once if no group run is in progress; did not answer — H3.

### 5.3 `failover`

One selected member `cur` for both networks. Penalties and the valve (S7, S8, S11) do not apply in
this mode: the list order was set by the user (А5), and a member is not demoted for errors. The second
attempt and the complaint are F8 and F9. The urgent switch S9 is not needed by this mode: a run
probes only `cur` and the members above it, and the replacement for a silent `cur` is looked for by
the ladder F6, however many members the group has.

- **F1. Start.** Until the end of the first run `cur = m1`.
- **F2. Whom to probe.** In a scheduled, unscheduled and forced run `cur` and all members above it
  are probed, simultaneously. Members below `cur` get probes only on the ladder F6.
- **F3. The calm state.** `cur` answered, nobody above answered → nothing changes.
- **F4. Return upwards.** `cur` answered, and some above it answered. After `δ` = 2 s all answered
  upper members are probed once more, record freshness not taken into account. `cur` becomes the
  topmost of those that answered both times. Nobody answered twice → nothing changes.
- **F5. The probe of `cur` is waited out to its end.** `cur` is declared dead only when its probe
  ended in a refusal or its timeout `T` ran out. An answer of `cur` that comes at any moment before
  that leaves it selected (F3, F4), whatever the ladder has found by then; its probes are then
  cancelled.
- **F6. The ladder: a search for a replacement while `cur` is silent.**
  - Start. After `ω` = 5 s of silence of `cur`, the next member of the list below it is probed. If
    `cur` refused earlier, the ladder starts at once.
  - Step. Every `σ` = 1 s without an answer, or at once when the lowest of the probed ones refused,
    one more member below is probed; the probes already started continue.
  - Stop. A member that answered (on the ladder or above `cur`) stops the descent: nobody below it is
    probed.
  - Selection. When `cur` is declared dead, `cur` becomes the topmost of those that answered — above
    the former `cur` or below. A silent member above an answered one holds the lead for `ω` = 5 s
    from the start of its probe: until that time is out, the group waits for its answer.
  - End. After the selection the remaining probes are cancelled. A cancelled probe writes nothing:
    the member becomes neither live nor dead.
  - A group has no more than one ladder going: the ladder is part of a run, and a group has one run
    (R1–R4).
- **F7. Nobody answered.** All members were asked, all probes ended without an answer → `cur = m1`.
  The next run will again go through F2 and F6 over the whole list.
- **F8. A connection open error through `cur`** — a complaint (F9). The record of `cur` is not
  erased, the selection does not change. A TCP connection that did not open for any reason except the
  client leaving is opened once through another member: through the replacement the running ladder
  has already found, and if there is none — through the next one in the list. It did not open there
  either — the application gets the first error. UDP is not retried. A cancellation by the client is
  not counted as a complaint and gives no retry. A connection selected before `cur` changed and
  refused after it is not counted as a complaint against the new `cur` and is retried through the new
  `cur`.
- **F9. A complaint.** A complaint against `cur` starts an unscheduled run (C4, steps F2–F7). On TCP
  complaints one member is probed no more than once per `G_tcp` = 15 s, and while its probe is in
  flight a new one does not start. UDP complaints — per U1–U3.
- **F10. A selection change** in F4–F7 is made at once; old connections are broken or kept per
  `interrupt_exist_connections`, as with a selection change in upstream.
- **F11. UDP.** UDP goes through `cur`. If `cur` did not declare `udp`, opening UDP returns an error
  (U2), the group does not switch.

### 5.4 `balancer`

The policy is [ALGORITHM 138](ALGORITHM_BALANCER.md) and [SPEC 019](HISTORY.md#task-019), unchanged.
Of the shared layer, G1–G4, R1–R5, N1–N2, W1–W3, K1–K6 apply to the balancer. The balancer has no penalties
S7. The urgent switch S9 is not needed by it: a node that answered takes an empty pool slot right
during the run ([SPEC 019](HISTORY.md#task-019)), and a connection that did not open is retried
through the next live slot.

## 6. What must hold

- **I1.** In `failover` at any moment one member is selected, and it is one for TCP and UDP.
- **I2.** In `failover` a member below `cur` gets a probe from the group only on the ladder F6 and
  traffic only in the retry F8. The group's selection moves to it only per F6. Exceptions that the
  group does not control are in §7.
- **I3.** In `failover` a move to a member above while `cur` is alive requires two answers with a gap
  of no less than `δ`.
- **I3а.** In `failover` the selection leaves `cur` only when its own probe ended without an answer.
- **I4.** No more than one run in flight per group; no more than one whole forced run per `R`, except
  one more after a network change signal (N1).
- **I5.** A UDP error changes neither the record nor, by itself, the selection — in any mode except
  the balancer, where [ALGORITHM 138](ALGORITHM_BALANCER.md) applies. In `fastest` it may give a
  penalty (S6), and the selection is then changed by the penalties (S8).
- **I6.** A parent does not start the run of a nested group, except the cascade G2.
- **I7.** An app measurement (W1) does not change the liveness of any member.
- **I8.** In `fastest` and hold a member's record is erased only by a probe: its own, a probe of
  another group or of the clash API (А4). A live connection error does not erase the record.
- **I9.** In `fastest` and hold one connection gets no more than one second attempt from one group,
  and a successful second attempt does not move the selection.
- **I10.** A penalty is given only to the member through which the connection did not open, and only
  when it opened through another. `0 ≤ p(m) ≤ P_max`.
- **I11.** While the selected member has a record and is good, the selection of the network does not
  change inside a run. A change by speed happens only at the end of a run over all members (in hold —
  only at the end of a forced run and of a run with the urgent switch) and, in `fastest`, at the
  end of a re-probe that answered — to the re-probed member only (K5).
- **I12.** In a run over all members a network does not stay on a member with no record longer than
  until the first answer of a member that declared this network.
- **I13.** A selection change because of connection penalties does not break connections; a change
  because of a member's death and the final selection of a run break them per
  `interrupt_exist_connections`.

- **I14.** A re-probe probes only the members whose series are due; in `failover` — `cur` and the
  members above it, and the ladder if `cur` is silent, as any run of the mode. A series makes at
  most three re-probes, a member has at most one series, a re-probe starts no series.
- **I15.** A run does not wait for a member that is not ready, and a re-probe starts no forced run.
- **I16.** A re-probe moves the selection only to the re-probed member, or off a selection that has
  no record or is bad.

The cost in numbers:

- a scheduled `failover` run in the calm state: `pos(cur)` probes per `interval`;
- return upwards: no more than `pos(cur) − 1` more probes and `δ` = 2 s;
- switching away from a refusing `cur`: members that answer with a refusal are passed in fractions of
  a second; a silent `cur` is waited out for `T` = 15 s, the replacement is found by the ladder by
  that moment, however many silent members stand between them (three silent and a live fourth — about
  15 s); if `cur` refused at once and `n` members below it are silent in a row — about `ω + n − 1`
  seconds;
- the ladder: no more than one new probe per `σ` = 1 s and one ladder per group;
- complaints: no more than one probe of a member per 15 s (TCP) and per 60 s (UDP);
- `fastest`, a large group: the selection leaves a dead member in the time of its probe — at once on a
  refusal, `T` = 15 s on silence — and on a cold start in the time of the first answer, however many
  members the group has. The length of the whole run — about `N/10 ×` the average probe duration — no
  longer affects this;
- `fastest`, a member died between runs and is silent: with three or more connections the selection
  leaves by penalties by the end of their timeout (about 15 s); with one or two — by a complaint
  probe, about 30 s;
- connection breaks per run — up to two per network: at the urgent switch and at the final selection,
  if it differs from the urgent one by more than `tolerance`;
- a member that was not ready: the first re-probe 5 s after the probe that found it, or right
  after the run in flight; a re-probe of a node that is still not ready sends nothing to the
  network — the node refuses the connection locally (in `failover` the run also probes `cur` and
  the members above); a member that stays not ready costs three such refusals per series;
- a bad member returns to the good ones no sooner than one `interval` after the last penalty (3–5
  penalties) and no later than three (12 penalties).

## 7. Limits

- **L1. A node answers the probe but breaks live connections.** In `fastest` such a member collects
  penalties and goes down (S7, S8, L9). In `failover` such a `cur` is held: a complaint starts a
  probe, the probe answers. Connections that did not open go by the retry F8 through the next one in
  the list; the cause is indistinguishable from an unreachable destination (А3). A site's
  unreachability that shows not at open but later (the stream closed without data) is not seen by the
  group and is not retried.
- **L1а. A silent `cur` is replaced in `T`.** Until its probe has ended, the group stays on it;
  connections at that time are saved by the retry F8, after `ω` + a few `σ` — through the found
  replacement.
- **L1б. Members below get single connections and probes while `cur` is alive.** The retry F8 sends a
  failed connection to the next one in the list; a `cur` silent for longer than `ω` starts a probe of
  the next one. The reserve at the end of the list is touched by this only when all members above it
  are silent or when `cur` stands right before it.
- **L2. A node with live TCP and dead UDP** is not detected in any mode (А2).
- **L3. `failover` and a node without UDP.** While `cur` does not declare `udp`, UDP through the
  group does not work.
- **L4. Members below `cur` are not always untouched.** They may be probed by: another group where
  they are also members; the nested group's own timer until it stopped by `idle_timeout`; a network
  change signal for a nested auto group, if N2 is not accepted or idle suspend is off; app
  measurements.
- **L5. A request through a nested balancer** writes the record under the node of its last selection,
  and that may not be the node the request went through. A failure erases this node's record for all
  groups. The behaviour is existing, the same as for a measurement through a balancer.
- **L6. A forced `failover` run does not refresh the delays of members below the first one that
  answered.**
- **L7. A slow but live ladder member may lose.** A member that answers a probe in more than
  `ω` = 5 s loses the lead to an answered member below it. The group will return to it by the ordinary
  return F4, if on the following runs it answers twice.
- **L8. Someone else's record in `failover`.** A fresh record of a member above, made by another
  group, counts as the first answer in F4; the second answer is always the group's own probe.
- **L9. A site does not open only through the selected `fastest` member.** Every such connection
  waits for its own error (up to `T`) and goes by a second attempt until the member collects three
  penalties. After `interval` it has one penalty left, it may return, and two new errors are enough
  for the selection to leave again: the cost is two delayed connections per period (scenario 29).
- **L10. A burst of connections to one destination** gives as many penalties as it has connections: a
  page with six connections to a host unreachable through the member makes it bad in a second and for
  two periods, a burst of twelve — for three. There is no distinction by destinations.
- **L11. A silent dead member under rare traffic.** One or two connections do not take the selection
  away by penalties; it is taken away by the complaint probe, about 30 s from the first connection.
  Before the revision of 2026-12-07 the selection left after the first successful spare attempt, about
  15 s.
- **L12. Nested groups multiply attempts.** Each group has its own second attempt: a connection
  through a `fastest` parent with a `fastest`-group member may open up to four times.
- **L13. Its own network went down.** Connections do not open through anyone, there are no penalties
  (А6). Complaint probes once per `G_tcp` remove the selected members one by one until a network
  change signal or a scheduled run comes.
- **L14. A penalty is kept against the leaf.** A member-group that changed its selection does not
  carry the penalties of the former leaf; a node that is in two groups has its own counter in each.
- **L15. A break twice per run.** The urgent selection is the first that answered, not the best; the
  final selection may leave it and break the connections opened during the run.

- **L16. Hold and the balancer do not return to a node that came up late.** In hold the group that
  left a not-ready node (a cold start, a network change) holds the replacement while it answers
  (H4); in the balancer a live slot is not taken away. The re-probe only gives the node its record.
- **L17. A series is not restarted before it ends**, and after `κ3` the member waits for the next
  run, which starts a new series. A node whose tunnel never comes up gets a series from every run
  and every complaint probe that finds it not ready: three local refusals each. A device that fell
  asleep during a series ends it; after the wake the member waits for the next run.
- **L18. A forced run that cascades into a nested auto group (G2).** The nested group finds its
  member not ready and re-probes it itself; the parent learns of the answer at its own next run.
- **L19. A long run delays the re-probe** (K3): in a group whose run lasts longer than `κ1` (a
  silent member — up to `T` = 15 s; hundreds of members — minutes) the first re-probe goes right
  after it.
- **L20. The state is read after the refusal** (K1). A tunnel that came up between the refusal and
  the reading gives no series: the member waits for the next run, as before the revision.
- **L21. Two selection changes in a row.** A network change or a cold start moves the selection off
  the not-ready node and 5 s later back: with `interrupt_exist_connections` on, connections are
  broken twice.

## 8. Check by scenarios

The list `[A, B, C]`, `interval` = 3 min unless said otherwise. "✓" — the probe answered, "✗" — it did
not.

1. **Traffic before the first run (F1).** Start, a connection comes before the end of the first run →
   goes through `A`.
2. **The calm state (F2, F3).** `cur = A`. Tick: probe of `A` ✓. `B`, `C` are not probed.
3. **The main one refuses, the reserve is alive (F6).** `cur = A`. Tick: `A` ✗ (refusal) → the ladder
   at once: `B` ✓ → `cur = B`. `C` is not probed.
4. **The main and the second answer with a refusal (F6).** `cur = A`. Tick: `A` ✗ → `B` ✗ → at once
   `C` ✓ → `cur = C`. Fractions of a second.
4а. **Three silent, the fourth alive (F5, F6).** `[A, B, C, D, E]`, `cur = A`. 0 s — probe of `A`;
   5 s — probe of `B`; 6 s — `C`; 7 s — `D` ✓, the descent is stopped, `E` is not probed. 15 s — the
   timeout of `A` ran out; `B` and `C` are silent for longer than 5 s → `cur = D`. The probes of `B`
   and `C` are cancelled, their records are untouched.
4б. **The current one refused at once, the second is silent (F6, lead).** `cur = A`. 0 s — `A` ✗,
   probe of `B`; 1 s — probe of `C` ✓; `B` is silent. 5 s — the lead of `B` ran out → `cur = C`.
4в. **A slow second makes it in time (F6, lead).** `cur = A`. 0 s — `A` ✗, probe of `B`; 1 s — `C` ✓;
   2 s — `B` ✓ → `cur = B`: it is above and answered in its term.
4г. **A slow current one stays (F5).** `cur = A`, `A` answers in 8 s. 5 s — probe of `B` ✓. 8 s — `A`
   ✓ → `cur = A`, the ladder probe is dropped.
5. **Return upwards (F4).** `cur = C`. Tick: `C` ✓, `A` ✗, `B` ✓. After 2 s: `B` ✓ → `cur = B`. The
   next tick: `B` ✓, `A` ✓; after 2 s `A` ✓ → `cur = A`.
6. **A one-off answer from above (F4).** `cur = B`. Tick: `B` ✓, `A` ✓. After 2 s: `A` ✗ → `cur = B`.
7. **The current one died, the upper one came alive (F6, selection).** `cur = B`. Tick: `B` ✗, `A` ✓ →
   `cur = A` without a second probe.
8. **All dead, then a lower one came alive, the upper one did not (F7, F6).** `cur = A`. Tick 1: `A`
   ✗, `B` ✗, `C` ✗ → `cur = A`. Tick 2: `A` ✗, `B` ✗, `C` ✓ → `cur = C`.
9. **A live connection refusal, the node is dead (F8, F9).** `cur = A`, the server of `A` is stopped.
   A connection through `A` gets a refusal → it opens through `B` and works; the complaint → a run:
   `A` ✗, ladder `B` ✓ → `cur = B`.
10. **A live connection refusal, the destination is at fault (F8, F9, L1).** `cur = A`, the site is
    unreachable from everywhere. A connection through `A` — timeout → a retry through `B` — timeout →
    an error to the application. The complaint → a run: `A` ✓ → `cur = A`. The next complaint
    against `A` sooner than 15 s starts no probe.
11. **A site does not open only through the main one (F8, L1).** `cur = A`. A connection to the site
    through `A` does not open → a retry through `B` opens, the application works. Probe of `A` ✓ →
    `cur = A`: the rest of the traffic goes through `A`.
12. **A handshake error (F8, F9).** `cur = A`, a handshake error → a retry through `B`; the complaint
    → a run: `A` ✓ → nothing; `A` ✗ → the ladder.
12а. **A retry through the found replacement (F8).** Scenario 4а, second 9: `D` has already answered.
    A new connection through `A` does not open → the retry goes through `D`, not through the silent
    `B`.
13. **UDP on a current node without UDP (F11, U2).** `cur = A`, `A` does not declare `udp`. Opening
    UDP → an error to the application (the router, an `ERROR` line), no probes, `cur = A`, a member
    below gets no UDP.
14. **A UDP error on a node with UDP (U1, U3).** `cur = A`. Opening UDP → an error; a run: `A` ✓ →
    nothing. A second error after 20 s starts no probe.
15. **The reserve is a nested group, a network change (N1, N2, G2).** `[A, G]`, `G = [G1, G2]` in
    `fastest`, `cur = A`. A network change signal. The parent: `A` ✓ → `G` is not named, no cascade.
    `G` itself: with N2 and idle suspend on it is unreachable → the run is skipped; without N2 → it
    probes `G1`, `G2` (L4).
16. **A cascade to a nested group (G2).** `[A, G]`, `cur = A`. A forced run: `A` ✗ → the walk reaches
    `G` → the own forced run of `G` → the parent reads the record of its leaf: it is there → `cur = G`.
17. **Two parents of one group (R1, R3).** `P1 = [G, X]`, `P2 = [G, Y]`, both in `fastest`. A network
    change signal: the direct run of `G` started; the cascades from `P1` and `P2` join (R1) or take
    the ready result (R3). `G` probes its members once.
17а. **A second signal during the run of the first (N1, R1).** The run of `G` on the first signal has
    probed `G1` and is waiting for `G2`. Two more signals come → they do not take its result; after it
    ends `G` probes `G1` and `G2` once more, one run for both signals. The same if the second signal
    comes a second after the end of the run.
17б. **A recheck cut short (R1, R3).** A clash-API panel asks for a recheck with a 5 s term, the group
    does not make it. A request that joined it, or came right after, does not take the partial result:
    a new forced run goes.
18. **A selector in the list (G3).** `[S, B]`, `S` is a selector with items `S1…S9`, `S3` is active.
    Any run: one request through `S` (it goes through `S3`). The other items are not probed.
19. **A nested auto group in a scheduled run (G1).** A `fastest` parent `[G, X]`. Tick: one request
    through `G` and a probe of `X`. The parent does not start the run of `G`; the request extended
    the activity of `G`, its timer checks its members by its policy.
19а. **A nested auto group in a balancer (G1).** The balancer `[G, X]`, `G` is a hold of a slow node.
    Tick: one request through `G`; `G` keeps its node, its other members get no probe. If `G` is a
    balancer, its quarantine stays.
20. **A recheck from the app right after a network change (R3).** The run on the signal ended 3 s ago.
    A recheck from the app makes no probes and gets the same result.
21. **Hold without leaving by speed (H4).** `fastest`, `tolerance: false`, `A` is held (900 ms), `B`
    has a record of 100 ms. Tick: `A` ✓ → the selection is `A`.
22. **An app measurement does not touch the group (W1, I7).** The app measures `A` against its own
    target with a 1 s timeout, the measurement did not make it. `rec(A)` is in place, the selection of
    all groups is as before.
23. **`fastest`, a UDP error (S6).** The UDP selection is `B`. Opening UDP through `B` → an error → a
    second attempt through `C`: it opened → `p(B)` = 1. The complaint probe: `B` ✗ → the record is
    erased, the UDP selection moves per S2; `B` ✓ → the selection is as before.

Scenarios of the revision of 2026-12-07, `fastest`, `tolerance` = 50 ms. "`A` ✗ → `B` ✓" for a
connection means: it did not open through `A`, the second attempt through `B` opened.

24. **A cold start of a large group (S9, S10).** 983 members, `m1` is dead and silent. 0 s — the first
    run; there is no selection, both networks are in the urgent state, traffic goes to `m1` (S2).
    0.3 s — `m7` answers first → the TCP and UDP selection = `m7`, connections are broken; after
    that the answers are written at once. 15 s — `m1` ✗. The end of the run in a few minutes: `m412`
    (80 ms) is faster than `m7` (300 ms) by more than `tolerance` → the selection is `m412`.
25. **A selected member in the middle of the list refused (S1, S9).** `cur = m500`, its server is
    stopped. Tick: `m500` is probed first, ✗ → the record is erased at once, the urgent state. `m3`
    answers first → `cur = m3`. The end of the run → S2.
26. **The selected one is silent, others have already answered (S9).** `cur = A`, `A` is silent. By
    the 15th second `B` (200 ms) and `C` (90 ms) answered. 15 s — `A` ✗ → `cur = C`: the fastest of
    those that answered.
27. **The urgent selection stopped working before the end of the run (S5, S8, S10).** A continuation
    of scenario 24, the run goes on. Connections: `m7` ✗ → a second attempt through the fastest of
    those already answered ✓ → `p(m7)` grows. Three penalties → the selection per S2 among members
    with a record, without a break. A complaint against `m7` during the run starts nothing (C4).
28. **A manual check during a run in progress (R1, R2, S9).** The run of scenario 24 is going. A
    recheck from the app joins the forced run (R1) or waits for the end of the scheduled one (R2). The
    selection has already left `m1` per S9 by this time; the request gets the result at the end of
    the run.
29. **A site does not open only through the selected one (S5, S7, S8, L9).** `cur = A`, WireGuard;
    Telegram through `A` ends in a timeout. Connection 1: `A` ✗ → `B` ✓, `p(A)` = 1; the complaint:
    `A` ✓. Connections 2 and 3 the same → `p(A)` = 3 → the selection is `B`, connections are not
    broken. After `interval` `p(A)` = 1; at the end of the next run `A` is faster than `B` by more
    than `tolerance` → the selection is `A`. Two more errors → `B` again.
30. **A site is unreachable from everywhere (S5, А6).** `cur = A`. A connection: `A` ✗ → `B` ✗ → the
    application gets the first error. No penalties. The complaint: `A` ✓ → nothing changes.
31. **Its own network went down (S5, L13, N1, N3).** All connections ✗ → ✗, no penalties. The
    complaint: `A` ✗ → the record is erased, the selection is `B` by its record; 15 s later the same
    with `B`. A network change signal → a forced run, penalties zeroed (N3).
32. **Six connections of one page (S7, L10).** `cur = A`; six simultaneous connections to one host,
    all `A` ✗ → `B` ✓ → `p(A)` = 6, the selection is `B`. After `interval` `p(A)` = 3: still bad.
    After two — 1: good.
33. **A node stopped between runs (S5).** `cur = A`, the server of `A` refuses at once. A connection:
    `A` ✗ → `B` ✓, `p(A)` = 1. The complaint: `A` ✗ → the record is erased, the selection is `B`.
    Fractions of a second.
34. **A node died and is silent (S5, S8, L11).** `cur = A`. 0 s — three connections through `A`. 15 s
    — three timeouts, second attempts through `B` ✓ → `p(A)` = 3 → the selection is `B`. The
    complaint probe ends at the 30th second: `A` ✗ → the record is erased. With one connection:
    `p(A)` = 1, the selection leaves at the 30th second, by the probe.
35. **Hold, leaving by penalties (H7).** `tolerance: false`, `A` is held. `p(A)` reached 3 → the
    selection is `C`, the fastest good one by records; `C` is probed at once: ✓ → `C` is held;
    ✗ → the others are probed (H3).
36. **All members are bad (S11).** `[A, B]`, `p(A)` = 3, then `p(B)` = 3 → a forced run, penalties
    zeroed, selection by speed. The next valve run — no sooner than 2 min later.
37. **A parent's probe through a nested `fastest` group (G1, W4).** `P = [G, X]`, `G` has `A`
    selected. A request of `P` through `G`: `A` ✗ → there is no second attempt; `P` erases the record
    of `A`, `G` gets a complaint against `A` and probes it itself.
38. **The second-attempt member is dead, and its record is old (S5).** Hold, `A` is held, Telegram
    through `A` does not open; `B` has a record a week old, `B` is dead. Connection 1: `A` ✗ → `B` ✗
    → an error to the application, no penalties; the complaint against both: `A` ✓, `B` ✗ → the
    record of `B` is erased. Connection 2: `A` ✗ → `C` ✓ → `p(A)` = 1.

Scenarios of the revision of 2026-12-22. `W` is a `masque-client` node, "not ready" — K1.

39. **A cold start, `fastest` (K1, K2, K5).** `[W, B]`, `tolerance` = 50 ms. 0 s — the first run:
    `W` refuses at once, its tunnel is not up; `B` ✓ 120 ms → the selection is `B` (S9). The run
    ends. 5 s — the re-probe: `W` ✓ 40 ms → the series ends; `W` is faster than `B` by more than
    `tolerance` → the selection is `W`. No re-probe at 15 s and 30 s. `B` is not probed.
40. **A group of tunnel nodes only (K2, K3).** `[W1, W2, W3]`, all not ready at the first run → the
    selection is `W1` (S2, no records), each has its series. 5 s — one re-probe run probes the
    three: all ✓ → the selection has no record → S2.
41. **The tunnel never comes up (K4, L17).** `W` refuses at 0 s, 5 s, 15 s and 30 s → the series
    ends; nothing went to the network. The next scheduled run starts a new series.
42. **`failover`, the first member comes up late (K5, F4).** `[W, B]`, `cur = W` (F1). 0 s — `W`
    refuses, the ladder at once: `B` ✓ → `cur = B`. 5 s — the re-probe is a run: `B` ✓, `W` ✓;
    after 2 s `W` ✓ → `cur = W`.
43. **`failover`, the member below a live `cur` (K5, А5).** `[A, W]`, `cur = A`, `A` is silent: at
    5 s the ladder probes `W`, it is not ready; at 8 s `A` ✓ → `cur = A`. The re-probe of `W` due
    at 10 s is not made: `W` is below a live `cur`.
44. **Hold (K5, L16).** `tolerance: false`, `[W, B]`. The first run: `W` not ready, `B` ✓ → `B` is
    held. 5 s — `W` ✓ → the record is written, `B` stays held.
45. **A network change (K6, L21).** `fastest`, the selection is `W`. A signal: the tunnel of `W`
    restarts its session; the forced run: `W` not ready → the selection is `B`. 5 s — `W` ✓ → back
    to `W` if it is faster by more than `tolerance`.
46. **A re-probe and a long run (L19).** `[W, D, B]`, `D` is dead and silent. 0 s — the run: `W`
    not ready, `B` ✓, `D` is silent until 15 s. The re-probe due at 5 s waits; 15 s — the run ends,
    one re-probe for the two overdue moments: `W` ✓ → the selection is `W`.
47. **A tunnel node behind an outbound (K1).** `m` is a `vless` outbound with `detour` to `W`. The
    probe of `m` is refused by `W`, which is not ready → `m` gets the series.
48. **A re-probe does not select a third member (K5, I16).** `fastest`, `[W, B, C]`, the selection
    is `B` (120 ms); another group has just measured `C` at 30 ms. The re-probe: `W` ✓ 100 ms → not
    faster than `B` by more than `tolerance` → the selection stays `B`; `C` waits for the end of
    the next run over all members (I11).

## 9. Owner's decisions

2026-11-29:

- three modes `fastest`, `balancer`, `failover`; the former `failover` becomes `fastest` with
  `tolerance: false`; `tolerance: true` is an error, with no key — 50 ms;
- the new `failover` is by list order, a separate policy, not a balancer with a pool of one node;
- `failover` probes the current one and all above; below — no;
- return upwards: an answer, after 2 s a second one, both successful — a switch at once;
- whether to break connections — `interrupt_exist_connections`;
- the move to the new names in one release of the core, L×Box and the launcher; `least_test` and
  `round_robin` are temporarily accepted with a warning; the former `failover` changes meaning;
- the shared layer and the policies; the places where the best node is chosen go through the policy.

2026-11-30:

- on a refusal of the current one in `failover`: go down the list to the first live one (F6);
- any check in `failover` goes from the top and does not reach the reserve while anyone above
  answers (F2, F6, the forced run too);
- leaving a slow but live node is removed (H4);
- in `failover` one node for TCP and UDP (I1, F11);
- the balancer over UDP stays as now; a UDP check (STUN) is not done in this pass;
- a UDP error is a complaint, not a verdict, in all modes: the record is not erased, a TCP check is
  started (U1); a node without UDP is not counted as a complaint; no more than once a minute per
  node (U2, U3);
- an app measurement does not write to the record store (W1);
- a selector is never expanded (G3); a scheduled check of a member-group is one request through it
  (G1); the cascade of a forced check goes only into the members the policy reached (G2);
- storm protection: join, or take a result no older than 5 s, with no exception for a recheck from
  the app (R1, R3). Since 2026-12-22 the rule is narrower: only a whole run started after the last
  network change signal counts (П16, [§10](#10-proposed-during-writing), a decision of the AI PM);
- in `failover` a connection that did not open is retried once through another member; the group's
  selection is changed only by a check (F8);
- the current member is waited out to the end of its probe; after 5 s of its silence the ladder
  starts with a 1 s step, it prepares a replacement and does not cancel the current one; the lead of
  a silent ladder member is the same 5 s; one ladder per group at a time (F5, F6);
- UDP through a node without UDP: leave the router's `ERROR`-level error as in upstream (U2);
- in the status of a `fastest` group show the node for UDP when it differs;
- log: a `WARN` at start about a node without UDP in a `failover` group.

2026-12-07, the revision of `fastest` and hold:

- a connection error, as opposed to a probe error, does not erase the record (I8);
- an open error, over TCP and over UDP, has a second attempt (S5, S6);
- the fastest member that collects errors goes down (S7, S8);
- a successful second attempt gives a penalty to the first member; a failed one — no penalty to
  anyone; it does not move the selection; there is no division into "the path is dead" and "the
  site's answer" (S5, А6);
- three penalties — the member is bad and is selected only if there are no good ones; the selection
  leaves it at once and without breaking connections (S2, S8);
- penalties are halved for every `interval`, the ceiling is 12: a member stays bad for three periods;
  a probe answer and successful connections do not remove them; they are zeroed by a manual recheck,
  a network change, the own valve and a restart (S7, N3). The decision of [SPEC 054](HISTORY.md#task-054)
  of 2026-08-07 "no resets by time" is cancelled by this;
- the penalty counter is each group's own (L14);
- the selected member is probed first (S1);
- an urgent switch to the fastest of those that answered, with breaking connections per the setting,
  on a cold start too; until the end of the run the group does not leave a live selection (S9);
- from the urgent switch the answers of the run are written to the store at once (S10);
- the final selection is at the end of the run, by speed and `tolerance` (S2); in hold after the
  urgent switch — the fastest one (H3);
- the rules of the balancer and `failover` do not change (§5.3, §5.4);
- the group status carries member penalties, `tolerance`, hold, `interval`, the run state
  ([SPEC.md](HISTORY.md#task-168)).

2026-12-22, a member that is not ready (line 1.15; the words are in
[HISTORY.md](HISTORY.md#not-ready-2026-12-22)):

- a run waits for nobody: there is no barrier synchronization (K2, I15);
- a member that answered "not ready" — and only it — is probed again 5, 15 and 30 s after the
  check; the other members are not probed again (K2, K3);
- the first re-probe that answers cancels the rest; a member not ready at the third one waits for
  the next scheduled check (K4);
- the result of a re-probe is an ordinary result of a check: the selection is revised by the rules
  of the mode, there is no rule of its own (K5);
- hold keeps its node until it fails, also when the node it left came up (L16);
- the numbers 5, 15 and 30 s are constants, there is no config key.

## 10. Proposed during writing

The owner read the section on 2026-11-30 and accepted it as a whole. He reconsidered П1 the same day.

- **П1. A connection error in `failover` (F8, F9).** Decided by the owner: an error is a complaint
  and a probe of the current node, the group's selection is changed only by a probe; a TCP connection
  that did not take place is retried once through another member. The penalties and the valve of
  [SPEC 054](HISTORY.md#task-054) are not used in `failover`: there a successful retry moves the
  selection at once, and one unreachable site would take all the traffic to the reserve. An option
  with no retry at all was considered and rejected: then the reserve gets not a single connection
  while the main one is alive, but the connections of the moment of the node's death are lost.
- **П2. A network change and an unreachable group (N2).** By default: an auto group unreachable from
  the active tree skips the run on a network change signal. Without this, a backup nested group
  checks its members at every network change bypassing the parent's plan (scenario 15).
- **П3. The interval between probes on TCP complaints** `G_tcp` = 15 s (F9). For UDP the owner named
  60 s; for TCP a complaint is stronger (the error has a cause on the path to the node), so the
  interval is shorter.
- **П4. Nobody answered → `cur = m1` (F7).** Traffic at that time goes to the first member of the
  list, as on a cold start.
- **П5. A queue behind a scheduled run (R2).** A forced run does not join a scheduled one but waits
  for its end: a scheduled run of hold and `failover` probes fewer members than a forced one.
- **П6. `tolerance` outside `fastest`.** A number — a warning at start, as now; `false` in
  `balancer` and `failover` — also a warning, the value is not used.

Added during the writing of the revision of 2026-12-07, when checking against the shared layer and
the other modes:

- **П7. A delay measurement through a `fastest` group — without a second attempt (W4, G1).**
  Otherwise the parent writes the delay of a spare node into the record of the selected one that did
  not answer. In `failover` the measurement is still retried per F8, and this record inaccuracy stays
  there: whether to extend the rule to `failover` is a question for the owner.
- **П7а. A double failure — a complaint against both members (S5, C4).** Without it a dead member
  with an old record would stay a second-attempt candidate: a connection failure no longer erases the
  record.
- **П8. A complaint in `fastest` probes one member (C4).** The code worked this way before; the text
  of C4 required probing all members, as in a scheduled run.
- **П9. A network change zeroes penalties in a group that skipped the run too (N3).**
- **П10. Hold: a new held member after leaving by penalties is probed at once (H7).** In hold a
  scheduled run probes only the held members, the records of the others may be old.
- **П11. A fresh record counts as an answer in the urgent switch (S9).** A scheduled run does not
  probe a member with a fresh record (C2), and without this it could not become the urgent selection.
- **П12. UDP in `failover` stays without a second attempt (F8).** In `fastest` it is there now (S6);
  the divergence is left until the owner decides.
- **П13. The halving count is from the member's last penalty (S7).** With a count from the first
  penalty, a member that got a third penalty near the end of a period would be bad for seconds.
- **П14. What zeroes penalties (S7).** A manual recheck of the group or its parent, a network change,
  the own valve, a restart. The parent's valve does not touch the penalties of a nested group: the
  parent's trouble is no reason to forgive its nodes. The owner named a network change and a restart,
  and accepted the rest on 2026-12-07.
- **П15. `failover` is left as it is** in both divergences (П7, П12): the owner's decision of
  2026-12-07.

Added on 2026-12-22 after an inspection of the code, the decision of the AI PM:

- **П16. What result answers a request (R1, R3, N1).** Only the result of a whole run that started
  after the last network change signal. Before that a second signal took the result of the run of the
  first one, and a run cut short by its requester was handed out as a complete one.

Added on 2026-12-22 during the writing of the revision "a member that is not ready", accepted by the
AI PM the same day:

- **П17. The sign of "not ready" is the state of the node, not the error (K1).** The refusal is an
  untyped error in the upstream files of five protocols; the node reports its state through a method
  in the fork's own files, and the group reads it right after the refusal. The cost is L20.
- **П18. Who gets re-probes (K1).** The owner's thesis named WireGuard and AWG too. They have no
  such window at a start, and a re-probe would wake a WireGuard node that sleeps and take a slot of
  the build budget: they get none. Nodes with `on_demand` got none either until 2026-12-28: since
  upstream's change of that day they refuse a connection while they sleep, and a member asleep at the
  start of the core stayed without a record until the next scheduled run. Now they get them as the
  others do.
- **П19. The rule applies to any probe of the group, not only to the first run (K2):** the same
  window opens after a network change, when the tunnel restarts its session and the forced run of
  N1 comes at once.
- **П20. A re-probe is a run and waits for the run in flight (K3).** The probe batch erases, when
  it ends, the records of all members that failed in it: a bare probe during a run would have its
  answer erased at the end of that run.
- **П21. An exception to I11 (K5):** in `fastest` the selection may move at the end of a re-probe,
  and only to the re-probed member (I16).
- **П22. Connections at a selection change after a re-probe** are broken or kept per
  `interrupt_exist_connections`, as at any change; with the setting on, a network change breaks
  them twice (L21).

- **П23. A record newer than the failed probe is not erased (§1, А4).** The probe batch erases the
  records of the members that failed in it when it ends, minutes later in a large group. A record
  another group or a re-probe made meanwhile was erased with them, and the group that had made it
  stayed on a selection with no record until its next run. A finding of the same work; the
  decision of the AI PM, 2026-12-22.

## 11. What to check in the code

1. Each group has one policy, and there is no branching by mode outside it: a scheduled run, a forced
   run, the selection after a run, the selection for a connection, a TCP error, a UDP error.
2. A batch probe: a member that is an auto group — a request through it (G1) or its forced run (G2),
   by the kind of run; a member that is a selector — always a request through it (G3).
3. The record of a member-group probe result goes under its leaf at the moment of writing (G1, L5).
4. A forced request to a group with a forced run in progress waits and does not start a second one
   (R1); a result younger than 5 s is taken without probes (R3); a scheduled run does not replace a
   forced one (R2). A run cut short or started before the last network change signal answers nobody.
5. The waiting ones are released and the run in progress is ended by closing the group (R5).
6. `failover`: one selection for both networks (I1); the list of run probes is `cur` and above (F2);
   the confirmation after 2 s without regard to freshness (F4).
7. `failover`: a connection error does not erase the record and does not change the selection; the
   retry is one, through the replacement found by the ladder, otherwise through the next one in the
   list, for any TCP open error except the client leaving (F8); the complaint limit (F9).
7а. The ladder: start after `ω` of silence of `cur` or at once on its refusal; step `σ`; an answered
   member stops the descent; the selection is after the end of the probe of `cur`, the topmost
   answered one with the lead `ω` taken into account; an answer of `cur` cancels the ladder; cancelled
   probes write nothing (F5, F6).
8. A UDP error in `fastest` and `failover` does not erase the record (U1); a node without UDP starts
   no probe and writes `INFO` (U2); the 60 s limit (U3).
9. Hold: there is no branch of leaving by speed (H4).
10. `URLTestOutbound` causes neither a write nor an erase in the store (W1).
11. A network change signal does not start a run in an unreachable group (N2, if П2 is accepted).
12. Every rule of §4–§5 has a test with the rule number in its name.
13. `fastest` and hold: no live connection error causes erasing a record — neither the first attempt
    nor the second (I8).
14. The second attempt: one, for any TCP and UDP open error except the client leaving; the candidate
    is by the order of S2 without `tolerance`; its success does not move the selection (S5, S6, I9).
15. A penalty: only on a successful second attempt; the ceiling is 12; halving by a monotonic clock
    from the member's last penalty; a probe answer and a successful connection do not touch the
    counter; zeroing — a manual recheck of the group or the parent, a network change signal, its own
    valve; a cascade from the parent's valve does not zero it (S7, N3).
16. There is no classification of errors by node type in `fastest` (S5).
17. The order of probes: the selected ones first (S1).
18. The urgent switch: three entries into the urgent state; the fastest of those that answered, good
    ones before bad ones; breaking connections, on a cold start too; with a live selection there is
    no change until the end of the run (S9, I11, I12).
19. Early records: erasing the selected one that did not answer at once; on entering the urgent state
    the accumulated answers are written at once, after that as they arrive; without the urgent state
    — one batch at the end (S10).
19а. A double failure: a complaint against both members, one unscheduled run for the two (S5, C4).
20. Hold: the final selection after the urgent switch is the fastest one; leaving by penalties with
    an immediate probe of the new held member (H3, H7).
21. A delay measurement through a `fastest` group gets no second attempt and gives no penalty (W4).
22. The group status carries penalties with halving applied, `tolerance`, hold, `interval` and the
    run state.

23. A member that is not ready: the sign is the state the node reports after a refusal, a timeout
    does not count; one series per member, three re-probes at most, none started by a re-probe; a
    re-probe waits for the run in flight and probes only the members due; a tick during a re-probe
    waits; an answer ends the series, an ordinary failure ends it, a network change ends all
    (K1–K4, K6, I14, I15).
24. The selection after a re-probe: `fastest` — only the re-probed member against the selection,
    by `tolerance`; hold — the held member stays; `failover` — the run of the mode, none for a
    member below a live `cur`; the balancer — the record and the fill of a dead slot only (K5,
    I16).

## 12. Constants

| Name | Value | Rule |
|-----|----------|---------|
| `T` | 15 s | probe timeout (as in upstream) |
| `δ` | 2 s | F4 |
| `ω` | 5 s | F6: ladder start and the lead |
| `σ` | 1 s | F6: ladder step |
| `R` | 5 s | R3 |
| `G_udp` | 60 s | U3 |
| `G_tcp` | 15 s | F9 |
| pause between scheduled runs | `interval/2` | C2, [SPEC 125](HISTORY.md#task-125) |
| simultaneous probes in a run | 10 | as in upstream |
| `P_bad` | 3 | S2, S7: from this number of penalties a member is bad |
| `P_max` | 12 | S7: the penalty ceiling |
| penalty halving period | `interval` | S7 |
| `G_valve` | 2 min | S11 |
| `κ1`, `κ2`, `κ3` | 5 s, 15 s, 30 s | K2: re-probes of a member that was not ready, from the probe that found it |
