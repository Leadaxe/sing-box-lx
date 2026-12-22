# PLAN: 011 — XHTTP_STREAM_ONE_DOWNLINK

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## 1. The essence of the fix (from reconnaissance, checked line by line against Xray `main` + hiddify)

Two changes in the `transport/v2rayxhttp` package (new code — zero rebase zone):

1. **stream-one → bare path without sessionId** (the main bug).
2. **`mode=auto` → stream-one with Reality** (otherwise packet-up).

ALPN and padding — **we do not touch** (proven benign / identical; see SPEC §3.4).

---

## 2. Changed files (all new/lx files; upstream is not touched)

| File | Type | Change |
|------|------|--------|
| `transport/v2rayxhttp/client.go` | lx (new pkg) | `requestURL` bare-path branch; `Client` + reality field; `NewClient` reality detection; `DialContext` auto resolution |
| `transport/v2rayxhttp/conn.go` | lx (new pkg) | `dialStreamOne`: `requestURL(sessionID)` → `requestURL()` (bare path) |
| `option/v2ray_xhttp.go` | lx (new file) | doc comment about auto/stream-one (cosmetic, optional) |
| `lx-test/config/xhttp_reality.json` + (new) auto config | lx (test) | `check` for stream-one and auto |

**We do not touch upstream files.** The rebase zone of the task = ∅ (everything is in the new package).

---

## 3. Change details

### 3.1 `requestURL` — bare-path branch (client.go:179-192)
Now:
```go
fullPath := c.path + "/" + strings.Join(elem, "/")
```
With `len(elem)==0` → `strings.Join` = `""` → `c.path + "/"` = `<path>/` (trailing slash — differs from Xray/hiddify `<path>`).
**Fix:** if `len(elem)==0` → `fullPath = c.path` (bare path, c.path already has no trailing slash, client.go:129). Otherwise — as before.

### 3.2 `dialStreamOne` (conn.go:21)
```go
u, err := c.requestURL(sessionID)   // was: <path>/<sessionId>
→
u, err := c.requestURL()            // now: <path>
```
sessionID is no longer used anywhere in stream-one (its generation could be removed for this branch, but it is simpler to leave it — it is harmless and does not go into the URL). The rest (POST, pipe-body, streamConn late-binding) — unchanged: reconnaissance confirmed that late-binding is correct, the bug was only in the URL.

### 3.3 `mode=auto` resolution (client.go DialContext:152-167)
Now `case modeAuto, modePacketUp:` → `dialPacketUp`.
**Fix:** split `modeAuto` into a separate branch:
```go
case modeAuto:
    if c.realityEnabled {
        return c.dialStreamOne(ctx, sessionID)
    }
    return c.dialPacketUp(ctx, sessionID)
case modePacketUp:
    return c.dialPacketUp(ctx, sessionID)
```
`c.realityEnabled` is a new bool field on `Client`, set once in `NewClient`.

### 3.4 REALITY detection in `NewClient` — WITHOUT a cross-tag dependency (FORK)

`*tls.RealityClientConfig` / `*tls.KTLSClientConfig` are under `//go:build with_utls`; `v2rayxhttp` is under `with_xhttp`. A direct `tlsConfig.(*tls.RealityClientConfig)` would introduce a hard link `with_xhttp → with_utls` and break the `with_xhttp` build without `with_utls` (violating CONSTITUTION §3.2). Options:

- **(A) Match by type name (recommended).** In `NewClient`:
  ```go
  realityEnabled := tlsConfigIsReality(tlsConfig)
  // helper: reflect.TypeOf(unwrap(tlsConfig)).String() contains "RealityClientConfig"
  ```
  Unwrap the KTLS wrapper: `*KTLSClientConfig` has an embedded field `Config Config` → if the type name = KTLS, take the inner one and check again. Do it through reflection by field/type name, **without** importing with_utls types. Pro: zero cross-tag link, works for kTLS too. Con: matching on a type name string is a bit brittle against an upstream rename (mitigated by a test).
- **(B) Pass a flag from the calling layer.** Add a reality flag to `option.V2RayXHTTPOptions` or to the constructor signature. Con: changing the upstream signature of `ClientConstructor`/the dispatcher — widens the rebase zone, contradicts "new code in new files". Rejected.
- **(C) Heuristic by ServerName/NextProtos.** Unreliable (reality is indistinguishable from plain uTLS by these fields). Rejected.

**Decision: (A)** — an isolated helper in `client.go` (or a neighbouring lx file of the package), detection by type name with KTLS unwrapping, covered by a unit test. If it turns out along the way that reflection on the private KTLS field is unavailable — fallback: match both `RealityClientConfig` and `KTLSClientConfig` by name suffix (kTLS is not used on non-Linux, the risk is low).

---

## 4. Order of work

1. Branch `lx/xhttp` from `lx` (per git discipline; HEAD is currently on `lx-gro-probe-010`).
2. `requestURL` bare-path branch + `dialStreamOne` bare path (fix 3.1 is the main one — check stream-one live right away).
3. auto resolution + reality detection helper (3.3, 3.4) + a unit test for the detection.
4. Test configs, `sing-box check`, live check (stream-one + auto on a reality node; packet-up regression).
5. DoD, IMPLEMENTATION_REPORT, status (SPEC.md header + Roadmap) → C.

---

## 5. Risks

- **A live server is required.** A synthetic `check` is not enough — XHTTP is under active development, an Xray reality node is needed. stream-one can be validated live explicitly; for auto — on the same node we make sure it resolves to stream-one.
- **Matching by type name (3.4-A)** is brittle against a rename of `RealityClientConfig` in upstream/sing. Mitigate with a unit test that turns red right away on rebase.
- **h2 is mandatory for stream-one** — our h2-only transport provides it; we do not regress packet-up (it is also h2 over reality).
- Do not break the stream-up/packet-up URL (they keep sessionId) — we change only the empty-elem branch of `requestURL` and only `dialStreamOne`.
