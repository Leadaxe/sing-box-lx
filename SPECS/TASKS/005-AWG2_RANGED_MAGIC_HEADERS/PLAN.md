# PLAN: 005 — AWG2_RANGED_MAGIC_HEADERS

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## 1. Architecture

The lower layer already understands a range (`submodules/wireguard-go`: `device/magic-header.go` + `device/uapi.go` case `"h1".."h4"` → `newMagicHeader("N"/"N-M")`). The task is to carry the spec string from the JSON config to IpcSet. **Only lx-own files** change (`option/wireguard_awg.go`, `transport/wireguard/device_awg.go`) — zero new touches of upstream, the rebase cost does not grow.

The `option.MagicHeader` type is a `string` with canonicalization at parse time:

- `UnmarshalJSON`: JSON number → canonical `"N"`; JSON string → parse `"N"`/`"N-M"` (uint32, start ≤ end), canonicalization (`N-N` → `N`, whitespace trimmed); number `0` / string `""`/`"0"` → unset (`""`) — keeps the previous omitempty semantics of zero.
- `MarshalJSON`: a single value → JSON number (type fidelity with the old `uint32`), a range → JSON string.
- A string base ⇒ the type is comparable, `IsSet()` (`o != AmneziaWGOptions{}`) works; the zero value `""` = unset.
- Repeated validation in `awgIpcLines` with the key name in the error (`E.Cause(err, "h1")`) — also covers programmatically built options (libbox/launcher bypassing JSON).

## 2. Changed / new files

| File | Type | Changes |
|------|------|---------|
| `option/wireguard_awg.go` | lx-own | `H1..H4 uint32` → `MagicHeader`; type + Unmarshal/Marshal/Validate |
| `option/wireguard_awg_test.go` | **new** | unmarshal number / string / range / errors; marshal round-trip; IsSet |
| `transport/wireguard/device_awg.go` | lx-own | `writeUint("h1"…)` → write the magic spec with validation; unset → do not emit |
| `transport/wireguard/device_awg_test.go` | **new** (`//go:build with_awg`) | ipc strings: single values, range, plain WG = `""` |
| `lx-test/config/awg2_ranged.json` | **new** | check fixture with ranged H1–H4 (fake keys) |
| `docs-lx/lx-config.md` | docs | `h1`–`h4`: `int \| "min-max"`, example, awg.conf mapping |
| `SPECS/README.md` | docs | row 005 in the roadmap |

## 3. Upstream touch zone (for the rebase)

**Nothing new.** Both changed Go files are lx-own (created in [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md)), upstream files are not touched, `// lx:` zones do not grow. The vendored `submodules/wireguard-go` does not change.

## 4. Order of work

1. `option`: the `MagicHeader` type + field replacement + tests.
2. `transport/wireguard`: emit the spec string + tests (under `with_awg`).
3. Fixture `awg2_ranged.json`; `go build` (with and without tags), `go vet`, `go test`, `sing-box check` of both AWG fixtures.
4. Docs + roadmap.
5. Live/handshake acceptance (config with real keys — only in temporary files, as in [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md)).
6. REPORT, status C, tag `v1.13.13-lx.6`.

## 5. Risks

- **Marshal compatibility**: code that serializes options back to JSON (`sing-box format`, export from the launcher) must get a number for single values — covered by the MarshalJSON logic + a round-trip test.
- **`"h1": 0` / `"0"`**: the previous "0 = not set" semantics (omitempty on the uint32 zero value) is kept by canonicalizing to `""`.
- **An error without the field name** at JSON parse time — covered by the duplicate validation in `awgIpcLines` with the key and a test of the error text.
