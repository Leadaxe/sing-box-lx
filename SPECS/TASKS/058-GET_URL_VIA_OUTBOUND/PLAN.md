# PLAN: 058 — GET_URL_VIA_OUTBOUND

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

A §3.6 "bridge" class task modeled on [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md)/[037](../037-RUNNING_CONFIG_RPC/SPEC.md): a seam in `.proto` under an `// lx:` marker,
a handler behind `with_lx_command`, a stub twin, a wrapper in CommandClient. The donor
of the mechanics is `URLTestOutbound` (the neighbor in the file): tag resolution in two managers,
per-call ctx cancellation, Variant B.

## Files

| File | Change | Zone |
|------|-----------|------|
| `daemon/started_service.proto` | `rpc GetURLViaOutbound` + `message GetURLViaOutboundRequest/Response` + `HttpHeaderPair` inside `lx:begin/end lx_command` | lx seam in an upstream file |
| `daemon/started_service.pb.go`, `daemon/started_service_grpc.pb.go` | regeneration (`make -f Makefile.lx lx-proto` + `gofumpt`) | machine output |
| `daemon/started_service_command_lx.go` | handler `GetURLViaOutbound` next to `URLTestOutbound` | lx-only |
| `daemon/started_service_command_lx_stub.go` | stub `Unimplemented` | lx-only |
| `daemon/started_service_geturl_lx_test.go` | **new** — handler units (httptest server + a fake dialer) | lx-only |
| `experimental/libbox/command_client_command_lx.go` | `HTTPHeaders`, `GetURLResult`, `CommandClient.GetURLViaOutbound(...)` | lx-only |

## Decisions

- **A separate RPC, not a flag in `URLTestOutbound`.** The donor writes its result
  into `urlTestHistoryStorage` and measures only time; a fetch that includes the body time
  must not be written into the history (it would spoil the latency readings in the UI). A shared
  handler with `if wantBody` would diverge across all branches — a neighbor is cheaper.
- **`body` = `bytes`, not `string`.** A proto3 `string` must be valid
  UTF-8; the body of an arbitrary endpoint does not guarantee this. On the libbox boundary
  the conversion to `string` is a deliberate loss (§5 of the SPEC).
- **The client is built per call, not cached.** `DisableKeepAlives` +
  `CloseIdleConnections` in defer: diagnostics must not hold a socket through the node after
  the response (on WG it would also keep the tunnel from going to sleep —
  cf. [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)).
- **The certificate store as in `libbox.NewHTTPClient`.** The system x509 pool
  in a mobile process is empty → HTTPS will not come up on Android without it.
  The store is created per call and closed in defer: it lives for milliseconds,
  an instance cache is not justified for a manual user action.
  The branch is `C.IsAndroid`, as in the donor `http.go`.
- **Redirects are followed by the standard `http.Client`** (limit 10). Each hop goes
  through the same `DialContext`, that is, through the same node — no special
  policy is needed. The status of the final endpoint is returned.
- **`remoteAddr` via `httptrace.GotConn`**, not via the resolver: the address of the actual
  connection from inside the tunnel is needed, including the case when the
  node resolved the domain itself.
- **The clamp is in the core, not in the client.** `0 → 256 KiB`, ceiling `1 MiB`: the client
  must not be able to order an unbounded read into the memory of the
  gomobile process.
- **`headers` — `repeated HttpHeaderPair`,** not `map<string,string>`:
  on the wire a map gives a non-deterministic order, and on the libbox boundary
  a builder is needed anyway (the bridge has no collections except `[]byte`).
- **`Host` from the header pair is moved into `request.Host`** — in Go
  it is a separate field, setting it via `Header.Set` is ignored.
- The libbox return is an object with getters ([SPEC 038](../038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md)), not a bare string.

## Upstream touch zone

The only upstream file is `daemon/started_service.proto`, an edit inside the
existing `lx:begin/end lx_command` block. The Go code is entirely in lx-only
files. Conflict risk at sync is zero beyond what already exists.
