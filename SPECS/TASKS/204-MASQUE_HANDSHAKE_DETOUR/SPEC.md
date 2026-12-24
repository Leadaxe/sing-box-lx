# SPEC: 204 — MASQUE_HANDSHAKE_DETOUR

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — a WARP node over HTTP/3 opens its connection through another node and then carries the traffic directly; the exit country is the one of that other node |
| Status | S (specified) — no code; the mechanism and the country are checked by a throwaway build on the board against a live WARP on 2026-12-24 ([ALGORITHM](ALGORITHM.md), section 8) |
| Source | the owner's decision of 2026-12-24 ([HISTORY](HISTORY.md)); the idea is `--handshake-via` of [Aether](https://github.com/CluvexStudio/Aether/wiki/Exit-country) |
| Logic | [ALGORITHM.md](ALGORITHM.md) is the source of truth for the rules; this file retells them |
| Lines | 1.15 only (the `masque-client` endpoint) |
| Related to | [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) (the endpoint and its sleep), [196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md), [197](../197-MASQUE_PATH_PROBE/SPEC.md), [203](../203-MASQUE_STATUS/SPEC.md) (the status call) |

## Problem

What a person sees: WARP gives an exit in the person's own country, although the traffic already
leaves the country to reach Cloudflare. Sites treat the person as a local visitor. A proxy node
abroad gives the right country, but all the traffic then goes through that node: it is slow,
metered or carries TCP only.

WARP ties the exit country to the address a connection was opened from and does not review it
when the connection moves to another address. A connection opened from abroad and then moved to
the person's own line keeps the foreign country, and the traffic no longer goes through the
proxy node.

Measured from a home line in Israel: without the key the exit is in Israel; with a helper in
Italy, France, the Netherlands, Germany, Britain, Finland or the USA the exit is in that country
and stays there (30 minutes checked).

## Behaviour

```json
{
  "type": "masque-client",
  "tag": "warp",
  "profile": "cloudflare",
  "private_key": "…",
  "handshake_detour": "de-node"
}
```

`de-node` is any outbound, group or endpoint of the same config that carries TCP: vless, trojan,
socks, http and so on. It is the helper.

On every opening of the tunnel the endpoint:

1. opens a temporary tunnel to the same server over HTTP/2 through the helper, with the same
   credentials;
2. opens its own connection over HTTP/3 inside that temporary tunnel and asks for the tunnel;
3. waits up to 1 s for the first large packet of WARP, moves this connection to the direct line
   and waits there for the answer to a DNS query sent through the tunnel (`cloudflare.com` to
   `1.1.1.1`);
4. closes the temporary tunnel and starts carrying traffic.

An opening took 0.7–1.0 s with a helper in Europe and about 2 s with one in the USA, plus the
wait of step 3. The helper is used only for that time. An opening happens at the start, after a break,
after a network change and every time the endpoint wakes from sleep, so the helper has to stay
reachable.

- **No helper, no tunnel.** If the helper cannot be dialed, the temporary tunnel does not open or
  the move gets no answer, the opening fails with an error. The endpoint never opens the tunnel
  directly instead: a silent exit from the person's own country is worse than a failure. It
  retries by the usual rule, 1 s doubling to 1 min. In a urltest group the other nodes are used.
- **HTTP/3 only.** With the key the endpoint does not go to HTTP/2 or HTTP/1.1.
- **IPv4 only** for the address of the server; a domain is resolved to IPv4.
- A chain does not put a `detour` on an endpoint with the key and names it in its list of
  changes as left out.
- The temporary tunnel is not a node: it has no tag and is seen in no group, status or check.
- The key works only together with `profile: cloudflare`: the effect is a property of
  Cloudflare. Without `profile: cloudflare` the key is a load error, also when the same WARP
  keys are written in full.
- Without the key nothing changes.

Load errors: the tag names nothing; the helper is the endpoint itself or goes through it;
`detour` on the same endpoint; `version` 1 or 2; `server` is an IPv6 literal; the endpoint has
no `profile: cloudflare`.

## Limits

- **Checked from one home line.** Aether says the helper has to reach the same Cloudflare
  location as the person's line. From the board it did not: the line reaches WARP in Marseille,
  and helpers of nine other locations worked. Other providers, other countries and a mobile
  network are not checked.
- **The traffic goes to the helper's country inside Cloudflare.** A far helper is slower:
  10 MB took 1.5–1.8 s without the key, 1.7–2.0 s with a helper in Europe and 3.7–4.3 s with one
  in the USA.
- UDP to the server has to pass on the direct line, and the server has to answer over HTTP/2
  too: `162.159.198.1` does not, `162.159.198.2` does.
- TCP over IPv6 uses small segments (12–14% more packets, as in
  [197](../197-MASQUE_PATH_PROBE/SPEC.md)) until two things are seen: the large packet of WARP
  before the move and a large datagram on the direct line after it. On a line that does not
  pass large datagrams, and when the packet of WARP did not come in 1 s, the segments stay
  small until the end of the connection, and UDP over IPv6 with large datagrams does not pass.
- The config the core prints with `GetEffectiveConfig` does not load back with the key: the
  short form `profile` is expanded there. It is for reading; `GetRunningConfig` gives the
  config to load.
- An `on_demand` helper is kept awake while the endpoint with the key exists.
- **What the core sends by itself.** During the move, a DNS query for `cloudflare.com`, type A,
  to `1.1.1.1` through the tunnel: one at once and one every 450 ms until the answer, at most
  12 per opening. The answers do not reach the applications; the source ports are 20000–31999,
  apart from the ports of connections.
- The behaviour belongs to Cloudflare and may change without notice. Then the node fails or the
  country becomes the person's own; the core does not check the country.
- A helper that needs this endpoint, a `detour` together with the key, Psiphon or any built-in
  helper, the 1.14 line: not in this task.

## Status and log

`GetMasqueStatus` ([203](../203-MASQUE_STATUS/SPEC.md)) gets one field, `handshakeDetour`: the
tag of the helper the current tunnel was opened through; empty without the key or unless `state`
is `up`. A failed opening is in `lastError` with the texts below.

| Event | Level |
|---|---|
| `handshake detour <tag>: carrier open` | DEBUG |
| `handshake through <tag> done, moving to the direct line` | DEBUG |
| `moved to the direct line, <local> -> <server>` | INFO |
| `handshake detour <tag>: <cause>` — the helper or the temporary tunnel | ERROR, as any failed opening |
| `handshake through <tag>: <cause>` | ERROR |
| `move to the direct line: no answer; UDP to the server may be blocked` | ERROR |

## Acceptance

1. The load errors of the config, one test each.
2. Loopback, a `masque-server` over HTTP/2 and HTTP/3 and a socks helper: the tunnel opens, the
   server sees the HTTP/3 connection first from the address of the temporary tunnel and then from
   the direct socket; the temporary tunnel is closed after the move; traffic passes.
3. The helper refuses connections: the opening fails, no packet leaves the direct socket for the
   server, the error names the helper.
4. The direct socket is dropped by a relay: the opening fails with the move error, the temporary
   tunnel and the connection are closed.
5. Sleep and wake, a network change, also in the middle of an opening: a new opening goes
   through the helper again.
6. The helper accepts the connection and says nothing: the opening fails at its deadline. A
   server that is not WARP answers the temporary tunnel: it is opened again, up to 3 tries.
7. The large datagram comes before the move: full MSS; it does not: small MSS until the end of
   the connection, whatever comes to the direct line; full MSS only after a large datagram on
   the direct line too.
8. A chain leaves the endpoint with the key out and names it.
9. Without the key the endpoint dials as before: the existing tests of the package pass unchanged.
10. On the board against a live WARP: the time of 20 openings with the key, and a start without
   the key on a healthy network no slower than before the task. A helper abroad: `loc` without the key and with it, `colo`
   in both; `loc` every 5 minutes for 30 minutes; a download through the tunnel with the helper
   stopped after the move; the helper stopped before the opening — no tunnel and no datagram to
   the server from the direct line; wake from sleep with the helper up and down.

## Related

- [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) — the endpoint `masque-client`, the WARP
  profile and the sleep.
- [197](../197-MASQUE_PATH_PROBE/SPEC.md) — the MSS rule; a connection opened with the key
  gets its sign before the move instead.
- [203](../203-MASQUE_STATUS/SPEC.md) — the status call that gets the new field.
