# SPEC: 059 — XHTTP_XMUX

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — XHTTP XMUX: reuse of HTTP connections in the client transport (CONSTITUTION §3.6) |
| Status | D (done) — code + tests + build; not run against a live Xray server (§7.8); in the field since `v1.14.0-lx.25-rc.3` without complaints, closed by the owner 2026-09-24 |
| Branch | `lx` |
| Related | [SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md) (the base transport, `PARAM_MAP.md` — a line-by-line check of fields) · [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) (XHTTP conn deadlines, `Close()` breaks the pipe) |

## Contents

- [1. Problem](#1-problem)
- [2. Reference](#2-reference)
- [3. Contract](#3-contract)
- [4. Mechanism](#4-mechanism)
- [5. Interaction with existing code](#5-interaction-with-existing-code)
- [6. Boundaries](#6-boundaries)
- [7. Acceptance criteria](#7-acceptance-criteria)
- [8. Open questions](#8-open-questions)

## 1. Problem

Before this task every XHTTP dial opened a new HTTP connection to the server.
One `*http.Transport` per client reused keep-alive connections by its own
internal policy, but XHTTP did not control this and did not tell the server
about it. There are two consequences.

**Compatibility (the main goal).** To an Xray server a client without XMUX differs in its
traffic from the reference Xray client: a different number of
TCP/TLS connections per session, a different distribution of requests across them, no
forced rotation. Configs that reach users from subscriptions
contain an `xmux` section, and the fork silently ignored it: the field was not in
`V2RayXHTTPOptions`, `badjson` dropped it. The user's transport did not behave as the
server owner intended.

**Optimization (the second goal).** Without reuse every new stream
pays a full TCP+TLS(+REALITY) handshake. On a mobile network this is tens
to hundreds of ms per open and extra battery use; during active browsing
(many short connections) the overhead exceeds the traffic itself.

Issue #4 was closed as "XMUX not planned": there was no reproducible detection.
This task has a different goal: not countering
detection, but compatibility with Xray servers and saving handshakes.

## 2. Reference

The reference is **shtorm-7/sing-box-extended**, tag `v1.13.18-extended-2.6.4`:

- [`transport/v2rayxhttp/mux.go`](https://github.com/shtorm-7/sing-box-extended/blob/v1.13.18-extended-2.6.4/transport/v2rayxhttp/mux.go)
  — `XmuxClient` / `XmuxManager` in full (146 lines);
- [`transport/v2rayxhttp/client.go`](https://github.com/shtorm-7/sing-box-extended/blob/v1.13.18-extended-2.6.4/transport/v2rayxhttp/client.go)
  — the call points (`getHTTPClient`, `AddOpenUsage(±1)`);
- [`option/v2ray_transport.go`](https://github.com/shtorm-7/sing-box-extended/blob/v1.13.18-extended-2.6.4/option/v2ray_transport.go)
  — `V2RayXHTTPXmuxOptions`, defaults (lines 312–322), `GetNormalized*` (lines 503–521).

The primary source of the semantics is Xray-core,
[`transport/internet/splithttp/config.go`](https://github.com/XTLS/Xray-core/blob/main/transport/internet/splithttp/config.go)
(`XmuxConfig`: `maxConcurrency`, `maxConnections`, `cMaxReuseTimes`,
`hMaxRequestTimes`, `hMaxReusableSecs` — all `RangeConfig`).

A local snapshot of the reference at the time of writing the spec lies next to it:
[`REFERENCE_mux.go.txt`](REFERENCE_mux.go.txt) (the `.txt` extension, so that the
file does not get into the build). On a discrepancy the primary source is the links above.

## 3. Contract

A new field in `V2RayXHTTPOptions` ([option/v2ray_xhttp.go](../../../option/v2ray_xhttp.go)):

```go
// Xmux configures HTTP connection reuse. Nil selects Xray-compatible
// defaults (see below); an explicit object overrides them.
Xmux *V2RayXHTTPXmuxOptions `json:"xmux,omitempty"`

type V2RayXHTTPXmuxOptions struct {
    MaxConcurrency   string `json:"max_concurrency,omitempty"`    // "min-max"
    MaxConnections   string `json:"max_connections,omitempty"`    // "min-max"
    CMaxReuseTimes   string `json:"c_max_reuse_times,omitempty"`  // "min-max"
    HMaxRequestTimes string `json:"h_max_request_times,omitempty"`// "min-max"
    HMaxReusableSecs string `json:"h_max_reusable_secs,omitempty"`// "min-max"
    HKeepAlivePeriod int64  `json:"h_keep_alive_period,omitempty"`// seconds, NOT a range
}
```

⚠️ `h_keep_alive_period` is the only non-range field (in the reference it is also
an `int64` without a `GetNormalized*` getter). It sets the `ReadIdleTimeout` of the HTTP/2 transport:
`0` → the default (Chrome-like), negative → keep-alive off.

The form of ranges is the string `"min-max"`, like all the other range fields
of our XHTTP (`x_padding_bytes`, `sc_*`); see
[SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md). The reference uses
`badoption.Range[int]` (the form `[min,max]`), Xray uses `RangeConfig`;
both also accept a single number. Decision: we accept the string form
as the main one and in addition a JSON array `[min,max]` and a bare number,
so that configs from subscriptions (written for extended/Xray) do not fail.
The semantics do not change.

### Field semantics

| Field | Meaning | Default (when `xmux` is absent) |
|------|----------|-----------------------------------|
| `max_concurrency` | how many simultaneously open streams one HTTP connection allows | `0` (unlimited) |
| `max_connections` | how many connections to keep in the pool; when under the target a new one is always opened | `3-3` |
| `c_max_reuse_times` | how many times a connection can be handed out for a new stream | `0` (no limit) |
| `h_max_request_times` | how many HTTP requests pass through a connection before it is removed from the pool | `600-900` |
| `h_max_reusable_secs` | the lifetime of a connection in the pool, seconds | `1800-3000` |

Defaults are applied when the `xmux` section is absent or completely empty (all fields are empty strings, `h_keep_alive_period` = 0): this is the
"all or nothing" rule of Xray-core (`infra/conf/transport_method.go`,
`if c.Xmux == (XmuxConfig{})` — there `Xmux` is a value field, and an empty object
is indistinguishable from an absent one; subscriptions often send a full object with empty
strings — issue #14). A section with at least one field filled gets no defaults: unset fields stay zeros (= no limit), like an
Xray client with the same config. ⚠️ In sing-box-extended an empty-but-present
section gives zeros (a nil gate on the pointer); on a divergence we follow Xray-core —
it is the primary source of the semantics (§2).

The default values are the current Xray-core ones (`infra/conf/transport_method.go`,
commit [`18e2839`](https://github.com/XTLS/Xray-core/commit/18e283909ca253d4220136eccca0a27006ea709f),
discussion [XTLS/Xray-core#6376](https://github.com/XTLS/Xray-core/issues/6376)):
a pool of three connections instead of a connection per stream. A batch of parallel
TLS connections to one server is cut by TSPU; three is a number that, per field
reports, passes on both mobile and wired internet. The previous default
`max_concurrency 1-1` came from sing-box-extended 2.6.4 and is outdated (issue #32).
When the defaults change in Xray, check this table.

⚠️ The value from each range is drawn once (`rand()`): for the manager —
at creation (`max_concurrency`, `max_connections`), for a connection — at
the moment it appears (`c_max_reuse_times`, `h_max_request_times`,
`h_max_reusable_secs`). It is not redrawn for each request.

### Validation

`max_connections` and `max_concurrency` are mutually exclusive: if both
are set with a non-zero upper bound — a configuration error (the reference text:
`max_connections cannot be specified together with max_concurrency`).
The check is in `normalizeXmux` (`transport/v2rayxhttp/xmux.go`), called from
`NewClient` next to `normalizeMeta`. Verified on a live core:
`sing-box check` rejects such a config with this text.

## 4. Mechanism

The reference model is carried over one to one; the differences are only in types
(`intRange` instead of `badoption.Range[int]`) and in that our client
is client-only (see §6).

**`xmuxClient`** — one HTTP connection plus its counters:
`openUsage` (how many streams live on it now), `leftUsage` (how many
more times it can be handed out), `leftRequests` (an atomic remainder of HTTP requests),
`unreusableAt` (the deadline). Closing is deferred: `Close()` with
`openUsage > 0` only marks `closed`, `XmuxConn.Close()` itself
happens when the last stream releases the connection (`AddOpenUsage(-1)`).
Without this, rotation would break the user's live streams.

**`xmuxManager`** — a pool under a mutex. `getXmuxClient()`:

1. **eviction** — connections are removed from the pool that have:
   a closed transport (`IsClosed()`), an exhausted `leftUsage`, an exhausted
   `leftRequests`, or whose `unreusableAt` has come. Evicted ones are closed
   (deferred, see above);
2. the pool is empty → a new connection;
3. `max_connections > 0` and the pool has fewer — a new connection;
4. otherwise from the pool those are selected that have `openUsage < max_concurrency`
   (when `max_concurrency == 0` — all);
5. if there are none → a new connection;
6. otherwise — a random choice of one of the candidates, decrement of `leftUsage`.
   ⚠️ Implemented through our `randIntn` (`math/rand`), not the reference's
   `crypto/rand`: choosing a connection from the pool is not a secret, and the package already
   uses `math/rand` for session-id and padding — we keep one source.

**Integration points in our client**
([transport/v2rayxhttp/client.go](../../../transport/v2rayxhttp/client.go)):
`Client` gets an `xmuxManager`; in `DialContext` the connection is taken from
the manager, and the stream is counted right in the handout, under the pool
lock (`acquire`): otherwise a parallel dial would exceed `max_concurrency` or
evict the connection as idle and close it before the stream starts. In the
conn's `Close()` the counter is lowered with `addOpenUsage(-1)`. The decrement must be idempotent
(`sync.Once` per conn), otherwise a double `Close()` — and it is possible for us, see
[SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) — would take the counter negative and the
connection would never close.

`leftRequests` is decremented on every HTTP request, not on
every stream: in packet-up mode one stream produces many POSTs
(one per batch of writes, [141](../141-XHTTP_PACKET_UP_PIPELINE/SPEC.md)). So the counter lives in the layer
through which all requests pass (`newRequest`/`RoundTrip`), otherwise
`h_max_request_times` is not honored and the server will see a connection living
longer than agreed.

## 5. Interaction with existing code

**Deadlines and cancellation ([SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md)).** The XHTTP conn's `Close()` breaks the pipe and frees the dial, and with XMUX it also
returns the connection to the pool. The order must be:
first finish its own stream, then `AddOpenUsage(-1)`. A test for a double
`Close()` is mandatory.

**Asynchronous download (`ead099674`).** `dialPacketUp`/`dialStreamUp` return the conn before the response headers are received; the download `RoundTrip`
lives in a goroutine. The `openUsage` counter must be raised before the goroutine starts
and lowered only when both halves have closed — otherwise the
connection returns to the pool while it is still being read.

**REALITY.** With `mode: auto` + REALITY stream-one is chosen
(see `reality_detect.go`). XMUX is orthogonal to the mode choice, but
reusing a REALITY connection saves the most (the handshake is more expensive than a plain TLS one).

## 6. Boundaries

- **Client-only.** The fork is client-focused, the server side of XMUX is not implemented. Fields that affect only the server
  are not introduced.
- **The reference's `download` section** (a separate transport/detour for
  downloading with its own `xmux`) is out of scope: we have no `Download` options
  in `V2RayXHTTPOptions`. A second manager (`xmuxManager2`) is not needed.
  If `download` appears — extend in a separate task.
- **`h_keep_alive_period`** — the reference has it (`option/v2ray_transport.go:500`, `int64`, seconds; without a `GetNormalized*` getter,
  read directly in `createHTTPClient`). It sets `http2.Transport.ReadIdleTimeout`
  (h2) or `quic.Config.KeepAlivePeriod` (h3); `0` → the default "like Chrome",
  negative → turn off. We introduce it: it is part of the connection behavior that the task aligns with the
  reference. Both apply: h2 and h3 ([104](../104-XHTTP_HTTP_VERSION_PARITY/SPEC.md)).

## 7. Acceptance criteria

1. A config with an `xmux` section (in any of the three forms of writing a range)
   is accepted without errors; a config without it gets the Xray defaults
   (`max_connections 3-3`, `h_max_request_times 600-900`,
   `h_max_reusable_secs 1800-3000`).
2. `max_connections` together with `max_concurrency` → a configuration error.
3. Unit tests on `xmuxManager`: eviction by each of the four
   criteria; opening a new one on an empty pool / under-target
   `max_connections` / a full `max_concurrency`; the decrement of
   `leftUsage`; deferred closing when `openUsage > 0`.
4. An idempotence test: a double `Close()` of the conn decreases
   `openUsage` by exactly 1.
5. A test for `h_max_request_times` in packet-up: N POSTs on one stream
   take the connection out of the pool.
6. A `debug` log: opening a new connection and each eviction with
   the reason (`closed` / `reuse` / `requests` / `expired`) —
   this replaces metrics, see §8.2.
7. `go test ./transport/v2rayxhttp/...` is green; `gofmt` is clean;
   the build under lx tags passes.
8. **A live Xray server**: the session comes up, survives rotation by
   `h_max_request_times`, does not break active streams on eviction. It was
   not run; the owner closed the task on 2026-09-24 on the field without complaints.

## 8. Open questions

1. ~~**Defaults when `xmux` is absent.**~~ **Resolved by the implementation: as in the reference.**
   XMUX is always on; without the section or with an empty one the Xray
   defaults apply (`normalizeXmux`, §7 item 1). The "only with an explicit
   section" option was dropped: it would keep the difference from the Xray client.
2. ~~**Metrics in observability.**~~ **Decided 2026-08-11: not to do in this
   task.** The state of the pool is determined by the config (unlike urltest
   and DNS, where observability appeared because of dependence on the network), and
   the debugging question — "was the connection reused" — is read
   from the opening time of streams, not from the number of connections in the pool. The price of the seam
   (proto → regenerating `pb.go` through `lx-proto` → support in LxBox and
   the launcher) is out of proportion. Instead: a `debug` log in the
   transport itself — a line when a new connection is opened and on eviction with
   the reason (`closed` / `reuse` / `requests` / `expired`). This is enough
   for the field check §7. Metrics — as a separate task in
   [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md), if
   a field run shows that a view from outside the core is needed.
