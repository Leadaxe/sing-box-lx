# SPEC: 005 — AWG2_RANGED_MAGIC_HEADERS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) |
| Status | C (complete) |

Support ranged magic headers of AmneziaWG 2.0 (`H1`–`H4` of the form `N-M`) in the sing-box-lx config.
The task was the option layer only: the protocol code of that time, the `wireguard-go` fork, already
handled ranges. On the 1.15 line the headers are applied by our own layer (§3.2).

---

## 1. Problem / context

- Before this task the core did not accept awg2 exports with ranged magic headers. The live configs that LxBox imports contain H fields in the AWG 2.0 format — a range instead of a number:
  ```ini
  H1 = 43613244-384550127
  H2 = 826869626-2105069164
  ```
- The `wireguard-go` fork of that time already handled ranges: `UintRange.FromString` in `device/noise-types.go` accepts `"N"` and `"N-M"` (uint32, start ≤ end); `device/uapi.go` case `"h1".."h4"` parses the value through it.
- The core's glue layer did not pass a range:
  - `option/wireguard_awg.go`: `H1..H4 uint32` — a range could not be expressed, the JSON string `"h1": "N-M"` did not unmarshal;
  - `transport/wireguard/device_awg.go`: `writeUint("h1", o.H1)` — only a single number went to IpcSet.

## 2. Goal

A wireguard endpoint config with `"h1": "43613244-384550127"` (and single `"h1": 1234567890` as before) parses, passes `sing-box check`, and the messages go out with a type word from the range.

## 3. Requirements

### 3.1 Options (`option/wireguard_awg.go`)
- `H1..H4` → a "number-or-range" type (`MagicHeader` based on string):
  - `UnmarshalJSON`: accepts a JSON number (backward compatibility — existing configs with `"h1": 1234567890` are read unchanged) and a JSON string `"N"` / `"N-M"`;
  - validation: both parts are uint32, start ≤ end; garbage → an explicit error with the field name;
  - `MarshalJSON`: a single value → number (type fidelity as before), a range → string;
  - the type is comparable — `IsSet()` (`o != AmneziaWGOptions{}`) keeps working.

### 3.2 The layer (`transport/wireguard/awg_layer.go`)
- `newAWGLayer` parses `h1..h4` into ranges when the endpoint is built; an unset one stands at the standard type, 1–4. Ranges that overlap are an error naming both keys, for example `h1 and h4 must not overlap`: with an overlap the kind of a message could not be told on receive.
- On the way out a type word is picked from the range for every message, on the way in the word has to fall into the range of its kind.
- An endpoint without AWG fields has no layer and stays plain WireGuard.

### 3.3 Documentation (`docs-lx/lx-config.md`)
- `h1`–`h4`: `int | "min-max"` + an example with a range; update the table and the awg.conf mapping.

## 4. Acceptance criteria

- Tests: unmarshal number / numeric string / range / errors (start > end, > uint32, garbage) — `option/wireguard_awg_test.go`; an invalid header and an overlap name the key (`TestAWGLayerInvalidHeader`, `TestAWGLayerHeadersOverlap`); existing AWG fixtures do not break.
- `sing-box check` accepts a config with ranged H1–H4 (`lx-test/config/awg2_ranged.json`).
- Traffic both ways with ranged headers against the `wireguard-go` fork: `TestAWGAgainstReference`, among the profiles — ranges without padding, headers in another order, headers with the top bit.
- Build without `with_awg`: upstream behavior, AWG fields → an explicit error (as before).
- `go vet`, tests of the affected packages — green.

## 5. Out of scope

- The value generator. In the fork the full range `0-4294967295` overflowed `uint32` and panicked, fixed in
  [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md); the layer picks with `Range.Pick` of the `sing-wireguard`
  fork, which counts the span in 64 bits.
- Re-pinning `app/android/libbox.version` in the launcher — a task on the LxBox side.
- Ranges for S1–S4/Jc — they do not exist in the AWG 2.0 format (only H1–H4).

## 6. Release

Tag `v1.13.13-lx.6`, AAR via `lx-release.yml`.
