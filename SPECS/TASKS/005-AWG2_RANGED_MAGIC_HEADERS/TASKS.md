# TASKS — 005-AWG2_RANGED_MAGIC_HEADERS

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

## Options
- [x] `option/wireguard_awg.go`: type `MagicHeader` (string-based, comparable) — UnmarshalJSON (number + `"N"`/`"N-M"`), MarshalJSON (number ↔ string), validation of uint32 / start ≤ end
- [x] `H1..H4` → `MagicHeader`; `IsSet()` works as before
- [x] `option/wireguard_awg_test.go`: number / numeric string / range / errors (start > end, > uint32, garbage, negative); marshal round-trip; `0` → unset

## Device
- [x] `transport/wireguard/device_awg.go`: `h1..h4` → spec string via the writeStr path; validation with the key name; unset → do not emit
- [x] `device_awg_test.go` (`with_awg`): `\nh1=43613244-384550127`; single values as before; plain WG → `""`

## Checks
- [x] `lx-test/config/awg2_ranged.json` (fake keys) + `sing-box check` of both AWG fixtures
- [x] Build with and without tags; `go vet`; `go test` of the affected packages
- [x] Existing AWG fixtures (`awg2_basic.json`) do not break

## Acceptance
- [x] Live/handshake test against an awg2 server with a ranged config (uapi accepted the strings without an IpcError, handshake + traffic passed); secrets only in temp files, wiped

## Documentation and closing
- [x] `docs-lx/lx-config.md`: `h1`–`h4` `int | "min-max"`, no-overlap, example with a range, awg.conf mapping
- [x] `SPECS/README.md`: row 005 in the roadmap
- [x] IMPLEMENTATION_REPORT.md, DoD checklist, status → `C` (SPEC.md header + Roadmap)
- [x] Tag `v1.13.13-lx.6` → `lx-release.yml` (desktop + AAR)
