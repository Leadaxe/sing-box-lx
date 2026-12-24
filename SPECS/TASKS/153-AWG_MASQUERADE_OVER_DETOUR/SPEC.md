# SPEC: 153 — AWG_MASQUERADE_OVER_DETOUR

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [003-AWG](../../FEATURES/003-AWG/FEATURE.md) (masquerade burst before the handshake); touches [009-MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md) (the `lx.quic_sniff_decoy` key from [task 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) is extended to AWG) · [SNIFF_GUARD](../../FEATURES/019-SNIFF_GUARD/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) + F (feature) — an AWG endpoint with masquerade through a `detour` to a sniffing relay does not come up; new key `lx.awg_masquerade` |
| Status | C (complete) — first released in `v1.14.4-lx.31`; the `lx.awg_masquerade` key was removed in [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) (owner, 2026-11-07): any value is a load error, the burst is sent on every path; the byte before the burst goes by `lx.sniff_guard` now (§0). At closure on 2026-11-04/05: fork hook, key, burst filter, path probe, fork and lx-layer units (`c7f24d3f8`); loopback stand 2026-11-05 (Xray `v26.10.31`, `destOverride` with `quic`, without `routeOnly`): all eight rows of the matrix as in §4.3 — control `all`+`off` 0/3 with the destination substituted in the Xray log, `direct`+`off` (the defaults on that date) 3/3 without the burst, `all`+`detour` 3/3 with the byte, direct path 3/3 with the byte and without, plain WG through the relay 3/3 (§6); issue #64 closed |
| Branch | `lx`; fork `submodules/wireguard-go` branch `lx-awg2-v007`; on the 1.15 line the code is in `transport/wireguard` |
| Build tag | — (`option`, `common/lxdatagram`, `transport/wireguard` are always built; `with_awg` is needed for the AWG fields to pass loading at all) |
| Source | [Issue #64](https://github.com/Leadaxe/sing-box-lx/issues/64) (owner, 2026-11-04) from two independent field reports in the LxBox Telegram chat, 2026-11-03 |
| Related | [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) (§5.2 — the same case, then left to the config; the decoy byte), [009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) (per-handshake decoy `ip=quic`, `SetDecoyPacketsFunc`), [007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.md) (AWG over a WG detour), [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) (the "kernel socket" check on the conn as dialed) |

## Contents

- [0. TL;DR](#0-tldr)
- [1. Field reports (LxBox Telegram, 2026-11-03)](#1-field-reports-lxbox-telegram-2026-11-03)
- [2. Mechanism](#2-mechanism)
- [3. Why through a `detour` the burst is removed, not only covered with a byte](#3-why-through-a-detour-the-burst-is-removed-not-only-covered-with-a-byte)
- [4. Implementation](#4-implementation)
- [5. Config](#5-config)
- [6. Verification](#6-verification)
- [7. Files](#7-files)

## 0. TL;DR

**How it is now.** The `lx.awg_masquerade` key was removed in [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) (owner, 2026-11-07), any
value is a load error `lx.awg_masquerade is removed: the AmneziaWG masquerade burst is sent
on every path`. The masquerade burst goes on every path. The case of this task, a `detour` to a sniffing relay, is closed by
`lx.sniff_guard`: when the `quic` label of the socket's path says to protect with `decoy_first_byte`, a one-byte datagram goes
before a burst that starts QUIC-shaped. The filter is `transport/wireguard/handshake_burst_lx.go` (§4.1–4.2). The keys, the
reasons for removing the burst, the interaction table and the stand (§3, §4.3, §5, §6) are described as they were in lx.31–lx.32; the implementation of that time is in
[HISTORY.md](HISTORY.md).

An AmneziaWG endpoint with masquerade (`ip=quic` or a static `i1`) through a `detour` to VLESS/Xray
does not come up, while the same endpoint directly and plain WireGuard through the same `detour` work.
The decoy is a real QUIC Initial with the SNI from `id`, and it is the first datagram of the UDP association;
the Xray QUIC sniffer parses it and, with `destOverride: ["quic"]` and without `routeOnly`, rewrites
the destination of the whole association to this SNI — the AWG handshake behind it goes to a foreign domain.

Two changes were made, both in the lx layer:

1. `lx.awg_masquerade`: `all` (default) / `direct`. In `direct` mode, through a `detour`, the
   masquerade burst (per-handshake decoy, `i1`…`i5`, junk `Jc`) is not sent at all; the protocol fields the server
   checks (`S1`–`S4`, `H1`–`H4`, AWG 3.x header protection, padding, trailers) are left untouched.
2. `lx.quic_sniff_decoy` ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)) reaches AmneziaWG: when the burst is sent and starts with a
   QUIC-shaped packet, and the mode selects this path, the same one-byte datagram goes before it.

They were independent. The defaults (`all` + `off`) were the behavior before the task: the burst goes on any path
(owner's decision, 2026-11-05), and the case of a `detour` to a sniffing relay was closed by the config —
by item 1 (`direct`) or item 2 (the burst stays, the byte goes before it); whoever sits behind a home router with a sniffing
proxy on the direct path turned on 2 in `direct`/`all`, as for MASQUE.

## 1. Field reports (LxBox Telegram, 2026-11-03)

- Tester A: public VLESS nodes from several lists as `detour`, WARP AWG and then their own
  WireGuard server with AWG masquerade as the endpoint. Plain WG through the `detour` connects; AWG through
  the same `detour` does not, on all client versions (including a month-old build), all servers
  and endpoints. Once in the morning it came up on one server and never again.
- Tester B: their own paid VLESS, WARP AWG with obfuscation as the endpoint: "AWG with obfuscation through
  a chain does not work either", directly — "everywhere".

The matrix of the June issue #2 (AWG with a `detour` to WG/AWG hung the core): back then AWG → VLESS worked.
The WARP AWG profiles carried only junk (`Jc/Jmin/Jmax`), without `i1`; random junk does not
parse as QUIC. The `ip=quic` decoy appeared later ([SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md), per-handshake generation in lx.13), and
the WARP generators now issue `i1`. This matches "it worked in June, now it is dead on every client
version": the trigger is the content of the first datagram, not a client regression.

## 2. Mechanism

The handshake burst order (`awgLayer.burst` and `linkPeer.sendInitiation` on the 1.15 line,
`SendHandshakeInitiation` in `submodules/wireguard-go/device/send.go` on 1.14 — the order is the same):

1. the per-handshake decoy `ip=quic` ([SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md));
2. the templates `i1`…`i5`; a `dns`, `stun` or `sip` profile stands in the place of `i1`;
3. `Jc` random junk datagrams;
4. the initiation itself (`[S1 padding][initiation][trailer]`).

Each entry is a separate datagram. With `ip=quic`, the first datagram the detour conn sees at all is
a QUIC Initial with a ClientHello and the SNI from `id`.

Xray sniffs the first payload of a UDP session (`app/dispatcher`), tries the QUIC sniffer regardless of the
destination port, and with `quic` in `destOverride` and without `routeOnly` replaces the destination with the SNI.
Further datagrams of the same association go there too: the WireGuard handshake goes to `<id>:<port>`
and never reaches the server. If the first datagram is the initiation, the sniffer does not recognize it, there is no substitution,
and everything works. This explains every row of the reports, including the "odd" server that came up
(`routeOnly: true` or no `quic` in `destOverride`). The port does not matter: the QUIC sniffer works on any
UDP port, so tester A's own server on a non-443 port fails the same way.

The analysis on the loopback stand and the Xray log with the substituted destination — [SPEC 060 HISTORY](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) §5.2.

## 3. Why through a `detour` the burst is removed, not only covered with a byte

Masquerade is needed on the first mile. Through a `detour` the first mile sees the outer protocol (VLESS, WG,
Hysteria…), not the inner burst, so there it protects nothing and costs:

- traffic: an Initial of ~1200 bytes, up to five `i` packets and up to `Jc` junk datagrams of up to `Jmax` bytes
  per handshake, again on every retry and rekey; inside a WG `detour` — under a reduced MTU;
- diagnostics: a dump on the server or a proxy log shows the decoys and the resolution of fake SNIs instead of a
  clean WireGuard handshake;
- reliability: the one-byte decoy relies on the proxy looking only at the first datagram; removing
  the burst relies on nothing.

The protocol fields stay because the server checks them: padding `S1`–`S4`, types `H1`–`H4`,
AWG 3.x `header_protection_key`, `content_padding_addition`, `random_trailers`, timings.
Only what the server ignores is removed: decoys, `i` packets, junk.

The byte before the burst is needed in two cases: `awg_masquerade=all` through a `detour` (the user wants the burst
inside the tunnel for their own reasons) and a direct path behind a home router with a sniffer — the case
of `direct`/`all` in [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) for MASQUE. A DPI that classifies by the Initial itself does not react to an extra
datagram; a sniffer that looks only at the first one never gets to the Initial. There is no evidence that the extra byte is a signature by itself,
so the knob is offered, not imposed.

## 4. Implementation

### 4.1 The place of the filter in the burst

`linkPeer.sendInitiation` ([`link_lx.go`](../../../transport/wireguard/link_lx.go)) takes the burst from `awgLayer.burst` as bare
datagrams in the order of §2, hands it to the filter (`Link.guard`), sends what the filter returned, each datagram in a send of
its own, and then the initiation. The first failed send ends the attempt. Without a filter the burst goes as assembled. The
layer knows nothing about paths or keys, the filter knows nothing about AmneziaWG parameters: `S1`–`S4`, `H1`–`H4`, header
protection and trailers are put on the initiation after it.

### 4.2 `transport/wireguard` — the filter and the path

- `handshake_burst_lx.go` — `newHandshakeBurstFilter(node, path, logger)`: `node` is the handle of the endpoint in
  `lx.sniff_guard`, `nil` when the block does not cover it, and no filter is installed then. An empty burst, a burst that does
  not start QUIC-shaped (long header 0x80 + fixed bit 0x40, RFC 9000 §17.2) and an error of `path` leave the burst as it is.
  Otherwise the label of the path is read (`Node.Peek`), and with the method `decoy_first_byte` a byte goes in front.
- The decision is taken once per generation of the socket: a retry of the handshake goes into the same UDP stream, and the relay
  has already decided. The outcome of the handshake moves no label. An endpoint without a `detour` reads the label at every
  handshake.
- `link_detour_lx.go` — `detourDialer.path`: the filter asks for the path before the first datagram has opened the socket, so
  the socket is dialed ahead and parked, and `ListenPacket` hands it to the transport. A failed send, a rebind and a suspend
  make the next question dial again.
- The path is a property of the conn, not of the config (`lxdatagram.GuardPath`): a `detour` to `direct` and a `detour` to a group
  (selector, urltest, of any nesting) in which `direct` is currently selected give a kernel socket and
  count as a direct path; the same group on a proxy is a detour, from the next dial. Without a `detour` the path is direct.
- `common/lxdatagram/kernel.go` — `IsKernelSocket`, `IsKernelPacketConn`: descent through transparent
  wrappers down to `syscall.Conn` — replaceable readers, simple packet adapters that a group
  wraps around a member's `ListenPacket` socket, the power-report counters of the default dialer.

Tests: `handshake_burst_lx_test.go` — the byte by the label (`TestHandshakeBurstFilterByLabel`), a filter only for a covered
endpoint, one decision per socket generation, the byte only before a QUIC-shaped burst, a path error, the parked socket
(`TestDetourPath`); `TestSniffDecoyAheadOfBurst` in `link_lx_test.go` — over real UDP: byte, `i1`, initiation, one dial.
`common/lxdatagram/kernel_test.go` — a socket under one and two selectors and under counters is a kernel socket, a proxy conn
under the same wrappers is a detour.

### 4.3 Interaction table

The two keys of lx.31–lx.32, both removed since:

| Path | `awg_masquerade` | `quic_sniff_decoy` | First datagrams |
|---|---|---|---|
| direct | direct / all | off / detour | decoy, i1…, junk, init |
| direct | direct / all | direct / all | byte, decoy, i1…, junk, init |
| detour | direct | any | init |
| detour | all | off / direct | decoy, i1…, junk, init (behavior before the task) |
| detour | all | detour / all | byte, decoy, i1…, junk, init |

Now only two rows are left, on any path: with the byte, when `lx.sniff_guard.quic` says to protect the path with
`decoy_first_byte`, and without it.

## 5. Config

The key as it was in lx.31–lx.32; now it is a load error (`option/lx.go`, `LXRemovedAWGMasquerade`), so is
`lx.quic_sniff_decoy`. The byte is configured by `lx.sniff_guard`, see [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) and
`docs-lx/lx-config.md`.

The key was in the root `lx` block ([SPEC 098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md)), next to `quic_sniff_decoy`, global for all AWG endpoints:

| Value | The burst is sent |
|---|---|
| `"all"` / `true` / no key (**default**) | on any path, including through a `detour` |
| `"direct"` / `false` | only on a kernel socket (no `detour`, `detour` to `direct`, or `detour` to a group in which `direct` is currently selected); through a proxy/tunnel — the initiation alone |

```json
"lx": { "awg_masquerade": "direct" }
```

Parsing was the same as for `quic_sniff_decoy`: a string enum, a bool accepted for symmetry and written back as a
mode; `all` canonicalized to the absence of the key; an unknown value — a load error.
`lx.quic_sniff_decoy` got no new key: its modes applied to the AWG burst as they were.

## 6. Verification

Everything in this section was run on the 1.14 line, on the `wireguard-go` fork; the stand with Xray was not repeated on
`sing-wireguard`.

Done on 2026-11-04: units of the fork and the lx layer, `go vet`, build under `LX_TAGS` and without `with_awg`.

Loopback stand on the owner's Mac, 2026-11-05 — the stand of [SPEC 060 HISTORY](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) §5.2 (generator, keys, Xray relay `v26.10.31` with `destOverride` `http`/`tls`/`quic`, `routeOnly: false`, `finalRules` allow 127/8), build of the working tree `c7f24d3f8`: a sing-box WireGuard server on `127.0.0.1:51153`, a client endpoint `jc 4/40/70`, `ip: quic`, `id: nonexistent.invalid`, `ib: chrome`, through a vless relay (XUDP, in one row — without packing) or directly; three HTTP requests through the tunnel to a target in the LAN. Counters from the client trace log and the Xray log (`failed to open connection to udp:nonexistent.invalid:51153` = destination substitution).

| Path | `awg_masquerade` | `quic_sniff_decoy` | Result | Burst removed | Byte | Substitution in Xray |
|---|---|---|---|---|---|---|
| detour | all (default) | off (default; behavior before the task) | 0/3 | — | — | 8 |
| detour | direct | off (default) | 3/3 | yes | — | 0 |
| detour, without packing | direct | off | 3/3 | yes | — | 0 |
| detour | all | detour | 3/3 | — | yes | 0 |
| detour | all | direct | 0/3 | — | — | 8 |
| direct | direct | direct | 3/3 | — | yes | 0 |
| direct | direct | off | 3/3 | — | — | 0 |
| detour, plain WG | — | — | 3/3 | — | — | 0 |

Each row is as in the §4.3 table. The device was not run; the steps from issue #64 for a field analysis:

1. Your own VLESS (Xray) with `sniffing: { enabled: true, destOverride: ["quic"] }` without `routeOnly`.
2. An AWG endpoint with `ip=quic`, `ib=chrome`, `Jc=4`, standard `H1`–`H4`, `S1=S2=0`, the peer — your own
   WireGuard server; `detour` = this VLESS.
3. Before the change: the handshake does not pass; `tcpdump` on the WireGuard server shows nothing from the VLESS host;
   the VLESS host resolves the decoy SNI.
4. After, `awg_masquerade=direct`: the handshake passes on the first attempt; the dump on the server shows only the initiation and transport from the
   VLESS host, nothing from the burst.
5. Defaults (`awg_masquerade=all`, `quic_sniff_decoy=off`): fails as before.
   `awg_masquerade=all`, `quic_sniff_decoy=detour`: comes up; the dump at the VLESS entry — byte,
   Initial, junk, initiation.
6. Direct path, `quic_sniff_decoy=direct`: the byte before the Initial, the handshake passes; the direct path with
   `off` — byte for byte today's burst.
7. Plain WG through the same `detour` — unchanged in all modes.

## 7. Files

- `transport/wireguard/handshake_burst_lx.go`, `handshake_burst_lx_test.go` — the filter
- `transport/wireguard/link_lx.go` — `sendInitiation`, `sendBurst`, the installation in `NewLink`, `burstDestination`
- `transport/wireguard/link_detour_lx.go` — the path and the parked socket
- `transport/wireguard/awg_layer.go` — `burst`
- `common/lxdatagram/decoy.go` — `SniffDecoy`, `GuardPath`; `kernel.go`, `kernel_test.go` — `IsKernelSocket`,
  `IsKernelPacketConn`
- `common/lxsniffguard` — the labels, `Node.Peek`
- `option/lx.go` — `LXRemovedAWGMasquerade`, `LXRemovedQUICSniffDecoy`: the removed keys give an error
- [HISTORY.md](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) and [SPEC.md](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) of task 060 — §5.2 refers here
- `SPECS/FEATURES/003-AWG/FEATURE.md` — the section "Masquerade burst and `detour`", the task row
