# SPEC: 083 — REALITY_KEY_SHARE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [REALITY](../../FEATURES/017-REALITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F + B — the hybrid key share `X25519MLKEM768` in the REALITY ClientHello and the per-node knob `tls.reality.key_share`; both halves are listed in the [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) register |
| Status | D — hybrid in `v1.14.0-lx.36`, `key_share` in `v1.14.1-lx.4`; stand against Xray v26.9.9, v26.7.28, v26.7.11 and the field run of the LxBox #142 reporter (2026-09-18) passed; `classical` was not run against a live Xray on the stand |
| Build tag | none — the edits are inside `with_utls`, without which REALITY does not build even in upstream |
| Related | [FEATURE 017](../../FEATURES/017-REALITY/FEATURE.md); [086](../086-UTLS_FORK/SPEC.md) — fingerprints `firefox` / `safari` / `chrome_155`, `random` / `randomized`; [053](../053-REALITY_MIN_CLIENT_VER/SPEC.md) — client version in the session id; [088](../088-REALITY_FRAGMENT_BYPASS/SPEC.md) — REALITY handshake fragmentation; [090](../090-REALITY_SHORT_ID_OVERFLOW_PANIC/SPEC.md) — long `short_id`; LxBox [#142](https://github.com/Leadaxe/LxBox/issues/142); [SagerNet/sing-box#4520](https://github.com/SagerNet/sing-box/issues/4520) |
| Consolidated from | [083 REALITY_MLKEM_KEYSHARE](HISTORY.md#task-083) (2026-09), [089 REALITY_KEY_SHARE_OPTION](HISTORY.md#task-089) (2026-09) |

This task collects everything that was done in the area "which key share the REALITY ClientHello carries"; new edits to the area go here too. New behavior goes as an edit of this SPEC.md and a record in [HISTORY.md](HISTORY.md), not as a new number (owner's decision 2026-12-08). Fingerprints and the utls fork are in the neighboring consolidated task [086](../086-UTLS_FORK/SPEC.md).

## 1. Why

A REALITY server with `XTLS/REALITY@8cdf7bf` (Xray v26.9.8 and newer) accepts a ClientHello only if it has the key share `X25519MLKEM768`, it comes before the plain `X25519`, and each of the two shares occurs at most once. Otherwise the server does not drop the connection but silently proxies it to the decoy `dest`; on the client this is `reality verification failed`, indistinguishable from a wrong key or a wrong `short_id` ([083 §1.1, §1.4](HISTORY.md#task-083)).

Since 2025 upstream sing-box has cut the hybrid out of the ClientHello: a crutch for utls 1.7.2, where the keys of the hybrid and of the plain X25519 were not told apart. In our `metacubex/utls` v1.8.7 the keys are in separate fields, and the filter became unnecessary ([083 §1.2, §1.3](HISTORY.md#task-083)). We removed it in September 2026; upstream removed theirs on 2026-11-14 (`v1.14.5`, §5).

A hybrid ClientHello is 1216 bytes longer than the classical one and goes out in two TCP segments. A network that loses such a hello gains nothing from the classical one with a new server, and does gain with an old one. The core cannot choose between server compatibility and network passability for the user, so the choice is moved into the node ([089 Why](HISTORY.md#task-089)).

## 2. What the core does

All of it is in `prepareClientHello` in `common/tls/reality_client.go`, a function shared by the handshake and the tests, which builds the ClientHello without sending it.

1. **The ClientHello is built from the fingerprint preset without edits.** `BuildHandshakeState()` once; `supported_groups` and `key_share` as laid down in the utls spec. Which fingerprints carry the hybrid is decided by the preset (§4).
2. **The `key_share` policy on top of the fingerprint** (§3): `classical` cuts out the hybrid and rebuilds the hello, `hybrid` checks that the hybrid is there.
3. **The client version** in the session id — `26.3.27` ([053](../053-REALITY_MIN_CLIENT_VER/SPEC.md)).
4. **`AuthKey` is computed from the X25519 key that the server will take:** `KeyShareKeys.Ecdhe` (the first plain X25519 in the hello), and if there is none — `KeyShareKeys.MlkemEcdhe` (the X25519 part of the hybrid); if there are neither — the error `nil ecdheKey`. This is the selection order of the `XTLS/REALITY@8cdf7bf` server, and the Xray client and mihomo compute it the same way ([083 §1.3](HISTORY.md#task-083)). All the presets we send have a plain X25519, so in practice `Ecdhe` is taken; for Firefox 148 it is the same key as in the hybrid entry ([086](../086-UTLS_FORK/SPEC.md)). The fallback path through `MlkemEcdhe` is needed by a preset that has the hybrid but no plain X25519.

Old servers (before `8cdf7bf`) take the first plain X25519 — the same key as our `Ecdhe`; there is no regression, verified on the stand ([083 §2](HISTORY.md#task-083)).

## 3. The `tls.reality.key_share` knob

A string in the outbound's `tls.reality` block (`OutboundRealityOptions.KeyShare` in `option/tls.go`, constants `RealityKeyShare*` in `constant/tls.go`).

| Value | Behavior |
|---|---|
| `""` (unset, default) | As the fingerprint carries it: `chrome`, `firefox`, `safari` — hybrid; `edge`, `ios`, `android`, `360`, `qq` — X25519 only |
| `"classical"` | `X25519MLKEM768` is cut from `supported_groups` and `key_share`, then a second `BuildHandshakeState()` re-marshals the hello from the filtered extensions (the preset is not applied again). One 32-byte X25519 entry remains, `Ecdhe` matches it. The `chrome` ClientHello is 594 bytes against 1720 with the hybrid. An Xray ≥ v26.9.8 server rejects such a hello |
| `"hybrid"` | The hybrid is mandatory. On a fingerprint without it the handshake fails at once with `reality key_share "hybrid": fingerprint <name> <version> carries no X25519MLKEM768 key share` — instead of a silent `reality verification failed`. On a fingerprint with the hybrid it changes nothing |
| anything else | an error when building the outbound in `newRealityClient`: `unknown reality key_share: <value> (expected "hybrid" or "classical")` |

```json
"reality": { "enabled": true, "public_key": "…", "short_id": "0123abcd", "key_share": "classical" }
```

`Clone()` carries the policy over: outbounds clone the TLS config on every dial. `hybrid` checks for the presence of the hybrid by the wire fact — an `X25519MLKEM768` entry in `KeyShareExtension` (`realityHelloCarriesHybridShare`).

Why a string with three values and not a boolean ([089 Option](HISTORY.md#task-089)): an empty value must mean "as the fingerprint has it" — otherwise rebuilding the config in apps (`badjson` collapses an absent field into the default) would replace the fingerprint's policy with the core's policy; `hybrid` is needed as a check, since the core cannot add the hybrid to a preset that does not have it. The name follows the name of the TLS extension.

User documentation — `docs-lx/lx-config.md` / `.ru.md` §7 and the REALITY section of the README.

## 4. Fingerprints and the hybrid

The source of truth on presets is [086](../086-UTLS_FORK/SPEC.md); here only what decides the node's fate on a new server.

| `utls.fingerprint` | Hybrid in the ClientHello | Xray ≥ v26.9.8 |
|---|---|---|
| `chrome` and its synonyms, `chrome_155` | GREASE, `X25519MLKEM768`, `X25519` | works |
| `firefox` (Firefox 148), `safari` (Safari 26.3) | `X25519MLKEM768`, `X25519` | works |
| `random`, `randomized` | a pool and a generator with the hybrid only | works |
| `edge`, `ios`, `android`, `360`, `qq` | none | rejected |

The core does not substitute the fingerprint: `fingerprint` is the user's explicit choice. A warning and a substitution on fingerprints without the hybrid are the apps' level (LxBox, the launcher) ([083 §5](HISTORY.md#task-083), owner's decision 2026-09-16).

## 5. Upstream and our delta

Upstream removed the hybrid filter in the commit "Stop removing X25519MLKEM768 from reality ClientHello" (2026-11-14, in `upstream/stable` since `v1.14.5`). Upstream has no `MlkemEcdhe` fallback path: `AuthKey` only from `Ecdhe`, on `nil` — an error.

Our delta in `common/tls/reality_client.go`:

- `// lx: SPEC 083` — a comment in the place of the removed filter and the `MlkemEcdhe` fallback path for `AuthKey`;
- `// lx: SPEC 089` — the field `keyShare` in `RealityClientConfig`, the value check in `newRealityClient`, a `switch` on the policy in `prepareClientHello`, `realityHelloCarriesHybridShare`.

To watch on every merge:

- the `X25519MLKEM768` filter stands only under `case C.RealityKeyShareClassical`; an unconditional filter will fail `TestLxRealityKeyShareDefaultKeepsHybrid`;
- the presets still put the hybrid before X25519, once each — `TestLxRealityFingerprintsCarryHybridShareFirst` (`common/tls/utls_firefox148_lx_test.go`); a change of order in utls would kill nodes as silently as the filter.

If upstream introduces its own option of the same meaning — move to its name, keeping `key_share` as an alias for one release ([089 Removal condition](HISTORY.md#task-089)).

## 6. Rules and limits

- **An empty `key_share` is the fingerprint's behavior.** An absent field never changes the hello.
- **There is no automatic switch between `hybrid` and `classical`.** A mode with a hybrid→classical retry was rejected by the owner on 2026-10-11; do not reopen. Reasons: there is no confirmed case of "the hybrid does not pass, the classical does" (§7); against Xray ≥ v26.9.8 the classical is always rejected; a retry is a silent rollback of post-quantum protection; a hybrid failure is visible only by a timeout, and repeats to one address can themselves trigger stateful blocking.
- **`classical` is not the answer for new servers.** For a network that loses a long hello, [088](../088-REALITY_FRAGMENT_BYPASS/SPEC.md) and `detour` remain.
- **`key_share` is about the content of the hello, not about the fingerprint:** the shape of the hello still comes from the preset.
- **Client only.** `reality_server.go` is not touched.
- Out of the task: the post-quantum REALITY signature (`pqv`, ML-DSA-65), `spiderX`; the server does not count `X25519Kyber768Draft00` from the old `chrome_pq` presets as a hybrid, and in ours these names lead to Chrome 133 anyway ([083 §5](HISTORY.md#task-083)).

## 7. How it was verified

**Stand 2026-09-13** (macOS arm64, loopback, an Xray server VLESS + REALITY + Vision, `curl` through `mixed`, three requests per fingerprint; [083 §2](HISTORY.md#task-083)):

- Xray v26.9.9: the core before the filter removal — `reality verification failed` on all fingerprints; after — `chrome` 204, the others (then still without their own presets) are rejected. `firefox` and `safari` were closed later by the utls fork ([086](../086-UTLS_FORK/SPEC.md)).
- Xray v26.7.28 and v26.7.11: all fingerprints 204 before and after — no regression. The same stand closed [053](../053-REALITY_MIN_CLIENT_VER/SPEC.md).
- A stand pitfall: a `dest` with a long certificate (`www.microsoft.com`) breaks the handshake on servers before `8cdf7bf` even with the Xray client; take a `dest` with a short certificate.

**Unit guards** (`go test -tags with_utls -ldflags "-checklinkname=0" ./common/tls/`):

- `common/tls/reality_client_lx_test.go`: `TestLxRealityKeyShareDefaultKeepsHybrid` (an empty value sends the hybrid before X25519), `TestLxRealityKeyShareClassicalStripsHybrid` (the hybrid is in no extension, one X25519 entry, `Ecdhe` matches it; the hello is shorter than 1184 bytes, the hybrid one is not shorter than 1216), `TestLxRealityKeyShareHybridRequiresShare` (`edge` — an error with the fingerprint name), `TestLxRealityKeyShareUnknownValueRejected`, `TestLxRealityKeyShareSurvivesClone`.
- `common/tls/utls_firefox148_lx_test.go`: `TestLxRealityFingerprintsCarryHybridShareFirst` for `chrome`, `chrome_155`, `firefox`, `safari`.

The sizes of two independently built hellos are not compared with each other: the Chrome preset has a GREASE-ECH of random length ([089 Requirements R2](HISTORY.md#task-089)).

**Field — LxBox #142, 2026-09-18** (Android, a mobile operator, server pcap): `classical` 24/24 and 20/20, `hybrid` 50/50. With two-minute pauses between configurations all variants pass; the original hangs turned out to be a temporary state of the network for the destination address lasting 1–2 minutes, not the shape of the ClientHello. That is, the reason for `key_share` could not be confirmed; the knob stays a manual option.

**Apps.** By the code of the neighboring repositories as of 2026-12-08, the node field `key_share` exists in LxBox (`app/lib/models/tls_spec.dart`) and in the launcher's generator.

## 8. Open

- **A stand for `classical`** ([089 criterion 3](HISTORY.md#task-089)): against Xray < v26.9.8 — 204, against ≥ v26.9.8 — `reality verification failed`. Covered only by the unit guards.
- **There is no field case where `classical` saves a node.** A comparison of `classical` and `record_fragment` on one node in a network that loses the hybrid hello has not been done ([088](../088-REALITY_FRAGMENT_BYPASS/SPEC.md)).
- **The removal condition of 083 is stale.** In [083 §6](HISTORY.md#task-083), in the 083 row of the [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) register and in FEATURE 017 it says "upstream will remove the filter itself (#4520)" — upstream did this in `v1.14.5`, and the sync records in [051](../051-UPSTREAM_MERGES/SPEC.md) do not note it. One part of the hotfix is left — the `MlkemEcdhe` fallback path, which none of our presets uses now. The decision is the owner's: keep it as insurance for future presets and rewrite the removal condition to "upstream adds the fallback path", or remove the 083 marker and leave only `key_share` in the task.
