# TASKS — 002-XHTTP_CLIENT_TRANSPORT

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

## v2 — full client support (branch `lx-1.14-xhttp-full`)

### Audit (basis of the spec) — ✅ done
- [x] Audit of Xray-core `transport/internet/splithttp` + sing-box-extended `transport/v2rayxhttp`/`option`
- [x] Adversarial verification of each of the 16 parameters against the source
- [x] Parameter map → [PARAM_MAP.md](PARAM_MAP.md) (client/server, defaults, on-wire, implementation notes)
- [x] Classification: 12 client parameters + 2 tuning bonuses are implemented; 4 server-only ones — accept-but-ignore

### Spec (branch `lx-1.14`) — ✅ done
- [x] `SPEC.md` (minimal) → `SPEC_v1.md` (history preserved)
- [x] New full `SPEC.md` + `PARAM_MAP.md` — commit `cafbe546`

### Options — ✅ done
- [x] `option/v2ray_xhttp.go`: +20 fields in `V2RayXHTTPOptions` (placement/key/obfs/tuning + server-only)
- [x] Range fields as the string `"min-max"` (there is no `badoption.Range` in `sing`; decision in SPEC §4.1)
- [x] `option/v2ray_transport.go` already passes the whole `XHTTPOptions` through (no new edits)

### Transport — ✅ done
- [x] `meta.go`: the placement engine `applyMeta`, `normalizeMeta` (mode gates, defaults), uplink-data assembly
- [x] `xpadding.go`: the obfs engine `applyXPadding`, `repeat-x` + `tokenish` (HPACK-Huffman tuning)
- [x] `client.go`: `meta`/`paddingRange`, `NewClient`→`normalizeMeta`, `baseURL`+`newRequest(...)`
- [x] `conn.go`: dial functions for the new signature; `packetConn.Write` (splitting + throttling + placement)

### Checks — ✅ done
- [x] `xhttp_test.go` + `url_test.go`: 16 test functions (placement/uplink/obfs/tokenish/validation/regression)
- [x] `go test -tags with_xhttp ./transport/v2rayxhttp/` → 16/16 PASS
- [x] `lx-test/config/xhttp_obfs_full.json` + `./sing-box check` → PASS (all 3 xhttp configs)
- [x] `make -f Makefile.lx lx-build` → ok; `go vet`/`gofmt` → clean; tagged/untagged build → ok
- [x] Negative: without `with_xhttp` → `unknown transport type: xhttp`

### Live verification
- [x] **The default path is live-confirmed** on real nodes (igareck/vpn-configs): 4 live XHTTP servers,
  packet-up + stream-one(reality), a 1 MB download through the server IP — closes the stream-one TODO from [SPEC 011](../011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.md)
- [x] **Live obfs/placement** against a server *configured* for obfs (public nodes on defaults do not count) — not done, dropped by the owner on 2026-09-24: obfs in the field has had no complaints

### Closure
- [x] IMPLEMENTATION_REPORT.md (v2 section)
- [x] Merge of branch `lx-1.14-xhttp-full` → `lx-1.14` (by the user's decision) — merged, the branches are historical

---

## v1 (history) — Complete

### Registry refactor (upstream touch) — ✅
- [x] `transport/v2ray/registry.go`: the registry + `RegisterClient` — commit `e111f800`
- [x] `// lx:` edit of `NewClientTransport` — lookup instead of `switch` — commit `2d97ff56`

### Options / constant / client — ✅
- [x] `V2RayTransportTypeXHTTP="xhttp"` — `2d97ff56`
- [x] lean-native client (`client.go`/`conn.go`/`register.go`) — `d1b434fc`
- [x] padding in Referer, sessionId path layout, stream-one bare-path fix ([task 011](../011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.md)) — `5a398a5e`
- [x] Live packet-up/auto against Xray/3x-ui (see IMPLEMENTATION_REPORT v1)
