# PLAN: 002 — XHTTP_CLIENT_TRANSPORT

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## 1. Architecture

**Before (upstream):** `transport/v2ray/transport.go::NewClientTransport` — `switch options.Type { case … }`.

**After:** a registry of constructors.
```go
// transport/v2ray/registry.go  (new)
var clientRegistry = map[string]ClientConstructor{}
func RegisterClient(typ string, ctor ClientConstructor) { clientRegistry[typ] = ctor }
```
- Built-in types register in `init()` (in `transport.go` or a neighbouring file) — behavior for http/ws/quic/grpc/httpupgrade is unchanged.
- `NewClientTransport` → `ctor, ok := clientRegistry[options.Type]`; if missing — the same error as before.
- The XHTTP constructor registers from the `v2rayxhttp` package via `init()` **only** under `//go:build with_xhttp` (through a wiring file, so that the package import is pulled in only with the tag).

The XHTTP constructor must match the `ClientConstructor` signature (see upstream `transport.go`): `(ctx, dialer, serverAddr, options, tlsConfig) → (adapter.V2RayClientTransport, error)`. Options are taken from `options.XHTTPOptions`.

## 2. Changed / new files

| File | Type | Changes |
|------|-----|-----------|
| `transport/v2ray/registry.go` | **new** | `clientRegistry`, `RegisterClient`, `init()` of the built-in types |
| `transport/v2ray/transport.go` | `// lx:` | `NewClientTransport`: `switch` → registry lookup (minimal edit) |
| `transport/v2rayxhttp/*.go` | **new** | XHTTP client: `client.go`, `conn.go`, `dialer.go`, `http.go`, `mux.go`, `upload_queue.go`, `writer.go` |
| `transport/v2rayxhttp/register.go` | **new** | `//go:build with_xhttp` — `init(){ v2ray.RegisterClient(C.V2RayTransportTypeXHTTP, New) }` |
| `constant/v2ray.go` | `// lx:` | `V2RayTransportTypeXHTTP = "xhttp"` |
| `option/v2ray_transport.go` | `// lx:` | one line: the `XHTTPOptions` field in `_V2RayTransportOptions` |
| `option/v2ray_xhttp.go` | **new** | the `XHTTPOptions` type (mode, path, host, headers, padding…) |
| `include/v2rayxhttp_stub.go` | **new** | `//go:build !with_xhttp` — a clear error / no registration |
| `lx-test/config/xhttp_*.json` | **new** | Configs for `sing-box check` |

## 3. Upstream touch zone (for rebase)

Only: `transport/v2ray/transport.go`, `constant/v2ray.go`, `option/v2ray_transport.go`. All with `// lx:` markers, in atomic commits. The registry (`registry.go`) is a new file and causes no conflicts.

## 4. Order of work

1. `registry.go` + refactor of `NewClientTransport` (identical behavior — run the existing transport tests).
2. Constant + options (`v2ray_xhttp.go` + the `// lx:` field).
3. The `v2rayxhttp` package (port the client, compare with Xray).
4. `register.go` under the tag + `_stub.go` without the tag.
5. Configs, `sing-box check`, a manual connection.

## 5. Risks

- **XHTTP is a moving target** in Xray; the parameters (`mode`, padding) need a periodic comparison.
- `mode=auto` in sing-box ports historically falls back to `packet-up`, which broke, for example, uploads in Telegram ([hiddify#2082](https://github.com/hiddify/hiddify-app/issues/2082)) — document the actual mode choice.
- The `switch`→registry refactor must **exactly** preserve the error semantics and nil handling (`options.Type == ""` → `nil, nil`).
