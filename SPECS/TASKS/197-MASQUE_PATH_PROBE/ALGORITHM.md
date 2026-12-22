# ALGORITHM: 197 — MASQUE_PATH_PROBE

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

Status: the owner's decision of 2026-12-22, smaller TCP packets over IPv6 instead of the path probe
([HISTORY](HISTORY.md)). The task keeps the name of the probe.

## 1. Model

- **M1.** WARP does not put a TCP segment into the tunnel when the segment and 53 more bytes are
  larger than the UDP payload WARP has measured on the path to the client. Over IPv4 it lowers the
  segments to the path itself, over IPv6 only down to 1280 bytes. On a path up to 1360 the full-size
  segments over IPv6 vanish, and the connection hangs.
- **M2.** The size of the segments a server sends is set by the client: by the MSS in its SYN, and for
  an incoming connection in its SYN-ACK. It is agreed once, when the connection opens.
- **M3.** WARP starts its measurement from a payload of 1200 and raises it with probes: 1350, 1425 and
  further, on a narrow path between 1200 and 1350. A probe is a UDP datagram with a QUIC packet; its
  size is seen only on the outer UDP socket, it does not reach the datagrams of HTTP/3.
- **M4.** A wide QUIC connection is one that has brought two datagrams with a UDP payload from
  1333 bytes (1280 + 53). One is not enough: the acknowledgement of the probe may have been lost, and
  WARP stayed on a smaller size.

## 2. Values

| Value | | Basis |
|---|---|---|
| Small MSS | 1087 | 1200 − 53 − 40 (IPv6) − 20 (TCP): passes with the smallest payload WARP starts from. For IPv4 WARP itself sets 1107 = 1200 − 53 − 40 |
| Sign of a wide path | 2 datagrams from 1333 bytes of UDP payload | 1280 + 53; the same for an IPv4 and an IPv6 server |

## 3. Rules

- **S1.** The rules apply when `protocol` is `cf-connect-ip` (on 1.14 `profile: cloudflare`) and the
  tunnel is open over HTTP/3 (on 1.14 `vhttp` `h3`, or an `auto` that chose h3).
  There is no setting: neither an address nor a key is needed.
- **S2.** A QUIC connection has opened → it is narrow until proven otherwise.
- **S3.** The second datagram from 1333 bytes has come over it → it is wide until its end. The sign
  belongs to the socket of this connection; the sign of the last opened of the sockets not yet closed
  is in force. No open socket: narrow.
- **S4.** While the connection is narrow, every TCP packet over IPv6 with the SYN flag (SYN and
  SYN-ACK) that goes into the tunnel gets an MSS above 1087 replaced with 1087, and the TCP checksum is
  computed anew as a whole. A packet with IPv6 extension headers or with a broken option length is not
  changed. An MSS of 1087 and below stays. A SYN without an MSS stays as it is: without it the server
  sends at most 1220 bytes of payload, and such a connection hangs on a narrow path as it does now.
- **S5.** When the connection is wide, SYNs are not changed.
- **S6.** Connections already open are not changed: neither when the path turns out to be wide nor when
  the tunnel opens again.
- **S7.** Over HTTP/2 and HTTP/1.1 SYNs are not changed.
- **S8.** When the connection whose sign is in force (S3) becomes wide, the log gets one DEBUG line. An old
  connection living out next to a new one gives none, nor does it later, when its sign is in force again.

## 4. Invariants

- **I1.** The node sends nothing beyond what it would send without these rules.
- **I2.** A mistake towards "narrow" neither breaks nor hangs a connection: the segments are smaller,
  there are 12% more of them with `mtu` 1280, 14% with 1300, up to 24% with 1408.
- **I3.** On a wide connection the rules cost one read of the sign per batch of packets, on a narrow one
  also a check of the SYN flag of every outgoing TCP packet over IPv6.

## 5. Scenarios

| № | Situation | Result |
|---|---|---|
| 1 | Path 1340, a download over IPv6 | segments of 1147 bytes, the download passes over HTTP/3 |
| 2 | Path 1500, a connection 3 s after the tunnel opened | datagrams from 1333 have already come, full size |
| 3 | Path 1500, a connection in the first 0.3 s of the tunnel | small size until the end of this connection |
| 4 | Path 1500, the probes of WARP are lost | small size until two datagrams from 1333 bytes come |
| 5 | Wi-Fi gave way to a narrow network | a new QUIC connection, narrow again; the old full-size TCP connections hang, new ones pass |
| 6 | Path 1361–1377 | a datagram of 1350 does not pass, smaller probes from 1333 come; where only one passed, on 1361 for example, the size stays small |
| 7 | An application behind a TUN and one through socks | the SYN is changed the same way |
| 8 | A connection woke a sleeping tunnel | small size until the end of this connection |
| 9 | HTTP/2, IPv4, UDP, a server of another protocol | nothing changes |

## 6. What the rules do not cure

- UDP and QUIC inside the tunnel: the size of their datagrams cannot be asked for.
- Connections opened in another network or on a wide path (S6).
- A path that narrows in the middle of a QUIC connection.
- A SYN with IPv6 extension headers.
- The acknowledgements of two probes in a row were lost while the probes themselves arrived: the sign
  "wide" is false until the end of the QUIC connection. Acknowledgements in QUIC are cumulative, so
  this is rare.

## 7. Measurements

The largest datagram the node received, recordings from the board of 2026-12-22:

| Path | Recordings | Largest | First from 1333 bytes |
|---|---|---|---|
| 1340 | 2 | 1312 | did not come |
| 1500 | 4 | 1472 | after 0.4–1.2 s |

At the boundary WARP finds the exact size with its probes. By the recordings on the relay: path 1360,
at most 1332 passes; path 1361, 1333 after 1.6–1.7 s; path 1362, 1334.

A download of 0.3 MB over IPv6 from three servers, path 1340, live WARP over HTTP/3, `mtu` 1280:

| MSS in the SYN | Passed | Packets inside the tunnel |
|---|---|---|
| 1220 | 0 of 9 | no full ones, only a remainder of 352–607 bytes |
| 1140 | 9 of 9, 0.5–0.7 s | 1200 |

The servers follow the MSS of the SYN, WARP does not raise it. IPv4 with the same MSS: 6 of 6.

Path 1280, another line, the same three servers and the page 4pda.to:

| MSS in the SYN | Passed | Packets inside the tunnel |
|---|---|---|
| 1220 | 0 of 16 | only a remainder |
| 1140, 1150 | 0 of 8 | only a remainder |
| 1139 | 12 of 12 | 1199 |
| 1120 | 8 of 8 | 1180 |
| 1087 | 8 of 8 | 1147 |

The boundary matched the calculation: 1280 − 28 − 53 − 60 = 1139. The largest datagram received there is
1252, the connection stays narrow.

MSS 1087 on the board, 0.3 MB: paths 1280, 1340 and 1360, 6 of 6 each. The cost on a path of 1500,
10 MB over IPv6: median 1.91 s against 1.84 s with 1220, in pairs with the same server about 13%
longer, spread 1.5–3.3 s. There are 12% more packets. On a path of 1500 the measurement of WARP starts
during the handshake: in five tunnels of five a download right after the opening passed with the full
size.

## 8. Rejected

- The path probe: a large and a small ping to addresses from the config, and on a narrow path a move to
  HTTP/2. It needs a list of addresses, open connections break, and where HTTP/2 is closed the node is
  left without a connection. The downloads it cured were the same ones.
- Recognising a narrow path by a hole in the answer (a short remainder came, the full segments did not)
  and moving to HTTP/2: the first page hangs, open connections break, HTTP/2 has to be open. The sign
  is right: 26 hung connections of 26 and 0 false ones of 51.
- A small MSS always: on a wide path a download over IPv6 is about 13% longer (measured above), for
  nothing.

## 9. Insertions and tests

- The 1.15 line: the MSS is replaced in `transport/masque`, where packets go into the session: one place for the
  node's own stack and for packets from a TUN. The size of datagrams is seen in a wrapper of the outer
  UDP connection of this endpoint. The wrapper hides the socket from quic-go with any `udp_fragment`,
  otherwise quic-go reads the socket itself and the size is not seen; with `udp_fragment: false`
  fragmentation is forbidden by the dialer.
- Tests: S2–S6 on ready packets; a SYN with an MSS above, equal, below and without one, with other
  options before the MSS; the checksum; scenarios 1–9.
- Stand: paths 1280, 1340, 1360, 1361, 1370 and 1500, `mtu` 1280 and 1300, against a live WARP.
- The 1.14 line: the same S1–S8 for the `masque` outbound with `profile: cloudflare`. The MSS is
  replaced where the packets of the stack go into the tunnel (`pumpToTunnel`), the sign belongs to the
  session. The wrapper of the socket is the outermost one, right under quic-go. A session and its socket
  live together, so there is no choice between sockets. There was no probe there, section 10 does not
  apply to it.

## 10. What is removed

The 1.15 line only: 1.14 had neither the probe nor its keys.

- **D1.** The probe as a whole: the pings, the repeats, the verdicts, the move to HTTP/2 by a verdict,
  its log lines and the enlarged first QUIC packet (1352). The first packet is `mtu` + 51 again, unless
  `initial_packet_size` is set.
- **D2.** The keys `lx.masque.path_probe` and `path_probe` of an endpoint, their parsing, checks and
  schema. They were in no release, so there is no conversion of old configs: such a key is a load
  error, like any unknown one.
- **D3.** What stays: the move to HTTP/2 when HTTP/3 could not be set up, and the return to HTTP/3 after
  a network change ([199](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/199-MASQUE_RESTART_VERSION_MARKS/SPEC.md)).
