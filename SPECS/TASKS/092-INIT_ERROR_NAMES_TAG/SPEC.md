# SPEC: 092 — INIT_ERROR_NAMES_TAG

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) (the upstream file `box.go`, the change is held under the register rule)

| Field | Value |
|------|----------|
| Type | I (improvement) — observability of configuration errors for consumer apps (LxBox, the launcher) |
| Status | C (complete) — a guard test in `lx-test/initerr`; released in `v1.14.1-lx.7`, text checked on the binary from the release |

A core failure on a config names the element only by index: `initialize outbound[0]: invalid short_id`.
LxBox and the launcher show the core's text as is, and the index tells the user nothing —
their subscription has a hundred nodes with tags, not with numbers. A wish from LxBox of 2026-09-18 after
accepting lx.5. We add the type and tag to the index, in the form of the logger name: `initialize outbound[0]
vless[proxy-de-1]: invalid short_id`.

Build tag: none. Scope: `box.New` — all six indexed initialization loops.

---

## 1. Problem

`box.go`, six loops `for i, … := range options.<Kind>` with the error
`E.Cause(err, "initialize <kind>[", i, "]")`:

| Line | Kind | The logger that is already created with the type and tag |
|---|---|---|
| ~294 | DNS server | `dns/<type>[<tag>]` |
| ~324 | endpoint | `endpoint/<type>[<tag>]` |
| ~343 | inbound | `inbound/<type>[<tag>]` |
| ~361 | service | `service/<type>[<tag>]` |
| ~387 | outbound | `outbound/<type>[<tag>]` |
| ~405 | certificate provider | `certificate-provider/<type>[<tag>]` |

In each loop `tag` is already computed (an explicit tag or the index as a string) and `Type` is at hand —
the error just does not use them. Apps get the text through `libbox` (`checkConfig`,
`Start`) and through `lxd apply`; both show it to the user verbatim (LxBox §455,
the launcher).

## 2. Requirements

1. In each of the six places: `E.Cause(err, "initialize <kind>[", i, "] ", <Type>, "[", tag, "]")`.
   The prefix `initialize <kind>[<i>]` is **kept verbatim** — existing parsers may
   match on it; the only new part is the tail ` <type>[<tag>]` before the colon.
   Example: `initialize outbound[0] vless[proxy-de-1]: invalid short_id`. Without an explicit
   tag the tail gives `vless[0]` — the type is useful anyway.
2. One marker `// lx: SPEC 092` above the first of the six places and a short comment
   that the format repeats the logger name; on the other five — a short `// lx: SPEC 092`.
3. Touch nothing else in `box.go` (the file carries seams of other SPECs).
4. Do not change the word "kind" in the prefix (`DNS server`, `certificate provider` — as in
   upstream, including case).

## 3. Acceptance criteria

- The guard test `lx-test/initerr/init_error_names_tag_lx_test.go` (a package inside the main
  module, like `lx-test/startclose`; the context via `include.Context`): `box.New` on a
  config with a `vless` outbound, tag `proxy-de-1`, a REALITY `short_id` of 18 hex →
  the error contains `initialize outbound[0] vless[proxy-de-1]: ` and `invalid short_id`;
  the second case without a tag → `outbound[0] vless[0]`; the third case — an inbound with a deliberately
  broken option (for example `mixed` with `listen_port` out of range or `tls.enabled` without a
  certificate) → `initialize inbound[0] mixed[<tag>]`. The build tags of the test are those
  needed by the chosen protocols (`with_utls` for REALITY).
- `sing-box check` on such a config prints the new text.
- The `common/tls`, `protocol/tuic`, `protocol/masque` tests do not depend on this text
  (they check constructor errors, not `box.New`) — run them to be sure.

## 4. Boundaries

- The logger format, the Clash API, gRPC/lxd, libbox signatures do not change.
- Errors without an index (`initialize router`, `create log factory`, …) are not touched.
- Errors **inside** constructors (`invalid short_id`, `unknown udp_relay_mode: …`)
  are not changed — the tag is added by the wrapper in `box.New`, not in every protocol.

## 5. Removal condition (HOTFIXES register)

Upstream includes the type/tag in the `box.New` initialization error text (in any form). The file
is upstream, six lines next to the loggers — on a `upstream/stable` merge check the marker
and the `lx-test/initerr` guard test.
