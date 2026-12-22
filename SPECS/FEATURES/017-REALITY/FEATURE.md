# FEATURE 017 — REALITY — REALITY client against current Xray: post-quantum key exchange, fingerprints, fragmentation

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature |
| Build tag | — (changes inside `with_utls`, which REALITY requires upstream too); the fork submodule `submodules/utls` = [Leadaxe/utls-lx](https://github.com/Leadaxe/utls-lx) |
| State | ✅ Shipped: the hybrid key share on `chrome` since `v1.14.0-lx.36`, on `firefox` since `v1.14.1-lx.2`, on `safari` since `v1.14.1-lx.3`; `key_share` and fragmentation since `v1.14.1-lx.4`; `client_version` since `v1.14.9-lx.54` and `v1.15.0-lx.1-rc.2`. Checked on a stand against Xray v26.9.9, v26.7.28 and v26.7.11 and by the reporter of LxBox #142 on a mobile network |

## Purpose

The feature keeps the client side of REALITY compatible with current Xray servers and gives a node knobs for networks that lose a long ClientHello.

REALITY is a TLS layer in which the client looks like a browser talking to a decoy site, and the Xray server recognizes its own client by a secret hidden in the ClientHello. In sing-box it lives in the shared `tls` block and is available to any outbound over TCP: VLESS, trojan, vmess, the XHTTP transport. Xray from time to time tightens which ClientHello its server accepts, and upstream sing-box follows late or not at all. A node then falls through to the decoy site without a reason: the client sees `reality verification failed`, the same as with a wrong key.

What the feature covers:

- **Client version.** A server with `minClientVer` cuts off clients below the threshold; the core declares the required minimum.
- **Post-quantum key exchange.** Xray ≥ v26.9.8 accepts only a ClientHello with the hybrid key share `X25519MLKEM768` before `X25519`. The core sends what the fingerprint carries and computes `AuthKey` from the key the server picks. Upstream cut this share out until `v1.14.5` and has sent it since.
- **Fingerprints with the hybrid.** `chrome`, `firefox` and `safari` carry the hybrid share, in upstream too since `v1.14.5`. Only the fork has the `chrome_155` preset and a `randomized` that always carries the hybrid.
- **Share choice per node.** A hybrid ClientHello is two to three times longer and goes out in two TCP segments, and some networks lose it. `key_share` returns the classical ClientHello for a node whose server is old enough to accept it.
- **Fragmentation.** `tls.fragment` acts on REALITY as it does on plain TLS.

> 🔀 Upstream since `v1.14.5` connects to Xray ≥ v26.9.8 on `chrome`, `firefox` and `safari` by itself. What differs in the fork: the declared client version (`26.3.27` against `1.8.2`) with `client_version`, `key_share`, fragmentation of the REALITY handshake, `chrome_155`, the hybrid in `randomized` and the check of the `short_id` length.

> 🔀 This is not [VLESS `encryption`](../012-VLESS_ENCRYPTION/FEATURE.md). That layer lives inside VLESS above the transport and protects the payload; this feature is about the TLS handshake and makes the server accept the connection. They share only the primitive ML-KEM-768 + X25519.

## Controlled parameters

All knobs are in the outbound's `tls` block. There is no build tag of its own.

| Key | Type | Default | Meaning |
|------|-----|--------|-------|
| `tls.reality.enabled` / `public_key` / `short_id` | upstream | — | Enabling REALITY; unchanged |
| `tls.utls.fingerprint` | string | `chrome` | An upstream key. Which values carry the hybrid share is in the table below, so the value decides whether a new server accepts the node. The core does not substitute the fingerprint |
| `tls.reality.key_share` | `""` · `classical` · `hybrid` | `""` | `""` — as the fingerprint carries it; `classical` — `X25519MLKEM768` is cut out of `key_share` and `supported_groups` (only for Xray < v26.9.8); `hybrid` — the hybrid is required, on a fingerprint without it an explicit error. Any other value is an error at load |
| `tls.reality.client_version` | string `X.Y.Z`, each 0–255 | unset = `26.3.27` | The client version declared to the server's `minClientVer` / `maxClientVer`, for a server whose operator set other bounds. Digits only, no leading zeros; any other value, `""` included, is an error at load ([053 §1.5](../../TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.md#15-servers-with-other-bounds)) |
| `tls.fragment` / `tls.fragment_fallback_delay` | `"segment"` · `"disorder"` · `"record"` / duration | off / `500ms` | Applied to the REALITY handshake the same way as to uTLS and standard TLS. The former `fragment: true` (= `"segment"`) and `record_fragment: true` (= `"record"`) load with a deprecation warning; both at once are a load error. Under `detour` the core turns nothing on by itself; that is the job of [`lx.sniff_guard`](../019-SNIFF_GUARD/FEATURE.md), and `lx.detour.strip` drops `fragment` there by default ([CHAIN](../015-CHAIN/FEATURE.md)) |

### Fingerprints and the hybrid share

| `fingerprint` | Share in the ClientHello | Xray ≥ v26.9.8 | Where the preset comes from |
|---|---|---|---|
| `chrome` (and `chrome_*` except `chrome_155`) | GREASE, **X25519MLKEM768**, X25519 | passes | metacubex/utls, Chrome 133 |
| `chrome_155` | GREASE, **X25519MLKEM768**, X25519 | carries the share; no run against a live Xray | utls fork, Chrome 155 ([118](../../TASKS/086-UTLS_FORK/HISTORY.md#task-118)) |
| `firefox` | **X25519MLKEM768**, X25519 (one key in both entries), P-256 | passes | metacubex/utls, Firefox 148 |
| `safari` | GREASE, **X25519MLKEM768**, X25519 | passes | metacubex/utls, Safari 26.3 |
| `edge`, `ios`, `android`, `360`, `qq` | X25519 only | rejected | neither metacubex nor refraction has presets with the hybrid, and Xray has the same limit. The apps substitute the fingerprint (owner's decision 2026-09-16) |
| `random` | as the one drawn from `chrome`/`firefox`/`safari` | passes | the pool has no `edge` or `ios` ([123](../../TASKS/086-UTLS_FORK/HISTORY.md#task-123)) |
| `randomized` | **X25519MLKEM768**, X25519, P-256; ALPN always | passes | `HelloRandomizedALPN`, hybrid always ([123](../../TASKS/086-UTLS_FORK/HISTORY.md#task-123)) |

## Inputs

- **Node config**: the `tls` block with `reality`, `utls`, `key_share`, `client_version` and `fragment`.
- **Server reply**: the decoy certificate or a certificate signed with `AuthKey`.
- **Network**: path MSS/MTU and middlebox behavior on the first packet. The feature does not control them; its knobs exist because of them.

## Outputs

- A **ClientHello** the server accepts: client version ≥ threshold, the hybrid share before the classical one exactly once, `AuthKey` from the key that matches the server's choice.
- **Explicit errors**: an unknown `key_share` value or a malformed `client_version` — at load; `hybrid` on a fingerprint without the share — at the first handshake, with the name and version of the fingerprint.
- A **fragmented first packet** when fragmentation is on: several TLS records or several TCP writes.

## Data flow

```
node config → utls fingerprint → ClientHello with the share the preset carries
                     │
        key_share: classical → hybrid cut out │ hybrid → check that it is present
                     │
   session id: client version + shortId, sealed with AuthKey (from the X25519 key
   the server will take: pure X25519, otherwise the X25519 part of the hybrid)
                     │
   fragment → the first packet is cut as for a uTLS client
                     │
   server: its own → certificate under AuthKey → connection;
           foreign/old client → decoy site → "reality verification failed"
```

## Rules and guarantees

- **The core does not substitute the fingerprint.** What was asked for in `fingerprint` is what goes out; compatibility with new Xray is a property of the preset, not of the core. A node with `edge` on a new server dies for us the same way as for an Xray client.
- **An empty `key_share` = the fingerprint's behavior.** A config rebuilt by an app without this field keeps the behavior of the fingerprint.
- **`AuthKey` is computed from the key the server will pick:** the pure X25519 from the ClientHello if there is one, otherwise the X25519 part of the hybrid — the order of the Xray/REALITY server code.
- **The hybrid share stands before the classical one and exactly once** in `key_share` and in `supported_groups` — the server's acceptance rule; a guard test checks it in CI for `chrome`, `chrome_155`, `firefox` and `safari`.
- **Fragmentation is the handshake only**, traffic after it is not touched; REALITY gets the same wrapper as uTLS and standard TLS, and `lx.sniff_guard` and `lx.detour.strip` act on it the same way.
- **Our errors have a text, the server's do not.** A typo in `key_share` is refused at load, a `hybrid` the fingerprint cannot give is refused with a text. A server that does not accept the share answers with the decoy site.
- **There is no automatic fallback between `hybrid` and `classical`.** A network that loses a hybrid ClientHello does not pass connections to the same server for about a minute after the first attempt, and a server error cannot be told from a network error without a second attempt.

## Boundaries

- **Client only.** The server side of REALITY is not touched in the fork.
- **The hybrid exists only on the Chrome, Firefox and Safari fingerprints.** The original source has no such presets for `edge`, `ios`, `android`, `360` and `qq`, and the core does not invent them.
- **No promise about a specific network.** The knobs are `classical`, fragmentation and `detour`. Whether fragmentation helps or hurts the first packet depends on the network.
- **`pqv` / ML-DSA-65 is not verified.** This is Xray's second, post-quantum certificate signature. A connection to such a server is established without it: the server puts the signature into a separate certificate extension and does not wait for a check, and the core verifies the ordinary REALITY signature. An Xray client without `mldsa65Verify` behaves the same way. What is missing is protection against a server spoofed by an adversary who can break X25519 at the moment of the connection. Traffic encryption does not depend on it.
- **`spiderX` is not supported.** This is Xray's masking path on the decoy site; the core has no such mechanism.
- **Not VLESS `encryption`** ([012](../012-VLESS_ENCRYPTION/FEATURE.md)) — an independent layer with an independent knob.

## Tasks of the feature

| Task | Role | Status |
|--------|------|--------|
| [053 — REALITY_MIN_CLIENT_VER](../../TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.md) | The client version in the session id = the minimum that Xray v26.7.11+ requires (`26.3.27`); the first silent REALITY cutoff. The per-node `client_version` for servers with other bounds (issue #88) | I |
| [083 — REALITY_KEY_SHARE](../../TASKS/083-REALITY_KEY_SHARE/SPEC.md) | Consolidated task (2026-12-08): the hybrid key share and the `key_share` knob; rows 083 and 089 are its records in HISTORY.md | D |
| [083 — REALITY_MLKEM_KEYSHARE](../../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-083) | The `X25519MLKEM768` filter removed (upstream removed it in `v1.14.5`); `AuthKey` from the key the server picks; `chrome` passes Xray ≥ v26.9.8 | D |
| [086 — UTLS_FORK](../../TASKS/086-UTLS_FORK/SPEC.md) | Consolidated task (2026-12-08): the uTLS fork and fingerprint presets, every bump of the fork; rows 086, 087, 118, 122, 123 are its records in HISTORY.md | O |
| [086 — UTLS_FORK_FIREFOX148](../../TASKS/086-UTLS_FORK/HISTORY.md#task-086) | The utls fork submodule: the Firefox 148 preset + reuse of one X25519 key in both entries, from metacubex itself since `v1.14.4-lx.35` and `v1.15.0-lx.1-rc.2`; `firefox` passes | C |
| [087 — UTLS_SAFARI_26_3](../../TASKS/086-UTLS_FORK/HISTORY.md#task-087) | The Safari 26.3 preset in the same fork, from metacubex itself since `v1.14.4-lx.35` and `v1.15.0-lx.1-rc.2`; `safari` passes; the decision on `edge`/`ios`/`android`/`360`/`qq` | C |
| [118 — UTLS_CHROME_155](../../TASKS/086-UTLS_FORK/HISTORY.md#task-118) | The Chrome 155 preset in the same fork under the explicit name `chrome_155` (ML-DSA in signatures, `trust_anchors`, hybrid before X25519); `chrome` stays Chrome 133 | D |
| [088 — REALITY_FRAGMENT_BYPASS](../../TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.md) | `tls.fragment` reaches the REALITY handshake | D |
| [089 — REALITY_KEY_SHARE_OPTION](../../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089) | `tls.reality.key_share`: `classical` / `hybrid` per node; the counterweight to 083 for networks that lose a long ClientHello | D |
| [090 — REALITY_SHORT_ID_OVERFLOW_PANIC](../../TASKS/090-REALITY_SHORT_ID_OVERFLOW_PANIC/SPEC.md) | `short_id` longer than 16 hex — the config error `invalid short_id` instead of a process panic in `hex.Decode`; client and server | C |
| [122 — UTLS_RELEASE_HANDSHAKE_STATE](../../TASKS/086-UTLS_FORK/HISTORY.md#task-122) | After a TLS 1.3 handshake the uTLS/REALITY connection releases the ClientHello, the key share keys and the extension objects (measured: −18…−25 KB per connection); ALPN is substituted once; the method is in the utls fork | D |
| [123 — UTLS_RANDOMIZED_CONSISTENT](../../TASKS/086-UTLS_FORK/HISTORY.md#task-123) | `randomized` always with ALPN and the hybrid in groups and shares; the `random` pool — only presets with the hybrid (chrome/firefox/safari) | D |

Tasks 053, 083, 086, 087, 088 and 090 are also hotfixes: the conditions for removing them and what to watch on a merge are in [HOTFIXES](../004-HOTFIXES/FEATURE.md).

## Documentation

- [docs-lx/lx-config.md](../../../docs-lx/lx-config.md) — §7 (`key_share`) and §9 (the ClientHello under `detour`).
- [docs-lx/xray-protocols-explained.md](../../../docs-lx/xray-protocols-explained.md) — how it works and how the fork does it: §1 (fingerprint, hybrid key share, fragmentation), §2 (REALITY), §3 (Vision).

## Maintenance notes

- **The REALITY server changes its acceptance rules without announcement.** Both silent cutoffs (053, 083) came from commits in XTLS/REALITY, not from release notes; the symptom is always the same — `reality verification failed`. On a new complaint of this kind, first check the Xray version on the server and the recent commits of the server's `tls.go`.
- **The utls fork cannot move to the refraction original**: the `badtls`/`ktls` linkname exports and upstream's REALITY server depend on it. On every bump of metacubex/utls upstream the fork branch moves to the new tag with the same five commits — one cherry-pick, three of ours for 118 and `ReleaseHandshakeState` for 122 (runbook §1.1). If `replace` slides onto bare metacubex, the core does not build with `with_utls`: metacubex has no Chrome 155 preset.
- **A hybrid filter can come back through a merge.** Upstream removed its own in `v1.14.5`. An unconditional filter in the REALITY client will fail the guards of 083/086/087 and of the `key_share` default; the filter is allowed only under `classical`.
- **The order of shares in the utls preset** is a silent failure point: if the library puts X25519 before the hybrid, the server cuts off everyone; the guard checks the order and multiplicity for the same four presets.
- **The apps keep the set of fingerprints in sync with the core.** LxBox warns on `edge`/`ios`/`android`/`360`/`qq` and stays silent on `chrome`/`firefox`/`safari`; if any of the three loses the hybrid in the core, the set must be narrowed in LxBox and in the launcher in the same delivery.
- **The ClientHello size is a two-sided risk.** The hybrid is needed by the server and hampers part of the networks; any change that affects the length of the first packet (a new preset, ECH, padding) should be checked both on acceptance and where the packet is cut.
