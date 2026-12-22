# SPEC: 077 — XHTTP_DIAL_CTX_CONTRACT (the dial context contract after `DialContext` returns)

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bugfix) — client transport, the fork-native package `transport/v2rayxhttp` |
| Status | D (done) — code + red/green unit tests 2026-09-02; not run on the launcher stand, in the field since `v1.14.0-lx.30` (LxBox 2.22.0, launcher 1.5.4) without complaints, closed by the owner 2026-09-24 |
| Branch | `lx` |
| Base | `ff40cf98c` (v1.14.0-lx.29 + 3) |
| Related | [SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md) (mechanism 4 — the form of the stream raise limit; rewritten for this task, the old form is in its HISTORY) · [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) (the origin of the removed guard; the R1 deadlines are alive, R2 changed form) · [SPEC 061](../061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.md) (the invariant "the dial does not wait for the download response" — kept verbatim) · [SPEC 059](../059-XHTTP_XMUX/SPEC.md) (the pool through which the raise goes; slot accounting) · [SPEC 076](../076-XHTTP_XMUX_BREAKER/SPEC.md) (the breaker; the backoff wait is also inside the dial) |

Marker in the code: `// lx: SPEC 077` (`transport/v2rayxhttp/conn.go`,
`client.go`; a comment pair in `transport/wireguard/client_bind.go`).

## Contents

- [1. Problem](#1-problem)
- [2. Contract](#2-contract)
- [3. Implementation](#3-implementation)
- [4. What is not done and why](#4-what-is-not-done-and-why)
- [5. Verification](#5-verification)
- [6. Removal conditions](#6-removal-conditions)

## 1. Problem

Before the fix a DNS server of type `udp`/`tcp`/`tls` with a `detour` to an XHTTP node in
`stream-one` mode did not answer queries. The field case is macOS, the launcher
in daemon mode, core `1.14.0-lx.29`, 2026-09-02; `dns.final = google_udp` (UDP
8.8.8.8:53) with `detour: proxy-out`, the active node of proxy-out is `vless +
reality + xhttp` in `stream-one` mode. Symptoms:

- The URL test of any `masque` and `wireguard` node by a domain URL is red:
  `lookup www.gstatic.com: (exchange6: write request: context canceled |
  exchange4: context canceled)`. The same node by an IP URL is green (23 ms,
  `warp=on`) — the tunnel is fine, the name does not resolve.
- System DNS through TUN (hijack-dns → the same `google_udp`) does not answer
  uncached names: `dig` — timeout, the `SubscribeDNSQueries` stream shows
  `source: failed, error: write request: context canceled, dnsServer:
  google_udp`. The `mDNSResponder` cache covers known names, so the browser
  works with them.
- Not a regression: `lx.27`, `lx.28-rc.4`, `lx.29` behave the same. By the code
  the combination did not work before them either: before [SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md) the XHTTP
  request travelled directly on the dial context, and the same cancel killed the
  whole stream. The launcher resolves through DoH by default and does not show
  the defect. `auto` + REALITY picks `stream-one`, so the defect appears in the
  default config as soon as `dns.final` becomes `udp`/`tcp`/`tls` with a detour.

An independent field confirmation — [LxBox #100](https://github.com/Leadaxe/LxBox/issues/100)
(filed 2026-09-02, before lx.30 came out): Android `lx.28-rc.1` and macOS `lx.27`,
`tcp` DNS `127.0.0.1:5353` with a detour to `vless+reality+xhttp mode=auto`;
83 `dns: exchange` / 0 `dns: exchanged`. A server tcpdump on `lo`: Xray sends
the request to Unbound, then FIN at once, and after ~125 ms answers the ready
reply with RST — this is the upload body cancelled by us (EOF → half-close of
the backend) and the reset h2 stream (the reply has nowhere to go). Switching
only the client mode to `packet-up` fixed DNS. The answer and the regression
test are in §5.

Isolation on the stand (the same XHTTP leg):

| DNS server through XHTTP `stream-one` | Result |
|---|---|
| `udp` | fails from the first request |
| `tcp` | the first request passes (probe reuse goes past the pool — `exchangeSingle`), the second and later fail |
| `https` (DoH) | works — its own HTTP client, no pool |
| raw UDP through socks5 UDP-associate (not a DNS transport) | works — the NXDOMAIN came from 8.8.8.8 |

XHTTP as a transport is fine, UDP goes through it. What broke was the
combination of two mechanisms:

1. **The DNS transport pool**
   ([dns/transport/conn_pool.go](../../../dns/transport/conn_pool.go),
   `dialAndInstall`, upstream): dials with a context derived from the context of
   the first request, and right after `dial` returns calls `dialCancel(nil)` —
   the connection is shared by all (`ConnPoolSingle`) and cannot depend on the
   context of the first request; after that it is owned by the pool's
   `sharedCtx`. This is the `net.Dialer` contract: after a successful return of
   `DialContext`, cancelling the context does not affect the connection. All
   transports of the core except ours relied on it.
2. **XHTTP `stream-one`/`stream-up`** (it was: `dialStreamOne`/`dialStreamUp`,
   the guard `watchDialContext` — [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md), moved in [SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md) mechanism 4):
   `DialContext` returned the conn before the HTTP stream was raised and
   kept listening to the dial context until `created` (the download response
   arrived). A cancel before that moment tore the upload pipe with `ctx.Err()`
   and cancelled `connCtx`. In `stream-one` the download response comes only
   after the first write, so "before `created`" meant in practice "always after
   the return".

The pool cancelled the context microseconds after the return, the guard treated
this as "the client changed its mind", the very first write of the DNS request
got `context canceled`, and the pool's retry repeated the same thing. A traffic
dump does not show the cause: the error is our own `ctx.Err()`.

The guard covered the case of [SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md), hole C: the WG bind dials the detour
under `WithTimeout(15 s)` and synchronously writes the VLESS header into a pipe
that nobody reads until `RoundTrip` has raised the stream on a half-alive node;
without the guard the write held `connAccess` for 38 minutes. This case stays
closed, see §2.

## 2. Contract

The config does not change. The transport is brought to the dial contract common
for Go:

**`DialContext` returns the conn only with the upload stream raised.** "Raised"
= the HTTP layer accepted the request body (called `Read` on the pipe: the
pooled connection is established, the stream is open, writes will be read out).
The download response is not awaited — the [SPEC 061](../061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.md) invariant is kept
(`TestDialDoesNotBlockOnDownloadResponse` is green without edits).

**After the return the dial context does not affect the conn.** Neither a
cancel nor a deadline. The life of the conn is limited only by `Close`, `fail`
([SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md) mechanism 3), the write/read deadlines ([SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) R1) and `connCtx`.

**While `DialContext` has not returned, the dial context limits the whole
wait** — the breaker's backoff ([076](../076-XHTTP_XMUX_BREAKER/SPEC.md)), TCP+TLS(+REALITY) to the node, the stream
slot in the pool, sending the headers. The end of the dial context before the
raise is a context error from `DialContext`, the pipe is torn, `connCtx` is
cancelled (a hanging `RoundTrip` dies, does not leak), the pool slot is
returned. A failure of the raise before the body is accepted (a `RoundTrip`
error, non-200) is an error with a cause from `DialContext`, not
`context canceled`.

**What this closes and what it does not.** Case [072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md)-C by the dump record (g275:
the pooled connection dropped `RoundTrip` without accepting the body) is closed:
an error from the dial, the write does not block. A half-alive node on a cold
pool (the TCP/TLS handshake does not answer, the slot is not given) is an error
from the dial at the caller's deadline. Not closed by this contract is a warm h2
conn to a silently dead peer: the headers go to the kernel buffer, http2 calls
`Read` on the body, the dial succeeds instantly, and the death is visible only
by the absence of a response. Before 077 such a node was cut by the 15-second
dial deadline of the WG bind through the guard; after 077 it is caught by
`ReadIdleTimeout` (`xmux.h_keep_alive_period`; a ping every 45 s by default), the
[SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) give-up or the caller's
read deadline. This price is accepted (see §4): it is common to all Go
transports, and a guard outside the dial in any form breaks the pool.

A consequence for consumers: `stream-one`/`stream-up` is no longer an "instant"
dial — on a cold pool it includes the handshake, like `ws`/`grpc`/`httpupgrade`.
For the WG bind the total time to the first byte does not change: before the fix
the same pause fell on the first write.

## 3. Implementation

Only `transport/v2rayxhttp/conn.go`, `client.go` and the package tests; a
comment pair in `transport/wireguard/client_bind.go` (the bind code did not
change). Upstream files are not touched.

- **The adopting reader `adoptedBody`** — a wrapper over `*io.PipeReader`,
  passed into `newRequest`: the first call of `Read` closes the channel
  `adopted` exactly once (`sync.Once`). `io.Pipe` is kept — the write
  semantics, `writeDeadline` ([050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md)) and `CloseWithError` from `fail` ([072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md)) did
  not change.
- **`awaitRaise`** — the common wait for `dialStreamOne`/`dialStreamUp`:
  `adopted` → conn; `created` → conn or the error `readerErr` (the response or
  the failure came before the body was accepted; the status is checked by the
  existing code); `uploadFailed` (stream-up only: the upload `RoundTrip` failed
  before the body was accepted) → an error; `ctx.Done()` → a context error,
  with a repeated non-blocking check of `adopted`/`created` — a raise that
  coincided with the cancel wins, otherwise the caller would redial the same
  node.
- **`abortRaise`** — the cleanup on the error exit from the dial:
  `CloseWithError` on the reading half of the pipe (a cause, not a bare
  `ErrClosedPipe` — the [050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) rule), `connCancel()`, `release.release()`.
  `created` is not touched — it is owned only by the `RoundTrip` goroutine, so
  there is no double `close`; all three steps are idempotent, because on the
  failure path `fail()` has already done them.
- **A single xmux slot release handle.** `DialContext` creates `newXmuxRelease`
  once and passes it into `dialMode` → `dial*`; the conns get the same one. A
  pitfall: `fail()` already releases the slot, and `DialContext` on a `dialMode`
  error did `addOpenUsage(-1)` once more — before 077 a dial could not fail
  after the conn was created, now it can, and the counter would go negative (a
  retired connection would never be closed). A once-handle for the whole dial
  rules this out (`TestStreamDialSlotReleasedOnceOnRaiseFailure`).
- **The guard is removed.** `watchDialContext` and both calls are deleted, and
  so is `stopGuard` in the `RoundTrip` goroutines. `fail` and `Close` are the
  only points that cancel `connCtx` after the return.
- **`dialPacketUp` does not change** (except the signature for the release
  handle): there is no pipe, the posts go on their own `postCtx` from `connCtx`;
  DNS through `packet-up` worked before the fix too.
- **Tests.** `deadline_test.go`: the scenario "cancel of the dial context before
  the raise" is rewritten for the contract
  (`TestStreamOneDialCancelBeforeRaiseFailsDial`: a `context.Canceled` error
  from the dial, the slot is returned), the write-deadline test is moved to a
  transport "accepted the body and went silent" (`stallingTransport` — the
  post-077 form of a half-alive node for R1). `raise_failure_test.go`: the four
  raise-failure tests are rewritten to "fails the dial with a cause"
  (`...DialFailsOn...`). The new `dial_ctx_contract_test.go` — four contract
  tests (§5). `dial_deadlock_test.go` is untouched.
- **Documentation of the mechanism's owner (§3.2 of the constitution).** [SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md)
   §"Mechanism 4", Related and Verification are rewritten to the current
  state; the old form and the reasoning for the change are in `072/HISTORY.md`.
  [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) R2 — a note about the change of form. HOTFIXES P12 and the register
  rows [050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md)/[072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md), FEATURE 002, the Roadmap — updated.

Pitfalls:

- Fix the acceptance of the body by the call of `Read`, not by its return:
  the first `Read` of the HTTP layer blocks on the pipe until the caller's
  first write — waiting for its return means bringing the [061](../061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.md) deadlock back in a
  new form.
- The rule holds for every HTTP version of the package ([104](../104-XHTTP_HTTP_VERSION_PARITY/SPEC.md)); the details below are HTTP/2. x/net http2 calls `Read` on the body right after
  sending the headers, before the response (`clientStream.writeRequest` →
  `writeRequestBody`), and only `Expect: 100-continue` would delay this — we do
  not set it. If the transport waits for a free stream
  (`awaitOpenSlotForStreamLocked`, `xmux.max_concurrency`), the wait is
  legitimately limited by the dial context.
- The `xmux` pool ([059](../059-XHTTP_XMUX/SPEC.md)): `getContext(ctx)` already
  waits for the breaker's backoff ([076](../076-XHTTP_XMUX_BREAKER/SPEC.md)) on
  the dial context — this wait is also "inside the dial".
- `created` before `adopted` is not an error: the conn is handed out, the
  response status is handled by the existing code (stream-up: the download GET
  answered before http2 got to the body of the POST).
- Test stubs that answer 200 without reading the body hand out the conn through
  `created`; a stub that is silent and does not read parks the dial forever —
  in tests such a dial is run in a goroutine with a budget (`dialUnderTest`).

## 4. What is not done and why

- **The DNS transport pool is not touched.** Upstream code, it honours the
  contract; an edit there is a merge debt for the sake of our defect.
- **No telling the cancel causes apart** (`Canceled` vs
  `DeadlineExceeded`, cause): the pool cancels through `dialCancel(nil)`, the
  WG bind — by a deadline or by the death of a generation; they cannot be
  separated by the cause, and the `net.Dialer` contract does not require it.
- **No "guard only while a write is in flight" / a delayed deadline after the
  cancel.** It leaves a window between the return and the first write, doubles
  the WG bind budget to 30 s and does not save the pool: it cancels the context
  before any raise, and a guard outside the dial in any form breaks it. A wait
  inside the dial closes everything with one rule.
- **No "raise timeout" after the body is accepted** (adopted → `created` within
  `C.TCPTimeout`, otherwise `fail`). It would close the warm dead conn from §2,
  but it is a new mechanism with its own pitfall (protocols where the client is
  silent for a long time after the dial would get a false drop) — the owner's
  decision, not part of this contract. There is already an option for this:
  `xmux.h_keep_alive_period` (the h2 ping `ReadIdleTimeout`).
- **A workaround on the consumer side** (the launcher: `dns.final` → DoH,
  `domain_resolver` at masque/wg, an IP URL for the test) masks the class of
  defects: any pool on top of `stream-one`/`stream-up` stays broken. The
  launcher task is separate, it does not replace the fix here.

## 5. Verification

Unit tests, red/green (the red run was taken on the base `ff40cf98c` with the
same tests, 2026-09-02):

- `TestStreamDialCancelAfterReturnKeepsConnAlive` (stream-one, stream-up; a
  live h2c echo server, `WithCancelCause` + `cancel(nil)` right after the
  return — the form of the pool) — red: "Write after the dial context was
  cancelled: context canceled"; green.
- `TestStreamDialWaitsForAdoption` (both modes; the transport accepts the body
  after 100 ms, the download GET answers only after acceptance — the order of
  Xray/[061](../061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.md)) — red: "DialContext returned before the upload body was
  adopted"; green.
- `TestStreamDialHalfAliveNodeFailsWithinDeadline` (both modes; `RoundTrip`
  hangs until the context dies, does not read the body; the dial under
  `WithTimeout(300ms)`) — red: "DialContext succeeded on a raise that failed";
  green: a `context.DeadlineExceeded` error within the budget, both pending
  `RoundTrip`s (GET+POST in stream-up) cancelled, the pool's `openUsage` = 0.
- `TestStreamDialSlotReleasedOnceOnRaiseFailure` (three failing dials in a
  row) — red: "DialContext succeeded on a raise that failed"; green:
  `openUsage` exactly 0 (not negative — the double-release pitfall).
- `TestStreamOneShortExchangesAfterDialCancel` (the form of LxBox #100, added
  2026-09-05: a DNS-like h2c server answers with 76 bytes 2 ms after it has read
  the 60-byte request; 100 dials of one exchange each and one dial for 100
  exchanges, `cancel(nil)` right after the return) — red on the base
  `f05fc7063^`: "exchange 0: write: context canceled" in both subtests; green:
  100/100.
- Rewritten: `TestStreamOneDialCancelBeforeRaiseFailsDial`,
  `TestStreamOneDialFailsOnRoundTripError` / `...OnBadStatus`,
  `TestStreamUpDialFailsOnDownloadError` / `...OnUploadError` — green;
  [061](../061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.md): `TestDialDoesNotBlockOnDownloadResponse` is green without edits;
  [072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md): `TestStreamOneConnSurvivesDialContextExpiry`, the packet-up tests —
  green without edits.
- Suites: `go test ./transport/v2rayxhttp/ -race`,
  `go test ./transport/wireguard/ -race -tags with_gvisor`,
  `go test ./protocol/wireguard/ ./dns/transport/ -race` — green;
  `go build` of the consumers under the full `LX_TAGS` — ok; `gofmt`/`go vet`
  are clean.

Field (the launcher's macOS stand, the same config) — not run on the stand, the
scenarios to run:

- `URLTestOutbound` of a masque node by a domain URL → a latency, not an error.
- `dig` of a random subdomain through TUN with `dns.final = google_udp` with a
  detour to an XHTTP node → an answer; `SubscribeDNSQueries` without `failed`.
- `tcp` DNS through the same node: three requests in a row — all NOERROR (the
  second and third go through the pool).
- A WG node through an XHTTP detour: no reconnect cycle, the time to the first
  byte is the same.

## 6. Removal conditions

None: `transport/v2rayxhttp` exists only in the fork, the `net.Dialer` contract
for its dial is a permanent promise of the package (like mechanisms 3–4 of [SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md)
). The invariants are covered by `dial_ctx_contract_test.go`.
