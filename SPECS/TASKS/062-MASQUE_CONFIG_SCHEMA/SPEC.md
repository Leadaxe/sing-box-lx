# SPEC: 062 — MASQUE_CONFIG_SCHEMA

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — the config schema of the `masque` outbound and parsing of old keys |
| Status | C (complete) — nested `tls` and `vhttp` in releases since `v1.14.0-lx.26`; the `network` key was removed in `v1.14.3-lx.18`; flat TLS aliases are read with a warning, no removal date is set. Both forms were checked on live WARP over h3; `tls.disable_sni` was not checked on the wire |
| Build tag | — none of its own; the `masque` type is built with the upstream tag `with_quic` |
| Related | [FEATURE 009](../../FEATURES/009-MASQUE_WARP/FEATURE.md); [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md) — the outbound itself; [074](../074-MASQUE_VHTTP_AUTO/SPEC.md) — `vhttp: auto`; [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) — automatic fragmentation; [091](../091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.md) — order of the `uri`/`vhttp` checks; [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) — the 1.15 line |
| Consolidated from | [062](HISTORY.md#task-062) (2026-08), [131](HISTORY.md#task-131) (2026-10) |

> 🔀 **The 1.15 line:** the `masque` outbound is removed there since 2026-12-21, a config with `type: masque` does not load; WARP is set on the upstream endpoint `masque-client` ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) §13). This spec describes the 1.14 line.

The task collects everything done to the `masque` config schema: the move to the common sing-box convention (nested `tls`, the HTTP version in `vhttp`) and the removal of old keys. New edits in this area go here too: new behavior by editing SPEC.md and adding an entry to [HISTORY.md](HISTORY.md), not under a new number (the owner's decision 2026-12-08).

## Contents

- [1. What the core does now](#1-what-the-core-does-now)
- [2. Schema keys](#2-schema-keys)
- [3. What of the `tls` block takes effect](#3-what-of-the-tls-block-takes-effect)
- [4. Warnings for inapplicable keys](#4-warnings-for-inapplicable-keys)
- [5. Aliases that are still read](#5-aliases-that-are-still-read)
- [6. What is rejected with a load error](#6-what-is-rejected-with-a-load-error)
- [7. Rules and guarantees](#7-rules-and-guarantees)
- [8. Boundaries](#8-boundaries)
- [9. How it was verified](#9-how-it-was-verified)
- [10. Open](#10-open)

## 1. What the core does now

`masque` was the only outbound with its own dialect: flat `sni` / `skip_cert_verify` / `fragment*` instead of a `tls` block, and `network` meaning "HTTP version", while in all other outbounds it is a list of `tcp`/`udp` ([062 §0](HISTORY.md#task-062)). The schema is brought to the common one:

- TLS is configured with the standard `tls` block — the same `OutboundTLSOptionsContainer` as in vless/trojan/vmess.
- The HTTP version is the `vhttp` key.
- The schema has no `network` key. A config with it does not parse ([131 §6](HISTORY.md#task-131)).
- The flat TLS keys are still read as aliases: `resolveLegacyOptions` at the start of `NewOutbound` moves them into `tls` and reports the deprecation. The rest of the outbound code sees only `options.TLS`.

Code: the schema is `option/masque_lx.go`, alias parsing and warnings are `protocol/masque/legacy_options_lx.go`, wiring is `protocol/masque/outbound.go`, the deprecation note is `experimental/deprecated/constants.go`.

## 2. Schema keys

The keys this task touched. The others (`profile`, `server`, keys, `ip`/`ipv6`, `uri`, `mtu`, `idle_timeout`, `keep_alive_period`) are in [FEATURE 009](../../FEATURES/009-MASQUE_WARP/FEATURE.md) and [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md).

| Key | Values | Default | Meaning |
|---|---|---|---|
| `vhttp` | `h3` · `h2` · `auto` | `auto` | The HTTP version that carries the tunnel. `auto` — h3 with a fallback to h2 ([074](../074-MASQUE_VHTTP_AUTO/SPEC.md)); the `standard` profile has no h2, and `auto` there means h3 |
| `network_list` | `tcp` · `udp` | both | L4 protocols that are let into the tunnel. Not renamed to `network` |
| `tls` | an `OutboundTLSOptions` object | no block | The standard TLS block; what of it takes effect depends on the HTTP version (§3) |

The name `vhttp` was chosen by the owner 2026-08-12. `transport` was rejected: in vless/trojan/vmess it is a V2Ray transport object, and a string under the same name would repeat the confusion. `mode` and `version` are already taken in the fork in another sense ([062 §4](HISTORY.md#task-062)).

## 3. What of the `tls` block takes effect

**h3.** `quic.DialEarly` takes a `*crypto/tls.Config` from `masque.PrepareTLSConfig`. Only three fields are read from the block:

- `server_name` — the name in the ClientHello. An empty value is replaced by the profile default (`cloudflare` has a neutral host, see [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md)), and without a default by the `server` address.
- `disable_sni` — a ClientHello without SNI. An empty `server_name` does not give this, it is replaced by the default. Needed for endpoints that present their own certificate only to a greeting without a name ([062 §8 step 6](HISTORY.md#task-062)).
- `insecure` — on the `cloudflare` profile removes the endpoint key pinning. On a profile without pinning (`standard`) it removes the ordinary chain verification.

**h2.** `buildH2TLSClient` hands the whole user block to the common `tls.NewClientWithOptions` and overrides four fields:

- `enabled = true`;
- `server_name` — the resolved name from the list above;
- `alpn` — by the HTTP version;
- `insecure = true` — the WARP endpoint does not confirm the certificate chain.

Six keys that masque does not apply (§4) are removed from the block first: `engine`, `utls`, `reality`, `ech`, `kernel_tx`, `kernel_rx`. By `utls`, `reality` and the system `engine` (`apple`, `windows`) the common layer picks a client without a standard `*tls.Config`, applies `ech`, and rejects kTLS outside Linux; before `v1.14.8-lx.51` an outbound with such a key on h2 and in `auto` was not created ([entry 2026-12-08](HISTORY.md#ignored-keys-2026-12-08)).

Pinning and the `insecure` decision are put back on top, on the final `*tls.Config`, from `PrepareTLSConfig`. So fragmentation (`fragment`, `fragment_fallback_delay`, `record_fragment`) and the remaining fields of the common layer work on h2 ([021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md) F4).

**auto.** Builds both clients in advance: h3 by the h3 rules, h2 by the h2 rules.

## 4. Warnings for inapplicable keys

`warnUnsupportedTLSOptions` writes a `Warn` after the aliases are parsed. The config stays valid, the field is ignored ([062 §1.3](HISTORY.md#task-062)). One line per node is written with everything that is not applied ([entry 2026-12-08](HISTORY.md#ignored-keys-2026-12-08)):

```
masque: ignored in `tls`: `alpn` (ALPN follows `vhttp`); `engine`, `ech`, `utls`, `reality`, `kernel_tx`, `kernel_rx` (not supported for masque); fragmentation (on `vhttp: h3` QUIC carries no TLS records over TCP)
```

The three parts are separated by `;`, only those that fired go into the line:

| Condition | Part of the line |
|---|---|
| `tls.alpn` is non-empty | `` `alpn` (ALPN follows `vhttp`) `` |
| `tls.engine` is non-empty and not `go`, `tls.ech.enabled`, `tls.utls.enabled`, `tls.reality.enabled`, `tls.kernel_tx`, `tls.kernel_rx` | the names of the keys that fired, comma-separated, and `(not supported for masque)` |
| the final version is h3 and `tls.fragment` or `tls.record_fragment` | `` fragmentation (on `vhttp: h3` QUIC carries no TLS records over TCP) `` |

The fragmentation warning depends on the final version. It is given by an explicit `h3` and by `auto` on the `standard` profile (there `auto` is h3). With `auto` on `cloudflare` there is none: this mode has an h2 leg where fragmentation works.

The keys `ech`, `utls` and `reality` need `enabled: true`: a block with `enabled: false` is silent.

The warning and the ignoring do not depend on the HTTP version: on h3 these keys are not read (§3), on h2 and in `auto` they are removed before the common TLS layer.

## 5. Aliases that are still read

All aliases are fields of `MASQUEOutboundOptions` marked `// Deprecated:`.

| Old key | New | How it is moved | When it is a load error |
|---|---|---|---|
| `sni` | `tls.server_name` | fills an empty `server_name` | both set and different; both values in the text |
| `skip_cert_verify` | `tls.insecure` | `true` only, overrides | never |
| `fragment` | `tls.fragment` | `true` only, overrides | never |
| `record_fragment` | `tls.record_fragment` | `true` only, overrides | never |
| `fragment_fallback_delay` | `tls.fragment_fallback_delay` | fills a zero value | both non-zero and different |

The rule for strings and durations ([062 §2](HISTORY.md#task-062)):

- the new value wins;
- a single old value is accepted, the deprecation is reported;
- both coincide — accepted silently;
- both differ — an error. Choosing silently is not allowed: the user would not know which field was ignored.

Error texts:

```
masque: `tls.server_name` is <new> but deprecated `sni` is <old> — remove `sni`
masque: `tls.fragment_fallback_delay` and deprecated `fragment_fallback_delay` disagree — remove the latter
```

The three booleans have no conflict. In a flat field "not set" and `false` are indistinguishable, so only `true` is moved, and it overrides the new value. This keeps what the old config asked for. Turning it off is possible only through the `tls` form. The rationale is in the comment of `resolveLegacyOptions`; the original idea of refusing on "old `true` against new `false`" is in [062 §8 step 2](HISTORY.md#task-062).

**Deprecation.** If at least one alias fired, `deprecated.Report` is called with the note `OptionMASQUELegacyFields` (`masque-legacy-fields`, `EnvName` `MASQUE_LEGACY_FIELDS`). One report per outbound, not per field. Both core managers — `stderr` in the CLI and the daemon manager — also merge notes by name. The result is one line per process (or per the daemon's note collection), not one line per node. The level is `Warn`, the text:

```
legacy flat masque TLS options (sni, skip_cert_verify, fragment*), replaced by the standard `tls` block is deprecated in sing-box 1.14.0-lx.26 and will be removed in a future version.
```

`ScheduledVersion` of the note is intentionally empty. Upstream's `Note.Impending()` compares minor versions. Any lx target inside 1.14 means "removal is imminent" for it, and `stderrManager` would turn the warning into a fatal error demanding `ENABLE_DEPRECATED_MASQUE_LEGACY_FIELDS`. With an empty field `Impending()` returns `false`. Our insertion in `MessageWithLink()` writes "a future version" instead of the broken "sing-box ." ([062 §3](HISTORY.md#task-062)).

## 6. What is rejected with a load error

**On decoding** (`badjson`, a strict decoder). Any unknown key of the `masque` body, including `network`, rejects the whole config:

```
outbounds[N].network: json: unknown field "network"
```

There is no exception for `network`, and no separate message: the cure is to rename the key to `vhttp`, the values are the same. The key did not get the `tcp`/`udp` semantics ([131 §3](HISTORY.md#task-131), the owner's decision 2026-10-13).

**In `NewOutbound`**, in the order of the checks:

1. an alias conflict with a new key (§5);
2. `profile: standard` without `uri` — the check comes before `vhttp`, the text is the same for any `vhttp` ([091](../091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.md));
3. `vhttp` outside `h3|h2|auto`: `masque: invalid vhttp: … (expected h3, h2 or auto)`;
4. `vhttp: h2` on `standard`: `masque: vhttp h2 is not implemented for the standard profile`;
5. neither `ip` nor `ipv6`; on `cloudflare` no `private_key`/`public_key`; the keys do not parse;
6. `mtu` above 16000 with h2: `masque: mtu … too large for h2 (max 16000)`.

## 7. Rules and guarantees

- The rest of the outbound code reads only `options.TLS`; after the aliases are parsed it is not `nil` (`TestResolveLegacyAllocatesTLS`).
- A config in the new form gets no deprecation line.
- ALPN is always set by the HTTP version, a user one is ignored with a warning.
- The authenticity of the `cloudflare` endpoint is verified by key pinning on top of the common TLS layer; the `tls` block does not replace it.
- Clients (the launcher, LxBox) write `vhttp` and a nested `tls`, and do not pass `network` for `masque` to the core ([131 §1, §3 item 5](HISTORY.md#task-131)).

## 8. Boundaries

- The schema belongs to the `lx` line (1.14). On the 1.15 line the own `masque` outbound is replaced by the upstream endpoint `masque-client` ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md)), and this schema does not apply there.
- Tunnel behavior, pinning, WARP registration — outside the task ([021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md)).
- Moving `network_list` to `network` with the `NetworkList` type is not done. The key is free, there is no decision ([131 §3 item 2](HISTORY.md#task-131)).
- `tls.utls` is not supported for masque ([062 §4](HISTORY.md#task-062)): the key is ignored with a warning (§4). On h3 uTLS works differently and needs a separate check.

## 9. How it was verified

The unit tests of `protocol/masque/legacy_options_lx_test.go` run in lx-ci as part of `./protocol/masque/...`:

| Test | What it checks |
|---|---|
| `TestResolveLegacySNI` | moving `sni`; a conflict with `server_name` gives an error with both values; a match gives no error |
| `TestResolveLegacyBools` | an old `true` is moved; an old `false` does not touch an explicit `tls.insecure: true` |
| `TestResolveLegacyFallbackDelay` | moving `fragment_fallback_delay` |
| `TestResolveLegacyAllocatesTLS` | the `tls` block is created if there was none |
| `TestResolveLegacyNoReportWithoutLegacy` | the new form passes unchanged |
| `TestWarnUnsupportedTLSOptions` | the exact text of the line for `alpn`, `engine`, `utls`, `reality`, `ech`, kTLS and fragmentation on h3; `engine: go` is silent; everything at once gives one line; a disabled block and fragmentation on h2 are silent |

Alongside: `TestResolveVHTTP*` in `auto_vhttp_lx_test.go` — the `auto` default, accepted and rejected values ([074](../074-MASQUE_VHTTP_AUTO/SPEC.md)); `h2_tls_client_lx_test.go` — pinning, `insecure` and an empty `server_name` on h2; `TestH2TLSClientIgnoresUnsupportedTLSKeys` in the same place — the h2 client is built with `utls`, `reality`, `ech`, kTLS and `engine: apple`/`windows` in the block, pinning is in place, ECH does not get into the final config.

Live checks:

- 2026-08-12, WARP h3: both config forms bring up `warp=on` ([062 §10](HISTORY.md#task-062)). Also checked there:
  - one deprecation line;
  - a refusal on a conflict, naming both fields;
  - a warning about `tls.alpn`;
  - `sing-box check` accepts both forms.
- 2026-10-13, `sing-box check` on two configs ([131 §6](HISTORY.md#task-131)): the config with `network` is rejected with `unknown field "network"`, the config with `vhttp` passes decoding.

Decoding through the registry is covered by `TestMASQUEOptionDecode` in `test/masque_lx_test.go`. The `test/` module is not built in CI, so this is a test for manual runs.

The results of these items of the test plan are not recorded ([062, plan](HISTORY.md#task-062-test-plan)):

- A3–A5: fragmentation on old keys by the fact on the wire, auto-`record_fragment` under `detour`;
- B4: an empty `tls: {}` with a live `box.New`;
- B6: `disable_sni` on the wire;
- D2–D5: warnings on a live node.

There is no test for the `fragment_fallback_delay` conflict. Ignoring of inapplicable keys was checked by unit tests and on a board with live WARP: lx.51 with `tls.utls` starts on `h2`, `auto` and `h3`, writes one line and passes traffic, lx.50 does not start on `h2` and `auto` ([entry 2026-12-08](HISTORY.md#ignored-keys-2026-12-08)).

## 10. Open

- **The removal date of the flat TLS aliases.** The promised `v1.14.0-lx.30` has passed, there is no owner's decision ([131 §6](HISTORY.md#task-131)). If removing: delete `legacy_options_lx.go`, the alias fields and the `OptionMASQUELegacyFields` note in one wave, as with `network`.
- **Outdated comments in the code.** `option/masque_lx.go` still says "Removed in v1.14.0-lx.30" on each alias and on the `tls` container. The comment on `OptionMASQUELegacyFields` in `experimental/deprecated/constants.go` names the same target. Fix together with the decision on the date.
- **Docs disagree with the code about booleans.** [FEATURE 009](../../FEATURES/009-MASQUE_WARP/FEATURE.md) and `docs-lx/protocols-transports.md`/`.ru.md` §3.10 call any disagreement between the old and new form an error. In the code only `sni` and `fragment_fallback_delay` give an error; for booleans an old `true` overrides (§5). The same place says that every flat field writes the deprecation line; in the code it is one per process.
- **On h3 everything except three fields is silently ignored** (§3): `min_version`, `cipher_suites`, `certificate` and others. There is no warning; whether to add one was not decided.
