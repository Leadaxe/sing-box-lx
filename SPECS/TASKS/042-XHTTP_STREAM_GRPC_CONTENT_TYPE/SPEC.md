# SPEC: 042 — XHTTP_STREAM_GRPC_CONTENT_TYPE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — a bug in feature 002 |
| Status | C (complete) — parity with Xray restored; it does not close the triggering complaint, see §6 |

The client did not send `Content-Type: application/grpc` on requests with a body (`stream-one`, `stream-up`), although Xray does. The fix adds the header and makes `no_grpc_header` a working opt-out knob for it.

> ⚠️ This fix does not close the complaint "the subscription's XHTTP nodes are dead" that started the task: the header discrepancy is removed, but it was not the root cause. The result of the live run is in §6.

Build tag: `with_xhttp`. Scope: client-only.

---

## 1. Problem / context

The complaint (2026-08-01): the subscription has 14 XHTTP nodes, all of them were dead on our core (`v1.14.0-lx.17-rc.5`), while the same nodes worked in a third-party Xray client. The TCP/gRPC nodes of the same providers were alive, TCP to the XHTTP servers opened, so the network and the addresses are ruled out.

The symptom on the wire: the dial opened and went silent. The core wrote `outbound connection to …` and gave neither an error nor a success — the connection hung until the URLTest timeout.

### 1.1 Root: `Content-Type: application/grpc` is not sent

On requests that carry a body (`stream-one`, `stream-up`), Xray sets the gRPC content type — `FillStreamRequest`, `transport/internet/splithttp/config.go`:

```go
if request.Body != nil && !c.NoGRPCHeader { // stream-up/one
    request.Header.Set("Content-Type", "application/grpc")
}
```

We never set it. The Xray server itself does not read this header (it does not occur in `hub.go`), so on a bare server the discrepancy is invisible.

The working hypothesis at the time of the fix: the real nodes have a reverse proxy / CDN in front, and such nodes enable streaming of the response (without buffering) by the gRPC content type; without the header the downlink is buffered and the dial hangs until the timeout. The hypothesis was not confirmed: in the live run the fix did not change the picture (§6). A reproducible stand where its absence breaks the connection could not be found.

### 1.2 Why it hit `mode:auto`

Our `auto` resolution matches Xray (`dialer.go`, checked against v26.7.28 of 2026-07-28):

```
mode = packet-up
  REALITY                       → stream-one
  REALITY + downloadSettings    → stream-up
```

The nodes from the complaint have REALITY enabled, so `auto` correctly expanded into `stream-one`, and `stream-one` did not work. That is why the complaint looked like "`auto` does not work".

The `stream-one` discrepancy came from [011](../011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.md): that task fixed the routing (a bare path without a sessionId) and was accepted on synthetics, the live run stayed an open TODO for lack of a REALITY+XHTTP node. Unit tests do not catch this class of defect — a real proxy front in front of the server is needed.

### 1.3 A false premise in the code

The `no_grpc_header` option was accepted, but the comment described it as inert:

> NoGRPCHeader is accepted for forward-compatibility with Xray stream settings but has no effect: this client emits no gRPC-style headers, so there is nothing to omit.

The premise is wrong: the header has to be sent, and the option is the way to opt out of it.

---

## 2. Device matrix

Device CPH2411 (Android 15, arm64), core `v1.14.0-lx.17-rc.5`, 12 REALITY nodes of the subscription. Only the mode was changed; each run — via `PUT /config` + `POST /action/reload-vpn`, with the actual mode checked by `GET /config/running`.

| Mode | Result |
|-------|-----------|
| `auto` (→ `stream-one` with REALITY) | all `-1` (dead) |
| `stream-one` explicitly | all `-1` (dead) |
| `packet-up` | all alive, 142–216 ms |

`packet-up` is alive because its uplink POSTs are short and do not depend on streaming of the response, while the proxy does not buffer the downlink GET.

---

## 3. Requirements

- On requests with a body in `stream-one` and `stream-up`, `Content-Type: application/grpc` is set.
- `no_grpc_header: true` suppresses this header (parity with Xray's `NoGRPCHeader`).
- A request without a body does not get the header — in particular the downlink `GET` in `packet-up` and `stream-up`.
- `packet-up` is not affected: its uplink carries the payload with its own content type (`application/octet-stream` for `uplink_data_placement: body`), the logic does not change.
- The `mode:auto` resolution is not touched — it already matches Xray.

## 4. Acceptance criteria

- A unit test for three cases: a body is present → the header is set; `no_grpc_header` → not set; no body → not set.
- A config with `mode:auto` + REALITY from a real subscription comes up without edits by the user.
- A live run on the device: XHTTP nodes that were dead before the fix answer the URLTest.

## 5. Boundaries

- Client only. The server side of XHTTP is not implemented in the fork (feature 002 is client-only).
- `downloadSettings` (the third step of `auto` → `stream-up`) is not supported, as before; it does not affect the configs from the complaint.
- Other "accepted but ignored" options (`sc_max_concurrent_posts`, the server ones) stay unchanged.

---

## 6. Result of the live run: the complaint is not closed

A run on the device with a rebuilt core (2026-08-01): the picture did not change, the XHTTP nodes are still 0/14. The fix restores parity with Xray, but it was not the root cause of the triggering complaint.

The breakdown of the same run by transport (31 live nodes out of 76):

| Transport | TLS | Before the fix | After |
|-----------|-----|----------|-------|
| vless grpc | yes | 14/14 | 14/14 |
| vless xhttp | yes | 0/14 | 0/14 |
| hysteria2 | yes (QUIC/UDP) | 0/11 | 0/11 |
| ws + grpc + ss + raw | no | 0/18 | 0/18 |

The cause of the complaint is [SPEC 043](../043-XHTTP_STREAM_ONE_PATH_PREFIX/SPEC.md): in `stream-one` the client cut the trailing slash of the path, and the XHTTP server answered 404. The other rows of the table are unrelated to it: the hysteria2 nodes of the same subscription are dead in a third-party client too, because the channel cuts UDP ([043 §5](../043-XHTTP_STREAM_ONE_PATH_PREFIX/SPEC.md#5-boundaries)).

### What this changes for the fix itself

The fix is accepted by its own criterion — the discrepancy with the Xray contract is removed. The limits of what is proven:

- the defect is not reproduced: there is no stand where the missing header breaks the connection;
- so the rationale "the CDN buffers the downlink" is a hypothesis, not a confirmed mechanism;
- the unit test checks that the header is sent and does not prove that it fixes the connection.
