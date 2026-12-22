# FEATURE 018 — TRUSTTUNNEL — the TrustTunnel protocol (AdGuard): client and server

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|-------|-------|
| Type | Product feature |
| Build tag | `with_trusttunnel` |
| State | ✅ Shipped: desktop and router binaries since `v1.14.3-lx.21`, the Android AAR since `v1.14.4-lx.31`. Verified by the owner on a live link 2026-10-29. Discussion — [#46](https://github.com/Leadaxe/sing-box-lx/issues/46) |

## Contents

- [Purpose](#purpose)
- [Controlled parameters](#controlled-parameters)
  - [Outbound](#outbound)
  - [Mapping from the TrustTunnel export](#mapping-from-the-trusttunnel-export)
  - [Inbound](#inbound)
  - [Build](#build)
- [Inputs](#inputs)
- [Outputs](#outputs)
- [Data flow](#data-flow)
- [Rules and guarantees](#rules-and-guarantees)
- [Boundaries](#boundaries)
- [Tasks of the feature](#tasks-of-the-feature)
- [Documentation](#documentation)
- [Maintenance notes](#maintenance-notes)

## Purpose

The feature adds a `trusttunnel` outbound and a `trusttunnel` inbound. The outbound is a TrustTunnel
node that carries TCP and UDP and works in groups, under `detour` and in chains. With the inbound a
sing-box instance is the endpoint for the official clients and for this outbound.

TrustTunnel is the protocol of AdGuard VPN, open-sourced in November 2025 (Apache-2.0, specification
`PROTOCOL.md` v1.0). From the outside it is ordinary HTTPS to a real domain: HTTP/2 over TLS or
HTTP/3 over QUIC, with a proxy `CONNECT` and Basic auth inside. mihomo, husi, Shadowrocket and Surge
support it. Upstream sing-box does not: the request
[SagerNet/sing-box#3723](https://github.com/SagerNet/sing-box/issues/3723) has been open since
January 2026.

The protocol, client and server, is a separate package with its own API, `transport/trusttunnel/`. It
imports nothing from sing-box; the handshake of the shared TLS layer is passed in by the adapter. The adapters over it (`option/trusttunnel.go`,
`protocol/trusttunnel/`, `include/trusttunnel.go`) follow the upstream form, without the fork's `_lx`
naming, so that the protocol can be offered upstream
([133 §5](../../TASKS/133-TRUSTTUNNEL_OUTBOUND/SPEC.md)).

## Controlled parameters

### Outbound

```json
{
  "type": "trusttunnel",
  "tag": "tt-node",

  "server": "vpn.example.com",
  "server_port": 443,
  "username": "user",
  "password": "secret",
  "network": "",
  "quic": false,
  "quic_congestion_control": "bbr",
  "health_check": false,
  "idle_timeout": "5m",
  "tls": {
    "enabled": true,
    "server_name": "vpn.example.com",
    "utls": { "enabled": true, "fingerprint": "chrome" }
  },

  ... // Dial Fields
}
```

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `server`, `server_port` | string, number | required | Endpoint address. An IP literal in `server` requires `tls.server_name`: the endpoint routes by SNI only |
| `username`, `password` | string | required | Credentials; sent as `proxy-authorization: Basic` on every `CONNECT` |
| `network` | `tcp` \| `udp` \| empty | empty = both | Which networks the node serves |
| `quic` | bool | `false` | `false` — HTTP/2 over TLS/TCP, `true` — HTTP/3 over QUIC |
| `quic_congestion_control` | `bbr` \| `cubic` \| `reno` | `bbr` | QUIC congestion control; ignored without `quic` |
| `health_check` | bool | `false` | `CONNECT _check` before a dial on a session that has been silent, throttled; never a timer. See [Rules and guarantees](#rules-and-guarantees) |
| `idle_timeout` | duration | `lx.trusttunnel.idle_timeout`, without it 5 minutes | Close the session locally after this long without a request; `0` keeps it. |
| `tls` | sing-box `tls` block | required, `enabled: true` | Shared TLS layer: `server_name`, `certificate`, `insecure`, `utls`, `fragment`, `ech` |
| Dial Fields | — | — | As for any outbound: `detour`, `bind_interface`, `domain_resolver`, … |

The key names match the sing-box TrustTunnel schema already used by husi and the
clients built on it: a config exported from them is read without renaming
(`idle_timeout` is the one key added here; husi also accepts an empty `password`, this
feature does not).

### Mapping from the TrustTunnel export

The endpoint export (`trusttunnel_endpoint … -c`,
subscription, `tt://` link) maps to the keys above:

| TrustTunnel | sing-box |
|-------------|----------|
| `hostname`, `custom_sni` | `tls.server_name` (`custom_sni` if set) |
| `addresses[]` | `server` / `server_port` (one node per address) |
| `username`, `password` | `username`, `password` |
| `certificate` | `tls.certificate` (the deep link carries a DER chain, the TOML export PEM; sing-box takes PEM, the importer converts) |
| `skip_verification` | `tls.insecure` |
| `upstream_protocol` `http2` / `http3` | `quic: false` / `true` |
| `anti_dpi` | `tls.fragment` (see [Boundaries](#boundaries)) |
| client `tls_profile` | `tls.utls.fingerprint`, HTTP/2 only. Recommended default for H2 whatever the profile: `"utls": { "enabled": true, "fingerprint": "chrome" }`. With `quic: true` uTLS is unavailable (start error), H3 keeps quic-go's fingerprint |
| `client_random_prefix`, `client_random_auth_key` | none (see [Boundaries](#boundaries)) |
| `has_ipv6: false` | `domain_resolver: { strategy: "ipv4_only" }` on the node (the endpoint refuses IPv6 destinations) |
| `dns_upstreams`, `name` | outside the core — the client app's job |

### Inbound

```json
{
  "type": "trusttunnel",
  "tag": "tt-in",
  "listen": "::",
  "listen_port": 443,
  "users": [ { "username": "user", "password": "secret" } ],
  "network": "",
  "quic_congestion_control": "bbr",
  "tls": { "enabled": true, "certificate_path": "…", "key_path": "…" }
}
```

The inbound ([134](../../TASKS/134-TRUSTTUNNEL_INBOUND/SPEC.md)) serves what the official clients send: TCP `CONNECT`, `CONNECT _udp2` with
the protocol's frames, `CONNECT _check`, Basic auth with 407 + `proxy-authenticate` on
refusal. `network` selects the listeners: `tcp` — HTTP/2, `udp` — HTTP/3 (needs `with_quic`),
empty — both. Routing, access rules and
address filtering are sing-box's route rules, not endpoint settings. What the official
endpoint offers beyond the tunnel — rules by `client_random`, subscription, ping and
speed-test hosts, reverse proxy, ICMP, SOCKS5 forwarding — is out of the feature.

### Build

The tag `with_trusttunnel` is in `LX_TAGS` (desktop and router binaries) and in the Android AAR,
main and legacy. Without the tag `type: trusttunnel` is rejected when the config is read, with an
error that names the tag, and the rest of the core behaves like upstream. In the UI (Clash API `type`, libbox) the node is labelled
"TrustTunnel".

## Inputs

- The node config.
- Connections from the router: TCP streams and UDP sessions with a destination
  (domain or IP).
- Network change events from the interface monitor.

## Outputs

- On the wire: one HTTP/2 or HTTP/3 connection to the endpoint; inside it every TCP
  connection is a separate `CONNECT host:port` and every UDP session is a separate
  `CONNECT _udp2` carrying framed datagrams.
- Dial errors carry the server's answer: the status code and the `X-Warning` header
  (connect failed, host unreachable, timeout, DNS non-routable / loopback with the
  hostname) — in the error text, not a bare "EOF".
- The node identifies itself to the endpoint as `user-agent: <platform> <app>`
  (platform from the OS, `app` a fixed application string) and repeats the same string in
  every UDP frame; the originating process name is never sent. The endpoint logs the
  user agent and may pass it to its SOCKS5 upstream.
- Observability is the standard one for an outbound: `detourList`, URLTest, Clash API.

## Data flow

```
TCP connection ─► trusttunnel outbound
   │  CONNECT host:port, proxy-authorization: Basic, user-agent
   ▼
shared session to the endpoint (one per node; opened on the first request)
   │  HTTP/2: TLS via the shared layer (STD | uTLS), ALPN h2
   │  HTTP/3: QUIC v1, ALPN h3
   ▼
200 ─► the stream becomes a raw bidirectional byte channel
≠200 ─► dial error with the code and X-Warning

UDP session ─► resolve the destination domain (node dial fields / domain_resolver)
   ▼
CONNECT _udp2 ─► frames: length | src | dst | app name | payload
   ▼  reply frames: length | src | dst | payload

network change ─► the session is reset, the next requests open a new one
idle > idle_timeout ─► the session is closed locally (H3: no packets, H2: close_notify + FIN)
stale session (closed by the endpoint, NAT expired, device slept)
   ─► the dial that finds it rebuilds the session and repeats CONNECT once
```

## Rules and guarantees

- **TLS is mandatory.** `tls.enabled: false` is a start error. **SNI is mandatory**: with an
  IP literal in `server` and no `tls.server_name` the config is rejected at start, because
  the endpoint answers an unknown or missing SNI with a TLS drop and nothing else.
- **Credentials are mandatory.** An empty `username` or `password` is a start error. A
  refusal (407 or the endpoint's configured code) is a dial error and tears the session
  down, as the protocol requires; a GOAWAY with the protocol's "authentication required"
  code is reported as such.
- **The network is opened at start, not in the constructor.** The constructor only
  validates the config; the first connection to the server happens on the first request.
- **The server's answer is awaited before the dial returns.** A failed `CONNECT` is an
  error from `DialContext`, not a deferred error on the first read — otherwise groups
  (`urltest`, `failover`) cannot see the node fail.
- **UDP goes to IP addresses only.** The protocol carries a 16-byte address in the frame;
  the destination domain is resolved before the write via the node's dial fields. TCP
  domains, by contrast, go to the endpoint unresolved and are resolved there: the two
  networks may see different DNS answers, and a `domain_resolver` that is not itself
  detoured through the node resolves UDP destinations outside the tunnel.
- **HTTP/3 only with standard TLS.** A uTLS fingerprint with `quic: true` is a start
  error: the QUIC handshake is built on the STD config.
- **Idle does not wake the radio** ([ENERGY](../008-ENERGY/FEATURE.md)). No HTTP/2 PING,
  no QUIC keepalive, no timers while the node is idle, whatever the config. After
  `idle_timeout` the session is closed locally: over HTTP/3 without a packet, over HTTP/2
  with a TLS `close_notify` and a TCP FIN. `health_check` is off by default; when on, it is
  sent before a dial that follows silence, with a throttle, never on a schedule. The official client keeps its HTTP/3 session alive
  with a packet every 30 s; this feature does not.
- **The node replaces a stale session itself.** The endpoint closes a session
  after 10 min without a request, NAT drops idle TCP, the device sleeps. The dial that finds
  the session dead or stale rebuilds it and repeats the `CONNECT` once within the same
  deadline; `urltest` and `failover` never see a "dead node" that was only a dead session.
  Whether a silent session is dead is decided by a `_check` of its own (3 s), sent next to
  the `CONNECT`: a slow destination or a refused `CONNECT` never closes the session with
  the other connections on it.
- **A node holds one session.** The endpoint caps streams per session (1000 on HTTP/2 by
  default). The node does not open a second session to get around the cap; a dial above the
  cap waits for a free stream within its deadline.
- **A network change resets the session**, one being opened included, otherwise it hangs
  until the QUIC or TCP idle timeout; the endpoint has QUIC migration off by default.
- **The server does not admit to being a proxy.** The official endpoint answers any
  non-`CONNECT` request with 407 and `proxy-authenticate` by default, which tells an active
  prober that a proxy lives there (the operator can switch it to 403/404/405 or put a
  reverse proxy with a real site in front). Our inbound answers every non-`CONNECT` request
  and `CONNECT _icmp` with 404 and an empty body, without `proxy-authenticate`; 407 is sent
  only to a `CONNECT` with bad credentials. A probe sees an empty web server. The
  protocol leaves other signs on the wire: `CONNECT`
  streams carry TLS-in-TLS without padding, and a Go HTTP/2 or QUIC stack has its own
  fingerprint (SETTINGS, pseudo-header order, QUIC Initial); `tls.utls` covers the
  ClientHello of HTTP/2 only.

## Boundaries

- **The server is a tunnel endpoint, not the AdGuard product.** The inbound speaks the
  protocol and hands connections to the router; everything the official endpoint does
  around the tunnel (rules, subscription, ping, speed test, reverse proxy) stays with the
  official endpoint.
- **ICMP is not tunnelled.** The protocol supports `CONNECT _icmp` (echo only, without
  payload), but in the core that is a separate ICMP routing path; deferred until requested.
- **No `upstream_protocol: auto`.** The official client races H2 against H3; here there is
  one choice per node (`quic`), and "auto" is a `urltest` group of two nodes.
- **No `client_random` rules.** A server can admit only ClientHellos with a given prefix
  or key in `client_random`. Nodes with such rules are not served by this feature; the
  symptom is a TLS drop with no message, the same as a wrong SNI, so the only way to tell
  is the exported config. Supporting them needs control of `client_random` through the
  uTLS fork and is possible for HTTP/2 only (HTTP/3 runs on the standard TLS stack); the
  official client itself has it only on AdGuard-patched OpenSSL. A separate task when a
  real request appears.
- **`anti_dpi` is not a separate key.** In the official client it is a delay between the
  first byte of the ClientHello and the rest; the closest built-in equivalent is
  `tls.fragment`.
- **`tt://` links and TrustTunnel subscriptions are not parsed by the core.** Import is
  the job of the launcher and LxBox; the core receives ready JSON.
- **No multiplexing beyond one session.** All streams of a node go into one HTTP/2 or
  HTTP/3 connection; there is no pool and no rotation.
- **The fingerprint is Chrome-like only in part.** On H2 the ClientHello is uTLS Chrome with
  `tls.utls`, and the HTTP/2 SETTINGS values and connection window are Chrome's; the
  SETTINGS order, an extra `MAX_FRAME_SIZE`, the pseudo-header order and HEADERS without
  priority stay Go's (`x/net/http2` without a fork, [133](../../TASKS/133-TRUSTTUNNEL_OUTBOUND/SPEC.md) R13). H3 is quic-go
  throughout. The protocol has no padding, so TLS-in-TLS of proxied HTTPS stays visible.

## Tasks of the feature

| Task | What it did | Status |
|------|------|-------|
| [133 — TRUSTTUNNEL_OUTBOUND](../../TASKS/133-TRUSTTUNNEL_OUTBOUND/SPEC.md) | `trusttunnel` outbound: TCP + UDP over HTTP/2 and HTTP/3; the protocol core package (client half) | D |
| [134 — TRUSTTUNNEL_INBOUND](../../TASKS/134-TRUSTTUNNEL_INBOUND/SPEC.md) | `trusttunnel` inbound on the server half of the core package: Basic auth, TCP `CONNECT`, `_udp2` flows to the router, `_check`; HTTP/2 + HTTP/3 | D |
| [152 — TUNNEL_SESSION_INTERNAL_UNDERLAY](../../TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.md) | The session underlay is dialled as an internal connection (`dialer.NewSessionDialerLx`, upstream's `ContextForMultiplexSession` contract): a selector in `detour` drops it on every node switch, with or without `interrupt_exist_connections`; shared with `masque-client`, `hysteria2`, `tuic`. Its main feature is [HOTFIXES](../004-HOTFIXES/FEATURE.md) | D |

## Documentation

- [docs-lx/protocols-transports.md](../../../docs-lx/protocols-transports.md) — every key with its
  type, default and error text.
- [docs-lx/trusttunnel-protocols-explained.md](../../../docs-lx/trusttunnel-protocols-explained.md) —
  how the protocol works.

## Maintenance notes

- The protocol belongs to AdGuard; the specification is `TrustTunnel/TrustTunnel/PROTOCOL.md`.
  The wire format is checked against it and against the official client
  `TrustTunnel/TrustTunnelClient`, not against third-party implementations.
- The protocol package does not import `adapter`, `option` and `log`, and a review rejects such an
  import: without them the package can be moved into its own module and used by other clients.
  `common/tls` (`client_http2.go`) is the one import to replace in such a move.
- Tests: unit tests in the core package (client against the package's own server), stands in
  `lx-test/` against the official endpoint. Upstream-style `test/` suites are left to whoever
  submits the protocol upstream (owner 2026-10-15).
- The server compares the authorization byte for byte with standard base64 **with
  padding** of `user:pass`; any deviation in the encoding is a 407 with correct credentials.
- The magic `:authority` values (`_udp2`, `_check`, `_icmp`) are compared literally by the
  server, without a port. A TCP `CONNECT` without a port in the authority is an error.
- Endpoint defaults that shape the client: a session with no request for
  `client_listener_timeout_secs` (600) is closed; `max_concurrent_streams` 1000 per HTTP/2
  session; `allow_private_network_connections = false` refuses private destinations
  (a stand with local targets must enable it); QUIC active migration is off.
- The health-check numbers in `PROTOCOL.md` mean different things: 7 s is the response
  deadline, the throttle is the connection timeout (30 s), and the trigger is tunnel
  events, not a clock.
