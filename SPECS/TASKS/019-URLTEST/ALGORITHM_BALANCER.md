# ALGORITHM: 019 — balancer: self-healing of the `round_robin` pool

> 🌐 Русская версия: **[ALGORITHM_BALANCER.ru.md](ALGORITHM_BALANCER.ru.md)**.

**Feature:** [007-URLTEST_BALANCE](../../FEATURES/007-URLTEST_BALANCE/FEATURE.md) · contract — [SPEC.md](SPEC.md) · written in task [138](HISTORY.md#task-138); shared layer of checks — [ALGORITHM.md](ALGORITHM.md)

A formal description of the algorithm: what the group observes, what it may infer from that, and
what it does. The implementation is out of scope. The document is the basis for checking the code:
every action of the code must be an application of one rule from §4, and every rule must follow
from the axioms of §3.

Status: approved by the owner together with the answers to the code-check questions (V1–V11,
2026-11-25); the answers are folded into the rules. The list of differences from the earlier code is
in §8. Owner decisions folded into the rules: soft signs alone give no conclusions (A0); a client
leaving is `CANCEL`, and silence of the destination is measured by the group threshold `T_site`;
the retry on a soft sign stays; a slot is judged as a whole, as a route (`П`); the key is shifted on
the second soft sign when the node is proven alive between the attempts (K2); an explicit refusal
and `LOCAL` on connecting to a node start a liveness probe; a slot bypass starts at once only on a
slow sign (S1, S2); only a platform signal turns on the freeze (N3), and candidate polling is
limited to `k` batches per check; silence, an implicit refusal and a `detour` refusal count toward
the node (Q1); a key marked K5 keeps the retry on `FAIL_NODE`; a candidate enters a slot only on
the answer to its own probe (§5); during the freeze the open retry works, but there are no
conclusions and no writes to the group state (N0, 2026-11-25).
The decisions of round 9 (R1–R8, §9) are folded into the rules: a struck-off node leaves the slot at
once, and an empty slot starts only a replacement search, not a pool check (§4.2, §5); a single
growing round pause (W, §4.6); a decisive probe and a per-core cap on probes in flight (§4.7, L3);
the second strike-off is a quarantine (Q4); SOCKS `code=1` and a client leaving (§2); a retry only
in the outer rr group (§5).
The decisions of review 9 (2026-11-25, §9) are folded into the rules: the live history of a
candidate (§5), the retry with a nested `urltest` member (§5), the run flag only for writing a slot
(§5), a round without probes (W1), the exclusion of the node's own first probe from U3 (§4.7), a
run and a struck-off node (§5).
The decisions from stand 10 and the `impair` stand (2026-11-25, §9) are folded into the rules: a run
without an answer changes nothing (§5), a run does not put into a slot a node struck off during that
same run, and the layout hands the hole to the next live node (§5), a silent node in the starting
pool is a limitation (§6), a live slow node struck off by D1 is a limitation (§6).
The decisions from the `impair` v2 stand (2026-11-26, §9): the liveness of a node is determined by
the probe address, as upstream does (§1, scenario 22); one node stop gives several Q2 signs (§6).

## Contents

- [1. Hidden state of the world](#1-hidden-state-of-the-world)
- [2. Observations](#2-observations)
- [3. Axioms](#3-axioms)
- [4. Inference rules](#4-inference-rules)
- [5. Actions](#5-actions)
- [6. What must hold](#6-what-must-hold)
- [7. Scenario checks](#7-scenario-checks)
- [8. What to check in the code against this document](#8-what-to-check-in-the-code-against-this-document)
- [9. Owner's decisions](#9-owners-decisions)
- [10. Constants](#10-constants)

## 1. Hidden state of the world

The group does not see it and reconstructs it from observations.

- `Net(t) ∈ {up, down}` — the device's own network.
- `Node(n, t) ∈ {alive, dead}` — node `n` serves connections. The node is the whole route of the
  slot: the server, its `detour`, the transport session (principle `П`, §3). A hung node (accepts a
  connection and stays silent) is `dead`. The group judges the liveness of a node by the probe
  address (the group's `url`), like the upstream urltest: a node that does not pass the probe
  address — by refusal or by silence — is dead for the group, even if other traffic goes through
  it; `ANSWER` of traffic only postpones D1 (scenario 22, owner's decision 2026-11-26).
- `Path(n, t) ≡ Net(t) = up ∧ Node(n, t) = alive` — the path through the node works.
- `Site(d, n) ∈ {ok, refuse, silent}` — how destination `d` responds through node `n`.
- `Flaky(n) ∈ [0, 1]` — the share of connections that live node `n` did not serve and another node
  of the pool did.

Notation: `P` — pool nodes, `C` — group nodes outside the pool, `T` = 15 s — probe timeout,
`H` = 5 s — wait threshold, `ρ` = 1 s — initial transport retransmission timeout,
`k` = 2 — limit of candidate batches per check, `c` — cursor over `C` (the position from which the
next round continues polling candidates; goes in a circle), `U` = 16 — cap of self-healing probes
in flight per core instance (§4.7), `g` — step of the group's round pause (§4.6),
`key(c)` — the sticky key of a connection to a destination (no key — K1, K2, K5 do not apply, and
Q1 counts every sign without the "once per key" limit). The destination of the key is the full host
name of the request, without a name — the IP address. `base(c)` — the base key of a connection: its
sticky key alone, without the destination; it is defined when an element of `sticky_hash` took its
value from `base_domain` (SPEC §2) and no element took it from `domain`: with the full host name in
the sticky key the key and the base key would be one and the same record. The keys of the hosts of
one site, the other elements being equal, have one base key and one `hash`. No base key — K6 and K7
do not apply.

## 2. Observations

The only source of knowledge is an **exchange**: a request through a node and its outcome.

```
X = (n, target, a, w, b, res)
  n       node
  target  probe URL | destination d
  a       start moment (node selection)
  w       moment of the client's first send (for a probe w = a)
  b       outcome moment
  res     ∈ {ANSWER, REFUSE_DST, FAIL_NODE, SILENT, LOCAL, CANCEL}
```

The moments `a`, `w`, `b`, the boundaries of rounds and pauses, `E` are stamps of one clock, and two
different stamps are never equal: the rules' clock strictly grows (`rrNow`), and a tie between two
events is broken by the order in which they happened. The rules with the comparisons `≤`, `≥`, `<`
are written for such a clock. The Go monotonic clock on Windows ticks up to 15.6 ms, and without
this two events of one tick would compare equal — a selection before a round would look like a
selection in the round ([#89](https://github.com/Leadaxe/sing-box-lx/issues/89)).
With the history that the rest of sing-box writes, a stamp is compared with the same outcome that a
tie gave: history written later in the same tick is not newer than the stamp. The start of a run
that looks for the history of a nested group "no earlier than itself" is taken with the ordinary
`time.Now`.

Outcomes of the exchange "an application connection through `n` to `d`":

| res | Kind | What is observed |
|-----|------|------------------|
| `ANSWER` | hard | the first byte from `d` arrived |
| `REFUSE_DST` explicit | hard | a reply of the protocol of leaf `n` refusing by destination (a SOCKS code other than `code=1`; an HTTP CONNECT status), issued **by the leaf itself**; or a refusal to connect or a reset from `d` on open at a leaf that itself goes to `d` (`direct`, endpoint, MASQUE) |
| `REFUSE_DST` implicit | soft | the connection is open, the client sent data and did not close its side, the remote side closed this stream without a single byte and without a code; a break of the node's transport session (QUIC idle timeout, mux session break) on an open connection is observed the same way |
| `FAIL_NODE` | soft | the open failed: an active refusal (connection refused, reset, EOF, handshake error, node transport session error) or an open timeout; a refusal by an intermediate `detour`, including one with a code; a SOCKS `code=1` (general failure) reply — a refusal by the node, not by the destination |
| `SILENT` | soft | open, the client sent at `w`, the connection is still waiting, there is no first byte for longer than `T_site`, and the path through `n` is confirmed in the first half of the wait: at the inspection moment `t`, `t − w ≥ T_site` and `Live` (§3) hold |
| `LOCAL` | — | an error without a reply from the remote side for this exchange: no route, network or network node unreachable (including by ICMP), interface down, address bind error |
| `CANCEL` | soft | the client cancelled the open or left without a byte — at any moment, earlier or later than `T_site`; reading on the client side ended (EOF, closing of the incoming side) before the first byte from the node; the connection was closed by the group itself (verdict D1, group abort, group close) |

Outcomes of the exchange "a probe through `n`": `ANSWER` · `FAIL_NODE` (active refusal) · `SILENT` (`b − a = T`) · `LOCAL`.
The outcome of a probe is itself a soft sign; it becomes hard in comparison with the control (D1).

**Recognition by platform.** An open error belongs to a class by any link of its chain of wrappers;
strings are compared in full with the text of the link that has no nested error.

| Class | unix, android, darwin | Windows (`syscall.Errno` as a number) | strings |
|-------|-----------------------|----------------------------------|--------|
| `LOCAL` | `ENETUNREACH`, `EHOSTUNREACH`, `ENETDOWN`, `EHOSTDOWN`, `EADDRNOTAVAIL` | 10051, 10065, 10050, 10064, 10049 (`WSAENETUNREACH`, `WSAEHOSTUNREACH`, `WSAENETDOWN`, `WSAEHOSTDOWN`, `WSAEADDRNOTAVAIL`) | `tun.ErrNoRoute` ("no route to internet", no default route with `auto_detect_interface`); "no available network interface" (a parallel dialer without an interface); errno texts: "network is unreachable", "no route to host", "host is down", "machine is not on the network" |
| active refusal | `ECONNREFUSED`, `ECONNRESET` | 10061, 10054 (`WSAECONNREFUSED`, `WSAECONNRESET`) | errno text: "connection reset by peer" |
| open timeout | an error with `Timeout()`, an expired context or deadline | 10060 (`WSAETIMEDOUT`) | errno text (darwin): "operation timed out" |

The strings are errno texts that reach us without the code. On the 1.14 line the WireGuard and AWG gVisor stack
returned its `tcpip` errors that way (`errors.New(err.String())`). On the 1.15 line that stack is `tun.Go` of
sing-tun: it returns `syscall` codes (`ECONNREFUSED`, `ETIMEDOUT`) wrapped in a text, and the code columns catch
them; the gVisor-only texts "connection was refused" and "bad local address" have no source in the 1.15 build and
were removed. The errno texts stay: they equal the text of the code and can still come as a text. An active refusal is an explicit `REFUSE_DST` only at a
leaf that itself goes to `d` (§2, table); at the others it is `FAIL_NODE`. The other open errors are
`FAIL_NODE` with an active refusal.

**A client leaving proves nothing.** The client may wait as long as it wants and break the
connection when it wants. `SILENT` is defined only by the group threshold `T_site` and only while
the connection waits; a client that left earlier gives `CANCEL`, from which nothing is inferred and
which is counted nowhere.
A client that closed its side before the first byte from the node is also `CANCEL`: such an exchange
drops out of the `SILENT` accounting, the Q1 count, the K2 memory and the slot bypass (S2). A
legitimate half-close (the client finished writing the request and waits for the reply) loses the
soft sign this way — the safe side.
`LOCAL` gets a retry (§5) and gives no conclusions: the cause may be in the own network, in someone
else's router on the way to `d`, in the node itself, and the error does not tell them apart. `LOCAL`
on opening to the address of a proxy node (not at a leaf that itself goes to `d`) also starts a
liveness probe of the node (S1): a switched-off server at many hosters answers with a fast "node
unreachable" error rather than silence, and a provider substitutes "network unreachable" when it
blocks an address.

`T_site = T` = 15 s. Grounds: the half rule (§3) with a liveness probe started at `H` requires
`T_site ≥ 2·(H + D) + ρ` — 11.6 s with a probe answer in 0.3 s and 15 s with an answer in 2 s; in
15 s the node makes three SYN retransmissions to the site (1, 3, 7 s); no new constant appears. A
smaller value (10 s) leaves the liveness probe less than 2 s to answer, and on a slow network
`SILENT` never occurs.

**Moments of application.** There are no per-connection timers. The age of the wait and the
`SILENT` condition are read when a slot is inspected at node selection and when a probe answers.
While the group selects no one and there are no probes, nothing is inferred; a hung connection
meanwhile waits for its client.

A `SILENT` followed by an `ANSWER` on the same exchange is cancelled: its count is removed (Q1), and
the shift that relied on it is returned (K2).

Moment of proof. The `ANSWER` of a probe arrived at moment `b`. The first byte of an application
connection could have waited in a buffer (kernel, mux, QUIC), so the moment of its proof is
somewhere on `[a, b]`.

## 3. Axioms

- **A0 (soft signs).** `SILENT`, `FAIL_NODE`, `CANCEL` and an implicit `REFUSE_DST` on application
  traffic distinguish nothing: each could be caused by a network break, a dead node, a silent site
  or node, or a client that breaks connections. A single soft sign gives not one conclusion about
  `Net`, `Node`, `Site`, `Flaky`. It may cause only the harmless: a retry of the open through
  another slot, a probe, a counter increment, a temporary slot bypass (§4.3), a write to the K2
  memory. A conclusion from soft signs is possible in three ways and no fourth:
  - **statistics** — the share of a node's signs against the pool median (Q2);
  - **controlled comparison** — the node's own probe against a control in the same window (D1);
  - **repeating the observation while the node is proven alive between the attempts** (K2) — the
    third way, accepted by the owner. Two soft signs of one key on one node, between whose starts the
    node gave `ANSWER` to another key and not to this one. A single sign is compatible with any
    cause of A0. The repeat excludes a common cause of both signs — a network break or the death of
    the node: each would be needed twice, with a proven path between them. What remains is
    `Site(d, n) ≠ ok` or two independent failures in a row for one key (on a node with `Flaky = p` —
    probability `≈ p²`). This is a comparison without a control in one window: the conclusion is
    probabilistic, its only action is shifting the key, and there is no conclusion about `Node` and
    `Flaky` from it.

  Hard observations — `ANSWER`, an explicit `REFUSE_DST`, a probe in comparison with the control —
  give a conclusion by themselves.
- **`П` (a slot is a route).** A slot is judged as a whole, as a route, without going inside. The
  group does not find out which link of the chain — the node itself, its `detour`, the transport
  session — gave the refusal: if a noticeable share of connections fails through a slot, the slot is
  bad and is replaced. One thing is distinguished: what an explicit refusal relates to — the
  destination `d` (`REFUSE_DST`, key shift) or the next link of the route (`FAIL_NODE`), because the
  action depends on it, not the blame.
- **A1 (an answer proves the path).** `res(X) = ANSWER ⇒ ∃ t ∈ [a, b]: Path(n, t)`; for a probe
  `t = b`. For a connection also `Site(d, n) = ok`. About the state at moment `a` the answer says
  nothing: a request sent with `Net = down` arrives by retransmission.
- **A2 (an explicit refusal is a server reply, not proof of the path).** `res(X) = REFUSE_DST explicit ⇒ Net(b) = up ∧ Site(d, n) = refuse`.
  `Node(n, b) = alive` does not follow: an explicit refusal proves only that the node's server
  answered. A server with a broken own egress or DNS, with an expired subscription or quota, refuses
  everything with a code. An explicit refusal serves as proof of `Path(n)` in no rule.
- **A3 (an implicit refusal is ambiguous, a special case of A0).** `res(X) = REFUSE_DST implicit ⇒ Site(d, n) = refuse ∨ Node(n, b) = dead ∨ Path(n)` was interrupted on `[w, b]`
  (a dead node process closes its connections; after a path break the connection is reset by the
  very first retransmission).
- **A4 (silence is ambiguous, a special case of A0).** `res(X) ∈ {SILENT, FAIL_NODE} ⇒ Net = down somewhere on [a, b] ∨ Node(n) = dead ∨ Site(d, n) = silent ∨ Flaky(n) > 0`.
  Silence by itself singles out none of the causes.
- **A5 (retransmission).** If a request is sent at `w`, and `Path(n)` works continuously from moment
  `r ≥ w`, then the request is delivered and the lost reply retransmitted no later than
  `2r − w + ρ` (the TCP and QUIC retransmission timeout doubles with each attempt, RFC 6298).
- **A6 (no break between proofs).** If `Path(n)` is proven at moments `t1 < t2`, `t2 − t1 ≤ 2T`,
  then `Path(n)` did not break on `[t1, t2]`. The same for `Net`.
  A violation is a break that fit entirely between two proofs; the damage from it is bounded by §6.

**The half rule** (a consequence of A1 and A5). For an exchange `X` through `n` sent at `w` with
outcome at `b` we say that the path is confirmed by the nodes `M` — `Live(X; M)` — if there is an
`ANSWER` through a node of `M` on `[a', b']` with `a' ≥ w` and

```
b − b' ≥ (b' − w) + ρ
```

For a still-waiting exchange, the inspection moment `t` is taken instead of `b`. Meaning: the path
is proven no later than `b'`; whatever happened on `[w, b']`, request `X` is delivered by moment
`b`. Silence and closing that did not pass the half rule are compatible with a path break of any
length; such silence does not become `SILENT`.

## 4. Inference rules

Notation: `premises ⊢ conclusion → action`. An action is taken only by a rule.

### 4.1 Network and epoch

One variable `E` — the end of the last freeze. An event sets `E := now + T`. Only N3 gives an event;
the silence of probes does not (D5).

- **N0 (epoch).** While `now < E`, nothing is inferred and the group state does not change: no
  probes (check, replacement search, liveness), no §4.2–4.5 — strike-off, key shift, count and
  quarantine, K2 memory write, suspicion and bypass, K5 mark, a move of a base key (K6, K7); a running check is aborted without a
  verdict. Only the open retry works (§5): an action on a single connection that writes nothing to
  the group state. An exchange with `a < E` takes part in no rule: neither one started before the
  event, nor one started in the freeze, including the retry itself — its outcome, answer or
  refusal, goes nowhere.
- **N3 (platform signal).** A wake-up signal; a network change signal; a divergence of the wall and
  monotonic clocks of more than 10 s ⊢ the network state is unknown → event. The clocks are compared
  when processing each outcome, before the rules are applied — by every group that takes this
  outcome, including the outcome of a shared probe (U3); after an event the comparison base is
  reset. A signal during the freeze extends it from its own moment. An event resets the round pause
  (W3).

**A network break without a platform signal** does not become an event. While the network is down,
every connection is retried once through another slot (§5) and fails; there are no strike-offs,
shifts or counts (I1). Checks end without a verdict (D5), with no more than `|P|·(k + 1)` probes per
check; after a full cursor circle the pause grows (W2, L3).

### 4.2 The node is dead

A **round** is a pool check or a replacement search (§5). A group has one round at a time; the next
one starts no earlier than the end of the pause (W1, §4.6). The probes of rounds and liveness probes
pass through the core-wide queue with the cap `U` (§4.7); a probe waiting for a place changes no
rules: its start is the moment it goes in flight.

The **check** judges the whole pool. The pool nodes are all nodes in slots, except quarantined ones
and nodes without history (such a slot is empty, §5 "Filling during a run"). An unchecked node (§5
"A run without an answer") has no history but is a pool node: the check judges it like the others. A
struck-off node leaves its slot at once (D1), so it is not in the pool: it is a candidate from `C`
on the common grounds (§5); a nested `urltest` and `direct` in a slot are ordinary nodes for the
check and probes.

1. At moment `x` the probes of all pool nodes start.
2. If nobody answered within `H`, polling of the candidates `C` starts (order — §5 "Replacement"):
   in batches the size of the pool, a new batch `H` after the previous one, or at once when the
   previous one fully finished without an answer; until the first `ANSWER` or until the `k`-th batch
   of this check. The limit `k` is shared by step 2 and the replacement of the same check (§5):
   batches polled in step 2 are not returned to the replacement. The cursor stops after the last
   candidate polled by the cursor and is kept between checks.
3. The first `ANSWER` of a probe is the control, moment `b0`. For every pool node that has not yet
   answered, a **decisive probe** starts: at `b0`, if its first probe has ended or has been in
   flight for at least `H`; otherwise — at the moment when the first probe ended without `ANSWER` or
   flew for `H`, whichever is earlier; a node that has answered by that moment gets no decisive
   probe. The start of a decisive probe is always `≥ b0`. The decisive probe of a node whose first
   probe is still in flight flies in parallel with it and does not take its outcome (an exception to
   U3, §4.7). An `ANSWER` of either of the two is D3.
4. Decisive probes go in parts (§4.7): a part is up to `U − 1` nodes and a place for its "control
   after". When all decisive probes of a part have ended, and some without `ANSWER` (moment `y` is
   the end of the last one), one "control after" probe of this part starts through any node that has
   already answered in this check. D1 for a node is inferred only from its decisive probe and the
   "control after" of its part.

Rules:

D1 is a controlled comparison under A0: the probes of the node and the control in one window; the
soft signs of traffic are not among its premises, they only start the check.

- **D1 (dead).** In this check no probe of `n` gave `ANSWER`; the decisive probe of `n` started at
  `x1 ≥ b0` and ended at `y` without `ANSWER` (`FAIL_NODE`, `SILENT` or `LOCAL`; a cancelled probe is
  not an outcome, §4.7); the "control after"
  gave `ANSWER` with a start `≥ y`; there is no `ANSWER` through `n` with a start `≥ x`
  ⊢ (A1, A6: the network worked on the whole `[b0, y]`, the node did not serve the probe) `Node(n) = dead` → strike off `n`
  (erase its history), remove `n` from the slot — the slot is empty even if there is no replacement;
  cancel its opens in flight (they go to the retry), close its connections waiting for the first
  byte (`CANCEL`), drop its signs waiting for Q1, erase its records in the K2 memory,
  `strikes(n) += 1` (Q4), replace the slot (§5).
- **D3 (alive).** Probe of `n`: `ANSWER` ⊢ `Node(n) = alive` → write history, remove suspicion.
- **D4 (no verdict).** The "control after" did not answer ⊢ nothing → the check ends without a
  verdict on the silent nodes; the suspicion stays and starts the next check.
- **D5 (no control).** Neither the pool nor `k` batches of candidates gave `ANSWER` ⊢ nothing: not
  about the network, not about the nodes → the check ends without a verdict and without an event;
  the cursor stays where the polling stopped; the suspicion stays. This covers a down network, an
  unreachable probe URL with a live network, and a pool together with `k` batches of candidates on
  dead servers: probes do not tell them apart, and they need not be told apart — no rule of verdict
  works without a control. Application traffic is meanwhile handled as usual: retries, suspicion,
  K1, K2, Q1.

A **liveness probe** is a probe of a single node `n` without a control, outside a check: no more than
one in flight per node, no more often than once per 3 s per node and four per 15 s per group; while
the pause step is above the base and the pause is running, there are no liveness probes (W4).
`ANSWER` is D3 and proof of the path for `SILENT`, Q1 and K2. An outcome without `ANSWER` sets the
suspicion (if it is not yet set) and starts a check; a liveness probe by a UDP wait does not set the
suspicion (§4.3), it starts a check as usual.

What starts a liveness probe: a traffic sign by S1 or S2 (including an explicit refusal, K1), a UDP
wait (§4.3). If the rate limits or the pause (W4) did not allow the probe, the sign starts nothing:
on a slow sign the slot bypass is still set (S2) and expires by the `2T` term, on a fast one —
nothing.

What starts a check: only a soft sign on a pool node — through a liveness probe without `ANSWER` or
a remaining suspicion (D4). What starts a replacement search: an empty slot (including a slot with a
node without history, §5), and also the slot of a quarantined node without a replacement — at node
selection, if the pause has expired (W1), there is at least one candidate and the run flag is free;
it does not start a pool check, a control is not needed for the replacement (§5). There are no
timers — only at selection. Node selection for someone else's probe (a probe of another group or a
latency measurement going through this group) starts no check, no search and no inspection.

### 4.3 Suspicion of a slot

Suspicion is not a conclusion about `Node(n)` but a temporary bypass of the slot at selection (softly:
if there is nothing to bypass with, the selection is as usual). Traffic signs are divided by the
price of waiting.

- **S1 (fast refusal).** An exchange through `n` with `a ≥ E` ended with a fast refusal: `FAIL_NODE`
  with an active refusal (connection refused, reset, EOF, handshake error), `LOCAL` on opening to
  the address of a proxy node (§2), an explicit `REFUSE_DST` → liveness probe of `n`; the slot is
  **not bypassed** until the liveness probe has ended without `ANSWER`; after it — suspicion
  (bypass) and a check. Meanwhile the retry saves the connections (§5).
- **S2 (slow sign).** An exchange through `n` with `a ≥ E`: an open timeout, or at slot inspection
  not finished for longer than `H` (an open in flight; a TCP wait for the first byte, if the client
  did not close its side — otherwise it is `CANCEL`, §2), and there is no `ANSWER` through `n`
  with a start `≥ a` → liveness probe of `n` and suspicion (bypass) **at once**; if the liveness
  probe ended without `ANSWER` — a check.
- **S3 (removal).** Suspicion is removed by: an `ANSWER` through `n` with a start `≥ a`; a verdict D1
  or D3; the node leaving the slot; an event (N0); a scheduled run; the `2T` term from the node's
  last soft sign. The end of a hung exchange does not remove the suspicion.

Grounds for the division. A slow sign has already cost `H` of waiting, and every next connection to
the node costs the same — the bypass pays off at once. A fast refusal is saved by the retry
instantly (the price is one RTT). A bypass on a fast refusal on a node that breaks a share of
connections would make the slot blink and break the sticky behavior before the quarantine; such a
node is taken away by the statistics (Q2).

Suspicion changes no history, keys or counters. Harmlessness: a connection that bypassed the slot
goes through another node of the pool, the key stays on its slot — the same price as the retry (§5).
It removes itself: on a live node after a slow sign — by the answer of the liveness probe, no later
than `3 s + D`; on a fast refusal a live node has no bypass at all; on a dead node — by the verdict
D1; without a verdict (D5, no control) — by the `2T` term, after which the next sign sets it again.
A UDP wait ("sent, no reply" for longer than `H`) creates no suspicion, neither at once nor after a
failed probe: hung UDP exchanges do not make a slot suspicious for TCP. It starts only a liveness
probe of the node (the common limits and no more than once per 60 s per group); its failure starts a
check, and the verdict D1 is legitimate.

The price of the fast rule on a killed node. Before the liveness probe's refusal (≈ one RTT to the
node's server, `≤ d`) all connections selected for its slot go to the node: those that have not yet
seen the first refusal and those selected during the probe. At a flow of `λ` connections per second
this is `≈ λ·2·RTT/|P|`; with 100 parallel connections opened at once after the kill — `≈ 100/|P|`
(33 with a pool of 3), all started before the first refusal and would have gone to the node under any
bypass rule. Each gets a refusal and is saved by the retry at the price of one RTT; the liveness
probe is made by one (no more than one in flight per node).

### 4.4 The destination is unavailable through the node

- **K1 (explicit refusal).** `res(X) = REFUSE_DST explicit`, `a ≥ E` ⊢ (A2) `Site(d, n) = refuse` →
  shift `key` to the next slot; a liveness probe of `n` by S1 (within its rate limits): a node that
  refuses everything (A2) does not answer the probe either and leaves by D1.
- **K2 (second soft sign).** Exchanges `X1`, `X2` through `n`, both with `a ≥ E`, of one `key`, both
  selected on the key's slot at one and the same shift `s` (not a retry and not a bypass);
  `res ∈ {FAIL_NODE, REFUSE_DST implicit, SILENT}` for both (`CANCEL` and `LOCAL` do not count); `X2`
  started after the outcome of `X1` (parallel connections of a key are one attempt); there is an
  `ANSWER` `Y` through `n` to another key or a probe with `a(Y) ≥ a1`, `b(Y) ≤ a2` (the node and the
  network demonstrably worked between the attempts); there is no `ANSWER` of a connection with this
  `key` through `n` with a start `≥ a1`
  ⊢ (A0, the third way) `Site(d, n) ≠ ok` or two independent failures of the key → shift `key` to the
  next slot.
  The first sign is only a retry (§5) and the memory "one sign of the key on `n`": the record
  `(key, n, s, a1, b1)`. The memory is a fixed-size table per group; on overflow the oldest record is
  evicted. A record is erased by: an event (N0), a scheduled run, `n` leaving the slot (D1, Q2), an
  `ANSWER` to this key through `n`, a key shift, a move of the base key of this key (K6). A cancelled `SILENT` (§2) on which a shift relied
  returns the key while the current shift is the one that K2 gave; an `ANSWER` to the key with a
  start `≥ a1` that arrived while the shift was being made returns it too.
  The premises are checked against what the group remembers: an `ANSWER` to a key with a start `≥ a1`
  is looked for among those that arrived before `b1` as well. If the needed evidence is absent — the
  record is evicted, the proof of the path fell out of the node's memory, an answer to the key is
  indistinguishable from an answer to another key — there is no conclusion and no shift.
- **K4 (a single soft sign).** `res(X)` is `FAIL_NODE`, implicit `REFUSE_DST`, `SILENT`, `CANCEL`,
  and the premises of K2 are not met ⊢ (A0) nothing about the destination → no shift; `FAIL_NODE`,
  implicit `REFUSE_DST`, `SILENT` write the K2 memory.
- **K5 (circle).** The key's counter is the number of consecutive shifts (K1 or K2) without an
  `ANSWER` to a connection with this key; an `ANSWER` to the key resets it. The counter reached `|P|`
  (the number of pool slots, not the number of live slots) ⊢ `Site(d, ·) ≠ ok` everywhere → the mark
  "the problem is in the address": the key returns to its own slot — with a base key, to the slot of
  the base key (K6); the K1 and K2 shifts, and the
  retry on an explicit refusal and on `LOCAL`, are switched off for it until a scheduled run, a
  manual run or a network change signal. The retry on `FAIL_NODE` stays: the death of a node does not
  give an error to connections of a marked key (the price is a retry also for an address that is
  unavailable everywhere, if it is seen as `FAIL_NODE`).
- **K6 (the base key follows an answer).** `base(c)` is defined and K7 has not stopped it; `key(c)`
  has a shift of its own — K1 or K2 shifted it, and K6 has not erased the shift since — and no K5
  mark; `res(X) = ANSWER` for a connection of this key through `n`, `a ≥ E`; `n` holds slot `j` at
  the moment of the answer, and `j` is not the slot of the base key
  ⊢ the first byte came from `d` through `n`: `Site(d, n) = ok`, while on the slot of the base key
  `Site(d, ·) ≠ ok` by K1 or K2 → the slot of the base key becomes `j`; the shifts, the K5 counters
  and the K5 marks of all keys of this base key are erased, and their K2 memory with them: the keys
  stand on the slot of the base key again; the K7 counter of the base key grows by one.
  How the connection came to `n` does not matter: selected on the slot of the key, on a bypass
  (§4.3), or as the retry (§5) of the very connection whose explicit refusal has just shifted the
  key by K1. A shift made by a refusal on a slot the key reached going past an empty slot (§5) counts
  for K6 as a shift from the slot of the base key. A key without a shift of its own moves nothing: an `ANSWER` on the retry after a single
  soft sign (K4) is no conclusion about the destination (A0). A destination that answers through no
  node never meets the premise. A K2 shift that K6 has taken over is not returned afterwards (§2,
  a cancelled `SILENT`; K2): the record that would be returned is erased.
- **K7 (circle of the base key).** The counter of a base key is the number of its K6 moves since the
  last scheduled run, manual run or network change signal — the events that remove the K5 mark
  (§4.5); an `ANSWER` does not reset it. The counter reached `|P|` → the base key stops: its slot
  stays the one the last K6 gave, and K6 is switched off for it until one of those events, which
  zeroes the counter and leaves the slot. This is a bound, not a conclusion about the nodes: hosts
  that need different nodes, and random refusals spread over many hosts of one site, would
  otherwise move the site without end. The keys of a stopped base key live by K1, K2, K5 each on its
  own: a key without a shift takes the slot of the base key, a shifted one keeps its slot, an
  `ANSWER` resets its K5 counter as before.

The shift: the slot of a key with a shift of its own `= (hash(key) + shift) mod |P|`; the slot of a
key without one, and of a key with the K5 mark, is the slot of its base key,
`(hash(key) + shift of the base key) mod |P|`, and without a base key `hash(key) mod |P|`.
`hash(key)` covers the sticky key only, so the keys of one base key count from one slot. The first
shift of a key is counted from the slot it stood on. One connection shifts a key no more than
once; a connection selected at shift `s` shifts the key only if the current shift is still `s`,
where `s` is the shift that gave the connection its slot — the key's own or that of the base key: a
connection selected before a move of the base key shifts nothing after it; a
refusal on a bypass slot (§4.3) and on a retry slot shifts no key and writes no K2 memory. UDP does
not shift a key. The records of keys and of base keys are kept in one table of a fixed size per
group; on overflow the oldest record is evicted, and its key or base key stands on its own slot
again.

### 4.5 Node statistics

The path from soft signs of traffic to a conclusion about `Flaky` (A0). A sign goes into the node's
count, and the conclusion is given only by comparison with the pool median. By principle `П` the
refusals of the node, its `detour` and the transport session are not distinguished in the count.

- **Q1 (count).** A soft sign `X` through `n`, `a ≥ E`, gives `fails(n) += 1`, no more than once per
  `key` among the last 16 counted keys of the node (without a key — every sign), if after it the path
  through `n` is confirmed — an `ANSWER` through `n` with a start `≥ b`, received no later than
  `b + 2T`, D1 for `n` did not fire (the signs of a dead node are not counted) — and:
  - `FAIL_NODE` (including a `detour` refusal): a retry of the same connection through `m ≠ n` gave
    `ANSWER`; the refusal is active or `Live(X; P \ {n})` (with an open timeout the network is proven
    in the first half of the wait);
  - an implicit `REFUSE_DST` with `b − w < H`: no additional conditions, the count is by the common
    conditions (a short break without a code; the price is scenario 31);
  - an implicit `REFUSE_DST` with `b − w ≥ H`: also `Live(X; {n})`;
  - `SILENT`: `b` is the inspection moment at which the definition holds (§2, together with `Live`);
    the common condition "`ANSWER` through `n` after `b`" is not required for it — `Live` already
    contains it. The count is at once at this inspection, one `SILENT` per exchange; an `ANSWER` of
    the same exchange that arrives later removes the count. A Q2 quarantine that occurred on this
    count is not removed by the answer (§6).

  `CANCEL` and `LOCAL` do not go into the count. An explicit `REFUSE_DST` (K1) gives `fails(n) += 1`
  once per key at the moment when a retry of the same connection through another slot gave `ANSWER`;
  there is no deferred wait and no term: the retry did not happen or did not answer — no count.
- **Q2 (quarantine).** `conns(n) ≥ 8 ∧ fails(n) ≥ 3 ∧ fails(n)/conns(n) ≥ 5 % ∧ fails(n)/conns(n) > 2·median{fails(m)/conns(m) : m ∈ P, m ≠ n, conns(m) ≥ 8}`,
  the set under the median is not empty
  ⊢ `Flaky(n)` is large → quarantine: the slot is bypassed and gets a replacement; history is not
  erased; the counters of `n` are reset; the records of `n` in the K2 memory are erased.
- **Q3.** `conns(n) = 256` → both counters of `n` are halved. D1 and `n` leaving the slot reset the
  counters. UDP does not take part in the counters.
- **Q4 (blinker).** `strikes(n)` is the number of D1 strike-offs of the node since the last scheduled
  run; the scheduled run resets it by the first answer of its probe, not by its start: strike-offs
  during a run go already into the new interval, a run without an answer does not start an interval
  (§5). D1 for `n` with `strikes(n) = 1` (the second strike-off within the run interval), and in the
  pool, besides `n`, there is another node (the same non-empty-set condition as in Q2)
  ⊢ `n` dies and revives by turns → quarantine status of Q2: the node is not a candidate until the
  scheduled run; the exit, the protection of a small pool and the behavior on a platform signal are
  the same as in Q2. The actions of D1 (strike-off, empty slot, replacement) are done as usual.

Quarantine (Q2, Q4) and the K5 mark are removed by a scheduled run, a manual run (both — only after
receiving the answer of at least one probe, §5), a network change signal. The same events zero the
K7 counter of every base key; the slots of base keys and the shifts of keys stay.

### 4.6 Round pause

One pause per group for pool checks, replacement search and liveness probes. Soft signs and the
silence of probes say nothing (A0, D5), so the pause is only a rate limit, there is no conclusion in
it.

State:

- `g ∈ {15, 30, 60, 120}` s — the step; base 15 s (`T`), cap 120 s;
- `o` — the set of candidates polled since the last answer of a group probe (W3), however they were
  polled: from the cursor or first by live history (§5); a node is in it once, however many probes it
  got. `lap ≡ C ⊆ o` — a full circle: since the last answer every candidate of `C` has been polled (a
  group without candidates outside the pool has the circle passed at once). A candidate with live
  history polled first does not move the cursor (I8) but goes into `o`: its probe without an answer
  is the same poll as one from the cursor;
- `xr` — the right to one extraordinary round in the current pause: issued by W5, spent by the
  round, lost at the end of the pause.

Rules:

- **W1 (pause).** A round ended at moment `e` ⊢ the next round starts no earlier than `e + g` (except
  the extraordinary one, W5). The pause runs on `[e, e + g)`. A round that started not a single probe
  (nothing to probe: there are no candidates or all are in quarantine; a search started while the run
  flag is busy) is not a round: it starts no pause, changes no step (W2), and does not spend the
  right `xr`.
- **W2 (growth).** A round that started at least one probe ended, none of its probes gave `ANSWER`,
  and at the moment of the end `lap` holds ⊢ `g := min(2g, 120)`. The step does not grow before a
  full circle: the search for a candidate in a big group goes with the base pause. An extraordinary
  round does not change the step.
- **W3 (reset).** An `ANSWER` of any group probe — check, candidate, liveness, scheduled or manual
  run ⊢ `g := 15`, `o := ∅`. Event N3 ⊢ `g := 15`, the current pause is lifted (L3: after the freeze
  there are no residual pauses); the event does not touch `o`. The first byte of an application
  connection does **not** reset the step (W5).
- **W4 (liveness probes).** While `g > 15` and the pause runs, a liveness probe does not start; the
  sign that would start it starts nothing (§4.2). The open retry (§5) and an already standing slot
  bypass do not depend on the pause; the bypass on a slow sign is set as usual (S2). At `g = 15` a
  liveness probe is limited only by its own limits (§4.2).
- **W5 (first byte).** An `ANSWER` of an application connection through the group, selected in this
  pause (the selection is no earlier than `e`), while `g > 15` and the pause runs, and there has not
  yet been an extraordinary round in this pause ⊢ `xr`. A connection selected before `e` went during
  the round, and its answer is not news about the time after the round: otherwise the selection that
  started the search would give an extraordinary search right after it — a second probe of the same
  candidates in the same second. The right `xr` is one round at once: a check, if a remaining
  suspicion waits for it (D4), otherwise a replacement search, if there is an empty slot; without a
  reason the right waits for a reason until the end of the pause. The round answered — W3; nobody
  answered — the step and the end of the pause are as before. At `g = 15` there is no right: the next
  round comes in 15 s anyway.

Each group has its own pause: the evidence of each group is its own.

### 4.7 The core probe queue

One queue per core instance, shared by all rr groups; no more than `U` = 16 self-healing probes
(checks, search, liveness) in flight. A scheduled run (SPEC 019 and the upstream one) does not go
into it, it has its own limit. The queue is only order and rate: there are no conclusions in it, and
the pauses (W), the quarantine and the count stay with the group.

- **U1 (batch).** A group puts batches into the queue: the first probes of the pool, a batch of
  candidates, a liveness probe, a part of decisive probes together with its "control after" (§4.2,
  step 4). A batch is admitted whole when there are places for it; a batch larger than `U` is split
  into parts of `U` (a part of decisive probes — `U − 1` nodes and its own "control after" probe).
- **U2 (fairness).** Waiting groups are served in a circle: in its turn a group gets one batch; the
  next batch of the same group — after every waiting group has got its batch.
- **U3 (one node — one probe).** A node in flight has one probe per core (the same probe URL). A
  group that needs a probe of a node with an already flying probe waits for its outcome and takes it
  if the start of that probe satisfies the boundary of its rule (first probe `≥ x`, decisive `≥ b0`,
  "control after" `≥ y`, liveness probe — any); otherwise it puts its own after its end. An `ANSWER`
  writes the shared history — all the waiting groups see it, and each applies its own rules to it.
  The exception is the own first probe of the same node by the same group: the decisive probe (§4.2,
  step 3) does not wait for it and does not take it, but flies in parallel with it from the moment
  by step 3 (`x + H` for a hung first one). A cancelled probe is taken by nobody: when a flight has no
  waiting parties left, it is removed from the queue at once, and a new probe of the same node is put
  anew. A cancelled probe is not an outcome: neither `ANSWER` nor "without `ANSWER`" for any rule
  (D1, liveness probe, history liveness, §5).

Waiting in the queue moves the starts of probes later but not earlier than their lower bounds, so no
premise of D1, D3, Q1, K2 is broken by it; only the terms grow longer (L1).

## 5. Actions

- **Retry.** A connection whose open failed (`FAIL_NODE`, `REFUSE_DST` on open, `LOCAL`) is opened
  once through another pool slot `≠ n` whose leaf is not a nested `urltest`; for a key with the K5
  mark — only on `FAIL_NODE`. In the freeze the same: the slot is chosen by the same order, and the
  outcome of both the original open and the retry goes into no rule (N0, I4). Suspicion is soft for
  the retry, as for selection (§4.3): first the next slot in the circle without suspicion; if there
  are none — the next slot in the circle under suspicion. A slot that selection skips (empty, dead,
  quarantined) is not taken by the retry. A retry is an action on a single connection, not a
  conclusion: the key stays on the same node, including a pinned (sticky) one. The `ANSWER` of a
  retry is an observation like any other: for a key with a shift of its own it meets the premise of
  K6.
  The retry is made only by the outermost rr group in the chain of one open: it marks the open
  context, and an inner rr group (as a node's `detour` or a member of `least_test`/`urltest`) does
  not retry when this mark is present. If the member selected by the outer group is itself a nested
  `urltest` group (directly or through a selector), the outer one does not retry it (above) and does
  not mark the context: the inner one retries. In the chain of one open exactly one rr group
  retries. A failed retry is written to the log at the Debug level.
  The accepted price: on a one-off failure of a live node one request goes out from another address —
  a risk for sites that bind a session to an address. The outcome of a retry affects the rules of §4
  only as a premise of Q1.
- **Replacement.** An empty slot (the node struck off by D1) or the slot of a quarantined node is
  taken by the first node from `C` that answered its own probe in the current check or replacement
  search; by history without a probe — never, at any `pool_tolerance` (changing the node of a live
  slot by speed at `pool_tolerance > 0` is the business of the group run, I5). A quarantined node
  (Q2, Q4) is not a candidate until the scheduled run. A struck-off node is a candidate on the
  common grounds: having answered its own probe, it gets history (D3) and may take an empty slot like
  any candidate. The order of polling the candidates (common for step 2 of the check and the
  search): first the candidates with live history by increasing latency, then the rest from the
  cursor `c` in a circle in config order.
  The **live history** of a node is history written after the last failed self-healing probe of this
  node (check, search, liveness; a cancelled probe does not count). A failed probe of a candidate
  does not erase history — that would be a conclusion without a control (A0); it only deprives the
  history of liveness, and the candidate goes into the cursor order until its history is
  overwritten (an answer of any probe, a run).
  - *Replacement in a check* (after D1 or Q2 in it): batches the size of the pool `H` apart; the
    limit of `k` batches is one per check, shared by step 2 and the replacement and by both parts of
    the order; the replacement polls only the batches that step 2 did not use up. The candidate that
    served as the control takes the first freed slot.
  - *Replacement search* is a separate round (§4.2), started by an empty slot at selection after the
    pause (W1) or by the right W5. It does not probe the pool nodes and does not wait for a control:
    the candidate that answered its own probe takes the slot. The slot of an unchecked node (§5 "A
    run without an answer") is not filled by the search and the search is not started because of it:
    such a slot is checked by the check. Batches the size of the pool `H` apart, no more than `k` per
    round; after a full cursor circle without an answer the pause grows (W2). Without candidates the
    search does not start; a search started while the run flag is busy probes nothing (during a run
    the run fills the slot) — in both cases there is no round (W1).
    A round without an answer leaves the slot empty (selection skips it); the next one — after the
    pause, the cursor is shared with the check.

  Only one executor writes slots at a time (the flag shared with the group run). The flag is taken
  only for writing a slot: the probes of a round do not hold it, and a scheduled or manual run is not
  skipped during a round. If at the moment of writing the flag is busy with a run, the round skips
  the write — the run fills the slot.
- **Filling during a run.** During any group run — scheduled, starting, after a network signal,
  manual test — a node from `C` that answered a probe immediately takes an empty slot or a slot
  whose node has no history. During a run the run itself fills the slot. The history of a batch of
  probes is written at the end of the batch (upstream `37fffa325`, sync
  [166](../051-UPSTREAM_MERGES/HISTORY.md#sync-166)): the slot of a node that did not answer in the
  same batch is not empty until its end, and the final layout or the filling by the next batch closes
  it. A node that answered a probe of the batch is considered alive by the filling in its slot at
  once, without waiting for the history write: its slot is not given to another node that answered
  in the same batch. This also applies to a node that took a slot in this batch and to a pool node
  without history that answered in it. The final layout
  of the run does not move a node from slot to slot: a node standing in a slot — including one that
  took it during this run — stays in its slot, and the layout fills only empty slots and slots
  without history, each by its index (I5). At `pool_tolerance > 0` a live slot changes its node only
  by the reservation of I5. A lazy scheduled and starting run (SPEC 019) goes until `|P| + r` live
  nodes, `r = max(⌈|P|/2⌉, 1)` — a reserve: the reserve nodes do not take slots and carry no
  traffic, their fresh history puts them first in the polling order of the replacement; with fewer
  live ones the run goes to the end of the list. Nodes that the run took out of quarantine (Q2, Q4)
  are always probed by the run, even with the pool and reserve filled.
  A scheduled run does not put into a slot a node struck off (D1) by this group during the run itself
  — neither by filling nor by the final layout: the layout gives such a slot to the next live node
  of the walk, and if there are no more live ones the slot is empty after the run. A node struck off
  earlier (in the previous interval) is an ordinary candidate: having answered a run probe, it may
  take an empty slot (the run removes the Q4 quarantine, the node answered). A slot in which, after
  a run (or after a D1 of another group erased the shared history of the leaf), a node without
  history stands is an empty slot: selection skips it, it is not in the check pool, it starts a
  replacement search and does not start a pool check (I9). The exception is the slot of an unchecked
  node (below, "A run without an answer"): selection skips it, but the filling during a run does not
  take it.
- **A run without an answer.** A batch of run probes in which no probe answered, while in the run
  nobody has answered (pool nodes, the next walk batch, nodes from quarantine; for a manual run and
  at `pool_tolerance > 0` — the whole list as one batch), is an observation without a control (A0):
  it does not tell a dead node from a down network. Such a batch does not erase history: history
  erased by its failed probes is returned, except for a node struck off (D1) in the meantime; history
  that another group of the core erased in the meantime (history is shared per core) is not
  returned. After the first answer of the run a control exists: a failed probe erases history as
  usual. A run in which nobody answered does not change the group state: neither the layout, nor the
  emptiness of slots, nor the count, nor `strikes(n)`, nor quarantine, K5 marks and K7 counters. The scheduled
  run removes them with its first answer (before filling by that answer), the manual one — in the
  layout; nodes that were in quarantine at the start are probed by the scheduled run even before the
  answer. If pool nodes did not answer in a batch without an answer, and later in the run another
  node answered, the scheduled run probes these pool nodes once more — now with a control: the one
  that answered stays in the slot (a break at the start of the run), the one that did not loses
  history, and its slot is filled as an empty one (a pool of one node, a pool that died entirely).
  The exception is the manual test (SPEC 019, owner's decisions 2026-11-26): it erases the history
  of those that did not answer even without a single answer, as upstream does, so that the interface
  shows them as an error; it does not change the layout, count or quarantine. If nobody answered in
  a manual test, the pool nodes whose history it erased are **unchecked** (except quarantined ones):
  there was no control, and they cannot be considered dead (A0). The slot of an unchecked node is not
  empty: selection bypasses it as a slot without history — traffic does not go into a node that did
  not answer; if there is nothing to bypass with (all slots are unchecked), selection, as with a
  pool without history, stays on its own slot. Neither the replacement search nor the filling during
  a run takes such a slot. It is checked by the first round after the test: an unchecked node at
  selection after the pause (W1) starts a pool check (§4.2), not a search, and the check judges the
  unchecked nodes together with the live ones: the one that answered gets history (D3) and stays in
  the slot, the one that did not answer with an answering control is struck off (D1), and its slot is
  filled by the replacement. A check without an answer (D5) does not remove the marks. A run with an
  answer removes the marks after it has probed the nodes with a control: the manual test and the run
  after a network change probe the whole list as one batch, the scheduled one probes the unchecked
  pool nodes once more after the first answer, like the nodes of a batch without an answer. The mark
  also goes away when the node got history again or left the slot. A second manual test in the same
  break keeps the marks. A run without an answer and a network change signal do not remove them. If
  in a manual test someone answered, there was a control: those that did not answer lose history
  without a mark, their slots are empty, as after any run with an answer. A run after a network
  change signal is under the general rule.
- **Outside self-healing:** a connection test, a latency measurement through the group (selecting a
  node for it starts nothing in the group, §4.2), the modes `least_test` and `failover`.

## 6. What must hold

Safety (under A0–A6):

- **I0.** Every conclusion about `Node`, `Site`, `Flaky` is obtained in one of four ways: a hard
  observation (D3, K1), a controlled comparison (D1), statistics against the median (Q2), a repeat of
  the observation with a demonstrably live node (K2 — only about `Site`, only a shift); Q4 relies on
  two D1 conclusions. A soft sign by itself causes only a retry, a liveness probe, a count (Q1), a
  write to the K2 memory and a temporary slot bypass (S1 after a failed probe, S2 at once).
- **I1 (a break without a signal).** `Net = down` over the whole observation interval ⇒ no
  strike-off, no shift, no quarantine, no count, no event. The conclusion from the rules: D1 has the
  control `ANSWER` in its premises, Q1 — an `ANSWER` through `n` after the sign, K1 — an explicit
  refusal (A2: `Net(b) = up`), K2 — an `ANSWER` between the attempts, Q2 — the Q1 count, events —
  only N3; none of these premises exists while the network is down. Every connection is retried once
  through another slot (first one without suspicion, §5) and fails.
- **I1′.** One network break of any length without a signal (under A6) ⇒ no strike-off, no count on
  exchanges started before its end (except an implicit refusal with `b − w < H`: one count, scenario
  31), and no more than one of the two K2 signs per key: `Y` in K2 proves the path on `[a1, a2]`, so
  both signs do not fit in one break. A false shift from a break is possible only for a key whose
  first sign was before the break with a node that answered after it.
- **I2.** `n` is struck off ⇒ there was an interval on which `n` did not answer while the control
  answered before and after.
- **I3.** `key` is shifted from `n` ⇒ there was an explicit refusal of `d` through `n` (K1) or two
  soft signs of the key on `n` with an `ANSWER` through `n` to another key between their starts and
  without an `ANSWER` to the key (K2). The K5 mark ⇒ `|P|` shifts in a row without a single answer to
  the key. A key that stands on the slot of its base key changes its slot together with it, with no
  refusal of its own (K6, I12).
- **I3′.** A candidate takes a slot only on the `ANSWER` of its own probe (replacement, filling
  during a run).
- **I4.** No observation with `a < E` takes part in conclusions.
- **I5.** One node takes no more than one slot; a live slot loses its node only by D1/Q2. A
  scheduled run with an answer removes from a slot the node that did not answer its probe (§6),
  including a node with a blocked probe address (scenario 22): by §1 such a slot is not live.
  The reservation for `pool_tolerance > 0`: in this mode the group keeps the fastest nodes in the
  pool with hysteresis, and a group run (scheduled or manual, SPEC 019) may change the node of a live
  slot if the node outside is faster by more than `pool_tolerance`; the keys of this slot go to the
  new node. Self-healing does not change a slot by speed.
- **I6.** The freeze is turned on only by the event N3 (a platform signal or a clock divergence).
- **I7.** The K2 memory is not a conclusion: it is written by K4, erased by K2 (N0, scheduled run,
  node leaving, an answer to the key, a shift, a move of the base key). Eviction from an overflowed table, a dropped proof of
  the path and a collision of cells of the memory of key answers lead only to a skipped shift, not
  to a false shift.
- **I8.** The cursor `c` changes only the polling of candidates (step 2 of the check, replacement,
  replacement search); a candidate's probe changes neither history nor slots except through D3, the
  D1 control and the replacement.
- **I9.** An empty slot does not start probes of pool nodes; a pool check is started only by a soft
  sign on a pool node (§4.2) or an unchecked node in a slot (§5 "A run without an answer"). A
  struck-off node does not stay in a slot, and a scheduled run during which it was struck off does
  not put it into a slot (§5).
- **I10.** The round pause does not grow until the cursor has passed a full circle since the last
  answer (W2), and is reset by nothing except the answer of a group probe and N3 (W3).
- **I11.** An unchecked node (a manual test without a single answer erased its history) loses its
  slot only by D1 of a check or by a failed probe of a run that had an answer (a control); the
  replacement search and the filling during a run do not take its slot, selection bypasses its slot
  (§5 "A run without an answer").
- **I12.** A base key changes its slot ⇒ a connection of one of its keys, shifted by K1 or K2
  from the slot of the base key or from the slot it took instead of an empty one, got an `ANSWER` through the node of the new slot (K6). A destination
  that answers through no node does not move a base key.
- **I13.** Between two events that zero the K7 counter a base key changes its slot no more than
  `|P|` times. A group whose keys have no base key has no K6 and K7: K1–K5 act for it as they did
  before these rules.

Liveness. `D` is the answer time of a probe of a live node (`≤ T`), `G` is the remainder of the round
pause (`≤ g`, W1).

- **L1.** `Node(n) = dead`, `Net = up`, traffic goes through `n`, the probe URL is reachable, there
  is a live node in the pool ⇒ `n` is struck off no later than `t0 + G + max(D, H) + T + D`, where
  `t0` is the end of a liveness probe without an answer, started by the first fast refusal (S1) or
  by a slow sign (S2: an open timeout, inspection of a hung exchange older than `H`); with a refusal
  to connect and with `LOCAL` — `t0 + G + 2D`. The slot bypass starts with S2 from the first sign,
  with S1 from `t0`, that is, one RTT to the node's server after the first refusal; before `t0` the
  retry saves the connections to the node. For a hung node this is ≈ 41 s (inspection at the 5th s,
  the liveness probe is silent until 20, the decisive probe from 25 to 40, the control after —
  `40 + d`); accepted by the owner: the bypass goes from the 5th second, connections do not go into
  the slot until the strike-off. At `g > 15` the liveness probe waits for the end of the pause (W4):
  `t0` moves by `G ≤ g` (up to 120 s at the cap), on a fast refusal there is no bypass before it,
  the retry saves the connections; the extraordinary round on the first byte (W5) starts a check
  only if the suspicion already stands.
  If there are no live nodes in the pool — plus `H·(j − 1) + D` at `j ≤ k`, where `j` is the number of
  the candidate batch from the cursor, the first with a live node; at `j > k` — up to
  `⌈j/k⌉ − 1` more checks without a verdict (D5), each `≤ k·H + T`, and a pause `T` between them,
  until the cursor has passed a full circle (W2). A check judges the whole pool, so reasons from one
  node do not postpone the verdict on another. The core queue (§4.7) adds to each batch a wait of no
  more than one turn of the queue (U2): with `w` waiting groups — up to `w − 1` foreign batches, each
  freeing places no later than `T`.
- **L1′ (empty slot).** The slot is empty, there is a live candidate in `C`, the probe URL is
  reachable through it ⇒ the slot is filled no later than the cursor reaches this candidate:
  `⌈i/(k·|P|)⌉` search rounds with a pause `T` (the step does not grow until a full circle), `i` is
  the place of the candidate from the cursor; a candidate with live history — in the first round. In
  a big group with a small pool this takes long — a limitation of §6.
- **L2.** `Site(d, n) = refuse` with a code ⇒ the key is shifted after the first explicit refusal
  (K1). A refusal without a code ⇒ the key is shifted by the second closing (K2), if between the
  attempts another key or a probe was answered through `n`. Silence of the destination ⇒ the key is
  shifted by the second wait that lived to `T_site` and was inspected (K2); a client that leaves
  before `T_site` gives `CANCEL` — no shift, the key stays on the node. Without an answer through
  `n` between the attempts there is no shift; the node goes into quarantine when such keys
  accumulate to the Q2 threshold.
- **L3.** The freeze is finite: `T` from the last N3 event; after it the first reason starts a check
  without residual pauses. Checks do not turn on the freeze, there is no "check → freeze" cycle. All
  probes of a group — checks, search, liveness — are in one count. Probes in one round, regardless of
  `|C|`: a check without an answer (D5) — `|P|·(k + 1)` (the pool and `k` batches); a check with a
  control and a replacement — `|P|·(k + 2) + ⌈|P|/(U − 1)⌉` (plus the decisive ones and one "control
  after" per part); a replacement search — `k·|P|`.

  Rounds at step `g` — no more than one per `g` after the end of the previous one, plus one
  extraordinary (W5, only at `g > 15`); liveness probes — no more than 4 per 15 s per group and none
  while the pause runs at `g > 15` (W4). Hence per minute with instant outcomes (the worst rate):
  - **base 15 s:** `4·(|P|(k + 2) + ⌈|P|/(U − 1)⌉) + 16`; without answers (the network is down)
    `4·|P|(k + 1) + 16`; with a pool of 3 — 68 and 52;
  - **cap 120 s** (only without answers, W3): per cycle `2·|P|(k + 1)` round probes and no more than
    4 liveness probes in the window outside the pause — with a pool of 3, 22 per 2 min, 11 per
    minute; without application traffic there is no extraordinary round — 13 per 2 min.

  With probes that are silent until `T`, a check lasts `2H + T` = 25 s and the rate is lower: on the
  base a cycle is 40 s — `13.5 + 12 ≈ 26` probes per minute with a pool of 3. A full cursor walk
  over 497 candidates — 83 rounds at the base pause, no less than 21 min, then the steps 30, 60,
  120 s.

  The core boundary (§4.7): with any number of groups, no more than `U` = 16 probes in flight. A
  probe that is silent until `T` = 15 s holds a place for the whole `T`, so with a down network
  without ICMP no more than `U·60/T` = 64 probes per minute for the whole core. With instant outcomes
  (`LOCAL`) the place is freed at once and the core boundary does not limit the rate: the rate is the
  sum of the group boundaries above.
- **L4.** Suspicion is finite: removed by S3, no later than `2T` from the last soft sign.
- **L5.** The pause is finite: no more than 120 s; the first answer of any group probe or N3 returns
  it to 15 s (W3), the first application byte gives a round at once (W5).

Boundedness of damage when axioms are violated:

- a false count — one per key while the key is among the last 16 counted keys of the node (§10): a
  key evicted from this ring may be counted again — on a node where more than 16 keys fail, the
  "one per key" boundary does not hold, only the share threshold holds; before a conclusion at least
  three counts, a share of 5 % and twice the median are needed;
- a false quarantine — until the scheduled run, the slot is taken by another node;
- a quarantine of Q2 that occurred on the count of a `SILENT` that is later removed by the answer of
  the same exchange (§2, Q1) is not cancelled: acknowledged damage, it holds until the scheduled run,
  the node's history is not erased;
- a false strike-off — the node returns as a candidate at the next replacement or scheduled run; the
  second within the interval of a scheduled run — quarantine until the run (Q4); a false strike-off
  after a fast network change without a signal (the break fit between the control before and after,
  a violation of A6; including Windows Modern Standby) is seen by all groups through the shared
  history; this limitation is accepted by the owner (§9, scenario 34): a one-off strike-off of a live
  node, it returns by itself, there is no protection;
- a false shift (K2) — the key goes to the neighboring slot, that is, to another address for the
  site; on a node with `Flaky = p` before the quarantine a share `≈ p²` of the keys whose traffic
  goes through the node is falsely shifted;
- a false freeze — `T` without conclusions and probes, only by N3; the open retry works;
- a false suspicion — a slot bypass until the answer of the liveness probe, no longer than `2T`; on a
  fast refusal of a live node there is no bypass.

Accepted limitations (without a fix, §9):

- a slow replacement search in a big group with a small pool: a batch of `k·|P|` per round, a group
  of 300 with five live ones, a pool of 3 — on the stand about 4 min on average, a full cursor
  circle about 12 min; huge groups are a config matter. The run reserve (§5) removes the case "there
  are live ones, but the run did not reach them": up to `r` live nodes outside the pool since the
  last run are polled first; the search stays slow when the reserve is struck off or empty;
- a nested `urltest` as a member: D1 of the outer group erases the shared history of the leaf that the
  inner one selected last. The inner rr group sees a node without history in a slot as an empty
  slot: selection skips it, a replacement search starts at selection after the pause, there is no pool
  check; an inner group of other modes acts by its own selection rules. The wave is one;
- before D1 the retry and the bypass take the next slot in the circle, and the neighbor carries a
  double share of traffic (with two dead in a row — triple);
- a scheduled run of SPEC 019 with a down network and silent probes may hold the run flag for a long
  time, and meanwhile the replacement search does not start and the replacement of a check does not
  write the slot — outside this document;
- a client that closed its side after a counted `SILENT` (later than `T_site`) does not remove the Q1
  count and the K2 record: "drops out of the accounting" in §2 refers to a closing before the counted
  `SILENT`; they are removed only by an `ANSWER` of the same exchange (§2, Q1);
- a network change without a platform signal (scenario 34) — a one-off strike-off of a live node, it
  returns by itself;
- false shifts on nodes where destinations are massively closed without a byte — the price `≈ p²` is
  higher (K2); stand 9 on a live subscription: three unconfirmed shifts of this kind, without a fix;
- a scheduled run of SPEC 019 replaces a pool node that did not answer its probe when another node
  answered in the same batch, including a live node whose path was down at the moment of the probe
  (stand 9: a relay stop during a run) — the layout of the run. A network break that hit the whole
  batch does not change the pool (a run without an answer, §5);
- a silent node among the first `|P|` nodes of the config delays the starting run up to `T` = 15 s:
  the starting pool is the first `|P|` nodes, the run first waits for the probes of the whole pool
  and only then goes by the walk, and all this time the group has no live slot (stand 10, 3a: 15 s of
  errors). A silent node in the walk does not delay the live ones: they take slots in seconds. The
  order of the starting run of SPEC 019, without a fix;
- a live but very slow or unstable node that does not answer within `T` = 15 s in about half of the
  probes is struck off by D1: in a check where both its probes were silent and the control before and
  after answered, it is indistinguishable from a dead one, and the conclusion is right by the rule
  (stands 9 and 10 on a live subscription). Then as with any strike-off: the node returns as a
  candidate by answering a probe, the second strike-off within the run interval is a Q4 quarantine.
  Accepted by the owner (§9).
- a node that blocks the probe address and passes other traffic is dead for the group (§1, scenario
  22), as upstream. A fast refusal of the probe with an answering control is D1 in the first check; a
  silent probe — the node holds while traffic gives `ANSWER` in the window of the check, and leaves
  by the scheduled run (the item on the run above). This is not a false strike-off: the node will not
  return as a candidate while the probe address through it is closed. Cured by a probe address that
  the nodes do not block. The owner's decision 2026-11-26;
- one long stop of a node may break several connections of different keys at once, and each is
  counted as a separate Q1 sign: on a small sample with a median of 0 this is a Q2 quarantine until
  the scheduled run (`impair` v2 stand, 4c: one 6 s stop — three signs out of 40 connections). The
  owner's decision 2026-11-26.

Chains. The K2 shift and the Q1 count come from the same signs independently: the count is once per
key (within the ring of 16 keys), the shift adds no count, so there is no chain "shift → count →
quarantine"; what remains is "count → quarantine" (scenario 30). A false strike-off resets the
counters and does not touch the keys: the keys are bound to the slot; the second one within the run
interval gives a Q4 quarantine until the run, there is no third strike-off in an interval. A false
freeze does not produce new events. The K5 mark requires `|P|` shifts in a row without a single
answer to the key.

## 7. Scenario checks

The "conclusion" column is the rule that fires; "correct" says whether the conclusion matches the hidden state.
`d` is the probe response time on a working network.

The stand that runs the sticky scenarios (39–44 among them) on real connections is
[lx-test/urltest-sticky](../../../lx-test/urltest-sticky/README.md).

| # | Hidden state | Observations | Conclusion | Correct |
|---|--------------|--------------|------------|---------|
| 1 | `n` killed (port closed), network up | connection: `FAIL_NODE` (refusal) → retry, liveness probe (S1, slot is not bypassed): refusal → bypass, check: both probes of `n` unanswered, control before and after: `ANSWER` | S1, D1 in `3d` | yes; before the liveness probe fails, the slot's connections go to the node for about 2 RTT, all rescued by retry |
| 2 | `n`: machine powered off | open: `LOCAL` "node unreachable" → retry, liveness probe (S1): `LOCAL` → bypass, check; without ICMP — an open in flight longer than `H` → bypass and probe immediately (S2); decisive probe of `n`: `LOCAL` or `SILENT` | D1 in `≈ 3d` on `LOCAL`, in `max(d, H) + T + d` from the start of the check on silence | yes |
| 3 | `n` hung (accepts, stays silent) | inspection: wait `> H` → S2, liveness probe silent for `T`; check as in 2 | S2, D1 | yes; the slot is bypassed from the inspection, striking out is L1 |
| 4 | network down without a platform signal | nobody in the group answered | D5: no verdict, no event; retries fail; probes `≤ 52` per minute at base (pool 3), after the cursor's full lap — steps up to 120 s (`С11`); for the core — the boundary of §4.7 | yes |
| 5 | network down, came back in the middle of a probe | control answers late; decisive probes started after it and answer | D3 | yes |
| 6 | slow network, `n` dead | control in 2–8 s, decisive probe of `n` silent | D1 in `max(D, H) + T + D` | yes |
| 7 | network down 20 s under load, came back | hangs on all nodes, then answers | S2, D5, then D3; `SILENT` and the Q1 count fail the half rule | yes |
| 8 | network down 20 s, traffic through one node | write at 0.5; `ANSWER` through the node at 20.3; client left at 22 | `CANCEL`; `SILENT` would have required waiting until 41.1 | yes |
| 9 | `Site(d, n) = refuse`, proxy reports with a code | `REFUSE_DST` explicit; liveness probe `ANSWER` | K1, S1 → D3 | yes |
| 10 | `Site(d, n) = refuse`, VLESS closes without a byte | `REFUSE_DST` implicit, `ANSWER` through `n` to another key, second connection of the key: closed again | K4 and memory, then K2: shift; Q1 counts once per key | yes; key shifted from the second connection |
| 11 | `n` died, its connections closed all at once | many implicit `REFUSE_DST`; `ANSWER` through `n` afterwards — none; D1 | no counts and no shifts, D1 erases the K2 memory | yes |
| 12 | `Site(d, n) = silent`, node loaded | wait lived to 15 s, `ANSWER` through `n` in the first half; second wait of the key — the same | `SILENT`: Q1 counts once per key; second `SILENT` — K2: shift | yes; shift from the second wait |
| 13 | same, node idle | inspection at 5 s → liveness probe: `ANSWER` at 5.3; inspection after 15 s; second wait of the key — the same | `SILENT`: count; second — K2; without inspections and probes — nothing | yes with inspections; without them there is no conclusion |
| 14 | site is slow (response in 6–14 s) | `ANSWER`; liveness probe clears the suspicion | nothing | yes |
| 15 | site would have answered in 10 s, client left at 8 s | `CANCEL` | nothing | yes |
| 16 | `Flaky(n) = 20 %` | `FAIL_NODE` with refusal + retry `ANSWER`, different keys; liveness probe answers — slot is not bypassed | Q1, Q2; K2 falsely shifts `≈ 4 %` of keys before quarantine | yes; the slot does not flap, sticky holds until quarantine |
| 17 | `n` breaks opens to only one `d`, the refusal is not marked as a destination refusal | `FAIL_NODE` + retry `ANSWER`, one key; traffic of other keys through `n` answers | Q1 once; K2: shift from the second open | yes: no quarantine; the key leaves the node |
| 18 | the whole pool on one downed server | pool probes silent; after `H` a candidate from `C`: `ANSWER`; control after | D1 for all pool nodes in one check | yes |
| 19 | pool of one node, node dead, the first candidates from the cursor dead | batches of `C` every `H`, no more than `k`; control — the first to answer, at `j > k` — in the next check; decisive probe after it | D5, then D1 | yes |
| 20 | pool of one node, network down | nobody in the group answered | D5 | yes |
| 21 | probe URL unavailable, network and nodes alive | no probe answered, application connections give `ANSWER` | D5: checks without verdict; after the full lap the pause grows to 120 s, the first byte does not reset it but gives one out-of-turn round (`С13`); retries, suspicion, K1, K2, Q1 work | yes |
| 22 | probe URL unavailable only through `n` (the node blocks the probe address), traffic to other sites through `n` goes | probes of `n` without `ANSWER`, control answers. Fast probe refusal (reset) — the check takes milliseconds, a traffic `ANSWER` with start `≥ x` does not fall into it; probe silent up to `T` — it falls in, as long as connections often start through `n` | fast refusal — D1 in the first check; silence — D1 does not fire while traffic gives `ANSWER` in the window, without traffic — D1; the check is started only by a soft sign on `n`, without signs `n` leaves by the scheduled run (§6); not returned as a candidate until a probe through it answers (I3′) | yes: the probe address determines node liveness (§1), as in upstream; owner's decision 2026-11-26 |
| 23 | device sleep without a signal (macOS, Linux) | clock discrepancy | N3 | yes |
| 24 | `n` refuses UDP ASSOCIATE | UDP open: `FAIL_NODE` | retry, liveness probe (S1): answers, no bypass | yes |
| 25 | refusal of an intermediate `detour` on the way to the server of `n` | refusal with a code, set by a non-leaf | `FAIL_NODE`: retry, S1; Q1 counts; K2 on the second | yes: a node behind an unreliable `detour` is an unreliable slot (`П`) |
| 26 | `direct` leaf has no local route | `LOCAL` | retry; no probe (the leaf goes to `d` itself); no conclusions | yes |
| 27 | cold start, the initial pool is dead | run: a node from `C` answers; the check found a control meanwhile | filling during a run: the run itself fills the slot, the check's replacement waits for its end | yes |
| 28 | `n` died and came back between control before and after (violation of A6) | probes of `n` without answer, control answers | D1 | no: a live node struck out; damage per §6 |
| 29 | site answers in 20 s, client waits | `SILENT` at inspection after 15 s, then `ANSWER` | count set and removed; K2 memory erased by the answer; if Q2 quarantine fell on this count, it stays until the scheduled run | yes for the count and memory; quarantine is accepted damage (§6) |
| 30 | node process restarted within seconds, `q` connections of different keys waiting for the first byte closed | `q` implicit refusals, then `ANSWER` through `n` | Q1: `q` counts; at `q ≥ 3` and a share above the thresholds — Q2 | no: false quarantine until the scheduled run; accepted price — the implicit refusal stays in the count (§9, rejected) |
| 31 | network break shorter than `H` with connections reset | implicit refusal at `b − w < H`, then `ANSWER` through `n` | Q1: count (short break without a code) | no: false count, once per key |
| 32 | server `n` refuses everything with a code (exit broken, subscription expired) | explicit refusals on many keys; liveness probe of `n`: refusal | K1 shifts keys; S1 → check → D1 | yes |
| 33 | `n` killed, 100 parallel connections at once | `≈ 100/|P|` chosen on `n` before the first refusal, all: refusal → retry; one liveness probe: refusal | S1, D1 | yes; no lost connections, the price is one RTT for each of `≈ 33` |
| 34 | fast network change without a signal: the break fit between control before and after | probes of `n` without answer, control answers | D1 | no: a live node struck out (violation of A6); history is shared — all groups see it; the limitation is accepted by the owner (§6, §9), it returns as a candidate on its own |
| 35 | SOCKS leaf answers `code=1` (general failure) | open: refusal `code=1` | `FAIL_NODE`: retry, S1, Q1; no K1 shift | yes: cause not named, key stays in place |
| 36 | client closed its side before the first byte from the node and left | client read end, no first byte | `CANCEL`: no `SILENT`, no Q1, no K2, no bypass | yes; a legitimate half-close loses the sign — the safe side |
| 37 | node of group A goes via `detour` through rr-group B, network is down | open via A → B: refusal | retry only in A (outer), B does not retry on the context mark; 2 opens per connection, not 4 | yes |
| 38 | network is down, user starts a manual test; network returns, pool nodes alive (variant: one pool node died) | manual test: not a single answer, pool history erased; selection after a pause | pool nodes unverified: the replacement search does not take their slots, selection starts a check; pool probes answer — D3, the pool is as before (variant: control answers, decisive probe and "control after" — D1 only for the dead one, its slot is filled by a replacement) | yes: without a control there are no conclusions (A0), live slots do not lose nodes (I5, I11) |
| 39 | `base_domain`; host `d1` of a site is refused through `n1` and served through `n2`, the other hosts are served everywhere | `d1` through `n1`: explicit refusal; the retry through `n2`: `ANSWER` | K1: `key(d1)` is shifted; K6: the base key moves to the slot of `n2`, the records of its keys are erased | yes: the whole site is on a node that serves `d1` |
| 40 | `base_domain`; host `d0` is refused through every node, the other hosts are served everywhere | `d0`: an explicit refusal on each slot in turn, no `ANSWER`; the other hosts: `ANSWER` on the slot of the base key | K1 `\|P\|` times, K5: the mark, `key(d0)` is back on the slot of the base key; K6 does not fire: the answering keys have no shift, the shifted one has no answer | yes: the site does not move (I12) |
| 41 | `base_domain`, pool `n1 n2 n3`; `d1` is served only through `n1`, `d2` is refused through `n1` and served through `n2`, `n3` | `d2` refused on `n1`, `ANSWER` on `n2`; `d1` refused on `n2`, on `n3`, `ANSWER` on `n1`; `d2` refused on `n1`, `ANSWER` on `n2` | K6 three times: to `n2`, to `n1`, to `n2`; K7: the base key stops on `n2`; then `d1` alone by K1 to `n1`, its `ANSWER` there moves nothing | yes: no node serves both; the price is `\|P\|` node changes of the site after each event that zeroes K7 (I13) |
| 42 | `base_domain`; `d2` has a shift of its own, the base key moves by K6 after an `ANSWER` to `d1` | — | K6 erases the record of `d2`: `d2` stands on the new slot of the base key | accepted (owner, 2026-12-20): if `d2` is refused there, K1 shifts it again, and its `ANSWER` moves the base key within K7 |
| 43 | `base_domain`; host `d1` through `n1`: the leaf closes the stream without a byte (VLESS), through `n2` served | first close: implicit `REFUSE_DST`; an `ANSWER` through `n1` to another key; second close; the next connection of `d1`, on `n2`: `ANSWER` | K4 and memory; K2: `key(d1)` is shifted; K6 on the `ANSWER`: the base key moves to the slot of `n2` | yes; the site moves on the third connection of the host: a close without a byte has no retry |
| 44 | `base_domain`, pool of one slot; pool of two slots with hosts that need different nodes | one slot: there is no other slot to answer from; two slots: `d1` moves the site to `n2`, `d2` moves it back to `n1` | one slot: K6 never fires; two slots: K6 twice, K7: the base key stops on `n1` | yes: the number of moves is bounded by `\|P\|` for any pool size (I13) |

Traces of the input scenarios. Time is in seconds from the start.

| # | Trace | Outcome |
|---|-------|---------|
| `С1` | Pool 3, `C` empty, `Net = down` on `[0, 20]`, no signal. 5 — inspection: waits older than `H` → S2 on all (nothing to bypass to), liveness probes; 20 — liveness probes unanswered → check. **Outage lasts until the end of its probes:** nobody answered → D5, no event; the next check is in `T`, and `C` is empty, the lap is complete at once — step 30 s (W2). **Return at 15, liveness probes answered at 16.3:** D3 for all, no check; a connection with `w = 1`: `SILENT` would require an inspection at `t ≥ 32.6`, by which time it got an answer by retransmission (26.6) or the client left (`CANCEL`); an open `[3, 18]` with a timeout, the retry answered: `Live` requires an answer in the group before 10 — no count. **Outage of 8 s:** liveness probes answer at 8.3 → D3. **Outage of 40 s:** checks without a verdict with the pause by steps 15, 30 s; liveness probes at `g > 15` wait for the end of the pause (W4); after the return the first probe answers → D3 and `g = 15` | no striking out, no shift, no count, no freeze; no residual bans |
| `С2` | As `С1`, traffic through one node. The check polls the whole pool: on an outage until the end of the probes — D5; on an earlier return — D3. An abandoned wait — `CANCEL`. A shift on silence — only K2, and a break gives it no more than one sign (I1′). The traces "break `[w, r)`, answer through the node at `r + d`, wait up to `t < 2r − w`" and "black hole, liveness probe answered at `r + d`, wait up to `t`" coincide in observations — the half rule is the boundary of distinguishability, so K2 takes only `SILENT` per §2 | no false shift from a single break |
| `С3` | 60 nodes, pool 4, probe answers 2–8 s. Node killed: `FAIL_NODE` → retry, liveness probe (slot is not bypassed): refusal → bypass, check: control in 2–8 s, both probes of `n` with refusal, control after → D1 in `≤ 3D`. Node hung: inspection at 5 s → bypass, liveness probe silent until 20; check: control at 22–28, decisive probe of `n` from 25–28 (not earlier than `H` after the first, §4.2) until 40–43, control after → D1 by 42–51. Replacement: batches of 4 every 5 s from the cursor, no more than `k = 2`; a live candidate in the `j`-th batch → `5·(j − 1) + D` at `j ≤ 2`, otherwise — by the next attempt | struck out and replaced; the killed slot is bypassed after the liveness probe fails (before it — retry), the hung one — from the first inspection; connections that went into the hung node before the inspection are lost; no freeze |
| `С4` | The whole pool on a downed server. Connection refusal: pool probes end at once, the `C` batch starts at once, control at `d`; decisive probes and control after → D1 for all in `≈ 3d`. Machine powered off: the `C` batch at `x + 5`, control at `x + 5 + d`, decisive probes until `x + 20 + d` → D1 for all. Pool of one node — the same. If `k` batches of candidates from the cursor are dead too — D5, the next check continues the cursor | striking out and replacement in one check, if a live candidate is in the first `k` batches; otherwise in `⌈j/k⌉` checks; no freeze |
| `С5` | Explicit refusal: K1 at once, other keys stay in place, one count per key for the node, liveness probe. Close without a byte: the first — memory, the second, after an answer through the node to another key — K2, shift; count once per key. Black hole: `SILENT` only for a wait that lived to 15 s and was inspected; two such waits with an answer through the node between them — K2, shift; a client leaving earlier than 15 s leaves nothing | matches the expectation for explicit refusal and close without a byte; a black hole with a client leaving earlier than 15 s stays on the node until the node goes to quarantine |
| `С6` | Answer in 6, 10 s: `ANSWER`. Answer in 20 s: `SILENT` at inspection, then `ANSWER` — count removed, K2 memory erased. Long-poll without encryption: `SILENT` after 15 s, count once per key, removed by an answer; K2 shift, if the second wait passed 15 s earlier than the first got an answer — an arriving `ANSWER` returns the shift while the current shift is the same. Client half-closed before the first byte and waits: `CANCEL` (§2) — no `SILENT`, no count, no K2 memory, no bypass; the answer, if it comes, is an ordinary `ANSWER`. Leaving at 8 s with an answer at 10 s: `CANCEL` | no shifts and no counts where the answer came before 15 s; a false shift is possible for long-poll without encryption and for a site answering later than 15 s, the answer returns it |
| `С7` | A (20 % of opens): fast refusals, liveness probe answers — slot is not bypassed; Q1 by keys, Q2 on the 3rd refusal at `≥ 8` connections; K2 falsely shifts `≈ 4 %` of keys before quarantine. B: Q1 once, K2 — shift from the second open, no quarantine. C (`detour` refusal): `FAIL_NODE`, Q1 counts; quarantine, if the share of C refusals is twice the pool median | A in quarantine; B — key shifted, node stays; C — in quarantine at a share above the thresholds, as expected (`П`) |
| `С8` | Probe URL unavailable: checks without verdict (D5), `≤ |P|·(k + 1)` probes each; after the cursor's full lap the pause grows to 120 s; the application's first bytes do not reset it (`С13`); no freeze. Then a node died: `FAIL_NODE` → retry; liveness probe (at `g > 15` — after the pause, W4) without answer → bypass for `2T`, resumed by the next refusal; check — D5 | retries work, a dead node is bypassed, no replacement; the way out is the first answer of any probe |
| `С9` | Sleep for 10 min without a signal: the first outcome after waking → clock discrepancy → N3, `E = now + T`. Network change with a signal: N3. Clock change: N3, one false freeze | exchanges with `a < E` do not take part; an open refusal during a freeze is rescued by a retry; one freeze per event |
| `С10` | Node alive 30 s, dead 20 s. Dead phase: `FAIL_NODE` → retry, liveness probe. On connection refusal — probe refusal, bypass, D1 in `3D`: the node leaves the slot, `strikes = 1`; the slot is taken by a candidate or, if there is none, the slot is empty and the replacement search tries this node too — in the live phase it answers and takes the slot. The next dead phase before the scheduled run — the second D1 → Q4: the node is not a candidate until the run. On a hang (S2, immediate bypass) the phase is shorter than `H + T + H + T` — the decisive probe answers, D3, the phase's refusals go to Q1 → Q2. K2 does not fire in the dead phase — there is no answer through the node between attempts | no more than two strikings out per scheduled-run interval, then quarantine Q4 until the run; on a hang — quarantine Q2; keys stay on the slot |
| `С11` | The network is down without a signal, probes end instantly (`LOCAL`), traffic goes. Group 8, pool 3, `|C|` = 5. 0 — sign → liveness probe without answer → check: pool 3 + candidates 5 (`k = 2`, the cursor went over all 5 — `lap`) → D5, `g = 30`. Liveness probes wait out the pause (W4), no first bytes — no out-of-turn round. ≈ 30 — sign → liveness probe → check → D5, `g = 60`; then 120 and further 120. Rate: base — 8 round probes + up to 4 liveness; at the ceiling ≤ 12 probes per 2 min. Group 500, pool 3: at base 83 checks (≈ 21 min, 52 probes per minute) until the cursor has gone a lap; then steps. Network returned: the first liveness probe after the pause answers → W3, `g = 15` | the rate falls by steps only after the full lap; the return takes up to `g` (≤ 120 s) plus one probe |
| `С12` | Pool 3 dead (machines off, probes silent), group 300, a live candidate at the 290th place from the cursor. Slots are not empty (without a control there is no D1) — checks on suspicion work: in each the pool is silent, `k` batches of 3 candidates, D5; the lap is not complete — `g = 15`. After ≈ 49 checks the candidate answers: control, D1 for all three, replacement — the candidate into a slot; two slots empty → replacement search with the base pause (the answer reset `o`) | the search does not slow down until the full lap; the price is the lap time: ≈ 12 min with instant refusals, longer with silent ones; limitation of §6 |
| `С13` | Probe URL unavailable, network and nodes alive, traffic goes, pool 3, `|C|` = 5. Checks — D5; after the first (`lap`) `g` grows to 120. The application's first byte in the pause: one out-of-turn check, if the suspicion remains (D4), otherwise nothing; unanswered — the step and the end of the pause are as before; a second first byte in the same pause gives no round | the pause holds; in 2 min ≤ 2 rounds of 8 probes and ≤ 4 liveness probes; the answer of any probe returns 15 s |
| `С14` | Platform signal every 16 s, network down. Each signal: freeze `T`, `g = 15`, pause lifted; between freezes 1 s — no more than one round | no more than one round per signal period — no higher than the base rate; the step does not grow while the signal flickers; after the last signal — W2 (`o` is not touched by the signal: with the lap complete the very first D5 gives 30 s) |
| `С15` | Pool = the whole group, 3 nodes, node A killed: D1 → slot empty, A is the only candidate (`|C|` = 1). Search: one probe of A, refusal → lap complete → `g` 30, 60, 120. Pool nodes are not probed. First bytes through B, C → one out-of-turn search per pause. Scheduled run: B, C answer → `g = 15`, steps start over. A came back → answers the search, takes the slot; died again before the run — Q4 | no pool probes; at the ceiling ≤ 2 probes per 2 min; per run interval of 3 min — about 10 probes |
| `С16` | 5 groups, network down without a signal. Probes silent (no ICMP): per group at base ≈ 26 per minute each, 130 together; the core queue holds ≤ 16 in flight, each probe occupies a place for `T` — ≤ 64 per minute per core; group rounds are longer, pauses start later. `LOCAL` probes instantly: the core boundary does not hold, the rate is the sum of the group ones, at base ≤ 5 · 52, then steps | the total rate is limited by the core boundary with silent probes and by group pauses with instant ones |
| `С17` | Group A: pool 50 on a dead server, probes silent; group B: pool 3, needs a check. A places its first probes in parts of 16, the first part in flight, no places. B waits; after `T` the part of A ended, places are free; in round-robin (U2) the next is the batch of B, then the second part of A | B waits no longer than one turn of the queue — here ≤ `T` = 15 s; A does not take all places in a row |

Outcomes changed relative to the previous edition: 2 (fast `LOCAL`, D1 accepts a decisive probe
with `LOCAL`), 4 and 20 (no event), 10, 12, 13, 17 (K2 shift), 16 and `С7`-A (slot does not flap, false
shifts `≈ p²`), 21 and `С8` (no blindness, checks without verdict), 25 and `С7`-C (`detour` count — expected),
`С1`–`С4` (no freeze), `С5`, `С6`; new — 32, 33, 34.
Round 9: 2, 3, 6, `С3` (decisive probe not earlier than `H` after the first), 4, 21, `С1`, `С8` (growing pause),
27 (during a run the run fills the slot), `С6` (half-close — `CANCEL`), `С10` (Q4); new — 35–37,
`С11`–`С17`.

## 8. What to check in the code against this document

The rules of §4 differ from the code; below is what to bring into line and what to establish.

1. **Shift on soft signs (A0, K2, K4).** The code shifts a key on a close without a byte, on an open
   refusal and on an abandoned wait after a "live" verdict. By this document a shift is caused by an
   explicit refusal (K1) and by the second soft sign of a key on a node when an `ANSWER` came
   through the node to another key between the attempts (K2), with fixed-size memory and its
   erasure; `CANCEL` and `LOCAL` do not go into K2; a cancelled `SILENT` returns the shift.
2. **`SILENT` (§2).** The threshold is `T_site`, the client leaving is `CANCEL`; there are no 5 s and
   30 s limits. Applied at slot inspection and at a probe answer; the count is cancelled by an
   arriving answer.
3. **Outcome classes (§2).** `LOCAL`: "network unreachable", "network node unreachable", interface and
   binding errors — no conclusions. A transport session error of the node (mux, QUIC) is a refusal of
   the slot's route (`FAIL_NODE` on open, like a close without a byte after it), not `LOCAL`. An
   explicit refusal at a leaf that goes to the site itself is only a connection refusal and a reset.
   Establish whether the code distinguishes an explicit refusal by destination `d` from a refusal by the
   next link of the route (`detour`): the action depends on it — a key shift (K1) or `FAIL_NODE`.
   A close by the group itself is `CANCEL`, not an implicit refusal.
4. **Protocols with a destination refusal on open.** SSH (channel open refusal), hysteria2 (response
   with an error to a stream request): if the code sees the reason, it is an explicit `REFUSE_DST` (K1),
   not `FAIL_NODE`. The earlier the protocol gives the code, the earlier the shift: K1 from the first
   refusal, K2 — from the second.
5. **Check (§4.2).** Poll the whole pool; poll the candidates from the cursor, no more than `k` batches
   per check, the cursor is kept between checks; no answer — D5: no verdict and no freeze; the
   decisive probe after the control answers, `LOCAL` of the decisive probe is a premise of D1; control
   after. Remove: the neighbor and the "third", the second lap, the fast-answer criterion
   (`≤ 1 s and ≤ T/4`), the "own network" verdict and the freeze on probe silence.
6. **N2 and N4 removed.** "Network returned" by hangs on two nodes and the freeze on a local error
   must not remain in the code.
7. **Half rule.** `SILENT`, the implicit-refusal count at `b − w ≥ H` and the open-timeout count
   require `Live`. The wait for "after" evidence is `2T`, not 60 s.
8. **S1–S3.** A fast refusal (active `FAIL_NODE`, `LOCAL` on an open to the proxy node's address,
   explicit refusal) — liveness probe without a bypass, bypass and check — after its failure. A slow
   sign — liveness probe and immediate bypass. The term is `2T`; the end of a hung exchange does not
   clear the suspicion; the scheduled run clears it.
9. **K5.** The lap count is zeroed by an answer to a key; a marked key keeps the retry on `FAIL_NODE`.
10. **Blind group removed.** Now, by description, it is "own network" and a freeze on the lap. Silence
    of all probes is D5; the freeze is turned on only by N3.
11. **N0.** `E` is the end of the freeze; exchanges started in the freeze do not take part. An open
    retry in the freeze exists, it does not change the group state. The clock check is on every
    outcome, with re-setting of the basis.
12. **D1 and the race with an answer.** An `ANSWER` through `n` that arrived after the striking out does
    not cancel the verdict. Check that the premise "no `ANSWER` with start `≥ x`" is read at the moment
    of the verdict.
13. **I5 on filling during a run.** Residual race: a candidate takes the slot of a node whose probe is
    still in flight; with R7 (item 22) a replacement by control is added to the run — one slot
    executor. Stand 9: the final layout of a lazy run was built from the slots taken before its
    probes and moved a node that came up during the run into the reserve, giving its slot to another
    (the log "takes the dead slot" diverged from the slots) — the layout is built from the slots at the
    end of the run (§5). After sync 166 the history of a batch is written at its end, and filling that
    judged a slot only by the recorded history gave the slot of a node that answered in the same
    batch to the next one that answered (emulator, 2026-12-08: node outside the pool for 29 s with a
    live answer) — filling takes into account the answers of the current batch (§5).
14. **Half-close and client leaving (§2, R5).** A read end on the client side (EOF, close of the
    incoming side) before the first byte from the node is `CANCEL`: the exchange leaves the `SILENT`
    accounting, the Q1 count, the K2 memory and the S2 bypass. It was not recognized on the stand for
    HTTP CONNECT and SOCKS5. Under mux and in a chain the wrapper may not learn about the end of the
    client stream — establish and close.
15. **Explicit refusal and liveness probe (A2, K1).** An explicit refusal never serves as evidence of
    the path (clearing suspicion, `Live`, premises of Q1 and K2); K1 starts a liveness probe.
16. **R1 — empty slot.** D1 removes the node from the slot at once, even without a replacement (on the
    stand the node stayed and was struck out again; `rrHealCheck` assembles the pool from all
    non-empty slots). An empty slot and the slot of a quarantined node without a replacement start
    only the replacement search — probes of candidates, without pool probes and without a control
    (`rrPoolLook`, `rrRefill`); a pool check — only a soft sign on a pool node (I9).
17. **R2 — round pause (§4.6, W1–W5).** One state per group: step `g`, the cursor's count `o` since the
    last answer and `lap`, right `xr`. Growth — only after a round without an answer at `lap`; reset —
    the answer of any probe of the group (including scheduled and manual runs) and N3; the first byte
    does not reset but gives one out-of-turn round per pause; liveness probes at `g > 15` wait for the
    end of the pause; retry and bypass do not depend on the pause. `o` is the set of distinct
    candidates polled since the last answer, including those first by live history: without them (the
    earlier wording) on stand 9 the step on a silent network grew one round later — the first round
    polled candidates with the history of the initial run, and the lap was not counted. An
    out-of-turn round is given only by a connection chosen in the pause (W5): a selection that started
    the search gave a second probe of the same candidates in the same second.
18. **R3 — decisive probe and core queue (§4.2, §4.7).** The decisive probe is not sent to a node that
    answered or whose first probe has been in flight less than `H`; "control after" is one per part of
    the decisive probes. A queue per core instance with ceiling `U` = 16, whole batches, round-robin
    between groups (U2), one probe per node in flight taking the lower bounds of the rules into account
    (U3; deduplication key — node and probe URL); the scheduled run is outside the queue. Replacement
    and search probes are in the group's common count. The L3 formulas are a requirement on the code:
    per minute at base no more than `4·(|P|(k + 2) + ⌈|P|/(U − 1)⌉) + 16` (68 at pool 3), without
    answers `4·|P|(k + 1) + 16` (52), at the 120 s ceiling — `2·|P|(k + 1)` round probes and ≤ 4
    liveness probes per cycle; per core — ≤ 16 in flight. Stand 8 measured 76 and 72 against 52 by the
    formula — replacement probes went past the budget; repeat the measurement after the fixes.
19. **R4 — Q4.** The counter `strikes(n)` of D1 strikings out since the last scheduled run; the second
    D1 is the Q2 quarantine status until the run, with the same exit, small-pool protection and
    behavior on a signal. Check that the scheduled run probes quarantined nodes also under the lazy
    checks of SPEC 019; if not, it is a bug, fix it.
20. **R5 — classes.** SOCKS `code=1` is `FAIL_NODE`, not `REFUSE_DST` (`protocol/socks/destination_refused_lx.go`).
    The client leaving is item 14.
21. **R6 — nested rr-groups.** Retry only in the outer rr-group of the chain of one open (mark in the
    context); the inner one does not retry when the mark is set. The log line of a failed retry is Debug,
    not Error. `onPoolLook` (`urltest_balance_lx.go`) exits on a foreign probe or a measurement through
    a group (`rrUnwatched(ctx)`), like `rrOnPick`.
22. **R7 — cold start.** The control candidate of a check takes a freed slot during the initial run too
    (on the stand the replacement was skipped by the run flag, the slot was filled by the run 12 s
    later). If the fix is not simple — leave the code and replace in §5 the last sentence of "Filling
    during a run" with "during a run the run itself fills the slot".
23. **R8 — filling and freeze leftovers.** Filling an empty slot happens on any run of the group,
    including a manual test (§5). Remove the leftovers of the old freeze: the `frozen` comment in
    `daemon/started_service.proto` ("own network down", "frozenSeconds 0 for the duration of a run") and
    the unreachable branch "until the network change run ends" in `cmd_api_group_pool_lx.go`.

24. **Review 9 (2026-11-25).** The live history of a candidate is by the time of the node's last failed
    probe, the history of a candidate is not erased by a failed probe (§5). The R6 context mark is not set when
    the chosen member is a nested `urltest` (§5). The run flag is only on the slot write, a manual test and
    a run tick during a round are not skipped (§5). A round without probes and a search with the flag
    taken — without a pause and without growth of the step; a search without candidates is not started (W1,
    §5). The decisive probe does not wait for its own first probe (U3), D1 of a hung node is by L1 (≈ 41 s). A
    run does not return a struck-out node; a slot with a node without history is empty (§5). A flight with no
    waiters is removed from the queue at once, a cancelled probe is not an outcome (U3). The clock is checked
    by every group that took the outcome (N3). Candidate batches at a pool larger than `U`: the first probe
    that got a place after the start of a candidate batch does not decrease the rest of that batch.
25. **Unverified nodes (SPEC 019, 2026-11-26).** The mark is set only by a manual-test batch without an
    answer, on the pool nodes whose history it erased; the set only grows. A slot with a mark is not empty for
    search, replacement and filling during a run and is not excluded from the check; selection and retry bypass it
    for lack of history. The mark is removed by the node's answer (history), leaving the slot, D1, a run with an answer
    after probes with a control (the scheduled one — after a repeated probe of the pool nodes).
26. **Overall conformance.** For every place in the code that erases history, writes a slot, shifts a
    key, changes a counter, writes K2 memory, moves the cursor, changes the pause step or turns on a freeze,
    name the rule of §4 and the path by I0. A place without a rule is either a bug or a gap in this document.
27. **Base key (K6, K7; 2026-12-20).** The record of a base key appears only when an element took its
    value from `base_domain`. K6 fires only for a key with a shift of its own and without the K5 mark, on
    an `ANSWER` with `a ≥ E` through a node that holds a slot other than the slot of the base key; the
    answer of a retry counts. A move erases the shifts, K5 counters, K5 marks and K2 memory of all keys of
    the base key. The K7 counter is not reset by an `ANSWER` and is zeroed by the events that remove the K5
    mark; a stopped base key keeps its slot. Without a base key the slots and the shifts are those of the earlier code; two
    things differ, for every list: the table holds 8000 records instead of 1024, and a refusal of a
    connection picked by an outdated shift creates no empty record any more. The slot of a moved base key
    is empty ⇒ its keys without a shift of their own spread by the hash, all to one live slot; a key with a
    shift of its own takes the next live slot going round.

## 9. Owner's decisions

Accepted and not a variant: retry on a soft sign (§5); the client leaving is `CANCEL`;
`T_site = T`; shift on the second soft sign with a provably live node (K2); retry on
`FAIL_NODE` for a key with the K5 mark; bypass of a slot on a fast refusal — only after a failed liveness
probe, on a slow sign — at once (S1, S2); a slot is evaluated as a route (`П`); an open retry
in the freeze is allowed, the freeze ban applies only to conclusions and writes of group state (N0,
2026-11-25).

Round 9 (2026-11-25), from stand 8 and the storm audit:

- R1 — a struck-out node leaves the slot at once; an empty slot starts only the replacement search, a pool
  check — only a soft sign on a pool node (D1, §4.2, §5, I9);
- R2 — a single growing group pause 15 → 30 → 60 → 120 s, growth only after the cursor's full lap
  without an answer, the first byte gives one out-of-turn round, not a reset (§4.6);
- R3 — the decisive probe not to a node that answered or whose first probe has been in flight less than `H`; a ceiling of 16
  probes in flight common per core instance, with round-robin between groups and one probe per node;
  pauses, quarantine and count — per group; the scheduled run is outside the ceiling (§4.2, §4.7, L3);
- R4 — the second striking out per scheduled-run interval is quarantine (Q4);
- R5 — SOCKS `code=1` is `FAIL_NODE`; the client's read end before the first byte is `CANCEL` (§2);
- R6 — retry only in the outer rr-group of the chain; the log of a failed retry is Debug; a measurement through
  a group starts nothing in it (§5, §4.2);
- R7 — during a run the run itself fills the slot (§5): a check's replacement written during a
  run would be overwritten by its plan at the end, the fix is not simple;
- R8 — filling on any run of the group (§5); limitations without a fix — §6, including a network change
  without a platform signal (scenario 34, Windows Modern Standby): a one-time striking out of a live node,
  it returns on its own, we do not build protection;
- R10 (2026-11-25) — reserve of the lazy run: the run goes until `|P| + r` live, `r = max(⌈|P|/2⌉, 1)`;
  the reserve does not take a slot, fresh history makes it first in the replacement search; the run probes the nodes
  it took out of quarantine, always (§5, §8 item 19);
- the search batch of candidates is not enlarged at an empty slot: a group of hundreds of nodes with a few
  live is an extreme case, we do not plan for it (slow search is a limitation of §6).

Stand 10 and stand `impair` (2026-11-25):

- `Р1` — a run without an answer changes nothing: a batch without an answer does not erase history before the first answer of the run,
  a run without an answer does not touch the layout, slot emptiness, count, `strikes(n)` and quarantine;
  the scheduled run removes quarantine and marks with the first answer, pool nodes from a batch without an
  answer are probed once more after an answer (§5, Q4);
- `Ж` — a run does not put into a slot a node struck out during that run; one struck out earlier and
  answering the run is an ordinary candidate (§5, I9);
- `З` — the run's layout, choosing a node for an empty slot, skips those struck out during the run and
  takes the next live one; a slot whose node has history at the moment of layout stays with it (§5, I5);
- `Е` — a silent node among the first `|P|` nodes of the config delays the initial run up to 15 s —
  a limitation without a fix (§6);
- `М` — a live node that does not answer in about half of probes within `T` = 15 s is struck out by D1
  (stands 9 and 10: nodes answering in 8–14 s) — by the rule, a limitation without a fix (§6); owner:
  "looks normal".

Stand `impair` v2 (2026-11-26):

- the probe address determines node liveness, as in upstream: a node that does not pass the probe address is dead,
  even if other traffic goes through it; a fast probe refusal — D1 in the first check, a silent probe — leaves
  by the scheduled run; cured by choosing the probe address (§1, §6, scenario 22). Owner: "not a bug, but a
  feature, it is meant that way";
- one node stop — several Q1 signs and a possible Q2 quarantine on a small sample, quarantine
  until the scheduled run — it is meant that way (§6, §10).

Review 9 (2026-11-25):

- the live history of a candidate is that recorded after the last failed self-healing probe of that
  node; a failed candidate probe does not erase history (a conclusion without a control), candidates with live
  history go first, the rest — by the cursor (§5);
- R6: the outer group does not set the mark "the outer one retries" if the chosen member is a nested
  `urltest`; in a chain exactly one group retries (§5);
- the run flag is taken by search and replacement only for the slot write, not for the whole round (§5);
- a round that started no probes, and a search started with the flag taken, do not start a pause and
  do not change the step (W1);
- the contradiction of U3 and step 3: the node's own first probe of the same group is excluded from the U3 deduplication,
  the decisive one starts at `x + H` by step 3; L1 ≈ 41 s (§4.2, §4.7);
- the scheduled run does not put into a slot a node struck out by the group during that run (refined from
  stand 10, `Ж`); a slot with a node without history is an empty slot, replacement search (§5, §6);
- a flight with no waiters is removed from the queue at once; a cancelled probe is not counted as "no answer"
  (U3, D1);
- a client that closed its side after a counted `SILENT` is a limitation without a fix (§6); moving the
  R10 bypass out of the upstream file is postponed to the simplification round.

Do not fix: the 7–14 s delay in history after an idle period; a single `SILENT` disappears on division in Q3.

Rejected:

- silence and implicit refusal outside the Q1 count — almost all traffic goes over TLS and the first byte comes
  at once; silence or a break without a byte on a live node is usually a site that cuts the node's address;
- refusal of an intermediate `detour` outside the Q1 count — quarantine evaluates the fitness of a slot, not the fault:
  a node behind an unreliable `detour` is an unreliable slot; a fully dead `detour` is caught by D1, one that cuts part of
  the connections — only by statistics.
- a short break without a code (`b − w < H`) outside the Q1 count — the main case of geo-blocking
  without a code is lost: VLESS and Trojan close the stream at once; the key is still shifted by K2, but a node with such
  sites does not go to quarantine. The accepted price is a false count once per key (scenario 31).
- 2026-12-20, the base key ([issue #95](https://github.com/Leadaxe/sing-box-lx/issues/95), K6, K7): `base_domain` gives the
  hosts of a site one starting slot; a host with a shift of its own that got an `ANSWER` moves the base key, the
  answer of a retry counts, the records of all keys of the base key are erased on a move; one circle of moves, not
  reset by an `ANSWER`, zeroed by the events that remove the K5 mark; a stopped base key stays on the slot of the last
  answer; a single key keeps K1–K5 unchanged, an `ANSWER` resets its counter; a refusal page is an `ANSWER`.
  Rejected: one key per site with no keys of hosts — the answers of a live host reset the K5 counter that a
  refusing host raises, K1 moves the whole site on each refusal, and the mark never comes; a common ceiling of
  shifts for a single key; zeroing K7 only on a change of the pool — a site stopped by random refusals would
  stay stopped.

There are no open questions.

## 10. Constants

| Constant | Verdict | Basis or what it protects against |
|----------|---------|-----------------------------------|
| `T` = 15 s | external | probe and handshake timeout in the core |
| `T_site` = `T` | merged with `T` | destination silence threshold; basis — §2 |
| `H` = 5 s | arbitrary | the age of a wait from which an inspection starts a liveness probe and a bypass (S2); covers two retransmissions of the node's SYN to the site (1 s, 3 s); lower — extra probes and bypasses, higher — traffic goes longer into a hung node and the evidence for `SILENT` comes later |
| `ρ` = 1 s | justified | initial retransmission timeout, RFC 6298 |
| freeze 15 s | merged with `T` | by the end of the freeze any probe and any handshake started before the event has finished (N3) |
| round pause: base 15 s | merged with `T`; arbitrary | protects against a probe storm with a `Flaky` node and with a downed network: at base no more than 4 rounds per minute |
| pause steps 30, 60, 120 s | arbitrary | doubling after the cursor's full lap without an answer (W2); the 120 s ceiling — return after a network down without a signal takes no more than two minutes |
| `U` = 16 probes in flight per core | arbitrary | storm of probes from many groups and large pools; with silent probes — ≤ 64 per minute per core (L3) |
| run reserve `r = max(⌈|P|/2⌉, 1)` | arbitrary | live nodes outside the pool with fresh history are the first replacement candidates; the minimum 1 is the constant `rrPoolReserveMin`; the price is `r` extra probes per lazy run with a fully live pool |
| 2 strikings out per run interval (Q4) | arbitrary | one is a coincidence or a violation of A6, two — the node flaps |
| `k` = 2 candidate batches per check | arbitrary | the price of each batch is `|P|` probes per round with a downed network (at pool 3 — `+12` per minute to the worst 52 at the base pause); the gain is a control in the same check when the whole pool and the first batch from the cursor are on dead servers. At `k = 2` the candidate poll `k·H = 10 s` fits in the pool probe timeout `T`; the further search for a control goes by the next checks along the cursor |
| K2 memory — 256 records per group | arbitrary | one sign per "key, node" pair; eviction of old ones is a skipped shift, not a false shift (I7) |
| key answer memory — 256 cells per node | arbitrary | the K2 premise "no `ANSWER` to a key with start `≥ a1`": a cell by the key hash stores the latest answer start; a foreign key in the same cell is a skipped shift, not a false shift (I7) |
| 16 — ring of counted keys of a node (Q1) | arbitrary | the "once per key" memory: a key evicted from the ring is counted again; the damage boundary is §6 |
| term of suspicion and of "after" evidence | `2T` | the horizon of A6; the former 60 s are removed |
| A7 threshold (`max(1 s, 3·delay)`; in code `≤ 1 s and ≤ T/4`) | removed | the decisive probe starts after the control answers |
| 5 s — "client left" | removed | the client leaving is `CANCEL` |
| 30 s — `SILENT` by term | removed | one threshold `T_site` |
| 60 s — check on a hang | removed for TCP | a liveness probe is cheaper; it remained as the limit of liveness probes on a UDP wait (per group, on top of the general liveness probe limits): arbitrary, protects against constant probes with legitimate one-way UDP |
| 30 s — fresh candidate history without a probe | removed | a candidate takes a slot only on the answer of its own probe (§5) |
| K5 threshold | `|P|` | the number of pool slots, not the number of live slots |
| table of key and base key records | 8000 per group | about 1 MB when full, filled as records appear; the record created first is evicted first, use does not refresh it; an evicted base key loses its K7 counter with its slot, and I13 counts for it from zero again (owner, 2026-12-20; 1024 before) |
| K7 threshold | `|P|` | one circle of moves of a base key; two circles were considered and one was taken (owner, 2026-12-20) |
| 3 s per node — liveness probe | arbitrary | protects against a probe storm |
| 4 per 15 s per group | arbitrary, excessive at a pool of up to 4 nodes | a common ceiling of liveness probes on a large pool and with a downed network (16 per minute) |
| 8 — `conns` | arbitrary | for neighbors below the median: a share over a small sample is noise. For the node itself excessive at `fails ≥ 3` |
| 3 — `fails` | arbitrary | one and two signs are a coincidence; signs from one node stop do not merge — accepted (§6, 2026-11-26) |
| 5 % | arbitrary | the lower bound at median 0 |
| 2 × median | arbitrary | "much worse than the median": a cause common to the pool (network, shared `detour`) does not lead to quarantine |
| 256 — `conns` | arbitrary | the length of the counters' memory |
| 10 s clock discrepancy | arbitrary | above NTP adjustments, below any sleep after which a node had time to close connections |
