# SPEC: 197 — MASQUE_PATH_PROBE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — a `masque-client` endpoint finds out that the path does not carry full-size packets over HTTP/3 and moves the tunnel to HTTP/2 ([issue #101](https://github.com/Leadaxe/sing-box-lx/issues/101)) |
| Status | I (implemented) — in `lx-1.15`, not released; [ALGORITHM.md](ALGORITHM.md) is approved by the owner 2026-12-22. Checked: unit tests of the rules and the scenarios with substituted time, an endpoint from a config on a loopback HTTP/3 and HTTP/2 server, under `-race`. There the tight path is a server that does not answer the full-size ping. On the board against a live WARP 2026-12-22, build `7d0fa6639`: acceptance 10, and the verdict "fine" on an ordinary path. Not checked: the list of three targets of acceptance 9 on this build |
| Source | the owner's decisions of 2026-12-21 ([HISTORY](HISTORY.md)); a measurement on a path with MTU 1280 |
| Logic | [ALGORITHM.md](ALGORITHM.md) is the source of truth for the rules; this file retells them |
| Lines | 1.15 (`lx-1.15`) only |
| Depends on | [196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md): the full-size ping must fit the HTTP/3 limit |

## Problem

What the user sees: the node connects over HTTP/3 and looks alive, DNS and
small requests work, pages do not load and downloads hang. With HTTP/2 forced by
hand everything works on the same network.

Over HTTP/3 one inner IP packet is one QUIC datagram, and a datagram cannot be
split. On a path with a small MTU (a VPN under the tunnel, some mobile and PPPoE
links) the full-size ones do not get through. Over HTTP/2 the packets go in a
TCP stream, which fits itself to the path.

The endpoint leaves HTTP/3 only when the HTTP/3 connection cannot be set up. A
connection that is set up but too tight stays forever.

Measured with `mtu: 1280`, pings through the tunnel, 3 attempts each:

| Path | Version | Small ping | 1280-byte ping |
|---|---|---|---|
| tight (MTU 1280 under the tunnel) | HTTP/3 | 3/3 | 0/3 |
| tight | HTTP/2 | 3/3 | 3/3 |
| ordinary | HTTP/3 | 3/3 | 3/3 |
| ordinary | HTTP/2 | 3/3 | 3/3 |

The same for three targets, `172.16.0.1` (WARP answers on it inside the tunnel)
among them.

## Behaviour

After the tunnel comes up over HTTP/3 the endpoint pings the targets through it:
a small packet and a packet of the full MTU of the tunnel, 3 attempts each. For
WARP the full-size packet is at least 1310 bytes, also with `mtu` 1280 and 1300:
an answer of that size needs the same path as a download over IPv6
([below](#warp-the-path-ipv6-downloads-need)).

| Small ping | Full-size ping | Verdict | What the endpoint does |
|---|---|---|---|
| came back | came back | the path is fine | stays on HTTP/3 |
| came back | did not | the path is tight | reopens the tunnel over HTTP/2 |
| did not, from any target | — | no verdict | stays on HTTP/3, repeats the probe |

- All targets are pinged at once. The verdict is taken from the first target in
  list order that answered the small ping.
- Without a verdict the probe is repeated twice: when any packet arrives from
  the tunnel, and 15 seconds after that repeat. Then it is quiet.
- A verdict, and the end of the repeats, hold until the network changes or the
  core restarts.
- The probe runs only where the endpoint may leave HTTP/3: `version` 3 or unset,
  and `disable_version_fallback` not set. With `version: 2`, or with
  `disable_version_fallback: true`, there is no probe.
- The tunnel carries traffic while the probe runs.

## WARP: the path IPv6 downloads need

On a path narrower than 1361 bytes (1381 for an IPv6 server) TCP over IPv6 through
WARP over HTTP/3 hangs: the connection opens, large packets do not come. WARP drops
them itself, with any `mtu`. IPv4 passes there. An echo reply of 1280 bytes passes
too, from 1331, so a probe with a ping of 1280 said "fine". Measured on the board,
2026-12-22, `mtu` 1280, 0.3 MB from three servers:

| Path | IPv6 | IPv4 |
|---|---|---|
| 1331, 1332, 1350, 1360 | 0/3 each | 2/2 each |
| 1361, 1362, 1380, 1500 | 3/3 each | 2/2 each |

The sizes of the ping and of the first QUIC packet that follow from it are in
[ALGORITHM 2.1](ALGORITHM.md#21-the-ping-and-the-quic-packet-for-warp). What the
probe says, IPv4 server:

| Path | `mtu` 1280 and 1300 | TCP over IPv6 | The verdict |
|---|---|---|---|
| up to 1360 | tight | hangs | right |
| exactly 1361 | fine in 3 runs of 3 | passes | right in the runs; by the calculation it can be tight for nothing, when the packet number of the answer has two bytes |
| from 1362 | fine | passes | right |

- With `mtu` above 1310 the ping is `mtu` itself and needs a path of `mtu` + 51. On a path
  from 1361 to `mtu` + 50 the verdict is tight, though TCP downloads pass there: WARP
  lowers their packets. Packets of the full `mtu`, UDP for example, do not pass. This
  is the owner's rule "the whole mtu" and has not changed: 1361–1410 for `mtu` 1360,
  1361–1458 for 1408 and more. On the board, `mtu` 1360 on a path of 1400: the verdict
  is tight 3/3, while without the probe 1 MB passes over HTTP/3 both ways, IPv4 and
  IPv6, 3/3. Over HTTP/2 it passes too. A path too tight for IPv6 is found with any `mtu`.
- The first QUIC packet is 1352 bytes instead of 1331 with `mtu` 1280, and one byte more
  with 1300. Where outer packets are not fragmented (`udp_fragment: false`) or the network
  drops their fragments, the HTTP/3 connection needs a path of 1380, so with `mtu` 1280 on
  a path of 1359–1379 the node goes over HTTP/2 from the start. On the board, fragments
  dropped, path 1370: HTTP/2 after 6.9 s instead of HTTP/3 after 2.0 s, downloads pass; on
  1380, HTTP/3. A node with 1300 does the same without a probe.
- An `initial_packet_size` below 1352 in the config leaves the ping at `mtu`: with
  `mtu` 1280 a path of 1331–1360 is not found.
- An endpoint without an IPv6 address, without a probe, over HTTP/2, or of a server
  other than WARP is not affected.

The probe on the board, 2026-12-22, one IPv6 target, 1 MB from proof.ovh.net after the
verdict, 3 runs per cell; every download passed, 0.6–1.3 s:

| Path | `mtu` 1280 | `mtu` not set, 1300 |
|---|---|---|
| 1340, 1360 | tight, HTTP/2 | tight, HTTP/2 |
| 1361, 1362 | — | fine, HTTP/3 |
| 1370, 1379, 1381, 1400, 1500 | fine, HTTP/3 | fine, HTTP/3 |
| 1380, 1400 with `udp_fragment: false` | — | fine, HTTP/3 |

`mtu` 1440 on a path of 1500: fine, 3/3. Without the probe, a path of 1360: IPv6 hangs with
both; 1361 and 1370: passes with both.

## Config

Shared by all `masque-client` endpoints, in the root `lx` block:

```json
"lx": {
  "masque": {
    "path_probe": {
      "enabled": true,
      "targets": ["10.0.0.1", "172.16.0.1", "2606:4700:4700::1111"]
    }
  }
}
```

In an endpoint, replacing the shared list:

```json
{
  "type": "masque-client",
  "tag": "office",
  "path_probe": { "targets": ["10.0.0.1"] }
}
```

| Key | Meaning |
|---|---|
| `lx.masque.path_probe.targets` | IP addresses to ping, in the order of preference. The default for every endpoint without a list of its own |
| `lx.masque.path_probe.enabled` | `false` turns the probe off for the endpoints that use the shared list |
| `path_probe.targets` in an endpoint | the endpoint's own list; the shared one is not used |
| `"path_probe": false` in an endpoint | no probe for this endpoint |

- No list in either place: no probe.
- No address is built into the core. A tunnel does not announce the address of
  its far end, so the one who writes the config names the targets; L×Box and the
  launcher write the list above for their users.
- A target inside the tunnel's own network keeps the probe working where there
  is no internet behind the tunnel.

## Log

| Event | Level |
|---|---|
| the tunnel is reopened over HTTP/2 by the verdict: `path is too tight for HTTP/3, reopening over HTTP/2` | WARN |
| the probe passed: `path probe passed, staying on HTTP/3` | DEBUG |
| no verdict, repeat 1 is ahead: `path probe has no verdict, repeating after the next inbound packet` | DEBUG |
| no verdict, repeat 2 is ahead: `path probe has no verdict, repeating 15s after the previous repeat` | DEBUG |
| no verdict, no repeats are left: `path probe has no verdict, no more repeats` | DEBUG |
| a repeat: `path probe: repeat 1`, `path probe: repeat 2` | DEBUG |
| the tunnel has no address family of any target in the list: `path probe has no target of an address family of the tunnel` | DEBUG |

## Not covered

- An endpoint held on HTTP/3 (`disable_version_fallback: true`) on a tight path.
- Profiles in `lx.masque` with a default list per service: postponed until the
  first server other than WARP (the owner, 2026-12-21).
- The 1.14 line.

## Acceptance

1. A stand with a path of MTU 1280 under the tunnel, a list with one target: the tunnel comes up over HTTP/3, the log has the WARN line, the tunnel is reopened over HTTP/2, a 1 MB download passes.
2. The same stand, an ordinary path: the endpoint stays on HTTP/3, a DEBUG line that the probe passed.
3. The first target is silent, the second answers: the verdict is taken from the second.
4. Every target is silent: no verdict; a repeat after the first packet from the tunnel, one more 15 seconds later, then none.
5. After a verdict "tight" a reconnect goes over HTTP/2 at once; after a network change the endpoint tries HTTP/3 and probes again.
6. `version: 2`; `disable_version_fallback: true`; no list; `"path_probe": false`; `enabled: false` with the shared list — no ping is sent.
7. An endpoint's list replaces the shared one.
8. A target that is not an IP address is a config error naming the key.
9. Against a live WARP on the board with the list from "Config": the verdict "fine", the endpoint stays on HTTP/3.
10. Against a live WARP, `mtu` 1280 and unset, paths from 1340 to 1500: "tight" up to 1360, "fine" from 1362, and after the verdict 1 MB passes over IPv4 and IPv6.

## Related

- [196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md) — the MTU limit over HTTP/3.
- [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) — the endpoint `masque-client` with the WARP layer.
- [098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md) — the root `lx` block.
