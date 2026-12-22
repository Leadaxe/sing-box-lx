# FEATURE 017 — REALITY — REALITY client against current Xray: post-quantum key exchange, fingerprints, fragmentation

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature |
| Build tag | — (changes inside `with_utls`, which REALITY requires upstream too); the fork submodule `submodules/utls` = [Leadaxe/utls-lx](https://github.com/Leadaxe/utls-lx) |
| State | ✅ **Shipped, stand-verified**: hybrid key share on `chrome` (`v1.14.0-lx.36`), `firefox` (`v1.14.1-lx.2`, field confirmation), `safari` (`v1.14.1-lx.3`); `key_share` and fragmentation in REALITY (`v1.14.1-lx.4`, stand + guard tests, field run by the LxBox #142 reporter 2026-09-18). Stand: Xray v26.9.9 (after the cutoff), v26.7.28 and v26.7.11 (before) |

## Purpose

REALITY is a TLS layer in which the client looks like a browser talking to a decoy site, and the Xray server recognizes its own client by a secret hidden in the ClientHello. In sing-box it lives in the shared `tls` block and so is available to any outbound over TCP: VLESS, trojan, vmess, the XHTTP transport. The REALITY server develops together with Xray and from time to time tightens which ClientHello it accepts as its own; upstream sing-box does not keep up, and nodes from subscriptions **silently** fall through to the decoy site — from outside this is `reality verification failed`, indistinguishable from a wrong key.

The feature keeps the client side of REALITY compatible with current Xray and gives the user knobs where compatibility with the server and network passability pull in different directions:

- **Client version**: a server with `minClientVer` cuts off clients below the threshold — we announce exactly the required minimum.
- **Post-quantum key exchange**: Xray ≥ v26.9.8 accepts only a ClientHello with the hybrid key share `X25519MLKEM768` before `X25519`; upstream cut this share out — we send what the fingerprint carries, and compute `AuthKey` from the same key the server picks.
- **Fingerprints with the hybrid**: `chrome`, `firefox`, `safari` — the three presets in which a hybrid share exists at all; the utls fork adds `chrome_155`.
- **Per-node share choice**: a hybrid ClientHello is two to three times longer and goes out in two TCP segments, and some networks lose it — `key_share` lets you return the classical hello where the server is old and the network is picky.
- **Fragmentation**: `tls.fragment` acts on REALITY too, not only on plain TLS.

This is **not** [VLESS `encryption`](../012-VLESS_ENCRYPTION/FEATURE.md): that layer lives inside VLESS above the transport and protects the payload; here it is the handshake of TLS itself, and its job is to make the server accept the connection at all. They share only the primitive ML-KEM-768 + X25519. REALITY's post-quantum **signatures** (`pqv` / ML-DSA-65) and Xray's `spiderX` are outside the feature; a node connects to such a server, see "Limits".

## Controlled parameters

All knobs are in the outbound's `tls` block. No new build tags.

| Key | Type | Default | Meaning |
|------|-----|--------|-------|
| `tls.reality.enabled` / `public_key` / `short_id` | upstream | — | Enabling REALITY; unchanged |
| `tls.utls.fingerprint` | string | `chrome` | An upstream key, but it **decides the node's fate**: only `chrome`, `firefox`, `safari` carry the hybrid share (table below). The core does **not** substitute the fingerprint |
| `tls.reality.key_share` | `""` · `classical` · `hybrid` | `""` | `""` — as the fingerprint carries it; `classical` — `X25519MLKEM768` is cut out of `key_share` and `supported_groups` (only for Xray < v26.9.8); `hybrid` — the hybrid is required, on a fingerprint without it an explicit error. Any other value is an error at load |
| `tls.reality.client_version` | string `X.Y.Z`, each 0–255 | unset = `26.3.27` | The client version declared to the server's `minClientVer` / `maxClientVer`, for a server whose operator set other bounds. Digits only, no leading zeros; any other value, `""` included, is an error at load ([053 §1.5](../../TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.md#15-servers-with-other-bounds)) |
| `tls.fragment` / `tls.fragment_fallback_delay` | `"segment"` · `"disorder"` · `"record"` / duration | off, under `detour` too / `500ms` | Applied to the REALITY handshake the same way as to uTLS/STD. The former `fragment: true` (= `"segment"`) and `record_fragment: true` (= `"record"`) load with a deprecation warning; both at once are a load error. Protection from a relay that reroutes by SNI is [`lx.sniff_guard`](../019-SNIFF_GUARD/FEATURE.md) |

### Fingerprints and the hybrid share

| `fingerprint` | Share in the ClientHello | Xray ≥ v26.9.8 | Where the preset comes from |
|---|---|---|---|
| `chrome` (and `chrome_*`) | GREASE, **X25519MLKEM768**, X25519 | passes | metacubex/utls, Chrome 133; `chrome_155` — the utls fork |
| `firefox` | **X25519MLKEM768**, X25519 (one key in both entries) | passes | metacubex/utls, Firefox 148 |
| `safari` | **X25519MLKEM768**, X25519 | passes | metacubex/utls, Safari 26.3 |
| `edge`, `ios`, `android`, `360`, `qq` | X25519 only | rejected | neither metacubex nor refraction has presets with the hybrid — Xray has the same boundary; substitution is done in the apps (owner's decision 2026-09-16) |
| `random` | as the one drawn from `chrome`/`firefox`/`safari` | passes | pool without `edge`/`ios` (SPEC 123) |
| `randomized` | **X25519MLKEM768**, X25519, P-256; ALPN always | passes | `HelloRandomizedALPN`, hybrid always (SPEC 123) |

## Inputs

- **Node config**: the `tls` block with `reality`, `utls`, `key_share`, `fragment`.
- **Server reply**: the decoy certificate or a certificate signed with `AuthKey`.
- **Network**: path MSS/MTU and middlebox behavior on the first packet — the feature does not control them, but its knobs exist because of them.

## Outputs

- A **ClientHello** the server accepts: client version ≥ threshold, the hybrid share before the classical one exactly once, `AuthKey` from the key that matches the server's choice.
- **Explicit errors** where there used to be silence: an unknown `key_share` value or a malformed `client_version` — at load; `hybrid` on a fingerprint without the share — at the first handshake, with the name and version of the fingerprint.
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
- **An empty `key_share` = the fingerprint's behavior.** Rebuilding the config in the apps cannot silently change the policy: a missing field means "as before".
- **`AuthKey` is computed from the key the server will pick:** the pure X25519 from the ClientHello if there is one, otherwise the X25519 part of the hybrid — the order of the Xray/REALITY server code.
- **The hybrid share stands before the classical one and exactly once** in `key_share` and in `supported_groups` — the server's acceptance rule; the guard test holds it for all three fingerprints and fails in CI, not in the field.
- **Fragmentation is the handshake only**, traffic after it is not touched; REALITY gets the same wrapper as uTLS/STD, and `lx.sniff_guard` and `lx.detour.strip` act on it the same way.
- **Errors do not stay silent.** A typo in `key_share` — refusal at load; an unsatisfiable `hybrid` — refusal with text; a server that rejects the hybrid or its absence still stays silent (that is its property), which is why explicit knobs are needed on our side.
- **There is no automatic fallback between `hybrid` and `classical`.** A network that loses a hybrid ClientHello does not pass connections to the same server for about a minute after the first attempt, and a server error cannot be told from a network error without a second attempt.

## Limits

- **Client only.** The server side of REALITY is not touched in the fork.
- **Three fingerprints with the hybrid**, no more: presets for `edge`/`ios`/`android`/`360`/`qq` do not exist in the original source, and the core does not invent them.
- **Not DPI bypass.** The feature gives knobs (`classical`, fragmentation, `detour` outside) but does not promise that a specific network will pass the first packet: whether fragmentation helps or hurts is a property of the network.
- **`pqv` / ML-DSA-65** — the core does not verify Xray's second, post-quantum certificate signature, and we are not doing it for now. A connection to such a server is established without the second key: the server puts the ML-DSA-65 signature into a separate certificate extension and does not wait for a check from the client, while the core verifies the ordinary REALITY signature and skips the extension — an Xray client without `mldsa65Verify` behaves the same way. What is missing without the check: protection against server spoofing by an adversary able to break X25519 at the moment of the connection. Traffic encryption does not depend on it.
- **`spiderX`** — Xray's masking path to the cover site; the core has no such mechanism, not supported.
- **Not VLESS `encryption`** ([012](../012-VLESS_ENCRYPTION/FEATURE.md)) — an independent layer with an independent knob.

## Feature tasks

| Task | Role | Status |
|--------|------|--------|
| [053 — REALITY_MIN_CLIENT_VER](../../TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.md) | The client version in the session id = the minimum that Xray v26.7.11+ requires (`26.3.27`); the first silent REALITY cutoff. The per-node `client_version` for servers with other bounds (issue #88) | I |
| [083 — REALITY_KEY_SHARE](../../TASKS/083-REALITY_KEY_SHARE/SPEC.md) | Consolidated task (2026-12-08): the hybrid key share and the `key_share` knob; rows 083 and 089 are its records in HISTORY.md | D |
| [083 — REALITY_MLKEM_KEYSHARE](../../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-083) | The upstream `X25519MLKEM768` filter removed; `AuthKey` from the key the server picks; `chrome` passes Xray ≥ v26.9.8 | D |
| [086 — UTLS_FORK](../../TASKS/086-UTLS_FORK/SPEC.md) | Consolidated task (2026-12-08): the uTLS fork and fingerprint presets, every bump of the fork; rows 086, 087, 118, 122, 123 are its records in HISTORY.md | O |
| [086 — UTLS_FORK_FIREFOX148](../../TASKS/086-UTLS_FORK/HISTORY.md#task-086) | The utls fork submodule: the Firefox 148 preset + reuse of one X25519 key in both entries; `firefox` passes | C |
| [087 — UTLS_SAFARI_26_3](../../TASKS/086-UTLS_FORK/HISTORY.md#task-087) | The Safari 26.3 preset in the same fork; `safari` passes; the decision on `edge`/`ios`/`android`/`360`/`qq` | C |
| [118 — UTLS_CHROME_155](../../TASKS/086-UTLS_FORK/HISTORY.md#task-118) | The Chrome 155 preset in the same fork under the explicit name `chrome_155` (ML-DSA in signatures, `trust_anchors`, hybrid before X25519); `chrome` stays Chrome 133 | I |
| [088 — REALITY_FRAGMENT_BYPASS](../../TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.md) | `tls.fragment` reaches the REALITY handshake | D |
| [089 — REALITY_KEY_SHARE_OPTION](../../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089) | `tls.reality.key_share`: `classical` / `hybrid` per node; the counterweight to 083 for networks that lose a long ClientHello | D |
| [090 — REALITY_SHORT_ID_OVERFLOW_PANIC](../../TASKS/090-REALITY_SHORT_ID_OVERFLOW_PANIC/SPEC.md) | `short_id` longer than 16 hex — the config error `invalid short_id` instead of a process panic in `hex.Decode`; client and server | C |
| [122 — UTLS_RELEASE_HANDSHAKE_STATE](../../TASKS/086-UTLS_FORK/HISTORY.md#task-122) | After a TLS 1.3 handshake the uTLS/REALITY connection releases the ClientHello, the key share keys and the extension objects (measured: −18…−25 KB per connection); ALPN is substituted once; the method is in the utls fork | I |
| [123 — UTLS_RANDOMIZED_CONSISTENT](../../TASKS/086-UTLS_FORK/HISTORY.md#task-123) | `randomized` always with ALPN and the hybrid in groups and shares; the `random` pool — only presets with the hybrid (chrome/firefox/safari) — no "dead until restart" node | I |

Tasks 053, 083, 086, 087, 088, 090 are also listed as hotfixes in [HOTFIXES](../004-HOTFIXES/FEATURE.md) — their removal conditions and what to watch on a merge are there. Here is the state of the feature as a whole.

## Documentation

`docs-lx/lx-config.md` / `.ru.md` §7 (`key_share`) and §9 (the ClientHello under `detour`, including REALITY); the line "REALITY (post-quantum key share)" and the `key_share` subsection in the README; release notes `v1.14.0-lx.36`, `v1.14.1-lx.2`…`lx.4`.

A primer on the mechanics and the implementation in the fork — `docs-lx/xray-protocols-explained.md` / `.ru.md`: §1 (fingerprint, hybrid key share, fragmentation under `detour`), §2 REALITY (session id, two outcomes, server check, differences from upstream, an example, upstream's position), §3 Vision.

## Maintenance notes

- **The REALITY server changes its acceptance rules without announcement.** Both silent cutoffs (053, 083) came from commits in XTLS/REALITY, not from release notes; the symptom is always the same — `reality verification failed`. On a new complaint of this kind, first check the Xray version on the server and the recent commits of the server's `tls.go`, and do not look on our side.
- **The utls fork is a submodule**, the `badtls`/`ktls` linkname exports and upstream's REALITY server live with it, so we cannot move to the refraction original; on every bump of metacubex/utls upstream the fork branch moves to the new tag with the same five commits — one cherry-pick, three of ours for 118 and `ReleaseHandshakeState` for 122 (runbook §1.1). If `replace` slides onto bare metacubex, the build fails: `chrome_155` refers to a preset that only the fork has.
- **The upstream hybrid filter can come back through a merge.** An unconditional filter in the REALITY client will fail the guards of 083/086/087 and of the `key_share` default; the filter is allowed only under `classical`.
- **The order of shares in the utls preset** is a silent failure point: if the library puts X25519 before the hybrid, the server cuts off everyone; the guard checks the order and multiplicity for the three fingerprints.
- **The apps keep the set of fingerprints in sync with the core.** LxBox warns on `edge`/`ios`/`android`/`360`/`qq` and stays silent on `chrome`/`firefox`/`safari`; if any of the three loses the hybrid in the core, the set must be narrowed in LxBox and in the launcher in the same delivery.
- **The ClientHello size is a two-sided risk.** The hybrid is needed by the server and hampers part of the networks; any change that affects the length of the first packet (a new preset, ECH, padding) should be checked both on acceptance and where the packet is cut.
