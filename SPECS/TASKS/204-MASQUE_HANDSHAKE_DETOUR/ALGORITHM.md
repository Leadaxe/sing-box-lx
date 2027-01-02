# ALGORITHM: 204 — MASQUE_HANDSHAKE_DETOUR

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

Status: the rules of sections 3–7 are in the code of `lx-1.15` (`protocol/masque/handshake_detour*_lx.go`) and were
checked on the board against a live WARP on 2026-12-24, O17 on 2026-12-27 and its turns on 2026-12-28; the early order of O18 with a trial
build against a live Cloudflare Zero Trust on 2026-12-30 (section 8).

The rules M8, C9, C10, O19, F8, F9, F10 and S7 (the opening over UDP through the helper) were checked on the board with a trial build on
2027-01-02 (section 8), the code on the loopback stand alone.

The change to the carrier when the move from the UDP path got no answer (O19, F8) and the field `handshakeDetourStage` (S7) are
in the code and were checked on the loopback stand; the ground is a measurement on the board on 2027-01-02 (section 8).

## 1. Model

- **M1.** The endpoint is a `masque-client` with `profile: cloudflare` and the key
  `handshake.detour`. The key holds the tag of an outbound, a group or an endpoint of the same
  config: the **helper**.
- **M2.** The **main tunnel** is the tunnel of the endpoint over HTTP/3, the one that carries
  the traffic. Its QUIC connection is the **main connection**.
- **M3.** The **direct line** is the UDP socket the endpoint would dial without the key: its own
  dialer with the wrappers it has today (the truncation of long datagrams, the read deadline,
  `udp_fragment`, `bind_interface` and so on). `lx.sniff_guard` neither
  shapes nor judges this socket: the main connection comes to it with its handshake done, and the handshake before
  that (O17) is there for the network to see and may fail. The TLS handshake of the carrier (M4) is another matter: O15.
- **M4.** The **carrier** is a temporary second tunnel to the same server with the same
  credentials, over HTTP/2. Its TCP connection is dialed through the helper. It carries only the
  UDP datagrams of the main connection, as IP packets from the tunnel's own address to the address and
  port of the server. The **family** of an opening is that of the server's address: IPv4 or IPv6. It is one
  for the TCP connection of the carrier, the packets inside it, the question of the move and the direct line.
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
  packets until its end. Some of those that have acknowledged it before the move stay
  on them too (section 8); what decides it at WARP is not known.
- **M8.** The **UDP path** is the second way to bring the main connection to the server through the helper: its datagrams go
  through the helper as plain UDP to the address and port of the server. There is no carrier, and WARP sees the helper's
  address. The stage `carried` (M5) on this path is "every datagram goes through the helper over UDP". Whatever sections 4–6
  say of datagrams that came through the carrier holds on this path for datagrams that came through the helper.

## 2. Values

| Value | | Source |
|---|---|---|
| Deadline of one opening | 15 s, as without the key | review: the window of a waiting request does not grow |
| Tries of the carrier inside one opening when a server that is not WARP answers (O2) | 6 | stand: 4 of 10 from Frankfurt, a repeat passes; through a Swedish jump server about half of the handshakes land on another server; a try takes about 0.3 s |
| The same when the connection ends or breaks (O15) | 3 | as before |
| First QUIC packet of the main connection | as without the key: `mtu` + 51 | stand: 1331 and 1351 pass the carrier; with 1252 a packet of the full `mtu` did not pass in 10 s |
| A large datagram held back from QUIC until the move (O6) | at most 0.9 s | QUIC sends its ACK within 25 ms, bound or not; 0.4 s for the handshake of O17, 0.5 s for the rest of the move, which takes milliseconds on the board |
| Time of the handshake on the direct line (O17) | 0.4 s | it takes one round trip: 134–146 ms on the board, 65 ms on a network with a filter; a lost first datagram is repeated after 0.2 s and still fits |
| Packets of that handshake (O17) | up to 1200 bytes, the least QUIC allows | with the first packet of the main connection, `mtu` + 51, a narrow line would lose it |
| How long after the opening the server has to answer for the attempt to be good (O17) | 30 s | journals of two networks with a filter: the tunnel without the handshake broke 40 and 43 s after the opening, and QUIC ends a silent connection after 30 s, so the last answer came in the first 13 s; an idle server is asked every 15 s |
| Wait for the first large datagram before the move (O5) | up to 1 s | stand: it comes after 0.24–0.36 s, 0.7–0.8 s with a helper in the USA |
| A large datagram, everywhere in this task | a UDP datagram from 1333 bytes, as in [197](../197-MASQUE_PATH_PROBE/ALGORITHM.md) | 197 |
| The question that proves the move | a DNS query for `cloudflare.com`, type A, to `1.1.1.1`, or `2606:4700:4700::1111` when the family is IPv6, through the tunnel, at once and every 450 ms | stand; as in Aether |
| Questions of one move (O7, O8); those of O16 and O9 are apart | at most 12 | the time of the move at one per 450 ms |
| Source port of the question | one of 20000–31999, random for each opening | the ports of the applications' connections begin at 32768 |
| Time of the move | 5 s | proposed: fits the deadline of the opening |
| Wait for a large datagram on the direct line (O9) | up to 1 s after O16 | stand: on an ordinary line it came 0.03–0.05 s after the confirmation, 10 of 10; with 20% of losses 6 openings of 30 did not get it |
| Questions of the check of the address (O16) | the next one 50 ms after the last when an answer has come, 200 ms without one; the whole check 1 s, or 5 round trips if that is more, 5 s at most; before the first answer 3 times the length of the move stand for the round trips | stand: a reply takes 60–80 ms |
| A small datagram (O16) | up to 60 bytes | the board: a bare ACK of WARP takes 23 bytes, with the gaps of a lossy line up to 44; of 4442 datagrams under the limit the smallest had 88, the next 108 and 123 |
| Openings in a row that O16 may end | 2, together with the next one inside 15 s; 5 s at least for that one | review: the window of a waiting request does not grow; the board, 20% of losses: 190 single openings of 191 took 4.2 s at most |
| Memory of a narrow line (O14) | 1 hour, or until the network changes | review: on a router the network does not change for months |
| Pause before the early move (O18) | one round trip through the carrier + 50 ms from the last message of the handshake | the round trip is measured by the first exchange of the same connection, so the pause grows with a far helper; 50 ms are for the spread |
| Wait for the reply to the tunnel request after the early move (O18) | 5 s from the start of the move | as the time of the move |
| QUIC packets held until the early move (O18) | 32 | more than QUIC sends without a single answer; it repeats the rest |
| Full MSS (W2) | one large datagram from the direct line | stand: 42 of 42 on a line that passes everything, 0 of 276 on a narrow one |
| Time for UDP through the helper to open (O19) | 5 s, the dial up to the first datagram sent | a helper that takes the dial and says nothing would spend the 15 s of the opening, and the requests that wait with them |
| Wait for the first datagram of the server on the UDP path (O19) | 2 s from the first one sent | board: the handshake through a helper in Amsterdam takes about 0.3 s; not checked with a distant helper |
| Memory "the helper carries no UDP" (O19) | 1 hour or until the network changes | as O14 |
| The move from the UDP path got no answer (O19) | after the time of the move, 5 s, the carrier and the same memory | board, a helper in Dallas: a fifth to a third of the openings over UDP ended so, through the carrier 0 of 36 |

## 3. Config

- **C1.** `handshake.detour` is a string in the block `handshake` of the `masque-client` endpoint (C10). Absent or empty: nothing of this task applies.
- **C2.** Load errors, each with its own text:
  1. the endpoint has no `profile: cloudflare`. The same WARP keys written in full, without
     `profile`, do not count (the owner, 2026-12-24);
  2. the tag names no outbound, no group and no endpoint;
  3. the tag is the endpoint itself, or the helper reaches the server through this endpoint:
     by `detour`, by a chain, or as any member of a group;
  4. `detour` is set on the same endpoint;
  5. `version` is 1 or 2;
  6. `server` is an IPv6 literal and `address` has no IPv6 address.
- **C3.** With the key the endpoint behaves as with `disable_version_fallback: true`: it never
  goes to HTTP/2 or HTTP/1.1. A failure of HTTP/3 is a failure of the opening.
- **C4.** A `server` given as a domain is resolved by the endpoint itself, to an IPv4 address; to an
  IPv6 one only when DNS has answered that the name has no IPv4 address. A lookup that failed (no answer,
  SERVFAIL) is the failure of the opening, IPv6 is not asked. No address of either family: the opening fails. The carrier is dialed through the helper to that IP
  address, not to the name, and the main connection uses the same address. In the TLS and in the
  request the carrier names the server as the main connection does: by the domain, unless
  `tls.server_name` or a `Host` header says otherwise.
- **C5.** The helper is taken by its tag at the moment of an opening; no start order is asked
  of the core. The first opening begins when the core has started the outbounds of the config.
  A helper that is not ready is F1.
- **C6.** A group as the helper chooses its member at the dial, as for `detour`.
- **C7.** A chain ([CHAIN](../../FEATURES/015-CHAIN/FEATURE.md)) does not rewrite an endpoint
  that has `handshake.detour`: it gets no `detour` from the chain, and the list of changes of the
  config names it as left out.
- **C8.** `handshake.warmup` is for O17: absent or `"auto"`, the handshake is made by turns, as O17 says;
  `true`, it is made in every attempt and nothing is remembered; `false`, it is never made, and the move is as before O17, on the first socket and without one datagram more. Without
  `handshake.detour` it means nothing and is no load error. Absent, `"auto"` and `false` stay apart in the config the core prints. Any other value is a load error.
- **C9.** `handshake.mode` is for O19: absent or `"auto"`, the UDP path first and the carrier when it fails; `"h3"`, the UDP
  path alone: the endpoint does not go over to the carrier, a path that fails is a failed opening (F1), and nothing is
  remembered; `"h2"`, the carrier at once, the UDP path is not tried, as before O19 (owner, 2027-01-02). Without
  `handshake.detour` it means nothing and is no load error. Any other value is a load error.
- **C10.** **The block `handshake`** (owner, 2027-01-02). The keys of this task live in one block of the endpoint:
  `"handshake": { "detour": "<tag>", "warmup": "auto", "mode": "auto" }`. `handshake.detour` is for C1–C7,
  `handshake.warmup` for C8, `handshake.mode` for C9.
  - The old keys `handshake_detour` and `handshake_detour_warmup` are taken for two more pre-releases after the one that
    brings the block: the core reads them as the keys of the block and writes a WARN line with the new name at load. After
    that they are a load error, and its text names the new key. `handshake.mode` has no old name.
  - An old key and the block in one endpoint are a load error.
  - The config the core prints has the block alone.

## 4. One opening

Every new main connection goes this way: the first one, one after a break, after a network
change, after the endpoint woke from sleep, after a rotation of the connection.

- **O1.** Open the carrier through the helper. The helper cannot be dialed, or the carrier is
  not ready before the deadline → F1.
- **O2.** The TLS of the carrier is answered by a server that is not WARP (its key is not the
  one of the config): open the carrier again, at most 6 TLS handshakes in one opening, the repeats of
  O15 among them, then F1. All of it is inside the deadline of the opening.
- **O3.** The tunnel has no address of the family of the server → F1, before the carrier is dialed.
- **O4.** Start the main connection with every datagram going through the carrier (M4), with
  the same first packet size as without the key, and send the tunnel request on it. Packets
  larger than the first one do not go into the carrier: the search of quic-go for the packet
  size of the path ends on the direct line, not on the path through the helper. No handshake
  or no 2xx reply before the deadline → F2.
- **O5.** After the 2xx reply wait until the first large datagram of the main connection comes
  through the carrier, at most 1 s. It came: the connection is **wide**. It did not: **narrow**.
  In an opening for a narrow line there is no wait (O13). Until the direct line is bound QUIC does not get
  the first large datagram and all that come after it: its acknowledgement has to leave from the direct line. The
  later ones wait too, or QUIC would close their numbers with its own and drop the large one as repeated. A large datagram that
  comes before the 2xx reply, as from a server on IPv6, holds nothing back: the reply would wait behind it. Its
  acknowledgement leaves through the carrier, there is no wait after the reply, and the connection is **narrow** from the move on.
- **O6.** Then O17, and the stage becomes `moving`: bind the direct line (M3), send from it, give QUIC the
  datagrams held back by O5 in their order, and send the question of section 2 through the tunnel. Held for 0.9 s without a move,
  they are given to QUIC anyway, and the connection is **narrow** from the move on: their acknowledgement has left
  through the carrier. Reading continues from both the carrier and the
  direct line. From here on the large datagrams of the main connection that newly come through the
  carrier are not given to QUIC, whatever the connection is: QUIC would acknowledge them from the
  direct line, and the server would take their size for one that line carries (section 8).
- **O7.** The move is confirmed when the answer to the question has come and the last datagram
  read before it that could hold an answer (from 61 bytes, from 81 over IPv6) came through the direct line. When it
  came through the carrier, the next question decides. The content of a datagram is encrypted, so
  the answer itself is not tied to the socket it came through. Then: stage `direct`, close the
  carrier. Then O16. A narrow connection is reported as open after it, a wide one after O9.
- **O8.** The direct line stays on one socket for the whole move: the question is repeated
  every 450 ms, the local port does not change. A new local port is a new address for the
  server, and it starts its check of the address from the largest packet again. No confirmation
  within the time of the move → F3.
  Over IPv6 a move also ends when a datagram has come to the direct line and then none for 1.5 s, or for 10 times the
  time of the first one if that is more: close the main connection and start the next opening at once, from O1. It
  counts among the 2 openings of O16; past them it is F3. Without any datagram the move runs to its end.
- **O9.** The check of the direct line, for a wide connection only: wait until a large datagram has
  come to the direct socket since it was bound, at most 1 s from the end of O16 and not longer than
  the opening may last. It is the same datagram as the second proof of W2.
  - It came: report the tunnel as open.
  - It did not: the direct line is narrow. Remember it (O14), close the main connection and start the
    next opening at once, for a narrow line (O13).

  Only an open tunnel carries traffic. In the status ([203](../203-MASQUE_STATUS/SPEC.md)) `state` is
  `connecting` and `transport` is empty until then, through both openings.
- **O10.** A network change or the endpoint going to sleep in the stages `carried` and `moving` or
  during O9 ends the opening: the carrier and the main connection are closed, the next opening
  starts from O1. A check that was cut says nothing about the line and is not remembered.
- **O11.** A request waits for the tunnel as without the key, up to 15 s
  ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md), §15). A request whose wait ends during an
  opening gets the usual refusal "not ready" with the cause.
- **O12.** The way of the move: the socket under the main connection is replaced, and QUIC on
  the side of the endpoint does not know about it. The migration of quic-go is not used: the
  server forbids it (section 8).
- **O13.** An **opening for a narrow line** is the one that begins while O14 holds. It differs in
  three things: the large datagrams of the main connection that come through the carrier are not
  given to QUIC from the stage `carried` on; there is no wait of O5, the connection is narrow; O9
  does not run. The rest, F4 included, is the same.
- **O14.** The endpoint remembers "the direct line is narrow" for 1 hour or until the network
  changes, whichever comes first. Then the next opening tries a wide connection again. Sleep does not
  end the memory. It is set by O9 alone: a connection that is narrow by O5 is not remembered. The
  status does not show it.
- **O15.** The TLS handshake of the carrier goes through `lx.sniff_guard`
  ([060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)), when the block covers the endpoint, as the one of
  any node with TLS through this jump server does. A jump server that reads the server name of the
  ClientHello and goes to that name leads the carrier past the address of WARP: another server answers,
  or the connection breaks.
  - The label is that of the path through the jump server, protocol TLS, the same for all nodes. It gives
    the ClientHello of the first try its form; the keys of the block and the split the node has chosen
    itself (`fragment`, `record_fragment`) act by the rules of 060.
  - Another server, an end of the connection, a break of the handshake: the next try goes at once. All the
    tries of an opening are the 6 of O2, and one of them is whole: whole, then cut ones on a clean path;
    cut, cut, whole, then cut ones on a suspect one. After an end or a break of the connection there is a
    next try only while fewer than 3 were made, after a deadline there is none. A cut ClientHello does not pass every time (section 8), and a server that is
    not WARP answers by chance too.
  - So one failure of a cut ClientHello is no evidence: it does not move the label and leaves no pending
    pair. The path becomes suspect when a cut one passes after a whole one has failed, and clean only when
    a whole one passes after two cut ones in a row have failed. This order is for the carrier alone;
    other nodes keep the single repeat of 060.
  - Not an outcome of the path: a registration WARP has refused (110, G13) and an opening cut by O10.
  - An opening that ran out of time on a whole ClientHello is a failure: the next one begins with a cut one.
    A jump server may swallow the ClientHello and say nothing, and without this rule every opening would
    end the same way. On a cut one it leaves nothing.
  - The direct line and the main connection inside the carrier are not touched: no decoy datagram.
- **O16.** The check of the address, for every connection, between O7 and O9. After the move the server sends no
  more than three times what it has got from the new address, until its PATH_CHALLENGE is answered by our
  PATH_RESPONSE (RFC 9000, 8.1 and 9.3). When one of the two is lost, WARP repeats the challenge after ten
  seconds and more, and the tunnel that has passed O7 carries next to nothing until then. The endpoint
  watches the sizes of the datagrams of the direct socket since it was bound and repeats the question of O7,
  with a new ID each time, for the server to have something to acknowledge.
  - The proof that the limit is off is a small datagram: under the limit the server pads every one to all it may
    send. More bytes than the limit allows are no proof: WARP may send large datagrams alone and then stop for
    good. An ordinary opening has the proof at the first answer or before it.
  - Until the proof the datagrams of QUIC larger than its first packet, the probes of the packet size, do not leave
    for the direct line either (as in O4): the credit for one lets the server pad its PATH_CHALLENGE to 1452
    bytes, and a narrow line loses it.
  - Nothing at all has come since the time of an answer to the first question, the connection is wide, and no large
    datagram has come to the direct line: the server pads what it sends to a size the line loses. It is the answer
    "narrow" of O9: remember it (O14) and start the opening for a narrow line. The 2 openings below do not count it.
  - No proof in the time of the check for any other reason: close the main connection and start the next opening
    at once, from O1. Nothing is remembered about the line. At most 2 openings in a row end this way, and only
    while one more of the same length fits into 15 s from the start of the first: an estimate, and it is
    taken for 5 s when it was shorter. The next opening gets what is left of the 15 s for its deadline, so 5 s or
    more.
  - The next opening of the series makes the handshake of O17 when this one has not, and goes without it when this one has made it.
    With `handshake.warmup` set by hand it goes the same way again.
  - After the 2, and when the deadline of the opening comes during the check, the opening has failed: F3, a pause by F5, and the next one goes
    the other way again. The tunnel is not taken as it is: it would look open and carry next to nothing.
  - More questions do not make the server repeat the challenge: under the limit it answered up to 49 datagrams
    in 25 s and sent no new one. A new local port is ruled out by O8.
  - The count of the 2 ends with the proof, with a failure (F1–F3) and with a
    network change; an opening begun on the network before does not count. In the status it is as in O9: `state`
    is `connecting` through all the openings.

- **O17.** A handshake on the direct line before the main connection, between O5 and O6, by turns; C8 makes it constant or turns it off. A
  network with a filter that keeps the state of every UDP flow sees the main connection begin in the middle, and
  some networks lose such a flow. So the new socket first carries a whole QUIC handshake with the same server and
  the same `tls.server_name`, and the main connection goes on from the same port after it.
  - It is a connection apart. It gives no client certificate, asks for no tunnel and ends without a word: after the
    Finished message of the client nothing of it leaves, no close either. What the server still sends to it is
    dropped before the main connection reads the socket, and proves nothing for O7, O8, O9, O16 and W2. The
    certificate of the server is judged by the config; a wrong one is written to the journal and ends nothing.
  - It is done: O6 on this socket.
  - It is not done in its time, or it broke: O6 on the same socket all the same. A move has one line and one port. A
    second socket for this case was refused by the owner (2026-12-27): it makes the network side hard to follow.
  - It cannot be made (ECH, no TLS config to use, no route): O6 without it.
  - `lx.sniff_guard` has no say in it, on or off: its setting is for the temporary tunnel through the jump server.
  - **The turns.** Another kind of network knows the beginning of a QUIC connection and drops the flow or sends it elsewhere: the
    handshake spoils the port there, and the move gets no answer. The endpoint cannot tell the two kinds apart, and whether one
    opening has passed is partly chance. So the attempts go by turns, and nothing stops the turns.
    - An **attempt** is an opening that has come to the direct line. It is a **good** one when the tunnel has opened and a datagram of the
      server came 30 s after that or later. The time of the datagram counts, not of the break: the core sees a break 30 s and
      more after the server has gone silent. A network of the first kind may let a tunnel without the handshake open and lose
      it a second later.
    - The **default** is the mode of the last good attempt in this network; until there is one, with the handshake. A tunnel that has merely
      opened does not change it.
    - **The network has changed, or the device has slept**: all of it is forgotten, the default too, and the next attempt makes the handshake. What is known
      about one network says nothing about another, and a phone that wakes up may be in another one. A sleep is seen as in
      [221](../221-MASQUE_PAUSE_CUT/SPEC.md): the wall clock has gone 10 s or more further than the monotonic one since the last look.
    - **The same network, no sleep, the tunnel has broken**: the memory stays. After a good attempt the next one goes by the default. A tunnel by the
      default that has ended sooner than a good one is followed by one more by the default; if that one ends too soon as well, by the other way. Without this
      bound a tunnel that opens and goes silent would come again and again. In a network where nothing has worked yet every such tunnel is followed by the other way.
    - After an attempt that has failed the next one goes the other way: with the handshake, without it, with it again.
    - After a pause of the endpoint without a sleep of the device, and after its close, the next attempt goes by the default. A tunnel good by then has set it.
    - No attempts, the turn stays: F1, F2, a direct line that could not be bound, a refusal of the registration. An opening that goes on
      by O8, O9 or O16, or goes over to the carrier after a move without an answer (O19), is the same attempt. After O8, O9 and O19 it keeps the mode, after O16 it goes the other way, and the mode of the attempt is the one of
      its last opening.
    - The default and the turn live in memory until the core restarts. The number of attempts, the pauses (F5) and the times are the same.
    - Known limits. In the second kind of network every change of the network and every sleep costs one attempt that fails, about 6.5 s. So does every
      use, when a tunnel is used for less than 30 s at a time: it never sets the default. On Windows the clocks do not part in a sleep, so a sleep alone is not seen there.
      A change of the network the core has not noticed: the way that has worked is tried once more, and when it is silent in the new network, the silence lasts
      one tunnel longer, about 40 s. A sleep the tunnel has lived through ends the memory too: in the second kind of network the next opening costs one attempt more.
    - The outcome of the handshake itself is not looked at: in the second kind of network it may well be done, with
      a server that is not WARP.
    - An opening without the handshake writes one INFO line with the reason.

- **O18.** The **early order** is for a server that closes the carrier when a tunnel is requested from inside it. Cloudflare Zero Trust
  does so, and the main connection is lost with the carrier. Ordinary WARP does not, and the order of O4–O9 is the same for
  it as before.
  - **The sign.** The carrier has broken, there was no reply to the tunnel request, and QUIC had already sent a packet of its own with a
    short header: the server has answered its handshake. Such a packet of the server cannot be waited for: the server may close the carrier
    before it arrives. A break before QUIC had such a packet of its own is F1. A break after the 2xx reply is F1 too.
  - By the sign the endpoint remembers the early order, writes one INFO line and begins the next opening at once, from O1: without a pause, with
    15 s of its own. In the status it is no failure: `state` stays `connecting`, `lastError` does not change.
  - **What differs from O4–O9.** Only the packets of the handshake go into the carrier. The QUIC packets with a short header, the tunnel
    request among them, are held. The move (O17, then O6) begins when the handshake is confirmed, and the held packets are the first to leave
    the direct line. After the 2xx reply come at once the question of the move (O7), the check of the address (O16) and all that follows from
    them. There is no wait of O5, the connection is **narrow**, O9 does not run. O17 is made, takes its turns and counts attempts as usual.
  - **When the handshake is confirmed.** The server has to have the last message of the client (Finished): a move before that fails the opening.
    The word of the server about it is encrypted, so the endpoint waits for two events: a packet with a short header has come from the server, and
    one round trip with a margin (section 2) has passed since QUIC had the first such packet of its own, so its Finished had left. The packet
    of the server alone is not enough: it may send such packets before the Finished.
  - When a packet with a short header stands behind the handshake in one datagram, the datagram leaves with the same length and that packet
    spoiled in it, for the server to drop. It cannot be cut off: a datagram with an Initial packet has a least size.
  - A break of the carrier after both events does not hurt the opening: it is no longer needed. Before them it is F1.
  - No reply to the request in the time of section 2 is F3 with the text `no answer`; a direct line that could not be opened is F3 with the cause.
  - **The memory** lives as long as the endpoint: it is a property of the server, so neither a network change nor sleep ends it. An early opening
    that fails ends it: the next one goes in the usual order. Not counted are an opening cut by O10 and a failure that came before the main
    connection (the helper does not work): they say nothing about the order. An opening that goes on by O8 or O16 stays
    early.
  - **The two orders do not take turns without a pause.** When the early order fails too, the openings go so: a usual one, an early one right after it, a
    pause. The pauses between the pairs grow as in F5: the change to the early order does not reset their count.
  - A known limit. When the helper itself breaks the connection between the handshake and the reply to the request, ordinary WARP gets the early order too. The tunnel
    works, but TCP over IPv6 uses small segments until the endpoint is created again or an early opening fails.

- **O19.** **Which path to take through the helper.** The UDP path (M8) first; the carrier (M4) is the fallback.
  - The helper does not name UDP among the networks it carries, the memory of this rule is in force, or
    `handshake.mode: "h2"` is set (C9): the opening goes through the carrier, from O1, as before this rule. With `"h3"`
    and a helper that does not name UDP it is F1 with the text `the helper carries no UDP`.
  - With `handshake.mode: "h3"` a path that does not work is F1 with its cause: there is no next opening through the
    carrier, no memory is set, the retries follow F5.
  - Otherwise, instead of O1–O3, open UDP through the helper to the address and port of the server and start the main
    connection by O4. From there the opening follows O5–O9, O16 and O17 unchanged; in O7 the UDP through the helper is closed
    instead of the carrier.
  - **The path does not work** when UDP through the helper did not open in 5 s, when no datagram came through the helper within 2 s
    of the first one sent, or when the main connection got no 2xx reply for any other reason: a server that is not WARP
    answered the handshake, the connection broke. The endpoint then remembers it, writes one INFO line with the cause and
    starts the next opening at once, through the carrier: with no pause and with its own 15 s. In the status this is not a
    failure: `state` stays `connecting`, `lastError` does not change.
  - Not counted: an opening cut by O10 and a registration refused by WARP (110, G13): they say nothing of the path.
  - After the 2xx reply the path works, but for the case below. Any other failed move (F3) says nothing of the path, and no memory is set.
  - **The move from the UDP path got no answer** in the time of the move (the text `no answer` of F3; not a broken connection, not
    an opening cut by O10 and not the other texts of F3): this is a path that does not work too. The endpoint sets the same memory,
    writes one INFO line and starts the next opening at once, through the carrier: with no pause and with its own 15 s. In the
    status this is not a failure. The cause is on the side of Cloudflare (section 8): a connection opened over UDP through the
    helper comes to any of the servers behind the address, and some of them get no packets from the direct line, which arrives at
    another data centre; a connection opened inside the carrier comes only to those that do. The endpoint decides nothing by the
    connection ID: its format is not ours and is not promised. With `handshake.mode: "h3"` it is F3 at once, as before.
  - For O17 this is the same attempt: the opening through the carrier keeps the mode of the handshake. The failure does not depend
    on the handshake (section 8).
  - When the move gets no answer in the opening through the carrier that follows too, at once or after it went on by O8, O9, O16
    and O18, the memory ends: the direct line is to blame, not the UDP path. This is F3 with both causes (F8), and the attempt
    after the pause begins with the UDP path again. On a line where UDP to the server is blocked an attempt so costs two moves,
    about 11 s.
  - The **memory** "the helper carries no UDP" lasts 1 hour or until the network changes, whichever comes first; sleep does
    not end it. Then the next opening starts with the UDP path again. It belongs to the endpoint, not to the helper: a group
    as the helper may pick another member.
  - The memory ends when the opening that follows the failure of UDP at once ends with F1 and without a 2xx reply: a helper that is down or not
    up yet says nothing of its UDP. The attempt after the pause begins with the UDP path again. F2 and F3 there leave the memory as it
    is, but for a move without an answer after the same on the UDP path (above): the temporary tunnel has opened, so the helper is up and its UDP alone did not work.
  - The **early order (O18)** belongs to the carrier alone. On the UDP path the server has nothing to close, and the opening
    takes the usual order, with the wait of O5; the memory of O18 is neither read nor changed on this path.
  - `lx.sniff_guard` does not act on the UDP path: there is no decoy datagram. A jump server that reads the server name from
    the QUIC packet and follows it gives silence or a server that is not WARP: the opening goes over to the carrier, where
    O15 acts.
  - Both paths failed: F8.

## 5. Failures

- **F1.** Helper or carrier. The opening fails with `handshake detour <tag>: <cause>`.
- **F2.** Main connection through the carrier. The opening fails with
  `handshake through <tag>: <cause>`.
- **F3.** Move. The main connection is closed, the opening fails with
  `move to the direct line: no answer; UDP to the server may be blocked`, with
  `move to the direct line: over UDP: no answer; temporary tunnel: no answer; UDP to the server may be blocked` when there was no
  answer on both paths in a row (O19), with
  `move to the direct line: the server went silent after the first answer` (the silence of O8), with
  `move to the direct line: the server has not verified the address, smallest datagram N bytes` (O16), or with
  `move to the direct line: <cause>` when the socket could not be bound or the connection broke,
  during O9 too.
- **F4.** In every failure the carrier and the main connection are closed, and **the endpoint
  never opens the tunnel without the helper**: not over HTTP/3 from the direct line, not over
  HTTP/2. No datagram of the main connection leaves the direct line before O6. The handshake of O17 is no exception:
  it comes after the carrier has opened the main connection, and no tunnel is asked for on it. In the early order (O18) the tunnel
  request leaves from the direct line, on a connection that was opened through the helper.
- **F5.** After a failure the endpoint retries by its usual rule: 1 s, doubling, at most 1 min,
  from the start of section 4. A network change and a wake start at once, as today. A narrow line
  found by O9, a UDP path that did not work (O19) and an address not verified by O16 are not failures while the series lasts, and they leave the pauses between failures as long as they have grown: the next opening starts at once and has 15 s
  of its own. The pauses begin anew after a tunnel that has opened, a network change and a sleep of the device, also when that came during a pause.
- **F6.** A main connection that reached `direct` and broke later is an ordinary break: F5.
- **F7.** F1–F3 are failed attempts in the terms of 203: `down` between attempts, the text in
  `lastError`. An opening ended by O9 or O16 leaves nothing there, `state` stays `connecting`.
- **F8.** When the UDP path did not work and the carrier did not open after it, the text of F1 names both causes, and so does that of
  F10 after a UDP path that did not work:
  `handshake detour <tag>: over UDP: <cause>; temporary tunnel: <cause>`. When UDP was not tried, the text is as before.
  The cause of a UDP path whose move got no answer (O19) is `move to the direct line: no answer`. When the move from the carrier
  after it got no answer either, the text of F3 names both causes, the code is `direct_line`:
  `move to the direct line: over UDP: no answer; temporary tunnel: no answer; UDP to the server may be blocked`.
- **F9.** When every try of the carrier ended with a server that is not WARP (O2), the cause gets
  `; the server address may not serve WARP over HTTP/2`: this is how the addresses that take HTTP/3 only answer, such as
  `162.159.198.1` and `162.159.199.1`.
- **F10.** When the carrier has opened, and the main connection inside it has not got a single datagram from the server before its
  time ran out or its handshake was answered by a server that is not WARP, the cause of F2 gets
  `; the server address may not serve WARP over HTTP/3`: this is how the addresses that take HTTP/2 only answer, such as
  `162.159.198.5`. For another server the whole text is `handshake through <tag>: the server that answered is not WARP: <cause>; the
  server address may not serve WARP over HTTP/3`. In any other case the text is as before.

## 6. The size of TCP segments over IPv6

The rule of [197](../197-MASQUE_PATH_PROBE/ALGORITHM.md) decides by two large datagrams read
from the socket. After a move there are not two: on a line that passes everything exactly one
datagram of 1452 bytes comes to the direct line (12 of 12; one opening of 10 in the last series had one
more, of 1403), on a narrow line none did (0 of 276 sent). So for a connection opened with the key the sign is set another way:

- **W1.** A connection starts with the small MSS (1087).
- **W2.** It gets the full MSS when both hold: it is **wide** by O5 (WARP chose large packets),
  and one large datagram has been read from the direct socket after it was bound in O6 (the direct
  line carries them). What came through the carrier does not count. By O9 a wide connection
  carries traffic only after that datagram, so its first TCP connection has the full MSS already. The
  journal line about it is the one of 197, at most once per connection.
- **W3.** A **narrow** connection, by O5 or by O13, keeps the small MSS until its end, whatever comes
  to the direct line.
- **W4.** The counting of 197 (two datagrams) does not run on a connection opened with the key.

## 7. What stays as it is

- **S1.** Once reported as open the main connection is the endpoint's ordinary HTTP/3 connection: the MTU
  limit ([196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md)), sleep (110).
- **S2.** The helper counts as referenced by the endpoint: an `on_demand` helper is not put to
  sleep, and a group that is only a helper is not held back, while the endpoint exists.
- **S3.** The carrier is not an endpoint: it has no tag, no routes, no place in groups, in the
  status or in the connection test, and carries nothing but M4. It has an HTTP client of its
  own and touches no state of the endpoint: the memory of an HTTP/3 failure and the version
  marks ([199](../199-MASQUE_RESTART_VERSION_MARKS/SPEC.md)), the counters and fields of the
  status (203), the carrier record of `lx.sniff_guard`. The label of the path through the jump server is
  shared on purpose (O15).
- **S4.** A connection that sleeps and wakes pays a whole opening again; the helper has to be
  reachable every time, not once.
- **S5.** A rotation of the connection works as without the key: the endpoint has one tunnel,
  and the next one opens after the old one ended, by section 4. The traffic waits for the time
  of an opening.
- **S6.** A delay measurement does not wait for the opening (110, G6) and a group repeats it
  after 5, 15 and 30 s ([019](../019-URLTEST/ALGORITHM.md)): nothing changes. `lx.fast_fail`
  ([187](../187-FAST_FAIL/ALGORITHM.md)) reads the addresses of the endpoint and never dials:
  it does not apply to the dial through the helper.
- **S7.** **What is seen from outside.** Every opening writes at INFO which path it takes, and the change to the carrier, with
  its cause, as a line of its own. The status (203) gets five fields. `handshakeDetourStage` is the step of the opening that
  runs now:

    | Value | When |
    |---|---|
    | `udp` | the handshake over UDP through the helper: up to the 2xx reply and the wait of O5 |
    | `tunnel` | the carrier is being opened, or the handshake goes through it: up to the same place |
    | `moving` | the move to the direct line: from O17 and O6 to the end of the opening, with O16 and O9 |
    | empty | no opening runs: it has ended, well or with a failure; the path is not chosen yet; there is no key |

  The value is set when the step begins and cleared when the opening ends, whatever its end. An opening that goes on by itself
  takes the steps anew. In the early order (O18) `moving` comes before the 2xx reply.

  The other four fields are about the last opening; they stay until the next opening. While `state` is `connecting` they tell of
  the opening that runs alone: it begins with empty fields, and before it begins the fields are empty, so that the end of the
  opening before it is not taken for the current one. An opening that asked for no new connection (one more tunnel on a
  connection that has moved already) leaves the former values when it ends.
  - `handshakeDetourUDP` — the UDP path: empty (not tried), `ok` (the 2xx reply came) or `failed` (no 2xx reply, or the move
    from it got no answer and the opening went over to the carrier);
  - `handshakeDetourTunnel` — the carrier over HTTP/2: empty (not opened), `failed` (did not open), `open` (opened, no 2xx reply
    through it) or `ok` (the 2xx reply came);
  - `handshakeDetourMoved` — the connection has moved to the direct line (O7);
  - `handshakeDetourFailure` — the code of why the opening failed; empty while it runs, after one that succeeded and without
    `handshake.detour`:

    | Code | When |
    |---|---|
    | `helper` | F1 without the hint of F9: nothing opened through the helper |
    | `no_udp` | F1 with `handshake.mode: "h3"`: the helper does not name UDP, or the UDP path did not work |
    | `server_no_http2` | F9 |
    | `server_no_http3` | F10 |
    | `handshake` | any other F2, a refused registration among them |
    | `direct_line` | F3, any of its texts, the one with both causes among them (F8) |

  An opening that goes on by itself (O8, O9, O16, O18, O19) sets no code. The openings that follow a UDP path that did not work at
  once keep its `failed` in `handshakeDetourUDP`: otherwise it would be seen for a moment only. The field `handshakeDetour` is as before.

## 8. Measurements

The board, a home line in Israel, a live WARP, server `162.159.198.2:443`, 2026-12-24. Throwaway
builds, more than 100 openings; the build with the rules as they are now is at the end of the section. The full record is in [HISTORY](HISTORY.md).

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
- **The builds before O9, O13 and O14**, one socket for the whole move, a helper in Milan, `mtu` 1300. They
  did not check the direct line and gave QUIC the large datagrams of the carrier after the move too. The variants went in
  turns. The narrow line passes nothing above 1312 bytes down:

  | Series | Openings | Move confirmed at once | Silent after the move | IPv4 1 MB | IPv6 1 MB | Opening, median / worst |
  |---|---|---|---|---|---|---|
  | narrow line, no key | 30 | — | 0 | 30 | 29 | 0.25 / 0.34 s |
  | narrow line, key | 30 | 30 | 2: one wholly, one over IPv4 | 28 | 29 | 0.96 / 1.10 s |
  | narrow line, key, no wait of O5 | 30 | 30 | 1, over IPv4 | 29 | 30 | 1.15 / 1.66 s |
  | narrow line, key, no large datagrams of the carrier for QUIC | 30 | 30 | 2, both wholly | 28 | 28 | 2.15 / 3.07 s |
  | ordinary line, no key | 10 | — | 0 | 8 | 9 | 0.28 / 0.31 s |
  | ordinary line, key | 10 | 10 | 0 | 10 | 10 | 0.95 / 1.04 s |

  The move on one socket was confirmed at once in 90 of 90 openings on the narrow line and in 10 of 10
  on the ordinary one, where the full MSS came in 10 of 10. The three downloads without the key that did
  not pass on the ordinary line lost nothing at the relay; the cause is not known.
- **Silence over IPv4 alone.** The server sends packets of 1316–1329 bytes over the direct line, and the
  line loses them. It takes that size from a large datagram that came through the carrier and was
  acknowledged from the direct line. The build that kept such datagrams from QUIC had no such case in 30;
  a build that went on reading the carrier for 20 s after the move had large IPv4 packets in 14 openings
  of 60. O6, O9 and O13 answer this.
- **Whole silence.** In 5 openings of 180 with the key on the narrow line these builds got nothing from
  the server after a confirmed move, not even small packets. The core notices such a connection after
  about 30 s (`timeout: no recent network activity`) and opens the tunnel again.
- **The build with the rules as they are now**, the same helper, server and `mtu`, every opening in a new
  process of the core, so the narrow mode is never remembered from the one before:

  | Series | Openings | Went to the narrow mode | Silent after the move | 1 MB downloads, IPv4 + IPv6 | Full MSS | Until the tunnel is open, median / worst |
  |---|---|---|---|---|---|---|
  | narrow line, no key | 30 | — | 0 | 30 + 29 of 30 + 30 | 0 | 0.28 / 0.64 s |
  | narrow line, key | 60 | 60 | 0 | 60 + 60 of 60 + 60 | 0 | 3.12 / 9.61 s |
  | narrow line, key, PATH_RESPONSE padded to 1200 bytes | 150 | 150 | 0 | 150 + 150 of 150 + 150 | 0 | 3.94 / 10.76 s |
  | ordinary line, no key | 10 | — | 0 | 10 + 9 of 10 + 10 | 10 | 0.26 / 0.28 s |
  | ordinary line, key | 20 | 0 | 0 | 20 + 20 of 20 + 20 | 20 | 1.00 / 1.13 s |
  | 20% of losses both ways, no key | 10 | — | 0 | 9 + 10 of 10 + 10 | 9 | 0.75 / 3.23 s |
  | 20% of losses both ways, key | 30 | 6 | 3 | 27 + 26 of 30 + 30 | 23 | 1.41 / 3.13 s |

  - Silence, whole or over IPv4 alone, on the narrow line: 0 of 210 with the key, against 5 whole of 180
    and the cases over IPv4 before these rules.
  - The padding of PATH_RESPONSE, which RFC 9000 §8.2.2 asks for and quic-go leaves out on the active path,
    makes no difference: 0 of 150 with it, 0 of 60 without. It is not in the branch.
  - The move in the narrow mode was not confirmed at the first try in 3 openings of 210: F3 after 5 s, then
    F5, and the third opening brought the tunnel up, 9.6–10.8 s after the start.
  - With 20% of losses 6 openings of 30 took an ordinary line for a narrow one. The server had not sent them
    the large datagram at all: it had not verified the address (O16).
  - "Silent" with 20% of losses means that no request in 13 s got its answer within 2 s; the datagrams of
    the server went on coming. Requests failed in nearly every opening there, without the key too, and 10
    openings without it are too few to compare.
- **A cut ClientHello through jump servers**, 2026-12-24, `record_fragment` on the node, server
  `162.159.198.2`. A VLESS server that goes by the server name: whole 0 openings of 5, cut 5 of 5; with
  `162.159.199.2` 0 of 5 and 4 of 5. With `lx.sniff_guard` and one repeat, before the order of O15 was as it
  is now: 4 of 5, one of them at the third try; from a clean label 1 of 3. Through Frankfurt, which does not
  go by the name, another server answered the first cut ClientHello in 3 openings of 5;
  without a jump server a cut one passed 20 of 20.
- **Single handshakes through the same servers**, 2026-12-24. The exit of the Swedish server reaches another
  server at the address of WARP in about half of the connections, whatever the ClientHello says: 19 of 40
  reached WARP without a server name, 95 of 200 with a cut one, 0 of 40 with a whole one. Frankfurt:
  15 of 20 without a name, 16 of 20 with a cut one. The board's own line: 60 of 60. With three tries, two of
  them cut, 14 openings of 20 passed through the Swedish server. Six tries were not run on the stand.
- **What the silence with 20% of losses was.** The datagrams of the journals above, counted on 2026-12-25: in 5
  openings of 90 with the key the server sent 2.93–2.99 times what it got, most of its datagrams exactly three
  times ours (102 → 306, 122 → 366, 187 → 561), for 9.4, 11.7, 13.9 and 24.9 s and in one to the end of the
  journal, 31 s. In 4 of them the limit went 50–60 ms after a datagram of ours of the size of a PATH_RESPONSE.
  13 openings of 90 stayed under the limit longer than usual; in all 13 the first PATH_CHALLENGE or the answer
  to it was lost. Without losses the limit is off 0.1–0.2 s after the move. All 16
  openings of the 90 that took the line for a narrow one were under the limit too: their first connection had
  no proof of O16 and not one large datagram was sent to it.
- **The rule of O16 against the journals** of all series, 2026-12-25; the builds that made them asked fewer
  questions or none, so the proof came later than it would.
  - Silent for 9 s and more with losses, the full journal kept: no proof in 9 openings of 9. In the 6 of the board's
    first run, whose journal has only the lost datagrams, no small one before the end of the silence.
  - Without losses: the proof 0.16–0.17 s after the bind, at most 0.19 s, in 120 connections of 120.
  - A line that loses all above 1272 bytes, 15 openings, 38 connections: the proof in 28. In 4 nothing came after the
    first answers, the server padding everything to 1452 bytes: the rule for silence. In 6 the limit was real:
    in all 6 a probe of the packet size had left with the first question, in none of the other 32.
  - The build before the last two rules opened 6 of these 15 more often than it had to, 13.4 s at worst.
- **Tunnels where TCP waits.** Without losses, a jump server on the board's own line: WARP acknowledged every
  datagram in 55–80 ms and answered DNS in 60–80 ms, but a SYN over IPv4 and IPv6 after 0.6–41 s, a time of its own
  for each tunnel. First requests above 2.5 s: 9 openings of 56 and 6 of 56 in two builds. Through Milan
  2 openings of 230 had it above 0.3 s, at most 1.2 s. The cause is on the side of WARP and not known; no
  rule answers this yet.
- **IPv6 that gives nothing**, the board, 2026-12-25, builds before the hold of O5. TCP over IPv6 opens, short
  answers come, full segments never do, until the end of the tunnel; IPv4 works. At night 8 openings of 40 without
  losses in rc.12, by day 0 to 5 of 120.
  - Proven: the link with the acknowledgement of the large datagram. In the 269 openings of the night run it had left
    before the move in all 62 with a dead IPv6, and from the direct line in all 207 with a live one.
  - Proven: the result of the hold. In turns within one hour rc.12 was dead in 4 openings of 50, the builds with
    the hold in 0 of 150.
  - Not explained: rc.12 with a pause of 5 to 700 ms put before the change of the socket sent the acknowledgement
    past the direct line in 74 openings and IPv6 lived in all of them. So it is necessary and not sufficient. A
    guess: WARP drops an acknowledgement that comes by the old path after it has seen the new one.
- **The price of O16 with 20% of losses**, the board, 2026-12-25, from the start of the process, which itself takes
  1.4 s, until the tunnel is open, median / 90th percentile / worst: 3.62 / 6.83 / 9.77 s in 60 openings, against
  3.18 / 4.59 / 5.35 s in 30 of rc.12. 20 openings of 60 were made again, one was taken as it is; silent for 9 s
  and more 0 of 60. Without losses 2.86 against 2.81 s, none made again.
- **What the reopenings of that series were**: 25 connections without the proof. 17 stayed under the limit until they
  were closed, 8 had got more than three times by then. The smallest datagram that came was of 123 bytes or more in
  all but 2, and there the small ones came after the check had ended: a longer ACK was not the cause in any, and 60 bytes in
  place of 40 would not have saved an opening. Needless were at most 5, where large datagrams alone went past the limit.
- **The build with the hold and without O16** in the same series: 2 openings of 30 silent, 10.5 and 33.5 s after the
  tunnel was reported as open. Both were under the limit of O16: the server sent 2.95–3.00 times what had
  reached it, to 10.4 s in one, to 1.6 s in the other, where it then stopped for good, and nothing below 123
  bytes. No proof of O16 in the first second of either.

- **A server on IPv6**, `2606:4700:103::2`, the board, 2026-12-25, a build that held the reply behind the large
  datagram. The tunnel opened in all series, IPv6 lived in all 100 openings, with small segments. In all of them the large
  datagram had come before the 2xx reply; over IPv4 it comes 215 ms after it or later. From the start of the process
  until the tunnel is open 3.93 s against 2.94 s over IPv4, medians without losses. The move failed in 7 openings of 124,
  over IPv4 in 0 of 20: WARP answered the first question and none of the 11 after it.
  - The hold took 0.5 s of that second.
  - Not explained: the failed moves and the other half. A guess: acknowledgements half a second late made WARP
    take the line for a slow one.

- **The failed moves over IPv6**, the board, 2026-12-25. By the first move 20 openings of 100 failed, in other series
  5 to 17%; over IPv4 beside them 0 of 40. The cause is not known.
  - All the moves begin alike: the first question, 366 bytes of the server, our answer to its check. Then nothing for
    0.35 s. In 165 of 180 moves that went well two datagrams of 1200 bytes came one round trip after our second pair of probes. In
    the failed ones nothing came any more, whatever we asked.
  - Checked and not confirmed: the size of the packets. The line of the board carries 1412 bytes over IPv6, nothing above
    1406 came, and over IPv4 every opening began with 1452. A build that never let WARP have the acknowledgement of its large datagram
    failed as often: 14 of 100 against 7 of 40 without that rule.
  - In the 240 moves that went well the second datagram came after 0.51 s at most, with 20% of losses 0.96 s. The
    1.5 s of O8 come from this. With them a failure costs 2.4 s, not 6.6; the opening takes 3.09 s at the median, 5.3 at the
    90th percentile and 8.5 at worst; over IPv4 2.84, 2.96 and 3.09 s.
- **UDP over IPv6 inside the tunnel**, server on IPv6, `mtu` 1300: packets of 1252 bytes pass, of 1300 do not. Over IPv4 1400 pass.
- **The handshake on the direct line (O17)**, the board, 2026-12-27, server `162.159.198.2:443`, `mtu` 1300, jump servers
  in Milan and Amsterdam. The build began the handshake with a packet of `mtu` + 51.
  - 20 openings through each jump server, without the handshake and with it: the tunnel is open and the country is that
    of the jump server over IPv4 and IPv6 in 40 of 40 and 40 of 40. The handshake takes 141 / 153 ms and 134 / 196 ms,
    median / worst. From the first line of the journal until the tunnel is open 1180 / 1399 ms without it, 1310 / 2020 ms
    with it: 130 ms more at the median. The worst was slow inside the carrier, before the handshake.
  - 30 minutes, a check every 45 s over IPv4 and IPv6: no failure and the same country in 82 of 82, in both builds.
  - 20% of losses: open 15 of 15 in both, none silent for 13 s. From the start of the process 4.20 / 6.41 s against
    3.47 / 5.29 s. In 4 moves of 19 the handshake did not end in 0.4 s.
  - A made-up filter that loses a UDP flow whose first datagram is not an Initial, a second after its start: without the
    handshake the tunnel went silent in 5 openings of 5, with it all 5 lived for 20 s and gave 1 MB.
  - The relay saw no datagram of the left connection after its Finished message.
- **Two networks with a filter**, a mobile and a wired one, 2026-12-27, the same build: before, the tunnel opened there and was
  silent from the first request on; now it carries traffic and the exit is in the country of the jump server. The
  handshake took 65 ms.
- **The handshake by turns (O17)**, the board, 2026-12-28, a live WARP; the networks are made up. Three WARP nodes in a chain, the last one with
  the key and `lx.sniff_guard` on in the second and the third row, or one node with a jump server in Milan in the last one. Every opening counted is a new process
  of the core.

  | Network | `rc.14` | By turns |
  |---|---|---|
  | ordinary | 5 of 5 at the first attempt, 5.43 s | 20 of 20 at the first attempt, with the handshake, 5.32 s |
  | drops a flow that begins with an Initial | 0 of 3, 12 attempts | 10 of 10 at the second attempt |
  | sends a flow elsewhere by the name in the Initial | 0 of 3, 15 attempts | 10 of 10 at the second attempt |
  | loses a flow without a beginning a second after its start | 3 of 3 at the first attempt | 10 of 10 at the first attempt |

  - In the second and the third network the tunnel then worked for 36 s and the network changed: the first attempt went without the handshake and
    opened the tunnel in 20 of 20. In 6 of them its flow was cut after a minute more: the core saw the break 42 s later, and the first attempt opened
    the tunnel again, 3.5–3.9 s after that, in 6 of 6.
  - The attempt that fails costs 6.5 s with one node and 9–11 s in the chain.
  - The fourth network with the default "without", brought from the second one: the tunnel opened and was silent, the core saw it 31 s after the
    opening, and the next attempt made the handshake; the first answer came 36 s after the change of the network in 3 of 3.
  - The fourth network, the first attempt lost by a short failure of the line: the first answer came 33 s after the line was back in 3 of 3, against 2 s in
    `rc.14`, which makes the handshake every time.
  - A build in which an open tunnel stopped the turns opened without the handshake every time in both cases, to the end of the run: 5 silent tunnels in
    150 s and 7 in 200 s.
- **Cloudflare Zero Trust**, the board, 2026-12-30, a live registration, a trial build of the early order: a pause of 300 ms from the first packet
  of the server with a short header, without O17, its own such packets dropped until the move.
  - The usual order: the carrier is closed 0.1–1 s after the tunnel request, in every opening. Any second connection of that registration
    over QUIC begun from inside its tunnel does the same. Connections not inside one another both live.
  - A move at the moment of the break: 0 of 4, the server is silent on the direct line.
  - The early move: 3 of 3, 10 answers of 10, the exit stays that of the helper.
  - Ordinary WARP works inside its own tunnel and inside the one of Zero Trust; `handshake.detour` with it went in the usual order on the same build.
- **The UDP path (O19)**, board, 2027-01-02, a trial build from `40fbcd2b51` with a switch of the path, the helper is AdGuard
  (TrustTunnel) in Amsterdam.
  - `162.159.198.2:443`: the carrier 3 of 3, the UDP path 3 of 3, exit AMS/NL in both.
  - `162.159.198.1:443`: the carrier 0 of 3 (a server that is not WARP, 6 tries), the UDP path 3 of 3, exit AMS/NL; the same
    country in 5 checks of 5 over 2 minutes.
  - The large datagram of O5 came on the UDP path in every opening, after 0.30–0.37 s.
  - From the start of the process to the answer of a site, 10 openings each, median: without the key 0.85 s, the carrier
    2.12 s, the UDP path 2.07 s.
  - The carrier over HTTP/3 instead of HTTP/2: 0 of 6, `QUIC connection is unable to carry 1280 bytes packets`.
  - Cloudflare Zero Trust, `162.159.197.2:8443`, 3 openings each, every one a new process. The carrier: two openings in a row,
    the second in the early order, 3.2 s, the connection is narrow. The UDP path: the usual order at the first try, 1.85 s, the
    large datagram came in 3 of 3.
  - Not checked on the UDP path: other helpers, a narrow line, losses, a server on IPv6, networks with a filter, a jump server
    that follows the name. The trial build could not go over to the carrier.
- **The move from the UDP path through a distant helper**, board, 2027-01-02, the helper is AdGuard (TrustTunnel) in Dallas, server
  `162.159.198.2:443`, the client in Israel.
  - The UDP path: the handshake always passes, and the move got an answer in 11 openings of 15, 8 of 10, 9 of 12 and 19 of 24;
    with `handshake.warmup: false` in 8 of 12. The carrier (`handshake.mode: "h2"`): 36 of 36, `rc.18`: 10 of 10, the whole tunnel
    through the helper without a move: 10 of 10. Through a helper in Amsterdam the UDP path did not fail once, about 20 openings.
  - In a failure our packets leave from the direct line, the write gives no error, and not one datagram comes to the direct line
    in 5 s. The server repeats its packets through the helper 0.23, 0.98 and 2.48 s after the move began, so it does not get our
    packets from the direct line. The handshake of O17 on the same socket before that takes 0.13 s.
  - The connection ID the server gave, 20 bytes: bytes 1–4 XOR bytes 9–12 give a number whose first byte was `05` in all 5
    failures of 24 and `00`, `02`, `03` or `04` in all 19 that worked; the 10 openings through the carrier had `00` and `02`
    alone.
  - The conclusion: the cause is on the side of Cloudflare. A connection opened over UDP through the helper comes to any of the
    servers behind the address, and some of them get no packets that arrive at another data centre: the direct line from Israel
    does not arrive where the helper in Dallas does. A connection opened inside the carrier comes only to the servers that do.
    The ID is a record of the measurement alone: its format is not ours and is not promised, and the core decides nothing by it.
  - The change to the carrier (O19) was checked on the loopback stand, not yet on the board.
- **A mobile network that spoils some flows**, a phone, 2027-01-02, IPv4, `rc.15`, a tunnel opened again and again by hand.
  - With the handshake 7 moves of 62 got nothing from the direct line in 5 s; on Wi-Fi 0 of 17. It does not depend on the handshake: 3 of 32 where it was
    done, 4 of 30 where it did not end in 0.4 s. A live line answered in 64–272 ms.
  - Without the handshake the server did not verify the address in 19 moves of 21.
  - In that build a series kept its mode and a tunnel not verified was taken as it is: one move lost cost 46 s without a connection.
  - The rules as they are now have been checked on the loopback stand, not on the phone.
- **Why a tunnel not verified is not taken**, by the series above with 20% of losses. Of 60 openings by O16 one was taken as it is, and it came alive
  sooner than in 9 s. Now it is a pause of 1 s and another opening, about 2.2 s at the median. In the build without O16 2 openings of 30 under the
  limit were silent for 10.5 and 33.5 s. So about one opening in 60 pays 3–4 s, and a silent tunnel does not come. No series has been run with the
  new rule on a line with losses.
- The series of 2026-12-28 above were run with a default that outlived a change of the network; it no longer does (O17).
- Not checked: hours of work on a network with a filter, other providers; the handshake on a narrow line; `lx.sniff_guard` on.

## 9. Scenarios

| № | Situation | Result |
|---|---|---|
| 1 | Helper abroad | tunnel open, traffic direct, exit country of the helper |
| 2 | Helper down | F1, no tunnel, nothing leaves the direct line; retries by F5 |
| 3 | Helper up, UDP to the server blocked on the direct line | F3, no tunnel. When the opening went over UDP through the helper and `handshake.mode` is `auto`, an attempt is two openings and two moves, about 11 s, and the text names both paths (O19, F8) |
| 4 | The helper lands on a server that is not WARP | the carrier is opened again, up to 6 tries (O2) |
| 4a | The jump server goes by the server name of the ClientHello, `lx.sniff_guard` is on | the second try or a later one, with a cut ClientHello, reaches WARP; the next openings begin with a cut one (O15) |
| 5 | The endpoint slept and woke | a whole opening through the helper again |
| 6 | Wi-Fi gave way to a mobile network | the same |
| 7 | The helper died after the move | nothing changes until the next opening; then 2 |
| 8 | The key without `profile: cloudflare`, with `detour`, or with `version: 2` | load error |
| 9 | The endpoint is in a urltest group, the helper is down | the endpoint fails its checks, the group uses the other nodes (S6) |
| 10 | The network changes while the connection is `carried` or `moving` | the opening ends, a new one starts from the helper (O10) |
| 11 | The core has just started | the first opening begins after the outbounds started (C5) |
| 12 | A chain covers every node of the config | the endpoint with the key is left out and named in the list of changes (C7) |
| 13 | The large datagram did not come through the carrier in 1 s | the move goes on, the tunnel is open without O9, TCP over IPv6 uses small segments until the end of the connection (W3); nothing is remembered |
| 14 | The direct line passes no large datagrams | the first opening after a network change costs two openings (O9), about 3 s, the next ones one (O13), the first after an hour two again (O14); TCP over IPv6 uses small segments |
| 15 | The only large datagram after the move was lost on an ordinary line | the line is taken for a narrow one: one more opening and an hour without large packets. An accepted price; most of such openings with 20% of losses had another cause, № 20 |
| 16 | The helper accepts the connection and says nothing | F1 at the deadline of the opening |
| 17 | The helper died between the two openings of a narrow line | F1, no tunnel, nothing leaves the direct line (F4); the memory stays |
| 18 | The move in the narrow mode is not confirmed | F3 after 5 s, then F5; the tunnel is up in about 10 s (3 openings of 210) |
| 19 | The server stops answering after a confirmed move | an ordinary break (F6): the core notices after about 30 s and opens the tunnel again |
| 20 | The server has not verified the address of the direct line: its question or our answer to it was lost | the tunnel is opened again at once, at most twice (O16), each time the other way (O17): 1–2 s of the check and a whole opening each time. No opening begins with less than 5 s left of the 15 s. Then it is F3, a pause by F5 and the other way again |
| 20b | A mobile network spoils some flows, and the server never verifies a flow without the handshake there | F3 after 5 s, a pause, an opening without the handshake is not verified, the next one at once makes the handshake and opens the tunnel |
| 20a | A wide connection, nothing comes to the direct line for 1 s after the move, and the line is an ordinary one: Wi-Fi dropped out | taken for a narrow line (O16): one more opening and an hour without large packets. An accepted price, as № 15: the endpoint cannot tell the two apart |
| 21 | The move is late | the large datagram waits for it (O5, O6); later than 0.9 s TCP over IPv6 uses small segments |
| 22 | A server on IPv6 goes silent during the move | the next opening begins after about 1.8 s (O8), at most twice; the third silence is F3 |
| 23 | The network of the direct line loses a flow whose beginning it has not seen | the handshake of O17 is that beginning, the tunnel works |
| 24 | The network knows the beginning of QUIC or the name in it, and drops the flow or sends it elsewhere | the handshake spoils the port: F3 after 5 s. The next opening goes without it and opens the tunnel, and once that tunnel has worked for 30 s the default is without it, until the network changes or the device sleeps (O17) |
| 25 | The network of № 23, and the handshake was lost | the line has no beginning: F3 after 5 s. The next opening goes without the handshake and may fail too, the one after that makes it (O17). If the tunnel without it opens and goes silent, the core notices after about 30 s, and the next opening makes the handshake |
| 26 | The server closes the carrier at the tunnel request, as Cloudflare Zero Trust does | the first opening after the core has started is two openings in a row, the next ones go in the early order at once (O18); TCP over IPv6 uses small segments |
| 27 | The same, and UDP to the server is blocked on the direct line | a usual opening, an early one right after it, F3 5 s after the start of the move, a pause by F5; the next pair is the same (O18) |
| 28 | The helper carries UDP | the opening goes over UDP through the helper, no carrier is opened (O19) |
| 29 | The helper does not name UDP | the opening goes through the carrier, as before O19 |
| 30 | The helper names UDP but does not carry it | the first opening is 2 s longer: the wait, then the carrier; for the next hour the openings start with it (O19) |
| 31 | The server address takes HTTP/3 only, the helper carries UDP | the tunnel is opened over UDP through the helper |
| 32 | The same, the helper carries no UDP | F1 with the hint about HTTP/2 (F9) |
| 33 | Cloudflare Zero Trust, the helper carries UDP | the usual order from the first opening, the connection is wide; no early order is needed (O19) |
| 34 | Cloudflare Zero Trust, the helper carries no UDP | as No. 26: the early order (O18) |
| 35 | `handshake.mode: "h2"` | the opening goes through the carrier, as before O19; UDP through the helper is not tried (C9) |
| 36 | `handshake.mode: "h3"`, the helper carries no UDP | F1, no tunnel; the endpoint does not go over to the carrier (C9) |
| 37 | The config has the old key `handshake_detour` | it works as `handshake.detour`, with a WARN line at load; after two pre-releases it is a load error (C10) |
| 38 | The server address takes HTTP/2 only, the helper carries no UDP or its UDP path did not work | the carrier opens, the main connection inside it gets nothing or is answered by a server that is not WARP: F2 with the hint about HTTP/3 (F10), after such a UDP path with both causes (F8) |
| 39 | The helper is down or not up yet, and comes up later | UDP does not open, then the carrier does not: F1 with both causes (F8), nothing is remembered; the attempt after the pause begins with UDP again (O19) |
| 40 | The helper takes the dial of UDP and says nothing | after 5 s the next opening goes through the carrier with its own 15 s; with `handshake.mode: "h3"` it is F1, code `no_udp` (O19) |
| 41 | The move from the UDP path got no answer: the connection came to a server the direct line does not reach | after 5 s the next opening goes through the carrier and opens the tunnel; for the next hour the openings start with it (O19) |
| 42 | The same, `handshake.mode: "h3"` | F3 after 5 s, the pause of F5, the next attempt over UDP again (C9) |
| 43 | An application shows how the opening goes | `handshakeDetourStage`: `udp`, then `moving`; after the change `tunnel` and `moving` again; empty when the tunnel is open or the attempt has failed (S7) |
