# SPEC: 156 — RECORD_FRAGMENT_EXPLICIT_FALSE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [019-SNIFF_GUARD](../../FEATURES/019-SNIFF_GUARD/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — the config could not tell an explicit `false` from an absent key, so a node could not opt out of a split the core makes for it ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)) |
| Status | D (done) — released in `v1.14.4-lx.34`; code and units 2026-11-12; the field check awaits an answer in LxBox#215; closed by the owner 2026-11-14 |
| Source | [LxBox#215](https://github.com/Leadaxe/LxBox/issues/215): MASQUE `h2` through `detour` → a group with a single `direct` hangs with `context deadline exceeded`; without a detour and on `h3` it works. Owner's decision 2026-11-12: a `*bool` on `record_fragment` itself ("more native for users"), not a separate lx field |
| Build tag | — (the shared TLS layer) |

## 1. Problem

The core can split the ClientHello of a node that did not ask for it: `lx.sniff_guard`
([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)) does so on a path with a sniffer. A node
whose ClientHello must stay whole says it with `"record_fragment": false`, and with a plain `bool`
that is the same as an absent key.

This is needed when a ClientHello cut into several TLS records is dropped by DPI. How it was found
is in [HISTORY.md](HISTORY.md).

## 2. Solution

- `OutboundTLSOptions.RecordFragment` — `*bool` (`option/tls.go`, `// lx: SPEC 156`).
  Key absent → `nil` → the node made no choice. Explicit `false` or `true` → the node's choice.
- The Go engines (`common/tls/std_client.go`, `utls_client.go`; REALITY goes through the latter) keep
  the choice in `fragmentChosen`: `fragment: true` or `RecordFragment != nil`. Without `override`
  `lx.sniff_guard` leaves such a node alone, and its handshake is not counted into the path label;
  with `override: true` the guard decides for it too. The core has no split of its own under
  `detour`: without the `lx.sniff_guard` block a node is split only by its own keys.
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
| `common/tls/std_client.go`, `utls_client.go`, `system_client.go` | reading through `RecordFragmentEnabled()`; in the first two also `fragmentChosen` ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) zone) |
| `protocol/naive/outbound.go` | the same |
| `common/tls/windows_client_test.go` | `RecordFragment: lxBoolPtr(true)` |
| lx files | `option/tls_lx.go`, `protocol/masque/legacy_options_lx.go`, tests |

On a merge: if upstream adds a new reader of `options.RecordFragment` as a `bool`, the build
breaks: a `*bool` in a boolean context does not compile.

## 4. Verification

- `common/tls/record_fragment_lx_test.go`, `TestRecordFragmentJSON`: `{}` / `false` / `true` decode
  distinguishably and survive a round trip.
- `common/tls/sniff_guard_lx_test.go`: `TestLxSniffGuardExplicitFalseWins` — the guard leaves a node
  with an explicit `false` alone, `TestLxSniffGuardOverride` — `override: true` decides for it,
  `TestLxSniffGuardNoDetourDefault` — an absent key is no choice and no split.
- `go test` `./common/tls ./protocol/masque ./option` under `LX_TAGS` ✅; `go build ./...` under
  `LX_TAGS` ✅; `GOOS=windows go vet ./common/tls` ✅.
- Field check: none; LxBox#215 awaits the reporter's answer.

## 5. Removal condition

Together with `lx.sniff_guard` ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)), or if upstream makes the field three-valued itself.

## 6. Out of scope

- The LxBox UI (a "no fragmentation" switch) — on the app side.
- The "whole ↔ cut" retry — `lx.sniff_guard`, [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md).
