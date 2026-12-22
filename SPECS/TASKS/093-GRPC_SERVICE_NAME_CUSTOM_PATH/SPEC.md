# SPEC: 093 — GRPC_SERVICE_NAME_CUSTOM_PATH

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) (the files `transport/v2raygrpclite/{client,server}.go`,
`transport/v2raygrpc/{custom_name,server}.go` are upstream; the helper is a fork-native package)

| Field | Value |
|------|----------|
| Type | I (interop) — compatibility with Xray servers whose `serviceName` is set in the form of an absolute path |
| Status | D (done) — units and an h2 stand red/green; not run against a live Xray (checked against the code §1.0); released in `v1.14.1-lx.8` on 2026-09-18 on the owner's word, no complaints; closed by the owner 2026-09-24 |

The gRPC transport (`v2raygrpclite` — what ships in our builds; `v2raygrpc`
under `with_grpc`) could not do a multi-segment path: `service_name: "a/b"` went
onto the wire as `/a%2Fb/Tun`, while an Xray server configured with the form
`"/a/b/Tun"` answered 404 (a strict path comparison). The core follows the Xray
convention: a leading `/` in `service_name` = a custom path (segments are
escaped one by one, the last segment is the stream name); a name without a
leading `/` works as before.

Build tag: none. Scope: client (outbound) and server (inbound, the second priority — the same
convention is needed for lite client↔lite server symmetry and with Xray clients).

---

## Contents

- [1. Problem](#1-problem)
- [2. Requirements](#2-requirements)
- [3. Acceptance criteria](#3-acceptance-criteria)
- [4. Documentation](#4-documentation)
- [5. Boundaries](#5-boundaries)

## 1. Problem

A launcher request of 2026-09-18 (singbox-launcher #130): an Xray server with
`serviceName: "/a/b/Tun"` was unreachable from sing-box. From the 2026-09-03
analysis of the same class of complaints:

- Xray (`transport/internet/grpc/config.go`, checked 2026-09-18 against `main`):

  ```go
  func (c *Config) getServiceName() string {
      if !strings.HasPrefix(c.ServiceName, "/") { return url.PathEscape(c.ServiceName) }   // old form
      lastIndex := strings.LastIndex(c.ServiceName, "/")
      if lastIndex < 1 { lastIndex = 1 }
      rawServiceName := c.ServiceName[1:lastIndex]
      parts := strings.Split(rawServiceName, "/")
      for i := range parts { parts[i] = url.PathEscape(parts[i]) }
      return strings.Join(parts, "/")
  }
  func (c *Config) getTunStreamName() string {
      if !strings.HasPrefix(c.ServiceName, "/") { return "Tun" }
      endingPath := c.ServiceName[strings.LastIndex(c.ServiceName, "/")+1:]
      return url.PathEscape(strings.Split(endingPath, "|")[0])
  }
  ```

  The path on the wire = `"/" + getServiceName() + "/" + getTunStreamName()`.
  The `|…` tail after the stream name is the name of the Xray multi-stream (`TunMulti`); it is not
  supported here and is dropped the same way Xray drops it for `Tun`.

- Our lite client: `RawPath: "/" + url.PathEscape(ServiceName) + "/Tun"` — for
  the old form this matches Xray (`%2F`, the upstream commit d5f94b65b). So the
  proposal "escape per segment unconditionally" is rejected: it would break the
  documented form that works with Xray now.
- Our lite server compares the decoded `request.URL.Path` with `"/" + ServiceName + "/Tun"`.
- The full `v2raygrpc` client (`TunCustomName`) sends a raw `"/" + name + "/Tun"` (without
  escaping — this diverges from Xray for the old form with a slash; it is upstream behavior
  under `with_grpc`, we do not change it in this task).

### 1.0 Check against the Xray and grpc-go code (2026-09-18, from the sources, no live run)

| Side | What it does | Where |
|---|---|---|
| Xray client | `NewStream(…, "/"+getServiceName()+"/"+getTunStreamName())` — already escaped parts go into `:path`, without re-encoding | `transport/internet/grpc/encoding/customSeviceName.go`, `TunCustomName` |
| Xray server | `RegisterGRPCServiceServerX(s, l, getServiceName(), getTunStreamName(), …)` → `grpc.ServiceDesc{ServiceName: <escaped>, StreamName: <stream>}` | `hub.go`, `customSeviceName.go` |
| grpc-go server | `:path` is taken raw (`s.method = hf.Value`), split at the last `/`: before it — the service name, after it — the method; a lookup in the map by string, without decoding | `internal/transport/http2_server.go`, `server.go` `handleStream` |

Consequences:

- the match is decided by byte-for-byte equality of the client's `:path` and the
  server's `"/"+service+"/"+stream` — this is what `TestWirePath` /
  `TestXrayPathInterop` pin (the wire is captured by a bare h2c listener);
- for `/a/b/Tun` grpc-go gets the service `a/b`, the method `Tun` — it matches the Xray registration;
  the edge case `/Tun` gives `//Tun` → an empty service, the method `Tun` — also matches;
- bare grpc-go answers an unknown path with HTTP 200 + `grpc-status: 12 (Unimplemented)`, not 404.
  So the `404 Not Found` from issue #130 comes from a front in front of Xray (nginx `location /xxx/something/Tun`
  or a fallback): nginx matches the location by the decoded URI, and our old
  `/%2Fxxx%2Fsomething%2FTun/Tun` turned into `/xxx/something/Tun/Tun` — missing the location. After
  the fix the path equals the location verbatim;
- the multi mode of the Xray client (`TunMulti`) goes to a different method — our server did not serve it and
  does not serve it (boundaries §5).

What the code check does not give: the behavior of a specific front (nginx/caddy/CDN) and the TLS/ALPN plumbing —
only a live run closes this (§3).

### 1.1 Table of forms (after the fix)

| `service_name` | Path on the wire | Service / stream | Note |
|---|---|---|---|
| `TunService` | `/TunService/Tun` | `TunService` / `Tun` | as now |
| `a/b` | `/a%2Fb/Tun` | `a%2Fb` / `Tun` | as now, = Xray old form |
| `/a/b/Tun` | `/a/b/Tun` | `a/b` / `Tun` | **new**, = Xray custom path |
| `/a/b/Stream` | `/a/b/Stream` | `a/b` / `Stream` | **new**, the stream name comes from the config |
| `/a b/Tun` | `/a%20b/Tun` | `a%20b` / `Tun` | per-segment PathEscape |
| `/a/b/Tun\|TunMulti` | `/a/b/Tun` | `a/b` / `Tun` | the multi tail is dropped, as in Xray |
| `/Tun` | `//Tun` | `` / `Tun` | an Xray edge case (`lastIndex<1 → 1`), repeated verbatim |

## 2. Requirements

1. A fork-native helper `common/grpcname` (a new package, no build tags):
   - `Split(serviceName string) (service, stream string)` — an exact port of the two Xray functions
     above (returns already escaped parts).
   - `RawPath(serviceName string) string` = `"/" + service + "/" + stream`.
   - `Path(serviceName string) string` = `url.PathUnescape(RawPath)` (the decoded form for
     comparison on the server and for `url.URL.Path`); on an unescape error — RawPath as is.
   - `IsCustom(serviceName string) bool` — whether there is a leading `/` (needed by `v2raygrpc`, where the old
     form stays unescaped).
   A table unit for the whole of §1.1, plus `a%2Fb` for the old form.
2. `transport/v2raygrpclite/client.go`: `Path: grpcname.Path(name)`, `RawPath: grpcname.RawPath(name)`
   instead of the current two lines. The marker `// lx: SPEC 093`.
3. `transport/v2raygrpclite/server.go`: `path: grpcname.Path(name)` instead of `"/" + name + "/Tun"`.
   The comparison stays on the decoded `request.URL.Path`. The marker.
   ⚠️ Comparing by `EscapedPath()` is not allowed (tried during implementation): the `with_grpc` client
   sends the old form unescaped (`/a/b/Tun` for `a/b`), and the lite server `a/b` accepts it now —
   a strict comparison would break this pair. The price: the lite server is softer than Xray, a server
   `a/b` and a server `/a/b/Tun` accept the same set of paths.
4. `transport/v2raygrpc/custom_name.go`:
   - `ServerDesc(name)` → for the custom form `ServiceName = service`, `StreamName = stream`;
     for the old form — as now (the raw name, `Tun`).
   - `TunCustomName`: the method = `grpcname.RawPath(name)` for the custom form; for the old form —
     as now (`"/" + name + "/Tun"`, without escaping — upstream behavior).
   The marker. Do not touch `server.go` (it calls `RegisterGunServiceCustomNameServer` → `ServerDesc`).
5. Add nothing to `option`: the form is set by the content of `service_name`, as in Xray.
   Do not introduce validation for a trailing `/` and the like — we repeat Xray, including edge cases.

## 3. Acceptance criteria

- `common/grpcname`: the table unit of §1.1.
- `transport/v2raygrpclite`: an h2 stand "lite client → lite server" on loopback (the model is
  `stream_error_test.go` of the same package, if it has the plumbing; otherwise a minimal
  `httptest`/`net.Pipe` stand): for `service_name` ∈ {`TunService`, `a/b`, `/a/b/Tun`, `/a/b/Stream`}
  the client and server agree (the server does not answer 404 "bad path"); a cross check: client
  `/a/b/Tun` against server `a/b` passes (the server compares the decoded path, §2.3),
  client `/a/b/Stream` against server `/a/b/Tun` → 404. The lite↔lite pair gives no red check (before
  the fix both sides were wrong in the same way), so the red check is on the wire: a bare h2c listener
  captures the client's `:path` and compares it with what Xray computes (`TestWirePath`,
  `TestXrayPathInterop`); before the fix the client sent `/%2Fa%2Fb%2FTun/Tun` instead of `/a/b/Tun`.
  The guard for the old form is `TestOldFormUnchanged` (Path/RawPath byte for byte).
- **A run against a live Xray** (a stand as in [SPEC 083](../083-REALITY_KEY_SHARE/SPEC.md): Xray darwin-arm64 from
  GitHub Releases on loopback, inbound trojan or vless + grpc): a server with
  `serviceName: "/a/b/Tun"` — our lite client with `service_name: "/a/b/Tun"`
  passes, before the fix it gives `v2ray-grpc: unexpected status: 404 Not Found`
  (the symptom of launcher issue #130); regression cases against the same Xray:
  `TunService` and the old form `a/b` (server `serviceName: "a/b"`) work as
  before the fix. The run was not done: `v1.14.1-lx.8` was released on the
  owner's word, the match with Xray was checked against the code (§1.0).
- `go build` with and without `with_grpc`; `go vet` of both packages.
- `sing-box check` on a config with `"service_name": "/a/b/Tun"` passes (there is no validation and there must
  not be).

## 4. Documentation

- `docs-lx/protocols-transports.md` + `.ru.md`: a short subsection "gRPC `service_name`:
  Xray forms" with the table of §1.1 (without the edge case `/Tun`), a note that the `with_grpc` client does not
  escape the old form (upstream).
- The HOTFIXES register: a row [093] — a patch in the upstream lite/grpc files; removal condition —
  upstream accepts the custom path convention (or an equivalent) in `v2raygrpclite`; check the marker
  on every merge. The helper `common/grpcname` is fork-native and is not subject to removal.
- `SPECS/README.md` row 093; changelog `#### v1.14.1-lx.8`; notes `docs-lx/releases/v1.14.1-lx.8.md`.

## 5. Boundaries

- The old form (`TunService`, `a/b`) — byte for byte as now, on both transports.
- The Xray multi-stream (`TunMulti`, the `|…` tail) is not implemented — the tail is dropped.
- XHTTP `path`, `host` and the other transports are not affected.
- The launcher and LxBox may remove their hints/sanitizers for `service_name` (the conversion `/svc/Tun` → `svc`)
  after pinning lx.8: the core now accepts the form `/svc/Tun` directly and gives the same
  wire as `svc`.
