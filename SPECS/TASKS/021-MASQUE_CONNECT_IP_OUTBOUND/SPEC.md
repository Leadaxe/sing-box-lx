# SPEC: 021 — MASQUE_CONNECT_IP_OUTBOUND

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — client-side CONNECT-IP outbound |
| Status | D (done) — h3/h2 work on live Cloudflare WARP (device-verified 2026-07-02, `warp=on` on both); all three lifecycle modes device-verified. Phase 4 done 2026-08-12 (h2 TLS on the common `common/tls` + `fragment`/`record_fragment`), verified on live WARP through a broken detour leg — see [TEST_PLAN.md](TEST_PLAN.md) §Phase 4. Auto-enabling fragmentation on detour — [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) |
| Branch | `lx-spec021-masque` |
| Type tag | `masque` (`C.TypeMASQUE`) |
| Build tag | `with_quic` (the userspace stack needs no tag of its own on the 1.15 line) |

> 🔀 **The 1.15 line:** the `masque` outbound is removed there since 2026-12-21, a config with `type: masque` does not load; WARP is set on the upstream endpoint `masque-client` ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) §13). This spec describes the 1.14 line; its passages about the 1.15 line are about the outbound as it lived there from 2026-11-26 until the removal.

`type: masque` is a client CONNECT-IP outbound over HTTP/3 and HTTP/2 for Cloudflare WARP.

An audit was done (24 findings): correctness bugs fixed (reconnect, blackhole
on a broken packet, ICMP snapshot, h2 ceilings), idle-suspend with tunnel self-recovery
added (stateless idle), per-packet allocations removed from the hot path.

## Contents

- [Why](#why)
- [Similar names](#similar-names)
- [Design decisions (closed with the client)](#design-decisions-closed-with-the-client)
- [Config](#config)
- [Profiles (what `profile` switches)](#profiles-what-profile-switches)
- [TLS layer (h2) and ClientHello fragmentation](#tls-layer-h2-and-clienthello-fragmentation)
- [The endpoint SNI is cut by DPI (h3)](#the-endpoint-sni-is-cut-by-dpi-h3)
- [Files and integration points (as implemented)](#files-and-integration-points-as-implemented)
- [Stack (userspace) — reuse](#stack-userspace--reuse)
- [Lifecycle + data flow (general)](#lifecycle--data-flow-general)
- [A refused registration](#a-refused-registration)
- [Packet path optimization (h3)](#packet-path-optimization-h3)
- [Key material (contract with Dart/LxBox)](#key-material-contract-with-dartlxbox)
- [Compatibility / build](#compatibility--build)
- [Test plan](#test-plan)
- [Phases](#phases)
- [What is not in scope](#what-is-not-in-scope)
- [Risks / open questions (summary)](#risks--open-questions-summary)
- [Implementation results](#implementation-results)
- [Reference](#reference)

---

## Why

Upstream sing-box 1.14 has no outbound that connects to Cloudflare WARP over MASQUE. Cloudflare's MASQUE is
CONNECT-IP (RFC 9484), not CONNECT-UDP (RFC 9298): whole IP packets are tunneled, not UDP datagrams.
The server gives us a stream of IP packets, on top of which we bring up a userspace stack (like the WireGuard endpoint)
and hand it out to applications through `DialContext`/`ListenPacket`.

The reference is the mihomo implementation (`transport/masque`, `adapter/outbound/masque.go`, branch `Alpha`), which
in turn is a port of `Diniboy1123/usque` + `connect-ip-go`. We port the logic, adapting imports to
our fork (`sagernet/quic-go/http3`, our userspace stack — see §Stack), and do not pull the foreign
`connect-ip-go`, made for WARP, into go.mod — we copy it into `transport/masque/` as lx-owned code.

This answers a long-standing upstream request — [SagerNet/sing-box#4000](https://github.com/SagerNet/sing-box/issues/4000)
("MASQUE modeled on the WireGuard endpoint").

## Similar names

- RFC 9298 (CONNECT-UDP) is another protocol. Here it is CONNECT-IP (RFC 9484), IP packets.
- `transport/wireguard/masque_awg.go` is the AWG obfuscation I1 "masquerade" ([SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md));
  only the name coincides with MASQUE.

---

## Design decisions (closed with the client)

1. **One outbound `type: masque`**, the mode is switched by the `profile` field, not by separate protocols
   (the `tuic.udp_relay_mode` pattern). Values: `cloudflare` (default, the target) | `standard` (pure RFC 9484, groundwork).
2. **Transports in v1: `h3` and `h2` at once.** `h3` = CONNECT-IP over QUIC (the main WARP path);
   `h2` = CONNECT-IP over HTTP/2 (for networks that cut QUIC/UDP). `h3-l4proxy` is not in v1 scope (see §Out of scope).
3. **Copy `connect-ip-go`** into `transport/masque/` (lx-owned, ~500 lines), not as an external dependency.
4. **WARP registration is outside the core.** The client accepts ready key material from the config
   (`private_key`/`public_key`/`ip`/`ipv6`). Device registration (ECDSA generation, the WARP API) is done by the
   caller (Dart/LxBox). See §Key material.
5. **The userspace stack — we reuse an existing stack device of the core** (on the 1.15 line upstream's
   `transport/device`, on 1.14 `transport/wireguard.stackDevice`), we do not pull `sing-wireguard` as mihomo does (see §Stack).

---

## Config

The schema is `option/masque_lx.go`; why it is shaped this way, which old keys are still read and the error
texts are in [SPEC 062](../062-MASQUE_CONFIG_SCHEMA/SPEC.md).

```jsonc
{
  "type": "masque",
  "tag": "warp",

  "server": "162.159.198.1",       // WARP endpoint IP (or host)
  "server_port": 443,

  "profile": "cloudflare",         // "cloudflare" (default) | "standard"
  "vhttp": "auto",                 // "auto" (default) | "h3" | "h2"

  // --- key material (required for cloudflare) ---
  "private_key": "<base64>",       // x509 EC private key (DER), ParseECPrivateKey
  "public_key":  "<base64>",       // PKIX public key (DER) of the endpoint, ParsePKIXPublicKey → *ecdsa.PublicKey
  "ip":   "172.16.0.2/32",         // local IPv4 inside the tunnel (/32 if no mask)
  "ipv6": "2606:4700:110:...::/128",

  // --- optional ---
  "uri": "https://cloudflareaccess.com",   // CONNECT-IP URI template; the default depends on profile
  "mtu": 1280,                      // default 1280 (max 16000 on h2 and auto)
  "idle_timeout": "5m",             // suspend the tunnel after idle; default — lx.masque.idle_timeout, off without it
  "keep_alive_period": "30s",       // QUIC keepalive (h3); "" = 30s, negative = off

  // --- the standard TLS block ---
  "tls": {
    "server_name": "",              // default: www.cloudflare.com (see §The endpoint SNI is cut by DPI)
    "insecure": false,              // true disables pinning on public_key (debug)
    "record_fragment": false,       // h2: split the TLS record of ClientHello (fixes the PMTU hole under detour)
    "fragment": false,              // h2: packet-split on SNI boundaries (slower than record_fragment)
    "fragment_fallback_delay": ""   // h2: pause between pieces when the ACK signal is unavailable
  },

  // standard options:
  "network_list": ["tcp","udp"],    // L4 protocols through the tunnel
  ...DialerOptions
}
```

> ⚠️ There is no `network` key in the schema: before `v1.14.3-lx.18` it set the HTTP version. A config with it
> does not load (`unknown field "network"`): the HTTP version is set by `vhttp`, the `tcp`/`udp` list by `network_list`.

### Fields

| Field | Type | Default | Profile | Meaning |
|---|---|---|---|---|
| `profile` | string | `cloudflare` | — | a set of behavior (see §Profiles) |
| `vhttp` | string | `auto` | both | HTTP version: `h3` = QUIC, `h2` = HTTP/2, `auto` = h3 with a fallback to h2 ([SPEC 074](../074-MASQUE_VHTTP_AUTO/SPEC.md)); on `standard` `auto` means h3 |
| `private_key` | string(b64) | — | cloudflare (required) | EC private key, DER → `x509.ParseECPrivateKey` |
| `public_key` | string(b64) | — | cloudflare (required) | endpoint PKIX pubkey, `x509.ParsePKIXPublicKey` |
| `ip` | string(CIDR) | — | required (at least one of ip/ipv6) | local IPv4 of the tunnel |
| `ipv6` | string(CIDR) | — | required (at least one) | local IPv6 of the tunnel |
| `uri` | string | by profile | both; required on `standard` | CONNECT-IP URI template |
| `mtu` | int | 1280 | both | MTU of the userspace stack (h2 and `auto`: ≤ 16000) |
| `idle_timeout` | duration | `lx.masque.idle_timeout`, off without it | both | suspend the tunnel after idle; an explicit `"0"` or a negative value turns it off even with a global value |
| `keep_alive_period` | duration | `30s` | h3 | QUIC keepalive; negative = off |
| `network_list` | list | both tcp+udp | both | L4 protocols through the tunnel |
| `tls.server_name` | string | by profile | both | TLS SNI (for WARP != endpoint host) |
| `tls.insecure` | bool | false | both | cloudflare: disable pubkey pinning; standard: disable the chain check |
| `tls.record_fragment` | bool | false | h2 | split the TLS record of ClientHello — fixes the PMTU hole under detour (§TLS layer) |
| `tls.fragment` | bool | false | h2 | packet-split on SNI boundaries (needs ACK-wait; slower) |
| `tls.fragment_fallback_delay` | duration | `C.TLSFragmentFallbackDelay` | h2 | pause between pieces when the ACK signal is unavailable (the detour case) |

The flat `sni`, `skip_cert_verify`, `fragment`, `record_fragment`, `fragment_fallback_delay` are read as
aliases of the `tls` fields with a warning ([SPEC 062 §5](../062-MASQUE_CONFIG_SCHEMA/SPEC.md#5-aliases-that-are-still-read)).
The automatic protection of the handshake under `detour`, common to all TLS outbounds, is
[SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md).

**Fail-fast validation at start:**
- `profile == cloudflare`: `private_key`, `public_key` are required and parse (otherwise a config error).
- `profile == standard`: `uri` is required.
- At least one of `ip`/`ipv6` is set and parses as a CIDR.
- `vhttp ∈ {h3, h2, auto}`.
- `vhttp` = `h2` or `auto` → `mtu ≤ 16000` (one IP packet = one HTTP/2 DATA frame).
- `vhttp == h2` + `profile == standard` → a "not implemented" error: capsule-over-h2 is tied to cf behavior.
  It will not be done, by the owner's decision of 2026-12-11: HTTP/2 for the standard CONNECT-IP comes with the
  upstream MASQUE implementation on the 1.15 line.

---

## Profiles (what `profile` switches)

The profile affects only 4 points; everything else (QUIC/http3, capsule/datagram, stack, pumps) is common.

| Point | `cloudflare` | `standard` (RFC 9484) |
|---|---|---|
| `:protocol` (Extended CONNECT) | `cf-connect-ip` | `connect-ip` |
| Extended CONNECT settings | **ignore** their absence (`ignoreExtendedConnect=true`) — WARP does not send them (violates the RFC) | require `EnableExtendedConnect` |
| Extra headers | h3: `User-Agent: ""`; h2: `cf-connect-proto: cf-connect-ip`, `pq-enabled: false` | none |
| TLS verification | pinning on `public_key` (ECDSA equal), `InsecureSkipVerify` + `VerifyConnection` | normal chain check by `sni` |
| default `uri` | `https://cloudflareaccess.com` | no default (required) |
| default `sni` | `www.cloudflare.com` — not the endpoint name, which is cut by SNI (§The endpoint SNI is cut by DPI) | = server host |

In the code — one `profile` struct with fields/functions, chosen in `NewOutbound` by `options.Profile`.

---

## TLS layer (h2) and ClientHello fragmentation

### Why a separate section

MASQUE is the only protocol of the fork that runs TLS bypassing `common/tls`: in
[`connectH2`](https://github.com/Leadaxe/sing-box-lx/blob/lx/protocol/masque/outbound.go) there is a bare `crypto/tls.Client`, because
the `cloudflare` profile needs pinning on the endpoint's ECDSA key, which the common layer does not have.
A side effect: masque gets nothing from the common TLS layer — including
`fragment` / `record_fragment` (`common/tls/std_client.go` applies them through `tf.NewConn`).

Without fragmentation the `masque(h2) + detour` combination does not come up on some
VLESS nodes (see §PMTU black hole).

### PMTU black hole under detour (the root cause)

When masque goes through `detour`, the lower leg (VLESS/trojan/…) forwards our ClientHello
on its own behalf. If the PMTU on the "detour server → MASQUE endpoint" section is below the size of
ClientHello, and the ICMP `Fragmentation Needed` does not reach us, the packet is lost silently.
From outside this looks like `tls handshake: EOF` after 12–17 s; the cause cannot be
recovered from the message.

Measured on a live WARP endpoint through real VLESS nodes:

| ClientHello | FI / SE nodes | GB / FR nodes |
|---|---|---|
| 1488 B | OK | OK |
| 1502 B and above | **hangs → EOF** | OK |

The threshold ≈1490 B is a property of the path behind a foreign server, not of the protocol or the SNI. The length of `sni`
matters only because it shifts the ClientHello size across the threshold.

**Limiters that do not reach here** (checked):
- `mtu` of the masque outbound — cuts IP packets inside an already established tunnel; ClientHello
  happens before the tunnel exists.
- `tun.mtu` — limits the input from TUN; ClientHello is born in the outbound after routing and
  does not pass through TUN.
- the route action `tls_fragment` — applied in `route/conn.go` to connections going through the
  router; the internal masque→detour dial does not get there.

The only working lever on our side is fragmenting the first TLS record.

### What needs (and does not need) fragmenting

Fragmentation is needed only on the handshake. After it masque does not create records above the threshold:
`h2IpConn.WritePacket` is called by the tx pump with one IP packet (each ≤ `mtu`,
default 1280) → one `WriteData` → one TLS record ≈1300 B. Confirmed by an end-to-end 5 MB download
through `masque + detour` (5000 packets, not a single stall).

`tf.NewConn` cuts only the first record with SNI, so after the handshake fragmentation does not slow
traffic down.

---

## The endpoint SNI is cut by DPI (h3)

### The rule

The name `consumer-masque.cloudflareclient.com` — the MASQUE endpoint's own name — is cut
by SNI. Send it in ClientHello → QUIC, mTLS and SETTINGS pass, but nothing comes back
for CONNECT-IP: 30 s of silence and an idle timeout. Any other name works.

Measured 2026-08-12, port 443, the same endpoint and keys:

| SNI | h3 |
|---|---|
| `yandex.ru`, `www.google.com`, `www.apple.com`, `cdn.jsdelivr.net`, `rutube.ru`, `www.cloudflare.com` | ✅ all `warp=on` |
| **`consumer-masque.cloudflareclient.com`** | ❌ FAIL |

The port plays no role — a 2×2 matrix (ports 443/500 × SNI `yandex.ru`/default) gives exactly two
working cells, and both with a substituted name.

**Reproduced on two independent uplinks** — a home ISP and a mobile operator
(another AS, another IP). On the mobile channel QUIC is fully healthy (google, cloudflare and
the WARP endpoint itself return certificates, UDP 20/20 to all 4 MASQUE IPs) — and still only
this name does not pass. So the filter works by name, not by protocol, address or port.

The endpoint serves the tunnel under any name: authentication goes by
public key pinning (§Profiles), SNI does not take part in it.

### Why this looked like "h3 is broken"

`h2` nodes in real configs usually carry a substituted `sni` (LxBox rotates a pool), while
`h3` nodes often omitted the field — and the code substituted `profile.DefaultSNI`, that is exactly
the name being cut. From outside this read as "h2 works, h3 does not", although the difference was
not in the transport but in the SNI.

### What was done

`ProfileCloudflare().DefaultSNI` = `CloudflareDefaultSNI` (`www.cloudflare.com`), not
the endpoint name. An ordinary Cloudflare name: the traffic looks like a regular CDN request, no third-party
domains are required. The constant `CloudflareConnectSNI` is kept as a reference — it
documents the endpoint's own name and serves as a negative reference in a test.

Verified on live WARP (4 runs per variant):

| config | before the fix | after |
|---|---|---|
| no `sni` (the profile default) | ❌ FAIL | ✅ 4/4 `warp=on` |
| `sni: www.cloudflare.com` | ✅ | ✅ 4/4 |
| `sni: yandex.ru` | ✅ | ✅ 4/4 |

An explicit `sni` in the config is stronger than the default — LxBox keeps rotating its
`sni_pool`.

### Diagnostics: why the message is separate

The default wrapper produced

```
masque: dial connect-ip: read response: http3: parsing frame failed: timeout: no recent network activity
```

— this reads as a frame parsing error, although the actual finding is that the peer
stayed silent. So an idle timeout at this step is reported with its own text:

```
masque: h3 tunnel to <endpoint> failed: masque: CONNECT-IP timed out: read response: http3: parsing frame failed: timeout: no recent network activity
```

Decisions (owner, 2026-08-12):
- the text is `masque: CONNECT-IP timed out`, without an explanation in parentheses (that QUIC has
  already come up follows from the very fact that we reached CONNECT-IP: otherwise the failure would be
  `dial quic: …`) and without a hint about `vhttp: h2` (the core is not the place to advise on config —
  that is the LxBox level);
- the original cause is kept through `E.Cause`;
- caught by `errors.As` on `*quic.IdleTimeoutError`, not by substring. The neighboring
  `tls: access denied` is matched by string out of necessity (a TLS alert, there is no type — [SPEC 022](../022-LX_DEEP_AUDIT/SPEC.md) #22);
  here the type exists and is exported, and it survives to the place through both wrappers
  (`http3` with `%w` + `E.Cause`) — verified by a test.

`IdleTimeoutError` is any idle timeout of the connection, not only "the peer is silent on
CONNECT-IP". The text stays correct then too: the connection expired from idleness at the CONNECT-IP step.

---

## Files and integration points (as implemented)

```
constant/proxy.go        + TypeMASQUE = "masque" (next to TypeTUIC) + in the displayName switch
option/masque_lx.go         type MASQUEOutboundOptions (DialerOptions + ServerOptions + the §Config fields)
include/quic.go          masque.RegisterOutbound in registerQUICOutbounds (with_quic) + import
include/quic_stub.go     ErrQUICNotIncluded stub (without with_quic)

protocol/masque/
  outbound.go            adapter.Outbound: NewOutbound, ensureSession/teardownSession/idleWatcher,
                         pumpToTunnel/pumpFromTunnel, DialContext/ListenPacket/Close, resolve, RegisterOutbound,
                         buildH2TLSClient (Phase 4: h2 TLS through common/tls + pinning carried over)
  outbound_test.go       parsePrefixes, EC keys
  lifecycle_test.go      generation guard, teardown idempotence, close guard
  h2_tls_client_lx_test.go  Phase 4: pinning survives the common layer, rejects a foreign key,
                         skip_cert_verify removes pinning, an empty SNI is allowed

transport/masque/
  masque.go              ConnectTunnelH3 + IpConn interface + dialCONNECTIP
                         (+ idle timeout parsing → "CONNECT-IP timed out", see §Silent endpoint)
  idle_timeout_lx_test.go  errors.As through http3+E.Cause; the cause is not lost; a foreign error is not intercepted
  request.go             buildConnectIPRequest + advertiseDefaultRoute
  client_h2.go           manual h2 framer: h2RawConn, h2IpConn, sendConnect, readLoop, receiveDatagram
  profile.go             cloudflare/standard, PrepareTLSConfig (pubkey pinning), generateClientCert
  profile_test.go        profile matrix, TLS pinning
  client_h2_test.go      capsule reassembly across DATA frame boundaries
  connectip/             the copied connect-ip-go (client subset) on sagernet/quic-go:
    connectip.go         Conn (ReadPacket/WritePacket/AdvertiseRoute), goroutines readFromStream/writeToStream
    capsule.go           address/route capsules; iprange.go; checksum.go; icmp.go; *_test.go
```

On the 1.15 line both packages are shared with upstream's own MASQUE (the `masque-client`/`masque-server`
endpoints): upstream's files are `transport/masque/{client,server,session,pool,template,capsule,icmp}.go` and
`protocol/masque/{endpoint,client,server}.go`; the files above are ours and sit next to them. `TypeMASQUE` stands next
to `TypeMASQUEClient`. Added on 1.15: `protocol/masque/device_lx.go` (§Stack) and other `*_lx.go` files of later tasks;
`transport/masque/client_lx.go` belongs to the `masque-client` endpoint, not to this outbound.

Differences from the original plan: there is no `client_h3.go` (h3 is in `masque.go`), no `device.go`
(on the 1.14 line `wireguard.NewDevice(System:false)` is reused directly; on 1.15 — `protocol/masque/device_lx.go`, §Stack), no `const.go` (constants are in profile.go),
connectip is a subpackage. h2 is a manual Framer (not http.Transport/h2c).

**We do not touch the factory/registry** — registration goes through `outbound.Register[MASQUEOutboundOptions]`.

### adapter.Outbound (what we implement)

`adapter/outbound.go:16` — the interface is minimal: `Type/Tag/Network/Dependencies` + `N.Dialer`.
What we write:
- `DialContext(ctx, network, dest) (net.Conn, error)` — TCP through the userspace stack
- `ListenPacket(ctx, dest) (net.PacketConn, error)` — UDP through the userspace stack
- `Network() []string` — from `network_list` (tcp/udp)
- `Close()` — tears down the tunnel, shuts down the stack
- lazy `run(ctx)` — brings up the tunnel+stack+pumps on the first dial (like mihomo `run()` with a sync.Once pattern)

---

## Stack (userspace) — reuse

The outbound runs on upstream's generic stack device `transport/device` (`device.New` without `System`
gives the `tun.Go` stack of sing-tun; `masque-client` uses the same device), wrapped in
`protocol/masque/device_lx.go` (`tunnelDevice`):
- `newTunnelDevice(wireguard.DeviceOptions{Address: prefixes, MTU})` — the stack with local IPs;
  `wireguard.DeviceOptions` is only the option struct the outbound already fills
- `Read(bufs, sizes, offset)` — up to 64 outgoing IP packets (application → network) ⇒ we send them into the tunnel.
  The stack hands them over through `SetPacketWriter`; the writer blocks while the pump is behind, so the stack
  is held back instead of dropping
- `Write(bufs, offset)` — injects incoming IP packets (`WriteInboundBuffers`, network → application)
- `DialContext` / `ListenPacket` — from `device.Device`, outward for adapter.Outbound
- `Inet4Address()` / `Inet6Address()` — local IPs (`PortAddresses`)

Why not the WireGuard stack device: on the 1.15 line it sends every packet the stack emits to its WireGuard
peers and never returns one from `Read`, so it cannot carry a tunnel of its own. `Read` keeps the shape of the
1.14 WireGuard device, which the pump is written against.

On the 1.14 line the outbound called `transport/wireguard.NewDevice(System:false)` directly: it is exported and
gives the gVisor `stackDevice` (build `with_gvisor`). The choice the spec left open — export `NewStackDevice`
or copy a thin stack into `protocol/masque/device.go` — was not needed.

---

## Lifecycle + data flow (general)

The tunnel is a `*session` (device + ipConn + closer + ctx/cancel + an activity counter).
It lives lazily and recovers itself:

```
NewOutbound: parse keys/prefixes/profile; quicConfig{EnableDatagrams,InitialPacketSize:1242,KeepAlive}
             idleTimeout (default 0 = off, since lx.31; previously 5m); bring nothing up.
ensureSession(ctx) (under runMu, lazy): if sess==nil →
  1. connectH3/connectH2 → (closer, ipConn)
  2. device = wireguard.NewDevice(System:false → gVisor stackDevice, prefixes, mtu); device.Start()
  3. s = &session{...}; s.markActivity(now); o.sess = s
  4. go pumpToTunnel(s), go pumpFromTunnel(s), go idleWatcher(s)  (if idleTimeout>0)
TX pump: for { device.Read → markActivity → ipConn.WritePacket [→ icmp? → device.Write] }
RX pump: for { ipConn.ReadPacket → drain the queue (ReadQueuedPacket, up to 64) → markActivity
               → CoalescingWriter.Write(batch) }   (see §Packet path optimization)
DialContext/ListenPacket: resolve the domain → s = ensureSession() (marks the activity of a live session) → s.device.DialContext/ListenPacket
idleWatcher: tick; under stateMu: if idle ≥ idleTimeout → o.sess = nil; then teardownSession(s)
teardownSession(s) (sync.Once + generation guard): cancel; ipConn.Close (unblocks the paired pump);
  closer.Close; device.Close; if o.sess==s → o.sess=nil (the next dial brings it up again)
Close: o.closed=true; teardown of the current session
```

**Self-recovery (C1):** any pump exit (a WARP drop, GOAWAY, a broken packet) → `teardownSession`
→ `o.sess=nil` → the next `DialContext` rebuilds the tunnel. **Idle-suspend (B1):** after idle
the tunnel is torn down entirely (netstack + goroutines + keepalive) and brought up again on demand —
only with a positive `idle_timeout`; by default (since lx.31) it is off: a wake-up = a full
QUIC handshake + CONNECT-IP + a new userspace stack on the first request after silence, which on routers/desktops
costs more than ~6 MB RSS and one keepalive per 30 s. The tunnel is held by `keep_alive_period`.
**Generation guard (C1/C2):** the teardown of a stale session does not touch the new one; `ipConn.Close` unblocks
the paired pump stuck in a blocking read.

`ConnectTunnelH3`: `tr{EnableDatagrams, AdditionalSettings{0x276:1}, DisableCompression}` →
`NewClientConn(quicConn)` → `OpenRequestStream` → `SendRequestHeader`
(`:method CONNECT`, `:protocol cf-connect-ip`, `Capsule-Protocol: ?1`, `User-Agent:""`) →
`ReadResponse` (2xx) → `connectip.NewProxiedConn` → `AdvertiseRoute(0.0.0.0/0, ::/0)`.
With `ignoreExtendedConnect` do not fail if `settings.EnableExtendedConnect==false`.
`0x276` = the legacy SETTINGS_H3_DATAGRAM_00, which WARP requires (see §Risks.4).

`ConnectTunnelH2`: we dial TCP+TLS (ALPN h2) ourselves, then a manual framer on `x/net/http2.Framer`+`hpack`
(not the high-level Client — it blocks extended CONNECT because of the missing peer SETTINGS): preface +
our SETTINGS + WINDOW_UPDATE → one HEADERS frame plain CONNECT (`:method`+`:authority`+
`cf-connect-proto:cf-connect-ip`+`capsule-protocol:?1`, without `:protocol`) → DATA frames carry the capsule
DATAGRAM (type 0 + varint len). `payloadLen` is limited by `maxCapsulePayload`. The TTL/checksum decrement is done by the
client. The same `IpConn` (ReadPacket/WritePacket).

---

## A refused registration

WARP does not accept the registration of the node: it is deleted, or `private_key` is from another one. The two cases
get the same answer. The rule is for `profile: cloudflare`; it is the one of `masque-client` on the 1.15 line
([SPEC 110](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md#15-waiting-for-the-tunnel), G13)
without its race of the versions.

- **The sign is the type and the code, not the text.** h3: the server closes the QUIC connection with the application
  code `0x57525003`, before or after CONNECT. h2: the TLS alert 46 (`certificate_unknown`) after the handshake. An alert
  inside the handshake may come from anyone on the path and does not count; neither does the refusal of another WARP
  node, the one in `detour`.
- **The text** is one for both versions: `WARP refused the registration: it is deleted, or the key is not its own:
  <cause>`. It is in the log, in the error of the connection and in the connection test; an open tunnel that WARP closes
  with this code gets it too.
- **The bring-up ends with it.** `auto` does not go to the other version. A version that is already being tried is
  cancelled when h2 brings the refusal; when a late h3 brings it, the refusal is the whole error.
- **The memory of `auto` does not change**: the refusal says nothing about the version.
- **`lx.sniff_guard` does not count it**: the attempt is withdrawn, there is no retry with the opposite decision, and a
  waiting pair stays for the next dial.
- **The pace is the same**: the next connection tries again. A deleted registration goes on opening tunnels for up to
  40 s, and a new one may be refused for a while, so a refusal is not final.

Any other answer over h3, for example the status 403, leads to h2 as before.

Code: `protocol/masque/warp_refusal_lx.go`, the calls in `outbound.go`; `CloseError.Cause` in
`transport/masque/connectip` keeps what an open tunnel ended with. Tests: `warp_refusal_lx_test.go`; the server that
sends the alert is `lx-test/warprefusal`.

---

## Packet path optimization (h3)

### Where the cost comes from

The tunnel carries IP packets, so the Linux kernel sees only a stream of UDP datagrams, and everything that the kernel
does for a TCP proxy, sing-box repeats itself for every 1280-byte packet: a read syscall, QUIC,
the internal TCP stack, the acknowledgment back along the same path. The load profile on a NanoPi (4×A55, WARP h3,
~46 Mbit/s): quic-go 35 %, gVisor 22 %, syscalls 20 %, scheduler 11 %, garbage collector 9 %,
encryption 3–6 %. The cost is about 260 ms of CPU per megabyte versus ~45 ms for the "kernel TCP → kernel TCP" path.

quic-go can read a socket in batches, but only a socket it owns itself. The MASQUE socket is hidden from it
behind wrappers on purpose: quic-go would set "do not fragment", while the outer datagram of the tunnel must
stay fragmentable ([FEATURE 009](../../FEATURES/009-MASQUE_WARP/FEATURE.md), [SPEC 028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md)).

### What was done

Three receive links work together; separately the first and the third give percents.

| Link | Where | What it does |
|---|---|---|
| Batched socket read | `common/lxdatagram/batch*.go`, `BatchReads` in `connectH3Once` | One `recvmmsg` fills up to 32 buffers, `Read` hands them to quic-go one by one. While a stream is going (the previous read returned more than one datagram), a 2 ms pause before the next call — ~25 datagrams accumulate during it. A single packet does not wait. |
| Batched hand-off to the stack | `pumpFromTunnel`, `connectip.Conn.ReadQueuedPacket` | After the blocking `ReadPacket` the pump collects everything the tunnel has already received (up to 64) and gives it to the stack at once. |
| Coalescing before TCP | `transport/wireguard/device_stack_coalesce_lx.go`, `CoalescingWriter` | GRO from gVisor merges consecutive segments of one connection into one; TCP processes and acknowledges one chunk instead of ten. On the 1.15 line there is no such step: the stack has no GRO entry point, `device_stack_coalesce_stub_lx.go` keeps an empty `CoalescingWriter`, and the pump writes batches to the device directly. |

On the send side the header snapshot of each packet was removed (up to 1280 bytes of allocation and a copy): TTL/Hop Limit
is decremented in the packet in place, and on the rare "datagram did not fit" branch it is restored before building the
ICMP reply (`restoreHopCount`).

Boundaries:

- Only a kernel socket on Linux/Android. Under `detour` and on other OSes `BatchReads` returns the conn as is.
- The ban on fragmentation does not appear: the socket is owned by the outbound.
- Coalescing (the 1.14 line) is enabled only for MASQUE: it is a separate writer, `stackDevice.Write` and the WireGuard path
  stay as in upstream.
- The read counters of the dialer (power report) get the bytes of each batch, as with a plain read.
- The h2 path is not affected.

On the 1.14 line the coalescing flush is repeated for the whole capacity of the bucket: gVisor's `gro.Flush` releases one packet from the bucket
per call, and without the repeat the data of the second connection of the same bucket would wait for the next batch.

### Measurement (NanoPi, WARP h3, 12 s download, a prototype with switches in one binary)

| Mode | ms CPU / MB | Datagrams per read | Speed |
|---|---|---|---|
| No optimizations | ~260 | 1 | 80–84 Mbit/s |
| Batched read, pause 0 | 253 | 3–4 | 82 |
| Batched read, pause 2 ms | ~205 | 25 | 80–84 |
| + coalescing, pause 1 ms | ~195 | 15 | 75–84 |
| + coalescing, pause 2 ms | ~160 | 25 | 84–85 |

The final code, the same method, alternating with a build without optimizations (runs at full speed):

| Build | Download, ms CPU / MB | Speed | Upload, ms CPU / MB |
|---|---|---|---|
| No optimizations | 265–267 | 71–77 Mbit/s | 310–360 (30–35 Mbit/s) |
| With optimizations | 153–169 | 63–80 Mbit/s | 350–380 (21–30 Mbit/s) |

The result — a download 1.6 times cheaper at the same speed, the upload did not change (on upload the receiving side
carries only acknowledgments). Only runs at full speed are comparable: WARP from a home
ISP serves some sessions at 1–45 Mbit/s in any mode.

What was checked and did not help: increasing the socket buffer to quic-go's sizes (there are no losses on the socket),
a quic-go incoming datagram queue of 128 (not a single drop), a 1.15 build without gVisor (~220 ms/MB,
−15 %).

### Not done

- A measurement on a dual-core router.
- The effect of the 2 ms pause on calls and games through the same tunnel.
- Batched sending (`sendmmsg` from the same wrapper, with and without a pause) — showed no gain on the stand,
  did not go into the code. Large segments on upload (gVisor GSO) — one comparable pair of runs with a gain
  of about a quarter, the rest on slow sessions; did not go into the code, needs a separate measurement.
- The copy of a packet when handing it to gVisor (`buffer.MakeWithData`) and the copy of a datagram in quic-go remain:
  the gVisor API does not accept foreign memory, the second is in foreign code.

---

## Key material (contract with Dart/LxBox)

WARP registration is done by the caller (reproducible in Dart, the core is not needed):
1. Generate an ECDSA P-256 keypair.
2. The WARP registration API (`api.cloudflareclient.com`) → the assigned `ip`/`ipv6`, the endpoint `public_key`.
3. Serialize: `private_key` = base64(DER `x509.MarshalECPrivateKey`),
   `public_key` = base64(DER `x509.MarshalPKIXPublicKey` of `*ecdsa.PublicKey`).

The core only parses (`ParseECPrivateKey` / `ParsePKIXPublicKey`) and pins. **Match the byte format exactly** —
a DER encoding mismatch = a parse error at start. Agree on a test vector with the Dart side (§Test plan).

---

## Compatibility / build

- Only under `with_quic` (on the 1.15 line there is no `with_gvisor`). Absent from minimal builds (like tuic/hysteria).
- **LX_TAGS**: `masque` goes into builds that have `with_quic` (desktop/CLI and the AAR). The difference between the desktop and AAR tag sets is in [SPEC 014](../014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md) §3.4.
- go.mod: no new external dependencies (connect-ip-go is copied in). If h2 requires an http fork, that is the
  only possible new dependency, to be decided separately (see §Risks).

---

## Test plan

Unit (no network):
- `option/masque_test.go` — config parsing, defaults by profile, fail-fast validation (no keys → error;
  a bad CIDR → error; `vhttp` outside the set → error).
- `transport/masque` — key parsing (a DER test vector agreed with Dart); capsule DATAGRAM
  encode/decode (h2 path); TTL decrement + IPv4 checksum recomputation (known vectors).
- the profile matrix: cloudflare vs standard give the right `:protocol` and set of headers.

Integration (live, stand):
- a real WARP endpoint + real key material (from a Dart registration):
  - `vhttp: h3` — TCP (curl ifconfig.me through the outbound → we see the WARP IP) + UDP (DNS/QUIC through the outbound).
  - `vhttp: h2` — the same, where h3 is cut.
- a reachability matrix as in [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md): dial succeeds, data flows both ways, Close is clean (no goroutine leak).
- negative: a wrong `public_key` → login failed (the expected error `tls: access denied`); a wrong `ip` → no data.

Record the results in [TEST_PLAN.md](TEST_PLAN.md) §RESULTS with the endpoint/date/build
(the fork's convention — stand measurements go in the spec).

---

## Phases

- **Phase 1 (h3, cloudflare):** constant + option + profiles + client_h3 + connectip + stackDevice reuse + outbound +
  registration. Goal: live TCP+UDP through WARP over QUIC.
- **Phase 2 (h2):** client_h2 + capsule-over-h2 (+ the http fork decision). Goal: WARP where QUIC is cut.
- **Phase 3 (standard/RFC, groundwork):** `connect-ip`/strict Extended CONNECT/ordinary TLS. Not completed in v1.
- **Phase 4 (h2 TLS layer on the common `common/tls`) — ✅ done 2026-08-12.** `connectH2` goes through
  `tls.ClientHandshake` instead of the bare `crypto/tls.Client`; the client is built in
  `buildH2TLSClient` (`protocol/masque/outbound.go`). Pinning stayed masque-specific —
  it is carried over to `STDConfig()` on top of the built client, the common layer is not touched. h3 is not affected
  (`quic.DialEarly` requires `*crypto/tls.Config`). The fields `fragment`,
  `record_fragment`, `fragment_fallback_delay` appeared.

**Auto-enabling fragmentation under `detour` is in [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md).** The problem (PMTU black hole, §TLS layer)
is common to all TLS-over-TCP outbounds, not masque-specific: `VLESS detour VLESS` fails
the same way. The other protocols already have the mechanism (`fragment`/`record_fragment` in
`OutboundTLSOptions`) — the question is only the default, and it must be changed uniformly, in the common layer.
This task adds the fields themselves to masque.

---

## What is not in scope

- **CONNECT-UDP (RFC 9298)** — only CONNECT-IP here. A separate spec if a generic UDP proxy is needed.
- **h3-l4proxy** (mihomo `network: h3-l4proxy`, an L4 CONNECT/TCP stream on top, TCP only) — a later phase.
- **inbound / MASQUE server** — only the client outbound.
- **device registration in WARP** — outside the core (Dart/LxBox).
- **PQC** (`pq-enabled: true`) — the cf field is fixed at false.
- **IP flow forwarding** (a URI template with host/port variables) — mihomo does not support it either (`Varnames > 0` → error).

---

## Risks / open questions (summary)

1. **h2 extended-CONNECT gate — ✅ removed.** WARP does not send
   the SETTINGS `ENABLE_CONNECT_PROTOCOL`, and high-level h2 clients (stdlib and `x/net/http2`)
   block the request. The solution — a manual framer on the public `x/net/http2.Framer` + `hpack`
   (both already in go.mod). Without an http fork. Plus WARP h2 = plain CONNECT + `cf-connect-proto`,
   not an extended CONNECT with `:protocol`. See TEST_PLAN §RESULTS.
2. **Exporting `NewStackDevice` — ✅ not needed.** `transport/wireguard.NewDevice(System:false)`
   is already exported and gives a gVisor `stackDevice`. Nothing was exported, the WG tests are untouched.
   (The 1.14 line; on 1.15 the stack is `transport/device`, see §Stack.)
3. **DER key format — ✅ removed.** WARP keys from a ClashWARP config (base64 DER
   `ParseECPrivateKey`/`ParsePKIXPublicKey`) parse without changes; the Dart format = our format.
4. **Cloudflare non-RFC quirks may drift** — open. Tied to the behavior of mihomo Alpha
   (the reference). Recorded quirks: `cf-connect-ip`, ignoring the Extended CONNECT settings, h3-legacy
   SETTINGS `0x276`, h2 plain CONNECT + `cf-connect-proto`, pubkey pinning instead of a chain.
5. **h3 is not hit by the detour PMTU hole** — h3 through detour worked 4/4 on a node where h2 hung:
   QUIC itself holds `InitialPacketSize` 1242 and does PLPMTUD. Fragmentation is h2-only.
6. **A broken lower leg hits more than masque** — open. The `VLESS detour VLESS` combination
   through the same node also fails (`EOF` on the handshake of the upper REALITY). The measurement was not finished —
   VLESS has no `mtu` of its own, so the question "is fragmentation on the handshake alone enough"
   is open for it. **Not in the zone of this spec**: if confirmed, it is a separate task about
   TLS fragmentation for the other outbounds (they already have `fragment`/`record_fragment` in
   `OutboundTLSOptions` — the question is only the default under detour).

## Implementation results

Files:
- `transport/masque/connectip/` — the copied connect-ip-go (connectip.go, capsule.go, iprange.go,
  checksum.go, icmp.go) on `sagernet/quic-go`. The port = changing imports + the `min` builtin (minmax.go thrown out),
  without httpsfv/uritemplate (we parse the URI with `net/url`, the capsule header is hardcoded `?1`). The proxy/request/
  client parts are dropped (the server side + RFC-strict Dial). Compiles without build tags.
- `transport/masque/` — `profile.go` (cloudflare/standard + PrepareTLSConfig pinning + client
  cert generation), `masque.go` (ConnectTunnelH3 + IpConn), `request.go` (Extended CONNECT + advertiseDefaultRoute),
  `client_h2.go` (capsule DATAGRAM over a manual HTTP/2 on the `x/net/http2` Framer + hpack).
- `protocol/masque/outbound.go` — adapter.Outbound: lazy run(), two pumps, DialContext/ListenPacket/Close.
- `option/masque_lx.go`, `constant/proxy.go` (TypeMASQUE + displayName), `include/quic.go` (+quic_stub.go).
- On the 1.15 line the same files stand in `transport/masque` and `protocol/masque` next to upstream's MASQUE (§Files).

Deviations from the spec plan:
- **Exporting `NewStackDevice` was not needed.** `transport/wireguard.NewDevice(DeviceOptions{Address,MTU})`
  is already exported and with `System:false` gives a gVisor `stackDevice` with Read/Write (raw IP) + DialContext/
  ListenPacket + Start/Close. `SetDevice` is a no-op for stackDevice, a WG device is not needed. Risk #2 removed.
  This is the 1.14 line; on 1.15 the stack is `transport/device` in `protocol/masque/device_lx.go` (§Stack).
- **h2 without an http fork.** Risk #1 was removed, but not the way that was planned: Extended CONNECT
  (`:protocol`) cannot be expressed through either stdlib `net/http` or the `x/net/http2` `Transport`, so the
  HTTP/2 connection is driven by hand — the public `Framer` + `hpack` from `x/net/http2`; capsule DATAGRAM
  (type 0) framing on top of `quicvarint`. No new external dependencies; `golang.org/x/net`
  (icmp/ipv4/ipv6/http2) and `x/exp` are already in go.mod.
- On the 1.14 line, without gvisor `NewDevice(System:false)` returns `ErrGVisorNotIncluded` on the first dial (graceful, not a panic).

Checks: `go build` (with_quic+with_gvisor+with_wireguard and the stub path without quic), `go vet`, `gofmt -l`
clean. Unit tests are green: the profile matrix, TLS pinning, EC key round-trip, capsule round-trip
(route/address), IPv4 checksum (vector 0xb861), parsePrefixes, decoding `type:masque` through the include registry.
Live WARP confirmed on a device (both transports, h3 and h2) — see the header and [TEST_PLAN.md](TEST_PLAN.md) §RESULTS.

## Reference

- mihomo `Alpha`: `transport/masque/{masque.go,client_h2.go,l4proxy.go}`, `adapter/outbound/masque.go`
  (a port of `Diniboy1123/usque` + `connect-ip-go`; studied during reconnaissance).
- RFC 9484 (CONNECT-IP), RFC 9298 (CONNECT-UDP, for contrast), RFC 9297 (HTTP Datagrams).
- Our fork: `protocol/masque/device_lx.go` over `transport/device` (on the 1.14 line `transport/wireguard/device_stack.go`), `sagernet/quic-go/http3`
  (OpenRequestStream/SendDatagram/capsule), `include/quic.go`.
- The upstream request: SagerNet/sing-box#4000.
