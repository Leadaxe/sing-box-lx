# SPEC: 058 — GET_URL_VIA_OUTBOUND

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — `GetURLViaOutbound`: an HTTP node probe that returns the response body; an extension of the libbox command protocol (CONSTITUTION §3.6) |
| Status | D (done) — code + tests + builds; shipped in `v1.14.0-lx.25-rc.1`; there was no field check, in the field without complaints, closed by the owner 2026-09-24. Addition 2026-11-29 — response headers and the redirect chain (§2.4), the owner's decision; in `lx`, live check through WARP passed, shipped in `v1.14.4-lx.39` |
| Branch | `lx` |
| Related | [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) (`URLTestOutbound` — the donor of tag resolution and the cancellation model) · [SPEC 037](../037-RUNNING_CONFIG_RPC/SPEC.md) (a model of the return object) · [SPEC 038](../038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md) (the shape of the libbox return) |

## Contents

- [1. Problem](#1-problem)
- [2. Contract](#2-contract)
- [3. Mechanism](#3-mechanism)
- [4. Security](#4-security)
- [5. Boundaries](#5-boundaries)
- [6. Acceptance criteria](#6-acceptance-criteria)

## 1. Problem

Without this call all node diagnostics is one number. `URLTestOutbound` answers
"alive, N ms", while users complain about something else: "ping is fine, but sites
do not open", "the node works, but services think I am in another country",
"WARP is connected, but `warp=off`". These are questions about the content of the response
(exit IP, geo, headers), and the client (CC) has nothing to answer them with:

- `URLTestOutbound` throws the body away — it returns only delay/error.
- `libbox.NewHTTPClient()` goes past the core (a plain `net.Dialer`,
  at most a socks bypass) — it cannot check a node by tag.
- From outside, checking a specific node can only be expressed by temporarily
  switching the active selector to it — this breaks the user's live connections
  and creates a race on the way back.

Upstream has no such call, because there is no scenario "per-node
diagnostics from a host application": the official GUI shows only
latencies. We have the scenario — so the seam is ours.

## 2. Contract

A synchronous unary RPC — one call, one response, no stream.
Cancellation is by closing the call (the `URLTestOutbound` model).

```proto
// lx:begin lx_command
rpc GetURLViaOutbound(GetURLViaOutboundRequest) returns (GetURLViaOutboundResponse) {}

message HttpHeaderPair {
  string key = 1;
  string value = 2;
}
message GetURLViaOutboundRequest {
  string outboundTag = 1;              // outbound OR endpoint (WG/AWG/…)
  string link = 2;                     // full URL, http/https
  uint32 timeout = 3;                  // ms; 0 → limited only by the call ctx
  uint32 maxBytes = 4;                 // 0 → default 256 KiB; clamped to the 1 MiB ceiling
  repeated HttpHeaderPair headers = 5; // optional; an empty list = no headers
}
message GetURLViaOutboundResponse {
  uint32 httpStatus = 1;   // 0 ⇔ error != ""
  bytes body = 2;          // truncated by maxBytes
  bool truncated = 3;      // the body was longer than the limit
  string contentType = 4;  // the response Content-Type as-is
  string remoteAddr = 5;   // the connection address from inside the tunnel (see §2.2)
  uint32 elapsedMs = 6;    // from the start of dial to the end of body reading
  string error = 7;        // Variant B, see below
  repeated HttpHeaderPair responseHeaders = 8; // response headers, §2.4
  bool headersTruncated = 9;                   // some headers were dropped by the limit
  repeated GetURLRedirect redirects = 10;      // redirects passed, in order, §2.4
}
message GetURLRedirect {
  string link = 1;                             // which address was requested at this step
  uint32 httpStatus = 2;                       // 301/302/307/308…
  string location = 3;                         // where it sent
  string remoteAddr = 4;                       // the connection address of this step
  repeated HttpHeaderPair responseHeaders = 5;
}
// lx:end lx_command
```

### 2.1 Error model — Variant B (like `URLTestOutbound`)

Every application outcome goes in the payload, not in a gRPC transport error;
the handler always returns `(resp, nil)`. The source of truth is the `error` field:

| Outcome | Response |
|-------|-------|
| The server answered (with any status: 200, 403, 500…) | `error == ""`, `httpStatus`/`body`/… filled. A non-2xx is a result, not an error: a 403 from Cloudflare shows who refused |
| The tag is found in neither outbound nor endpoint | `error = "outbound or endpoint not found: <tag>"` |
| dial/TLS/timeout/read break | `error = <reason>` |
| The service is not STARTED | a transport error (`os.ErrInvalid`) — as with `URLTestOutbound` |
| Without `with_lx_command` | `Unimplemented` (the stub twin) |

### 2.2 Field semantics

- **`httpStatus`** — the code of the final response. Redirects are followed
  (the Go default limit, 10), each hop through the same node;
  the status of the final endpoint is returned.
- **`body`** — `bytes`, not `string`: the body is arbitrary and need not be
  valid UTF-8 (a proto3 `string` requires it). Truncation is at the
  clamped `maxBytes`, the sign is `truncated`.
- **`remoteAddr`** — the address the connection was established with
  from inside the tunnel (the result of resolving the target through the node). It is not the exit IP
  of the node — the exit IP is brought by the body (`cdn-cgi/trace`). The field answers
  "where did the domain resolve through this node".
- **`elapsedMs`** — the full exchange time, including reading the body; it is not
  a latency measurement and is not written to the urltest history (see §3).
  The time spent waking the node and waiting for its tunnel is not counted
  ([SPEC 015 §3.8](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md#38-a-measurement-of-one-node-waits-for-its-tunnel)).
- Request **`headers`**: applied as-is; a pair with the key `Host`
  overrides the request `Host` (in Go it is a separate field, not a header).
  The core does not replace `User-Agent` by default; if a custom one is needed, the client
  passes it as a pair.

### 2.3 The shape in libbox (the contract with the client)

```go
type HTTPHeaders struct{ ... }              // a minimal builder
func NewHTTPHeaders() *HTTPHeaders
func (h *HTTPHeaders) Add(key string, value string)

func (c *CommandClient) GetURLViaOutbound(
    outboundTag string, link string,
    timeout int32, maxBytes int32,
    headers *HTTPHeaders,                   // nil = no headers
) (*GetURLResult, error)

func (r *GetURLResult) Status() int32       // 0 if the exchange failed
func (r *GetURLResult) Content() string     // the body; binary → lossy UTF-8 conversion
func (r *GetURLResult) Truncated() bool
func (r *GetURLResult) ContentType() string
func (r *GetURLResult) RemoteAddr() string
func (r *GetURLResult) ElapsedMs() int32
func (r *GetURLResult) Headers() []HTTPHeader  // §2.4
func (r *GetURLResult) HeadersTruncated() bool
func (r *GetURLResult) Redirects() []GetURLRedirect  // §2.4; a step has —
                                            // Link, Status, Location, RemoteAddr, Headers
```

- **The optionality of `headers`** is expressed by a nullable object: `nil` is a legal call.
  The builder is the shape of the 1.14 line, where the gomobile bridge has neither variadics nor
  collections except `[]byte`; the 1.15 line (sing-ffi) keeps it, and returns lists as slices.
- **The return is an object with getters**, not a bare string: a binding
  requirement ([SPEC 038](../038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md)), the same shape
  as `RunningConfig`.
- `Content()` returns a `string`: the tool is designed for text
  diagnostic endpoints; a binary body will arrive through the bridge with losses
  (see §5).
- An application failure (`error != ""` in the payload) is mapped to the Go `error`
  of the call — symmetrically to `URLTestOutboundResult`.

### 2.4 Response headers

The owner's decisions of 2026-11-29. The headers show who answered:
a provider's stub page, a CDN, or the site itself (`Server`, `Cf-Ray`, `Via`,
`X-Cache`, `Location`); by status and body this is often indistinguishable.

- **Composition** — all headers of the response that `httpStatus` came with
  (after redirects, the final one), as name → value pairs.
- **Order.** Names are alphabetical; repeats of one name (`Set-Cookie`) are
  separate pairs in the order of arrival. The arrival order of different names is not
  preserved: `net/http` stores headers in a map, and in HTTP/2 the original
  order cannot be recovered. Names are in the Go canonical form (`Cf-Ray`).
- **Limit** — 16 KiB for the sum of the lengths of names and values, fixed, with no
  field in the request. A pair that does not fit is dropped whole,
  and the following ones are taken if they fit: one huge
  `Content-Security-Policy` does not hide `Location` and `Server`; `headersTruncated`
  is set. There are no values cut
  in the middle. This limit is on what is handed out; the headers the core accepts
  are bounded at 64 KiB per response. A response above that, a redirect step
  included, fails the call: `error` is set and there is no status.
- **Redirects — as a stack.** Each redirect passed is a step in
  `redirects` in order: the requested address, the status, `Location`, the connection
  address and the headers. By the headers of a step one can see who redirected:
  the provider, a CDN or the site. The bodies of intermediate responses are not returned.
  The 16 KiB limit is shared by the headers of the whole chain and of the final response;
  when there is not enough room, the headers of the intermediate
  steps are dropped first, the status, `Location` and the address of the step always stay.
- **The shape in libbox** — a list of pairs, like the stage attributes in the connection
  test. The existing fields and the call signature do not change; an old
  client does not read the new field.
- **They are not written to the core log**, like the body (§4): `Set-Cookie` and the rest
  go only to the caller.

The same rules apply to the connection test response ([SPEC 139](../139-CONNECTION_TEST/SPEC.md) §3.1).

## 3. Mechanism

- **The handler** is the neighbor of `URLTestOutbound` in the build-tag pair
  `started_service_command_lx.go` / `_stub.go`. From the donor it takes
  verbatim: the STARTED check, tag resolution in both managers (outbound → endpoint; an endpoint embeds `adapter.Outbound`, so
  both have an `N.Dialer`), the cancellation model — the test is a child of the per-call gRPC ctx,
  `timeout > 0` layers a child deadline in ms on top.
- **An HTTP client per call**: `http.Transport{DialContext: detour.DialContext}`,
  `ForceAttemptHTTP2`, `TLSHandshakeTimeout = C.TCPTimeout`,
  `DisableKeepAlives` — single-use, the connection is not cached so as
  not to hold a socket through the node after the response.
- **TLS roots on Android**: the system `crypto/x509` pool in a mobile process
  is empty — HTTPS must work through the same certificate-store mechanism
  that `libbox.NewHTTPClient` already uses (the `C.IsAndroid` branch).
  The store is created per call and closed with it, or reused
  by the instance — the decision is for the PLAN, the requirement is "https://1.1.1.1/… works
  on a device without custom roots in the config".
- **TLS roots and clock of the core**: when the core has a certificate store (the
  `certificate` section is set, or Android, where the core always has one), the
  probe takes its pool from the core context — a root from the
  `certificate` section is trusted as it is by the traffic through the node. The
  NTP clock of the core is taken always, with or without a store
  ([issue #96](https://github.com/Leadaxe/sing-box-lx/issues/96), [HISTORY.md](HISTORY.md)).
  The per-call Android store above stays as a fallback for a core without one.
- **Body reading**: `io.LimitReader(maxBytes+1)`; more read than the limit →
  cut to the limit, `truncated = true`. Clamp: `0 → 256 KiB`,
  a request above the `1 MiB` ceiling is pressed to the ceiling.
- **`remoteAddr`** — `httptrace.GotConn → conn.RemoteAddr()`. A conn without an address (naive: cronet-go returns nil) → the field is empty, no panic ([SPEC 099](../099-GETURL_NAIVE_NIL_REMOTEADDR_PANIC/SPEC.md)).
- **The urltest history does not change**: a fetch is not a measurement (the time
  includes the body, the URL is arbitrary), and writing it into
  `urlTestHistoryStorage` would spoil the latency readings in the UI. In this the call
  differs from the donor.
- Proto regeneration — with the pinned toolchain, idempotent.

## 4. Security

- **SSRF surface.** The call lets the controlling side go to
  arbitrary URLs through the user's tunnels and read the response. The risk is
  limited by context, not by code: the fork is client-focused, libbox is linked into our own
  application, the call is behind `with_lx_command`, and the control channel already owns
  the core entirely (including a full config replacement). GET-only and the body clamp are
  the boundaries against turning the probe into a general-purpose HTTP client.
- **The body is not logged.** The response goes only to the caller; the core log
  gets only the fact or the error of the exchange.
- **Response headers are not logged** — for the same reason as the body (§2.4).
- **There are no secrets in the request** beyond what the client itself put
  into headers; the channel is local (unix socket / in-process) — there is no new
  leak surface.

## 5. Boundaries

- GET only; arbitrary methods/request bodies are out of scope
  for this call (an extension = a separate call and a separate decision).
- The core does not parse the body — the formats of external services live on the CC side.
- Binary bodies arrive with losses (`Content()` — UTF-8); the tool is
  for text endpoints.
- It does not replace the check "what am I going through right now" — the state of the tunnel
  as a whole is checked by an ordinary request from the device.
- A probe spends traffic and wakes sleeping WG nodes: the client calls
  it only on an explicit user action, with no background sweeps.

## 6. Acceptance criteria

- [x] Tag resolution in both managers: outbound and endpoint are checked
  by the same call (`TestGetURLViaOutbound_ResolvesOutboundAndEndpoint_LX`).
- [x] Non-2xx → `error == ""`, status/body/Content-Type filled
  (`TestGetURLViaOutbound_NonOKIsResult_LX`).
- [x] The `maxBytes` clamp: 0 → default; above the ceiling → ceiling; a body longer
  than the limit → cut exactly at the limit, `truncated = true`
  (`TestGetURLViaOutbound_ClampsAndTruncates_LX`); a body exactly at the limit
  is not marked truncated (`…_ExactLimitIsNotTruncated_LX`).
- [x] Variant B: a nonexistent tag / dial refusal / timeout → an error
  in the payload, `(resp, nil)` from the handler (`…_VariantB_LX`); not STARTED →
  a transport error (`…_NotStarted_LX`).
- [x] Cancellation: closing the call aborts a fetch hanging on dial
  (`…_CancelAbortsFetch_LX`).
- [x] The urltest history did not change after the call
  (`…_LeavesURLTestHistoryIntact_LX`).
- [x] `Host` from the headers is moved into the request field
  (`…_HostHeaderOverridesHost_LX`).
- [x] Stub equivalence: without `with_lx_command` → `Unimplemented`
  (`TestGetURLViaOutboundStub_LX`); both builds (`daemon`+`libbox`,
  with the tag and without) compile.
- [x] Proto regeneration is idempotent, the non-SPEC noise is reverted
  (foreign `pb.go` files and the `gvisor` submodule are returned to their original state).
- [x] The full binary with LX tags builds, `check -c lx-test/config/minimal.json`
  is green; the package run is clean under `-race`.
- [x] Field check from a device: `https://1.1.1.1/cdn-cgi/trace` through a
  WG endpoint and through a vless outbound returns a body with `ip=`/`warp=`;
  HTTPS works on Android without custom roots — was not carried out; in the field since `v1.14.0-lx.25-rc.1` without complaints, dropped by the owner 2026-09-24
- [x] Response headers (§2.4): the order of names and repeats, truncation by whole
  pairs at 16 KiB with `headersTruncated`, on a redirect — the headers of the
  final response; the libbox list returns the same pairs.
- [x] Redirects as a stack: a chain of several 3xx returns the steps in
  order with status, `Location` and headers; when the limit is short,
  the headers of intermediate steps are dropped, not the steps themselves.
- [x] Live check: through a WARP node to
  `https://www.cloudflare.com/cdn-cgi/trace` the headers contain `Server`
  and `Cf-Ray` (2026-11-29, WARP MASQUE from the Mac)
