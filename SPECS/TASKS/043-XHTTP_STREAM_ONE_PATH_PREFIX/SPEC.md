# SPEC: 043 — XHTTP_STREAM_ONE_PATH_PREFIX

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — a bug in feature 002, introduced by task [011](../011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.md) |
| Status | C (complete) — the root reproduced on the wire, removed, **device-verified**; shipped in `v1.14.0-lx.17` |

Restore the trailing slash in the `stream-one` path. Without it the request fails the XHTTP server's prefix check, gets a 404 and hangs until the timeout — and with it `mode:auto` with REALITY does not work, that is, the typical config from subscriptions.

Build tag: `with_xhttp`. Scope: **client-only**.

---

## 1. Problem

The complaint (2026-08-01): the subscription's 14 XHTTP nodes are dead on our core. The same nodes on the same device, in the same network, from the same subscription come up in a third-party client (NekoBox+) in 34–36 ms.

Observed: the dial opens, the core logs `outbound connection to …` and goes silent — neither an error nor a success. The connection hangs until the URLTest timeout.

### 1.1 Root: the server drops a path without a slash

The XHTTP server normalises **its own** path and checks every request against it by prefix:

```go
s.path = options.GetNormalizedPath()             // "/api/v1/feed/"
if !strings.HasPrefix(request.URL.Path, s.path) {
    writer.WriteHeader(http.StatusNotFound)      // 404
}
```

`GetNormalizedPath()` adds a trailing `/` when the session or seq is placed in the path — and that is the default. So a server configured for `/api/v1/feed` serves `/api/v1/feed/…` and rejects `/api/v1/feed`.

Our client in `stream-one` **cut off** the slash: `trimBarePathSlash` in `applyMeta`. `POST /api/v1/feed` went on the wire → the prefix did not match → 404 → a hang.

### 1.2 Why it looked like "auto is broken"

`mode:auto` with REALITY expands into `stream-one` (the same for us, Xray and NekoBox — checked against Xray v26.7.28 and the NekoBox core `starifly/sing-box@7567ef41`). The nodes from the complaint all have REALITY enabled, so `auto` led exactly into the broken branch.

`packet-up` worked at the same time: its path continues into `/<sessionId>`, the prefix matches. Hence the observation "`packet-up` is alive, `auto` is dead", which wrongly pointed at the mode resolution.

### 1.3 Where the cut came from

Task [011](../011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.md) fixed a real bug — `stream-one` sent `<path>/<sessionId>`, because of which the server went into the stream-down branch. The slash was removed together with the sessionId, on the premise "the server expects the exact bare path". The premise is wrong: it is the **sessionId** that must be empty, while the slash is part of the normalised path. 011 was accepted on synthetics, the live run stayed an open TODO, and the unit tests pinned the wrong expectation.

---

## 2. Evidence

The stand: an HTTP/2 server with the same prefix check as Xray/NekoBox; our client dials it directly.

| | path on the wire | server verdict |
|---|---|---|
| `stream-one` before the fix | `/api/v1/feed` | `REJECT 404 — lacks prefix "/api/v1/feed/"` |
| `stream-one` after the fix | `/api/v1/feed/` | `ACCEPT` |
| `packet-up` (unchanged) | `/api/v1/feed/<uuid>/0` | `ACCEPT` |

The red-green transition is reproducible.

---

## 3. Requirements

- In `stream-one` the path carries a trailing `/` under exactly the same condition as in Xray: the session **or** seq is placed in the path (the default).
- When the session is placed outside the path (header/query/cookie), the path goes on the wire as configured — the slash is neither added nor cut.
- The sessionId in `stream-one` is still **not** sent: an empty sessionId is what the server uses to pick the bidirectional branch (the 011 achievement is kept).
- `packet-up` and `stream-up` are not affected.

## 4. Acceptance criteria

- A regression test: the `stream-one` path matches the server's normalised prefix for `/api/v1/feed`, `/api/v1/feed/` and `/`.
- A config with `mode:auto` + REALITY from a real subscription comes up without edits by the user.
- A field check: the subscription's XHTTP nodes answer the URLTest.

## 5. Boundaries

- Client only; the server side of XHTTP is not implemented in the fork.
- `downloadSettings` (the third step of `auto` → `stream-up`) is not supported, as before.
- The Hysteria2 nodes of the same subscription are dead regardless of the core (UDP/QUIC is cut by the channel — confirmed: in a third-party client without a tunnel they time out too). It has nothing to do with feature 002.
