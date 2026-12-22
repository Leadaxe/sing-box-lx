# SPEC: 005 — AWG2_RANGED_MAGIC_HEADERS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) |
| Status | C (complete) |

Support ranged magic headers of AmneziaWG 2.0 (`H1`–`H4` of the form `N-M`) in the sing-box-lx config. Only the option → IpcSet layer; the protocol layer (vendored `Leadaxe/wireguard-go`) already handles ranges.

---

## 1. Problem / context

- Before this task the core did not accept awg2 exports with ranged magic headers. The live configs that LxBox imports contain H fields in the AWG 2.0 format — a range instead of a number:
  ```ini
  H1 = 43613244-384550127
  H2 = 826869626-2105069164
  ```
- The vendored merged fork `submodules/wireguard-go` already handles ranges: `UintRange.FromString` in `device/noise-types.go` accepts `"N"` and `"N-M"` (uint32, start ≤ end); `device/uapi.go` case `"h1".."h4"` parses the value through it.
- The core's glue layer did not pass a range:
  - `option/wireguard_awg.go`: `H1..H4 uint32` — a range could not be expressed, the JSON string `"h1": "N-M"` did not unmarshal;
  - `transport/wireguard/device_awg.go`: `writeUint("h1", o.H1)` — only a single number went to IpcSet.

## 2. Goal

A wireguard endpoint config with `"h1": "43613244-384550127"` (and single `"h1": 1234567890` as before) parses, passes `sing-box check`, and the range spec string reaches the device's uapi without an IpcError.

## 3. Requirements

### 3.1 Options (`option/wireguard_awg.go`)
- `H1..H4` → a "number-or-range" type (`MagicHeader` based on string):
  - `UnmarshalJSON`: accepts a JSON number (backward compatibility — existing configs with `"h1": 1234567890` are read unchanged) and a JSON string `"N"` / `"N-M"`;
  - validation: both parts are uint32, start ≤ end; garbage → an explicit error with the field name;
  - `MarshalJSON`: a single value → number (type fidelity as before), a range → string;
  - the type is comparable — `IsSet()` (`o != AmneziaWGOptions{}`) keeps working.

### 3.2 Device (`transport/wireguard/device_awg.go`)
- `h1..h4` are emitted as a spec string (the `writeStr` path), unset → do not emit.
- The guarantee "plain WG yields a byte-identical config" is kept.

### 3.3 Documentation (`docs-lx/lx-config.md`)
- `h1`–`h4`: `int | "min-max"` + an example with a range; update the table and the awg.conf mapping.

## 4. Acceptance criteria

- Tests: unmarshal number / numeric string / range / errors (start > end, > uint32, garbage); ipc strings with a range (`\nh1=43613244-384550127`); existing AWG fixtures do not break.
- `sing-box check` accepts a config with ranged H1–H4.
- A live test against an awg2 server with a ranged config (the lx-test infrastructure from [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md)), or at least a handshake check that uapi accepts the set strings without an IpcError.
- Build without `with_awg`: upstream behavior, AWG fields → an explicit error (as before).
- `go vet`, tests of the affected packages — green.

## 5. Out of scope

- The vendored `submodules/wireguard-go` — ranges are already supported. One overflow bug
  in the value generator, today `UintRange.PickOne` (the full range `0-4294967295` → `uint32` wrap →
  `rand.Int(0)` panic) was fixed in [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md);
  nothing else in the fork is touched.
- Re-pinning `app/android/libbox.version` in the launcher — a task on the LxBox side.
- Ranges for S1–S4/Jc — they do not exist in the AWG 2.0 format (only H1–H4).

## 6. Release

Tag `v1.13.13-lx.6`, AAR via `lx-release.yml`.
