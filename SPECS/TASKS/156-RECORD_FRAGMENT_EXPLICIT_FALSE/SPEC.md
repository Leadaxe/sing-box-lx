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
([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)) does so on a path with a sniffer. A node whose ClientHello must stay whole says it with
`"record_fragment": false`.

On the 1.15 line upstream folded the split into one key, `fragment: "segment" | "disorder" | "record"`,
and reads the old `record_fragment` as a plain `bool`: `true` becomes `"record"`, and `false` is the
same as an absent key. The node's request is lost.

The request matters when a ClientHello cut into several TLS records is dropped by DPI. How it was
found is in [HISTORY.md](HISTORY.md).

## 2. Solution

- `OutboundTLSOptions.UnmarshalJSONContext` (`option/tls.go`) reads `record_fragment` into a
  `*bool` and sets the flag `RecordFragmentSetLx` when the key is present, `false` included. A `true`
  goes on to upstream's `mergeRecordFragment`: `"record"` with a deprecation warning, a load error
  together with `fragment`.
- `FragmentChosenLx()` (`option/tls_lx.go`) — the node made a choice: any `fragment` method, or
  `record_fragment` present. The Go engines (`common/tls/std_client.go`, `utls_client.go`; REALITY goes
  through the latter) keep it in `fragmentChosen`. Without `override` `lx.sniff_guard` leaves such a node
  alone, and its handshake is not counted into the path label; with `override: true` the guard decides for
  it too.
- `RecordFragmentChosenLx()` — the choice is about records: `fragment: "record"`, or `record_fragment`
  present. `box_lx.go` hands it to `lx.detour`: when the filter drops the node's `segment` or `disorder`
  split, the choice about records stays.
- `MarshalJSON` (`option/tls_lx.go`) writes an explicit `false` back: the options go through a marshal
  and an unmarshal before the client is built, and the running-config export and lxd keep the key.
- The core has no split of its own under `detour`: without the `lx.sniff_guard` block a node is split
  only by its own keys.

Rejected: a separate lx field (`detour_fragment`) — cheaper on merges, but the user expects to express
this with the same key.

## 3. Touched files (merge zone)

| File | What |
|---|---|
| `option/tls.go` | the field `RecordFragmentSetLx`; in `UnmarshalJSONContext` a `*bool` instead of upstream's `bool` and two lines around it, all marked `// lx: SPEC 156` |
| `common/tls/std_client.go`, `utls_client.go` | `fragmentChosen` ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) zone) |
| lx files | `option/tls_lx.go`, `box_lx.go`, tests |

On a merge: when upstream removes the deprecated `record_fragment` (announced for 1.17), the key and the
flag stay ours or give way to a value of `fragment` that means "whole".

## 4. Verification

- `common/tls/record_fragment_lx_test.go`, `TestRecordFragmentJSON`: an absent key, `false` and `true`
  decode distinguishably and survive a round trip.
- `common/tls/sniff_guard_lx_test.go`: `TestLxSniffGuardExplicitFalseWins` — the guard leaves a node with
  an explicit `false` alone, `TestLxSniffGuardOverride` — `override: true` decides for it,
  `TestLxSniffGuardNoDetourDefault` — an absent key is no choice and no split.
- Field check: none; LxBox#215 awaits the reporter's answer.

## 5. Removal condition

Together with `lx.sniff_guard` ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)), or if upstream gets a value that asks for a whole ClientHello.

## 6. Out of scope

- The LxBox UI (a "no fragmentation" switch) — on the app side.
- The "whole ↔ cut" retry — `lx.sniff_guard`, [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md).
