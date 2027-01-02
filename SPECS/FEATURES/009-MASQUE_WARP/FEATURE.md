# FEATURE 009 — MASQUE_WARP — MASQUE (CONNECT-IP) and Cloudflare WARP

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|-------|-------|
| Type | Product feature |
| Build tag | — none of its own. HTTP/3 needs `with_quic` (in `LX_TAGS`): without it the endpoint works over HTTP/2, and `version: 3` is an error at start |
| State | ✅ Implemented |

## Contents

- [Purpose](#purpose)
- [Controlled parameters](#controlled-parameters)
- [Inputs](#inputs)
- [Outputs](#outputs)
- [Data flow](#data-flow)
- [Rules and guarantees](#rules-and-guarantees)
- [Boundaries](#boundaries)
- [Tasks of the feature](#tasks-of-the-feature)
- [Documentation](#documentation)
- [Maintenance notes](#maintenance-notes)

## Purpose

A tunnel over MASQUE in its CONNECT-IP form
([RFC 9484](https://www.rfc-editor.org/rfc/rfc9484)), which carries IP packets
inside an HTTP connection. The main use is Cloudflare WARP.

The tunnel itself is upstream's `masque-client` endpoint (sing-box 1.15). The
fork's feature is a layer on top of it: a short config form for WARP, sleep on
idle and operation behind a relay. The fork's own `masque` outbound, which
carried MASQUE before the upstream endpoint existed, is removed: a config with
`"type": "masque"` does not load (`unknown outbound type: masque`), and the core
does not translate the old entry.

The fields `id`/`ip`/`ib` in [AWG](../003-AWG/FEATURE.md) are another mechanism: there
"masquerade" is a decoy packet before the handshake.

## Controlled parameters

Four fork keys inside a `masque-client` endpoint; the node's other keys are upstream's.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `profile` | `cloudflare` | none | Fills in the upstream keys WARP needs: the protocol token, plain CONNECT on h2, headers, 30 s keepalive, MTU 1300, TLS with a neutral server name, the client certificate, the server key pin. Without it the behaviour is upstream's |
| `private_key` | base64 | — | The registration key; required with the profile. The client certificate is issued from it at load |
| `public_key` | base64 | — | The WARP server key; required with the profile. The server is authenticated by it |
| `handshake.detour` | tag | — | The tunnel is opened through this node, the traffic then goes directly, the exit country is that node's ([SPEC 204](../../TASKS/204-MASQUE_HANDSHAKE_DETOUR/SPEC.md)). With `profile: cloudflare` only |
| `handshake.mode` | `"auto"`, `"h3"` or `"h2"` | `"auto"` | The way through that node: its UDP first, a temporary tunnel over HTTP/2 if that fails; `"h3"` is UDP only, `"h2"` is the temporary tunnel at once |
| `handshake.warmup` | `"auto"` or bool | `"auto"` | Before the move the node makes a full handshake with WARP on the direct line: some networks cut a connection they have not seen begin. Others do not let it through, so after an attempt that has not held the next one goes the other way, without it or with it again. `true` makes it every time, `false` never |

With the profile the upstream key `address` is required too: WARP does not send the addresses. A
key written in the config wins over the profile; key material given twice (`private_key` and a
client certificate in `tls`, `public_key` and a key pin in `tls`) is an error. The HTTP version
stays upstream's; the MTU is 1300 with the profile. Without the profile the MTU (1280) and the
keepalive (10 s) are upstream's. The same node can be
written with upstream keys alone. HTTP/1.1 with the profile is a load error: WARP has no such tunnel.

The global key outside the node. `lx.masque.idle_timeout` in the root `lx` block (duration ≥ 0,
off by default) — the idle time after which the tunnels of all `masque-client` endpoints go to
sleep; the node has no period of its own. `lx.masque.receive_queue` (integer 0–1024, `0` by default,
`512` recommended) — how many packets received over `h3` each tunnel may keep for the device; one for
all `masque-client` endpoints.

With the profile the server name is a neutral popular host, not the endpoint's name: DPI cuts a MASQUE
endpoint off by its name in the ClientHello. The endpoint is authenticated by a key pin, not by name, so
the name is free to differ. Sending no SNI at all works with WARP only together with
`tls.insecure: true`: the server key is still checked.

> 🔀 UDP fragmentation is allowed by default, while ordinary nodes mark an outgoing datagram
> "do not fragment". A tunnel adds encapsulation headers to every packet, and inside another tunnel the
> outer datagram outgrows the MTU: with fragmentation forbidden it is dropped silently
> ([SPEC 028](../../TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md)). An explicit `udp_fragment: false`
> brings the ban back.

## Inputs

- **The config** (above) and **the keys** obtained at registration by the
  client application.
- **Traffic** routed to this endpoint.

## Outputs

- **An HTTP connection to the server** (over QUIC or TCP) that carries the
  tunnel's IP packets.
- **Decrypted traffic** back into routing.

## Data flow

```
config + keys → the profile expands into upstream keys
              → the endpoint loop: HTTP connection (h3, on failure h2)
              → CONNECT-IP request → tunnel established
                          │
application traffic → internal IP stack → IP packets → into the tunnel
                          │
        idle longer than lx.masque.idle_timeout → the tunnel sleeps
        the next packet or connection           → the tunnel comes up again
```

## Rules and guarantees

- **The core does not obtain keys.** Registration is done by the application;
  the core takes ready keys from the config.
- **The profile expands before start.** The endpoint receives ordinary upstream
  keys; a key from the config wins over the profile's value.
- **The endpoint loop opens the tunnel, not a connection.** After a break it
  reconnects by itself with a pause from 1 s to 1 minute. A connection made
  while the tunnel is coming up waits for it, up to 15 s; `endpoint is not ready
  yet` at once is what a check of a `urltest` group and a connection between failed
  attempts get ([SPEC 110](../../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md), §15).
- **The other client endpoints of upstream wait differently.** `openvpn-client`, `openconnect`,
  `ikev2-client` and `sstp-client` have one bring-up window of 15 s for the whole node: connections
  inside it wait for the tunnel, after it the refusal is immediate until the node is ready again
  (the same section, H1–H6).
- **The tunnel sleeps when idle** and comes up on the next packet or
  connection; the waking connection waits up to 15 s, packets wait in a queue of
  up to 512. The rules are in the
  [sleep algorithm](../../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.md).
- **The log names the HTTP version of every session**: `tunnel established over h3`
  or `tunnel established over h2 (h3 failed: <error>)`.
- **Over `h3` the tunnel MTU is at most 1408**: a QUIC datagram carries no more. With a larger `mtu`
  there is a WARN line on every opening; over `h2` the configured `mtu` applies. The packet size of nodes
  above the endpoint is counted from no more than 1408 while `h3` is available to it.
- **Received over `h3` packets wait in a queue only when `lx.masque.receive_queue` is set.** Without the
  key receiving is upstream's: 32 places inside quic-go, the rest of a burst is dropped. With it one goroutine
  empties quic-go into the queue and another delivers in the same order; a full queue drops the newest. Memory is taken by
  waiting packets only. The rules are in
  [SPEC 110 §14](../../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md#14-the-http3-receive-queue-lxmasquereceive_queue).
- **TCP over IPv6 through WARP does not hang on a narrow path.** WARP drops the full-size segments
  over IPv6 on a path narrower than 1361. While the QUIC connection of the tunnel is not known to be wide,
  the node lowers the MSS of the SYNs over IPv6 to 1087, and the servers send smaller segments. Two
  UDP datagrams from 1333 bytes are the sign of a wide path; then new connections use the full size.
  Over HTTP/2 and for servers other than WARP nothing changes. The rules are in the
  [algorithm](../../TASKS/197-MASQUE_PATH_PROBE/ALGORITHM.md).
- **A network change ends the opening of the tunnel that is running and forgets the past `h3` failure** before the
  reconnect starts: the tunnel begins with `h3` again, and the interrupted attempt is not an error.
- **The `h2` path uses the core's common TLS layer** like every other TLS
  node — in particular it gets ClientHello fragmentation (see [019-SNIFF_GUARD](../019-SNIFF_GUARD/FEATURE.md)). On `h3`
  the same feature sends a decoy byte instead of a split.

## Boundaries

- **The version fallback is upstream's, with a race of our own.** Without the `version` key the client starts with h3; if
  the server has not answered the tunnel request within 3 s, it starts h2 next to h3, and the first answer
  opens the tunnel ([110](../../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md), G12). An answer of WARP
  that does not open the tunnel starts h2 at once, a refused registration ends the attempt (G13). Upstream's wait is 5 s, leaves
  out the answer and drops h3 at its end. After an h3 failure it
  skips h3 for a pause that starts at 5 s and doubles up to 5 minutes; an h3 success resets it.
  With the `cloudflare` profile the descent
  stops at h2.
- **`h3` does not pass a TCP-only hop** (an HTTP proxy in `detour`, a
  VLESS/Trojan node at a chain position): such a hop carries TCP only, `h3` runs
  over UDP, and there is no refusal on the wire — only silence. By default the client
  recovers by itself (falls to h2); `version: 3` with `disable_version_fallback: true`
  will not bring the tunnel up in such a setup.
- **The WARP endpoint is authenticated by comparing the key, not by the
  certificate chain** — the profile turns `public_key` into a pin of the upstream TLS block.
- **The behaviour of the `cloudflare` profile is defined by the WARP service** —
  a synthetic stand does not reproduce it.
- **A server per RFC 9484 is the endpoint without a profile.** The behaviour is entirely
  upstream's; the fork's feature adds only sleep and operation behind a relay.
- **WARP loses inner IPv6 fragments** (it passes IPv4 fragments). Any node
  over `masque-client` whose packet does not fit `mtu` (a QUIC proxy with a 1280 payload =
  1328 bytes over IPv6) is silent over IPv6 and works over IPv4. Measured on a clean link on
  2026-10-09: with `mtu` 1280 IPv6 passes ≤ 1232 bytes of UDP payload, with 1340 —
  ≤ 1280. A node over `masque-client` gets its packet size fitted to `mtu` automatically
  ([`lx.detour.mtu_align`](../../TASKS/120-MTU_ALIGN/HISTORY.md#task-120)); by hand —
  `initial_packet_size` = `mtu` − 48 on the QUIC node or `mtu: 1340` on `masque-client` (the latter needs
  an outer path of ≈ 1440 bytes to WARP). The same hits QUIC of ordinary programs (Chrome: a packet of
  1298 bytes), hence the profile's default of 1300: the `mtu` of the node and of TUN must not be smaller than the packet
  ([proof](../../TASKS/196-MASQUE_H3_MTU_LIMIT/SPEC.md#ipv6-through-warp-only-whole-packets)).
- **Through Xray with sniffing (`destOverride` without `routeOnly`) the tunnel does not reach WARP:**
  the relay replaces the destination with the name from the SNI; a name that resolves leads to a
  foreign host, one that does not is cut off. The cure on the relay is `routeOnly: true`; on the
  client side — the feature [019-SNIFF_GUARD](../019-SNIFF_GUARD/FEATURE.md) (a ClientHello split on `h2`, a decoy byte before the Initial on
  `h3`).
- **WARP forgets a TCP connection that can deliver nothing for about 55–58 s.** The application does
  not read, the receive window is zero, the core answers window probes, and WARP forgets the
  connection without a FIN; the first packet after the pause gets an RST. The same on `h2` and `h3`.
  Slow reading and silent connections (100 s) survive, WARP over WireGuard held 90 s. The cause on
  Cloudflare's side is inferred from a capture of 2026-12-20; they do not document it. The core does
  not work around this limit
  ([masque-explained §5.4](../../../docs-lx/masque-explained.md#54-warp-cuts-a-download-that-stalls-for-about-55-s)).
- **Sleep breaks open connections.** The core's stack stays, but WARP resets them after
  the wake-up: it does not keep them between sessions (2026-12-20, 2 of 2).
- **The outer QUIC to the server starts at `mtu + 51`**, so that an
  inner packet of `mtu` bytes fits a datagram from the first packet, not
  after the first PMTUD probe.
- **The tunnel follows the group's choice in `detour`.** When the group changes its node, it
  closes the connections it carried, the tunnel's connection to the server among them; the
  endpoint brings the tunnel up again through the new node, in about a second. The stand uses a
  `selector`, HTTP/2 and HTTP/3: `TestMASQUEFollowsDetourGroup` in `lx-test/hostingress`.

## Tasks of the feature

| Task | Role | Status |
|------|------|--------|
| [021 — MASQUE_CONNECT_IP_OUTBOUND](../../TASKS/021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md) | The whole outbound: profiles, transports, tunnel | D |
| [062 — MASQUE_CONFIG_SCHEMA](../../TASKS/062-MASQUE_CONFIG_SCHEMA/SPEC.md) | Consolidated task (2026-12-08): the masque config schema; `vhttp` instead of `network`, the standard TLS block instead of flat keys (those are still accepted with a warning); the records [062](../../TASKS/062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-062) and [131](../../TASKS/062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-131) are in its HISTORY.md | C |
| [074 — MASQUE_VHTTP_AUTO](../../TASKS/074-MASQUE_VHTTP_AUTO/SPEC.md) | `vhttp: auto` — the default: a deaf h3 through an xhttp hop → fall back to h2 within seconds (a detached fallback on a 3 s timer, the winning mode is remembered) | D |
| [091 — CONFIG_VALIDATION_TUIC_MASQUE](../../TASKS/091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.md) (§2) | `profile: standard` without `uri` — one error text for any `vhttp`, with the form of the CONNECT-IP URI; the `uri` check goes before `vhttp` | C |
| [098 — LX_ROOT_CONFIG_BLOCK](../../TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.md) | `lx.masque.idle_timeout` — the idle time after which the tunnels of all `masque-client` endpoints go to sleep, and `lx.masque.receive_queue` — the size of their receive queue | D |
| [107 — MASQUE_UPSTREAM_1_15_COMPARISON](../../TASKS/107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md) | Research: the upstream 1.15 MASQUE against ours — compatibility with WARP, a comparison along axes, a register of defects, migration options | C |
| [108 — MASQUE_UNBOUNDED_WAITS](../../TASKS/108-MASQUE_UNBOUNDED_WAITS/SPEC.md) | Four unbounded waits: a remembered h2 in `auto` did not return to h3, closing an h2 tunnel waited for a stuck write, the reply to CONNECT-IP over h3 was awaited without a context, and the CONNECT-IP exchange (h3 and h2) had no bound of its own — now 15 s | D |
| [110 — MASQUE_ON_UPSTREAM_TRANSPORT](../../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) | The 1.15 line: the upstream endpoint `masque-client`; WARP is set with the short form `profile: cloudflare` + `private_key`, `public_key`, which expands into upstream keys before the start, or with those keys in full; the fork's own `masque` outbound is removed, the sleep is moved to the endpoint. Live WARP h3/h2 and the h2 fallback are verified on a router; not merged into `lx` | I |
| [120 — PATH_MTU_ALIGN](../../TASKS/120-MTU_ALIGN/HISTORY.md#task-120) | Issue #37: a QUIC proxy over masque gets `initial_packet_size` fitted to the tunnel MTU (WARP loses inner IPv6 fragments); the outer QUIC of masque starts with `mtu + 51` instead of 1242; ICMP Too Big with the actual budget | D |
| [121 — MASQUE_AUTO_MEMORY_TTL](../../TASKS/121-MASQUE_AUTO_MEMORY_TTL/SPEC.md) | The h2 memory in `auto` — a window on a ladder 1 s → 10 min instead of "forever": one quick h3 failure (`PROTOCOL_VIOLATION` from WARP) no longer parks the node on TCP | D |
| [137 — MASQUE_DRAINH3_LEAK](../../TASKS/137-MASQUE_DRAINH3_LEAK/SPEC.md) | Issue #52: in `auto`, draining an already consumed h3 result hung a goroutine forever; it held the old Outbound and through its context the whole closed Box — a dead Box on every lxd apply, a heap at `GOMEMLIMIT`, a GC spiral on the router | D |
| [146 — MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE](../../TASKS/146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md) | Dumps of 2026-11-01 (#61, #50): `Box.Close` stood behind `Outbound.Close` on `runMu`, which was held by an h3 dial through a detour — quic-go waited for the listener on a conn without a working `SetReadDeadline` (vless XUDP over ws). A deadline wrapper on the detour conn; `Close` cancels the connect and does not take `runMu` | D |
| [150 — QUIC_DETOUR_OVERSIZE_DATAGRAM](../../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) | Report by zomg 2026-11-01: h3 through any stream `detour` died 1–5 s after the handshake — WARP sends PMTUD probes of 1453–1462 bytes above the 1452 that quic-go announces, the kernel socket truncates them, while vless/XUDP return `io.ErrShortBuffer`, which is fatal for quic-go. `common/lxdatagram.TruncateReads` gives the detour conn the semantics of the kernel; the same seam for upstream hysteria2/tuic | D |
| [152 — TUNNEL_SESSION_INTERNAL_UNDERLAY](../../TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.md) | Analysis of 2026-11-03: `masque` behind a selector without `interrupt_exist_connections` stayed on the old node after the selection changed — the session underlay was dialed in the context of the first user connection and was considered external. `dialer.NewSessionDialerLx` on the underlay dialer (like upstream `ContextForMultiplexSession` for mux); the same seam for trusttunnel and, through `lxdatagram.Dialer`, for hysteria2/tuic | D |
| [153 — AWG_MASQUERADE_OVER_DETOUR](../../TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md) | An AmneziaWG endpoint with masquerade through a sniffing relay; for `masque` it is the neighbouring case of the same decoy byte | C |
| [196 — MASQUE_H3_MTU_LIMIT](../../TASKS/196-MASQUE_H3_MTU_LIMIT/SPEC.md) | The 1.15 line, issue #100: while the tunnel of `masque-client` is over HTTP/3 its MTU is at most 1408 (a QUIC datagram carries no more), with a WARN line; over HTTP/2 the configured `mtu`. Nodes above the endpoint are aligned to the same limit | I |
| [197 — MASQUE_PATH_PROBE](../../TASKS/197-MASQUE_PATH_PROBE/SPEC.md) | The 1.15 line, issue #101: TCP over IPv6 through WARP over HTTP/3 no longer hangs on a path narrower than 1361: until the path is known to be wide, the MSS of the SYNs is lowered to 1087 | I |
| [199 — MASQUE_RESTART_VERSION_MARKS](../../TASKS/199-MASQUE_RESTART_VERSION_MARKS/SPEC.md) | The 1.15 line, hotfix: a network change clears the remembered HTTP/3 failure before the reconnect starts, so `masque-client` tries HTTP/3 first in the new network | I |
| [204 — MASQUE_HANDSHAKE_DETOUR](../../TASKS/204-MASQUE_HANDSHAKE_DETOUR/SPEC.md) | The 1.15 line: with `handshake.detour` a WARP node opens its HTTP/3 connection through another node and then moves it to the direct line: the exit country is the one of that node, the traffic goes directly. The code is in `lx-1.15`, released since `v1.15.0-lx.1-rc.10`, checked on the board against a live WARP | S |
| [211 — WARP_PROFILE](../../TASKS/211-WARP_PROFILE/SPEC.md) | The 1.15 line: `profile: cloudflare` of the endpoint `wireguard`, WARP without MASQUE: packets in the format of the official client, the session survives a change of the port inside one data centre | I |

Tasks 021, 062, 074, 091, 108, 121, 137, 146 and 152 describe the removed `masque` outbound and stay as
history; of them, the truncation of long datagrams and the read deadline for a stream `detour` (150, 146)
apply to `masque-client`. The migration table from the old node is
[protocols-transports §3.10](../../../docs-lx/protocols-transports.md#310-migrating-from-the-masque-outbound).

Related: [028](../../TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) — a tunnel
did not work inside another tunnel, see [HOTFIXES](../004-HOTFIXES/FEATURE.md).

## Documentation

- [masque-explained](../../../docs-lx/masque-explained.md) — how it works, examples, typical failures.
- [protocols-transports §3](../../../docs-lx/protocols-transports.md#3-masque-connect-ip--warp) — the field reference and error texts.
- [lx-config §4](../../../docs-lx/lx-config.md#4-masque--cloudflare-warp) — the short form for WARP.
- [lx-block, `lx.masque`](../../../docs-lx/lx-block.md#lxmasque--sleep-and-receive-queue-of-masque-client-endpoints) — the shared idle time.

## Maintenance notes

- **Verify on a live WARP.** The profile is tied to the behavior of a specific
  service, not to the text of the RFC.
- **A connection setup must obey cancellation.** Ignoring it caused a hang forever — one of the two
  heaviest findings of the audit ([AUDITS](../010-AUDITS/FEATURE.md)).
- **Upstream 1.15 carries its own MASQUE on the same package paths.** The types in the config
  are different, and WARP needs keys of its own there, which `profile: cloudflare` fills in; the analysis is
  [107](../../TASKS/107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md), the work on its transport is
  [110](../../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md).
- **Nesting requires attention to packet size** — see
  [HOTFIXES](../004-HOTFIXES/FEATURE.md).
- **quic-go does not close someone else's `PacketConn`.** A one-off transport on shutdown
  sets a read deadline and waits for the listener to exit; a conn through a detour (XUDP over
  WebSocket) has no deadline, and without the `deadline.NewConn` wrapper the dial never
  returns, while the node's `Close` stands behind it
  ([146](../../TASKS/146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md)). Any
  new path that hands quic-go a conn from the node's dialer must go through the same
  `NeedAdditionalReadDeadline` check; the node's `Close` must not take
  a lock that is held across the network.
- **A detour conn must truncate like a kernel socket.** quic-go reads into a 1452-byte
  buffer and treats any read error other than a temporary one and `EMSGSIZE` as fatal;
  WARP sends PMTUD probes of 1453–1462 bytes into every h3 session. Over a stream
  detour (vless UDP/XUDP over ws, gRPC, XHTTP) sing returns `io.ErrShortBuffer`,
  and the tunnel died seconds after coming up
  ([150](../../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md)). Any new
  path that hands quic-go a conn from the node's dialer must go through
  `lxdatagram.TruncateReads` next to the deadline check of [SPEC 146](../../TASKS/146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md).
