# SPEC: 002 — XHTTP_CLIENT_TRANSPORT

> 🌐 Русская версия: **[SPEC_v1.ru.md](SPEC_v1.ru.md)**.

| Field | Value |
|------|----------|
| Type | F (feature) |
| Status | C (complete) |

Add a **client XHTTP transport** (compatible with Xray XHTTP) for VLESS/VMess/Trojan, wired in through a **registry refactor** of the v2ray transport dispatcher, behind the build tag `with_xhttp`.

---

## 1. Problem / context

- Upstream sing-box does not support XHTTP and does not plan to ([#3550](https://github.com/SagerNet/sing-box/issues/3550)). Xray servers increasingly offer only XHTTP (after Xray deprecated some transports).
- In sing-box the v2ray transport dispatcher is a **hardcoded `switch`** on `options.Type` in `transport/v2ray/transport.go`. Adding a `case` on every rebase is a point of constant conflicts.

## 2. Goal

VLESS/VMess/Trojan outbounds with `transport.type = "xhttp"` bring up a working connection to an Xray XHTTP server, including over **TLS/Reality**. Without the `with_xhttp` tag the `xhttp` type is rejected with a clear error.

## 3. Requirements

### 3.1 Registry refactor of the dispatcher (upstream touch point)
- Turn the choice of client transport into a **registry**: `transport.RegisterClient(type, ClientConstructor)` + a `map[string]ClientConstructor` filled at `init()`.
- The built-in transports (`http`, `ws`, `quic`, `grpc`, `httpupgrade`) register as before (behavior identical to upstream).
- `NewClientTransport` looks the constructor up in the registry instead of the `switch` (behavior for known types is unchanged; for unknown ones — the same `unknown transport type` error).
- The **server** dispatcher (`NewServerTransport`) is **not touched** (client-only scope); the xhttp server is deferred.

### 3.2 The `transport/v2rayxhttp` package (new code)
- A client implementation of XHTTP (reference — [`hiddify/hiddify-sing-box`](https://github.com/hiddify/hiddify-sing-box) `transport/v2rayxhttp`, parameters compared with Xray-core).
- Support the Xray modes: `auto`, `packet-up`, `stream-up`, `stream-one`; the parameters `path`, `host`, `headers`, and padding extensions (`x_padding_bytes` and similar) — to the extent needed for compatibility.
- Register the constructor via `init()` in a file behind `//go:build with_xhttp`.

### 3.3 Options and constant
- `constant/v2ray.go`: `V2RayTransportTypeXHTTP = "xhttp"` (inside an `// lx:` marker).
- `option/v2ray_transport.go`: the field `XHTTPOptions XHTTPOptions` in `_V2RayTransportOptions` + the type `XHTTPOptions` (in a new file `option/v2ray_xhttp.go`, to minimize the diff of the main file; in `_V2RayTransportOptions` — one `// lx:` line).

### 3.4 TLS/Reality
- `tlsConfig` is passed into the constructor like for the other transports → the **XHTTP + Reality** combination works with no extra code. (XHTTP + XTLS-Vision are incompatible — a protocol limitation, not ours.)

## 4. Acceptance criteria

- `sing-box check -c` accepts VLESS + `transport.type=xhttp` + `tls.reality`.
- A real connection to an Xray XHTTP server (manual check), at least `mode=stream-one` and `packet-up`.
- A build **without** `with_xhttp`: a config with `xhttp` → the error `unknown transport type: xhttp` (or the registry equivalent).
- `go test ./transport/...`, `go vet ./...` are green.
- Rebase check: at the next upstream tag, conflicts are possible **only** in `transport/v2ray/transport.go`, `constant/v2ray.go`, `option/v2ray_transport.go`.

## 5. Out of scope

- **XHTTP server/inbound** (a separate future task).
- Mapping `vless://…type=xhttp` in the launcher itself (the `singbox-launcher` repository, a follow-up to its task 023).
- 100% parity of all Xray XHTTP extensions — only what a working connection needs.

## 6. Links

- [V2Ray Transport — sing-box](https://sing-box.sagernet.org/configuration/shared/v2ray-transport/)
- [hiddify-sing-box (XHTTP reference)](https://github.com/hiddify/hiddify-sing-box)
- [XHTTP overview (Habr)](https://habr.com/en/articles/990208/)

---

## 7. Port reconnaissance and choice of approach (added along the way)

**What the reference `hiddify/hiddify-sing-box` (`transport/v2rayxhttp/client.go`) showed:** in hiddify, XHTTP is NOT built on sing-box primitives, but on a **vendored Xray subtree** under `common/xray/{buf,net,pipe,signal/done,uuid}` + the dependencies `quic-go`, `http3`, `golang.org/x/net/http2`, the `DialerClient`/`XmuxClient` abstraction and the options `option.V2RayXHTTPOptions{ V2RayXHTTPBaseOptions }`. The target interface is simple — `adapter.V2RayClientTransport = { DialContext(ctx) (net.Conn, error); Close() error }` — but the implementation pulls in a lot of transitive code and is tied to the old sing-box version of hiddify.

**Fork in the road (record before the port code):**

- **(A) Faithful vendor.** Move hiddify `common/xray/*` + the `v2rayxhttp` package over as **new files** (namespaced), adapting the imports to v1.13.13. Pro: maximum compatibility with real XHTTP servers, proven code. Con: a larger footprint (but everything is new files → **zero upstream touch zone**, which agrees with the CONSTITUTION). Pulls in `quic-go`/`http3` (partly already in the sing-box go.mod).
- **(B) Lean native.** Write a compact XHTTP client on sing-box primitives (modeled on the in-tree `transport/v2rayhttpupgrade`). Pro: less code, fewer dependencies. Con: more original work and a risk of mismatch with Xray at the edges (`mode=auto`, padding, xmux).

**Recommendation:** **(A)** — project priority no. 2 (correctness/compatibility) outweighs size, and isolation in new files keeps the code rebase-friendly. The footprint is large, but it does not make rebase conflicts more likely.

**Required for acceptance:** a live XHTTP server (Xray) for an end-to-end check — a synthetic `sing-box check` is not enough (XHTTP is under active development, client and server versions must match).
