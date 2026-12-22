# SPEC: 099 — GETURL_NAIVE_NIL_REMOTEADDR_PANIC

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — our defect in the lx handler `GetURLViaOutbound` ([SPEC 058](../058-GET_URL_VIA_OUTBOUND/SPEC.md)) |
| Status | D (done) — red/green guard in `daemon/started_service_geturl_lx_test.go`, package `daemon` under `-race` with and without `with_lx_command`; released in `v1.14.1-lx.10`; the reporter's confirmation (§3 item 3) is still ahead; closed by the owner 2026-11-14 |
| Branch | `lx` |
| Base | `2ca066c8a` |
| Related | [058](../058-GET_URL_VIA_OUTBOUND/SPEC.md) (the probe; contract of the `remoteAddr` field), [096](../096-NAIVE_ENGINE_POOL/SPEC.md) (naive; §5 corrected about darwin) |

Before the fix diagnostics of a naive node with a live tunnel crashed the app; the connection through the node itself lived for days, the memory limit had no effect on the result. Report: 4PDA, Sm00keR, Huawei P50 Pro, LxBox 2.25.2 on core lx.9; passed on by the application side on 2026-09-24.

---

## 1. The defect

With a live tunnel, Diagnostics does not go into a separate probe session but into the RPC `GetURLViaOutbound` of the live core (investigation by the application side). The handler takes the address of the established connection in the `httptrace.GotConn` trace:

```go
remoteAddr = info.Conn.RemoteAddr().String()
```

The Conn of a naive node is `naiveConn` from `cronet-go`, embedding `BidirectionalConn`; both its `LocalAddr()` and `RemoteAddr()` return `nil`: Cronet does not expose the stream's socket address. `String()` on a nil interface is a `nil pointer dereference` panic. The `daemon` gRPC server does not recover panics, and an uncaught panic in Go ends the whole process. This explains all the signs of the report: instant, no Java exception, independent of memory and only on naive: in the other outbounds the conn carries an address (a TCP socket, the `Socksaddr` of wrappers, the netstack address in WG and MASQUE).

`URLTestOutbound`, the donor of the handler, does not take the address, so the urltest of the same node passes.

The platform plays no role: the same code runs in `lxd` and on desktop; a unit test reproduces the crash without Cronet, with a conn with nil addresses.

**The rejected hypothesis** (investigation by the application side): `certificate.NewStore` on every request and an overflow of the local JNI reference table in `common/certificate/system_android.c`. By the code: the loop references (`alias`, `certificate`, `encoded`) are deleted on every iteration; in the `continue` branches the reference is already NULL (JNI returns NULL when it throws an exception); six outer references are freed by `DetachCurrentThread` at the end of the call; the upstream `libbox.NewHTTPClient` builds the same store for every client, and applications use it without crashes. The JNI path is not touched.

## 2. The solution

One check in `GotConn`: `info.Conn == nil` → exit; `addr := info.Conn.RemoteAddr()`, `String()` only when `addr != nil`. A nil address gives an empty `remoteAddr` field — a state that the [SPEC 058](../058-GET_URL_VIA_OUTBOUND/SPEC.md) §2.2 contract already allows for a probe without a connection. The wire, proto and options do not change; the status, body and `elapsedMs` now arrive for naive.

Not done: substituting the address in `protocol/naive` (an upstream file; the destination address is not the "connection address" the field promises) and a wrapper over `cronet-go`.

## 3. Acceptance criteria

1. `TestGetURLViaOutbound_NilRemoteAddrIsNotPanic_LX`: a conn with nil `RemoteAddr`/`LocalAddr` → HTTP 200 with a body, `RemoteAddr == ""`, exactly one dial through the node; a panic inside the handler = test failure. Red check: before the fix `runtime error: invalid memory address or nil pointer dereference`. Done.
2. `go test -race ./daemon/` with and without `with_lx_command`; `go vet`; gofmt. Done.
3. The reporter on core lx.10 (through LxBox after the pin bump): Diagnostics of a naive node with a live tunnel returns a result; the address field is empty. The confirmation is still ahead; the owner closed the task on 2026-11-14 without it.

## 4. What to watch

- `cronet-go`: if `BidirectionalConn` starts returning an address, the field fills itself, the check stays.
- Any new consumer of `RemoteAddr()`/`LocalAddr()` of an outbound's conn in lx code must allow nil; naive is the known case, the upstream `net.Conn` does not forbid it.
