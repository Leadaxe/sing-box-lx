# SPEC: 086 — UTLS_FORK

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [REALITY](../../FEATURES/017-REALITY/FEATURE.md) · [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | Standing area task: the `submodules/utls` fork submodule ([Leadaxe/utls-lx](https://github.com/Leadaxe/utls-lx)), the `tls.utls.fingerprint` presets, the core's uTLS wrappers. Every fork bump and every new preset is an edit to this SPEC.md and an entry in [HISTORY.md](HISTORY.md) |
| Status | O (open) — live. Everything below is shipped in releases: Firefox 148 and Safari 26.3 since `v1.14.1-lx.2`/`lx.3`, `chrome_155` since `v1.14.2-lx.13`, handshake state release and the consistent `randomized` since `v1.14.3-lx.15`, the fork on `metacubex/utls v1.9.0-alpha.1` since `v1.14.4-lx.35`. The Xray stand verified `chrome`, `firefox`, `safari`; `chrome_155`, `randomized` and a long-lived connection after state release were not checked on the stand, and the AAR was not run against the stand on a device |
| Build tag | none of its own: everything is inside `with_utls`, like all of `common/tls/utls_*`; the fork is wired in with `replace` in `go.mod` |
| Related | [FEATURE 017](../../FEATURES/017-REALITY/FEATURE.md); [083 REALITY_KEY_SHARE](../083-REALITY_KEY_SHARE/SPEC.md) (hybrid share, `AuthKey`, `key_share`); [088](../088-REALITY_FRAGMENT_BYPASS/SPEC.md) (REALITY fragmentation); [051](../051-UPSTREAM_MERGES/SPEC.md) (submodules during a sync); [048](../048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md) (fork submodule precedent); [009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) (AWG QUIC masquerade on utls presets); [runbook §1.1](../../../docs-lx/lx-release-runbook.md); register [FEATURE 004](../../FEATURES/004-HOTFIXES/FEATURE.md) |
| Consolidated from | [086](HISTORY.md#task-086) (2026-09, the fork and Firefox 148), [087](HISTORY.md#task-087) (2026-09, Safari 26.3), [118](HISTORY.md#task-118) (2026-10, Chrome 155), [122](HISTORY.md#task-122) (2026-10, handshake state release), [123](HISTORY.md#task-123) (2026-10, consistent `randomized`) |

The task describes the utls fork and the uTLS fingerprints in the core; new changes in this area go here too. New behavior is added by editing SPEC.md and writing a HISTORY.md entry, not under a new number (owner's decision 2026-12-08).

## 1. What the core does now

The Xray REALITY server ≥ v26.9.8 accepts only a ClientHello with the hybrid share `X25519MLKEM768` before `X25519` ([083](../083-REALITY_KEY_SHARE/SPEC.md)). The share comes from the utls preset; the core does not replace the fingerprint. So the area keeps three things:

1. **The utls fork** with what `metacubex/utls` lacks but the core needs: the Chrome 155 preset and the method that releases handshake state.
2. **The mapping of `fingerprint` names to presets**, including `random` and `randomized`, which always carry the hybrid.
3. **The uTLS connection wrapper**, which hands the first handshake to the upstream wrapper and, after the TLS 1.3 handshake, releases the ClientHello, the key share keys and the extension objects: −18…−25 KB per live connection ([122 §2, report](HISTORY.md#task-122-implementation-report)).

## 2. The utls fork now

| | Value |
|---|---|
| Repository | `Leadaxe/utls-lx` — a standalone repository, not a GitHub fork (like `gvisor-lx`, `sing-tun-lx`); remotes in the checkout are `origin`, `metacubex`, `refraction` |
| Branch | `lx` (the default; `branch = lx` in `.gitmodules`). No force pushes, old gitlinks stay reachable |
| Gitlink | `5b1d579` (2026-11-14) — move to the new base, a commit with two parents: the old line (`ad69b19` = `v1.8.7` + eight commits) and the moved one; the tree = the moved one |
| Base | `metacubex/utls v1.9.0-alpha.1` — `require` in the core's `go.mod`, same as the upstream sing-box pin |
| Wiring | `replace github.com/metacubex/utls => ./submodules/utls`, the `lx:begin utls-firefox148` block in `go.mod`. The module path is unchanged: `//go:linkname` in `common/badtls` and `common/ktls` resolve, and the upstream REALITY server comes from the same module |

Five commits sit on top of the tag, all about Chrome 155 and state release:

| Commit | Source | What | Entry |
|---|---|---|---|
| `162c1cd` | ours, a subset of refraction `f08c33d` | only the `MLDSA44/65/87` codepoints and the stringer; no ML-DSA signature check (it needs `crypto/mldsa`, Go 1.27) | [118](HISTORY.md#task-118) |
| `e4b1808` | `cherry-pick -x` of refraction `6ebdceb` | the `HelloChrome_155` preset, `TrustAnchorsExtension` (`0xca34`), 28 Chrome Root Store IDs, GREASE in `signature_algorithms`, the `testdata/chrome155_clienthello.hex` capture | [118](HISTORY.md#task-118) |
| `8a87f04` | ours | removed `TestChrome155MLDSAHandshake` and `TestChrome155PresetOwnership`, test import paths switched to `metacubex/utls` | [118](HISTORY.md#task-118) |
| `5878f85` | ours | `HelloChrome_Auto` stays `HelloChrome_133` | [118](HISTORY.md#task-118) |
| `cf9f705` | ours, new file `u_conn_release_lx.go` + test | `(*UConn).ReleaseHandshakeState()` | [122](HISTORY.md#task-122) |

Firefox 148 with a shared X25519 key (refraction `fc716b2` + `ddebe39`, [086](HISTORY.md#task-086)) and Safari 26.3 (refraction `aa6edf4`, [087](HISTORY.md#task-087)) come from metacubex itself since `v1.9.0-alpha.1`; our cherry-picks remain only in the history of the old line. `git diff --stat v1.9.0-alpha.1 HEAD` in the fork shows 19 files: Chrome 155, the ML-DSA codepoints, `trust_anchors`, `u_common.go`, `u_conn_release_lx*.go` and their tests.

## 3. `fingerprint` presets

The mapping is `uTLSClientHelloID` in `common/tls/utls_client.go`. An unknown name is a load error `unknown uTLS fingerprint: <name>`. The Xray names `randomizednoalpn` and `hello*` are not accepted ([123 §6](HISTORY.md#task-123)).

| `fingerprint` | Preset | `key_share` shares | Origin | REALITY to Xray ≥ v26.9.8 |
|---|---|---|---|---|
| `chrome`, `""`, `chrome_psk`, `chrome_psk_shuffle`, `chrome_padding_psk_shuffle`, `chrome_pq`, `chrome_pq_psk` | `HelloChrome_Auto` = `HelloChrome_133` | GREASE, `X25519MLKEM768`, `X25519` | metacubex; `Auto` = 133 is held by a fork commit | works |
| `chrome_155` | `HelloChrome_155` | same as 133; plus ML-DSA in `signature_algorithms` and `trust_anchors`, the ClientHello is about 200 bytes longer ([118](HISTORY.md#task-118)) | fork | by the guard tests; not checked on the stand |
| `firefox` | `HelloFirefox_Auto` = `HelloFirefox_148` | `X25519MLKEM768`, `X25519` (one key in both entries), P-256; GREASE ECH | metacubex | works ([086](HISTORY.md#task-086)) |
| `safari` | `HelloSafari_Auto` = `HelloSafari_26_3` | GREASE, `X25519MLKEM768`, `X25519` | metacubex | works ([087](HISTORY.md#task-087)) |
| `edge`, `ios`, `360`, `qq`, `android` | `*_Auto`; `android` is `HelloAndroid_11_OkHttp` | classical only | metacubex | rejected |
| `random` | one of `chrome`, `firefox`, `safari`, once per process | same as the one picked | core | works |
| `randomized` | `HelloRandomizedALPN`, seed once per process; weights: TLS 1.3, P-256 not first, hybrid always in groups and shares | `X25519MLKEM768`, `X25519`, P-256; ALPN always | core, `utls_randomized_lx.go` | by the guard tests; not checked on the stand ([123](HISTORY.md#task-123)) |

`chrome_155` is in the `enum` tag of the `Fingerprint` field (`option/tls.go`, the line under `// lx:`); `docs/schema.json` was not regenerated — it is an upstream artifact.

## 4. Seams in the core

- `common/tls/utls_client.go` — three `// lx:` lines of the area: `case "chrome_155"` ([118](HISTORY.md#task-118)); `lxRandomFingerprints()` as the last line of `init` ([123](HISTORY.md#task-123)); `Client` returns `newLXUTLSConn(…)` instead of the upstream `utlsALPNWrapper` ([122](HISTORY.md#task-122)). The other `// lx:` markers in the file belong to other tasks ([060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md), [088](../088-REALITY_FRAGMENT_BYPASS/SPEC.md), [156](../156-RECORD_FRAGMENT_EXPLICIT_FALSE/SPEC.md)).
- `common/tls/reality_client.go` — `releaseHandshakeState(uConn)` after the `verified` check ([122](HISTORY.md#task-122)).
- `common/tls/utls_randomized_lx.go` — the `random` pool and the `randomized` assembly.
- `common/tls/utls_release_lx.go` — `lxUTLSConn`, `releaseHandshakeState`.
- `go.mod` — the `replace` and a comment on the fork's contents.

## 5. Rules and guarantees

- **The core does not replace the fingerprint.** What is in `fingerprint` is what goes out; the hybrid is a property of the preset ([083](../083-REALITY_KEY_SHARE/SPEC.md)).
- **`chrome` = Chrome 133, Chrome 155 only by the name `chrome_155`** (owner's decision 2026-10-08). 155 has two risks that 133 does not: ML-DSA is advertised but the fork cannot verify such a signature; a server that knows `trust_anchors` may return a chain under a Chrome root the client does not have ([118, "Owner's decision"](HISTORY.md#task-118)).
- **Hybrid before `X25519`, once** in `key_share` and `supported_groups` for `chrome`, `chrome_155`, `firefox`, `safari`, the whole `random` pool and `randomized` on any seed.
- **REALITY `AuthKey`** is computed from `KeySharePrivateKeys.Ecdhe`, and from `MlkemEcdhe` when that is `nil`. In Firefox 148 these are the same object, so key reuse does not diverge from the [083](../083-REALITY_KEY_SHARE/SPEC.md) contract ([086, criterion 4](HISTORY.md#task-086)).
- **`random` and `randomized` are chosen once per process**, so they have no variants without the hybrid and without ALPN: otherwise a REALITY + gRPC/XHTTP node does not work until restart ([123 §1–§2](HISTORY.md#task-123)). The other `randomized` fields (ciphers, signatures, extension order, ALPS, padding) are random, as upstream.
- **The first handshake is done entirely by the upstream `utlsALPNWrapper`** — `lxUTLSConn` calls it under a mutex and holds no handshake logic of its own. So everything upstream fixes in the wrapper reaches the uTLS connection: the ALPN override, the ALPS filter (only protocols from ALPN stay in ALPS; without them the extension is not sent) and the translation of an ECH rejection into a `crypto/tls` error, on which the dial repeats the handshake with the config from the server. After success `lxUTLSConn` takes the protocol list away from the upstream wrapper: a repeated call goes into the `isHandshakeComplete` fast path without rebuilding. After an error the list stays and a retry rebuilds the ClientHello, as upstream. Without `NextProtos` the preset's ALPN and ALPS go out ([122 §3.1](HISTORY.md#task-122), [2026-12-08 change](HISTORY.md#wrapper-2026-12-08)).
- **State release happens only after a successful TLS 1.3 handshake.** The core zeroes `HandshakeState.Hello`, `ServerHello`, `State13`, `Extensions`; the fork's method clears `clientHelloSpec`, `echCtx`, `ech`. The core calls the method through an interface check; without the fork only the core's part remains. On TLS 1.2 the state stays: browser presets enable renegotiation themselves through `renegotiation_info`. On a handshake error the state is not touched and REALITY goes to fallback with an intact `UConn` ([122 §5 R1, R1a](HISTORY.md#task-122)).
- **Known limitation:** an implicit handshake from `UConn.Read`/`Write` bypasses `lxUTLSConn`, with no ALPN override (as upstream) and no release. There are no callers in the tree ([122 §3.1](HISTORY.md#task-122)).
- **Apps keep their set in sync with the core.** LxBox (`kRealityHybridFingerprints`) and the launcher contract stay silent on the `chrome`, `firefox`, `safari` family and warn on the rest. If the core loses the hybrid for any of these names, the apps must narrow their set in the same delivery ([086, "Removal condition"](HISTORY.md#task-086)).

## 6. Boundaries

- Client only: the fork's `RealityServer` is not touched.
- There are no hybrid presets for `edge`, `ios`, `android`, `360`, `qq` in either metacubex or refraction; the core does not invent them, the apps do the substitution (owner's decision 2026-09-16, [087, "Boundaries"](HISTORY.md#task-087)).
- ML-DSA signature verification is not ported until Go 1.27.
- `chrome_155` is not added to LxBox or the launcher contract (owner's decision 2026-10-08): the name is only for hand-written core configs.
- Changes in the fork are only what the ported preset requires and new `*_lx.go` files; behavior that can be set through the public utls API (the `randomized` weights) is changed in the core ([123 §2](HISTORY.md#task-123)).
- metacubex accepts no external PRs, so the fork is synced by our own effort only.

## 7. Guards and tests

**The core**, `go test -tags with_utls -ldflags=-checklinkname=0 ./common/tls/` (the [122](../086-UTLS_FORK/HISTORY.md#task-122) tests also under `-race`):

| File | Tests | What it holds |
|---|---|---|
| `utls_firefox148_lx_test.go` | `TestLxChromeFingerprintStaysChrome133`, `TestLxChrome155FingerprintIsOptIn`, `TestLxFirefoxFingerprintIsFirefox148`, `TestLxSafariFingerprintIsSafari26_3` | name → preset |
| | `TestLxRealityFingerprintsCarryHybridShareFirst` | hybrid before `X25519`, once, lengths 1216/32: `chrome`, `chrome_155`, `firefox`, `safari` |
| | `TestLxFirefox148ReusesClassicalKeyAcrossShares` | the X25519 tail of the hybrid = the `X25519` entry, `Ecdhe` and `MlkemEcdhe` are one object |
| `utls_randomized_lx_test.go` | `TestLxRandomizedAlwaysHybridAndALPN` (500 seeds), `TestLxRandomizedSeedDeterministic`, `TestLxRandomPoolCarriesHybrid` | `randomized` and the `random` pool |
| `utls_release_lx_test.go` | `TestLxUTLSReleaseAfterHandshake`, `…ConcurrentHandshake`, `…FailedHandshakeKeepsState`, `…KeepsTLS12`, `TestLxRealityReleaseAfterHandshake` | ALPN on the wire, release, repeated and concurrent `HandshakeContext`, an error, TLS 1.2, REALITY end-to-end |
| `utls_alps_lx_test.go` | `TestLxUTLSALPSFollowsALPNOnWire`, `TestLxUTLSECHRejectionCarriesRetryConfigs` | ALPN and ALPS in the bytes of the ClientHello that went into the socket (Chrome and Chrome 120, own list and preset); an ECH rejection from a `crypto/tls` server with a different key arrives as `tls.ECHRejectionError` with its config list |
| `reality_client_lx_test.go` | `TestLxRealityKeyShareDefaultKeepsHybrid`, `…ClassicalStripsHybrid` | `key_share` also on `random`/`randomized` |

Without the fork, `common/tls` does not build under `with_utls`: `HelloChrome_155` is not in metacubex. This build error serves as the guard for the `replace`; the Firefox 148 and Safari 26.3 checks pass on bare metacubex too, since `v1.9.0-alpha.1`.

**The fork**, `go test .` in `submodules/utls`: `TestChrome155CapturedClientHello` (comparison with a live Chrome 155 capture), `TestChrome155DefaultFingerprintRoundTrip`, `TestChrome155SignatureGREASESeed`, `TestChrome133CapabilitiesPreserved`, `TestTrustAnchorsExtension*`, `TestBoringGREASEPublicAPI`, `TestMLDSASignatureSchemeJSON`, `TestReleaseHandshakeState`, `TestReleaseHandshakeStateRenegotiation`.

**Neighbors on the same presets:** `transport/wireguard/quic_clienthello_utls_awg_test.go` (`with_awg,with_utls`) — `TestQUICInitialBrowserFingerprint`, `TestQUICInitialCaptureParity`. On the bump to `v1.9.0-alpha.1` they caught that `SetTransportParameters` erased the preset's parameters in the AWG QUIC masquerade (changelog `v1.14.4-lx.35`).

**Stand** ([086, criteria 4–5](HISTORY.md#task-086), [087](HISTORY.md#task-087)): Xray on loopback `127.0.0.1:14443`, VLESS + REALITY + `xtls-rprx-vision`, dest `www.apple.com` or `www.cloudflare.com` (not `www.microsoft.com`), Xray v26.9.9 / v26.7.28 / v26.7.11, `curl` to `generate_204` ×3 per fingerprint. 2026-09-16: `chrome`, `firefox`, `safari` — 204 everywhere; the core before the fix — `reality verification failed`. The field run is the node from singbox-launcher#124 through the launcher.

## 8. How to run a fork bump

A bump is needed when upstream sing-box raises `metacubex/utls` in `go.mod`, or when a new preset is needed. A counter bump of the pin during a core merge is not accepted blindly: submodules are sorted out before the merge ([runbook §1, §1.1](../../../docs-lx/lx-release-runbook.md)).

1. **Drift.** `merge-base --is-ancestor <tag> HEAD` and `diff --stat <tag> HEAD` in the fork — the delta contains only the files of §2. `git log <tag>..HEAD` does not work: metacubex rebuilds history between tags (`v1.9.0-alpha.1` is not a descendant of `v1.8.7`), so trees are compared.
2. **Re-graft.** A side branch from the new tag; `cherry-pick -x` the commits of §2. What the tag already carries drops out: the ML-DSA codepoints, if they are in the base; the commit with tests, if an ML-DSA check appeared; the Chrome 155 cherry-pick, if the base has `HelloChrome_155`. If the base itself switched `HelloChrome_Auto` to 155, the "Auto = 133" commit stays and the decision goes to the owner. Then a commit on `lx` with two parents (the old `lx` and the side branch) and the tree of the side branch. No force push; the fork is pushed before the superproject.
3. **Fork:** `go build ./...`, `go vet .`, `go test .` on the Go from `go.version`.
4. **Core:** the gitlink; `require` = the new tag; the comment of the `lx:begin utls-firefox148` block, runbook §1.1 and FEATURE 017 "Maintenance notes" — updated for the new commit set. `go list -m github.com/metacubex/utls` → `./submodules/utls`. The §7 tests: `common/tls` and `transport/wireguard` with `with_awg,with_utls`. `make -f Makefile.lx lx-build` with the full `LX_TAGS` (linkname `badtls`/`ktls`, `-checklinkname=0`); the AAR — a `lx-release` dry run in CI.
5. **Upstream wrappers.** Compare `init` in `utls_client.go` with our `lxRandomFingerprints`: it is a copy of the upstream logic, and an upstream change has to be carried into it. `utlsALPNWrapper.HandshakeContext` no longer has a copy here — `lxUTLSConn` calls it itself; check that it still rebuilds the ClientHello only for a non-empty protocol list, otherwise a repeated call after release will fail.
6. **Wire.** If the tag changes the `chrome`, `firefox` or `safari` presets, compare the raw ClientHello with the same refraction preset in a scratch module outside the core (the method of [086, criterion 3](HISTORY.md#task-086)); if the shares change — the Xray stand per §7.
7. **Apps.** If a name from the LxBox and launcher set loses the hybrid, the set is narrowed in the same delivery (§5).

**The HISTORY.md entry** goes at the top, under the table of contents. A bump: the anchor `<a id="bump-YYYY-MM-DD"></a>`, the heading `## YYYY-MM-DD — metacubex/utls <old tag> → <new tag>`. A new preset or another change in the area: the anchor `<a id="change-YYYY-MM-DD"></a>`, the heading `## YYYY-MM-DD — <what>`. The row in the contents table also goes at the top. A bump entry holds: the old and new gitlink; which commits were moved and which dropped, with the reason; cherry-pick conflicts and how they were resolved; what changed on the wire per preset; the checks of steps 3–6 and the stand, if there was one. The same commit edits §2 and §3 of this SPEC.md.

## 9. Removal condition

- **The fork:** metacubex releases a tag with `HelloChrome_155`, or upstream sing-box moves to a library that has it → remove the `replace` and the submodule; `case "chrome_155"` keeps working. State release then loses only the fork's part (about 2.9 KiB per connection); the core without the method works through the interface check ([122 §4](HISTORY.md#task-122)). Removing the fork earlier means removing `chrome_155`, and configs with it stop loading.
- **`utls_randomized_lx.go`:** upstream since the 2026-11-14 sync holds the `chrome`/`firefox`/`safari` pool and the "hybrid always" weights itself; our delta is only `HelloRandomizedALPN` instead of `HelloRandomized`. When upstream moves to the ALPN variant, delete the lx file and the line in `init`, and keep the [123](../086-UTLS_FORK/HISTORY.md#task-123) guard tests.

## 10. Open

1. **A stale comment in `utls_randomized_lx.go`:** it describes the upstream `init` before the 2026-11-14 sync (a pool with `edge`/`ios`, three independent random choices). Upstream differs from us only in `HelloRandomized` versus `HelloRandomizedALPN`, and the pool re-pick in `lxRandomFingerprints` duplicates upstream.
2. **The guard in the runbook does not match the new base:** runbook §3 names `TestLxFirefox…` as a sign of a drifted `replace` for `utls`, but since `v1.9.0-alpha.1` metacubex itself carries Firefox 148, and without our fork this test is green. A drifted `replace` is caught by the `chrome_155` preset: without the fork it does not build.
3. **The 2026-11-14 move is not in HISTORY.md:** it is described only in the `v1.14.4-lx.35` changelog and runbook §1.1. Decide whether to add an entry retroactively.
4. **Stands were not run:** `chrome_155` against Xray ≥ and < v26.9.8 and plain TLS through Cloudflare ([118](HISTORY.md#task-118)); `randomized` × VLESS-TCP-REALITY and gRPC-REALITY, 10 core restarts ([123 §4](HISTORY.md#task-123)); a connection longer than a minute after state release ([122 §6](HISTORY.md#task-122)); the AAR on a device against the Xray stand.
5. **The wrapper change is not checked on a live proxy node.** No working node with a uTLS fingerprint over plain TLS was found for comparison; on our own server and on handshakes with public servers lx.51 behaves like lx.50 ([2026-12-08 change](HISTORY.md#wrapper-2026-12-08)).
6. **ECH retry on a live server is not checked.** On an ECH rejection the uTLS library checks the certificate against the node name, not against the public name of the ECH config ([2026-12-08 change](HISTORY.md#wrapper-2026-12-08)); a server whose certificate covers only the public name will give a certificate error instead of a retry. Fixing this is a fork change, the owner's decision.
