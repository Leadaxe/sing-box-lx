# SPEC: 105 — VISION_OVER_VLESS_ENCRYPTION

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [VLESS_ENCRYPTION](../../FEATURES/012-VLESS_ENCRYPTION/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — a gap between our encryption layer ([SPEC 032](../032-VLESS_ENCRYPTION_MLKEM768/SPEC.md)) and Vision from sing-vmess |
| Status | D (done) — unit test and guard test in `protocol/vless/encryption/lx_vision_test.go` (red-check: the error of §1), stand §4 item 4 is green; shipped in `v1.14.2-lx.3`; closed by the owner 2026-11-14 |
| Branch | `lx` |
| Base | `16de9e9ad` (`v1.14.2-lx.2`) |
| Issue | [#29](https://github.com/Leadaxe/sing-box-lx/issues/29) |
| Related | [032](../032-VLESS_ENCRYPTION_MLKEM768/SPEC.md) (encryption layer) |

The report came from the LxBox side on 2026-09-25: subscription nodes with `flow: xtls-rprx-vision` and `encryption: mlkem768x25519plus…` at the same time do not connect, neither on `tcp`+REALITY nor on `xhttp`+REALITY. Vision without encryption and encryption without Vision from the same provider work. The stand and credentials are in `config.d/vision-over-vless-encryption/` (outside git).

---

## 1. Defect

`protocol/vless/outbound.go` wraps the transport conn in `*encryption.CommonConn` before the VLESS client, and in `vless.Client.prepareConn` this conn arrives as `tlsConn`. `NewVisionConn` from sing-vmess v0.2.8 (`vless/vision.go`) looks for TLS under itself through the `tlsRegistry` registry, which holds only `*tls.Conn` and utls. `CommonConn` is not there, so the connection fails at once:

```
initialize vision: vision: not a valid supported TLS connection: *encryption.CommonConn
```

## 2. How Xray does it (the reference)

References to `xray-core` are from the go.mod cache (`v1.260327.1-0.20260901045710-cd4ce973e9f6`).

- `proxy/vless/outbound/outbound.go`: for Vision on top of encryption, `input` and `rawInput` are taken by reflect from `*encryption.CommonConn`, the same way as from `tls.Conn`. The fields with these names exist in `CommonConn` for the sake of Vision.
- `proxy/proxy.go`, `UnwrapRawConn`: direct write and read, after Vision has seen the inner TLS 1.3, go to `commonConn.Conn`, that is, to the layer under encryption. The outer TLS/REALITY is not stripped (the `isEncryption` flag). If there is an `XorConn` under encryption, the bytes go into it.
- Any transport, `xhttp` too. A non-RAW transport and `XorConn` only forbid kernel splice (`CanSpliceCopy = 3`); direct copying stays.

Our `protocol/vless/encryption/common.go` repeats the Xray structure: the fields `rawInput bytes.Buffer` and `input bytes.Reader` are already in place.

## 3. Solution

One entry in the sing-vmess `tlsRegistry` for `*encryption.CommonConn`:

- `netConn` = `commonConn.Conn` (the layer under encryption, as in Xray's `UnwrapRawConn`);
- `reflectType` = `reflect.TypeOf(commonConn).Elem()`, `reflectPointer` = the address of `commonConn`.

The registry is unexported, so access goes through `//go:linkname` to the variable `github.com/sagernet/sing-vmess/vless.tlsRegistry` from the new lx file `protocol/vless/encryption/lx_vision.go`. The Go 1.23 restriction on pull-linkname concerns only the standard library; the `-checklinkname=0` flag is not needed. The package imports `sing-vmess/vless`, so its `init` with the base entries runs before ours.

Upstream files and sing-vmess do not change, nor do the wire format and options.

Rejected:
- a sing-vmess fork — a fifth fork submodule for a single entry;
- our own Vision implementation — a copy of someone else's code.

## 4. Acceptance criteria

1. Unit: `vless.NewVisionConn` accepts `*encryption.CommonConn`, and `input`/`rawInput` point at the fields of this conn. Red-check: without the registry entry — the error from §1.
2. A guard test on the name and type of `tlsRegistry`: on a sing-vmess bump where the registry is renamed or changes its signature, the build or the test fails, instead of Vision silently breaking.
3. `go test ./protocol/vless/...`, `go vet`, gofmt, the build `make -f Makefile.lx lx-build`.
4. The stand `config.d/vision-over-vless-encryption/`: ports 20801 and 20802 (Vision + encryption; tcp and xhttp) return 204; 20804–20806 do not break; 20803 (no flow) stays ❌, the server requires Vision.

Result of 2026-09-25 (Mac, the `lx-build` binary with the fix): 20801 and 20802 — 204 over HTTP and HTTPS, three attempts out of three; a 20 MB download over HTTPS through both ports passes (direct copy mode after the inner TLS 1.3); 20804–20806 — 204; 20803 — ❌. Items 1–3 are done.

## 5. What to watch

- A sing-vmess bump: the name and signature of `tlsRegistry`, the choice of fields by the names `input`/`rawInput`. Caught by the guard test of §4 item 2.
- Merging [SPEC 032](../032-VLESS_ENCRYPTION_MLKEM768/SPEC.md) with Xray: if the `CommonConn` fields are renamed, Vision gets zero offsets. Caught by the unit test of §4 item 1.
- We do not use kernel splice, so the Xray restriction `CanSpliceCopy = 3` for `XorConn` and a non-RAW transport does not need to be carried over.
