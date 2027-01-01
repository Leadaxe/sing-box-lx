# WARP servers: which addresses and ports answer

> 🌐 Русская версия: **[warp-servers-2027-01.ru.md](warp-servers-2027-01.ru.md)**.

Measured on January 1, 2027 from three networks in three countries. There are two ways to connect to WARP: WireGuard and
MASQUE, that is, inside HTTP/3 or HTTP/2. They use different sets of addresses, and so do HTTP/3 and HTTP/2.

## In short

| Way | Addresses | Ports |
|---|---|---|
| MASQUE, HTTP/3 | `162.159.198.1`, `162.159.198.2`, `162.159.199.1`, `162.159.199.2` | 443, then 8443; the other five depend on the network |
| MASQUE, HTTP/2 | `162.159.198.2`, `162.159.199.2` and other addresses of `162.159.198.0/24` and `162.159.199.0/24`, except `.1` | 443, 500, 1701, 4500, 4443, 8443, 8095 |
| WireGuard | `162.159.192.0/24`, `162.159.195.0/24`, `188.114.96.0/22` and eight `8.x` blocks | 2408, 500, 1701, 4500 |

- **One address for both kinds of MASQUE is `162.159.198.2`.** It is also the one Cloudflare returns at registration.
- **`162.159.198.1` and `162.159.199.1` are HTTP/3 only.**
- **WARP has no tunnel over HTTP/1.1.**
- **`162.159.193.0/24` for WireGuard depends on the network:** it answers in one and stays silent in another. Put it last.
- **WireGuard in network 1: the result is disputed.** The test programs opened almost nothing there, while a sing-box-lx node on
  the same line works. The cause of the difference has not been found.

## How to read the tables

- "6" means six attempts out of six, in two rounds about half an hour apart. Any other number of attempts is stated.
- For MASQUE we count tunnels accepted by the server. In brackets: how many times a reply to a request came back through the
  tunnel, if fewer.
- For WireGuard we count a handshake plus `warp=on` from `cdn-cgi/trace` through the tunnel.
- Networks 1, 2 and 3 are wired lines in different countries.

## MASQUE

### Addresses, port 443

| Address | HTTP/3: network 1 | network 2 | network 3 | HTTP/2: network 1 | network 2 | network 3 |
|---|---|---|---|---|---|---|
| `162.159.198.1` | 6 | 6 | 6 | **0** | **0** | **0** |
| `162.159.199.1` | 6 (5) | 6 | 6 | **0** | **0** | **0** |
| `162.159.198.2` | 6 | 6 | 6 | 6 (5) | 6 | 6 |
| `162.159.199.2` | 6 (3) | 6 | 6 | 6 | 6 | 6 |
| `162.159.198.77` | 0 | 0 | 0 | 6 | 6 | 6 |
| `162.159.198.200` | 0 | 0 | 0 | 6 | 6 | 6 |
| `162.159.199.77` | 0 | 0 | 0 | 6 | 6 | 6 |

All three networks show the same picture, so this is a property of the addresses, not of the network. The rule for the blocks
`162.159.198.0/24` and `162.159.199.0/24`:

| Last number of the address | HTTP/3 | HTTP/2 |
|---|---|---|
| `.1` | yes | no |
| `.2` | yes | yes |
| any other | no | yes |

What it rests on:

- **HTTP/2:** 43 different addresses of the two blocks accepted the tunnel, only the two `.1` refused. This is a sample, not a full
  sweep.
- **HTTP/3:** three addresses with other numbers refused in all three networks, and 20 more random ones in network 2.
- **"6 (3)" at `162.159.199.2`:** the tunnel was accepted 6 times out of 6. Replies were lost only in network 1, which is a feature
  of that line, not of the address.

Details:

- **Random addresses of the two blocks over HTTP/2:** all 45 accepted the tunnel, one attempt each: 20 in network 1, 20 in
  network 2, 5 in network 3. Data came through 42 of them.
- **Random addresses over HTTP/3:** none of the 20 in network 2. The server refuses in TLS, QUIC code `0x128`.
- **`.1` over HTTP/2:** the TCP connection opens, but an ordinary Cloudflare node answers, not WARP: either a TLS refusal or
  a different key and code 400 to the tunnel request.
- **IPv6, network 3:** `2606:4700:103::2` — 6 over both versions; `2606:4700:103::1` — 6 over HTTP/3 and 0 over HTTP/2. The
  rule is the same as for IPv4.

The rule "the HTTP version depends on the last number of the address" was first described by
[eleutherifer](https://github.com/eleutherifer/LxBox); our measurements in September 2026 and now confirmed it.

### Ports

In networks 2 and 3 all seven ports accepted the tunnel 6 times out of 6: on `162.159.198.2` over both versions, on
`162.159.198.1` over HTTP/3. In network 1 the port matters:

| Port | `162.159.198.2`, HTTP/3 | `162.159.198.1`, HTTP/3 | `162.159.198.2`, HTTP/2 |
|---|---|---|---|
| 443 | 6 | 6 | 6 (5) |
| 8443 | 6 (5) | 6 (5) | 6 (5) |
| 500 | 0 | 0 | 6 |
| 1701 | 0 | 1 (0) | 6 |
| 4500 | 0 | 0 | 6 (4) |
| 4443 | 1 (0) | 0 | 6 (5) |
| 8095 | 0 | 1 (0) | 6 (4) |

On five ports the HTTP/3 handshake in network 1 succeeds and then nothing comes back. So a successful handshake does not yet
mean that the tunnel works. If HTTP/3 connects and stays silent, try ports 443 and 8443, then HTTP/2.

### Server name (SNI)

In network 1 the name matters over HTTP/3 too. With `www.apple.com` on the four working addresses the tunnel opened 24 times
out of 24. With `www.cloudflare.com` it opened 2 times out of 12, and no data came through at all. In network 2
`www.cloudflare.com` gave 12 out of 12.

### HTTP/1.1

`162.159.198.2` answers the tunnel request with `404 Not Found`, `162.159.198.1` refuses already in TLS. Four requests from
each network, the same answer everywhere.

## WireGuard

Plain WireGuard, without obfuscation; networks 2 and 3.

| Address | Port | Network 2 | Network 3 |
|---|---|---|---|
| `162.159.192.1`, `.129`, `.192` | 2408 | 6 | 6 |
| `162.159.195.1`, `.222` | 2408 | 6 | 6 |
| `188.114.97.1`, `188.114.98.1`, `188.114.99.1`, `188.114.99.78` | 2408 | 6 | 6 |
| `188.114.96.1` | 2408 | 6 | **3** |
| one address from each of `8.6.112.0/24`, `8.34.70.0/24`, `8.34.146.0/24`, `8.35.211.0/24`, `8.39.125.0/24`, `8.39.204.0/24`, `8.39.214.0/24`, `8.47.69.0/24` | 2408 | 6 | 6 |
| `162.159.193.1` | 2408 | **0** | **3** |
| `162.159.193.136` | 2408 | **0** | 6 |
| `162.159.192.1` | 500, 1701, 4500 | 6 | 4, 6, 5 |
| `188.114.97.1`, `8.47.69.1` | 500, 1701, 4500 | 6 | 6 |
| `162.159.192.192` | 934, 942, 968, 8319 | 6 | 5, 6, 4, 5 |
| `2606:4700:d0::a29f:c007`, `2606:4700:d1::a29f:c007` | 2408 | — | 6 |

- `engage.cloudflareclient.com` points to `162.159.192.1` and `2606:4700:d0::a29f:c001`.
- Ports 2408, 500, 1701 and 4500 are named by Cloudflare itself in the registration reply. The other ports in the table were
  found by trial.

### Network 1: the test programs and a working node disagree

On this wired line the test programs got almost no answers, although at the same minute the addresses were alive from network 2.
Yet a WARP node of sing-box-lx on the same line works: WireGuard with the AmneziaWG masquerade, `162.159.192.1`, port 2408, 86 ms
on January 2, 2027. This address and port are in the table too.

| Tested with | Masquerade | Network 1 | Network 2, same addresses |
|---|---|---|---|
| the AmneziaWG library of sing-box-lx, 6 addresses, ports 2408 and 500 | yes | 0 of 54 | 18 of 18 |
| our own client program, the whole list of addresses | yes | 1 of 271 | — |
| our own client program, the whole list of addresses | no | 0 of 207 | see the table above |

Why the programs and the node disagree is not known, so the table says nothing about the network itself. MASQUE worked here over
both HTTP versions.

## What registration returns

The official client keeps no list of addresses: the registration server sends the address and the ports.

| | WireGuard | MASQUE |
|---|---|---|
| IPv4 | one of `162.159.192.x` | `162.159.198.2` |
| IPv6 | `2606:4700:d0::a29f:c00x` | `2606:4700:103::2` |
| Ports | 2408, 500, 1701, 4500 | 443, 500, 1701, 4500, 4443, 8443, 8095 |

The MASQUE address was the same in all three networks. The registration API has two names: `api.cloudflareclient.com` and
`api.devices.cloudflare.com`. If the first does not answer, try the second: in network 1 it was the one that worked.

Cloudflare sets `162.159.197.0/24` aside for Zero Trust. It does not take an ordinary registration: `162.159.197.1` and `.2` show
the WARP key but reject the client certificate.

## An exit in another country through NAT64

WARP picks the exit country by the address you come from. Come through a public NAT64 gateway and the exit is in the country of the
gateway. The server address is the gateway prefix followed by the IPv4 of the WARP server: `2a00:1098:2b::1:162.159.198.2`.

| Gateway | Prefix |
|---|---|
| Amsterdam | `2a00:1098:2b::1:` |
| London | `2a00:1098:2c::5:` |
| Helsinki | `2a01:4f9:c010:3f02:64::` |
| Chicago | `2602:fc59:11:64::` |

- A gateway is reachable over IPv6 only. If the network has none, another WARP node set as `detour` provides it.
- **MTU.** When the node behind a gateway runs inside another WARP, packets need headroom. WireGuard with MTU 1280 opened none of 32
  pages, with 1200 all 32. MASQUE with 1300 opened none of 32, with 1150 all 32.
- On the 1.15 line the `handshake_detour` key takes only the MASQUE connection setup through the gateway; the traffic then goes
  directly and the country stays. Through Amsterdam the exit held for the 11 minutes we watched.

## What happens when the network changes

One WARP address is served by many Cloudflare machines, and a WireGuard session lives on one of them. When the port or the network
changes, a packet may reach another machine, and connections break. The official client puts a tag issued by the server into its
packets, and the tag brings them to the right machine.

| Session continued after a port change | With the tag | Plain WireGuard |
|---|---|---|
| a data center with many machines behind the address | 82 of 82 | 16 of 90 |
| a data center with one machine | — | 45 of 45 |

The tag works within one data center. On the 1.15 line it is turned on by the key `"profile": "cloudflare"` of a `wireguard` node
([WireGuard in the format of the official WARP client](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/211-WARP_PROFILE/SPEC.md)).
Measured on December 27, 2026.

## Thanks

Thanks to the author of [warp-ram-router](https://github.com/FrgfA4ftfzTdfyyyr5f6tESD3/warp-ram-router) for the work done: they took the
official WARP client apart from captured packets and wrote the result down. That is where we learned about the session tag and about how
the client gets its addresses and ports. We checked the format against live servers and wrote our own implementation.

## How it was measured

- MASQUE: a separate program on quic-go 0.67.0 with the handshake parameters of sing-box-lx 1.15, server name `www.apple.com`,
  up to 4 seconds per attempt, one connection at a time.
- WireGuard in networks 2 and 3: our own client program; `reserved` taken from the registration. In network 1 also the AmneziaWG
  library of sing-box-lx with the masquerade `ip=quic`, names `www.google.com` and `www.microsoft.com`.
- One short request went through each tunnel. Speed and behavior under load are outside this measurement.

See also: [how MASQUE works](masque-explained.md), [AmneziaWG and obfuscation](amneziawg-explained.md),
[configuration in sing-box-lx](lx-config.md).
