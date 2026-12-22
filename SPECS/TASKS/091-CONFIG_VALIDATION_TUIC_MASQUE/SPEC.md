# SPEC: 091 — CONFIG_VALIDATION_TUIC_MASQUE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) (§1, an upstream file) ·
[MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md) (§2, a fork-native package)

| Field | Value |
|------|----------|
| Type | B (bug) — two config validation holes, found by the DRIFT inventory of the launcher contract (DRIFT 131 §8.3) |
| Status | C (complete) — red/green units; released in `v1.14.1-lx.6`, error texts checked on the binary from the release. An open owner question (does not block closing): whether to soften the tuic part to a WARN |

The core gave no error for a wrong `udp_relay_mode` of `tuic` and gave different
texts for `masque` without `uri`. Both requests came from the launcher agent on
2026-09-18. The general principle (as in [SPEC 089](../083-REALITY_KEY_SHARE/HISTORY.md#task-089) for `reality.key_share`): a
typo is rejected at load time, with text the user can read and fix; a default is
never substituted silently.

Build tag: none. Scope: client (the `tuic` and `masque` outbounds). On the 1.15 line the `masque` outbound is removed ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md)), so §2 applies to the 1.14 line only.

---

## 1. `tuic.udp_relay_mode`: a garbage value silently becomes `native`

### 1.1 Problem

`protocol/tuic/outbound.go`, `NewOutbound`:

```go
switch options.UDPRelayMode {
case "native":
case "quic":
    tuicUDPStream = true
}
```

There is no `default` branch: `"Native"`, `"qiuc"`, `"udp"` and any other typo quietly
mean `native`. The neighboring option `congestion_control` gives, on a typo, the error
`unknown congestion control algorithm: <value>` (from `sing-quic`) — behavior
diverges inside one outbound. The upstream documentation lists exactly two
values, `native` and `quic`, there is no third.

The code is upstream; the `switch` has had no `default` since the tuic outbound appeared.

### 1.2 Requirements

1. A `default` in the `switch`: any value other than `""`, `"native"`, `"quic"` →
   `E.New("unknown udp_relay_mode: ", options.UDPRelayMode, " (expected native or quic)")`.
2. `""` is still `native` (the documented default) — do not touch.
3. The `udp_over_stream` + `udp_relay_mode` conflict check stays as it is and
   goes before the new `default` (do not change the order: a conflict of two set
   options matters more than a typo in one).
4. The marker `// lx: SPEC 091` on the change; the file is upstream.

### 1.3 Acceptance criteria

- A `protocol/tuic` unit: `udp_relay_mode: "qiuc"` → an error with the text
  `unknown udp_relay_mode`; `"native"`, `"quic"`, `""` → the constructor passes this
  check (an error, if any, is not about `udp_relay_mode`; it is acceptable to check
  through `sing-box check` on a minimal config, see `lx-test/config/`).
- `sing-box check` on a config with the typo → exit ≠ 0 and this text.

### 1.4 Removal condition (HOTFIXES register)

Upstream adds a `default` (or validation in `option`) for `udp_relay_mode`. The file
is upstream — check the marker on every merge.

## 2. `masque`: `profile: "standard"` without `uri` — two different fatal errors

### 2.1 Problem

`protocol/masque/outbound.go`, `NewOutbound`: `resolveVHTTP` is called before
the `uri` check. A user who forgot `uri` on `standard` sees a different text
depending on `vhttp`:

| `vhttp` | Error text | What it names |
|---|---|---|
| `h2` | `masque: vhttp h2 is not implemented for the standard profile` | about h2, not `uri` |
| `h3` / `auto` / unset | `masque: uri is required for the standard profile` | about `uri` |

The first text sends the user to fix `vhttp`, although after that they will run
into the second one. Both errors are correct; the defect is the order of the
checks and that the text about `uri` does not say what to write there.

The code is fork-native (`protocol/masque` is our package, [SPEC 021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md)/[062](../062-MASQUE_CONFIG_SCHEMA/SPEC.md)/[074](../074-MASQUE_VHTTP_AUTO/SPEC.md)).

### 2.2 Requirements

1. The `uri` check moves above `resolveVHTTP` (right after
   `resolveLegacyOptions`, because legacy fields may fill `uri`). The error
   about h2 on `standard` stays, but now only configs that
   have `uri` reach it.
2. The error text about `uri` says what to write there: `masque: uri is required
   for the standard profile — set it to the server's CONNECT-IP request URI,
   e.g. https://<host>/.well-known/masque/ip/*/*/`. ⚠️ There are no
   `{target_host}`-style placeholders in the core: `uri` goes into Extended
   CONNECT as is (`transport/masque` substitutes nothing), so the example is the
   RFC 9484 full-tunnel form with `*`. The first draft of this SPEC promised
   substitution — corrected during implementation.
3. The `cloudflare` profile (the default `uri` comes from the profile) does not change.
4. The marker `// lx: SPEC 091` on the reordering.

### 2.3 Acceptance criteria

- A `protocol/masque` unit (next to `auto_vhttp_lx_test.go`): `standard` without `uri`
  with `vhttp` ∈ {`h2`, `h3`, `auto`, `""`} gives the same text about `uri`;
  `standard` + `uri` + `vhttp: h2` gives the old h2 error; `cloudflare` without
  `uri` passes the check.
- `docs-lx/lx-config.md` and `.ru.md` §4 MASQUE (plus the list of validation
  errors in `protocols-transports*.md` §3.9): for `uri` on `standard` — one
  phrase saying that without it the outbound will not come up and which template
  is expected (if there is no such phrase yet; if there is — do not duplicate).

## 3. Boundaries

- No new keys and no default changes.
- The tuic/masque wire does not change.
- Submodules are not affected.
- The launcher/LxBox keep their own guards on both fields (UX protection ahead of the core's text).
