# SPEC: 204 — MASQUE_HANDSHAKE_DETOUR

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — a WARP node over HTTP/3 opens its connection through another node and then carries the traffic directly; the exit country is the one of that other node |
| Status | S (specified) — the code is in `lx-1.15`, released since `v1.15.0-lx.1-rc.10`, O15 since `rc.11`, O17 since `rc.14`, its turns since `rc.15`, O18 since `rc.18`, the turns that forget with the network and go on inside a series go into `rc.19`, the UDP path and the block `handshake` are not released; checked on the board against a live WARP on 2026-12-24, 2026-12-27 and 2026-12-28, the early order with a trial build against Cloudflare Zero Trust on 2026-12-30 ([ALGORITHM](ALGORITHM.md), section 8) |
| Source | the owner's decision of 2026-12-24 ([HISTORY](HISTORY.md)); the idea is `--handshake-via` of [Aether](https://github.com/CluvexStudio/Aether/wiki/Exit-country) |
| Logic | [ALGORITHM.md](ALGORITHM.md) is the source of truth for the rules; this file retells them |
| Lines | 1.15 only (the `masque-client` endpoint) |
| Related to | [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) (the endpoint and its sleep), [196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md), [197](../197-MASQUE_PATH_PROBE/SPEC.md), [203](../203-MASQUE_STATUS/SPEC.md) (the status call) |

In the texts of this task "helper" means the jump server: the node `handshake.detour` opens the tunnel through.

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
  "handshake": { "detour": "de-node" }
}
```

`de-node` is any outbound, group or endpoint of the same config: vless, trojan, socks, http and so on. It is the helper. One that
carries TCP alone is enough.

| Key of the block `handshake` | Values |
|---|---|
| `detour` | the tag of the helper |
| `mode` | the way through the helper. Absent or `"auto"`: its UDP first, a temporary tunnel over HTTP/2 when that does not work. `"h3"`: UDP alone, a helper without it gives an error and no tunnel. `"h2"`: the temporary tunnel at once |
| `warmup` | the handshake on the direct line before the move, below: absent or `"auto"`, `true`, `false` |

`mode` and `warmup` mean nothing without `detour`. The old keys `handshake_detour` and `handshake_detour_warmup` are read as `handshake.detour` and
`handshake.warmup`, with a WARN line for each at load, for two pre-releases after the one with the block. Together with the block they are a load error. The
config the core prints has the block alone.

On every opening of the tunnel the endpoint:

1. opens its own connection over HTTP/3 to the server through the UDP of the helper and asks for the tunnel. When the helper's UDP does not
   open in 5 s, brings nothing in 2 s or the server does not open the tunnel, the endpoint goes to step 2 at once and remembers it
   for 1 hour or until the network changes, unless the temporary tunnel does not open either: then the helper is down, and the next attempt begins with UDP again. A helper that does not name UDP is not asked.
   In the same way, at once and remembered for an hour, it goes to step 2 when the tunnel over UDP has opened and the move of step 3
   got no answer in 5 s: some of the servers of Cloudflare behind one address get no packets from the direct line when the
   connection was opened over UDP from another place, and a connection opened inside the temporary tunnel comes to those that do.
   When there is no answer after the temporary tunnel either, the direct line is to blame: the opening fails, the error names both
   paths, the memory ends. With `handshake.mode: "h3"` there is no such change, the error comes at once;
2. only then opens a temporary tunnel to the same server over HTTP/2 through the helper, with the same
   credentials, and its own connection over HTTP/3 inside that;
3. waits up to 1 s for the first large packet of WARP, makes a handshake with the same server on the direct line
   (below), moves this connection there and waits for the answer to a DNS query sent through the tunnel (`cloudflare.com` to
   `1.1.1.1`);
4. closes the way through the helper and checks with the same query that WARP has verified the new address of the
   connection. Until then WARP sends next to nothing to it. Not verified: the tunnel is opened again at once, at
   most twice, then the opening has failed;
5. waits up to 1 s for a large packet of WARP on the direct line. It
   came: the tunnel is open and carries traffic. It did not: the direct line does not pass large
   packets. The endpoint remembers that, closes the connection and opens the tunnel once more, at once
   and in the narrow mode: no large packets, no waits of steps 3 and 5. When the packet of step 3 did
   not come, step 5 has no wait either, and nothing is remembered.

The narrow mode holds for 1 hour or until the network changes, then the next opening tries the usual way
again. Until the tunnel is open `state` is `connecting` and no traffic goes.

Until the tunnel was open it took 1.00 s with a helper in Italy (1.13 s at worst) on an ordinary line,
against 0.26 s without the key; with a helper in the USA 2–3 s. The handshake
on the direct line came after these numbers and adds one round trip to WARP: 130 ms at the median on the board, 65 ms on a
network with a filter. On a line that does not pass large
packets the first opening after a network change, and the first after the hour, is two openings: 3.12 s
(9.61 s at worst) against 0.28 s. The helper is used only for that time. An opening happens at the start, after a break,
after a network change and every time the endpoint wakes from sleep, so the helper has to stay
reachable.

- **No helper, no tunnel.** If the helper cannot be dialed, neither way through it opens or
  the move gets no answer, the opening fails with an error. The endpoint never opens the tunnel
  directly instead: a silent exit from the person's own country is worse than a failure. It
  retries by the usual rule, 1 s doubling to 1 min. In a urltest group the other nodes are used.
- **A jump server that goes by the name.** Some proxy servers read the server name of the TLS handshake and
  go to it instead of the address of WARP. `lx.sniff_guard`, when it is on, guards the temporary tunnel as
  any node through that server. All the tries of an opening but one cut the ClientHello, and once a cut one
  has passed, the next openings begin with it (ALGORITHM, O15).
- **A handshake on the direct line before the move.** Some networks lose a UDP flow whose beginning they have not
  seen, and the moved connection is such a flow: the tunnel opened there and was silent from the first request on. So the
  endpoint first makes a whole QUIC handshake with the same server and `tls.server_name` from the port the
  connection moves to, without the client certificate, and leaves it without a word. It takes at most 0.4 s. When it
  fails, the connection moves all the same, on the same port. Other networks know the beginning of QUIC, and there the handshake
  spoils the port. So the attempts go by turns: each one that comes to the direct line goes the other way than the one before it, whether that one opened the tunnel
  or not. An attempt is a good one when the server is still answering 30 s after the opening. After it
  the next attempt goes as the last good one did. A network change and a sleep of the device end this memory: the next attempt makes the handshake, as when the core
  starts. When the server does not verify the new address, the tunnel is not used: the endpoint opens it again at once the other way. The number of
  attempts and the pauses do not change. `handshake.warmup`: `false` turns the handshake off for good, and the move is as
  it was without it; `true` makes it in every attempt; absent or `"auto"`, it is made by turns. `lx.sniff_guard` does not
  affect the handshake ([ALGORITHM](ALGORITHM.md), C8 and O17).
- **Cloudflare Zero Trust.** Over the UDP of the helper it opens as ordinary WARP does. Through the temporary tunnel it is another matter: its server closes the temporary tunnel when a tunnel is requested from inside it. The endpoint notices that,
  opens the tunnel again at once and remembers: the connection moves to the direct line right after its handshake and asks for the tunnel from
  there. So the first opening after the core has started costs two, the next ones cost one. The exit country is still that of the helper. When such an
  opening fails, the next one begins in the usual order again. There is no key for it, and ordinary WARP is not affected ([ALGORITHM](ALGORITHM.md), O18).
- **HTTP/3 only.** With the key the endpoint does not go to HTTP/2 or HTTP/1.1.
- **The address of the server is IPv4 or IPv6.** The temporary tunnel and the direct line are of its family, so with
  an IPv6 one both the jump server and the direct line have to pass IPv6, and the endpoint needs an IPv6 address
  in `address`. A domain is resolved to IPv4, and to IPv6 when there is no IPv4 address. Of the
  addresses tried on the board `2606:4700:103::2` and `2606:4700:104::2` open the tunnel, port 443; `2606:4700:103::3`
  answers with the certificate of another server, `2606:4700:102::2` refuses the registration. TCP over IPv6 uses small
  segments with such a server, and UDP over IPv6 with packets of 1300 bytes did not pass on the board, 1252 did.
- **Over IPv6 the first move fails in 5 to 25 openings of 100**, on the board; the cause is not known. WARP answers once and goes
  silent. The endpoint opens the tunnel again by itself, which costs about 2.4 s. An opening without that takes 3.1 s from the
  start of the process, over IPv4 2.8 s.
- A chain does not put a `detour` on an endpoint with the key and names it in its list of
  changes as left out.
- The temporary tunnel is not a node: it has no tag and is seen in no group, status or check.
- The key works only together with `profile: cloudflare`: the effect is a property of
  Cloudflare. Without `profile: cloudflare` the key is a load error, also when the same WARP
  keys are written in full.
- Without the key nothing changes.

Load errors: the tag names nothing; the helper is the endpoint itself or goes through it;
`detour` on the same endpoint; `version` 1 or 2; `server` is an IPv6 literal without an IPv6 address in `address`; the endpoint has
no `profile: cloudflare`; an unknown value of `warmup` or `mode`; an old key together with the block.

## Limits

- **Checked from one home line.** Aether says the helper has to reach the same Cloudflare
  location as the person's line. From the board it did not: the line reaches WARP in Marseille,
  and helpers of nine other locations worked. Two more
  networks, a mobile and a wired one, both with a filter that lost the moved connection: with the handshake on the direct
  line the tunnel works there. Hours of work on them and other providers are not checked.
- **A network that knows the beginning of QUIC, or the name in it.** There the handshake spoils the port, and the first opening
  after the core has started, after a network change and after a sleep of the device fails after 5 s; the next one goes without it.
- **A network that loses a tunnel only after it has opened.** The core notices the silence of a tunnel without the handshake
  after about 40 s, and the next opening makes the handshake ([ALGORITHM](ALGORITHM.md), O17).
- **What the network sees on the direct line** is an ordinary beginning of a QUIC connection to the server, with
  the name of `tls.server_name`. Without the handshake there is no beginning and no name.
- **The traffic goes to the helper's country inside Cloudflare.** A far helper is slower:
  10 MB took 1.5–1.8 s without the key, 1.7–2.0 s with a helper in Europe and 3.7–4.3 s with one
  in the USA.
- UDP to the server has to pass on the direct line. The temporary tunnel needs a server that answers over HTTP/2
  too: `162.159.198.1` does not, `162.159.198.2` does. Over the UDP of the helper both open.
- **A helper that names UDP and does not carry it** costs the first opening 2 s. One that accepts the dial and says nothing costs it 5 s. For the
  next hour the openings begin with the temporary tunnel.
- The UDP path through other helpers than one AdGuard node, on a narrow line, with losses and to a server on IPv6 is not checked on the board.
- **A distant helper with UDP** (on the board: Dallas with the client in Israel): a fifth to a third of the openings over UDP lose 5 s on a
  move without an answer and go through the temporary tunnel; for the next hour the openings begin with it. With a helper in Amsterdam it did not happen once.
- **When UDP to the server is blocked on the direct line** and the helper carries UDP, every attempt is two moves, about 11 s instead of 6.
- TCP over IPv6 uses small segments (12–14% more packets, as in
  [197](../197-MASQUE_PATH_PROBE/SPEC.md)) until two things are seen: the large packet of WARP
  before the move and a large datagram on the direct line after it. In the narrow mode, with Cloudflare Zero Trust, and when
  the packet of WARP did not come in 1 s, the segments stay small until the end of the connection,
  and UDP over IPv6 with large datagrams does not pass.
- **The narrow mode lasts an hour.** On an ordinary line the loss of the large datagram turns it on, and so does
  a second without any reply right after the move, as when Wi-Fi drops out. The price is one more opening and an hour without large
  packets.
- **On a line with losses an opening takes longer.** With 20% of losses every third one is made again: WARP has not
  verified the new address. On the board the tunnel was open 3.6 s after the start of the process, in one
  opening of ten after 6.8 s and more; 3.2 and 4.6 s without the check, which left 2 tunnels of 60 silent for 9 s and more.
- In the narrow mode the move was not confirmed at the first try in 3 openings of 210; the tunnel came up
  at the third opening, 9.6–10.8 s after the start.
- The config the core prints with `GetEffectiveConfig` does not load back with the key: the
  short form `profile` is expanded there. It is for reading; `GetRunningConfig` gives the
  config to load.
- An `on_demand` helper is kept awake while the endpoint with the key exists.
- **What the core sends by itself.** During the move, a DNS query for `cloudflare.com`, type A,
  to `1.1.1.1` through the tunnel: one at once and one every 450 ms until the answer, at most
  12 per opening, and after the move for the check of the address, one or two, on a line with losses
  several within a second. The answers do not reach the applications; the source ports are 20000–31999,
  apart from the ports of connections. On the direct line, one QUIC handshake at an opening, unless its turn is to go without it or it is turned off: a few datagrams
  of up to 1200 bytes.
- The behaviour belongs to Cloudflare and may change without notice. Then the node fails or the
  country becomes the person's own; the core does not check the country.
- A helper that needs this endpoint, a `detour` together with the key, Psiphon or any built-in
  helper, the 1.14 line: not in this task.

## Status and log

`GetMasqueStatus` ([203](../203-MASQUE_STATUS/SPEC.md)) gets `handshakeDetour`, the
tag of the helper the current tunnel was opened through, empty without the key or unless `state`
is `up`, the field `handshakeDetourStage` with the step of the opening that runs now (`udp`, `tunnel`, `moving` or empty), and four
fields about the last opening: `handshakeDetourUDP`, `handshakeDetourTunnel`, `handshakeDetourMoved` and
`handshakeDetourFailure` ([ALGORITHM](ALGORITHM.md), S7). While `state` is `connecting` these four tell of the opening that runs alone
and are empty before it begins: the end of the opening before it used to stay there, and an app could take it for the current one. A failed opening is in `lastError` with the texts below.

| Event | Level |
|---|---|
| `endpoint[<tag>]: handshake_detour is renamed to handshake.detour, the old name will be a load error in a later release`, the same for `handshake_detour_warmup`, at load | WARN |
| `handshake detour <tag>: opening over UDP` | INFO |
| `handshake detour <tag>: opening through a temporary tunnel over HTTP/2: <reason>`; the reason is `the helper carries no UDP`, `UDP through the helper has failed within the last hour` or `handshake.mode is h2` | INFO |
| `handshake detour <tag>: UDP does not work: <cause>; reopening through the temporary tunnel, remembered for 1h if it opens` | INFO |
| `handshake detour <tag>: the move to the direct line got no answer after the opening over UDP; reopening through the temporary tunnel, remembered for 1h unless the move fails there too` | INFO |
| `the memory of the helper without UDP is over: 1h has passed`, at the next opening, or `the network changed`, or `the temporary tunnel has not opened either`, or `the move got no answer through the temporary tunnel either` | DEBUG |
| `handshake detour <tag>: UDP open` | DEBUG |
| `handshake detour <tag>: carrier open` | DEBUG |
| `handshake through <tag>: large packet of WARP before the move: <true or false>, waited <N> ms` | DEBUG |
| `handshake through <tag>: opening for a narrow line, no wait for the large packet of WARP`, instead of the line above | DEBUG |
| `handshake through <tag> done, moving to the direct line` | DEBUG |
| `the server closes the temporary tunnel when a tunnel is requested inside it, reopening: from now on the connection moves to the direct line before the request`, O18 | INFO |
| `handshake through <tag> done, moving to the direct line before the request of the tunnel`, in the early order instead of the two lines about the large packet and the move | DEBUG |
| `the move before the request of the tunnel has not worked, the next opening makes the request first` | DEBUG |
| `handshake on the direct line before the move done in <N> ms`, with `, with a wrong certificate of the server: <error>` when it is not the one of the config | INFO |
| `handshake on the direct line before the move failed after <N> ms, moving without it: <error>` | INFO |
| `handshake on the direct line before the move not made: <cause>`, with ECH for one | DEBUG |
| `handshake on the direct line before the move skipped: <reason>`; the reason is `the attempt before this one went with it` or `the last tunnel that worked went without it` | INFO |
| `moved to the direct line, <local> -> <server>` | INFO |
| `large datagram on the direct line: <N> bytes, <N> ms after the move began`, the first five of a connection | DEBUG |
| `the large packet of WARP was acknowledged before the move, TCP over IPv6 keeps small segments` | DEBUG |
| `path carries full-size packets, new TCP connections over IPv6 use them`, as in [197](../197-MASQUE_PATH_PROBE/SPEC.md) | DEBUG |
| `the direct line carries no large datagrams, reopening for a narrow line; remembered for 1h` | INFO |
| `the server has gone silent on the direct line, reopening`, IPv6 only | INFO |
| `the server has not verified the address of the direct line, reopening, smallest datagram N bytes`, or `, no datagram came` | INFO |
| `move to the direct line: the server has not verified the address`, with the same end, after two openings more or when less than 5 s are left for the next one | ERROR |
| `the memory of the narrow direct line is over: 1h has passed`, at the next opening | DEBUG |
| `the memory of the narrow direct line is over: the network changed` | DEBUG |
| `handshake detour <tag>: <cause>` — the helper or the temporary tunnel | ERROR, as any failed opening |
| `handshake through <tag>: <cause>` | ERROR |
| `move to the direct line: no answer; UDP to the server may be blocked` | ERROR |
| `move to the direct line: over UDP: no answer; temporary tunnel: no answer; UDP to the server may be blocked` — no answer after the UDP path and after the temporary tunnel that followed it | ERROR |
| `move to the direct line: the server went silent after the first answer` — IPv6 only, the third time in a row | ERROR |
| `move to the direct line: <cause>` — the socket could not be bound or the connection broke | ERROR |

The causes the core words itself; any other is the error of the helper, of TLS or of QUIC as it is:

| Cause | What it means |
|---|---|
| `handshake detour <tag>: the temporary tunnel did not open in time` | the deadline of the opening ended: the helper is silent |
| `handshake detour <tag>: the temporary tunnel broke: <error>` | it ended before the move |
| `handshake detour <tag>: the server that answered is not WARP, 6 tries: <error>; the server address may not serve WARP over HTTP/2` | O2, F9; without the end when some of the tries broke |
| `handshake through <tag>: <cause>; the server address may not serve WARP over HTTP/3` | F10: inside the temporary tunnel nothing came from the server, or another server answered; then the cause begins with `the server that answered is not WARP: ` |
| `handshake detour <tag>: over UDP: <cause>; temporary tunnel: <cause>` | F8: neither way has worked |
| `handshake detour <tag>: over UDP: <cause>` | `handshake.mode` is `h3` |
| `handshake detour <tag>: the helper carries no UDP` | the same |
| `over UDP: no answer in 2s` | nothing came through the helper |
| `over UDP: UDP did not open in 5s` | the helper has not answered the dial |
| `over UDP: UDP through the helper broke: <error>` | it ended before the reply of the server |
| `over UDP: the server that answered is not WARP: <error>` | the helper leads elsewhere |
| `handshake detour <tag>: the tunnel has no IPv4 address` | O3 |
| `handshake detour <tag>: the tunnel has no IPv6 address for the server <address>` | O3, the domain has IPv6 addresses only |
| `handshake detour <tag>: <error>; the server address is IPv6, the jump server has to support IPv6` | the temporary tunnel to a server on IPv6 did not open |
| `handshake detour <tag>: the server has no IPv4 or IPv6 address: <domain>` | C4 |
| `handshake detour <tag>: resolve the server: <error>` | C4, the lookup failed |
| `handshake through <tag>: the server <address> did not answer in time` | the deadline of the opening ended inside the temporary tunnel |

## Acceptance

1. The load errors of the config, one test each.
2. Loopback, a server that speaks the tunnel over HTTP/2 and HTTP/3 and a socks helper: the tunnel opens, the
   server sees the HTTP/3 connection first from the address of the temporary tunnel and then from
   the direct socket; the temporary tunnel is closed after the move; traffic passes.
3. The helper refuses connections: the opening fails, no packet leaves the direct socket for the
   server, the error names the helper.
4. The direct socket is dropped by a relay: the opening fails with the move error, the temporary
   tunnel and the connection are closed.
5. Sleep and wake, a network change, also in the middle of an opening: a new opening goes
   through the helper again.
6. The helper accepts the connection and says nothing: the opening fails at its deadline. A
   server that is not WARP answers the temporary tunnel: it is opened again, up to 6 tries.
7. A large datagram before the move and one on the direct line after it: the tunnel is open, full MSS.
   Only the first: no traffic, a second opening at once in the narrow mode, small MSS, the INFO line.
   Only the second: open without the check, small MSS until the end of the connection. The next opening
   within an hour is narrow, after an hour or a network change it is not. A large datagram that came
   through the temporary tunnel does not reach QUIC after the move began, and in the narrow mode before
   it either.
8. A chain leaves the endpoint with the key out and names it.
9. Without the key the endpoint dials as before: the existing tests of the package pass unchanged.
10. On the board against a live WARP: the time of 20 openings with the key, and a start without
   the key on a healthy network no slower than before the task. A helper abroad: `loc` without the key and with it, `colo`
   in both; `loc` every 5 minutes for 30 minutes; a download through the tunnel with the helper
   stopped after the move; the helper stopped before the opening — no tunnel and no datagram to
   the server from the direct line; wake from sleep with the helper up and down.
    Result: written here after the acceptance run.
11. On the board, a narrow direct line: with the key no worse than without it by the silence after the
    move. Result: silent 0 of 60 with the key, 0 of 30 without; 1 MB downloads 60 of 60 over IPv4 and over
    IPv6; every opening went to the narrow mode, as it should.
12. On the board, an ordinary line with 20% of losses: the share of openings that went to the narrow mode
    is written down as a number. Result: 6 of 30; without losses 0 of 20.
13. Loopback, O17: the server sees a new port begin with an Initial packet and a whole handshake, then the main
    connection; nothing of that handshake leaves after its end, and its late datagrams prove nothing. Its packets are of
    1200 bytes at most. A network that loses a flow without a beginning: the tunnel opens; with the
    handshake lost it is F3, and the opening after the next works. A handshake without an answer: the move passes on the same
    port. Turned off: the direct line begins with the main connection, after a failure too. A network that loses a flow
    with a beginning: the second opening works, after a break too the handshake is left out; after a network change and after a sleep one opening fails again, and then the memory
    holds. A network that spoils the first flow and verifies no address without the handshake: no silent tunnel is taken, the third opening works. A failure before the
    move and an opening that goes on for a narrow line do not change the turn. A tunnel that ends by itself sooner than the 30 s is followed by an
    attempt of the other mode, later by the default, as after a pause.
14. On the board, O17: the country, the time of an opening and 30 minutes of work with the handshake and without it. Result:
    ALGORITHM, section 8.
15. Loopback, O18, a server that closes the temporary tunnel at a request from inside it: the second opening opens the tunnel,
    without a pause and without an error in the status; after a network change the opening is early at once; no packet with a short
    header has gone into the temporary tunnel in it. An ordinary server: the usual order, full MSS. A break before the handshake: the error as
    before. An early opening that fails brings the usual order back, a helper that fails does not. A close, a sleep, a network change and a break of
    the temporary tunnel in the middle of the move: no socket is left open. A helper with a round trip of 1 s: the move waits for the whole of it, the
    tunnel is open.
16. Loopback, O19: over the UDP of the helper the server sees the connection from the address of the helper, then from the direct socket, and no
    temporary tunnel is opened. Silence, a dial that fails or hangs, a break, a server that is not WARP, a reply other than 2xx: the temporary
    tunnel at once, no error in the status, one INFO line; the next openings begin with it for an hour or until the network
    changes. A helper that is down is not remembered: when the temporary tunnel does not open either, the next attempt begins with UDP. A move from the UDP path without an answer: the temporary tunnel at once in the same mode of the handshake,
    remembered for an hour, ended by the time and by a network change; no answer there either is an error with both paths, and the memory ends; with `mode: "h3"` the former
    error and no change. Any other failed move, a refused registration and a cut opening are not remembered. `mode: "h3"`: no temporary tunnel, an
    error. `mode: "h2"`: no UDP. A server that closes the temporary tunnel opens in the usual order over UDP. The texts F8, F9, F10 and every
    value of the four fields of the status. The field `handshakeDetourStage` at every step; while `state` is `connecting` and the opening has not
    begun, the fields of the opening before it are empty.
17. The block: the old keys load with a WARN and are printed as the block; with the block they are a load error.

## Related

- [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) — the endpoint `masque-client`, the WARP
  profile and the sleep.
- [197](../197-MASQUE_PATH_PROBE/SPEC.md) — the MSS rule; a connection opened with the key
  gets its sign by two proofs instead, one before the move and one after it; the size of a large
  datagram is the same.
- [203](../203-MASQUE_STATUS/SPEC.md) — the status call that gets the new fields.
