# ALGORITHM: 204 — MASQUE_HANDSHAKE_DETOUR

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

Status: the rules of sections 3–7 are in the code of the branch `lx-1.15-handshake-detour`; O9 is
not decided. The mechanism and the values of section 2 were checked by throwaway builds on the board
against a live WARP on 2026-12-24 (section 8); the final build was not.

## 1. Model

- **M1.** The endpoint is a `masque-client` with `profile: cloudflare` and the key
  `handshake_detour`. The key holds the tag of an outbound, a group or an endpoint of the same
  config: the **helper**.
- **M2.** The **main tunnel** is the tunnel of the endpoint over HTTP/3, the one that carries
  the traffic. Its QUIC connection is the **main connection**.
- **M3.** The **direct line** is the UDP socket the endpoint would dial without the key: its own
  dialer with the wrappers it has today (the truncation of long datagrams, the read deadline,
  `udp_fragment`, `bind_interface` and so on). `lx.sniff_guard` does not judge this socket: no
  handshake happens on it.
- **M4.** The **carrier** is a temporary second tunnel to the same server with the same
  credentials, over HTTP/2. Its TCP connection is dialed through the helper. It carries only the
  UDP datagrams of the main connection, as IPv4 packets from the tunnel's own IPv4 address to
  the IPv4 address and port of the server.
- **M5.** A main connection goes through three stages: `carried` (every datagram goes through
  the carrier) → `moving` (sent from the direct line, read from both) → `direct` (the carrier is
  closed; an ordinary connection of the endpoint).
- **M6.** WARP ties the exit country to the address a connection was opened from and does not
  review it when the connection moves to another address. The carrier is opened from the
  helper's address, the main connection from the carrier's exit address. After the move
  Cloudflare carries the traffic to the location where the connection was opened. This is a
  fact about Cloudflare, measured in section 8, not a guarantee of the protocol.
- **M7.** WARP measures the path to the client with large datagrams (1350 bytes and more) in the
  first second of a connection. A connection moved before the first of them stays on small
  packets until its end.

## 2. Values

| Value | | Source |
|---|---|---|
| Deadline of one opening | 15 s, as without the key | review: the window of a waiting request does not grow |
| Tries of the carrier inside one opening when a server that is not WARP answers (O2) | 3 | stand: 4 of 10 from Frankfurt, a repeat passes |
| First QUIC packet of the main connection | as without the key: `mtu` + 51 | stand: 1331 and 1351 pass the carrier; with 1252 a packet of the full `mtu` did not pass in 10 s |
| Wait for the first large datagram before the move (O5) | up to 1 s | stand: it comes after 0.24–0.36 s, 0.7–0.8 s with a helper in the USA |
| A large datagram | a UDP datagram from 1333 bytes, as in [197](../197-MASQUE_PATH_PROBE/ALGORITHM.md) | 197 |
| The question that proves the move | a DNS query for `cloudflare.com`, type A, to `1.1.1.1` through the tunnel, at once and every 450 ms | stand; as in Aether |
| Questions per opening | at most 12 | the time of the move at one per 450 ms |
| Source port of the question | one of 20000–31999, random for each opening | the ports of the applications' connections begin at 32768 |
| Time of the move | 5 s | proposed: fits the deadline of the opening |
| Full MSS (W2) | one large datagram from the direct line | stand: 12 of 12 on a line that passes everything, 0 of 276 on a narrow one |

## 3. Config

- **C1.** `handshake_detour` is a string, a key of the `masque-client` endpoint next to
  `detour`. Absent or empty: nothing of this task applies.
- **C2.** Load errors, each with its own text:
  1. the endpoint has no `profile: cloudflare`. The same WARP keys written in full, without
     `profile`, do not count (the owner, 2026-12-24);
  2. the tag names no outbound, no group and no endpoint;
  3. the tag is the endpoint itself, or the helper reaches the server through this endpoint:
     by `detour`, by a chain, or as any member of a group;
  4. `detour` is set on the same endpoint;
  5. `version` is 1 or 2;
  6. `server` is an IPv6 literal.
- **C3.** With the key the endpoint behaves as with `disable_version_fallback: true`: it never
  goes to HTTP/2 or HTTP/1.1. A failure of HTTP/3 is a failure of the opening.
- **C4.** A `server` given as a domain is resolved by the endpoint itself, to IPv4 addresses
  only. No IPv4 address: the opening fails. The carrier is dialed through the helper to that IP
  address, not to the name, and the main connection uses the same address.
- **C5.** The helper is taken by its tag at the moment of an opening; no start order is asked
  of the core. The first opening begins when the core has started the outbounds of the config.
  A helper that is not ready is F1.
- **C6.** A group as the helper chooses its member at the dial, as for `detour`.
- **C7.** A chain ([CHAIN](../../FEATURES/015-CHAIN/FEATURE.md)) does not rewrite an endpoint
  that has `handshake_detour`: it gets no `detour` from the chain, and the list of changes of the
  config names it as left out.

## 4. One opening

Every new main connection goes this way: the first one, one after a break, after a network
change, after the endpoint woke from sleep, after a rotation of the connection.

- **O1.** Open the carrier through the helper. The helper cannot be dialed, or the carrier is
  not ready before the deadline → F1.
- **O2.** The TLS of the carrier is answered by a server that is not WARP (its key is not the
  one of the config): close and open the carrier again, at most 3 tries in one opening, then F1.
- **O3.** The tunnel of the carrier has no IPv4 address → F1.
- **O4.** Start the main connection with every datagram going through the carrier (M4), with
  the same first packet size as without the key, and send the tunnel request on it. Packets
  larger than the first one do not go into the carrier: the search of quic-go for the packet
  size of the path ends on the direct line, not on the path through the helper. No handshake
  or no 2xx reply before the deadline → F2.
- **O5.** After the 2xx reply wait until the first large datagram of the main connection comes
  through the carrier, at most 1 s. It came: the connection is **wide**. It did not: **narrow**.
- **O6.** Then the stage becomes `moving`: bind the direct line (M3), send from it, and send the
  question of section 2 through the tunnel. Reading continues from both the carrier and the
  direct line.
- **O7.** The move is confirmed when the answer to the question has come and the last datagram
  read before it that could hold an answer (from 61 bytes) came through the direct line. When it
  came through the carrier, the next question decides. The content of a datagram is encrypted, so
  the answer itself is not tied to the socket it came through. Then:
  stage `direct`, close the carrier, report the tunnel as open. Only now does the endpoint
  carry traffic. In the status ([203](../203-MASQUE_STATUS/SPEC.md)) `state` is `connecting`
  and `transport` is empty until then.
- **O8.** The direct line stays on one socket for the whole move: the question is repeated
  every 450 ms, the local port does not change. A new local port is a new address for the
  server, and it starts its check of the address from the largest packet again. No confirmation
  within the time of the move → F3.
- **O9.** Not decided: what the endpoint does when the connection is wide by O5 and no large
  datagram comes to the direct line after the move (section 8, the narrow line). Until the
  series on the final build it does nothing more than W2.
- **O10.** A network change or the endpoint going to sleep in the stages `carried` and `moving`
  ends the opening: the carrier and the main connection are closed, the next opening starts
  from O1.
- **O11.** A request waits for the tunnel as without the key, up to 15 s
  ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md), §15). A request whose wait ends during an
  opening gets the usual refusal "not ready" with the cause.
- **O12.** The way of the move: the socket under the main connection is replaced, and QUIC on
  the side of the endpoint does not know about it. The migration of quic-go is not used: the
  server forbids it (section 8).

## 5. Failures

- **F1.** Helper or carrier. The opening fails with `handshake detour <tag>: <cause>`.
- **F2.** Main connection through the carrier. The opening fails with
  `handshake through <tag>: <cause>`.
- **F3.** Move. The main connection is closed, the opening fails with
  `move to the direct line: no answer; UDP to the server may be blocked`, or with
  `move to the direct line: <cause>` when the socket could not be bound or the connection broke.
- **F4.** In every failure the carrier and the main connection are closed, and **the endpoint
  never opens the tunnel without the helper**: not over HTTP/3 from the direct line, not over
  HTTP/2. No datagram of the main connection leaves the direct line before O6.
- **F5.** After a failure the endpoint retries by its usual rule: 1 s, doubling, at most 1 min,
  from the start of section 4. A network change and a wake start at once, as today.
- **F6.** A main connection that reached `direct` and broke later is an ordinary break: F5.
- **F7.** F1–F3 are failed attempts in the terms of 203: `down` between attempts, the text in
  `lastError`.

## 6. The size of TCP segments over IPv6

The rule of [197](../197-MASQUE_PATH_PROBE/ALGORITHM.md) decides by two large datagrams read
from the socket. After a move there are not two: on a line that passes everything exactly one
datagram of 1452 bytes comes to the direct line (12 of 12), on a narrow line none did (0 of 276
sent). So for a connection opened with the key the sign is set another way:

- **W1.** A connection starts with the small MSS (1087).
- **W2.** It gets the full MSS when both hold: it is **wide** by O5 (WARP chose large packets),
  and one large datagram has been read from the direct socket after it was bound in O6 (the direct
  line carries them). What came through the carrier does not count. A large datagram is the one of
  197: from 1333 bytes. The journal line about it is the one of 197, at most once per connection.
- **W3.** A **narrow** connection keeps the small MSS until its end, whatever comes to the
  direct line.
- **W4.** The counting of 197 (two datagrams) does not run on a connection opened with the key.

## 7. What stays as it is

- **S1.** After O7 the main connection is the endpoint's ordinary HTTP/3 connection: the MTU
  limit ([196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md)), sleep (110).
- **S2.** The helper counts as referenced by the endpoint: an `on_demand` helper is not put to
  sleep, and a group that is only a helper is not held back, while the endpoint exists.
- **S3.** The carrier is not an endpoint: it has no tag, no routes, no place in groups, in the
  status or in the connection test, and carries nothing but M4. It has an HTTP client of its
  own and touches no state of the endpoint: the memory of an HTTP/3 failure and the version
  marks ([199](../199-MASQUE_RESTART_VERSION_MARKS/SPEC.md)), the counters and fields of the
  status (203), the carrier record of `lx.sniff_guard`.
- **S4.** A connection that sleeps and wakes pays a whole opening again; the helper has to be
  reachable every time, not once.
- **S5.** A rotation of the connection works as without the key: the endpoint has one tunnel,
  and the next one opens after the old one ended, by section 4. The traffic waits for the time
  of an opening.
- **S6.** A delay measurement does not wait for the opening (110, G6) and a group repeats it
  after 5, 15 and 30 s ([019](../019-URLTEST/ALGORITHM.md)): nothing changes. `lx.fast_fail`
  ([187](../187-FAST_FAIL/ALGORITHM.md)) reads the addresses of the endpoint and never dials:
  it does not apply to the dial through the helper.

## 8. Measurements

The board, a home line in Israel, a live WARP, server `162.159.198.2:443`, a throwaway build,
2026-12-24; more than 100 openings. The full record is in [HISTORY](HISTORY.md).

| Helper | Country and Cloudflare location through the tunnel | 10 MB over IPv4 |
|---|---|---|
| no key | IL, MRS | 1.5–1.8 s |
| Milan | IT, MXP | 1.7–1.9 s |
| Amsterdam | NL, AMS | 1.7–2.0 s |
| Paris, Frankfurt, London, Helsinki | FR, DE, GB, FI | — |
| Dallas | US, DFW | 3.7–4.3 s |

- The country held for 30 minutes, 7 checks of 7, for two tunnels side by side (Italy and the
  USA). The connection to the helper closed on the 7th minute; the tunnels lived on.
- The line of the board reaches WARP in Marseille. The move passed with helpers of nine other
  locations; no opening failed because the helper was elsewhere.
- Time of an opening, 20 in a row, median / worst: Milan 0.72 / 0.80 s, Amsterdam 0.83 / 0.99 s;
  Dallas about 1.9 s. The wait of O5 adds 0.23–0.43 s (Dallas 0.7–1.0 s).
- The migration of quic-go: `server disabled connection migration`, 4 of 4.
- Without the wait of O5 and with the full MSS, TCP over IPv6: 0 of 6 until the end of the
  connection; with a wait from 0.6 s 18 of 18. Once in 6 the large datagram did not come in 2 s.
- The helper refuses connections: no UDP flow left the direct line in 4 attempts.
- UDP blocked on the direct line: `no answer` after all attempts.
- A direct line that passes no datagram above 1312 bytes down, the throwaway build, which bound
  a new local port every 1.6 s and let the size probes of both sides through the carrier:

  | Series | Openings | Move confirmed at once | Silent after the move | IPv4 1 MB | IPv6 1 MB, small MSS |
  |---|---|---|---|---|---|
  | no key | 30 | — | 0 | 30 | 30 |
  | key, move at once | 20 | 17, the other 3 reopened after 11 s | 0 | 20 | 20 |
  | key, wait of O5 | 20 + 30 | 49, 1 reopened after 15 s | 2 | 48 | 49 |
  | key, wait of O5, full MSS forced | 6 | 6 | 4 over IPv4 | 3 | 0 |

  Without the key the server tries sizes from 1350 down to 1313, sees the losses and stays at
  1312. With the key it tried 1452 after the move and in one opening of 30 went on sending 1320.
  In the opening that was not confirmed the first socket got small packets and six new ones got
  nothing. The large datagram of O5 came in all 50 openings with the wait: it is measured
  through the carrier, not through the direct line.
- On a line that passes everything one datagram of 1452 bytes comes to the direct line after the
  move, 12 of 12; on the narrow line none of 276 sent came.
- TCP to `162.159.198.1:443` is answered by a server that is not WARP, 3 of 3: the carrier does
  not open there.

## 9. Scenarios

| № | Situation | Result |
|---|---|---|
| 1 | Helper abroad | tunnel open, traffic direct, exit country of the helper |
| 2 | Helper down | F1, no tunnel, nothing leaves the direct line; retries by F5 |
| 3 | Helper up, UDP to the server blocked on the direct line | F3, no tunnel |
| 4 | The helper lands on a server that is not WARP | the carrier is opened again, up to 3 tries (O2) |
| 5 | The endpoint slept and woke | a whole opening through the helper again |
| 6 | Wi-Fi gave way to a mobile network | the same |
| 7 | The helper died after the move | nothing changes until the next opening; then 2 |
| 8 | The key without `profile: cloudflare`, with `detour`, or with `version: 2` | load error |
| 9 | The endpoint is in a urltest group, the helper is down | the endpoint fails its checks, the group uses the other nodes (S6) |
| 10 | The network changes while the connection is `carried` or `moving` | the opening ends, a new one starts from the helper (O10) |
| 11 | The core has just started | the first opening begins after the outbounds started (C5) |
| 12 | A chain covers every node of the config | the endpoint with the key is left out and named in the list of changes (C7) |
| 13 | The large datagram did not come in 1 s | the move goes on, TCP over IPv6 uses small segments until the end of the connection (W3) |
| 14 | The direct line passes no large datagrams | the tunnel works, TCP over IPv6 uses small segments (W2) |
| 15 | The only large datagram after the move was lost on a wide line | small segments until the end of the connection; an accepted price, nothing is repeated (W2) |
| 16 | The helper accepts the connection and says nothing | F1 at the deadline of the opening |
