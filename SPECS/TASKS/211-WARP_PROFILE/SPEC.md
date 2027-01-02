# SPEC: 211 — WARP_PROFILE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — `"profile": "cloudflare"` of the endpoint `wireguard`: packets in the format of the official WARP client |
| Status | I (implemented) — the 1.15 line only, in releases since `v1.15.0-lx.1-rc.15`. Checked: tests under `-race`; live WARP on the plate, with the masquerade. Not checked: a phone on a mobile network, WARP over IPv6, a cookie reply in the new format |
| Source | the format was described by the author of [warp-ram-router](https://github.com/FrgfA4ftfzTdfyyyr5f6tESD3/warp-ram-router), who took the official client apart, with thanks for the work done; the owner's decision of 2026-12-28 on the shape of the key and its limits; stands on the NanoPi against live WARP, 2026-12-27 and 2026-12-28 ([HISTORY](HISTORY.md)) |
| Rules | [ALGORITHM.md](ALGORITHM.md) |
| Related | [195](../195-WG_WARP_SESSION_REFUSAL/SPEC.md) (the refusal of a session), [026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) (the bytes `reserved`), [009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) (the masquerade), [204](../204-MASQUE_HANDSHAKE_DETOUR/SPEC.md) |

## Problem

WARP over WireGuard loses its session when the port or the network of the client changes. One WARP address is served by
many Cloudflare machines, a session lives on the one that made the handshake, and a packet from another port reaches
another machine. That one refuses it. The core makes a new handshake within a fraction of a second
([195](../195-WG_WARP_SESSION_REFUSAL/SPEC.md)), but it lands on another machine too: the exit address changes and every
open TCP connection breaks.

The official client puts a tag into its packets. The server gives the tag in the answer to the handshake, and it leads
the packet to the right machine from any port.

| Session went on after a change of the port, live WARP | With the tag | Usual packets |
|---|---|---|
| without the masquerade | 82 of 82 | 16 of 90 in Marseille, 45 of 45 in Tel Aviv |
| with the AmneziaWG masquerade | 45 of 45 | 22 of 45 |

## Behaviour

- The endpoint `wireguard` takes one new key, `profile`. Its only value is `cloudflare`; any other is an error of loading.
- With the key the node sends its packets in the format of the official client and takes the tag from the server. There
  is nothing else to write: the tag has no key.
- A server that answers the handshake in the usual format, without a tag, gets usual packets for that session.
- The AmneziaWG masquerade (`jc`/`jmin`/`jmax`, `i1`–`i5`, `ip`/`id`/`ib`) works together with the key. WARP does not
  understand changed `s1`–`s4` and `h1`–`h4`; the core does not check them.
- Without the key nothing changes, not a byte on the wire. The core never turns the format on by itself.
- The key needs no build tag.

## What the user notices

After a change of the network inside the same data centre of Cloudflare the open connections through WARP go on, and the
exit address stays. The handshake no longer begins with `01 00 00 00`. Speed, MTU and the length of the packets stay.

## Limits

- The tag works inside one data centre. A network that leads to another one (another country, a VPN underneath) still
  gives a new session and a new exit address.
- The tag holds the node on its machine even when that machine misbehaves: pings go and new connections do not. Seen
  twice in 27 minutes and 75 seconds on 2026-12-27. The core has no way out of it; a restart of the node gives another machine.
- Two initiations in a row without an answer count as a sign that the machine is gone: the next one asks for any machine. So a
  longer loss of the link during a handshake may change the exit address and break the connections inside one data centre too.
- Everybody on the path sees the tag, and it survives a change of the port, so the old flow can be tied to the new one.
  The bytes `reserved` of the usual format are seen the same way.
- Two peers of a node both get the format. A server other than WARP does not answer it.
- The key taken out of the config: the server remembers the format of a registration for some time and answers some
  handshakes in the new format (6 of 30 on the stand). A node without `profile` drops such an answer and repeats the
  handshake after 5 seconds. See [ALGORITHM §6](ALGORITHM.md#6-the-line-is-taken-out-of-the-config).

Out of scope, by the owner: a way out of a misbehaving machine, `handshake.detour` for WireGuard, a check of changed
`s1`–`s4` and `h1`–`h4`.

## Acceptance

1. The bytes on the wire match the captures of the stand, both ways.
2. A session goes on after the socket has moved to another port, with AmneziaWG and without, over a socket and over `detour`.
3. A usual answer to the handshake turns the session to the usual format, with `reserved` of the config.
4. A forged `c2` changes neither the tag nor the format.
5. One lost initiation or answer: the repetition has the tag, and the machine stays. Two in a row: the third initiation has a zero tag.
6. A rekey keeps the tag; packets of the old session leave in its own format.
7. WARP's refusal starts a handshake as in [195](../195-WG_WARP_SESSION_REFUSAL/SPEC.md).
8. A node without `profile`: the wire is as before, and a packet costs no new work.
9. An unknown value of `profile` is an error of loading; the key works without `with_awg`.
10. No allocation per packet with `profile`.
11. Live WARP on the plate: openings, changes of the network with an open TCP connection, half an hour with rekeys, sleep,
    speed and CPU against a node without the key.

## Cost of keeping it

| Place | Change |
|---|---|
| `option/wireguard.go` | one field |
| `protocol/wireguard/endpoint.go` | the check of the value, one option of the device |
| `submodules/sing-wireguard` | the option `ShortIndices`: a session number with a zero high byte, in `Options` and `newIndex` |
| `transport/wireguard/warp_format_lx.go` | the format, ours |
| `transport/wireguard/link_lx.go`, `link_heal_lx.go` | calls of it, ours |

**Removal condition:** upstream's `wireguard` endpoint speaks this format itself.
