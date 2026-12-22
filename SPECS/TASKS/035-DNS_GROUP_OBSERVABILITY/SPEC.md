# SPEC: 035 — DNS_GROUP_OBSERVABILITY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [DNS_GROUP](../../FEATURES/013-DNS_GROUP/FEATURE.md) · adjacent [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — DNS group observability: attribution, trace, state RPC, log |
| Status | C (complete) |
| Branch | `lx-1.14` |
| Related | [SPEC 018](../018-DNS_QUERY_STREAM/SPEC.md) · [SPEC 033](../033-DNS_GROUP_SERVER/SPEC.md) · [SPEC 019](../019-URLTEST/SPEC.md) (the GetPool model) |

Architecture changes are in [HISTORY.md](HISTORY.md). The proto can be changed
without compatibility: the v2 fields (racer/winner/ranking, etc.) were not in a release
tag, there are no consumers.

## 1. Problem

Before this task the `SubscribeDNSQueries` stream did not show which participant of a DNS group answered a
request: a record is attributed to the tag of the transport the exchange was called with, and for
a group this is the tag of the group itself. The LxBox UI needs the participant that answered,
the chronology of probes (who was asked, with what outcome, whether there was
a fan, whether there was survival mode) and the live state of the group (cleanness, errors,
wins, the current target).

## 2. Mechanism: the request trace in the context

The trace is a mutable holder in the operation ctx
(`common/dnstrack`), attached by the client only for the `group` type and only with
a live subscription; `effective` is write-once (the leaf when nested);
`group_path` is a prepend (inside out); `attempts` is an append as probes
resolve; the emit reads a snapshot under the mutex, late writes are lost.
The flags: `fanned` (the request had a fan) and `survival` (the answer was
received from the "least dirty" one when there were no clean ones at all).

## 3. The stream contract

```proto
message DnsQueryEvent {
  // …1–12 unchanged…
  repeated string dnsGroupPath = 13;      // the group path INSIDE OUT; empty = bypassed a group
  repeated DnsGroupAttempt attempts = 14; // the chronology of this request's probes
  bool fanned = 15;                       // the request had a fan (rescue/elections/parallel)
  bool survival = 16;                     // survival mode: there were no clean ones,
                                          // one attempt to the least dirty one
}
message DnsGroupAttempt {
  string server = 1;
  string serverType = 2;
  string outcome = 3;   // answered | timeout | network_error | servfail
  uint32 rttMs = 4;
}
```

### Semantics (the contract for LxBox)

| Scenario | `dnsServer` | `attempts` | `fanned` | `survival` |
|----------|-------------|------------|----------|-----------|
| normal single (the target answered) | the target | one record | false | false |
| target failure → the fan rescued | the fan winner | the target (failure) + the fan members at the moment of the answer | true | false |
| `fastest` elections / any `parallel` request | the fan winner | the fan members at the moment of the answer | true | false |
| survival (no clean ones) | the least dirty one that answered | one record | false | true |
| full failure (`emitFailedQuery`) | the group tag | all probes made | as it happened | as it happened |
| cache hit | the group tag | empty | false | false |

- Late live answers of the fan do not get into the event's `attempts` (they did not
  exist at the moment of the emit); the full picture is in the state RPC.
- Abandoned fan probes (a failure when the request context has already finished —
  the answer was given and the client cancelled the operation, or the budget died) are not an outcome:
  they get neither into health nor into the trace.
- Nested groups: only leaf probes; `dnsGroupPath` inside out.
  If the fan touched several nested groups (sibling groups as
  participants), the path is the set of touched groups in the order of entry; the branch of the
  actual answer is determined by `dnsServer` (the write-once leaf),
  not by the path.

## 4. The state RPC `GetDNSGroups`

Behind `with_lx_command` (§3.6: a handler + an `Unimplemented` stub, a seam in the
existing `lx_command` zone). The v3 schema (replacing the v2 fields — see the header):

```proto
rpc GetDNSGroups(google.protobuf.Empty) returns (DnsGroupList) {}

message DnsGroupMember {
  string tag = 1;
  string serverType = 2;
  bool clean = 3;              // zero live errors
  uint32 liveErrors = 4;       // the count of live errors
  int64 lastErrorAgeMs = 5;    // the age of the last live error; -1 = none
  uint32 liveWins = 6;         // the count of live wins (fastest)
  bool current = 7;            // the group's current target
  uint32 lastRttMs = 8;        // the last successful probe; 0 = not measured
}
message DnsGroupState {
  string tag = 1;
  string mode = 2;             // stable | fastest | parallel
  string current = 3;          // the current target; "" = not selected yet / parallel
  repeated DnsGroupMember members = 6;
}
message DnsGroupList { repeated DnsGroupState groups = 1; }
```

A snapshot over all groups at once; the UI uses it to compute "when it clears"
(the age + the `error_ttl` it knows from the config) and to see survival
(all `clean=false`).

## 5. Decision log

| Event | Level |
|---------|---------|
| Recording an error to a participant (the reason) | debug |
| The fan (its composition) and its winner | debug |
| A change of the current target | info |
| All failed / entering survival | warn |

## 6. Acceptance criteria

- Units: every row of the §3 table (including survival and a non-racer competitor
  of the elections); a nested group (leaf + path); write-once; cache; full failure.
- `GetDNSGroups`: the clean/dirty counts and age, wins, `current`,
  `clean`; a stub without the tag → `Unimplemented`.
- A live `box.New` with a slow participant: a late answer is not in the event's
  trace snapshot.
- Proto: only the lx zone; regeneration with the pinned toolchain; build ± tags.

## 7. Out of scope

A push subscription to group state; exposing `error_ttl`/`win_ttl` through the RPC
(the UI knows them from the config).
