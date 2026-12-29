# SPEC: 141 — XHTTP_PACKET_UP_PIPELINE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [002-XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — `packet-up` waited for the response of every upload POST before the next write and did not coalesce small writes: the uplink speed of one stream = write size / RTT |
| Status | D (done) — released in `v1.14.4-lx.25`; 2026-10-29: the pipeline lives in the new file `transport/v2rayxhttp/packetup.go` (our package, upstream files are not touched); tests on a stub, on live h2c and on live HTTP/3, `-race` green; reporter's fixture: 100 ms response delay — 1615 ms → 4 ms per 512 KiB. Live Xray 26.3.27 (`mode: auto`, REALITY) from the router on lx.25 2026-10-30: `packet-up` uplink 17–38 Mbit/s from the router; direct A/B from macOS on the same server — lx.24 0.54–0.59 MB/s, lx.25 3.7–4.6 MB/s (×7–8), `stream-one` 5.0–5.5 (§3); not run on a device (AAR); closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | `with_xhttp` |
| Source | [issue #58](https://github.com/Leadaxe/sing-box-lx/issues/58) (Alex01d, 2026-10-25): controlled reproduction on a loopback h2 stand with a response delay of 0/50/100 ms — 9.9 / 814 / 1615 ms for 16 × 32 KiB versus 5 ms for `stream-one`; the archive with the fixture is in the issue |
| Related | [002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md) (mode, pacing), [059](../059-XHTTP_XMUX/SPEC.md) (counting POSTs in `h_max_request_times`), [072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md) (bound of one POST, conn context), [076](../076-XHTTP_XMUX_BREAKER/SPEC.md) (breaker, `GetBody`), [094](../094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md) (our Close is neutral), [104](../104-XHTTP_HTTP_VERSION_PARITY/SPEC.md) (HTTP/1.1 keep-alive) |

## Contents

- [1. Symptom](#1-symptom)
- [2. Design](#2-design)
- [3. Verification](#3-verification)
- [4. Boundaries](#4-boundaries)

## 1. Symptom

In `packet-up` (and in `auto` without REALITY — it expands to `packet-up`,
that is, for most nodes behind a CDN) one logical stream uploaded one write
per round trip to the server. `Write` turned into a POST, `sendPacket`
waited for the response headers and read the body to the end, and only then
could the upper layer write the next chunk. The `sc_max_each_post_bytes`
setting changed nothing: a 1-byte write and a 1 MB write both became exactly
one POST.

With 32 KiB writes and an RTT of 100 ms this is 2.6 Mbit/s per
stream on any link; for datagrams over VLESS/XHTTP (a WG chain) a write is
one packet of ~1.4 KiB, and the ceiling is an order of magnitude lower. The
code has been like this since the first XHTTP commit (`d1b434fce`).

Xray (`transport/internet/splithttp/dialer.go`, `1b1647cd`) does it
differently: writes accumulate in a bounded pipe of size
`sc_max_each_post_bytes`, the next POST starts after `httptrace.WroteRequest`
of the previous one (the body is on the wire), and responses are collected in
the background. The server stacks packets by `seq` through `uploadQueue` with
a window of `sc_max_buffered_posts` (default 30), so parallel POSTs of one
session are normal for it.

## 2. Design

`packetConn` lives entirely in `packetup.go`; the uplink is
a pipeline of three parts.

**Write buffer.** `Write` appends to `pending` (no longer than `maxPost` —
`sc_max_each_post_bytes` is drawn once per conn, as in Xray) and returns. A
full buffer blocks the caller until the loop takes it (back pressure); a
write larger than the buffer goes out in pieces as the buffer empties. A
dead conn (closed, failed, context dead) wakes the waiter and answers with
an error.

**The `uploadLoop` loop.** Takes the whole `pending` in one piece, assigns
`seq`, holds `sc_min_posts_interval_ms` (`nextPostDelay`, unchanged), takes
an in-flight slot and starts `post` in a goroutine. It moves to the next
piece when the request body is written (`WroteRequest` — the order on the
wire equals the order of `seq`) or the POST has finished, whichever is
earlier. While the loop waits or holds the pause, new writes accumulate in
the buffer and go out in one POST: this is how coalescing works.

**`post`.** One POST = one bounded HTTP exchange on the conn context
([SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md)): `newRequest` + `applyUplinkData` (placements, `GetBody` for a
retry after GOAWAY — [SPEC 076](../076-XHTTP_XMUX_BREAKER/SPEC.md)), `xmux.roundTrip` (counting in
`h_max_request_times`, breaker — [SPEC 059](../059-XHTTP_XMUX/SPEC.md)/[076](../076-XHTTP_XMUX_BREAKER/SPEC.md)), the 200 check, drain,
`noteSuccess`.

Bounds:

| What | Value | Why |
|-----|----------|-------|
| `packetUpMaxInflight` | 16 | ceiling of POSTs with an unfinished response: that many retained payloads (for `GetBody`) and headroom up to the server window of 30 |
| HTTP/1.1 | 1 slot, the loop waits for the response | net/http cannot pipeline — a second parallel POST would open a second connection, while [SPEC 104](../104-XHTTP_HTTP_VERSION_PARITY/SPEC.md) keeps upload POSTs on one keep-alive; coalescing still works |
| POST timeout | `packetUpPostTimeout` (15 s) + `len / packetUpMinRate` (16 KiB/s) | a coalesced POST is up to `sc_max_each_post_bytes`; a flat bound would kill a healthy slow uplink on a full POST. A stuck connection costs one bounded POST, proportional to what is loaded into it |

**POST failure** (transport error, non-200, timeout) — `abort`: a lost
packet leaves a hole in the server queue, nothing further is delivered, so
the stream dies at once. The error is sticky: the next `Write` returns it;
the downlink is closed under the local-close gate (the breaker counts one
failure, which `roundTrip` has already recorded, not a second one for a body
we closed ourselves), and `Read` returns the same cause (`uploadCause`)
instead of `context canceled` from the closed downlink. After our `Close` a cancelled POST is
neutral ([SPEC 094](../094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md)), a refused one ends the delivery of the rest.
Except `409` and `500`, with which the server ends the session: the download is read to
its end then ([216](../216-XHTTP_UPLOAD_409/SPEC.md)).

**Close.** `Write` answers success for bytes that are still in the buffer, so
`Close` owes them to the server. It returns at once and refuses new writes. If
anything is undelivered (the buffer or a POST without a response), the rest
goes on in the background: the loop drains the buffer, the POSTs get their
responses. This is bounded by 3 s plus the undelivered bytes at 128 KiB/s, at
most 15 s (`packetUpCloseTimeout`, `packetUpCloseRate`, `packetUpCloseLimit`);
a refused POST or a dead transport ends it at once. With nothing undelivered
the teardown is immediate.

The downlink is closed as soon as the rest is delivered, but no later than
200 ms after `Close` (`packetUpCloseGrace`). Two needs meet here. An Xray
server drops the session together with the queued packets when the download GET
ends (`hub.go`), so the rest gets a head start. A `Read` blocked in the body is
released only by closing the body, and WireGuard waits for its readers on every
network change, so the head start is short. A connection known to be dead (closed, or
retired by the breaker) gets none. A `Read` that starts after `Close` with an
undelivered rest answers `net.ErrClosed` right away.

The limit of this: if the server ends the session with the download before the
rest arrives, the rest is lost. That takes a rest that needs more than 200 ms:
a slow uplink, a full buffer, a long RTT; `sc_min_posts_interval_ms` of 200 ms
or more, when the download may close before the rest starts to be sent; or HTTP/1.1
with the response to the previous POST taking longer than 200 ms, since the next POST waits
for it. Xray's own client behaves the same,
without the head start: it closes the download at once.

The other way out is a goroutine that reads the body into its own buffer: `Read` is
released at once and the download waits for the rest. It was built, measured
and removed. On a NanoPi, `packet-up` without TLS, one 1 GiB download, five runs:

| Read path | Speed | CPU per GB |
|---|---:|---:|
| right into the caller's buffer | 83.2 MB/s | 11.98 s |
| through a goroutine | 72.2 MB/s (−13.2 %) | 18.03 s (+50.4 %) |

Every download would pay for a rare "wrote and closed". So `Read` reads the
body itself, and `TestPacketUpReadIsDirect` guards that.

**Pool release.** The teardown of `Close` and `fail` cancels the conn context and waits for
the loop and all POST goroutines to exit (`releaseWhenIdle`), then hand the
connection back — `release` never overtakes a request on that connection.
The wait is bounded: POSTs on a cancelled context return at once, the POST
timeout is the ceiling.

Unchanged: the session/seq/data placements, padding, the `GET` uplink method,
the read deadline ([SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md)), `SetWriteDeadline` stays `ErrInvalid` (writes
land in the buffer, followed by bounded POSTs), the conn context and its
independence from the dial context ([SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md)/[077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md)).

## 3. Verification

`packetup_test.go` (a stub transport that drains the body, calls
`WroteRequest` itself and holds the response by `seq`):

- `TestPacketUpNextPostBeforePreviousResponse` — the check the issue asks
  for: the response of POST 0 is held after the body is consumed, POST 1
  arrives before it is released.
- `TestPacketUpBatchesSmallWrites` — 20 writes with a 200 ms pause → fewer
  than 20 POSTs, bytes complete and in order.
- `TestPacketUpLargeWriteSplit` — 3500 bytes with `sc_max_each_post_bytes:
  1000` → pieces of at most 1000, nothing lost.
- `TestPacketUpInflightBound` — ceiling 2: the third POST does not go out
  until one of the held responses is released.
- `TestPacketUpFailedPostFailsStream` — 502 on `seq` 1: `Write` and `Read`
  return `unexpected upload status`.
- `TestPacketUpCloseWithHeldResponses` — `Close` does not wait for a held
  response, a blocked `Read` waits for the head start at most, `Write` and
  `Read` after it — `net.ErrClosed`; when the bound runs out, `openUsage` = 0,
  and neither the failure counter nor the backoff of
  [SPEC 076](../076-XHTTP_XMUX_BREAKER/SPEC.md) has moved.
- `packetup_close_test.go` — bytes written right before `Close` arrive, also
  from the pause between POSTs, and the download outlives them when the server
  answers promptly (a stub and live h2c); past the head start `Read` is released
  and the rest goes on, with the download bound or still pending; no head start
  on a dead connection; an idle conn closes at once; a refused POST ends the
  delivery.
- `TestPacketUpReadIsDirect` — the body is read in the caller's goroutine into
  the caller's buffer.
- `TestPacketUpLiveH2Pipelined` — the issue fixture over x/net h2c, without a stub:
  16 × 32 KiB with a 50 ms response delay — faster than half of 16 × 50 ms,
  the set of `seq` without holes and duplicates.
- `TestHTTP3PacketUpPipelined` (`packetup_http3_test.go`, `with_quic`) — the
  same over quic-go: `WroteRequest` fires there, the pipeline works.

Switched to coalescing: `TestHTTP1PacketUp`,
`TestPacketUpUploadsCountAgainstRequestLimit` (wait for the POST to land
before the next write), `TestPacketUpPostBounded` (the first `Write` lands
in the buffer; the POST timeout kills the stream, the following `Write` and
`Read` return `DeadlineExceeded`).

The package under `with_xhttp` and `with_xhttp,with_quic` is green, `-race`
on `PacketUp|HTTP1` × 3 is clean; the build under the full `LX_TAGS` and
without tags passes.

The reporter's fixture (`run.py` from the issue, Go 1.26.10, darwin/arm64)
on the fixed tree:

| Response delay | was (issue) | now | POSTs |
|---|---:|---:|---:|
| 0 ms | 9.9 ms | 7.4 ms | 1 |
| 50 ms | 814 ms | 4.3 ms | 1 |
| 100 ms | 1615 ms | 4.1 ms | 1 |

16 writes of 32 KiB went out in one POST — the 1 MB buffer held everything
while the loop was raising the first one.

Not run on a device (AAR). The reordering of `uploadQueue` and
`sc_max_buffered_posts` on the Xray side were checked against the code of
`hub.go`/`upload_queue.go`: `Push` on a full queue blocks the handler, no error.

Field search 2026-10-30 (`v1.14.4-lx.25`, the owner's router through the
launcher API): the only `packet-up` node in his set is Liberty
`Германия-БС-6` (a CDN front, uplink in GET headers: `uplink_data_placement:
header`, `uplink_http_method: GET`) — it answers `504 Gateway Timeout` to
the download GET and to the upload alike on lx.22, lx.24 and lx.25
(standalone on macOS) and from the router through WARP MASQUE: the origin
behind the front does not answer, the cause is not in the client. The Xray
`stream-one` server (`Турция-БС-3`) rejected a copy with `mode: packet-up`
with `400` — this is the check of [142 §1](../142-XHTTP_CLIENT_AUDIT/SPEC.md),
not of the pipeline.

Live measurement 2026-10-30 — the owner's Xray 26.3.27
(`xhttpSettings.mode: auto`, REALITY, mask `gateway.icloud.com`) from the
router on `v1.14.4-lx.25`, the daemon's `StartNetworkQualityTest` (Apple
networkQuality, bit/s) through copies of one node in different modes, idle
latency 140–270 ms:

| Path | Uplink | Downlink |
|---|---:|---:|
| XHTTP `packet-up`, run 1 | 37.7 Mbit/s | 57.0 Mbit/s |
| XHTTP `packet-up`, run 2 | 16.9 Mbit/s | 71.9 Mbit/s |
| XHTTP `stream-one` | 24.6 Mbit/s | 76.7 Mbit/s |
| VLESS Vision (same server, link baseline) | 75.6 Mbit/s | 88.0 Mbit/s |

The ceiling of the old code on this path is one write per RTT: 16–32 KiB per
200 ms, 0.7–1.3 Mbit/s; the pipeline gives 13–30 times more, of the same
order as `stream-one`. The spread between runs is the link (Vision in the
same window also fluctuated), not the transport. The server accepted
coalesced and overlapping POSTs with no errors in the core log.

A direct A/B from macOS (the same server, path Mac → router → WARP MASQUE →
Brume by a temporary router rule; a standalone core from the release
darwin-arm64 archives, socks on loopback, `curl` POST of 8 MiB to
`speed.cloudflare.com/__up` through the node, exit 31.184.97.44, RTT ≈ 200
ms):

| Core, mode | Upload of 8 MiB | Speed |
|---|---:|---:|
| lx.24, `packet-up` (×4) | 14.3–15.6 s | 0.54–0.59 MB/s |
| lx.25, `packet-up` (×4) | 1.8–2.2 s | 3.7–4.6 MB/s |
| lx.25, `stream-one` (×2) | 1.5–1.7 s | 5.0–5.5 MB/s |

The pipeline gives 7–8 times more than the old code on the same path and
comes within 20 % of `stream-one`.

## 4. Boundaries

- `packetUpMaxInflight` is a package constant, not a config key: Xray has no
  client-side ceiling, and the server window of 30 is a server key.
- Rotating the connection inside a long `packet-up` stream by
  `h_max_request_times`/`h_max_reusable_secs` (in Xray — before every POST)
  is not done: all POSTs of the stream go through the dial handle.
- Raw HTTP/1.1 pipelining without reading responses (as in Xray on h1) is
  not done; on HTTP/1.1 the only gain is coalescing.
