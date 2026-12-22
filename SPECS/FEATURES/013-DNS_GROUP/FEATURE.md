# FEATURE 013 — DNS_GROUP — a group of DNS servers with redundancy

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|-------|-------|
| Type | Product feature |
| Build tag | — (`with_lx_command` is needed to expose the group state in the UI) |
| State | ✅ Implemented: the TTL model (closed by the owner 2026-09-24) and the `hosts` layer (2026-10-30). Checked by units and a live `box.New` |

## Contents

- [Purpose](#purpose)
- [Controlled parameters](#controlled-parameters)
  - [Build](#build)
- [Inputs](#inputs)
- [Outputs](#outputs)
- [Model: two records with TTL](#model-two-records-with-ttl)
- [Data flow](#data-flow)
- [Recovery after "everything is down"](#recovery-after-everything-is-down)
- [Rules and guarantees](#rules-and-guarantees)
- [Boundaries](#boundaries)
- [Tasks of the feature](#tasks-of-the-feature)
- [Documentation](#documentation)
- [Maintenance notes](#maintenance-notes)

## Purpose

The DNS server type `group` is several servers under one tag with a selection strategy: when one
server fails, another one answers the query. A group fits everywhere a server tag is accepted —
in `final` and in rules; the DNS rules schema does not change.

Without a group the failure of one DNS server breaks resolution even if the config has
other working servers: `dns.final` is the default server, not a reserve, and a query directed
to a server by a rule gets an error on that server's failure, with no retry.

## Controlled parameters

A block in the list of DNS servers:

```json
{
  "type": "group",
  "tag": "public",
  "hosts": ["local"],
  "servers": ["google", "cloudflare", "quad9"],
  "mode": "stable",
  "error_ttl": "2m",
  "win_ttl": "5m"
}
```

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `servers` | list of tags | required | Servers of the group. The order is not significant in any mode |
| `hosts` | list of tags | none | A layer of local names before target selection; only servers of type `hosts`; the order is significant |
| `mode` | `stable` · `fastest` · `parallel` | `stable` | Target selection strategy, see below |
| `error_ttl` | duration | `2m` | How long a server error record lives |
| `win_ttl` | duration | `5m` | How long a win record lives. For `fastest` only; outside it, it is ignored with a warning in the log |

### Build

No build tag is introduced: the new server type is additive, and a config without `group` behaves
exactly like upstream. Exposing the group state to the client is part of
[OBSERVABILITY](../006-OBSERVABILITY/FEATURE.md), behind its tag `with_lx_command`.

## Inputs

- **Config** — the `group` block in the list of DNS servers.
- **A DNS query** directed to the group's tag by `final`, by a rule or by another group.
- **A network change event** — resets the records of all servers.

## Outputs

- **The answer** of one member, or a resolve error when all have failed.
- **The group state, the probe trace and a decision log** — through
  [OBSERVABILITY](../006-OBSERVABILITY/FEATURE.md).

## Model: two records with TTL

Servers have no states (down/up/backoff do not exist). There are two
tables of records that expire by TTL:

| Record | Created | Lives | Additionally |
|--------|---------|-------|--------------|
| **error** | a failed exchange (transport / timeout / SERVFAIL) — regular or in the fan-out | `error_ttl` | writing an error erases the live wins of this server |
| **win** | only the first successful answer in the fan-out (competitive — otherwise the current server reinforces itself and is never re-elected) | `win_ttl` | a successful exchange of the server erases its live errors (this is not a win — there is no self-reinforcement) |

**Clean** = zero live errors. `NXDOMAIN` and an empty answer are valid answers
(and a win if they came first in the fan-out), not an error. A network change → amnesty
of both tables.

## Data flow

```
             TWO TTL RECORDS (instead of states)
   error → error_ttl          win → win_ttl (fastest only)
   a server's success ERASES its live errors (not a win — no self-reinforcement)
   a server's error ERASES its live wins
   network change → amnesty of both tables;  clean = zero live errors

query ──► hosts LAYER (the hosts key, members in key order)
   │  A/AAAA + a member knows the name + NOERROR answer ──► ANSWER as is
   │      (and an empty NOERROR if the record has only the other family);
   │      network members are not queried, no health is written
   ▼  miss (name unknown / another query type / not NOERROR)
TARGET SELECTION
   │  no clean ones ──► ONE attempt to the least dirty one, NO fan-out
   │                 (tie: age of the last error; a full tie —
   │                  random). This is "survival mode": anti-storm
   │                  on a dead network, one attempt is the whole cost of the query
   │  there are clean ones:
   │    stable ──── stickiness before randomness: current ∈ clean?
   │    │           stay : a random one of the clean (re-elections)
   │    fastest ─── max live wins among the clean; a tie — stickiness,
   │    │           then randomness; nobody has wins →
   │    │           THIS query goes as a fan-out-election (single-flight:
   │    │           one is fanned out, the window's competitors go to a random
   │    │           clean one)
   │    parallel ── a fan-out over the clean ones on every query, no selection;
   │                writes no wins
   ▼
SINGLE EXCHANGE with the target
   │  the target gets a SUB-DEADLINE — half of the remaining query budget:
   │  the fan-out is GUARANTEED the remainder (otherwise a blackhole target eats everything
   │  and the fan-out starts dead)
   ├─ success ────────────────► ANSWER  (+ the target's errors erased)
   ▼ error → an error record for the target
clean ones left? ── no ──► RESOLVE ERROR
   ▼ yes
FAN-OUT — over the CLEAN ones only (without the failed target), under the query ctx
   ├─ first success ──► ANSWER; the winner gets a win (except parallel)
   └─ all failed ──► RESOLVE ERROR
   guard: a failure of a fan-out member when the query context is done
          (budget died / answer already given) is not an outcome: it is written
          neither to health nor to the trace (only the target is poisoned)
   late live answers: dropped, do not go to the cache,
          but erase the live errors of their own server
```

The fan-out is the only source of wins and group probes. There are no timers anywhere:
no traffic — no activity (an invariant of [ENERGY](../008-ENERGY/FEATURE.md)).
The re-election rhythm of `fastest` is set by `win_ttl`: wins expired → the next
query becomes a fan-out-election.

## Recovery after "everything is down"

The service and the strategy recover at different moments:

- **Path 1 — network change** (the main one): an interface event → amnesty of the tables
  → all clean → normal work immediately (in `fastest` the first query is
  a fan-out-election).
- **Path 2 — drain by TTL** (the network blinked without an event): the first query
  after revival goes to the least dirty one → success erases its
  errors → it is clean, stickiness holds it — answers flow from the first
  query. The rest drain within `error_ttl`. In `fastest`
  only optimality is delayed (the choice of the fastest) — by no more than
  `error_ttl`; nobody has wins → an election on the first query after
  the drain.

A success of a dirty server does not trigger an extraordinary election: a flapping server
would turn it into constant fan-outs.

## Rules and guarantees

- **A failure is a transport error, a timeout or `SERVFAIL`.** `NXDOMAIN`
  and an empty answer are valid answers. The group does not ask another server again:
  otherwise the answer would depend on which server was asked.
- **A win is competitive only.** A regular success of the current one does not count —
  otherwise it reinforces itself and is never re-elected.
- **Anti-storm.** No clean ones → one attempt to the least dirty one, fan-outs
  are forbidden. "Never refuse" is kept at the price of one attempt. The mode
  starts from recorded errors, so in `parallel` and in a `fastest` election, where
  servers that stay silent to the end of the query budget get no record, queries
  keep going out as a fan-out.
- **A fan-out goes over the clean ones only** and only under the query budget; the target gets
  half of the remaining budget, the fan-out a guaranteed remainder; when the
  budget is exhausted, errors are not written to the fan-out members.
- **Cancellation by the caller is not a server error.** A query dropped by the caller
  (the connection closed during resolution) writes no error to the target of the single
  exchange, nor to the target in survival mode, and no fan-out starts after it.
  An expired query budget is a server failure, and an error is written.
- **`fastest` elections are single-flight**: one query is fanned out at a time,
  the window's competitors go to a random clean one. A burst does not produce a herd
  of fan-outs either on a cold start or when `win_ttl` expires.
- **A group is a full-fledged server.** The tag is accepted in `final`, rules,
  and the `servers` of another group. Nesting is allowed, cycles are a load error.
  An inner group is one member for the outer one: one attempt, one outcome,
  one record; the inner fan-out is invisible from outside.
- **Composition** — `servers` holds only servers with a real network exchange:
  the group chooses which network server to trust now, while `fakeip`
  and `hosts` have no network, no delay and no failures. `fakeip`/`hosts` in `servers` is a
  load error, `hosts` is attached only by the `hosts` key. `servers` is non-empty (and `[]` is an error), including
  when `hosts` is set. The `hosts` key takes only tags of type `hosts`, with no
  duplicates and no overlap with `servers`; these tags are start dependencies of the group.
- **The `hosts` layer is before target selection**, in key order. A hit: the query is
  A/AAAA, a member knows the name and answered NOERROR — the answer is given as is,
  network members are not queried. An empty NOERROR for a family that
  is not in the record is also a hit: the query does not go to the network. A miss (name
  unknown, another query type, not NOERROR) — the query goes by the group's
  mode, as without the key. `hosts` members are outside the health model: there are no error
  and win records, they do not enter the fan-out or survival mode, do not become
  current, and are absent from the `GetDNSGroups` snapshot. A hit is visible
  as the member of `hosts` that actually answered and one `answered` probe
  (and the `dns_member` stage of the connection check); a miss leaves no trace.
- **The cache** — unchanged: only the answer given out by the group is cached
  (the cache is above the group, the key is the group's tag); late answers of the fan-out
  do not enter the cache.
- **Observability** — through [OBSERVABILITY](../006-OBSERVABILITY/FEATURE.md):
  the member that actually answered (the leaf when nested; a cache hit
  and a full failure — the group's tag); a probe trace (the path of groups from the inside out,
  a chronology with outcomes and rtt); the flags "query-with-fan-out" and "survival
  mode" (without it the degradation is invisible in the stream); the group state
  on request (`GetDNSGroups`): mode, current target, per member —
  cleanliness, live errors (count + age of the last), live wins,
  last rtt; a decision log: error/fan-out/winner — debug, a change of the
  current one — info, "all failed" — warn.

## Boundaries

- **The order of `servers` is not significant.** The semantics "the first is primary, the rest
  are reserve, return to the first after recovery" cannot be expressed in any
  mode — the group is for peer servers.
- **The order of `hosts` is significant** (unlike `servers`): the member that knows
  the name and comes first in key order answers.
- **There is no per-query rotation.** Randomness works at re-elections, not on
  every query: the modes do not give privacy smearing of history across resolvers
  and load balancing (it will return as a separate mode
  if needed — the `mode` field is extensible).
- **Name leakage is a property of the group, not of the mode.** Any mode on failure sends
  the query name to all clean ones, `parallel` — with every query. The only
  isolation is not to mix internal and public servers in one group.
- **`fastest` does not check answers.** It measures speed, not quality: an intercepting
  resolver with instant answers always wins. The group does not filter out
  false answers.
- **`parallel` costs N× traffic on every query**, and DNS detours do not fall asleep under it
  ([ENERGY](../008-ENERGY/FEATURE.md)).
- **A target timeout is the expensive path**: the query pays a share of the target's budget, then
  the fan-out. A preemptive hedged fan-out (by a threshold of ~300ms) is a possible extension,
  not the MVP.
- **Amnesty does not come on every class of network change** — drain by TTL
  covers the rest; its price is up to `error_ttl` of
  suboptimality with a live service.
- **Does not replace upstream's rule-level `race`/`evaluate`.** Upstream
  orchestrates queries inside a single resolve with no memory between queries;
  a group is a server with memory (TTL records). The layers do not overlap.
- **No network fallback for a family that is not in the record.** A record
  with IPv4 only gives an empty answer to an AAAA query, and it does not go to the network;
  `strategy: ipv6_only` on such a name gives no address — like the OS `hosts` file.
- **The `hosts` key accepts only type `hosts`.** Other local sources
  (`local`, `mdns`, `resolved`) are not taken into the layer: the mechanism applies to them,
  there is no decision.

## Tasks of the feature

| Task | Role | Status |
|------|------|--------|
| [033 — DNS_GROUP_SERVER](../../TASKS/033-DNS_GROUP_SERVER/SPEC.md) | The `group` type, the TTL model, modes `stable`/`fastest`/`parallel`, the fan-out | C |
| [035 — DNS_GROUP_OBSERVABILITY](../../TASKS/035-DNS_GROUP_OBSERVABILITY/SPEC.md) | Observability: attribution, trace, `GetDNSGroups`, log | C |
| [143 — DNS_GROUP_HOSTS_OVERLAY](../../TASKS/143-DNS_GROUP_HOSTS_OVERLAY/SPEC.md) | The `hosts` key: local names before network members (issue #60) | D |

The first version (modes `failover`/`race`, tasks 034 and 036) is in the HISTORY.md of tasks
[033](../../TASKS/033-DNS_GROUP_SERVER/HISTORY.md) and [035](../../TASKS/035-DNS_GROUP_OBSERVABILITY/HISTORY.md).

## Documentation

- [lx-dns-group](../../../docs-lx/lx-dns-group.md) — the fields, how the group picks a server, examples.
- [lx-config §5](../../../docs-lx/lx-config.md#5-dns-server-group) — how to turn it on.

## Maintenance notes

- **SERVFAIL and DNSSEC.** A validating resolver answers `SERVFAIL`
  to a broken signature — a fan-out to a non-validating server silently bypasses
  the protection. Do not mix validating and non-validating servers if DNSSEC
  matters.
- **Late answers of the fan-out are the cache boundary.** Check the invariant "only
  the given answer is cached" with a live run with a slow member.
- **Lazy semantics is an invariant of power saving.** Any "improvement"
  with a timer (background probes, periodic elections) is a regression.
- **Check the semantics of the list `servers` with a live run** (badjson
  collapses `[]` to nil).
- **Empty observability fields are a state, not a breakage** (no current
  before the first query, no wins before the first fan-out).
