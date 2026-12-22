# SPEC: 156 — RECORD_FRAGMENT_EXPLICIT_FALSE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [019-SNIFF_GUARD](../../FEATURES/019-SNIFF_GUARD/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — a debt of [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) §3 item 3: it was impossible to opt out of auto-fragmentation under `detour` |
| Status | D (done) — released in `v1.14.4-lx.34`; code and units 2026-11-12; the field check awaits an answer in LxBox#215; closed by the owner 2026-11-14 |
| Source | [LxBox#215](https://github.com/Leadaxe/LxBox/issues/215): MASQUE `h2` through `detour` → a group with a single `direct` hangs with `context deadline exceeded`; without a detour and on `h3` it works. Owner's decision 2026-11-12: a `*bool` on `record_fragment` itself ("more native for users"), not a separate lx field |
| Build tag | — (the shared TLS layer) |

> 🔀 **The 1.15 line:** the TLS split of a node is one key, `fragment: "segment" | "disorder" | "record"`; `fragment: true` and `record_fragment: true` are still read as `segment` and `record`, with a deprecation warning (`option/tls.go`). An explicit `record_fragment: false` is kept as the node's choice: the flag `RecordFragmentSetLx` instead of a `*bool`, written back on a round trip (`option/tls_lx.go`). The default under `detour` this task argued with is gone on both lines ([060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) §1); the explicit `false` now holds back `lx.sniff_guard`. The spec below describes the 1.14 line at the time of the task.

## 1. Problem

[SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) turns `record_fragment` on by default when a TLS outbound dials through `detour`,
and there was no way to turn it off. The field was a `bool`, so an explicit `"record_fragment": false` was
indistinguishable from an absent key, and the default turned on anyway.

This is needed when a ClientHello cut into several TLS records is dropped by DPI, and there is no PMTU black hole
on the path, which is the reason the default exists. In LxBox#215 the detour leads to `direct`: without a
detour the ClientHello goes as one record and passes, with a detour it is cut and, by hypothesis,
dropped (confirmation was requested from the reporter).

## 2. Solution

- `OutboundTLSOptions.RecordFragment` — `*bool` (`option/tls.go`, `// lx: SPEC 156`).
  Key absent → `nil` → the [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) default. Explicit `false` → the user's choice, the default does not
  touch it. Explicit `true` — as before.
- `applyDetourFragmentDefault` (`common/tls/client.go`) counts `fragment: true` or
  `RecordFragment != nil` as a choice.
- Readers need only the resulting on/off — they go through
  `OutboundTLSOptions.RecordFragmentEnabled()` (`option/tls_lx.go`).
- JSON round-trip keeps an explicit `false` (`omitempty` on a pointer does not drop
  `false`) — the running-config export and lxd do not lose the option.

Rejected: a separate lx field (`detour_fragment`) — cheaper on merges (one line in an
upstream file), but the user expects to express this with the same key.

## 3. Touched files (merge zone)

| File | What |
|---|---|
| `option/tls.go` | field type `bool` → `*bool`, trailing `// lx: SPEC 156` (no alignment shift) |
| `common/tls/std_client.go`, `utls_client.go`, `system_client.go` | reading through `RecordFragmentEnabled()` |
| `protocol/naive/outbound.go` | the same |
| `common/tls/windows_client_test.go` | `RecordFragment: lxBoolPtr(true)` |
| `common/tls/client.go` | the default condition ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) zone) |
| lx files | `option/tls_lx.go`, `protocol/masque/legacy_options_lx.go`, tests |

On a merge: if upstream adds a new reader of `options.RecordFragment` as a `bool`, the build
breaks: a `*bool` in a boolean context does not compile.

## 4. Verification

- `common/tls/detour_fragment_lx_test.go`: the case "explicit `false` under a detour stays `false`",
  `TestRecordFragmentJSON` — `{}` / `false` / `true` decode distinguishably and survive a
  round trip.
- `go test` `./common/tls ./protocol/masque ./option` under `LX_TAGS` ✅; `go build ./...` under
  `LX_TAGS` ✅; `GOOS=windows go vet ./common/tls` ✅.
- Field check: LxBox#215 — `"record_fragment": false` with a detour to `direct` after the reporter
  confirms the hypothesis.

## 5. Removal condition

Together with [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md), or if upstream makes the field three-valued itself.

## 6. Out of scope

- The LxBox UI (a "no fragmentation under detour" switch) — on the app side.
- A "whole ↔ cut" retry — not done: a failure is indistinguishable from a dead node, a retry is possible
  only after a timeout of 12–17 s (discussion with the owner 2026-11-12).
