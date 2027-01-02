# SPEC: 110 — MASQUE_ON_UPSTREAM_TRANSPORT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md) · [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md)

| Field | Value |
|------|----------|
| Type | R (refactor) — moving MASQUE from our own implementation to the upstream one with a thin layer for Cloudflare WARP |
| Status | I (implemented) — 2026-11-05, branch `lx-1.15`. WARP is set on `masque-client` with the short form `profile: cloudflare` or with upstream keys in full (§13); the short form expands into the upstream keys at load. The `lx.sniff_guard` and [SPEC 161](../161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) seams stay in the code. Not verified live: the short form, `on_demand` against the idle timer, battery, the config generator in LxBox and the launcher |
| Upstream snapshot | `upstream/testing` = `e85872e91` (`v1.15.0-alpha.9` + 2, 2026-09-28). The branch is re-pushed with force-push: the line numbers below are valid for this commit |
| Our code snapshot | `lx` = `1f08c056c` (`v1.14.2-lx.8`) |
| Sources | [107](../107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md) — the comparison and the defect register; [108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md) — three fixed hangs; [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md), [062](../062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-062), [074](../074-MASQUE_VHTTP_AUTO/SPEC.md) — our implementation |

What is in force: §13 (a WARP node), §14 (the receive queue), §15 (waiting for the tunnel) and [ALGORITHM.md](ALGORITHM.md) (sleep by idle time,
`lx.masque.idle_timeout`). The code is in `lx-1.15`: `option/masque_client_lx.go`, `protocol/masque/`
and `transport/masque/` (`*_lx.go`), `transport/http/*_lx.go`. §2–§11 are the design record of
2026-09-28, made before the code: "ours" there is the `masque` outbound of the 1.14 line, removed on
1.15, and the statements about WARP are assumptions of that date. §12 is the result of the first
pass, it closes most of them.

## Contents

- [1. State of decisions](#1-state-of-decisions)
- [2. Upstream logic](#2-upstream-logic)
  - [2.1 Assembly](#21-assembly)
  - [2.2 Lifecycle](#22-lifecycle)
  - [2.3 Opening the tunnel](#23-opening-the-tunnel)
  - [2.4 Session](#24-session)
  - [2.5 Packets](#25-packets)
  - [2.6 Stack](#26-stack)
- [3. Our logic](#3-our-logic)
  - [3.1 Assembly](#31-assembly)
  - [3.2 Lifecycle](#32-lifecycle)
  - [3.3 Opening the tunnel](#33-opening-the-tunnel)
  - [3.4 Session and packets](#34-session-and-packets)
- [4. Mapping](#4-mapping)
- [5. Configs](#5-configs)
  - [5.1 Ours, today](#51-ours-today)
  - [5.2 Upstream, your own server per the RFC](#52-upstream-your-own-server-per-the-rfc)
  - [5.3 Target for WARP (proposal)](#53-target-for-warp-proposal)
  - [5.4 Key mapping](#54-key-mapping)
- [6. Seams](#6-seams)
  - [S1. Protocol token](#s1-protocol-token)
  - [S2. Static address](#s2-static-address)
  - [S3. Plain CONNECT on HTTP/2](#s3-plain-connect-on-http2)
  - [S4. Fallback on silence after the QUIC handshake](#s4-fallback-on-silence-after-the-quic-handshake)
  - [S5. The 0x276 setting](#s5-the-0x276-setting)
  - [S6. Placement of the keys](#s6-placement-of-the-keys)
  - [Summary](#summary)
- [7. Features and bottlenecks](#7-features-and-bottlenecks)
  - [7.1 WARP features](#71-warp-features)
  - [7.2 Features of the upstream implementation](#72-features-of-the-upstream-implementation)
  - [7.3 Sleep: a timer against reference counting](#73-sleep-a-timer-against-reference-counting)
  - [7.4 Bottlenecks common to both](#74-bottlenecks-common-to-both)
  - [7.5 What changes for the user](#75-what-changes-for-the-user)
- [8. Test program and methodology](#8-test-program-and-methodology)
  - [8.1 Goal](#81-goal)
  - [8.2 Subjects](#82-subjects)
  - [8.3 Stands](#83-stands)
  - [8.4 Operability check](#84-operability-check)
  - [8.5 Stages](#85-stages)
  - [8.6 Criteria](#86-criteria)
  - [8.7 Order of recording results](#87-order-of-recording-results)
  - [8.8 What can be done before 1.15 is released](#88-what-can-be-done-before-115-is-released)
- [9. Order of work on resumption](#9-order-of-work-on-resumption)
- [10. Open questions](#10-open-questions)
- [11. Boundaries](#11-boundaries)
- [12. Results of the first pass (2026-11-05, `lx-1.15`)](#12-results-of-the-first-pass-2026-11-05-lx-115)
- [13. WARP: the short form and the upstream keys (`lx-1.15`)](#13-warp-the-short-form-and-the-upstream-keys-lx-115)
- [14. The HTTP/3 receive queue: `lx.masque.receive_queue`](#14-the-http3-receive-queue-lxmasquereceive_queue)
- [15. Waiting for the tunnel](#15-waiting-for-the-tunnel)

## 1. State of decisions

| Question | State |
|---|---|
| Does the upstream `masque-client` replace our outbound | No: it does not work with WARP out of the box |
| Keep our own transport implementation | No. We take the upstream transport, stack, lifecycle and TLS |
| Keep our own `masque` type and our own config keys | Not required. The owner's decision 2026-09-28: the config mapping in LxBox and the launcher changes easily, key compatibility is not a constraint |
| What stays ours | For WARP, the short form only: three keys that expand into upstream `masque-client` keys before the start, with no seams in the transport (§13). The seams of §6 and §12 describe the state before 2026-12-13 |
| How many keys we add | Three: `profile`, `private_key`, `public_key` (§13). `address` is an upstream key |
| When | Done on `lx-1.15` from 2026-11-05; the 1.14 line keeps the `masque` outbound |

## 2. Upstream logic

The type is the endpoint `masque-client` (and the paired `masque-server`). One endpoint holds one tunnel.

### 2.1 Assembly

`protocol/masque/client.go`, `NewClientEndpoint`:

1. HTTP version choice: `version` 0 means 3; in a build without QUIC the default quietly becomes 2.
2. Default keepalive is 10 s. QUIC `InitialPacketSize` = `mtu + 51`, that is 1331 at the upstream default `mtu` 1280 and 1351 at 1300, the default of `profile: cloudflare` (§13).
3. A dialer with `ResolverOnDetour`; `authority` is taken from the `Host` header, otherwise from the server address
   (port 443 is omitted).
4. The shared HTTP client `transport/http` with the `tls` block as is.
5. The tunnel client `transport/masque.Client` and the device description `transport/device`.

### 2.2 Lifecycle

| Event | What happens | Where |
|---|---|---|
| `Start`, Initialize stage | The device is created (internal stack or system TUN). There is one for the endpoint's whole life | `protocol/masque/client.go`, `Start` |
| `Start`, PostStart stage | The background connection loop starts | `transport/masque/client.go`, `loop` |
| Loop | `connect()` → session → on completion a pause with backoff 1 s → 1 min; after a successful session the backoff resets | `loop`, `connect` |
| Network change | `InterfaceUpdated` → `RestartSession`: the current session is canceled, the HTTP client's connections are reset | `protocol/masque/client.go:214` |
| `on_demand` | The endpoint is not counted as used by itself. Reference counting puts it to sleep (`Suspend`) when routing does not reference it or the device is paused, and wakes it on the first dial or packet (`Resume`) | `route/reference.go:173-181`, `:254-265` |
| Dial with a tunnel that is not ready | Without `on_demand` — an immediate `endpoint is not ready yet` error. With `on_demand` — a wake-up and a wait for readiness up to `C.TCPTimeout` | `waitReady` |

Open connections survive a tunnel reconnect if the address did not change: the stack is not
recreated.

### 2.3 Opening the tunnel

`connect()` calls `httpClient.OpenTunnel(ctx, upgradeToken, path)` with the timeout `C.TCPTimeout`.
The order of attempts is in `transport/http/tunnel_client.go`, `openTunnel`:

| Step | Entry condition | Request | What counts as a reason to go on |
|---|---|---|---|
| HTTP/3 | h3 is built in and not marked broken | Extended CONNECT, `:protocol` = token, `Capsule-Protocol: ?1` | Only `ErrHTTP3Unavailable`: a UDP socket, QUIC handshake or stream open failure |
| HTTP/2 | there is TLS, h2 is not marked unsupported | CONNECT with the `:protocol` header | Only the server's lack of `SETTINGS_ENABLE_CONNECT_PROTOCOL` |
| HTTP/1.1 | always last | `GET` with `Connection: Upgrade`, `Upgrade: <token>` | — |

Marks:

- After a failure h3 is marked broken for 5 s, then the period doubles up to 5 min. It is reset on success
  and on `ResetConnections` (network change).
- "h2 without Extended CONNECT" is a sticky flag until `ResetConnections`.
- `disable_version_fallback` forbids all transitions.
- The response is accepted only with code 200 (h3, h2) or 101 (h1).
- Reading the response on h3 is bound to the context (`context.AfterFunc` with `CancelRead`/`CancelWrite`).

### 2.4 Session

`transport/masque/client.go`, `connect`, and `session.go`:

1. The client sends `ADDRESS_REQUEST`: any IPv4 (`0.0.0.0/32`, id 1) and any IPv6 (`::/128`, id 2).
2. If `advertise_routes` is set, it sends `ROUTE_ADVERTISEMENT`.
3. Two read loops: datagrams (if the stream supports them) and capsules.
4. `ADDRESS_ASSIGN` → the address is applied to the device, the device starts, the session becomes
   ready, and `assigned <addresses>` goes to the log.
5. `ROUTE_ADVERTISEMENT` from the server → a route list; packets outside it get ICMP no-route.
6. `ADDRESS_REQUEST` from the server → a refusal (an assignment with an unspecified address).
7. Unknown capsule types are skipped.

Readiness comes only after step 4. Before it outgoing packets are dropped silently.

### 2.5 Packets

| Direction | Path |
|---|---|
| From the stack to the tunnel | Check the destination against the routes → for forwarded packets decrease the hop limit → a QUIC datagram. If the datagram does not fit: ICMP Packet Too Big with the actual limit; a limit below 1280 tears the session down. If the stream does not support datagrams — a DATAGRAM capsule in the stream |
| From the tunnel to the stack | Check the destination against our own addresses and the advertised routes; a foreign destination → ICMP no-route back into the tunnel |

On h2 and h1 there are no datagrams, packets go as capsules inside the TCP stream.

### 2.6 Stack

`transport/device`: the `sing-tun` own TCP/IP stack or a system TUN (`system: true`,
`name`). TCP, UDP and ICMP. UDP NAT settings (`udp_mapping`, `udp_filtering`, `udp_nat_max`,
`udp_timeout`). The endpoint is bidirectional: connections that arrived from the tunnel are handed to the router.
gVisor is not used in 1.15.

## 3. Our logic

The type is the outbound `masque`. Implementation: `protocol/masque/outbound.go`, `transport/masque/`.

### 3.1 Assembly

1. The profile (`cloudflare` by default, `standard`) sets the protocol token, the header for h2,
   the URI and SNI defaults, pinning.
2. TLS: a self-signed client certificate for 24 hours is generated from `private_key` at
   every start; endpoint authenticity is a comparison of its ECDSA key with `public_key`, the chain is not
   verified; the default SNI is `www.cloudflare.com`.
3. For h2 TLS goes through the shared `common/tls` layer — hence ClientHello fragmentation, including the
   automatic one when dialing through a `detour`.
4. QUIC: `InitialPacketSize` 1242, keepalive 30 s, datagrams enabled. The obsolete
   setting `SETTINGS_H3_DATAGRAM_00` (0x276) is advertised.
5. `UDPFragmentDefault = true`: the outer socket is allowed to fragment ([028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md)).

### 3.2 Lifecycle

| Event | What happens |
|---|---|
| Core start | Nothing: the tunnel is lazy |
| First dial | Under the assembly mutex a gVisor stack (on the 1.15 line `transport/device`, SPEC 021 §Stack) is created, the tunnel is opened, two packet pumps start and, if `idle_timeout` is set, an idle watchdog |
| Idle longer than `idle_timeout` | The tunnel, stack and pumps are torn down; the next dial assembles again |
| Tunnel death | Everything is torn down, including the stack: open connections break. The cause is logged once |
| Network change | Not handled. h3 notices it by the QUIC idle timeout, h2 by TCP keepalive |
| Retries | There is no background reconnect and no backoff: every attempt is a consequence of someone's dial |

### 3.3 Opening the tunnel

| `vhttp` | Behavior |
|---|---|
| `h3` | QUIC → wait for SETTINGS → Extended CONNECT with `:protocol` = `cf-connect-ip` → a 2xx response → announce the default route |
| `h2` | TCP + TLS → HTTP/2 by hand on `Framer`: preamble, SETTINGS, a plain CONNECT (`:method`, `:authority`) with the headers `cf-connect-proto: cf-connect-ip`, `pq-enabled: false`, `capsule-protocol: ?1`, an empty `user-agent` |
| `auto` (default) | h3 in a separate goroutine; after 3 s from the opened UDP socket, or on an early error — h2. The winner is remembered. A failure of the remembered h2 resets the memory and tries h3 in the same attempt ([108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md)) |

Difference from upstream: the reason to leave h3 is any outcome, including server silence after a
successful QUIC handshake.

### 3.4 Session and packets

- The tunnel address comes from the config (`ip`, `ipv6`). `ADDRESS_ASSIGN` is parsed and saved, but not applied
  to the stack. We do not send `ADDRESS_REQUEST`.
- `ADDRESS_REQUEST` from the server and an unknown capsule type abort the stream.
- We send `ROUTE_ADVERTISEMENT` for all of IPv4 and IPv6.
- ICMP: only Packet Too Big with a fixed 1280. TTL ≤ 1 is dropped with no reply.
- Only TCP and UDP (`network_list`); ICMP does not go through the tunnel.

## 4. Mapping

The detailed table by axis is [107 §5](../107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md). Here is what
determines the move.

| | Ours | Upstream |
|---|---|---|
| Role in the config | outbound | endpoint |
| Tunnel bring-up | on the first dial | at start, in the background; with `on_demand` — on use |
| Tunnel address | from the config | from the server, by capsule |
| h3 failure | any outcome within 3 s | only before CONNECT is sent, 5 s (quic-go default) |
| Version memory | until the remembered one fails | a "broken" mark with a growing period |
| HTTP/1.1 | no | yes |
| HTTP/2 | by hand on `Framer`, plain CONNECT | the standard client, Extended CONNECT |
| Stack | gVisor (on the 1.15 line `transport/device`, the `sing-tun` stack) | the `sing-tun` stack or a system TUN |
| ICMP | no | yes |
| Sleep | idle timer | reference counting and device pause |
| Response code | 2xx | strictly 200 |
| Keepalive | 30 s | 10 s |
| `InitialPacketSize` | 1242 | `mtu + 51` |

## 5. Configs

### 5.1 Ours, today

```jsonc
{
  "outbounds": [
    {
      "type": "masque",
      "tag": "warp",
      "server": "162.159.198.2",
      "server_port": 443,
      "profile": "cloudflare",              // default
      "vhttp": "auto",                      // default: h3, then h2
      "tls": { "server_name": "www.cloudflare.com" },
      "private_key": "<base64 DER EC private key>",
      "public_key":  "<base64 DER PKIX public key>",
      "ip":   "172.16.0.2/32",
      "ipv6": "2606:4700:110:8a1b::2/128",
      "mtu": 1280,
      "idle_timeout": "5m",                 // off by default
      "keep_alive_period": "30s",
      "network_list": ["tcp", "udp"]
    }
  ]
}
```

### 5.2 Upstream, your own server per the RFC

Client:

```jsonc
{
  "endpoints": [
    {
      "type": "masque-client",
      "tag": "my-masque",
      "server": "vpn.example.com",
      "server_port": 443,
      "username": "user",
      "password": "secret",
      "version": 3,                          // default; fallback to 2 and 1 is allowed
      "tls": { "enabled": true, "server_name": "vpn.example.com" },
      "mtu": 1280,
      "on_demand": true
    }
  ]
}
```

Server:

```jsonc
{
  "endpoints": [
    {
      "type": "masque-server",
      "tag": "masque-in",
      "listen": "::",
      "listen_port": 443,
      "version": [3, 2, 1],
      "users": [{ "username": "user", "password": "secret" }],
      "tls": { "enabled": true, "server_name": "vpn.example.com", "certificate_path": "…", "key_path": "…" },
      "address": ["10.90.0.1/24", "fd90::1/64"],
      "advertise_routes": ["0.0.0.0/0", "::/0"]
    }
  ]
}
```

The default path is `/.well-known/masque/ip/{target}/{ipproto}/`; the client substitutes `*` for
both variables.

### 5.3 Target for WARP (proposal)

```jsonc
{
  "endpoints": [
    {
      "type": "masque-client",
      "tag": "warp",
      "server": "162.159.198.2",
      "server_port": 443,
      "profile": "cloudflare",                                   // our key, seam S1 + S3
      "address": ["172.16.0.2/32", "2606:4700:110:8a1b::2/128"],  // our key, seam S2
      "path": "/",
      "headers": { "Host": "cloudflareaccess.com" },
      "tls": {
        "enabled": true,
        "server_name": "www.cloudflare.com",
        "client_certificate": ["-----BEGIN CERTIFICATE-----", "…"],
        "client_key": ["-----BEGIN EC PRIVATE KEY-----", "…"],
        "certificate_public_key_sha256": ["<base64 sha256 of the DER of our public_key>"]
      },
      "initial_packet_size": 1242,
      "keep_alive_period": "30s",
      "mtu": 1280,
      "on_demand": true
    }
  ]
}
```

The certificate and the fingerprint are prepared by the app:

```bash
# a self-signed client certificate from the registration key
openssl req -x509 -new -key warp-client.pem -subj "/" -days 1 -out warp-client.crt
# the endpoint key fingerprint for certificate_public_key_sha256
base64 -d <<< "$PUBLIC_KEY" | openssl dgst -sha256 -binary | base64
```

### 5.4 Key mapping

| Our key | Target | Note |
|---|---|---|
| `type: masque` in `outbounds` | `type: masque-client` in `endpoints` | Groups reference it by tag as before |
| `profile` | `profile` | A new key on top of upstream; the default becomes `standard` |
| `vhttp: auto` | `version: 3` | Fallback is on by default |
| `vhttp: h3` | `version: 3`, `disable_version_fallback: true` | |
| `vhttp: h2` | `version: 2` | Check that after an h2 failure the client does not go to h1 |
| `uri` | `path` + `headers.Host` | |
| `private_key` | `tls.client_certificate`, `tls.client_key` | The app issues the certificate |
| `public_key` | `tls.certificate_public_key_sha256` | |
| `tls.server_name` and the rest of `tls` | the same | |
| `ip`, `ipv6` | `address` | A new key, if P1 shows it is needed |
| `mtu` | `mtu` | |
| `idle_timeout`, `lx.masque.idle_timeout` | `on_demand` | A different mechanism, see §7.3 |
| `keep_alive_period` | `keep_alive_period` | Upstream default is 10 s against our 30 s |
| `network_list` | — | No such key; the same is done with routing rules |
| `sni`, `skip_cert_verify`, `fragment*`, `network` | — | Aliases of the old schema ([062](../062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-062)) go away |
| `udp_fragment`, `detour` and the other dial fields | the same | |

## 6. Seams

A seam is a place where our change enters an upstream file. The size is an estimate from reading the code.

### S1. Protocol token

| | |
|---|---|
| What | WARP expects `:protocol = cf-connect-ip`, per the RFC it is `connect-ip` |
| Where | The `upgradeToken` constant in `transport/masque/session.go:17`, its only use is `transport/masque/client.go:166` |
| Change | A token field in `ClientOptions`, substitution at line 166. The lower layer `transport/http` already takes the token as a parameter |
| Size | 6–10 lines |
| Server side | Not touched: `protocol/masque/server.go` registers the tunnel under the key `connect-ip` |
| Risk | Low |

### S2. Static address

| | |
|---|---|
| What | The WARP address is issued at device registration, not by a capsule |
| Where | `transport/masque/client.go`: sending `ADDRESS_REQUEST` in `connect` (lines 185–188), readiness in `handleAddressAssign` and `updateConfiguration` |
| Change | If `address` is set: do not send `ADDRESS_REQUEST`, call `updateConfiguration` at once with the addresses from the config; log an incoming `ADDRESS_ASSIGN` with a different address as a warning and do not apply it |
| Size | 15–25 lines |
| Risk | Medium: it is unknown what WARP does in response to `ADDRESS_REQUEST` and whether it sends `ADDRESS_ASSIGN` on its own |
| May not be needed | If P1 shows that WARP sends `ADDRESS_ASSIGN` with the registration address |

### S3. Plain CONNECT on HTTP/2

| | |
|---|---|
| What | On h2 WARP expects a plain CONNECT without `:protocol`, `:scheme`, `:path`; the tunnel type is passed in the `cf-connect-proto` header. It does not advertise `SETTINGS_ENABLE_CONNECT_PROTOCOL` |
| Where | `transport/http/tunnel_client.go`, `openTunnelHTTP2` (the `:protocol` header is always set); `transport/http/client_h2.go`, `roundTripHTTP2` |
| Change | A "tunnel with a plain CONNECT" branch: the request shape already exists in `connectHTTP2`, on top of it the `Capsule-Protocol` header and the profile headers |
| Size | 10–20 lines |
| Risk | Medium: the file is shared with the HTTP proxy, upstream edits it actively. The standard `x/net/http2` client may refuse to run a plain CONNECT as a bidirectional stream — our implementation runs h2 by hand for this reason |
| Without the seam | The client gets a refusal on h2 and goes to h1, where WARP does not bring the tunnel up; the log shows the h1 error, not the cause |

### S4. Fallback on silence after the QUIC handshake

| | |
|---|---|
| What | The endpoint completes the QUIC handshake and does not answer CONNECT. Our field case: an SNI block and a proxy hop that passes only TCP |
| Where | `transport/http/client_h3.go`, `openStream`: an error after the request is sent is wrapped in `HTTP/3 CONNECT`, not in `ErrHTTP3Unavailable`; `tunnel_client.go`, `openTunnel` |
| Change | Count the expiry of the response wait as a reason to go to h2; the period is 3 s, as now |
| Size | 10–30 lines |
| Risk | Medium: changes the behavior of the shared client. Limit it to the tunnel path, do not touch the HTTP proxy |
| Without the seam | The loop repeats h3 with backoff up to 1 min and does not go to h2 |

### S5. The 0x276 setting

| | |
|---|---|
| What | Our client advertises the obsolete `SETTINGS_H3_DATAGRAM_00`. The code says WARP expects it; there is no check of this claim |
| Where | `transport/http/client_h3.go:72`, creation of `http3.Transport` |
| Change | `AdditionalSettings` with the `cloudflare` profile |
| Size | 1–3 lines |
| May not be needed | P1 decides |

### S6. Placement of the keys

Both new keys land in `_MASQUEClientEndpointOptions` (`option/masque.go`, an upstream file).
The fields are moved into a separate struct in `option/masque_lx.go` and embedded with one line —
the change in someone else's file stays a one-liner and gives an explicit conflict on a concurrent change.

### Summary

| Seam | Upstream file | Required | Size, lines |
|---|---|---|---|
| S1 token | `transport/masque/client.go`, `session.go` | yes | 6–10 |
| S2 address | `transport/masque/client.go` | P1 decides | 15–25 |
| S3 CONNECT on h2 | `transport/http/tunnel_client.go`, `client_h2.go` | yes | 10–20 |
| S4 fallback | `transport/http/client_h3.go`, `tunnel_client.go` | yes | 10–30 |
| S5 0x276 | `transport/http/client_h3.go` | P1 decides | 1–3 |
| S6 keys | `option/masque.go` | yes | 1 |

In total 43–89 lines in five upstream files against ~4.5 thousand lines of our own implementation today.

## 7. Features and bottlenecks

### 7.1 WARP features

| Feature | Consequence |
|---|---|
| It does not advertise Extended CONNECT support on either h3 or h2 | On h3 upstream does not check this; on h2 the standard client refuses — seam S3 |
| Its own token `cf-connect-ip` | Seam S1 |
| The address is issued at registration | Seam S2 |
| Authenticity is by the endpoint key, the name in the certificate does not match the SNI | `certificate_public_key_sha256` skips the chain check — expressible in config |
| The client certificate is self-signed from the registration key | The `masque` outbound issues it for 24 hours at every start; the short form of `masque-client` issues it for 10 years at load (§13). WARP accepts the long-lived one: the NanoPi run of 2026-12-20, h3 and h2 |
| The endpoint name in the SNI is cut by DPI | The SNI is set by the app; there will be no default in the core any more |
| The request URI is `https://cloudflareaccess.com` with no path | In upstream the path must start with `/`. Which `:path` we send with an empty path and whether it matters to WARP is not checked |
| From some egress addresses QUIC is ignored without a refusal | Seam S4 |
| There is no tunnel on HTTP/1.1: `GET` with `Upgrade` gets `404 Not Found`, `CONNECT` gets `400 Bad Request` (16 request forms, §12) | The short form does not accept `version: 1` (§13). With the version not set the upstream order h3 → h2 → h1 stays: the client reaches h1 if the server negotiates `http/1.1` on TLS, and there WARP answers `404` |

### 7.2 Features of the upstream implementation

| Feature | Consequence |
|---|---|
| Without `ADDRESS_ASSIGN` the session is alive but not ready; nothing about this in the log | A failure looks like a dial timeout. When testing, look at the `assigned` line |
| The response code is strictly 200 | If WARP answers with another 2xx, one more seam is needed |
| The h2 error about Extended CONNECT is recognized by text (`extended connect not supported`) | Fragile: a text change in `x/net` will silently turn off the fallback to h1 |
| The "h2 without Extended CONNECT" flag is sticky until a network change | After one h2 failure h2 is not tried |
| `InitialPacketSize` = `mtu + 51` | On paths with a small MTU the first QUIC packet may not get through. Set `initial_packet_size` explicitly |
| `on_demand` + dial: wait for readiness up to `C.TCPTimeout` | The first request after sleep pays for the full tunnel bring-up, as ours does |
| Without `on_demand` the tunnel comes up at core start | N WARP nodes in a group — N live tunnels and N keepalives every 10 s |
| `DialEarly` under the client mutex | Dropping connections on a network change waits for the handshake to finish |
| Writing the first capsules before the cancellation is registered | A blocked write is interrupted by neither sleep nor a session restart |
| The source of incoming packets is not checked | The same as ours |

### 7.3 Sleep: a timer against reference counting

| | `idle_timeout` (ours) | `on_demand` (upstream) |
|---|---|---|
| Reason to sleep | no traffic for longer than the period | routing does not reference the node, or the device is paused |
| The node is selected in a group, no traffic | sleeps | does not sleep |
| The node is not selected | sleeps on the timer | sleeps at once |
| Device pause | not taken into account | puts to sleep |

For a lone WARP as the default node `on_demand` will never put the tunnel to sleep, except on a device
pause. That is why the 1.15 line has the idle timer again, as a separate layer on top of `Suspend`/`Resume`: the key
`lx.masque.idle_timeout`, off by default, the rules are in [ALGORITHM.md](ALGORITHM.md) (approved by the owner on
2026-12-19), the code is `protocol/masque/idle_lx.go`. The battery difference has not been measured (stage P7).

### 7.4 Bottlenecks common to both

- **TCP inside TCP on h2 and h1.** Loss of one segment delays all tunnel packets; two
  retransmission mechanisms get in each other's way. h2 is a fallback path, not the main one.
- **Fragmentation of the outer UDP.** Since lx.8 on Linux and Android `UDPFragmentDefault` clears DF explicitly.
  For `masque` over h3 it was left in place, although QUIC is designed for DF. After the move decide again: upstream
  removed the flag for its own QUIC protocols.
- **Cold first dial.** QUIC handshake, CONNECT, stack: a short `urltest` timeout marks
  a fresh node dead on the first probe.
- **A TCP-only hop in `detour`.** h3 does not get through it and gives no refusal. Without S4 the node will not come up.

### 7.5 What changes for the user

- The node moves from `outbounds` to `endpoints`.
- Hand-written configs (routers with `lxd`) are not regenerated by the apps. Either one
  release with an alias for the old type and a warning, or a migration table in the notes is needed.
- ICMP starts to go through the tunnel.
- Connections survive a tunnel reconnect.

## 8. Test program and methodology

### 8.1 Goal

To establish whether the upstream client brings the tunnel up to WARP, which seams are needed for that, and whether
the result is no worse than our implementation in operability, stability and energy use.

### 8.2 Subjects

| Label | What it is |
|---|---|
| O | Our core `v1.14.2-lx.8`, the `masque` outbound |
| U0 | The upstream core from `upstream/testing` with no changes |
| U1…U5 | U0 with the seams applied one at a time, in the order S1, S2, S3, S4, S5 |
| T | The target build: the `lx` branch on top of 1.15 with all the needed seams |

### 8.3 Stands

| Stand | Composition | What for |
|---|---|---|
| ST1 | A Mac, direct network egress. A separate directory with `upstream/testing` (a plain `git worktree`, fork submodules are not needed for it), built with `with_quic`. Config: a `mixed` inbound → the WARP node. Keys and addresses of a real registration | P1–P5 |
| ST2 | ST1 plus `tcpdump` on the external interface and `SSLKEYLOGFILE` to decrypt QUIC and TLS in Wireshark | Capturing the wire |
| ST3 | ST1 with the node's `detour` through an HTTP proxy (a TCP-only hop) | S4 |
| ST4 | An Android device, LxBox with the AAR from build T | P6, P7 |
| ST5 | A pair of U0: `masque-server` and `masque-client` on loopback | Control: the seams do not break operation per the RFC |

Stand limitations known from past work:

- The launcher on the Mac takes the default route into its `utun` — turn it off for the duration of the tests or
  bind the test traffic to the physical interface.
- The Android emulator does not reproduce network defects of a vendor kernel: ST4 is a real device only.
- A synthetic server does not reproduce WARP behavior: the conclusion "works with WARP" is drawn only
  on live WARP.
- One registration key on two simultaneously running clients gives "handshake is there, no
  data". Run O and U one after another or on different registrations.

### 8.4 Operability check

The same for all stages:

```bash
curl -s -x socks5h://127.0.0.1:12345 https://www.cloudflare.com/cdn-cgi/trace
```

A sign of success is `warp=on` and a Cloudflare address in `ip=`. Additionally: UDP through the tunnel
(a DNS query to 1.1.1.1 through SOCKS5 UDP), a 100 MB file download without a break.

### 8.5 Stages

| Stage | What we do | What we record | What further work depends on |
|---|---|---|---|
| **P0. Wire reference** | O on ST2, bring the tunnel up over h3 and over h2 | The decrypted exchange: request headers, response code, the server's SETTINGS, which capsules and in what order WARP sends, the size of the first packet | Gives the sample that the U builds are compared with |
| **P1. Upstream unchanged** | U0 on ST2, config 5.3 without `profile` and `address` | Whether CONNECT got through, the response code, whether `ADDRESS_ASSIGN` arrived and with what address, the reaction to `ADDRESS_REQUEST`, the `assigned` line in the log | Whether S2 and S5 are needed; whether a seam for the response code is needed |
| **P2. Seams one by one** | U1…U5 on ST1, h3 | After which seam `warp=on` appears | The minimal set of seams for h3 |
| **P3. HTTP/2** | `version: 2`, with S3 and without | The request shape on the wire against the P0 reference; whether the client goes to h1; whether the standard client holds a bidirectional stream on a plain CONNECT | Whether S3 is feasible on the standard client or h2 will have to be run by hand |
| **P4. Fallback** | ST3, `version: 3`, with S4 and without | Time from dial to `warp=on`; what is in the log; the return to h3 after the hop is removed | The wait period in S4 |
| **P5. Lifecycle** | A network break for 30 s; Wi-Fi ↔ mobile switch; idle for 10 min; core shutdown with a live tunnel | Whether connections survive a reconnect; recovery time; `Close` time; goroutine leaks (`pprof`) | Comparison with O in the same scenarios |
| **P6. Device** | ST4: an hour of work, pause and wake-up, nesting WG and AWG on top of the WARP node, a WARP node in a `urltest` group | `warp=on` after each event; the nested tunnel's traffic; behavior in the group | Readiness for release |
| **P7. Energy and memory** | ST4, a night of idle and an hour of load, O against T, `on_demand` on and off | Battery use, RSS, the number of wake-ups | Whether to bring back the idle timer |
| **P8. RFC control** | ST5 before and after the seams | The upstream tests `test/masque_test.go`; the tunnel over h3, h2, h1 | The seams do not change behavior without `profile` |
| **P9. Config migration** | The old config 5.1 on build T | The text of the error or warning; the migration table | An alias or notes |

### 8.6 Criteria

| Criterion | Threshold |
|---|---|
| Tunnel bring-up to WARP over h3 | `warp=on` in 10 runs out of 10 |
| Bring-up over h2 | `warp=on` in 10 of 10 with `version: 2` |
| Fallback through a TCP-only hop | `warp=on` no later than 5 s from the first dial |
| Recovery after a network change | no later than 10 s, open connections alive |
| Core shutdown with a stuck path | `Close` no longer than 5 s |
| Leaks | the number of goroutines after 50 bring-up and sleep cycles equals the initial one |
| Nested WG or AWG on top of WARP | traffic flows, a 100 MB download without a break |
| Energy | T is no worse than O by more than 10 % over a night of idle |
| RFC control | the upstream tests are green on the build with seams |

### 8.7 Order of recording results

The results of each stage go in `TEST_RESULTS.md` of this task: date, commits of O and U, the config without
keys, the command, the output, the conclusion for the stage. Wire dumps are not put in the repository: they contain the session
keys and the registration addresses. A negative result is recorded as thoroughly as a
positive one.

### 8.8 What can be done before 1.15 is released

P0 and P1. They need no change of ours in upstream code and show
whether we add one key or two and whether there is a mismatch that cannot be seen from the code. The result does not
go stale from a re-push of `testing` as long as upstream has not changed the capsule exchange.

## 9. Order of work on resumption

1. Repeat P0 and P1 on current upstream.
2. Moving the `lx` base to 1.15 is a separate sync task. In it also: removing gVisor, moving the AWG and
   WG sleep seams onto `transport/device`.
3. Seams S1…S6 as separate commits, each with a test; stages P2…P5 and P8.
4. Delete `protocol/masque/outbound.go`, `transport/masque/{masque,client_h2,profile,request}.go`,
   `transport/masque/connectip/` and their tests. Move into the new layer the tests that describe
   behavior rather than implementation: fallback, cancellation, return to h3.
5. Config mapping in LxBox and the launcher; the migration table; the decision on an alias for the old type.
6. P6, P7, P9 on a device. Release.

## 10. Open questions

| # | Question | How it is closed |
|---|---|---|
| 1 | Does WARP send `ADDRESS_ASSIGN` and what address is in it | P0, P1 |
| 2 | How WARP answers `ADDRESS_REQUEST` | P1 |
| 3 | Does WARP accept a long-lived client certificate | P1 with a one-year certificate |
| 4 | Is the 0x276 setting needed | P2, seam S5 separately |
| 5 | What response code WARP has: 200 or another 2xx | P0 |
| 6 | Do `:path` and an empty `User-Agent` matter to WARP | P0 against P1 |
| 7 | Does the standard `x/net/http2` client run a plain CONNECT as a bidirectional stream | P3 |
| 8 | Does `InitialPacketSize` 1331 pass where 1242 passes | P1 on a mobile network |
| 9 | Is the automatic ClientHello fragmentation kept under `detour` | P3 on ST3 |
| 10 | Does `on_demand` lose to the idle timer on battery | P7 |
| 11 | Is an alias for the old `masque` type needed for one release | The owner's decision after P9 |

## 11. Boundaries

- The server side (`masque-server`) is taken from upstream with no seams; a WARP profile is not needed on the server.
- Defects of the upstream implementation that do not hinder WARP (U1, U2, U5 from [107](../107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md)) are not fixed: contributing to upstream
  is impossible, and keeping changes for them costs more than the defects.
- The open defects of our implementation ([107 §6](../107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md), except those fixed in [108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md)) are not fixed: they go away together
  with the code.
- Upstream's CONNECT-UDP and HTTP proxy are not part of this task.

## 12. Results of the first pass (2026-11-05, `lx-1.15`)

> This section is the record of the first pass. The seams of the `cloudflare` profile it lists
> (among them S8, the HTTP/1.1 ban at run time with `ErrTunnelHTTP1Refused`) left the code when
> upstream `v1.15.0-beta.1` brought keys for everything WARP needs. The current state is §13: of S8
> only the load error of the short form with `version: 1` remains. The idle timer, absent in this
> pass, is there since 2026-12-19 ([ALGORITHM.md](ALGORITHM.md)).

Stand: NanoPi (OpenWrt 25.12, arm64), core `lx-1.15`, a new WARP registration (MASQUE), check
`curl -x socks5h://… https://www.cloudflare.com/cdn-cgi/trace`.

| Experiment | Config | Result | Conclusion |
|---|---|---|---|
| P1 | `masque-client` without `profile`, h3 | `403 Forbidden` on CONNECT | WARP rejects the `connect-ip` token — S1 is mandatory |
| P2 | `profile: cloudflare` + `address`, h3 | `warp=on`; 20 MB in 2.0 s | h3 works; `:path` `/`, the absence of an empty User-Agent and `InitialPacketSize` 1331 do not bother WARP |
| P3 | the same, h2 | before seam S7: the tunnel is open, packets do not flow; after: `warp=on`, 20 MB in 2.1 s | on h2 WARP puts a bare IP packet without a context ID into the DATAGRAM capsule |
| P4 | `profile: cloudflare` without `address`, h3 | "endpoint is not ready yet" | WARP does not send `ADDRESS_ASSIGN` — S2 is mandatory |
| h1 | `profile: cloudflare` + `address`, `version: 1` (before seam S8) | `404 Not Found` on `GET` with `Upgrade: cf-connect-ip` | WARP has no CONNECT-IP form on HTTP/1.1; the enumeration of forms is below |
| — | WG and AWG (jc/jmin/jmax) endpoint with `detour` to `masque-client` | `warp=on`, 20 MB in 2.2 s, 5 MB download | a nested tunnel on top of the new transport and stack works |

Closed questions of §10: 1 and 2 (WARP does not send `ADDRESS_ASSIGN`; it does not answer `ADDRESS_REQUEST` — without
`address` readiness never comes), 3 (a long-lived self-signed client certificate, 365 days,
is accepted), 5 (response code 200), 6 (`:path` and User-Agent do not matter), 7 (the standard
`x/net/http2` client runs a plain CONNECT bidirectionally), 8 (1331 passes on the stand).
Open: 4 (is the 0x276 setting needed — it is set, not measured separately), 9, 10, 11.

What is implemented against the §6 plan:

| Seam | State | Where |
|---|---|---|
| S1 token | done | `transport/masque/client_lx.go` `tunnelProtocol`, one line in `client.go` |
| S2 static address | done, the key `address` | `client_lx.go` `requestOrApplyAddress`, `ignoreAddressAssign`; two lines in `client.go` |
| S3 plain CONNECT on h2 | done | `transport/http/tunnel_lx.go` `tunnelHeadersHTTP2`; one line in `tunnel_client.go` |
| S4 fallback on silence | done, budget 3 s; checked by a unit test, not reproduced live | `tunnel_lx.go` `openTunnelHTTP3`; one line in `tunnel_client.go` |
| S5 the 0x276 setting | done | one line in `client_h3.go` |
| S6 keys | done: `profile`, `address` | `option/masque_lx.go`, one line in `option/masque.go` |
| S7 raw capsules on the stream (not in the plan) | done | `client_lx.go` `prependContextID`/`readContextID`; three lines in `session.go`, one in `client.go` |
| S8 HTTP/1.1 ban (not in the plan) | done | `tunnel_lx.go` `NoHTTP1`, `ErrTunnelHTTP1Refused`; a block in `openTunnelHTTP1AndClose` (`tunnel_client.go`); the `version: 1` check in `warp_lx.go` |

Changes in upstream files: `transport/http/client.go` (3 lines), `client_h3.go` (1),
`tunnel_client.go` (2 and the S8 block), `transport/masque/client.go` (6), `session.go` (3), `option/masque.go` (1),
`protocol/masque/client.go` (the options assembly block). The profile is assembled in `protocol/masque/warp_lx.go`.

**A feature of the `cloudflare` profile: HTTP/1.1 is banned (S8).** In upstream the client goes down
the versions h3 → h2 → h1. It reaches h1 by three paths: `version: 1` is set; on TLS the server negotiated
ALPN `http/1.1` instead of `h2`; h2 failed with the reason "the server does not support Extended CONNECT". The third
path is closed for the profile by seam S3: the request on h2 goes as a plain CONNECT without `:protocol`, the check of
`SETTINGS_ENABLE_CONNECT_PROTOCOL` in `x/net/http2` does not fire, and any other h2 error
is returned as is. The first two remained, and on them WARP answered `404` — the log showed the h1 status,
and the cause (h3 is silent, h2 is not negotiated) was lost. With the seam `version: 1` with the profile is a config error
"masque profile cloudflare has no HTTP/1.1 tunnel: use version 3 or 2", and a descent to h1 at run time
ends with the error `ErrTunnelHTTP1Refused` without a request to the server. Without the profile the upstream
behavior does not change. Tests: `TestOpenTunnelNoHTTP1`, `TestApplyLXProfileCloudflareRejectsHTTP1`.

**Keys and defaults of the `cloudflare` profile (2026-11-13, the owner's decision; the rules in force are in §13).** A WARP node is written with what
the registration returned; the profile fills in the rest (`protocol/masque/warp_keys_lx.go`, one seam line
at the start of `NewClientEndpoint`):

| What | Profile | Override |
|---|---|---|
| Client certificate | the `private_key` key (base64 DER EC): the core issues a self-signed certificate at start, valid for 10 years — the process lives for months, WARP accepts a long-lived one | `tls.client_certificate` + `tls.client_key`; together with `private_key` — an error |
| Endpoint key pin | the `public_key` key (base64 DER PKIX) → `tls.certificate_public_key_sha256` | a pin in `tls`; together with `public_key` — an error |
| SNI | `www.cloudflare.com` | `tls.server_name`, `tls.disable_sni` |
| Authority | `cloudflareaccess.com` | `headers.Host` |
| keepalive | 30 s (upstream 10 s) | `keep_alive_period` |
| TLS | enabled | — |

`private_key` and `public_key` without the `cloudflare` profile are a config error. The profile does not touch `path`:
the WARP `:path` does not matter (§12, question 6). The profile does not enable `on_demand`: the key is a boolean, an explicit `false`
cannot be told apart from its absence.

**`masque-client` had no idle timer from 2026-11-13 to 2026-12-19 (the owner's decision).** In the apps it was
off by default, there is no measurement of a gain, hysteria2 and tuic behave the same; the case "many
nodes, one works" is covered by `on_demand`. `lx.masque.idle_timeout` was accepted again on 2026-11-26
for the `masque` outbound, which is removed since (below). Now the timer is back as a layer over
`Suspend`/`Resume`, and the key acts on every `masque-client` ([ALGORITHM.md](ALGORITHM.md)); the battery is not measured (§7.3).

**The read deadline for quic-go (SPEC 146) is carried over.** The upstream h3 path hands the conn from the dialer to
`qtls.DialEarly`; when a one-shot transport fails, quic-go sets a read deadline and waits for the read
loop to exit. A conn through a stream `detour` has no deadline — the dial would not return, holding the lock
of the HTTP client. `lxdatagram.ReadDeadlineDialer` wraps the UDP conns of the `masque-client` dialer on top of
the SPEC 150 truncation; hysteria2 and tuic are not affected.

**Fragmentation of the outer UDP (SPEC 028) and the ClientHello under `detour` (SPEC 060), 2026-11-13.**
quic-go, having received a conn with access to the socket, sets the don't-fragment flag on it (`IP_PMTUDISC_PROBE`)
on top of the dialer's setting. The first `masque-client` packet is `mtu` + 51 bytes of QUIC payload,
1359 bytes on the wire with `mtu` 1280. NanoPi stand, `eth0` mtu 1300: core 1.14 brings up h3
(`warp=on`), `masque-client` without the seam — "no CONNECT response within 3s", h3 is lost; with the fallback
it goes to h2. The seam: `options.UDPFragmentDefault = true` and `lxdatagram.OwnedSocketDialer` — the UDP conn
is handed to quic-go without access to the socket, and the socket stays as the dialer configured it; an explicit
`udp_fragment: false` returns the upstream behavior. After the seam, on mtu 1300 h3 comes up without the fallback
(`assigned`, 5 MB in 0.75 s); on mtu 1500 — 20 MB in 2.0 s, as without the seam. The cost is the fine
tuning of the quic-go socket (GSO, ECN, receive buffer), which the 1.14 outbound did not have either.
`masque-client` gets the protection against sniffing on a relay (`lx.sniff_guard`, SPEC 060) as a node: h3 —
through `lxdatagram.Dialer` by the node's tag, h2 — opening the tunnel runs inside `Node.Dial`
(`ClientLXOptions.SniffGuardDial`), and the TLS hook shapes the ClientHello by the attempt's decision.

**Connection test (SPEC 139).** The tunnel is opened by the endpoint's loop, not by a dial, so there are no `quic`
and `auth` stages for the handshake and CONNECT, as the 1.14 outbound has. A dial through the endpoint writes one
`auth` stage (`protocol/masque/conntest_lx.go`): a live tunnel — REUSED with the age and the HTTP version
(`reuse=uncontrolled` under `fresh`); no tunnel — the stage lasts the wait for the tunnel to come up and ends with
the error of the last connection attempt or with the version on which the tunnel came up.

**Enumeration of request forms on HTTP/1.1 (2026-11-12, raw `openssl s_client` requests from NanoPi, the same
client certificate).** The endpoint negotiates `http/1.1` if the client offers only it; with
`h2,http/1.1` it picks `h2`. TCP ports 443, 500, 1701, 4500, 4443, 8443, 8095 answer the same way.

| Form | Response |
|---|---|
| `GET /` with `Upgrade: cf-connect-ip` (the upstream form); the same with `Upgrade: connect-ip`; the same with `Cf-Connect-Proto`/`Pq-Enabled`; `GET /.well-known/masque/ip/*/*/`; `GET /` without `Upgrade`; `POST /` with `Cf-Connect-Proto` | `404 Not Found`, of the headers only `Cf-Team` |
| `CONNECT cloudflareaccess.com:443` with `Cf-Connect-Proto: cf-connect-ip` and `Pq-Enabled` (the analogue of the working request on h2); without a port; to the endpoint address; with `Pq-Enabled: true`; with `Cf-Connect-Proto: connect-ip`; with a meaningless value; without the header; with `Upgrade` headers; with an empty `User-Agent` and `Transfer-Encoding: chunked`; `HTTP/1.0` | `400 Bad Request` with `Cf-Warp-Metal` and `Cf-Warp-Colo` |

`CONNECT` reaches the WARP handler (the `Cf-Warp-*` headers), but the response does not depend on the content of the
request, including a meaningless `Cf-Connect-Proto`: the method itself is rejected on h1. A form that
opens a tunnel was not found; S8 stays.

**Truncation and decoy on `masque-client` (2026-11-12).** The endpoint's UDP dialer is wrapped in
`lxdatagram.Dialer` — one line in `protocol/masque/client.go`: reading long datagrams is
truncated as in the kernel ([SPEC 150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md)), on h3 `lx.sniff_guard` ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md); before lx.34 — `lx.quic_sniff_decoy`) works with the type
`masque-client` in `outbound_type` (it is also the default on the 1.15 line instead of `masque`). The failure of an attempt is
detected indirectly, by the conn lifetime (as in hysteria2), because the QUIC handshake runs
inside the upstream client. Stand: `mode: all`, `send: retry` — `warp=on`; `send: always` without
a relay — CONNECT without an answer. A control on core 1.14 (the `masque` outbound, `quic_sniff_decoy: "all"`,
the same key) gave the same: the QUIC handshake passes, there is no answer to CONNECT. The cause — WARP or the stand's uplink —
was not separated; through a relay on the 1.15 line the decoy was not checked.

The `masque` outbound of the 1.14 line is removed from `lx-1.15` (the owner's decision 2026-12-21: "delete, not
carry over; the cores after 1.15 must not understand the old outbound"). From 2026-11-26 it lived there next to
`masque-client`. A config with a node of type `masque` does not load: `unknown outbound type: masque`. There is no
rewrite of the old node into `masque-client`; a WARP node on the 1.15 line is written as a `masque-client` endpoint
(§13). The config generators of LxBox and the launcher have to emit `masque-client` for a 1.15 core.

## 13. WARP: the short form and the upstream keys (`lx-1.15`)

A WARP node in the short form (the owner's decision 2026-12-20: "I want to simplify writing
configs"; secrets omitted):

```json
{
  "type": "masque-client", "tag": "warp",
  "server": "162.159.198.2", "server_port": 443,
  "profile": "cloudflare",
  "private_key": "<registration key>",
  "public_key": "<WARP server key>",
  "address": ["172.16.0.2/32", "<registration IPv6>/128"]
}
```

`private_key` is base64 of the DER EC private key, `public_key` is base64 of the DER PKIX public
key, the same as for the `masque` outbound. Rules:

1. `profile` takes `cloudflare`. No key — no profile, the behavior is upstream's; any other value
   is a load error.
2. The profile fills in the keys of the table below. It does not touch the HTTP version:
   upstream's default applies.
3. A key written in the config wins; the profile fills in only what is not set, `headers` — each
   header on its own, whatever the case of its name. `tls.enabled` and
   `disable_capsule_context_id` are always turned on: they are booleans, and an explicit `false`
   cannot be told apart from an absent key.
4. Load errors: `profile` without `private_key`, `public_key` or `address` (WARP assigns the
   addresses at registration and does not send them); `private_key` or `public_key` without
   `profile`; `private_key` with a client certificate or key in `tls` (`client_certificate`,
   `client_key` or their `_path`); `public_key` with `tls.certificate_public_key_sha256`; `profile`
   with `version: 1`, WARP has no tunnel over HTTP/1.1 (§12): "masque profile cloudflare has no
   HTTP/1.1 tunnel: use version 3 or 2".
5. A node written with upstream keys in full works as before. Until 2026-12-24 upstream called one of
   them `capsule_include_context_id`, with the opposite meaning. The old name is a load error that says
   what to write: `disable_capsule_context_id: true` instead of `false`, and no key instead of `true`
   (`option/renamed_keys_lx.go`).

| Upstream key | What the profile sets |
|---|---|
| `protocol` | `cf-connect-ip` |
| `disable_capsule_context_id` | `true` |
| `http2_connect_mode` | `plain` |
| `mtu` | `1300`, on h3 and h2 (the owner's decision 2026-12-22, [196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md#ipv6-through-warp-only-whole-packets)). Without the profile upstream's 1280 stays |
| `keep_alive_period` | `30s`, on h3 and h2 (the owner's decision 2026-12-20: the `masque` outbound runs with it on the clients). Without the profile upstream's 10 s stay |
| `headers` | `Host: cloudflareaccess.com`, `Cf-Connect-Proto: cf-connect-ip`, `Pq-Enabled: false` |
| `tls.enabled` | `true` |
| `tls.server_name` | `www.cloudflare.com` |
| `tls.client_certificate`, `tls.client_key` | from `private_key`: a self-signed certificate, serial number 1, valid for 10 years from the load: it is issued once and the process lives for months (AI PM decision 2026-12-20; the `masque` outbound issues one for 24 hours at every start) |
| `tls.certificate_public_key_sha256` | from `public_key`: SHA-256 of its PKIX DER |

On h3 quic-go sends a keepalive no less often than half the idle timeout of the connection, the
smaller of ours and the server's. Upstream leaves ours at quic-go's 30 s, so the actual period with
`30s` is 15 s at most; `idle_timeout` raises it. On h2 the period is 30 s.

The keys are a structure of the fork, `MASQUEClientLXOptions` in `option/masque_client_lx.go`,
embedded into the upstream options by one line of `option/masque.go`.
`TestMASQUEClientNoDuplicateKeys` fails when a sync brings a second field with the same JSON key.
The profile is expanded in the pre-pass of `box.New` (`applyLXOptions`), after the chain rewrite and
before everything that reads the nodes, so `lx.sniff_guard`, `mtu_align` and `lx.fast_fail` see
upstream keys; `run`, `check`, the daemon and libbox all go through it. `format` and
`GetRunningConfig` keep the short form. `GetEffectiveConfig` returns the expanded node, the client
key included. The changes of `GetOutboundConfig` carry `by.type: masque_profile` and every
value as it is, the private key, the client certificate and the client key included (owner's decision
2026-12-20), so applied to `original` they give `effective`. The log has none of these values.

The same node with upstream keys in full. All of them are upstream's since `v1.15.0-beta.1`; the
client certificate and the pin are prepared by the app. `lx.sniff_guard` recognises WARP by the
`protocol: cf-connect-ip` token. `TestMASQUEClientProfileEqualsSPECSamples` expands the short form
above and compares it with this sample, in both languages. Secrets omitted:

```json
{
  "type": "masque-client", "tag": "warp",
  "server": "162.159.198.2", "server_port": 443,
  "tls": {
    "enabled": true, "server_name": "www.cloudflare.com",
    "client_certificate": ["<PEM of the self-signed certificate from the registration key>"],
    "client_key": ["<PEM of the registration key, EC PRIVATE KEY>"],
    "certificate_public_key_sha256": ["<base64 SHA-256 of the endpoint key's PKIX DER>"]
  },
  "headers": { "Host": "cloudflareaccess.com", "Cf-Connect-Proto": "cf-connect-ip", "Pq-Enabled": "false" },
  "protocol": "cf-connect-ip",
  "disable_capsule_context_id": true,
  "http2_connect_mode": "plain",
  "keep_alive_period": "30s",
  "address": ["172.16.0.2/32", "<registration IPv6>/128"],
  "mtu": 1300
}
```

Stand 2026-12-13: NanoPi, core `v1.15.0-lx.1-rc.4`, the node with upstream keys in full, check `curl … /cdn-cgi/trace` through socks. For
comparison, the `masque` outbound with `profile: cloudflare` on the same binary.

| Run | Upstream keys | `masque` outbound |
|---|---|---|
| `version: 3`, no fallback | 3 of 3 `warp=on` | 1 of 1 |
| `version: 2` | 3 of 3 `warp=on` | 1 of 1 |
| auto | 3 of 3, h3 | 1 of 1, h3 |
| auto, outgoing UDP to the endpoint blocked (write error) | h2, 2.3 s to `warp=on` | h2, 2.4 s |
| auto, incoming UDP from the endpoint silently dropped | h2, 7.5 s | h2, 5.4 s |
| auto, handshake and CONNECT pass, then silence | h2 after the QUIC idle timeout, 33–40 s | h2, 35.6 s |
| back after the block is lifted | h3 | h3 |

Findings: WARP does not need the 0x276 setting (S5); the upstream fallback to h2 on QUIC silence is
2 s slower than ours; on silence after the tunnel is up both implementations wait for the QUIC idle
timeout (30 s), which the S4 budget did not cover. The upstream client does not log the HTTP version
the tunnel came up on or whether it fell back.

What is left: a live WARP run of the short form; the config generator in LxBox and the launcher on the keys above; a battery measurement of
`on_demand` against the idle timer (§7.3).

## 14. The HTTP/3 receive queue: `lx.masque.receive_queue`

Upstream's `loopDatagram` takes a datagram from quic-go and writes the packet to the device itself,
with a `tun` inbound one system call per packet. A burst comes faster; quic-go keeps 32 datagrams per
stream and drops the rest, and TCP inside the tunnel sends them again. The queue is ours, on the client
side; quic-go is not forked. Since the slice of 2026-12-28 quic-go itself keeps 1024 datagrams per stream, so the
key adds little; the numbers below are of the queue of 32. The journal with the measurements is [HISTORY.md](HISTORY.md).

The key is `lx.masque.receive_queue` in the root `lx` block
([098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md#22-lxmasque--masque-client-endpoints)): an integer from 0 to 1024,
the number of datagrams, one for every `masque-client` endpoint. A node has no key: memory is a property of the
device. `512` is recommended (the owner's decision 2026-12-22).

Rules:

1. No key, or `0`: no queue. `run` starts upstream's `loopDatagram` on the stream, one goroutine, 1024
   places inside quic-go.
2. With 1–1024 one goroutine only moves datagrams from quic-go into the queue, the second runs the same
   `loopDatagram` over it: context ID, buffer, `handlePacket`. The order is kept.
3. The queue is full: the new datagram is dropped, the taking goes on, the session lives.
4. The session is over (sleep, network change, close, a write error, the end of the stream): `run` returns
   after both goroutines have ended. A `handlePacket` already in progress is waited for, as without the queue; the rest of
   the queue is not delivered. The error of `ReceiveDatagram` cancels the session at once, so
   datagrams still queued at that moment are lost.
5. Only HTTP/3 datagrams. Capsules, HTTP/2 and sending do not change. `masque-server` shares the
   session code and keeps upstream's loop whatever the key: there is a session per client there, and the memory was
   agreed for a client node.
6. A number out of range is the load error `lx.masque.receive_queue must be between 0 and 1024`; a value that is
   not an integer fails with the key's name. `0` is dropped from the canonical form, like an absent key.

Memory. The empty queue is 24 bytes per place, allocated when a tunnel opens over HTTP/3 and released with
the session: measured with the allocator's rounding, 13.7 KB for 512 and 27.4 KB for 1024, plus the stack of the second goroutine. A sleeping node and a tunnel over HTTP/2
have no queue. A waiting datagram takes 1408 bytes with `mtu` 1300: a full queue of 512 is
735 KB, of 1024 1.47 MB (measured). The queue passes on the slice that quic-go has allocated: no copy and no allocation per packet.

What 512 gives, NanoPi (4 × Cortex-A55), live WARP, `tun`, IPv4, `mtu` 1280, medians: 20 MB — 10.4 MB/s against 9.0
(HTTP/2 — 10.4), four connections — 9.0 against 6.9, 1 MB — 0.56 s against 0.60. Ping during a download: median 47 ms
against 42, p90 64 against 47. Through `mixed` one 20 MB download does not change (9.2 against 9.1), four
connections — 12.1 against 9.7. The measurement was made with a trial build of the same scheme, not with this code.

Code: `transport/masque/client_datagram_queue_lx.go`, one `// lx:` line in `session.go` (`run`); the key — `option/lx.go`,
`protocol/masque/client_lx.go`. Tests: `client_datagram_queue_lx_test.go`, `TestLXMASQUEReceiveQueue`,
`TestReceiveQueueKeyReachesClient`.

Not verified: IPv6; this code on live WARP; ten loaded nodes at once and iOS (memory is calculated); a fast processor.

## 15. Waiting for the tunnel

The `masque-client` endpoint brings its tunnel up in the background: at start, after a network change and after a
drop. Without `on_demand` upstream's code refuses a connection at once meanwhile, with `endpoint is not ready yet`.
The fork's `masque` outbound, removed in `1.15.0-lx.1-rc.9`, held the connection until the tunnel was up. The rules
below bring the wait back. The log with the measurements is [HISTORY.md](HISTORY.md).

- **G1.** The rules apply to `masque-client` without `on_demand`. An endpoint with `on_demand` behaves as
  upstream's: paused by the reference manager it refuses at once, woken by it it makes a use wait for the tunnel.
- **G2.** A connection or a packet connection through an endpoint whose tunnel is ready goes on at once.
- **G3.** The tunnel is coming up — an attempt to connect is running, or a session is open and not ready yet, or a
  session cancelled by a network change is being replaced: the connection waits for the tunnel, at most 15 s
  (`C.TCPTimeout`, the bound of `on_demand` and of the wake from sleep). Ready — it goes on. The bound has passed —
  `endpoint is not ready yet`. The deadline of the connection itself came first — its error.
- **G4.** An attempt has failed and the next one has not begun: a refusal at once, `endpoint is not ready yet:
  <error of the attempt>`. A connection that waited for that attempt gets the same refusal when it fails. The pauses
  between attempts are upstream's, 1 s … 1 min. The exceptions are G10 and a connection that comes 5 s or more after the
  failure: it begins the next attempt and waits for it, with `on_demand` too ([SPEC 221](../221-MASQUE_PAUSE_CUT/SPEC.md)).
- **G5.** A refusal at once, as upstream's: before the PostStart stage (the connect loop is not started, and the
  start of the core would wait for itself) and for a tunnel paused by an order of the reference manager.
- **G6.** The connection of a delay measurement (`urltest.URLTest`) does not wait: with a tunnel that is not ready it is
  refused at once. A measurement counts the time from the
  start of the connection, and the wait for the tunnel would end up in the record. The `tools` commands
  ([SPEC 198](../198-TOOLS_ENDPOINT_START/SPEC.md)) and a measurement of one node
  ([SPEC 015 §3.8](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md#38-a-measurement-of-one-node-waits-for-its-tunnel)) wait for the
  tunnel before they start the clock. For "not ready" the automatic
  group has its rechecks after 5, 15 and 30 s
  ([ALGORITHM 019](../019-URLTEST/ALGORITHM.md), K1–K6); their sign is the same state method of
  the node, and it answers "not ready" for as long as the tunnel is not ready.
- **G7.** The idle sleep comes first: a tunnel that sleeps or is waking up is led by the rules R4–R6 of
  [ALGORITHM.md](ALGORITHM.md). While a connection waits by G3, the sleep timer does not put the tunnel to sleep;
  a wait that ended with the tunnel up starts the idle window anew.
- **G8.** Closing the endpoint ends the wait.
- **G9.** The opening of the tunnel waits 3 s for HTTP/3 before it starts HTTP/2 — the value of the fork's `masque`
  outbound ([074](../074-MASQUE_VHTTP_AUTO/SPEC.md)). Upstream's is 5 s (`C.TCPConnectTimeout`); the other HTTP
  clients of the core stay on 5 s. There is no key in the config. What happens to HTTP/3 after the 3 s is G12.

- **G10.** A working session dropped with an error: the first pause before the retry (1 s) is waited through, as by
  G3. The first one only: once the retry has failed, the refusal at once of G4 is back.
- **G11.** The wait for HTTP/3 (G9) covers the whole opening of the tunnel: the QUIC handshake, SETTINGS and the
  answer to CONNECT. When it ends without an answer, it is an ordinary HTTP/3 failure: the client remembers it and
  goes to HTTP/2, and the connection that did not make it within the wait takes no new streams and closes with its
  last one. It need not be a silent one: when SETTINGS come at the very end of the wait, no time is left for the
  answer, and a healthy connection is retired. An answer that has been read is accepted. A cancel by the caller does
  not retire the connection. Upstream's wait ends
  once the stream is open, and the answer is waited for during the whole attempt, 15 s, with no fallback. The rule
  is in force where the fallback to HTTP/2 is allowed, for the other HTTP clients that open a tunnel too, with their
  wait of 5 s; without a fallback and for a plain CONNECT nothing changes. The rule is about silence; what WARP
  answers within the wait is G13. The price: when the answer takes longer
  than the wait, the tunnel goes to HTTP/2. In `masque-client` the end of the 3 s does not end HTTP/3 (G12): there
  its wait is the whole attempt, and the connection is retired when HTTP/3 has lost or the attempt has ended.
- **G12.** The two versions race. The rule is in force for the opening of the tunnel of `masque-client` while the
  fallback is allowed and HTTP/3 is tried at all: it is not remembered as failed or unsupported.
  - **Start.** HTTP/3 starts alone. It has answered within the 3 s of G9 — the tunnel is over HTTP/3, and HTTP/2 is
    not started: no TCP connection is opened. It has failed within them — HTTP/2 starts at once and alone, as before
    (for WARP — by G13).
    The 3 s have passed with neither — HTTP/2 starts next to it, HTTP/3 goes on. HTTP/2 here is everything the
    client does below HTTP/3, with its own fallback to HTTP/1.1.
  - **How long HTTP/3 lives.** Until its answer, its own failure, the victory of HTTP/2 or the end of the attempt,
    whichever is first. Its own failure includes the bounds of QUIC: 5 s without a packet from the server during the
    handshake and 10 s for the whole handshake. A failed HTTP/3 is not started again in the same attempt.
  - **Winner.** The version that has got a positive answer to its tunnel request first. A failure of one version
    after the 3 s does not end the attempt while the other one is running, unless it is a refused registration
    (G13). Both have failed — the attempt fails at once with the error of HTTP/2.
  - **Loser.** It is cancelled at once, and the tunnel does not wait for it. Its request stream is closed, and so is
    the connection the opening had: a QUIC connection as in G11 (no new streams, closes with its last one), a TCP
    connection in any stage. An answer that comes in the same moment is closed the same way.
  - **Bound.** One for both, the 15 s of the attempt (`C.TCPTimeout`), counted from the start of HTTP/3.
  - **Memory of the HTTP/3 failure.** Written when the 3 s pass, as before (5 s, then twice as long, up to 5 min):
    an opening that comes meanwhile goes to HTTP/2. A victory of HTTP/3 erases it. A failure of HTTP/3 after the 3 s
    does not extend it; "the server has no extended CONNECT over HTTP/3" is remembered as such.
  - **Status ([203](../203-MASQUE_STATUS/SPEC.md)) and the log line.** `transport` is the winner. After a victory of
    HTTP/2, and when both have failed, `http3Error` is the error of HTTP/3 if it had failed by itself, otherwise
    `HTTP/3 unavailable: no answer in 3s`. A victory of HTTP/3 writes no `http3Error`, however late it is.
  - **Network change ([199](../199-MASQUE_RESTART_VERSION_MARKS/SPEC.md)).** It ends the attempt that is running,
    before the connections of the old network are closed and the memory is cleared: their closing is not taken for a
    failure of HTTP/3. The next attempt starts right after that, with HTTP/3. Without that an HTTP/3 of the old
    network would hold the attempt after the reset has closed its HTTP/2. This item covers every opening of
    `masque-client`: HTTP/3 only, HTTP/2 only and the one made while HTTP/3 is remembered as failed too.
  - **`lx.sniff_guard` ([060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)).** The versions do not share an attempt of
    the guard. HTTP/3 is judged at its UDP socket, by an attempt and a carrier record of its own. HTTP/2 started next
    to it gets its own attempt and record too: a fast error of HTTP/2 is retried with the opposite decision at once,
    while HTTP/3 is still running, not after the end of the whole opening. An HTTP/2 cancelled by the victory of HTTP/3 or by a network
    change says nothing about the path: its attempt is withdrawn, it leaves no pending pair and does not close one. A cancelled HTTP/3 counts as
    failed, as before: it was silent for 3 s.
  - **Not touched.** HTTP/3 only (`disable_version_fallback`), HTTP/2 only (`version: 2`), an attempt made while
    HTTP/3 is remembered as failed, and every other HTTP client of the core: they open as before, except for the end by a network change in `masque-client`.
  - **The price.** From the third second on a slow network carries two handshakes. If HTTP/2 is refused quickly and
    HTTP/3 is silent, the attempt lasts until HTTP/3 ends, 15 s at most, and not 3 s; the connections wait by G3.
- **G13.** What WARP answers when it does not open the tunnel (the owner, 2026-12-24). The rule is in force for a node
  with `profile: cloudflare` alone; for the same keys written in full, for other servers of `masque-client` and for the
  other HTTP clients of the core nothing changes.
  - **A refused registration** is told by the code, not by the text. Over HTTP/3 the server closes the QUIC connection
    with the application code `0x57525003`, before or after CONNECT. Over HTTP/2 it sends the TLS alert 46
    (`certificate_unknown`) after the handshake. The alert counts only then: in TLS 1.3 it is encrypted, so it comes
    from the server whose key the node has checked, and all it can be about is the client certificate, which is the
    same for both versions. A refusal by a WARP node in the `detour` is about that node's registration and does not
    count. An alert in the middle of the handshake may come from anyone on the path and does not count.
  - **It ends the attempt at once**, whichever version has brought it: HTTP/2 is not started, or the version that is
    still running is cancelled as the loser of G12. HTTP/3 is not remembered as failed when the refusal has come over
    it. The next attempt comes after the usual pause: a deleted registration goes on opening tunnels for about 40 s,
    and a new one may be refused for a while, so a refusal is not final.
  - **The text** is one for both versions, `WARP refused the registration: it is deleted, or the key is not its own:
    <cause>`: WARP answers a deleted registration and a key of another one in the same way. It is in the journal, in the
    refusal of G4 and in `lastError`; an open tunnel that WARP closes with the same code gets it too. With
    `disable_version_fallback` and `version: 2` the text is all that changes.
  - **`http3Error`** is not written by a refusal that has come over HTTP/3: the field tells why HTTP/3 gave way to
    HTTP/2, and it has not. When HTTP/2 has brought the refusal after the 3 s, HTTP/3 has its error by G12.
  - **Any other answer over HTTP/3 within the 3 s** — an HTTP status, the connection closed by the server after the
    QUIC handshake, the stream reset or ended — starts HTTP/2 at once and alone. HTTP/3 is not remembered as failed, and the memory of earlier
    failures is erased: its path works, so the next attempt begins with it. The reason is in `http3Error`, the QUIC
    connection is closed. If HTTP/2 fails too, its error is the error of the attempt. Before the rule such an attempt
    ended without HTTP/2, or HTTP/3 was remembered as failed, depending on the moment of the answer.
  - **No answer** — silence, a failure of the network, a connection that broke on our side, the end of the UDP socket
    that a `detour` carries, at any stage: HTTP/2 with the memory, as in G11 and G12. So is a QUIC connection closed
    before the end of its handshake: until then anyone on the path can forge the close. `lx.sniff_guard` counts all of
    these as failures of the path, as before. "The server has no extended CONNECT over HTTP/3" is
    remembered as such.
  - **`handshake.detour` ([204](../204-MASQUE_HANDSHAKE_DETOUR/ALGORITHM.md))** comes first: the node has HTTP/3 only,
    so no answer leads to HTTP/2 or past the jump server (F4). A refused registration is named in F1 and F2.
  - **`lx.sniff_guard`.** A refused registration says nothing about the path: the attempt over HTTP/2 is withdrawn
    and not retried. Over HTTP/3 a connection that the server has answered on after the handshake counts as a success,
    although it closes at once; before the rule an early close counted as a failure of the path.
  - **The price.** While WARP answers over HTTP/3 with an error, every attempt begins with it and costs one more QUIC
    handshake.

The packets of a forwarded flow (the `tun` inbound, no connection inside the device) are not touched by the rules:
while the tunnel is not ready they are dropped, as upstream's, and the sender repeats them itself.

Code: `protocol/masque/ready_wait_lx.go` (G1–G8), `transport/masque/client_ready_lx.go` (the wait, the sign of a drop of G10 and the bound of
G9), `transport/http/tunnel_race_lx.go` with two `// lx:` inserts in `tunnel_client.go`, `guardLowerLx` in
`transport/masque/client_lx.go` and `openingLx` in `client_restart_lx.go` (G12), `transport/http/client_h3_connect_wait_lx.go` and five `// lx:` inserts in `transport/http/client_h3.go` (G11), `transport/http/warp_refusal_lx.go` and `warp_refusal_h3_lx.go` with two inserts in each of `client_h3.go` and `tunnel_client.go` and one in each of `client_h2.go` and `client.go`, the line `SetWARPLx` in `protocol/masque/client.go`, `connectLx` and `withdrawAttemptLx` in `transport/masque/client_lx.go`, `common/lxdatagram/passed.go`, the mark `WARP` of the expanded profile (G13), `transport/http/handshake_lx.go` and one `// lx:` line in the same file (the HTTP/3 wait from
the context of the opening, in force for its own client only: the HTTP client of a `detour` node stays on 5 s); in `protocol/masque/client.go` one marked line of the PostStart stage is changed. Tests:
`protocol/masque/ready_wait_lx_test.go`, `TestToolsWaitEndpointReady`, `TestLXHTTP3FallbackTimeout`, `TestLXTunnelSilentAfterHandshakeFallsBack`,
`TestLXTunnelRace*`, `TestLXLateConnectionNotTakenAgain`, `TestTunnelRace*`,
`TestNetworkChangeForgetsOpeningHTTP3`, `TestLXWARP*`, `TestLXRefusalOfOtherServers`, `TestWARP*`,
`TestTunnelRaceGuardIgnoresRefusal`, `TestDialedHandshakePassed`.

**The other client endpoints of upstream.** `openvpn-client`, `openconnect`, `sstp-client` and `ikev2-client`
without `on_demand` refused in the same way. Their tunnel clients are external libraries of upstream: outwards they
give one wait for readiness, which runs through failed attempts, and do not tell whether an attempt is running now. A
bound per connection does not suit them: with a dead server every connection would hang for 15 s. So such a node has
one **bring-up window**, shared by all connections; G4, G7 and G9–G11 do not apply to these nodes.

- **H1.** The window is opened by the first connection that finds the node not ready after the start, or after a
  connection saw it ready. The window lasts 15 s (`C.TCPTimeout`). A connection or a packet connection that comes
  inside the window waits for the tunnel until the window ends, not for 15 s of its own; ready — it goes on.
- **H2.** The window is over and the node is not ready: a refusal at once, in upstream's words (`endpoint is not
  ready yet`, in `sstp-client` and `ikev2-client` with the last error of the client), until the node is ready again.
  A new window opens when a connection has seen the node ready and a later one finds it not ready. A node that came
  up and went down with no connection in between opens no new window.
- **H3.** A terminal error of the client (rejected credentials) ends the wait at once and closes the window; the
  refusal is upstream's, as before the change.
- **H4.** A delay measurement does not wait and opens no window (as G6); the state method of the node answers "not
  ready" for as long as the tunnel is not ready.
- **H5.** Before the PostStart stage — a refusal at once, no window opens. `sstp-client` keeps no sign of its start:
  a connection before PostStart opens the window.
- **H6.** Closing the endpoint ends the wait. The deadline of the connection itself ends it with its own error and
  leaves the window as it is. An endpoint with `on_demand` behaves as upstream's. The reference manager orders a
  pause for endpoints with `on_demand` only; `ikev2-client`, which reports its pause itself, does not wait while
  paused.

The moment "became not ready" is taken from the dials, not from events of the library: the mark is set by the
connection that first found the node not ready. Hence two reservations: the window is counted from that connection,
not from the drop itself, and with a dead server the first connection after the start (and those that come in the
15 s after it) wait until the window ends — once.

Code: the window is `common/lxready`; in each node `ready_wait_lx.go` and one marked insert at the top of `waitReady`
(`client.go`; in `sstp-client` — `waitForTunnel`). The window is tied to the endpoint without a field in its struct.
Tests: `common/lxready/wait_test.go` and `ready_wait_lx_test.go` in `protocol/openvpn`, `protocol/openconnect`,
`protocol/sstp`, `protocol/ikev2`. The 1.14 line has the same window for `openvpn-client` and `openconnect` since
`v1.14.11-lx.61`; there it stands in `DialContext` and `ListenPacketWithDestination`, two inserts per node.
