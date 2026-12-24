# SPEC: 074 — MASQUE_VHTTP_AUTO

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — `vhttp: auto` of the client outbound `masque`: h3 with automatic fallback to h2 (CONSTITUTION §3.1: the owner's request after the field analysis of 2026-08-24) |
| Status | D (done) — code + unit tests (`-race`, red/green) + live stand 2026-08-24: a dead h3 through an xhttp hop → h2 established in 3.3 s (was a 40–90 s hang); a fast h3 error → h2 immediately. v2 (2026-08-24, owner's decision): `auto` is the default `vhttp` (an empty field = auto; the reason was stable MASQUE deadlines behind a VLESS-tcp hop of a chain on the old h3 default). On `standard` the default quietly degrades to h3; a Warn only for an explicit `auto`. The resolution is extracted into `resolveVHTTP` (unit tests for the default/gates). In the field since `v1.14.0-lx.27-rc.6` without complaints, closed by the owner 2026-09-24 |
| Branch | `lx` |
| Build tag | — (inside `masque`, needs no gate) |
| Related | [SPEC 021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md) (the base outbound, h2/h3) · [SPEC 062](../062-MASQUE_CONFIG_SCHEMA/SPEC.md) (the `vhttp` field) · [SPEC 073](../073-CHAIN/SPEC.md) (the field case: MASQUE as the third hop of a chain) |

## Contents

- [0. TL;DR](#0-tldr)
- [1. Problem (field analysis 2026-08-24)](#1-problem-field-analysis-2026-08-24)
- [2. Contract](#2-contract)
- [3. Why a 3 s timeout](#3-why-a-3-s-timeout)
- [4. Acceptance criteria](#4-acceptance-criteria)
- [5. What this task does not do](#5-what-this-task-does-not-do)
- [6. Rebase cost](#6-rebase-cost)

> 🔀 **The 1.15 line:** the `masque` outbound is removed there since 2026-12-21, a config with `type: masque` does not load; WARP is set on the upstream endpoint `masque-client` ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) §13). There the version choice is upstream's: `version` and the fallback h3 → h2. This spec describes the 1.14 line.

## 0. TL;DR

`vhttp` accepts a third value — `auto`: the h3 leg starts in its own goroutine,
and if it has not returned in 3 s, h2 starts without waiting for h3 to
return. The winning mode is remembered (only the first tunnel of the process
pays the timeout), and a late success of the losing leg is closed in the
background. Fixed `h3`/`h2` work as before.

The fallback is detached from the leg: the caller never waits for it to return. The field run showed that a stuck h3 can sit in someone else's
cleanup code for minutes (quic-go `Transport.Close` → a blocking
`transportResponseBody.Close` from `x/net/http2`, see the findings in
[SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md)), and we do
not control that code. A decision by timer, not by return, closes the whole class of
such hangs.

## 1. Problem (field analysis 2026-08-24)

A MASQUE exit to Cloudflare WARP silently failed to come up through some of
the intermediate nodes. A stand on live nodes (three ways out, six measurements)
showed:

| Probe | through vless/TCP (Finland) | through vless/xhttp (Switzerland) |
|---|---|---|
| UDP DNS → 1.1.1.1:53 | ✅ 0.09 s | ✅ 0.28 s |
| QUIC → www.google.com:443 | ✅ handshake 253 ms | ✅ handshake 695 ms |
| QUIC → WARP `162.159.198.2` | answers (CRYPTO_ERROR in 125 ms) | ❌ silence 30 s |
| QUIC → WARP `.198.1` / `.197.2` | — | ❌ silence |

UDP and QUIC go through both nodes (Google answers), but Cloudflare does not answer
QUIC from the exit IP of some hosters. There is no refusal: the handshake hangs until the caller's deadline
(tens of seconds), and the log
has no line with the cause.

The manual workaround — switch the node to `vhttp: h2` — always works (Cloudflare
accepts TCP:443 from everywhere; a measurement of the same chain on h2: 205 ms),
but it requires knowing the cause and keeping two identical nodes.

## 2. Contract

```json
{ "type": "masque", "tag": "warp", "profile": "cloudflare", "vhttp": "auto", … }
```

| Value of `vhttp` | Behaviour |
|---|---|
| `h3` | QUIC only — a pin to one leg |
| `h2` | TCP only — as before |
| `auto` (default since v2) | h3 in a separate goroutine; after 3 s (or on its early error) — h2; the winner is remembered; a late success of the leg is closed |

Rules:

- **A decision by timer.** The fallback decision is made by a wall-clock
  timer in `connect()`; the leg additionally carries a budget for the QUIC
  handshake itself (not for the UDP socket — that may legitimately take long to
  come up through a detour/chain), and where contexts are respected it returns a
  clean error earlier than the timer → h2 starts immediately. The caller's
  deadline is not touched.
- **A stuck leg does not hold the dial.** If h3 has not returned by the timer,
  it is abandoned: a background goroutine reads its only result, and a late
  success is closed. The cost is up to one zombie goroutine per process on a
  stuck path (the mode memory does not let h3 be tried again); it is
  a goroutine that would hang exactly the same without `auto`.
- **The timer does not cancel the leg.** The abandoned h3 goes on until h2 is up,
  and only then is it cancelled. Its own limits stay in force: 3 s for the QUIC
  handshake, 15 s for the answer to CONNECT-IP
  ([108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md)).
- **h2 failed while the abandoned h3 is still alive** — its result is awaited
  (there are no other options): if the slow path answers, the
  dial succeeds and h3 is remembered. This covers a UDP socket that comes up
  slowly through a detour and a slow answer to CONNECT-IP; a QUIC handshake
  longer than 3 s still fails.
- **Cancellation by the caller is not a verdict on h3.** If `ctx` died from
  outside, no fallback is made and nothing is remembered: the
  caller itself cancelled the dial.
- **Memory per process, h2 with a window.** The winning mode is remembered
  (atomic) and tried first in the following tunnels; after `Close`/restart —
  h3 again from the start. h3 is remembered without a limit; h2 — for a window
  on the ladder 1 s → 10 s → 30 s → 5 min → 10 min, after which h3 is tried
  again, and a win of h3 returns to the first step
  ([121](../121-MASQUE_AUTO_MEMORY_TTL/SPEC.md)). A failure of the remembered
  h2 resets the memory and tries h3 in the same attempt
  ([108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md)).
- **Both errors in the report.** If both legs failed, the error carries both h3
  and h2 — otherwise "h2 failed" hides why we left h3. If the leg was abandoned
  by the timer, the h3 part names both the timer and what the leg ended with.
- **`standard` profile:** h2 is not implemented there, so `auto` degrades to h3
  with a warning in the log (not a start error).
  It will not be done, by the owner's decision of 2026-12-11: HTTP/2 for the
  standard CONNECT-IP comes with the upstream MASQUE implementation on the 1.15 line.
- **The h2 MTU ceiling (`maxH2MTU`) applies to `auto` too** — otherwise the fallback
  would not work; the check is at start, as for an
  explicit h2.
- **TLS:** for `auto` both clients are prepared (ALPN `h3` and `h2`), so the
  switch costs one dial, not a rebuild of the outbound. The warning "fragmentation
  is ignored on h3" is not issued for `auto` — the h2 leg uses it.

## 3. Why a 3 s timeout

From field measurements: a working h3 handshake fits in 250–700 ms even through
two proxy hops, while a filtered path does not answer. 3 s is four times the
longest of these measurements, so slow but alive paths stay on h3. The constant `autoH3Timeout` is in the code; a unit test keeps it
in the range 1–10 s.

## 4. Acceptance criteria

1. h3 is stuck forever (ignores ctx and budget — like quic-go in someone else's
   cleanup) → the dial goes to h2 within ~the budget, no longer. ✅ `TestAutoFallsBackWhenH3StuckForever`
2. A hanging-but-responsive h3 → h2 by timer/budget; the budget is not spent on
   bringing up a UDP socket through a detour. ✅ `TestAutoFallsBackWhenH3Hangs`,
   `TestAutoBudgetCoversHandshakeNotSocketDial`
3. A working h3 → h2 is not dialled. ✅ `TestAutoKeepsH3WhenItWorks`
4. A late success of the abandoned h3 is closed, does not leak. ✅ `TestAutoLateH3WinnerIsClosed`
5. h2 failed, a late h3 arrived → it is used and remembered; the leg is
   cancelled only by a success of h2.
   ✅ `TestAutoH2FailureWaitsForLateH3`, `TestAutoH2SuccessCancelsLateH3`
6. Cancellation by the caller → an error, without fallback and without a write to memory.
   ✅ `TestAutoDoesNotFallBackOnCallerCancellation`
7. Both legs failed → both causes in the error. ✅ `TestAutoReportsBothLegsOnTotalFailure`,
   `TestAutoLateFailureKeepsH3Reason`
8. A fixed `vhttp` → the previous behaviour. ✅ `TestFixedNetworkNeverFallsBack`
9. After a fallback the next dial starts with h2 right away. ✅ `TestRememberedLegIsTriedFirst`
10. The memory is thread-safe (`-race`). ✅ `TestRememberNetworkIsRaceFree`
11. An unknown `vhttp` is rejected with a list of the three variants; `mtu` >
    `maxH2MTU` with `auto` is a start error.
12. Live stand: a dead h3 through an xhttp hop → "h3 handshake exceeded 3s …
    abandoned" and "h2 tunnel established" at 3.30 s; a fast pinned h3 error →
    h2 immediately. ✅ run of 2026-08-24.

## 5. What this task does not do

- **Happy eyeballs (starting both legs at once).** It doubles the handshakes in
  every dial for the sake of a few seconds once per process. The detached
  fallback gives the same resilience without a race: h2 starts only when h3 did
  not make it in time.
- **Persistent mode memory between launches** — the state of the network
  changes; a repeated h3 probe at start costs 3 s once.
- **Auto-choice of an endpoint/re-registration of WARP** — this is about key
  pinning and anycast, a separate topic (see §1: through another exit CF gives
  another key).

## 6. Rebase cost

Our own feature files: `protocol/masque/outbound.go` (the constant, the fields,
the constructor branch, `connect` with the detached fallback; marker
`lx:begin masque-auto`), `option/masque_lx.go` (description + `enum`), the new
test `auto_vhttp_lx_test.go`. The deadlock fix made along the way —
`transport/v2rayxhttp/conn.go` (the zone of [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md), the register of findings
is there).
