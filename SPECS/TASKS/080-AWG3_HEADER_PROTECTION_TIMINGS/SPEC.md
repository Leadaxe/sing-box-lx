# SPEC: 080 — AWG3_HEADER_PROTECTION_TIMINGS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) |
| Status | D (done) — DEVICE-VERIFIED 2026-09-05: a live AWG 3.1 server (standalone) and a node in the owner's launcher (core lx.33 under `lxd`, speedtest 35.67 Mbit/s) |
| Code | [`transport/wireguard/awg_layer.go`](../../../transport/wireguard/awg_layer.go) and [`submodules/sing-wireguard/lx.go`](https://github.com/Leadaxe/sing-wireguard-lx/blob/238da1d51960788077dc268ee6da8370d3265065/lx.go) (branch `lx-1.15`); on the 1.14 line — `submodules/wireguard-go`, a port of amneziawg-go `v0.2.19 → v3.1.20260828`, HEAD `b5928ef` |
| Related | [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md) · [SPEC 005](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md) · [SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) · [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) · [SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) · [SPEC 031](../031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.md) · [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) |

The core supports AmneziaWG 3.0/3.1: header protection (`HeaderProtectionKey`),
content padding (`ContentPaddingAddition`), random trailers (`RandomTrailers`),
disabling cookies (`DisableCookies`), ranged timings (`RekeyAfterTime`,
`RekeyTimeout`, `RejectAfterTime`, `KeepaliveTimeout`, `MaxHandshakeAttempts`)
and the ranged peer `PersistentKeepalive`, byte-compatible with amneziawg-go v3.1. Header protection, content padding and
trailers are done by our layer around the WireGuard module; the timings, `DisableCookies` and the keepalive range — by the
module, through options of our `sing-wireguard` fork.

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

The core was at AWG 2.0 (a `wireguard-go` fork with a graft based on amneziawg-go v0.2.19) and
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
by `H1..H4`, then XORs the rest. Hence the requirement `S1–S4 ≥ 12`, which the UAPI of amneziawg-go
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

**UAPI keys of amneziawg-go** (device): `header_protection_key=<hex>`, `content_padding_addition`,
`rekey_after_time`, `rekey_timeout`, `reject_after_time`, `keepalive_timeout`,
`max_handshake_attempts` (`N` | `N-M`), `random_trailers`, `disable_cookies`
(`strconv.ParseBool`: `1`/`true`); peer: `persistent_keepalive_interval=N-M`. `sing-wireguard` has no UAPI, we hand the
values over as Go structures.

### 3.2 The layer and the module

| Where | What |
|------|-----|
| `awg_layer.go` `newAWGLayer` | parses and checks all the keys; `awgHeaderProtectionKey` — base64, 32 bytes, not zeros, every one of `S1–S4 ≥ 12` |
| `awg_layer.go` `encode` | the datagram: `[S_k padding][message][trailer]`, the type word, the keystream over the header |
| `awg_layer.go` `decode` | takes the keystream off the type word and the receiver index, tells the kind ([SPEC 081](../081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.md)), then takes it off the rest; a handshake message is cut to its size, that is off with the trailer |
| `awg_layer.go` `padContent` | zeros behind the packet before it is sealed, for data (`PrepareOutbound`) and keepalives (`PrepareKeepalive`); the module's own alignment to 16 is off then (`apply` sets its `MTU` to 0) |
| `link_lx.go` `linkPeer.window` | the largest datagram seen on the path in either direction, from 500 up |
| `sing-wireguard` `lx.go` | `Range`, `Timings`, the pick of the keepalive interval; `giveUp` by the number of attempts |
| `sing-wireguard` `handshake.go`, `wireguard.go` | `HandshakeType`, `WireType` — the MACs are taken over the type word of the wire; `DisableCookies` |

The module combines the timings the same way as §3.1 (`Timings` in `lx.go`): `silence` = keepalive.Max + a pick of rekey_timeout,
`refreshReceiving` = a pick of reject − keepalive.Min − rekey_timeout.Min, a key lives for reject.Max, the least time between two
initiations is rekey_timeout.Min, `max_handshake_attempts` is picked per cycle.

A padded keepalive needs no sign of its own on receive: the module takes the length of the IP packet from its header, and
zeros are no IP packet (`sourceIP` in `receive.go`).

**Differences from the reference** (they do not affect the wire format):

1. **Reset of the window on roaming** — amneziawg-go compares the endpoint as an interface by identity, and its bind
   returns a new pointer for every datagram, so the window is reset on every batch and is effectively ≈500. Ours goes back
   to 500 only when the address of the peer has changed (`linkPeer.Authenticated`), so it grows to the largest datagram
   the path has carried. The addition is still bounded by the range (`10-100`); the
   difference shows only for packets within 100 bytes of the window.
2. **The content padding also stops at the room kept behind the packet** (`contentRoom`): the upper bound of
   `content_padding_addition`, but no more than 1024 bytes, and 500 when only `random_trailers` is set.
3. **Junk**: `jmin > jmax` is rejected by the config check ([SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md); in the
   reference the unsigned `max-min` overflows into a multi-gigabyte `make`); `jmax` is inclusive.
4. **The full range `0..2^32-1`** (`hi-lo+1` = 0 in uint32; the reference returns the constant `lo`) — `Range.Pick`
   counts in 64 bits.
5. **The nonce length** is checked: a datagram shorter than 12 bytes is dropped (the reference slices `crypt[:12]`
   beyond `len`).
6. **The receive order**: data with a live receiver index first ([SPEC 081](../081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.md)).
7. **`max_handshake_attempts` not set** — a handshake cycle ends by upstream's clock, 90 seconds, not by 18 attempts.
   When it is set, the count is that of the reference: limit + 2 initiations go out.
8. **The delay of a retry** is the pick of `rekey_timeout` plus upstream's random 0–334 ms.

### 3.3 The core (`option/`, `transport/wireguard/`)

- `option.AWGRange` (string: `""` | `"N"` | `"N-M"`, uint32, N ≤ M; JSON number or
  string; single → number on marshal) — a common type for all "number-or-range"
  fields; `option.MagicHeader = AWGRange` (alias, old calls still compile).
- `AmneziaWGOptions`: `header_protection_key` (base64), `content_padding_addition`,
  `rekey_after_time`, `rekey_timeout`, `reject_after_time`, `keepalive_timeout`,
  `max_handshake_attempts` (AWGRange), `random_trailers`, `disable_cookies` (bool).
  `IsSet()` accounts for them.
- `option.WireGuardPeer.PersistentKeepaliveInterval`: `uint16 → AWGRange` (an lx marker in the
  upstream struct; a JSON number as before). `awgKeepalive` in `device_awg.go` turns it into
  `PeerOptions.PersistentKeepalive` and `PersistentKeepaliveMax` of the module.
- An error in a key, a range or `s1–s4 < 12` with a key names the field and is found by `sing-box check`.
  `device_stub_awg.go`: without `with_awg` a ranged keepalive is rejected as an
  AWG field, a number passes.
- `lx-test/config/awg3_full.json` + lines in `lx-ci.yml` (positive and negative
  checks).
- Docs: `docs-lx/lx-config{,.ru}.md`, `protocols-transports{,.ru}.md`
  (§2.1, §2.7, §2.8, §2.9, §2.10), FEATURE 003.

## 4. Acceptance criteria — done

**The layer against the `wireguard-go` fork** (`go test -tags with_awg ./transport/wireguard/`, real UDP on the loopback):

| Test | What it pins |
|------|-----------|
| `TestAWGAgainstReference` | traffic both ways, either side starts; profiles "awg 3.0, header protection", "awg 3.0, content padding", "awg 3.1, trailers", "awg 3.1, a live export" with all the keys of §1 |
| `TestAWGHeaderMismatch` | another `h1`, another `s2`, no key → nothing delivered |
| `TestAWGCookies` | a handshake under load with a cookie, header protection and `H1`–`H4`, with either side loaded |
| `TestAWGTrailersVary` | the lengths of the initiations differ and stay within the window of 500 |
| `TestAWGLayerHeaderKeyRequiresPadding`, `TestAWGLayerHeaderKeyFormat`, `TestAWGLayerAWG3InvalidRange`, `TestAwgKeepalive`, `TestAwgKeepaliveStub` | errors of the config name the field |

**Options** (`go test ./option/`): `TestAWG3OptionsUnmarshal`, `TestPeerKeepaliveNumberCompat`,
`TestAWG3RangeMarshalFidelity`, `TestAWG3FieldsCountAsSet`. **The `sing-wireguard` fork**: `TestTimingsLimitAttempts`,
`TestRangePick`.

**Two cores over the loopback, 2026-12-24**: the 1.15 line on `sing-wireguard` against `v1.15.0-lx.1-rc.10` on the
`wireguard-go` fork, both ways, AWG 3.1 among them ([SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)). A
live AWG 3.1 server was not run on `sing-wireguard`.

Everything below was measured on the 1.14 line, on the `wireguard-go` fork. The unit and e2e tests of that port are in
`submodules/wireguard-go/device` (`awg3_e2e_lx_test.go`, `lx_ipcget_awg_test.go`).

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

- **The server side** (`AdvancedSecurity`)
  — the fork is client-first
  ([CONSTITUTION §3.1](../../CONSTITUTION.md#31-scope)). A cookie reply under load is sent by the module, with
  `disable_cookies` it is not.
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
  candidates (the 32-bit receiver index is a signal of the same order
  as 2⁻³² for a single `h`). The uplink is classified by the server's receiver
  on the reference, the client does not affect it: full protection is by config
  only. The downlink is closed in
  [SPEC 081](../081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.md) (owner's
  decision 2026-09-05).
- **A `chacha20.Cipher` per datagram** in both directions with the
  key enabled — as in the reference; the cost per packet of the layer was not measured on a router.
- **Timings are not validated for sense** (`rekey_after_time` >
  `reject_after_time` is accepted, and the tunnel will keep dropping) — copy the
  server's export.
- **`reserved` of WARP in the same peer** does not go with header protection: the receive side zeroes bytes 1–3 of the
  padding, which are a part of the nonce ([SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) §3.4).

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
