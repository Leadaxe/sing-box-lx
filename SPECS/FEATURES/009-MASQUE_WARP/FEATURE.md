# FEATURE 009 — MASQUE_WARP — MASQUE outbound (CONNECT-IP)

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|-------|-------|
| Type | Product feature |
| Build tag | — it has none of its own, but the upstream tag `with_quic` is required: without it the `masque` type in a config is rejected with the error "QUIC is not included in this build" |
| State | ✅ Implemented |

## Purpose

An outbound of type `masque` — a tunnel over the MASQUE protocol in the **CONNECT-IP** variant
([RFC 9484](https://www.rfc-editor.org/rfc/rfc9484)), carrying IP packets
inside an HTTP connection. The main scenario is Cloudflare WARP.

The variant with IP packets was chosen deliberately: WARP works exactly this way, and the variant
that carries individual UDP datagrams is unsuitable for this task.

⚠️ Not to be confused with the fields `id`/`ip`/`ib` in [AWG](../003-AWG/FEATURE.md) —
there "masquerade" means a completely different mechanism.

## Controlled parameters

Inside the block of an outbound of type `masque`.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `profile` | `cloudflare` · `standard` | `cloudflare` | A set of defaults and behavior: WARP or an ordinary RFC server |
| `vhttp` | `h3` · `h2` · `auto` | `auto` | The **HTTP version** that carries the tunnel: `auto` — h3 with an automatic fall to h2 (SPEC 074 v2; on `standard` quietly = h3), `h3` — over QUIC (UDP), `h2` — over TCP |
| `network_list` | `tcp` · `udp` | both | The **L4 protocols** that are let into the tunnel |
| `server`, `server_port` | address | — | Connection point |
| `private_key`, `public_key` | base64 | — | Keys; required for the `cloudflare` profile |
| `ip` | address with mask | — | Local tunnel address (IPv4); without a mask it is treated as a single address |
| `ipv6` | address with mask | — | Local tunnel address (IPv6) |
| `uri` | string | by profile | Address of the request that sets up the tunnel |
| `tls` | object | — | The outbound's **standard TLS block**: server name, disabling verification, refusing SNI, ClientHello fragmentation and so on — the same container as in any TLS outbound |
| `mtu` | integer | 1280 | MTU of the inner stack |
| `idle_timeout` | duration | off (or `lx.masque.idle_timeout`) | Idle time after which the tunnel is put to sleep. The node's key overrides the global `lx.masque.idle_timeout` (SPEC 098); an explicit `0` or a negative value — do not suspend this node even if the global one is set |
| `keep_alive_period` | duration | 30s | Connection keep-alive period (for `h3`); negative — turn off |

At least one of `ip` / `ipv6` is required.

A global key outside the node: `lx.masque.idle_timeout` in the root `lx` block (a duration ≥ 0,
default off) — the idle window for all masque nodes without their own `idle_timeout`. Priority:
node > `lx.masque.idle_timeout` > off.

**The default server name is a neutral popular host, not the name of the endpoint.**
Naming a MASQUE endpoint in the ClientHello is exactly what DPI cuts it off by;
the authenticity of the endpoint is checked by key pinning, not by name, so the name
may differ freely. The case "do not send SNI at all" is supported separately: some
endpoints present the real certificate only to a hello without a name.

⚠️ **Compatibility with the old config form.** Previously the HTTP version was set by
the key `network` (which on any other outbound means the list `tcp`/`udp`
— the opposite), and the TLS settings were flat keys next to the others.
The `network` key was **removed in `v1.14.3-lx.18`**: an outbound with it is not parsed
(`unknown field "network"`), it must be renamed to `vhttp`. The flat TLS keys
are still accepted; using them gives one warning per outbound, and
a mismatch between the old and the new form is an **error**, not a silent choice of one of
them. Flat switch flags are carried over only in the on position:
off is indistinguishable from unset. The correspondence table is in the
feature's config reference.

⚠️ **UDP fragmentation is allowed by default** — unlike ordinary
outbounds, where an outgoing datagram is marked "do not fragment".
A tunnel by its nature adds encapsulation headers to every packet,
and when nested (masque inside another tunnel) the outer datagram routinely
outgrows the MTU: with fragmentation forbidden it would be dropped silently instead of
being split. An explicit `udp_fragment: false` brings the ban back —
see [HOTFIXES](../004-HOTFIXES/FEATURE.md), record 028.

### The `masque-client` endpoint (1.15 line)

On the 1.15 line WARP runs only over upstream's `masque-client` endpoint: the `masque` outbound is
removed from it, a config with one does not load (`unknown outbound type: masque`). The table above is
about the outbound of the 1.14 line; the endpoint has upstream's keys and three keys of the fork:

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `profile` | `cloudflare` | none | Fills in the upstream keys WARP needs: protocol token, plain CONNECT on h2, headers, a keepalive of 30 s, TLS with a neutral server name, client certificate, server key pin. Without it the behavior is upstream's |
| `private_key` | base64 | — | The registration key; required with the profile. The client certificate is issued from it at load |
| `public_key` | base64 | — | The WARP server key; required with the profile. The server is authenticated by it |

With the profile the upstream key `address` is required too. A key written in the config wins over
the profile; a key material pair given twice (`private_key` and a client certificate in `tls`,
`public_key` and a key pin in `tls`) is an error. The HTTP version and the MTU stay upstream's, and
so does the keepalive without the profile (10 s). The same node can be written with upstream keys alone.

## Inputs

- **Config** (above) and the **keys** obtained at registration on the side of
  the client app.
- **Traffic** routed into this outbound.

## Outputs

- **An HTTP connection to the server** (over QUIC or TCP), carrying the
  IP packets of the tunnel.
- **Decrypted traffic** back into routing.

## Data flow

```
config + keys → set up the HTTP connection (h3 or h2)
              → CONNECT-IP request → tunnel established
                          │
app traffic → inner IP stack → IP packets → into the tunnel
                          │
        idle longer than idle_timeout → tunnel put to sleep
        next access                   → tunnel restored
```

## Rules and guarantees

- **Keys are not obtained by the core.** Registration is performed by the app,
  the core receives ready keys from the config.
- **The tunnel is put to sleep when idle** and restored on access —
  the resources of an inactive tunnel are not held.
- **Cancelling the request that sets up the connection works**: the connection attempt
  stops together with the cancellation instead of hanging until its own timeout.
- **A value of kind `tcp` in `vhttp` is an error**, not a silent substitution of meaning.
- **The `h2` path uses the core's shared TLS layer** on a par with the other
  TLS outbounds — in particular, it gets hello fragmentation, including the
  automatic one when dialing through an intermediate node (see [019-SNIFF_GUARD](../019-SNIFF_GUARD/FEATURE.md)). On `h3`
  instead of a split there is the decoy datagram of the same feature.

## Boundaries

- **`auto` = h3, then h2.** It waits for the QUIC handshake for a bounded time (3 s) and on
  failure brings the tunnel up over h2. An h3 win is remembered without limit;
  an h2 win — for a window on a ladder (1 s → 10 s → 30 s → 5 min → 10 min, one step for
  each next h2 win; an h3 win returns to the first), after which h3
  is tried again —
  one random h3 failure costs one tunnel on h2, a permanently closed h3 converges
  to a probe once per 10 min (SPEC 121). A failure of the remembered mode resets the memory,
  and the other one is tried in the same attempt. A cancel by the caller does not start the fallback.
  It is needed where the endpoint **silently ignores QUIC** from a specific exit IP —
  there is no refusal, there is silence (SPEC 074).
- **`h3` does not pass through a TCP-only hop** (an HTTP proxy in `detour`, a
  VLESS/Trojan node at a chain position): such a hop carries only TCP, while `h3` works
  over UDP, and there is no refusal on the wire — only silence. The default `auto`
  saves itself (falls to h2, profile `cloudflare`, MTU ≤ 16000); an explicit pin
  `vhttp: "h3"` in such a scheme means a hang of every dial until the deadline.
- **The authenticity of the endpoint is checked by matching the key, not by a certificate
  chain** — this remains a particular property of the feature and lives on top of the shared
  TLS block, which is responsible for everything else.
- **The behavior of the `cloudflare` profile is defined by the real service** —
  a synthetic stand does not reproduce it.
- **WARP loses inner IPv6 fragments** (it lets IPv4 fragments through). Any
  node over masque whose packet does not fit in `mtu` (a QUIC proxy with payload 1280 =
  1328 bytes over IPv6) is silent over IPv6 and works over IPv4. A measurement on a clean link
  of 2026-10-09: with `mtu` 1280 over IPv6 at most 1232 bytes of UDP payload pass, with 1340 —
  at most 1280. A node over masque gets a packet size fitting `mtu` automatically
  (`lx.detour.mtu_align`, SPEC 120/165); by hand — `initial_packet_size: 1232` on the QUIC node
  or `mtu: 1340` on masque (the second requires an outer path of ≈ 1440 bytes to WARP).
  The size line on send: SPEC 028 → 073 §3.5 → 120 → 144. Tail #37 (for the reporter
  with `mtu` 1280 and a derived 1232 it still did not work, 1340 works) is open — SPEC 120 §9.
  Another defect of the same node — SPEC 150: an oversize packet **on receive** through a stream
  `detour` closed the QUIC transport; over IP tunnels it does not occur.
- **Through Xray with sniffing (`destOverride` without `routeOnly`) masque does not reach WARP:**
  the relay replaces the destination with the name from SNI, a resolvable name leads to a foreign host ("different
  public key"), an unresolvable one is dropped. The cure on the relay is `routeOnly: true`; on the
  client side it is the feature [019-SNIFF_GUARD](../019-SNIFF_GUARD/FEATURE.md) (a ClientHello split on `h2`, a decoy byte before the Initial on
  `h3`). The analysis of the Xray sniffer is SPEC 150 §3.1.
- **What of the above is the outbound's only.** `vhttp` with the memory of the working version, the
  3 s wait and the profile `standard` belong to the `masque` outbound. `masque-client` falls from h3
  to h2 by upstream's rules, and an RFC 9484 server is the endpoint without a profile.
- **WARP drops a TCP connection that cannot deliver anything for about 55–58 s.** The application
  reads nothing, the receive window stays at zero, the window probes are answered, and WARP forgets
  the connection without a FIN; the first packet after the pause gets an RST. The same on `h2` and
  `h3`, in `masque` and `masque-client`. Slow reading and silent connections (100 s) survive, WARP over
  WireGuard held 90 s. The cause on Cloudflare's side is inferred from a capture of 2026-12-20, they do
  not document it. The core does not work around it
  ([masque-explained §5.4](../../../docs-lx/masque-explained.md#54-warp-drops-a-download-that-stalls-for-about-55-s)).
- **The sleep breaks open connections.** `masque` closes them with its stack; for `masque-client` WARP
  resets them after the wake, since it does not keep them across sessions (2026-12-20, 2 of 2 each).
- **The outer QUIC to the server starts with `mtu + 51`** (clamp 1200…1452), so that
  an inner packet of size `mtu` fits in a datagram from the first packet and not
  after the first PMTUD probe (SPEC 120 §1.3).

## Tasks of the feature

| Task | Role | Status |
|------|------|--------|
| [021 — MASQUE_CONNECT_IP_OUTBOUND](../../TASKS/021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md) | The whole outbound: profiles, transports, tunnel | C |
| [062 — MASQUE_CONFIG_SCHEMA](../../TASKS/062-MASQUE_CONFIG_SCHEMA/SPEC.md) | Consolidated task (2026-12-08): the masque config schema; records 062 and [131](../../TASKS/062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-131) are in its HISTORY.md | C |
| [062 — MASQUE_CONFIG_SCHEMA_MIGRATION](../../TASKS/062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-062) | The config brought to the common standard: `vhttp` instead of `network` (the `network` alias was removed in lx.18), the standard TLS block instead of flat keys — those are still on aliases with a warning | C |
| [074 — MASQUE_VHTTP_AUTO](../../TASKS/074-MASQUE_VHTTP_AUTO/SPEC.md) | `vhttp: auto` — the default: a deaf h3 through an xhttp hop → fall back to h2 within seconds (a detached fallback on a 3 s timer, the winning mode is remembered) | D |
| [098 — LX_ROOT_CONFIG_BLOCK](../../TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.md) | `lx.masque.idle_timeout` — the global default of the idle window for all masque nodes; the node's key overrides it | I |
| [110 — MASQUE_ON_UPSTREAM_TRANSPORT](../../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) | The 1.15 line: the upstream endpoint `masque-client`; WARP is set with the short form `profile: cloudflare` + `private_key`, `public_key`, which expands into upstream keys before the start, or with those keys in full; the 1.14 line's `masque` outbound is removed from it. Live WARP h3/h2 and the h2 fallback on a stand with the keys in full, the short form not yet; not merged into `lx` | I |
| [108 — MASQUE_UNBOUNDED_WAITS](../../TASKS/108-MASQUE_UNBOUNDED_WAITS/SPEC.md) | Four unbounded waits: a remembered h2 in `auto` did not return to h3, closing an h2 tunnel waited for a stuck write, the reply to CONNECT-IP over h3 was awaited without a context, and the CONNECT-IP exchange (h3 and h2) had no bound of its own — now 15 s | I |
| [107 — MASQUE_UPSTREAM_1_15_COMPARISON](../../TASKS/107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md) | Research: the upstream 1.15 MASQUE against ours — compatibility with WARP, a comparison along axes, a register of defects, migration options | C |
| [091 — CONFIG_VALIDATION_TUIC_MASQUE](../../TASKS/091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.md) (§2) | `profile: standard` without `uri` — one error text for any `vhttp`, with the form of the CONNECT-IP URI; the `uri` check goes before `vhttp` | C |
| [120 — PATH_MTU_ALIGN](../../TASKS/120-MTU_ALIGN/HISTORY.md#task-120) | Issue #37: a QUIC proxy over masque gets `initial_packet_size` fitted to the tunnel MTU (WARP loses inner IPv6 fragments); the outer QUIC of masque starts with `mtu + 51` instead of 1242; ICMP Too Big with the actual budget | I |
| [121 — MASQUE_AUTO_MEMORY_TTL](../../TASKS/121-MASQUE_AUTO_MEMORY_TTL/SPEC.md) | The h2 memory in `auto` — a window on a ladder 1 s → 10 min instead of "forever": one quick h3 failure (`PROTOCOL_VIOLATION` from WARP) no longer parks the node on TCP | I |
| [137 — MASQUE_DRAINH3_LEAK](../../TASKS/137-MASQUE_DRAINH3_LEAK/SPEC.md) | Issue #52: in `auto`, draining an already consumed h3 result hung a goroutine forever; it held the old Outbound and through its context the whole closed Box — a dead Box on every lxd apply, a heap at `GOMEMLIMIT`, a GC spiral on the router | I |
| [146 — MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE](../../TASKS/146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md) | Dumps of 2026-11-01 (#61, #50): `Box.Close` stood behind `Outbound.Close` on `runMu`, which was held by an h3 dial through a detour — quic-go waited for the listener on a conn without a working `SetReadDeadline` (vless XUDP over ws). A deadline wrapper on the detour conn; `Close` cancels the connect and does not take `runMu` | I |
| [150 — QUIC_DETOUR_OVERSIZE_DATAGRAM](../../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) | Report by zomg 2026-11-01: h3 through any stream `detour` died 1–5 s after the handshake — WARP sends PMTUD probes of 1453–1462 bytes above the 1452 that quic-go announces, the kernel socket truncates them, while vless/XUDP return `io.ErrShortBuffer`, which is fatal for quic-go. `common/lxdatagram.TruncateReads` gives the detour conn the semantics of the kernel; the same seam for upstream hysteria2/tuic | I |
| [152 — TUNNEL_SESSION_INTERNAL_UNDERLAY](../../TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.md) | Analysis of 2026-11-03: `masque` behind a selector without `interrupt_exist_connections` stayed on the old node after the selection changed — the session underlay was dialed in the context of the first user connection and was considered external. `dialer.NewSessionDialerLx` on the underlay dialer (like upstream `ContextForMultiplexSession` for mux); the same seam for trusttunnel and, through `lxdatagram.Dialer`, for hysteria2/tuic | I |

The full table of parameters is `CONFIG.md` in task 021; the correspondence table of
old and new keys is in the config reference ([docs-lx/lx-config.md §4](../../../docs-lx/lx-config.md)).

Related: [028](../../TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) — a tunnel
did not work inside another tunnel, see [HOTFIXES](../004-HOTFIXES/FEATURE.md).

## Documentation

Field reference — `docs-lx/protocols-transports.md` / `.ru.md` §3. An explanatory document `docs-lx/masque-explained.md` / `.ru.md` (the format is like `xray-protocols-explained` and `amneziawg-explained`) is planned, not yet written.

## Maintenance notes

- **Verify on a real WARP.** The profile is tied to the behavior of a specific
  service, not to the text of the RFC.
- **Cancellation of operations is not a detail.** Ignoring cancellation at the stage of setting up
  the connection caused a hang forever; this was the most expensive finding
  of the audit ([AUDITS](../010-AUDITS/FEATURE.md)).
- **Upstream 1.15 carries its own MASQUE on the same package paths.** The types in the config
  are different, and WARP needs keys of its own there, which `profile: cloudflare` fills in; the analysis is
  [107](../../TASKS/107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md), the work on its transport is
  [110](../../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md).
- **Nesting requires attention to packet size** — see
  [HOTFIXES](../004-HOTFIXES/FEATURE.md).
- **quic-go does not close someone else's `PacketConn`.** A one-off transport on shutdown
  sets a read deadline and waits for the listener to exit; a conn through a detour (XUDP over
  WebSocket) has no deadline, and without the `deadline.NewConn` wrapper the dial never
  returns, while the outbound's `Close` stands behind it
  ([146](../../TASKS/146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md)). Any
  new path that hands quic-go a conn from `o.dialer` must go through the same
  `NeedAdditionalReadDeadline` check; the outbound's `Close` must not take
  a lock that is held across the network.
- **A detour conn must truncate like a kernel socket.** quic-go reads into a 1452-byte
  buffer and treats any read error other than a temporary one and `EMSGSIZE` as fatal;
  WARP sends PMTUD probes of 1453–1462 bytes into every h3 session. Over a stream
  detour (vless UDP/XUDP over ws, gRPC, XHTTP) sing returns `io.ErrShortBuffer`,
  and the tunnel died seconds after coming up
  ([150](../../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md)). Any new
  path that hands quic-go a conn from `o.dialer` must go through
  `lxdatagram.TruncateReads` next to the deadline check of SPEC 146.
