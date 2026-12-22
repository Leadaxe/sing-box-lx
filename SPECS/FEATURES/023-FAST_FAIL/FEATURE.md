# FEATURE 023 — FAST_FAIL — a refusal at once instead of "connected, then dropped"

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature |
| Build tag | — (off by default; a config without the keys behaves as upstream) |
| State | ✅ The checks by settings are in releases since `v1.14.10-lx.57` and `v1.15.0-lx.1-rc.6`. The form `auto` / `ipv6_probe` of the 1.15 line is in the code of `lx-1.15`, not released |

## Purpose

`lx.fast_fail` makes a node refuse at once a connection it cannot carry, so that the application moves to
the next address of the site by itself (IPv6 → IPv4). Two examples: a tunnel without an IPv6 address, and
a proxy node whose server has no IPv6, when the application connects to an IPv6 address.

Without the feature, on the TUN with a `sniff` rule first, the core accepts such a TCP connection and
drops it a moment later; the application counts it as made and does not move. The case came from L×Box
on a phone in a mobile network.

## Controlled parameters

| Key | Values | Default |
|---|---|---|
| `lx.fast_fail` | `true` — `auto` and `ipv6_probe` with their defaults; an object `{auto, ipv6_probe}`, a key not named takes its default; `false` | off, as upstream |
| `lx.fast_fail.auto` | refusals by the settings of the node: `true`, `false` or an object `{ip_version, allowed_ips, network}` with `true` / `false` | `true` when `lx.fast_fail` is on, every check on |
| `lx.fast_fail.ipv6_probe` | refusals by a probe of IPv6 through the node: `true`, `false` or an object `{exclude, addresses, ttl, timeout}` | `true` when `lx.fast_fail` is on: `exclude` `[wireguard, openvpn-client, openconnect, masque-client]`, `addresses` `[2606:4700:4700::1111, 2001:4860:4860::8888, 2400:3200::1, 1.1.1.1, 8.8.8.8, 223.5.5.5]`, `ttl` `30m`, `timeout` `5s` |
| `tcp_lookahead` of the `sniff` action in `route.rules` | `true` — the checks of `lx.fast_fail`; an object `{ip_version: [4, 6], allowed_ips, network}` that narrows them; `false` | off: the early pass of TCP stops at `sniff` |

The recommended form for the project's clients is `"lx": {"fast_fail": true}` with
`"tcp_lookahead": {"ip_version": [6]}` on the `sniff` rule. The list `ip_version` sets which IP
versions of TCP go on past `sniff`; the others stop there. `tcp_lookahead` only narrows
`lx.fast_fail`: a check that `lx.fast_fail` lacks is a load error. The form of the 1.14 line,
`lx.fast_fail: {ip_version, allowed_ips}`, does not load on 1.15.

## Inputs

- The first packet of a new TCP or UDP flow on the TUN, in the `auto_redirect` queue, or from a
  peer of a tunnel endpoint.
- The settings of the outbounds: the addresses and `allowed_ips` of tunnels, the networks a node
  carries; for tunnels whose addresses come from the server, the addresses of the current
  session; for Tailscale, the routes of the current network map; for `direct`, the addresses of
  the interface it goes out through.
- The marks of the IPv6 probe: whether a public IPv6 address answered through the node.

## Outputs

- TCP: a reset in answer to the first packet, before the handshake — "connection refused".
- UDP: ICMP port unreachable from the destination address.
- One `debug` log line per refusal, with the outbound and the reason.
- A refusal is counted at the routing rule that led to the outbound.

## Data flow

1. The first packet of a flow goes through the routing rules in the early pass.
2. Where a rule or the end of the rules names an outbound, the outbound is judged: no address of
   the destination's IP version, the destination outside `allowed_ips`, TCP or UDP the node does not
   carry, a public IPv6 destination through a node whose probe found no IPv6 → refusal.
3. A TCP flow meeting a `sniff` rule with `tcp_lookahead` goes on through the rules without a
   name. A `reject` rule that matches without a name refuses; the outbound refuses by its
   checks; everything else ends in "accept".
4. An accepted flow goes to the main pass unchanged: sniffing, rules by name, dialling.

## Rules and guarantees

- Without `lx.fast_fail` everything is as upstream, UDP included.
- The feature only adds refusals; it never accepts what was refused and never sends packets
  anywhere new.
- `auto` takes its facts from the settings: no probes, no dials; a sleeping or lazily built
  tunnel is not woken.
- `ipv6_probe` runs in the background and only through a node that has just carried traffic: a TLS
  handshake with several public IPv6 and IPv4 addresses at once. An answer over IPv6 — the node
  carries IPv6; an answer over IPv4 only — it does not; no answer at all is no verdict, and the
  probe is repeated later. Until the first verdict a proxy node refuses public IPv6; `direct` and
  endpoints pass it.
- A verdict of the probe ages by `ttl`; for `direct` and endpoints it is also dropped when the
  network under the node changes.
- A tunnel whose addresses are not known yet (no session) is never refused.
- A group that picks a node per connection is refused only if all its members would refuse.
- TCP after `tcp_lookahead` always stays a stream for sniffing and rules by name.

## Boundaries

- It acts only where the early pass runs: TUN, the `auto_redirect` queue, tunnel peers. Proxy
  inbounds (`mixed`, `socks`, `http`) do not change.
- By their settings refuse WireGuard and AmneziaWG (WARP over WireGuard included), OpenVPN,
  OpenConnect, `masque-client` (WARP over MASQUE included), Tailscale (by its routes), `direct`
  (by the addresses of its interface), SOCKS4 and any node that does not carry the network of the
  flow. The other proxy nodes refuse only IPv6 and only by the probe.
- The probe judges only public IPv6 destinations.
- `masque-client` refuses only by IP version, without `allowed_ips`: the routes its server
  advertises are not in the config. A WARP node with both registration addresses in `address`
  is never refused.
- A UDP flow whose sniffing needs more than the first datagram (a QUIC ClientHello in two
  packets) is accepted.
- An application that keeps an unconnected UDP socket does not see the ICMP refusal.
- ICMP flows are not judged.
- A `reject` rule keeps its flood counter: past 50 matches of a line in 30 s without `no_drop` it
  drops silently; a refusal of an outbound by fast-fail does not pass that counter.
- With `tcp_lookahead` rules by name are not seen: a flow that the main pass would route by name
  elsewhere can be refused by a `reject` rule or by the final outbound. For IPv6 the application
  moves to IPv4. With the lookahead for IPv4 a config "allowed by a list of domains, the rest is
  rejected" stops letting IPv4 through, so the recommended form is for IPv6 only. In such a config
  a `sniff` line without `tcp_lookahead` before the final `reject` is a boundary: the lookahead
  stops there, the rules by name stay with the main pass ([ALGORITHM](../../TASKS/187-FAST_FAIL/ALGORITHM.md) §6.1, S20).

## Tasks of the feature

| Task | What it did | Status |
|---|---|---|
| [187 — FAST_FAIL](../../TASKS/187-FAST_FAIL/SPEC.md) | The `lx.fast_fail` block, the `tcp_lookahead` key, the formal [ALGORITHM.md](../../TASKS/187-FAST_FAIL/ALGORITHM.md) | I |

## Documentation

[docs-lx/lx-connection-path.md](../../../docs-lx/lx-connection-path.md) — the two passes of the rules
and where `lx.fast_fail` acts.

## Maintenance notes

- Upstream changes its early pass often; on every merge check that a `sniff` rule still stops TCP
  there and that a packet port without an address of the version still falls back to
  "accept". If upstream starts refusing such flows itself, the feature is removed.
- Refusals that need no name (`reject ip_version 6`) are better put above `sniff` by the
  generator: they act without the feature and on every outbound type.
