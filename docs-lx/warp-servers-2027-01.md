# Cloudflare WARP addresses: what works and over which protocol

> 🌐 Русская версия: **[warp-servers-2027-01.ru.md](warp-servers-2027-01.ru.md)**.

Checked on January 1, 2027 from three countries: the Netherlands, Israel and a country with restrictions. You connect to WARP over MASQUE (inside HTTP/3 or HTTP/2) or over WireGuard, and the two use different addresses.

## In short

- **For MASQUE take `162.159.198.2` or `162.159.199.2`, port 443.** They work over both HTTP/3 and HTTP/2.
- `162.159.198.1` and `162.159.199.1` work over HTTP/3 only.
- The other addresses of `162.159.198.0/24` and `162.159.199.0/24` work over HTTP/2 only.
- The most reliable ports: **443 and 8443**.
- Which HTTP version an address accepts does not depend on the country: the result is the same in all three.

🟢 works · 🟡 works with a reservation · 🟠 unreliable or almost does not work · 🔴 does not work

## MASQUE

### Addresses

| Address | HTTP/3 | HTTP/2 | Handshake detour |
|---|---|---|---|
| `162.159.198.2`, `162.159.199.2` | 🟢 yes | 🟢 yes | 🟢 yes |
| `162.159.198.1`, `162.159.199.1` | 🟢 yes | 🔴 no | 🟡 needs a jump server with UDP |
| `162.159.198.0/24`, except `.1` and `.2` | 🔴 no | 🟢 yes | 🔴 no |
| `162.159.199.0/24`, except `.1` and `.2` | 🔴 no | 🟢 yes | 🔴 no |
| `2606:4700:103::2` | 🟢 yes | 🟢 yes | 🟢 yes |
| `2606:4700:103::1` | 🟢 yes | 🔴 no | 🟡 needs a jump server with UDP |

Handshake detour opens the tunnel through another server, the jump server, and then moves it to your line. It always works over HTTP/3, so the addresses that accept HTTP/2 alone do not fit. If the jump server carries UDP, HTTP/3 goes straight through it, and HTTP/3 alone is enough. If it does not, HTTP/3 goes inside a temporary tunnel over HTTP/2, and the address has to accept both versions. The column follows from this rule.

Opening over UDP works from [v1.15.0-lx.1-rc.19](https://github.com/Leadaxe/sing-box-lx/releases/tag/v1.15.0-lx.1-rc.19) on, with the block `handshake`. Earlier builds of the 1.15 line need an address that accepts both versions with any jump server.

**HTTP/3**, port 443, how many times the server opened the tunnel:

| Address | Country with restrictions | Netherlands | Israel |
|---|---|---|---|
| `162.159.198.2` | 🟢 6 of 6 | 🟢 6 of 6 | 🟢 6 of 6 |
| `162.159.199.2` | 🟢 6 of 6 | 🟢 6 of 6 | 🟢 6 of 6 |
| `162.159.198.1` | 🟢 6 of 6 | 🟢 6 of 6 | 🟢 6 of 6 |
| `162.159.199.1` | 🟢 6 of 6 | 🟢 6 of 6 | 🟢 6 of 6 |
| `162.159.198.77` | 🔴 0 of 6 | 🔴 0 of 6 | 🔴 0 of 6 |
| `162.159.198.200` | 🔴 0 of 6 | 🔴 0 of 6 | 🔴 0 of 6 |
| `162.159.199.77` | 🔴 0 of 6 | 🔴 0 of 6 | 🔴 0 of 6 |

**HTTP/2**, port 443, how many times the server opened the tunnel:

| Address | Country with restrictions | Netherlands | Israel |
|---|---|---|---|
| `162.159.198.2` | 🟢 6 of 6 | 🟢 6 of 6 | 🟢 6 of 6 |
| `162.159.199.2` | 🟢 6 of 6 | 🟢 6 of 6 | 🟢 6 of 6 |
| `162.159.198.1` | 🔴 0 of 6 | 🔴 0 of 6 | 🔴 0 of 6 |
| `162.159.199.1` | 🔴 0 of 6 | 🔴 0 of 6 | 🔴 0 of 6 |
| `162.159.198.77` | 🟢 6 of 6 | 🟢 6 of 6 | 🟢 6 of 6 |
| `162.159.198.200` | 🟢 6 of 6 | 🟢 6 of 6 | 🟢 6 of 6 |
| `162.159.199.77` | 🟢 6 of 6 | 🟢 6 of 6 | 🟢 6 of 6 |

**The blocks** were checked by a sample. Over HTTP/2 all 45 random addresses opened the tunnel: 20 from the country with restrictions, 20 from the Netherlands, 5 from Israel. Over HTTP/3 none of 20 did, checked from the Netherlands.

**IPv6** was checked from Israel, only the two addresses in the table, 6 attempts for each HTTP version. Whether the neighbouring addresses work is unknown.

### Ports

| Port | Version | Country with restrictions | Netherlands | Israel |
|---|---|---|---|---|
| **443**, **8443** | HTTP/3 | 🟢 yes | 🟢 yes | 🟢 yes |
| **443**, **8443** | HTTP/2 | 🟢 yes | 🟢 yes | 🟢 yes |
| 500, 1701, 4500, 4443, 8095 | HTTP/3 | 🟠 almost never | 🟢 yes | 🟢 yes |
| 500, 1701, 4500, 4443, 8095 | HTTP/2 | 🟢 yes | 🟢 yes | 🟢 yes |

Start with 443, then try 8443.

### Server name (SNI)

From the country with restrictions the name matters over HTTP/3: with `www.apple.com` the tunnel opened 24 times out of 24, with `www.cloudflare.com` 2 out of 12. From the Netherlands both work.

### What does not work

- **HTTP/1.1:** no tunnel on any address we checked.
- **`162.159.197.1`–`.3`:** Cloudflare Zero Trust addresses, they do not accept an ordinary WARP registration.
- **`162.159.192.1`:** a WireGuard address, it does not answer over MASQUE.

## WireGuard

Port 2408, checked from the Netherlands and Israel.

| Addresses | Result |
|---|---|
| `162.159.192.0/24`, `162.159.195.0/24` | 🟢 work |
| `188.114.96.0/22` | 🟡 work; `188.114.96.1` from Israel every other time |
| `8.6.112.0/24`, `8.34.70.0/24`, `8.34.146.0/24`, `8.35.211.0/24`, `8.39.125.0/24`, `8.39.204.0/24`, `8.39.214.0/24`, `8.47.69.0/24` | 🟢 work |
| `2606:4700:d0::/64`, `2606:4700:d1::/64` | 🟢 work, checked from Israel |
| `162.159.193.0/24` | 🟠 [Zero Trust addresses](https://developers.cloudflare.com/cloudflare-one/team-and-resources/devices/cloudflare-one-client/deployment/firewall/), a regular registration is not always accepted: no data from the Netherlands, every other time from Israel |

- In each block we checked single addresses, 6 attempts each.
- Ports 500, 1701 and 4500 work too: checked on `162.159.192.1`, `188.114.97.1` and `8.47.69.1`.
- This check gave no reliable result for WireGuard from the country with restrictions.

## Registration

| Server | When to take it |
|---|---|
| `api.devices.cloudflare.com` | by default, more often reachable |
| `api.cloudflareclient.com` | as a spare, works in most countries. Did not answer from the country with restrictions |

For MASQUE the registration returned the same in all three countries: `162.159.198.2`, `2606:4700:103::2` and ports 443, 500, 1701, 4500, 4443, 8443, 8095.

## How it was checked

- MASQUE: 6 attempts per address, in two rounds, name `www.apple.com`. Success: the server opened the tunnel.
- WireGuard: 6 attempts per address, without obfuscation. Success: the reply `warp=on` came through the tunnel.
- One short request went through the tunnel. Speed, work under load and mobile networks were not checked.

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
- On the 1.15 line the `handshake.detour` key takes only the MASQUE connection setup through the gateway; the traffic then goes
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

The rule "the HTTP version depends on the last number of the address" was first described by
[eleutherifer](https://github.com/eleutherifer/LxBox), thank you; our measurements in September 2026 and now confirmed it.

See also: [how MASQUE works](masque-explained.md), [AmneziaWG and obfuscation](amneziawg-explained.md),
[configuration in sing-box-lx](lx-config.md).
