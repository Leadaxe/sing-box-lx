# SPEC: 153 — AWG_MASQUERADE_OVER_DETOUR

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [003-AWG](../../FEATURES/003-AWG/FEATURE.md) (masquerade burst before the handshake); touches [009-MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md) (the `lx.quic_sniff_decoy` key from [task 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) is extended to AWG) · [SNIFF_GUARD](../../FEATURES/019-SNIFF_GUARD/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) + F (feature) — an AWG endpoint with masquerade through a `detour` to a sniffing relay does not come up; new key `lx.awg_masquerade` |
| Status | C (complete) — first released in `v1.14.4-lx.31`; the `lx.awg_masquerade` key was removed in [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) (owner, 2026-11-07): any value is a load error, the burst is sent on every path; the burst filter stays as a seam for the byte on `outbound_type: wireguard`. Below is the state at closure on 2026-11-04/05, kept as a chronology. 2026-11-04: fork hook, key, burst filter, path probe, fork and lx-layer units (`c7f24d3f8`); loopback stand 2026-11-05 (Xray `v26.10.31`, `destOverride` with `quic`, without `routeOnly`): all eight rows of the matrix as in §4.3 — control `all`+`off` 0/3 with the destination substituted in the Xray log, `direct`+`off` (the defaults on that date) 3/3 without the burst, `all`+`detour` 3/3 with the byte, direct path 3/3 with the byte and without, plain WG through the relay 3/3 (§6); issue #64 closed |
| Branch | `lx`; fork `submodules/wireguard-go` branch `lx-awg2-v007` |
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

State after [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) (owner, 2026-11-07): the `lx.awg_masquerade` key is removed, any
value is a load error `lx.awg_masquerade is removed: the AmneziaWG masquerade burst is sent
on every path`. The masquerade burst goes on every path (like the `all` default in lx.32), the filter
has no `direct` branch. The filter itself in `transport/wireguard/handshake_burst_lx.go` stays as a seam:
the byte before a QUIC-shaped burst follows `lx.quic_sniff_decoy` with `wireguard` in `outbound_type`,
on every handshake, without a retry ([SPEC 060 HISTORY](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) §3.4–3.5, §4). From here on the key is described
as it was in lx.31–lx.32.

An AmneziaWG endpoint with masquerade (`ip=quic` or a static `i1`) through a `detour` to VLESS/Xray
does not come up, while the same endpoint directly and plain WireGuard through the same `detour` work.
The decoy is a real QUIC Initial with the SNI from `id`, and it is the first datagram of the UDP association;
the Xray QUIC sniffer parses it and, with `destOverride: ["quic"]` and without `routeOnly`, rewrites
the destination of the whole association to this SNI — the AWG handshake behind it goes to a foreign domain.

Two changes, both in the lx layer:

1. `lx.awg_masquerade`: `all` (default) / `direct`. In `direct` mode, through a `detour`, the
   masquerade burst (per-handshake decoy, `i1`…`i5`, junk `Jc`) is not sent at all; the protocol fields the server
   checks (`S1`–`S4`, `H1`–`H4`, AWG 3.x header protection, padding, trailers) are left untouched.
2. `lx.quic_sniff_decoy` ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)) reaches AmneziaWG: when the burst is sent and starts with a
   QUIC-shaped packet, and the mode selects this path, the same one-byte datagram goes before it.

They are independent. The defaults (`all` + `off`) are the behavior before the task: the burst goes on any path
(owner's decision, 2026-11-05), and the case of a `detour` to a sniffing relay is closed by the config —
by item 1 (`direct`) or item 2 (the burst stays, the byte goes before it); whoever sits behind a home router with a sniffing
proxy on the direct path turns on 2 in `direct`/`all`, as they can already do for MASQUE.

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

The handshake burst order in the fork, `submodules/wireguard-go/device/send.go`,
`SendHandshakeInitiation`:

1. per-handshake decoys from `SetDecoyPacketsFunc` (`ip=quic|dns|stun|sip`, [SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md));
2. static `i1`…`i5` (CPS blobs);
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

### 4.1 The fork `submodules/wireguard-go` — one hook

`device.HandshakeBurstFunc func(burst [][]byte) [][]byte`, `Device.SetHandshakeBurstFunc`
(`device.go`, next to `SetDecoyPacketsFunc`). `SendHandshakeInitiation` (`send.go`) assembles
the burst as bare payloads — decoys, obfuscated `i1`…`i5`, junk without headroom — in this
order, hands it to the filter, and only what the filter returned gets `MessageEncapsulatingTransportSize`
bytes of headroom and goes before the initiation. `nil` — the initiation alone. Without a filter the burst goes as
assembled. All the policy is in the lx layer; the fork knows nothing about paths or keys.

Units (`device/lx_handshake_burst_test.go`): without a filter — decoy, `i1`, two junk, initiation;
the filter sees four bare payloads in this order and its prefix goes first; `nil` — the first
datagram of A is the initiation.

### 4.2 `transport/wireguard` — the filter and the path probe

- `handshake_burst_lx.go` — `newHandshakeBurstFilter(masquerade, sniffDecoy, pathIsKernel, logger)`:
  empty burst → `nil`; probe error → the burst as is (Send after it will report the failure);
  `masquerade != all` and the path is not a kernel socket → `nil` (one Debug per device);
  `lxdatagram.SniffDecoyAppliesTo(sniffDecoy, kernel)` and `burst[0]` is QUIC-shaped (long header
  0x80 + fixed bit 0x40, RFC 9000 §17.2) → a byte in front. Returns `nil` when neither
  can change the burst (`all` + `off`); the filter is then not installed.
- `client_bind.go` — `wireConn.kernel` is recorded in `connect()` (`lxdatagram.IsKernelSocket`
  for the connect path, `IsKernelPacketConn` for `ListenPacket`); `ClientBind.PathIsKernel()`
  dials when needed — a handshake that asks would dial on the first Send anyway — and
  returns the dial error as is.
- `endpoint.go` `Start` (`// lx: SPEC 153`): `pathIsKernel` = always `true` for `StdNetBind`
  (a UDP listener without `detour`), `clientBind.PathIsKernel` for `ClientBind`; the filter is installed
  when the endpoint has AWG fields. The path decision is the same as that of `SniffDecoyApplies` for
  QUIC dials ([SPEC 060 HISTORY](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) §3.1): a kernel socket on the conn as dialed, before the wrappers.
- The direct path is a property of the conn, not of the config: a `detour` to `direct` and a `detour` to a group
  (selector, urltest, of any nesting) in which `direct` is currently selected give a kernel socket and
  count as a direct path; the same group on a proxy is a detour, from the next dial. Both bind paths
  are classified the same way: connect (one peer with an IP address) and `ListenPacket` (a peer with a domain
  address or several peers).
- `common/lxdatagram/kernel.go` — `IsKernelSocket`, `IsKernelPacketConn`: descent through transparent
  wrappers down to `syscall.Conn` — replaceable readers, simple packet adapters that a group
  wraps around a member's `ListenPacket` socket, the power-report counters of the default dialer.
- `common/lxdatagram/decoy.go` — `SniffDecoyAppliesTo(mode, kernel)` (the common root of
  `SniffDecoyApplies`), `SniffDecoy()`, `AWGMasqueradeFromContext`.

### 4.3 Interaction table

| Path | `awg_masquerade` | `quic_sniff_decoy` | First datagrams |
|---|---|---|---|
| direct | direct / all | off / detour | decoy, i1…, junk, init |
| direct | direct / all | direct / all | byte, decoy, i1…, junk, init |
| detour | direct | any | init |
| detour | all | off / direct | decoy, i1…, junk, init (behavior before the task) |
| detour | all | detour / all | byte, decoy, i1…, junk, init |

Units (`transport/wireguard/handshake_burst_lx_test.go`): one per table row; the filter is installed
only when it can have an effect; the byte only before a QUIC-shaped burst (a `dns` decoy and junk
without the byte; the byte itself and a long header without the fixed bit are not QUIC); a probe error leaves the burst;
`ClientBind.PathIsKernel` — a system dialer (connect and `ListenPacket`) → kernel socket,
a `net.Pipe` dialer → detour. Path-check units (`common/lxdatagram/kernel_test.go`):
a `ListenPacket` socket under one and two selectors → kernel socket; a socket and a packet socket under
counters and under two groups → kernel socket; a proxy conn under the same wrappers → detour.

## 5. Config

The key is in the root `lx` block ([SPEC 098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md)), next to `quic_sniff_decoy`, global for all AWG endpoints:

| Value | The burst is sent |
|---|---|
| `"all"` / `true` / no key (**default**) | on any path, including through a `detour` |
| `"direct"` / `false` | only on a kernel socket (no `detour`, `detour` to `direct`, or `detour` to a group in which `direct` is currently selected); through a proxy/tunnel — the initiation alone |

```json
"lx": { "awg_masquerade": "direct" }
```

Parsing is the same as for `quic_sniff_decoy`: a string enum, a bool is accepted for symmetry and written back as a
mode; `all` is canonicalized to the absence of the key; an unknown value is a load error.
`lx.quic_sniff_decoy` gets no new key: its modes apply to the AWG burst as they are.
Units — `option/lx_test.go` `TestLXAWGMasquerade`. User documentation —
`docs-lx/lx-config.md` / `.ru.md` §13.

## 6. Verification

Done on 2026-11-04: units of the fork and the lx layer (§4), `go vet`, build under `LX_TAGS` and without `with_awg`.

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

- `submodules/wireguard-go/device/device.go` — `HandshakeBurstFunc`, `SetHandshakeBurstFunc`
- `submodules/wireguard-go/device/send.go` — the burst as payloads → filter → headroom
- `submodules/wireguard-go/device/lx_handshake_burst_test.go` (new)
- `option/lx.go` — `LXAWGMasquerade`, `LXOptions.AWGMasquerade`, `LXResolved.AWGMasquerade`,
  `AWGMasqueradeOrDirect`; `option/lx_test.go`
- `common/lxdatagram/decoy.go` — `SniffDecoyAppliesTo`, `SniffDecoy`, `AWGMasqueradeFromContext`
- `common/lxdatagram/kernel.go`, `kernel_test.go` — `IsKernelSocket`, `IsKernelPacketConn`
- `transport/wireguard/handshake_burst_lx.go`, `handshake_burst_lx_test.go` (new)
- `transport/wireguard/client_bind.go` — `wireConn.kernel`, `ClientBind.PathIsKernel`
- `transport/wireguard/endpoint.go` — `pathIsKernel`, filter installation (`// lx: SPEC 153`)
- `docs-lx/lx-config.md`, `docs-lx/lx-config.ru.md` — §13 `lx.awg_masquerade`, an addition to
  `lx.quic_sniff_decoy`
- [HISTORY.md](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) and [SPEC.md](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) of task 060 — §5.2 refers here
- `SPECS/FEATURES/003-AWG/FEATURE.md` — the section "Masquerade burst and `detour`", the task row
