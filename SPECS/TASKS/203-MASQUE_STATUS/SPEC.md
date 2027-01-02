# SPEC: 203 — MASQUE_STATUS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — the state of the tunnel of one `masque-client` endpoint by the unary call `GetMasqueStatus(tag)` |
| Status | I (implemented) — the 1.15 line only, released in `v1.15.0-lx.1-rc.10`; checked against a live WARP on a NanoPi board, not checked in the app |
| Build tag | the RPC and the CLI command — `with_lx_command`; the core part has no tag and does nothing without a call |
| Source | The owner's decision of 2026-12-23: «Да, добавляй» ("Yes, add it") to the question whether the next 1.15 build should show the state of a WARP node over MASQUE |
| Related | [114](../114-WG_PEER_STATUS/SPEC.md) (the same call for WireGuard), [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) (idle sleep, the tunnel log line), [139](../139-CONNECTION_TEST/SPEC.md) (the record of the opened tunnel) |

## 1. Problem

An app sees a failed check of a WARP node over MASQUE and nothing else: whether the
tunnel is up, over which HTTP version, and why the last attempt failed is only in the
log. WireGuard has `GetWireGuardStatus`, the VPN clients have `SubscribeVPNStatus`.

## 2. Contract

```proto
rpc GetMasqueStatus(MasqueStatusRequest) returns (MasqueEndpointStatus) {}

message MasqueStatusRequest {
  string tag = 1;
}
```

| Field of `MasqueEndpointStatus` | Type | Meaning |
|---|---|---|
| `endpointTag` | string | the tag from the config |
| `state` | string | see §3 |
| `transport` | string | `h3`, `h2` or `h1` — the HTTP version carrying the tunnel; empty unless `state` is `up` |
| `connectedSinceUnix` | int64 | Unix seconds when the current tunnel was opened; 0 unless `state` is `up` |
| `lastError`, `lastErrorUnix` | string, int64 | the last failed attempt or the last break of an open tunnel; empty and 0 when there was none |
| `http3Error`, `http3ErrorUnix` | string, int64 | why HTTP/3 last gave way to HTTP/2; empty and 0 when it did not |
| `handshakeDetour` | string | the tag of the node the current tunnel was opened through, `handshake.detour` ([204](../204-MASQUE_HANDSHAKE_DETOUR/SPEC.md)); empty without the key or unless `state` is `up` |
| `handshakeDetourUDP` | string | the last opening over the UDP of that node: empty (not tried), `ok` (the server opened the tunnel) or `failed` (it did not, or the move from it got no answer and the opening went over to the temporary tunnel) |
| `handshakeDetourTunnel` | string | the last opening through a temporary tunnel over HTTP/2: empty (not opened), `failed` (did not open), `open` (opened, the server has not opened the main tunnel through it) or `ok` |
| `handshakeDetourMoved` | bool | the connection has moved to the direct line |
| `handshakeDetourFailure` | string | the code of why the last opening failed, see §4; empty while it runs, after one that succeeded and without the key |
| `handshakeDetourStage` | string | the step of the opening that runs now: `udp` (the handshake over the UDP of the node), `tunnel` (the temporary tunnel is being opened, or the handshake goes through it), `moving` (the move to the direct line); empty when no opening runs: it has ended, well or with a failure, the path is not chosen yet, or there is no key |

The four fields before `handshakeDetourStage` are about the last opening and stay until the next one. When the UDP did not work and the temporary tunnel was
opened right after it, both have a value. While `state` is `connecting` they tell of the opening that runs alone and are empty before it
begins: the end of the opening before it cannot be taken for the current one. `handshakeDetourStage` is set when a step begins and cleared
when the opening ends, whatever its end; an app shows by it which step the opening is at and does not wait in silence.

The call never opens or wakes the tunnel. It is allowed for a `masque-client` endpoint
only:

| Case | gRPC code |
|---|---|
| the core is not started | `FailedPrecondition` |
| no endpoint with this tag | `NotFound` |
| an endpoint of another type | `InvalidArgument` |
| a build without `with_lx_command` | `Unimplemented` |

In libbox: `CommandClient.GetMasqueStatus(tag) (MasqueEndpointStatus, error)`, an object with
the fields `EndpointTag`, `State`, `Transport`, `ConnectedSinceUnix`, `LastError`,
`LastErrorUnix`, `HTTP3Error`, `HTTP3ErrorUnix`, `HandshakeDetour`, `HandshakeDetourUDP`, `HandshakeDetourTunnel`,
`HandshakeDetourMoved`, `HandshakeDetourFailure`, `HandshakeDetourStage`.

On the command line: `sing-box api masque [tag]`, without a tag — all `masque-client`
endpoints.

## 3. State

| `state` | When |
|---|---|
| `connecting` | an attempt is running, or the core has just started |
| `up` | the tunnel is open and has addresses |
| `down` | the last attempt failed, the next one waits for its pause: 1 second, then twice as long each time, up to a minute |
| `asleep` | the tunnel is paused while unused: by `lx.masque.idle_timeout`, or as an unused `on_demand` endpoint. The next use opens it |

There is no `disabled`: a `masque-client` endpoint has no switch. `up` says the tunnel is
open, not that traffic passes through it: that is what a check of the node answers.

While the server is unreachable the state alternates between `connecting` and `down`; the
reason is in `lastError` in both.

## 4. Errors

Errors are not cleared by a successful attempt: `lastErrorUnix` before
`connectedSinceUnix` means the trouble is over.

- **Not failures:** a pause of an unused tunnel, a reconnect after a network change, the
  stop of the core.
- **HTTP/3 has a pair of its own.** With `version` unset an attempt goes over HTTP/3 and,
  if that fails, over HTTP/2. A tunnel that came up over HTTP/2 has had no failed attempt,
  so its `lastError` is empty, and the reason is seen only in `http3Error`. When both
  versions fail, `http3Error` holds the HTTP/3 error and `lastError` the HTTP/2 one; when the
  attempt ran out of time, `lastError` names both.
- **An attempt that ran out of time** names the server, the HTTP version and the step:
  `open tunnel to <server>: <the HTTP/3 error>; HTTP/2 <step>: context deadline exceeded`.
  The step is `TCP connection`, `TLS handshake`, `SETTINGS` or `tunnel request`; after the
  fallback to HTTP/1.1 the text says `HTTP/1.1`. HTTP/3 alone has no steps:
  `open tunnel to <server>: HTTP/3: context deadline exceeded`. When the version is not
  known, the text has only the server.
- **The server is not in every error.** An error with a text of its own that is not an end of
  the time, such as `unexpected status: 403 Forbidden`, is left as it is. So are the errors
  of `handshake.detour`: they begin with the tag of the jump server, and the address is in
  `handshake through <tag>: the server <address> did not answer in time`
  ([204](../204-MASQUE_HANDSHAKE_DETOUR/SPEC.md)).
- **The code of a failed opening through `handshake.detour`**, `handshakeDetourFailure`, so that an app does not read the English text:

  | Code | What has happened |
  |---|---|
  | `helper` | nothing opened through the node |
  | `no_udp` | `handshake.mode` is `h3`, and the node does not name UDP or its UDP did not work |
  | `server_no_http2` | another server answered every try of the temporary tunnel: the address may not serve WARP over HTTP/2 |
  | `server_no_http3` | the temporary tunnel opened, and inside it nothing came from the server or another server answered: the address may not serve WARP over HTTP/3 |
  | `handshake` | the server has not opened the tunnel for another reason, a refused registration among them |
  | `direct_line` | the move to the direct line failed |
- With `disable_version_fallback` an HTTP/3 error is the error of the attempt: it is in
  `lastError`, `http3Error` stays empty.
- A registration WARP has refused is in `lastError`, whichever version brought the refusal; one that came
  over HTTP/3 leaves `http3Error` as it is
  ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md#15-waiting-for-the-tunnel), G13).

## 5. No traffic counters

`rxBytes` and `txBytes` are left out. QUIC counts bytes by itself, but only for HTTP/3 and
together with its own overhead and retransmissions; an HTTP/2 tunnel has no counter. Equal
numbers for both need an atomic addition for every packet of the tunnel in each direction,
on the packet path: 40 ns each on a NanoPi board. The traffic of connections through the node is already in the
connection stream.

## 6. How it is built

- `transport/masque/client_status_lx.go` — the snapshot and the record of failures. The
  time of opening and the HTTP version come from the record of SPEC 139.
- `transport/masque/client.go` — two `// lx: SPEC 203` insertions: the field and the record
  of a failed attempt.
- `transport/http/tunnel_version_lx.go` — the HTTP/3 failure keeps its time.
- `adapter/masque_status_lx.go`, `protocol/masque/status_lx.go`,
  `daemon/started_service_masque_lx.go` with its stub,
  `experimental/libbox/command_client_masque_lx.go`, `cmd/sing-box/cmd_api_masque_lx.go`.

Everything runs once per attempt or per call, nothing on the packet path.

## 7. Acceptance

1. A started tunnel: `up`, the version, the time of opening. — loopback test; live WARP.
2. A core that has just started: `connecting`, no errors. — loopback test; live WARP.
3. An unreachable server: `down` with the error and its time. — loopback test; board.
4. HTTP/3 blocked: `up` over `h2`, `lastError` empty, `http3Error` filled. — loopback test;
   live WARP. The first answer takes 5 seconds: that long the core waits for HTTP/3.
5. A pause and a network change leave no error; a break of the tunnel does. — loopback test.
6. The error codes of §2. — daemon test.
7. The fields of `handshake.detour` on every outcome of an opening, each code of §4. — loopback test.
