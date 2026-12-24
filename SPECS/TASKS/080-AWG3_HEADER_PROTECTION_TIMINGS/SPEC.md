# SPEC: 080 — AWG3_HEADER_PROTECTION_TIMINGS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) |
| Status | D (done) — DEVICE-VERIFIED 2026-09-05: a live AWG 3.1 server (standalone) and a node in the owner's launcher (core lx.33 under `lxd`, speedtest 35.67 Mbit/s) |
| Submodule | `submodules/wireguard-go` (branch `lx-1.15`; port of amneziawg-go `v0.2.19 → v3.1.20260828`, HEAD `b5928ef`) |
| Related | [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md) · [SPEC 005](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md) · [SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) · [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) · [SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) · [SPEC 031](../031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.md) · [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) |

> **The 1.15 line since 2026-12-24** (WireGuard is `sing-wireguard`, Tailscale is `sing-tailscale`: [SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)). Header protection, content padding and trailers are in the layer ([`awg_layer.go`](../../../transport/wireguard/awg_layer.go)); the timings, `disable_cookies` and the keepalive range are options of our `sing-wireguard` fork. A datagram with a live receiver index is still taken for data first.

The core supports AmneziaWG 3.0/3.1: header protection (`HeaderProtectionKey`),
content padding (`ContentPaddingAddition`), random trailers (`RandomTrailers`),
disabling cookies (`DisableCookies`), ranged timings (`RekeyAfterTime`,
`RekeyTimeout`, `RejectAfterTime`, `KeepaliveTimeout`, `MaxHandshakeAttempts`)
and the ranged peer `PersistentKeepalive` — along the whole chain config → UAPI
→ device, byte-compatible with amneziawg-go v3.1.

---

## Contents

- [1. Problem / context](#1-problem--context)
- [2. Goal](#2-goal)
- [3. What was done](#3-what-was-done)
- [4. Acceptance criteria — done](#4-acceptance-criteria--done)
- [5. Out of scope](#5-out-of-scope)
- [6. Risks / notes](#6-risks--notes)
- [7. Open questions](#7-open-questions)
- [8. Sources and the export format](#8-sources-and-the-export-format)

## 1. Problem / context

Before this task a node with an AmneziaWG 3.1 server did not come up in the
core. The owner's test server is a `vpn://` export with the container
`amnezia-awg2`, `protocol_version: "3.1"`. Its `.conf`, besides the AWG2 set
(`Jc/Jmin/Jmax`, `S1–S4`, `H1–H4 = 1..4`, empty `I1–I5`), contains:

```ini
HeaderProtectionKey = pBNb…Xgc=
ContentPaddingAddition = 10-100
RekeyAfterTime = 100-120
RekeyTimeout = 3-7
RejectAfterTime = 150-180
KeepaliveTimeout = 5-15
MaxHandshakeAttempts = 15-20
RandomTrailers = on
DisableCookies = on
[Peer] PersistentKeepalive = 25-35
```

The graft was at AWG 2.0 (based on amneziawg-go v0.2.19) and
knew none of these keys: UAPI rejected `header_protection_key` as an "invalid
UAPI device key". Without the key the client cannot tell a handshake response
from garbage, because the server encrypts the header of every packet.

[SPEC 031](../031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.md) §3/§3.1 in 2026-07
wrote these keys off as "unreleased development of the master branch, not part
of the protocol". Since then Amnezia has released them officially: amneziawg-go
`v3.0.0` ("feat: amneziawg 3.0", 2026-07) … `v3.1.20260828`; amneziawg-tools
`v3.0.20260730` (the `.conf` parser + netlink attributes for the kernel module)
and `v3.1.20260812` ("feat: add awg 3.1 params": `RandomTrailers`,
`DisableCookies`). The conclusion of [SPEC 031](../031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.md) is stale, and it carries a banner
about this.

## 2. Goal

A config carried over 1:1 from an AWG 3.1 export (`.conf` or `vpn://`) passes
`sing-box check`, and the endpoint does the handshake and keeps traffic with a server on
amneziawg-go v3.1. A config without AWG3 fields behaves as before (AWG2 / plain WG —
byte for byte).

## 3. What was done

### 3.1 The AWG 3.x protocol (from the amneziawg-go v3.1 sources)

Checked against the diff `v0.2.19..HEAD` (`device/{device,peer,noise-types,noise-protocol,
send,receive,timers,uapi}.go`), the README and amneziawg-tools `src/config.c`, `src/ipc-uapi.h`.

**Header protection.** Every datagram: `[S_k random bytes][message]`.
Keystream = ChaCha20(`header_protection_key`, nonce = the first 12 bytes of the datagram, i.e. of
the padding). The sender XORs the keystream from byte 0: for handshake messages
(init/response/cookie) — the whole message (148/92/64 bytes), for transport — only the
16-byte header (type, receiver index, counter); the AEAD payload is not touched.
The receiver strips keystream[0:4] from the type at every candidate offset `S1..S4`
(one nonce — the first 12 bytes of the datagram, regardless of the message kind), classifies
by `H1..H4`, then XORs the rest. Hence the requirement `S1–S4 ≥ 12`, which UAPI
checks on every `IpcSet` (stage merge that takes the already set key into account).

**Content padding addition** — instead of aligning the plaintext to 16: to the plaintext
of every transport packet `PickOne(min-max)` zeros are added, but no more than
`udpWindow − datagram size`, where `udpWindow` is the largest datagram seen
on this peer in either direction (starts at `DefaultUdpWindow = 500`). The zeros are inside the AEAD,
random on the wire.

**Random trailers** — for handshake messages: a random tail of length
`fastrandn(udpWindow − size)` (cookie — by `DefaultUdpWindow`), the receiver accepts
`size > expected` and truncates. For transport — if `content_padding_addition` is not set,
the same calculation gives an addition inside the AEAD.

**Disable cookies** — do not send a cookie reply and do not enter the under-load branch
(`!disableCookies && IsUnderLoad()`, fix `b5928ef`).

**Timings** — `UintRange` (uint64: hi<<32|lo) for each constant; computed by
helpers: `retransmitHandshakeTimeout`/`sendKeepaliveTimeout` = PickOne;
`newHandshakeTimeout` = keepalive.Hi + rekey.PickOne; `keyRefreshTimeoutReceiving` =
reject.PickOne − keepalive.Lo − rekey.Lo; `keychainExpireTime` = reject.Hi;
`rekeyMinTimeout` = rekey.Lo; `maxHandshakeAttempts` = PickOne per cycle.
The peer's `persistent_keepalive_interval` is also a `UintRange`, PickOne on every arming.

**UAPI keys** (device): `header_protection_key=<hex>`, `content_padding_addition`,
`rekey_after_time`, `rekey_timeout`, `reject_after_time`, `keepalive_timeout`,
`max_handshake_attempts` (`N` | `N-M`), `random_trailers`, `disable_cookies`
(`strconv.ParseBool`: `1`/`true`); peer: `persistent_keepalive_interval=N-M`.

### 3.2 Port into the graft (`submodules/wireguard-go/device`)

The whole diff was ported; the differences are below. All edits are under the
markers `lx:` / `lx:begin awg3`.

| File | What |
|------|-----|
| `noise-types.go` | `HeaderCipherKey`, `UintRange`, `AtomicUintRange` (replacement for `magicHeader`; `magic-header.go` removed) |
| `constants.go` | `DefaultUdpWindow = 500` |
| `device.go` | `junk`/`paddings` → atomics, `headers` → `AtomicUintRange`, `headerProtection.key`, `contentPaddingAddition`, `timings`, `randomTrailers`, `disableCookies`; `keychainExpireTime()` in `SendKeepalivesToPeersWithCurrentKeypair` |
| `peer.go` | `timers.maxHandshakeAttempts`, `persistentKeepaliveInterval AtomicUintRange`, `udpWindow`; `rekeyMinTimeout()` in Start/Expire; window reset on roaming |
| `noise-protocol.go` | `PickOne()` for types, `JunkPackets()`, `HeaderProtectionCipher()` |
| `send.go` | the datagram layout is built in-place: `[headroom][s4][header][sealed]`; init/response/cookie with padding+cipher+trailer; `randomPaddingAddition`/`randomTrailer`; `isKeepalive`; timings |
| `receive.go` | keystream/typeHash, the new `DeterminePacketTypeAndPadding` (size,type,padding), cipher stripping by kind, `elem.padding` (padding stays in the buffer, TUN write with an offset), `udpWindow`, keepalive by `packet[0]==0`, `disable_cookies` |
| `timers.go` | timing helpers; all constants go through them; `maxHandshakeAttempts` |
| `uapi.go` | new keys; `ipcSetDevice` with `fromDevice`/`mergeWithDevice` (S1–S4 ≥ 12 with a key); get path |
| `lx_giveup_rebind.go` | `sessionProvablyDead` by `keychainExpireTime()` |

**Differences from the reference** (they do not affect the wire):

1. **The first batch after start.** The TUN reader grabs `s4` before the blocking `Read`,
   and `IpcSet` arrives later (sing-box order: `NewDevice → IpcSet → Up`) — in the
   reference the first batch goes out in the old layout (padding 0) and is
   dropped by the server. In ours `RoutineEncryption` treats the current `s4` as authoritative and
   moves the plaintext under it (`memmove` in the same buffer); an injection tight buffer
   that lacks room is dropped with a verbose log. Caught by the test
   `TestAWG3EndToEnd` ("Header protection failed … at least 12 bytes" in the log).
2. **`udpWindow` reset on roaming** — the reference compares `conn.Endpoint` as
   an interface by identity; `StdNetBind` returns a new pointer for every
   datagram, so the window is reset on every batch and is effectively ≈500. In
   ours the comparison is by `DstToString()` — the window grows to the maximum
   the peer has seen. The addition is still bounded by the range (`10-100`); the
   difference shows only for packets within 100 bytes of the window.
3. **`headerProtection.key` is an `atomic.Pointer`**, not an `RWMutex` (an RLock on every packet).
4. **`JunkPackets`**: the `jmin>jmax` guard is kept ([SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md); in the reference the unsigned
   `max-min` overflows into a multi-gigabyte `make`) and so is the inclusive `jmax`.
5. **`UintRange.PickOne`** for the full range `0..2^32-1` (`hi-lo+1` = 0 in uint32;
   the reference returns the constant `lo`) — `rand.Uint32()`, the [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) guard is kept.
6. **`HeaderProtectionCipher`** checks the nonce length (the reference slices `crypt[:12]`
   beyond `len`), an error → the packet is dropped instead of panicking.
7. **Injection (`InputPacket/InputPackets`)** is allocated by size ([SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)/[025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md)):
   `outboundLayout` + `outboundTailroom` (reserve for the addition), the addition is clamped by
   the buffer's `cap` — it never goes outside the buffer.
8. **Elements dropped in encryption** (`packet=nil`) are skipped by the sender;
   the reference sends an empty datagram.
9. **`Timer`** is left ours (isPending + `pauseManager.WaitActive`, [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)); in
   the reference there is a `duration` for the log text — in ours the durations in logs are computed by
   helpers.
10. **IpcGet**: `random_trailers`/`disable_cookies` are emitted only when enabled;
    `persistent_keepalive_interval` — always (parity with WireGuard xplatform), `h1–h4` —
    always (as in the AWG2 graft: the defaults 1–4 are stored on the device).
11. **`maxHandshakeAttempts`** = 0 (the peer did not start through `timersStart`) → the
    device default, not "give up on the very first retry".

### 3.3 The core (`option/`, `transport/wireguard/`)

- `option.AWGRange` (string: `""` | `"N"` | `"N-M"`, uint32, N ≤ M; JSON number or
  string; single → number on marshal) — a common type for all "number-or-range"
  fields; `option.MagicHeader = AWGRange` (alias, old calls still compile).
- `AmneziaWGOptions`: `header_protection_key` (base64), `content_padding_addition`,
  `rekey_after_time`, `rekey_timeout`, `reject_after_time`, `keepalive_timeout`,
  `max_handshake_attempts` (AWGRange), `random_trailers`, `disable_cookies` (bool).
  `IsSet()` accounts for them.
- `option.WireGuardPeer.PersistentKeepaliveInterval`: `uint16 → AWGRange` (an lx marker in the
  upstream struct; a JSON number as before). Passed through
  `transport/wireguard.PeerOptions` → `peerConfig.keepalive string` → IPC.
- `device_awg.go`: key emission; key base64 → hex (32 bytes, not zeros); `s1–s4 ≥ 12`
  with a key — a `sing-box check` error naming the field; `awgKeepaliveSpec`.
  `device_stub_awg.go`: without `with_awg` a ranged keepalive is rejected as an
  AWG field, a number passes.
- `lx-test/config/awg3_full.json` + lines in `lx-ci.yml` (positive and negative
  checks).
- Docs: `docs-lx/lx-config{,.ru}.md` (example, field count 30), `protocols-transports{,.ru}.md`
  (§2.1, §2.7, §2.8, §2.9, new §2.10), FEATURE 003, a banner in [SPEC 031](../031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.md).

## 4. Acceptance criteria — done

**Unit/e2e (submodule, `go test ./device ./conn`, plus `-race` on the AWG tests):**

| Test | What it pins |
|------|-----------|
| `TestAWG3EndToEnd` | a pair of devices with the full live-export set: TUN path A→B/B→A, injection; wire tap: the init/transport type is masked on the wire and stripped by ChaCha20(key, dg[:12]); the data datagram grew by 10..100 |
| `TestAWG3HeaderKeyMismatch` | different keys → no handshake, nothing delivered |
| `TestAWG3UapiRejectsShortPaddingWithHeaderKey` | `s4=8`+key → error; a partial `s2=4` with a key set → error, the value did not change; a zero key lifts the restriction |
| `TestUintRangeFromString`, `TestMagicHeaderGenerateFullRange` | parsing, the full range is not a constant |
| `TestAWG3PersistentKeepaliveRange`, `TestIpcGetReportsAWGParams`, `TestIpcGetPlainWireGuardOmitsAWGKeys` | IPC round-trip of all 9 keys + ranged keepalive; plain WG without AWG keys |
| earlier AWG tests ([SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md)/[026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md)/[041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md), `transport_padding_test`) | green with no change of semantics |

**Core** (`go test -tags with_awg,… ./option/... ./transport/wireguard/...` and without the tag):
`TestAWG3OptionsUnmarshal`, `TestPeerKeepaliveNumberCompat`, `TestAWG3RangeMarshalFidelity`,
`TestAWG3FieldsCountAsSet`, `TestAwgIpcLinesAWG3*`, `TestAwgIpcLinesHeaderKey*`,
`TestAwgKeepaliveSpec`, `TestAwgKeepaliveSpecStub`.

**Live, 2026-09-05, server 203.0.113.30:30565 (`amnezia-awg2`, `protocol_version 3.1`),
binary `make -f Makefile.lx lx-build`, config = the export 1:1, `mtu 1376`:**

| Check | Result |
|----------|-----------|
| `sing-box check` (live config, `awg3_full.json`, `awg2_*.json`) | OK |
| handshake | `sending handshake initiation` → `received handshake response` in the same second, on the first attempt |
| `curl -x socks5h://… https://api.ipify.org` | `203.0.113.30` (the server's IP) |
| `http://example.com`, `https://example.com`, `https://1.1.1.1/cdn-cgi/trace` | 200 |
| `https://speed.cloudflare.com/__down?bytes=1000000` | 200, 1 000 000 B, ~217 KB/s — full-MTU packets with `s4`+padding pass |
| rekey | a repeat handshake after 107 s (`rekey_after_time 100-120`; the WG constant would give 120), the response came at once |
| `www.google.com`, `www.gstatic.com` | timeout through this server while the other HTTPS and a 1 MB download work — unavailability on the server/hosting side, not the core |

**Loopback e2e of two core instances (a replacement for the runbook §1.4 "device
run" for the reworked send/receive paths), 2026-09-05:** "server" = a
`wireguard` endpoint with `listen_port` and `route.final: direct`, "client" = an
endpoint with a `mixed` inbound and DNS through the tunnel, both on 127.0.0.1
over the core's UDP sockets (`StdNetBind`), binary `lx-build`. The client has no
`auto_detect_interface` (binding to en0 does not allow sending to loopback —
`sendmsg: socket is already connected`).

| Mode | Handshake | example.com / 1.1.1.1 / 300 KB |
|-------|----------|--------------------------------|
| plain WireGuard | ✅ | 200 / 200 / 200 |
| AWG2 (`s1=28 s2=121 s3=25 s4=9`, ranged `h1–h4`, `jc=4`, `i1`) | ✅ (junk/i1 on the server — `unknown type`, expected) | 200 / 200 / 200 |
| AWG3 (the live-export set, `keepalive "25-35"`) | ✅ | 200 / 200 / 200 |

The stand script is `e2e.py` in the session scratchpad (not in the repo: the keys are generated on the fly).

**Device-verified in the owner's launcher, 2026-09-05:** the `vpn://` export was
imported into singbox-launcher (v1.5.5, core `1.14.0-lx.33` under `lxd`), node
`server-17` with all the AWG3 fields; a speedtest through the node — 35.67
Mbit/s download (U1 HOST, Frankfurt). The first attempt with the export's `mtu
1376` gave "handshake and keepalive are there, HTTP goes, HTTPS/large does not":
the `home` router was at that moment sending the LAN through MASQUE, the path
MTU from the Mac was ≈1390 and fragments were lost (`ping -b en0 -D -s 1372` →
frag needed), 1448-byte datagrams did not pass. With `mtu 1280` (a repacked
`vpn://`) it works. This is not an AWG3 defect but the MTU budget of nested
tunnels (§2.6 of the
[doc](../../../docs-lx/protocols-transports.md#26-mtu-budget)); the launcher
import should clamp the MTU of AWG nodes to 1280.

## 5. Out of scope

- **The server side** (`AdvancedSecurity`, answering a cookie reply as a server)
  — the fork is client-first
  ([CONSTITUTION §3.1](../../CONSTITUTION.md#31-scope)); `SendHandshakeCookie`
  was ported for symmetry, but the client does not need it.
- **`vpn://` import in the launcher/LxBox** — the new keys must be mapped when parsing
  the export (see §8). A client-side task.

- **AAR/device run** — not done; the protocol part is pure Go, with no platform
  edits.

## 6. Risks / notes

- **`random_trailers` × wide `h1–h4` ranges** — the receiver tries any datagram
  longer than `S_k + size_k` as a handshake by the type word; with a wide range
  the share of false matches on data packets = width/2³² (the packet then fails
  the MAC and is dropped). A property of the reference, kept 1:1; a warning in
  the docs. AWG3 exports keep `h1–h4 = 1..4`. The pitfall is on the receiving
  side, so the client can close only the downlink (its own receiver): check the
  candidate "transport with a known receiver index" before the handshake
  candidates (the 32-bit index from `indexTable` is a signal of the same order
  as 2⁻³² for a single `h`). The uplink is classified by the server's receiver
  on the reference, the client does not affect it: full protection is by config
  only. The downlink is closed in
  [SPEC 081](../081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.md) (owner's
  decision 2026-09-05).
- **A `chacha20.Cipher` allocation per datagram** in both directions with the
  key enabled — as in the reference; an optimization candidate if it is
  noticeable in a profile.
- **Timings are not validated for sense** (`rekey_after_time` >
  `reject_after_time` is accepted, and the tunnel will keep dropping) — copy the
  server's export.
- **Reserve `MessageEncapsulatingTransportSize`** (8, as in upstream, since [SPEC 112](../112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.md)) — the in-place
  layout puts it before the padding; `crypt` and the header are counted from it.

## 7. Open questions

None. The `vpn://` format and the key mapping for the launcher are in §8.

## 8. Sources and the export format

- amneziawg-go: `git diff v0.2.19 HEAD` (HEAD `b5928ef`, 2026-08-28): commits
  `457d920` (3.0), `1f50ad7` (3.1: trailers/cookies), fixes `08d68cd` (keepalive with
  padding = `packet[0]==0`), `1b86b2a` (cap/len of the cookie), `da11c9f` (udpWindow in
  `randomPaddingAddition`), `b5928ef` (under-load with `DisableCookies`).
- Official documentation: [docs.amnezia.org → AmneziaWG](https://docs.amnezia.org/documentation/amnezia-wg/)
  (sections Header Protection, Content Padding, Random Trailers, Disabling Cookie Reply,
  Custom Timings — all 9 keys of 3.1; the ranged `PersistentKeepalive` is not described there) and
  [README of amneziawg-go](https://github.com/amnezia-vpn/amneziawg-go/blob/master/README.md)
  (the `[AWG 3+]` sections: Header protection, Content padding, Timings, including
  `PersistentKeepalive` as a `range`; `RandomTrailers`/`DisableCookies` are described only in
  commit `1f50ad7` and the tools parser).
- amneziawg-tools: `src/config.c` (`key_match("HeaderProtectionKey")` …
  `("DisableCookies")`), `src/ipc-uapi.h` (`header_protection_key=%s` hex,
  `random_trailers=%u`), `src/uapi/linux/linux/wireguard.h` (netlink).
- The Amnezia `vpn://` export: `base64url(qCompress(json))`, where `qCompress` =
  4 bytes big-endian length + zlib; in the JSON `containers[].awg.last_config`
  is a string with JSON whose key `config` is the text of the `.conf`
  (`[Interface]` with all the keys above, `[Peer]` with `PersistentKeepalive =
  25-35`); `protocol_version: "3.1"`; `mtu` is there too (`1376`). The mapping
  into the core's JSON is in
  [protocols-transports.md §2.7](../../../docs-lx/protocols-transports.md#27-mapping-an-awgconf-11).
