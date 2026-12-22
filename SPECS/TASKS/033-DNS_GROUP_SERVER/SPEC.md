# SPEC: 033 — DNS_GROUP_SERVER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [DNS_GROUP](../../FEATURES/013-DNS_GROUP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — DNS group: the `group` type, the TTL model, modes |
| Status | C (complete) |
| Branch | `lx-1.14` |
| Related | [SPEC 035](../035-DNS_GROUP_OBSERVABILITY/SPEC.md) |

A DNS server of type `group` chooses which of its participants answers a request: the modes
`stable`, `fastest` and `parallel` run on one mechanism with two TTL records. The spec
describes the whole selection mechanism; the former task 034 (race) is merged here, the
chronology and reasons are in [HISTORY.md](HISTORY.md).

## 1. Contract

The full behavioural contract is [FEATURE.md](../../FEATURES/013-DNS_GROUP/FEATURE.md)
(the two-TTL-record model, three modes, a single flow, recovery,
boundaries). Here: the placement in code and the implementation decisions.

## 2. Implementation architecture

The package `dns/transport/group`, registration/dependencies/composition validations —
as in v1 (the registry, `Dependencies()` = the participants, resolve in
`Start(StartStateStart)`, `fakeip`/`hosts` refused in `servers`; `hosts` is attached
by the `hosts` key — [SPEC 143](../143-DNS_GROUP_HOSTS_OVERLAY/SPEC.md), the manager catches cycles).

### Data model

```go
type memberRecord struct {           // per participant, under the shared mutex
    errors   []time.Time             // live errors (lazily trimmed by error_ttl)
    wins     []time.Time             // live wins (lazily by win_ttl); fastest only
    lastRTT  time.Duration           // the last successful probe (for observability)
}
```

- The slices are trimmed lazily on read; growth is bounded (a cap on the length —
  a count above the cap is indistinguishable and not needed).
- "Success erases errors" / "an error erases wins" are operations on these
  same slices.
- `Reset()` (a network change) clears the records, the current one and the elections flag.

### Target selection

- A gate before selection: an empty `members` (⇔ `Start` has not been called yet — the constructor
  rejects an empty list, `Start` fails on a missing participant) →
  `Exchange` answers with the error "group[…]: not started", not a panic.
  A request can legally arrive before `Start`: `box.preStart` starts
  the endpoints (together with outbounds) before the DNS transports, and an early dial
  (a WG bind through a detour chain with a domain node) resolves through the group.
- A snapshot under the mutex: the clean ones (0 live errors), the win count, the current one.
- `stable`: the current one is clean → it; otherwise a random clean one → becomes
  the current one (info log).
- `fastest`: among the clean ones, the max of live wins; a tie → stickiness, then
  randomness; nobody has wins → elections (see the fan); competitors
  while `electionRunning` → a random clean one.
- `parallel`: there is no target — straight to the fan over the clean ones.
- No clean ones: the least dirty (min live errors; a tie — the oldest
  last error; a full tie — random), one attempt, no fan;
  the result is marked in the trace as "survival mode".
- The survival invariant: the least dirty one iterates over all `members`, not a
  subset of the "clean" ones — dirtiness ranks but does not exclude from the pool,
  so there is always a candidate when `members` is non-empty (a random choice does not
  get a zero argument even when all the detours are not up yet).

### Budget and fan

- The request budget = `ctx.Deadline()` (the client always sets it; fallback
  `C.DNSTimeout`). A single target gets a sub-deadline = half of the
  remainder; the fan is guaranteed the remainder.
- The fan: over the clean ones minus the failed target, under the request ctx (without
  detaching — a "latecomer" = after the first success, before the deadline). The first
  success → the answer + a win (except `parallel`); late answers are
  discarded but erase their server's errors.
- Guard: a failure of a fan member while `ctx.Err() != nil` is not
  recorded as an error (only the target is penalised). A failure of the target itself is always recorded —
  its sub-deadline was respected.
- `fastest` elections — the same fan (over all the clean ones), under the CAS flag
  `electionRunning`.

### Config

`option.GroupDNSServerOptions{Servers, Mode, ErrorTTL, WinTTL}` —
the fields `interval`/`down_time` are removed (an old config fails on an
unknown field: there are no consumers, compatibility is not maintained);
`mode: failover|race` → the error "unknown mode". The v1 validations (non-empty
`servers`, duplicates, self-inclusion) stay.

The `servers` field carries the tag `reference:"dns_server"` — upstream introduced JSON-schema
generation (`Add JSON schema support`, merged 2026-07-30) and by this tag
links the field to the list of DNS server tags. The precedent is `dns.final` in the same
file. Without the tag the schema would give `servers` as a plain list of strings: this does not
affect the runtime, but hints in config editors are lost.

## 3. Upstream touch zone

Unchanged against v1: `constant/dns.go`, `option/dns.go`,
`include/registry.go` — the same three marked seams (in option the
set of struct fields changes inside the existing block).

## 4. Acceptance criteria

- Units (fakes, `-race`):
  - stable: stickiness on a healthy network (the current one does not change); a failure of
    the current one → random re-elections among the clean ones; a recovered
    ex-current does not get the traffic back;
  - fastest: a cold start = an elections fan; a repeat before `win_ttl` expires
    goes to the winner; expiry → new elections; an error of the winner erases
    its wins (no flap-back); a tie of wins → stickiness;
    single-flight: a concurrent burst → exactly one fan;
  - parallel: every request through a fan over the clean ones, no wins; no clean
    ones → one attempt;
  - the single flow: a target failure → a fan over the clean ones without the target; the first success =
    the answer; all failed → an error; no clean ones after the failure → an error without
    a fan;
  - budget: a blackhole target gets ≤ half of the remainder, the fan manages to
    answer in what is left; guard — with an exhausted budget the fan members
    get no errors;
  - records: success erases errors, an error erases wins, TTLs expire,
    Reset is an amnesty;
  - survival: all dirty → the least dirty one, one attempt; a success
    in survival clears the server and returns the normal path;
  - NXDOMAIN/empty is a valid answer and a win in the fan;
  - a nested group — one participant/one outcome for the outer one.
- A live `box.New`: a v2 config is accepted; `mode: failover` and
  `down_time` are rejected; the race trace (see [SPEC 035](../035-DNS_GROUP_OBSERVABILITY/SPEC.md)) on a slow participant.
- DoD: build ± tags, vet, gofmt, `sing-box check` with all three
  modes.

## 5. Out of scope

A hedged fan by threshold; a per-query rotation mode; priority by list
order; filtering of "fast liars".
