# SPEC: 110 — MASQUE_ON_UPSTREAM_TRANSPORT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md) · [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md)

| Field | Value |
|------|----------|
| Type | R (refactor) — moving MASQUE from our own implementation to the upstream one with a thin layer for Cloudflare WARP |
| Status | I (implemented) — 2026-11-05, branch `lx-1.15`: seams in the code, unit tests, live WARP on NanoPi (h3 and h2 — `warp=on`); not merged into `lx` (the 1.15 line is prereleases only). Not verified live: the S4 fallback on a real silent endpoint, `on_demand` against the idle timer, battery, the config mapping in LxBox and the launcher. The idle timer of §7.3 was approved by the owner on 2026-12-19 and is implemented on `lx-1.15` |
| Resumption condition | Upstream released 1.15.0 (or a beta with a frozen `transport/masque`, `transport/http` API), or the owner decided to go earlier |
| Upstream snapshot | `upstream/testing` = `e85872e91` (`v1.15.0-alpha.9` + 2, 2026-09-28). The branch is re-pushed with force-push: the line numbers below are valid for this commit |
| Our code snapshot | `lx` = `1f08c056c` (`v1.14.2-lx.8`) |
| Sources | [107](../107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md) — the comparison and the defect register; [108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md) — three fixed hangs; [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md), [062](../062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-062), [074](../074-MASQUE_VHTTP_AUTO/SPEC.md) — our implementation |

MASQUE moves from our own implementation to the upstream `masque-client` with a thin layer for
Cloudflare WARP. Sections §1–§11 are the design written before the code: how WARP behaves against the
upstream client is an assumption there. What live WARP showed and what is implemented is in §12.
The rules of sleeping when idle are in [ALGORITHM.md](ALGORITHM.md). The code lives on the 1.15 line;
its later state — the short form of a WARP node — is described in the
[copy of this spec in the `lx-1.15` branch](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md).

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
- [15. Waiting for the tunnel](#15-waiting-for-the-tunnel)

## 1. State of decisions

| Question | State |
|---|---|
| Does the upstream `masque-client` replace our outbound | No: it does not work with WARP out of the box |
| Keep our own transport implementation | No. We take the upstream transport, stack, lifecycle and TLS |
| Keep our own `masque` type and our own config keys | Not required. The owner's decision 2026-09-28: the config mapping in LxBox and the launcher changes easily, key compatibility is not a constraint |
| What stays ours | The WARP seams (§6) and the fallback to h2 on silence after the QUIC handshake |
| How many keys we add | One or two: `profile` and possibly `address`. Depends on stage P1 |
| When | After 1.15 stabilizes. The seams lie in files that upstream edits every week |

## 2. Upstream logic

The type is the endpoint `masque-client` (and the paired `masque-server`). One endpoint holds one tunnel.

### 2.1 Assembly

`protocol/masque/client.go`, `NewClientEndpoint`:

1. HTTP version choice: `version` 0 means 3; in a build without QUIC the default quietly becomes 2.
2. Default keepalive is 10 s. QUIC `InitialPacketSize` = `mtu + 51`, that is 1331 at `mtu` 1280.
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
| First dial | Under the assembly mutex a gVisor stack is created, the tunnel is opened, two packet pumps start and, if `idle_timeout` is set, an idle watchdog |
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
| Stack | gVisor | the `sing-tun` stack or a system TUN |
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
| The client certificate is self-signed from the registration key | Now it is issued for 24 hours at every start. Whether WARP accepts a long-lived one is not checked |
| The endpoint name in the SNI is cut by DPI | The SNI is set by the app; there will be no default in the core any more |
| The request URI is `https://cloudflareaccess.com` with no path | In upstream the path must start with `/`. Which `:path` we send with an empty path and whether it matters to WARP is not checked |
| From some egress addresses QUIC is ignored without a refusal | Seam S4 |
| There is no tunnel on HTTP/1.1: `GET` with `Upgrade` gets `404 Not Found`, `CONNECT` gets `400 Bad Request` (16 request forms, §12) | The `cloudflare` profile does not go down to h1 and does not accept `version: 1` — seam S8 |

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
truncated as in the kernel ([SPEC 150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md)), on h3 `lx.quic_sniff_decoy` ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)) works with the type
`masque-client` in `outbound_type` (it is also the default on the 1.15 line instead of `masque`). The failure of an attempt is
detected indirectly, by the conn lifetime (as in hysteria2), because the QUIC handshake runs
inside the upstream client. Stand: `mode: all`, `send: retry` — `warp=on`; `send: always` without
a relay — CONNECT without an answer. A control on core 1.14 (the `masque` outbound, `quic_sniff_decoy: "all"`,
the same key) gave the same: the QUIC handshake passes, there is no answer to CONNECT. The cause — WARP or the stand's uplink —
was not separated; through a relay on the 1.15 line the decoy was not checked.

The old `masque` type (the 1.14 line outbound) is removed on `lx-1.15`; a config with it gets the error
"removed in 1.15; use the masque-client endpoint" (`include/masque_removed_lx.go`). The owner's launcher
config carries two such nodes and a WG endpoint with a `detour` to one of them — until the mapping in
the launcher and LxBox is changed, the 1.15 core will not accept it.

## 15. Waiting for the tunnel

The number is the one of the [1.15 copy of this spec](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md#15-waiting-for-the-tunnel):
§13, §14 and the rules G1–G13 of `masque-client` are there only. Line 1.14 has the part about the other client
endpoints of upstream, since 2026-12-24 (the owner's decision); of these it has `openvpn-client` and `openconnect`,
without `on_demand`.

They bring their tunnel up in the background and refused a connection at once meanwhile. Their tunnel clients are
external libraries of upstream: outwards they give one wait for readiness, which runs through failed attempts, and do
not tell whether an attempt is running now. With a bound per connection every connection to a dead server would hang for
15 s. So a node has one **bring-up window**, shared by all connections.

- **H1.** The window is opened by the first connection that finds the node not ready after the start, or after a
  connection saw it ready. The window lasts 15 s (`C.TCPTimeout`). A connection or a packet connection that comes
  inside the window waits for the tunnel until the window ends, not for 15 s of its own; ready — it goes on.
- **H2.** The window is over and the node is not ready: a refusal at once, in upstream's words (`endpoint is not
  ready yet`), until the node is ready again. A new window opens when a connection has seen the node ready and a later
  one finds it not ready. A node that came up and went down with no connection in between opens no new window.
- **H3.** A terminal error of the client (rejected credentials) ends the wait at once and closes the window; the
  refusal is upstream's, as before the change.
- **H4.** A delay measurement (`urltest.URLTest`: the automatic group, a manual measurement, the `tools` commands) does
  not wait and opens no window: the wait would end up in the record. The state method of the node answers "not ready"
  for as long as the tunnel is not ready, and the automatic group checks the node again after 5, 15 and 30 s
  ([ALGORITHM 019](../019-URLTEST/ALGORITHM.md), K1–K6).
- **H5.** Before the PostStart stage — a refusal at once, no window opens.
- **H6.** Closing the endpoint ends the wait. The deadline of the connection itself ends it with its own error and
  leaves the window as it is.

The moment "became not ready" is taken from the dials, not from events of the library: the window is counted from the
connection that first found the node not ready, not from the drop itself, and with a dead server the first connection
after the start (and those that come in the 15 s after it) wait until the window ends — once. The packets of a forwarded
flow are not touched: while the tunnel is not ready they are dropped, as upstream's.

Code: the window is `common/lxready`; in each node `ready_wait_lx.go` and two marked inserts in `client.go`, in
`DialContext` and in `ListenPacketWithDestination` (on 1.15 both go through one `waitReady`, and the insert is one).
Tests: `common/lxready/wait_test.go` and `ready_wait_lx_test.go` in `protocol/openvpn` and `protocol/openconnect`. A
stand on loopback, 1.14, 2026-12-24: the `openvpn-client` of the build against its own `openvpn-server` that starts 3 s
late — the first request waits 2.1 s and passes, on `lx.60` it was refused at once; with a server 25 s late the first
request is refused after 15.0 s, the next ones at once. Not verified on 1.14: OpenConnect with a live server.
