# SPEC: 028 — NESTED_TUNNEL_UDP_FRAGMENT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — nested tunnels (AWG/WG/MASQUE through `detour`) do not work on the device; direct nodes through the same detour work |
| Status | C (complete) — the fix is implemented, the stand is green (a unit test of the DF flag + e2e AWG-over-AWG); the field test on the device was dropped by the owner on 2026-09-24 (in the field since `v1.14.0-lx.13` with no complaints) |
| Configuration owner | The default behavior of `udp_fragment` for the `wireguard` endpoint and the MASQUE client: the `masque-client` endpoint on the 1.15 line, the `masque` outbound on 1.14 (a protocol default, the field itself is upstream). The interaction "nested tunnel ↔ detour ↔ MTU" is this spec |
| Related | The start of the line "packet size on send against the tunnel below": → [073](../073-CHAIN/HISTORY.md#task-073) §3.5 (MTU of `chain` hops) → [120](../120-MTU_ALIGN/HISTORY.md#task-120) (`lx.mtu_align` under a plain `detour`, issue #37) → [144](../120-MTU_ALIGN/HISTORY.md#task-144) (capacity bounds, the 1280 floor, `s4`). Not that line: [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) — receive, a single oversize packet through a stream `detour` closed the QUIC transport; here and below the readers (the OS kernel, netstack) truncate silently |

## Contents

- [0. TL;DR](#0-tldr)
- [1. The symptom (device)](#1-the-symptom-device)
- [2. The packet math](#2-the-packet-math)
- [3. Root cause and fix](#3-root-cause-and-fix)
- [4. What the stands proved](#4-what-the-stands-proved)
- [5. Residual (watch in the field)](#5-residual-watch-in-the-field)
- [6. Field plan (CPH2411)](#6-field-plan-cph2411)
- [7. Invariants](#7-invariants)
- [8. References](#8-references)

## 0. TL;DR

A nested tunnel (AWG/WG/MASQUE through `detour`) did not come up on the device, or came up
and carried no data. The lower UDP leg of a detour chain — the only one with a real socket —
is opened by `common/dialer`, and by default it forbids IP fragmentation
([default.go](../../../common/dialer/default.go), `NewDefault`: no
`UDPFragmentDefault` → `control.DisableUDPFragment()`, i.e.
`IP_MTU_DISCOVER=IP_PMTUDISC_DO` on linux/android, `IP_DONTFRAG` on darwin).
The upstream protocols that knowingly send large datagrams
(direct/hysteria/hysteria2/tuic) opt out of this
(`options.UDPFragmentDefault = true`), while the `wireguard` endpoint and the
`masque` outbound did not.

For flat WG this is unnoticeable: a datagram ≤ MTU+60 usually fits the path. For
nested tunnels an oversize outer datagram is the norm (see the math in §2):
encapsulation adds +60…+120 bytes to an already full-size inner packet.
With DF such a datagram is lost silently (a local `EMSGSIZE: message too
long` or a DF drop on a route with ICMP cut off) — the inner tunnel
"does not come up", or comes up and carries no data.

**The fix:** the `wireguard` endpoint and the MASQUE client (`masque-client` on 1.15, the `masque` outbound on 1.14) set
`UDPFragmentDefault = true` — the outer socket stays able to fragment
(the behavior of wireguard-go itself, which never forced DF). An explicit
`"udp_fragment": false` in the config still restores DF. The other
protocols are not affected.

The result: masque/awg/wg mix in a detour in any combination. An intermediate leg (the
userspace stack of the detour endpoint: `tun.Go` on the 1.15 line, gVisor on 1.14) fragments an oversize by itself (§4: on 1.14 by a stand, on 1.15 by code),
the lower leg fragments at the OS level.

---

## 1. The symptom (device)

Config: `awg2-home` (`type: wireguard` + AWG, `mtu: 1280`, `s4: 60`),
MASQUE nodes `mtu 1280`, nested AWG nodes.

| Configuration | Result |
|---|---|
| MASQUE / AWG directly (no detour) | ✅ works |
| MASQUE (h3/h2) through `detour: awg2-home` | ❌ does not come up |
| AWG through `detour: awg2-home` (AWG-in-AWG) | ❌ does not come up / carries no data |
| a direct node through the same detour | ✅ works (small datagrams) |

A documented local variant of the same class (no detour): AWG with an
overstated `mtu` and `s4>0` — the handshake passes, data does not:
`failed to send data packets: … sendmsg: message too long` (see
[lx-config.md §MTU](../../../docs-lx/lx-config.md)). This is the same DF: with
`IP_PMTUDISC_DO` the kernel rejects a datagram larger than the MTU instead of fragmenting.

## 2. The packet math

The encapsulation overhead: WG data = 16 (header) + 16 (poly1305) with padding up to
16; AWG adds `s4` junk bytes to every data packet; IPv4/UDP = 28.

Nesting with the same MTU (a typical user config, 1280/1280):

```
inner IP packet 1280
→ AWG data: pad(1280)=1280 +32 +s4(60) = 1372  (UDP payload into the detour stack)
→ 1372 > 1280−28=1252 → the detour stack FRAGMENTS it into 2 IP packets ≤1280
→ each fragment is encrypted by the outer tunnel: ≤1280+32(+s4_outer)+28 on the wire
```

The lower leg without nesting, but with s4: `1420+32+60+28 = 1540 > 1500` — a DF drop
even on plain Ethernet. With `mtu 1280`: `1280+32+60+28 = 1400` — it fits
1500, but does not fit typical mobile/PPPoE/CGNAT paths with a path MTU
below 1400. The QUIC Initial of the inner MASQUE (1242+28=1270 ≤ 1280) goes
whole and gives an outer datagram of exactly 1400 → on a "short" path every
handshake packet is dropped → `dial quic: timeout`.

## 3. Root cause and fix

The chain: `NewEndpoint` → `dialer.NewWithOptions(options.DialerOptions)` →
without `UDPFragmentDefault` in `NewDefault` ([default.go](../../../common/dialer/default.go))
both controls (the dialer and the listener) get `DisableUDPFragment()`. The flag
reaches every real socket of the endpoint:

- **No detour:** `sing-wireguard` opens the socket itself, listening or connected, and in both cases applies
  `UDPListenerControl()` of the endpoint's own dialer
  (`udpDialer` in [protocol/wireguard/endpoint.go](../../../protocol/wireguard/endpoint.go));
- **A detour that ends in a real socket:** `ListenPacket` of the detour's outbound, with the default of that outbound's
  protocol.

On the 1.14 line these were `StdNetBind` and `ClientBind` of `wireguard-go`.

The fix (modeled on hysteria2/tuic/direct):

| File | What |
|---|---|
| [protocol/wireguard/endpoint.go](../../../protocol/wireguard/endpoint.go) | `options.UDPFragmentDefault = true` at the start of `NewEndpoint` |
| [protocol/masque/client.go](../../../protocol/masque/client.go) | `options.UDPFragmentDefault = true` before the dialer is created (QUIC parity with hysteria2/tuic; the packet ceiling 1452 > short path MTUs); on 1.14 — `protocol/masque/outbound.go` |

This is a protocol default: the user's explicit `"udp_fragment": false|true` is stronger
(`UDPFragment *bool` takes priority).

The fix does not touch the detour legs: they have no real socket (connections of the userspace stack — `tun.Go` on 1.15, gVisor `gonet` on 1.14;
socket controls are not applied), and the stack fragments an oversize itself.

## 4. What the stands proved

### 4.1 Unit: the DF flag on a real socket

[common/dialer/udp_fragment_lx_test.go](../../../common/dialer/udp_fragment_lx_test.go)
(+ per-OS `getsockopt` helpers darwin/linux) — both paths (`DialContext` and
`UDPListenerControl`+`ListenConfig`):

- the default with no options → DF set (a pin of the upstream behavior);
- `UDPFragmentDefault=true` (this is what the endpoint/masque set) → DF cleared;
- an explicit `udp_fragment` beats the protocol default in both directions.

### 4.2 e2e: AWG inside AWG through a detour

[test/wireguard_detour_lx_test.go](../../../test/wireguard_detour_lx_test.go) —
two in-process box instances on loopback: socks → **awg-inner** (jc/s1/s2/s4=60/
h1..h4) → `detour` → **awg-outer** (its own jc/s1/s2/h1..h4) → a real UDP socket →
the server box (both endpoints in listen mode, hairpin routing to the echo server).
TCP+UDP ping-pong and large-data in both directions:

| Mode | outer/inner MTU | The path of the inner datagram | Result |
|---|---|---|---|
| fits | 1420/1280 | 1372 ≤ 1392 — whole | ✅ PASS |
| fragments | 1280/1280 | 1372 > 1252 — IP fragmentation on the detour stack + reassembly on the other side, in both directions | ✅ PASS |

The results were taken on the 1.14 line, on `wireguard-go` and gVisor. The test module has a `go.mod` of its own and does
not inherit the `replace` lines of the main one; on the 1.15 line `test/go.mod` has none for our forks, while
`transport/wireguard` needs the `sing-wireguard` fork, so the stand does not build there until the lines are added. It was
not run on the new library.

### 4.3 The inherited loopback matrix (investigation of July 2026)

Verified facts of the previous investigation that this spec relies on:

- **The gVisor stack of the detour fragments an oversize UDP, it does not drop it**: for a locally
  generated UDP `ErrMessageTooLong` requires DF and
  `IsForwardedPacket`; a local packet without DF → `handleFragments`. The threshold at
  MTU 1280: payload ≥ 1253. That is the 1.14 line. On 1.15 `tun.Go` of sing-tun does the same, checked in
  code: `GoUDPConn.transmit` (`stack_go_udp_socket.go`) sends a packet longer than the MTU through
  `goWriteFragmented` as IPv4 or IPv6 fragments; the threshold at MTU 1280 is the same, payload ≥ 1253 for IPv4.
  Not run on a stand.
- **MASQUE-over-WG-detour on loopback is green at all MTUs** {1420, 1280,
  1000}, including Initial fragmentation at mtu=1000 → the in-process
  MASQUE/detour code is sound. Loopback does not reproduce the bug itself:
  the MTU of lo = 16384, the lower leg is never oversize there — so the failure
  was observed only on a real path.
- A stand pitfall: an inner-dst on loopback is dropped as a martian by the gVisor of the WG server — in
  the stands the inner addresses are non-loopback. On the 1.15 line not verified.

## 5. Residual (watch in the field)

- **quic-go DPLPMTUD through a detour**: the fork declares `supportsDF=true` for a conn
  without `SyscallConn` (a detour provides exactly that), MASQUE does not set
  `DisablePathMTUDiscovery` → after the handshake the probes grow up to 1452. With DF removed
  on the lower leg an oversize probe is fragmented and arrives, so the MTU estimate may be
  overstated and traffic may go fragmented. If the field shows a degradation — a detour-aware `DisablePathMTUDiscovery`
  as a separate task (the draft was in the investigation backup).
- **Fragmentation performance**: 2 datagrams per packet on the lower leg — the price
  of working at suboptimal MTUs. The recommendation to users:
  inner `mtu ≤ outer − 60 − s4_inner` removes fragmentation
  (see [lx-config.md §MTU](../../../docs-lx/lx-config.md)).

## 6. Field plan (CPH2411)

Not run: dropped by the owner on 2026-09-24; the plan stays as a recipe for a check if a complaint appears.

The debug API :9269 (`adb forward tcp:9269 tcp:9269`, the Bearer token is with the user).
Before the fix: MASQUE/AWG through `detour: awg2-home` — `dial quic: timeout` /
a tunnel with no data; after: sessions come up and carry traffic. The local marker
of the old behavior in the core log is `sendmsg: message too long` (disappears).
Check both combinations: MASQUE-over-AWG and AWG-over-AWG, plus a regression of
flat nodes through the same detour.

## 7. Invariants

- An explicit `udp_fragment` from the config is always stronger than the protocol default.
- The other protocols: the defaults are unchanged (hy2/tuic/direct are already true, the others
  false).
- The detour legs (the userspace stack) are not affected; the s4 junk is not weakened; the AWG MTU heuristics
  (default 1280 at `s4>0`, the startup warning) are unchanged.
- MASQUE direct: QUIC itself keeps datagrams ≤1452 — removing DF changes only
  the fate of packets on paths with an MTU < ~1480 (before a drop, now fragmentation).

## 8. References

- [SPEC 007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.md) — the removed AWG-over-WG guard (without that removal nesting did not start at all)
- [SPEC 021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md) — the MASQUE outbound (the owner of the masque config)
- [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) / [SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) — the previous layers of the AWG datapath
- [docs-lx/lx-config.md §MTU](../../../docs-lx/lx-config.md) — the MTU budget and the 1280 recommendation
