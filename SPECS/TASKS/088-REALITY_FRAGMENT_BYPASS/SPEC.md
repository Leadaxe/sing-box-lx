# SPEC: 088 — REALITY_FRAGMENT_BYPASS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [REALITY](../../FEATURES/017-REALITY/FEATURE.md) · hotfix in [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) · [SNIFF_GUARD](../../FEATURES/019-SNIFF_GUARD/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — upstream: `RealityClientConfig.ClientHandshake` builds `utls.UClient` on the bare connection, bypassing the `tlsfragment` wrapper that the STD and uTLS clients get; `fragment` / `record_fragment` on REALITY nodes are written into the config and silently have no effect |
| Status | D (done) — device-verified; released in `v1.14.1-lx.4`; field run by the LxBox #142 reporter 2026-09-18 (Android, mobile network, server-side pcap): with `record_fragment` the server receives a whole 131-byte TLS record + the start of the next one, with `fragment` — first segments of 133/164 bytes; the REALITY handshake passes in all modes. Whether fragmentation cures the original complaint is not proven: the cause of the hangs is the network state, not the shape of the ClientHello |
| Branch | `lx` |
| Related | [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) — auto-`record_fragment` under `detour`, whose default did not reach REALITY before 088; [083](../083-REALITY_KEY_SHARE/HISTORY.md#task-083) — the hybrid key share, which grew the ClientHello to two TCP segments; [089](../083-REALITY_KEY_SHARE/HISTORY.md#task-089) — the second half of the answer to the same complaint (`reality.key_share`); LxBox [#142](https://github.com/Leadaxe/LxBox/issues/142) (the reporter found the workaround himself, from the code) |

> 🔀 **The 1.15 line:** the TLS split of a node is one key, `fragment: "segment" | "disorder" | "record"`; `fragment: true` and `record_fragment: true` are still read as `segment` and `record`, with a deprecation warning (`option/tls.go`). There upstream itself wraps the REALITY ClientHello (`clientHello.wrapConn`); our wrapper `wrapClientConn` stays in its place because it also applies `lx.sniff_guard` and `lx.detour` (`common/tls/sniff_guard_utls_lx.go`, `client_hello_lx.go`). The spec below uses the key names of 1.14.

**Touches:** `common/tls/utls_client.go` (helper `wrapClientConn`, `Client()` goes through it), `common/tls/reality_client.go` (`prepareClientHello` — the wrapper before `utls.UClient`; `ClientHandshake` = prepare + handshake), `common/tls/reality_client_lx_test.go` (guard tests, a file shared with [089](../083-REALITY_KEY_SHARE/HISTORY.md#task-089)), the HOTFIXES register, `SPECS/README.md`, [060 §3](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) (a note), `docs-lx/lx-config.{ru.,}md` §9, `docs-lx/lx-changelog.md`.

## Why

Before this task the options `fragment` and `record_fragment` had no effect on REALITY nodes. Two clients in `common/tls` wrapped the connection in `tlsfragment` before the handshake: STD (`std_client.go`) and uTLS (`utls_client.go`). The REALITY client builds `utls.UConn` itself, to replace `SessionId` before sending, and does so on the bare `conn`:

```go
uConn := utls.UClient(conn, uConfig, e.uClient.id)   // reality_client.go, before 088
```

The fields `fragment` / `recordFragment` / `fragmentFallbackDelay` sit in `e.uClient` — filled from the config and read by nobody. The consequences:

1. **An explicit `"fragment": true` / `"record_fragment": true` on a REALITY node does not work.** The config is accepted, there is no error, and the ClientHello goes out as one record. The #142 reporter tried both options on a live network and saw in the code why they are empty.
2. **The [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) default did not reach REALITY.** `applyDetourFragmentDefault` sets `RecordFragment = true` before dispatching by engine (and [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) states "STD, uTLS and REALITY get the same default"), but the REALITY path does not apply the flag. So a REALITY node behind a `detour` sent a whole ClientHello, and the "1488 passes, 1502 vanishes" threshold from [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) applies to it.
3. **After [083](../083-REALITY_KEY_SHARE/HISTORY.md#task-083) this became more visible.** The hybrid key share `X25519MLKEM768` adds 1216 bytes: the `chrome` ClientHello = 1720 bytes, `firefox` = 1885, `safari` = 1533 (measured in a test, without the record header) — always two TCP segments at MSS 1448. Before [083](../083-REALITY_KEY_SHARE/SPEC.md) (and upstream before `v1.14.5`) it was 594 bytes and fit in one.

`spoof` does not touch the REALITY path: it is rejected earlier in `newRealityClient` ("spoof is unsupported in reality"), so the only thing lost is fragmentation.

## What the fix does

One point instead of two copies: `UTLSClientConfig.wrapClientConn(conn)` — the `tlsfragment` wrapper by flags plus `applyTLSSpoof`. `UTLSClientConfig.Client()` calls it (behavior unchanged), `RealityClientConfig.prepareClientHello` calls it before `utls.UClient`. No new options: the ones already in the config work, plus the [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) default.

For testability `ClientHandshake` is split: `prepareClientHello(conn)` builds the UConn, applies the key share policy ([089](../083-REALITY_KEY_SHARE/HISTORY.md#task-089)) and seals `SessionId` — sending nothing; `ClientHandshake` = prepare + `HandshakeContext` + the `verified` check. The handshake logic and the [083](../083-REALITY_KEY_SHARE/SPEC.md) `AuthKey` contract did not change.

## Requirements

- **R1.** With `fragment` or `record_fragment`, the REALITY client writes the ClientHello through `tf.Conn`; without flags — onto the bare connection (no extra wrapper).
- **R2.** The [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) default (`DialedThroughDetour` → `record_fragment`) reaches REALITY without separate code: the wrapper reads the same `uClient` fields that [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) already fills.
- **R3.** Guard tests in `common/tls`: structural (the type of `UConn.NetConn()` by the flag matrix), wire (the first packet over `net.Pipe`: without flags — exactly one TLS record, with `record_fragment` — two or more) and wire for the [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) default (`NewClientWithOptions` with `DialedThroughDetour` and no flags → the REALITY hello goes out in several records; the idea of the test is Alex01d's, [PR #23](https://github.com/Leadaxe/sing-box-lx/pull/23), which arrived with the same fix a few hours before 088). All of them must fail if a merge brings back `utls.UClient(conn, …)` on the bare conn.
- **R4.** The existing `TestUTLSClient_Client_*` tests (the gate of the uTLS client wrapper) are green — the helper did not change their behavior.

## Acceptance criteria

1. `go test -tags with_utls -ldflags "-checklinkname=0" ./common/tls/` is green, including the new guard tests. ✅ 2026-09-17
2. Red check: with the `wrapClientConn` call removed from the REALITY path, both 088 guard tests fail. ✅ (`TestLxRealityClientHelloGoesThroughFragmentConn` — three subtests out of four, `TestLxRealityRecordFragmentSplitsFirstFlight`)
3. `make -f Makefile.lx lx-build` with the full `LX_TAGS`. ✅
4. A field run: the REALITY handshake with `fragment` and `record_fragment` passes. ✅ 2026-09-18, the #142 reporter (see "Status"). There was no run on a network that loses the hybrid hello — see "Remainder"

## Implementation — 2026-09-17

Measured on `net.Pipe` (a test, `chrome`, SNI `www.example.com`):

| Mode | First Write on the wire | TLS records |
|---|---|---|
| no flags | 1757 bytes | 1 |
| `record_fragment` | 1762 bytes (+5 for the second header) | 2 |
| `fragment` | 1418 bytes as the first piece, the rest after a pause | packet-split, as in the uTLS client |

`tlsfragment` cuts the first record around the SNI (`IndexTLSServerName`), so the number of records = the number of SNI labels before the public suffix + 1; with one label — two records. Chrome extensions are shuffled (`shuffle`) and the SNI can be anywhere — the `tlsfragment` parser finds it by structure, not by offset, so shuffling does not affect the parsing.

## Boundaries

- No new config keys. What to fragment and when is still decided by `fragment` / `record_fragment` and the [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) default.
- **Fragmentation does not help in every network.** If a middlebox does not reassemble segments and cuts everything it cannot see whole, splitting will make things worse; if it looks for a group or a size in the first segment, it will help. Only a run on a specific network can tell. In the #142 reporter's network the handshake passed in all modes on 2026-09-18, so its run gave no answer.
- The server side of REALITY is not touched.

## Remainder

- A field run of `record_fragment` on a REALITY node on a network where the hybrid ClientHello gets lost. Compare with [089](../083-REALITY_KEY_SHARE/HISTORY.md#task-089) `classical` on the same node.
- LxBox: the TLS fragmentation settings of REALITY nodes now take effect — if the UI hid them for REALITY as useless, show them.

## Removal condition

Upstream wires `fragment` / `record_fragment` into `RealityClientConfig` itself (at the time of the fix `upstream/stable` has no wrapper there) — then our helper and the call in `prepareClientHello` are dropped in favor of the upstream form. Check on every merge: `utls.UClient(` in `reality_client.go` must receive the result of `wrapClientConn`, not the input `conn`; the guard test `TestLxRealityClientHelloGoesThroughFragmentConn` fails in CI if it does not.
