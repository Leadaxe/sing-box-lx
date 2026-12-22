# FEATURE 023 — FAST_FAIL — a refusal at once instead of "connected, then dropped"

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature |
| Build tag | — (off by default; a config without the keys behaves as upstream) |
| State | ✅ In releases of the 1.14 line since `v1.14.10-lx.57`. The 1.15 line adds `auto` and `ipv6_probe`: in the code of `lx-1.15`, not released |

This branch is the 1.14 line. What exists only on the 1.15 line stands in its own subsection of the
parameters and is marked "1.15 line" elsewhere.

## Purpose

`lx.fast_fail` makes a tunnel refuse at once a connection it cannot carry by its settings, so that the
application moves to the next address of the site by itself (IPv6 → IPv4). An example is a tunnel
without an IPv6 address and an application that connects to one.

Without the feature, on the TUN with a `sniff` rule first, the core accepts such a TCP connection and
drops it a moment later; the application counts it as made and does not move. The case came from L×Box
on a phone in a mobile network.

## Controlled parameters

### The 1.14 line

| Key | Values | Default |
|---|---|---|
| `lx.fast_fail` | `true` — both checks; an object `{ip_version, allowed_ips}` with `true` / `false`; `false` | off, as upstream |
| `tcp_lookahead` of the `sniff` action in `route.rules` | `true` — the checks of `lx.fast_fail`; an object `{ip_version: [4, 6], allowed_ips}` that narrows them; `false` | off: the early pass of TCP stops at `sniff` |

The recommended form for the project's clients is `"lx": {"fast_fail": true}` with
`"tcp_lookahead": {"ip_version": [6]}` on the `sniff` rule. The list `ip_version` sets which IP
versions of TCP go on past `sniff`; the others stop there. `tcp_lookahead` only narrows
`lx.fast_fail`: a check that `lx.fast_fail` lacks is a load error.

### The 1.15 line

This core does not accept these keys: `auto` and `ipv6_probe` are an unknown-key load error here.

| Key | Values | Default |
|---|---|---|
| `lx.fast_fail` | `true` — everything by default; an object `{auto, ipv6_probe}`, a key not named takes its default; `false`. The flat object of the 1.14 line is a load error | off, as upstream |
| `lx.fast_fail.auto` | `true`; `false`; an object `{ip_version, allowed_ips, network}` with `true` / `false` | `true` |
| `lx.fast_fail.ipv6_probe` | `true`; `false`; an object `{exclude, addresses, ttl, timeout}` | `true`: `exclude` `[wireguard, openvpn-client, openconnect, masque-client]`, `addresses` `[2606:4700:4700::1111, 2001:4860:4860::8888, 2400:3200::1, 1.1.1.1, 8.8.8.8, 223.5.5.5]`, `ttl` `30m`, `timeout` `5s` |
| `tcp_lookahead` | the object also takes `network` | as on 1.14 |

The recommended form is the same; its `ip_version` list also brings the IPv6 probe.

## Inputs

- The first packet of a new TCP or UDP flow on the TUN, in the `auto_redirect` queue, or from a
  peer of a tunnel endpoint.
- The settings of the tunnel outbounds: their addresses and `allowed_ips`; for tunnels whose
  addresses come from the server, the addresses of the current session.

## Outputs

- TCP: a reset in answer to the first packet, before the handshake — "connection refused".
- UDP: ICMP port unreachable from the destination address.
- One `debug` log line per refusal, with the outbound and the reason.
- A refusal is counted at the routing rule that led to the outbound.

## Data flow

1. The first packet of a flow goes through the routing rules in the early pass.
2. Where a rule or the end of the rules names an outbound, the outbound is judged: no address of
   the destination's IP version, or the destination outside `allowed_ips` → refusal.
3. A TCP flow meeting a `sniff` rule with `tcp_lookahead` goes on through the rules without a
   name. A `reject` rule that matches without a name refuses; the outbound refuses by its
   checks; everything else ends in "accept".
4. An accepted flow goes to the main pass unchanged: sniffing, rules by name, dialling.

## Rules and guarantees

- Without `lx.fast_fail` everything is as upstream, UDP included.
- The feature only adds refusals; it never accepts what was refused and never sends packets
  anywhere new.
- On the 1.14 line, and for `auto` of the 1.15 line, the facts come from the settings and the host state: no probes,
  no dials; a sleeping or lazily built tunnel is not woken.
- The IPv6 probe of the 1.15 line goes through a node only after real traffic through it: an
  unprobed node refuses IPv6 and is probed in the background; the mark of a proxy node lives
  until `ttl` ages it or the config is reloaded, of `direct` and of tunnels also until the network
  changes.
- A tunnel whose addresses are not known yet (no session) is never refused.
- A group that picks a node per connection is refused only if all its members would refuse.
- TCP after `tcp_lookahead` always stays a stream for sniffing and rules by name.

## Boundaries

- It acts only where the early pass runs: TUN, the `auto_redirect` queue, tunnel peers. Proxy
  inbounds (`mixed`, `socks`, `http`) do not change.
- On the 1.14 line only WireGuard and AmneziaWG (WARP over WireGuard included), OpenVPN and
  OpenConnect refuse. `direct`, proxy protocols, the `masque` outbound, `tailscale`, `chain` do
  not. On the 1.15 line the upstream `masque-client` endpoint (WARP over MASQUE included) refuses
  as well, and `auto` adds `direct` by its interface, `socks` 4/4a, `tailscale` by its routes and
  outbounds without UDP; the probe judges any node outside `exclude`.
- On the 1.15 line `masque-client` refuses only by IP version, without `allowed_ips`: the routes its server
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
