# SPEC: 195 — WG_WARP_SESSION_REFUSAL

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — a WARP node over WireGuard is silent for 15–20 seconds after the device returns from the mobile network to Wi-Fi |
| Status | I (implemented) — in `lx` and `lx-1.15`, released in `v1.14.10-lx.59` and `v1.15.0-lx.1-rc.8`. Checked: the fork's tests under `-race` on both lines (acceptance 1–5); a live WARP with the probe on the 1.14 library (acceptance 6): after a port change the answer comes in 0.27 s in 7 changes of 8, was silence for more than 4 s in 6 of 8. Not checked: on the emulator through the application (acceptance 7), a live ordinary WireGuard server (acceptance 8), a phone on a mobile network, WARP through AmneziaWG |
| Source | an L×Box emulator check 2026-12-20 (cores v1.14.9-lx.54 and v1.14.10-lx.57); probe runs against a live WARP 2026-12-20 and 2026-12-21 ([HISTORY](HISTORY.md)). The owner's decisions of 2026-12-21: the core learns to read WARP's refusal; the first byte `cf` stays a condition; the unknown byte of the session number is not compared; the packet counter is compared softly; the old keys are not wiped; the log shows the bytes |
| Lines | 1.15 (`lx-1.15`), on `sing-wireguard` since 2026-12-24: [`link_refusal_lx.go`](../../../transport/wireguard/link_refusal_lx.go) in our link and `Peer.RequestHandshake` in the fork `submodules/sing-wireguard`. 1.14 (`lx`): the fork `submodules/wireguard-go` — `device/lx_warp_refusal.go`, an insertion in `device/receive.go` and a field in `device/peer.go`. The rule of the match is the same; the condition "the peer is WARP" is of the 1.15 line only |

## Contents

- [Problem](#problem)
- [Behaviour](#behaviour)
- [Not covered](#not-covered)
- [Acceptance](#acceptance)
- [Removal condition](#removal-condition)
- [Related](#related)

## Problem

What the user sees: after the phone returns to Wi-Fi, everything routed through
the WARP node hangs for 15–20 seconds and then comes back by itself.

| Step | What happens |
|---|---|
| 1 | The device returns to Wi-Fi; its address and port, as the server sees them, change |
| 2 | The core goes on with the session it has: packets with the old keys, from the new address. This is how WireGuard is meant to roam, and an ordinary WireGuard server accepts them |
| 3 | WARP does not accept them. It answers every packet with a 16-byte refusal |
| 4 | The WireGuard library drops everything shorter than 32 bytes before looking at it, so the core sees silence |
| 5 | 15 seconds after the first unanswered packet the library's own timer (keepalive timeout 10 s + rekey timeout 5 s) starts a new handshake. It takes 60–200 ms, and the traffic is back |

Leaving Wi-Fi does not show the pause: the network disappears for a moment, the
core dropped the keys and started a new session at once. (Measured on the 1.14 line. On 1.15
a pause of the network drops the keys too, see [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md).)

Measured on the emulator, through the application, against a live WARP: a pause
of 15–20 seconds in 5 returns to Wi-Fi of 7 on lx.54 and in 7 of 7 on lx.57; in
0 of 16 moves to the mobile network. The released L×Box 2.26.5 carries lx.54, so
this is not a regression of lx.57.

### Why WARP refuses

A conclusion from the measurements, not a documented fact; the owner agrees with
it (2026-12-21). One WARP address is served by many machines. A session lives on
the machine that did the handshake. A packet from another source port reaches
another machine, which does not know the session and refuses. Sometimes the new
port reaches the same machine, and the old session just goes on.

What it rests on:

- in the three runs of 2026-12-21 (34 port changes) the server handed out session numbers of twelve
  different clients-on-the-server, each with its own counter of sessions;
- in 2 of the 34 port changes the old session went on from the new port with no
  refusal; in 31 the refusal came; in 1 the answers were not recorded;
- the same session, sent again from its old port after the refusals, was
  accepted (run of 2026-12-20). The refusal means "this machine does not know
  this session", not "the session is dead".

### The refusal

There is no documentation of it. WireGuard defines four message types and none
of 16 bytes; the open WireGuard library of Cloudflare (boringtun) does not send
it either. All 59 refusals recorded on four WARP addresses and two ports have
one shape — the header of our transport packet, changed in two places:

| Bytes | Our packet | The refusal |
|---|---|---|
| 0 | `04`, the transport type | `cf` |
| 1–3 | the three `reserved` bytes of WARP | `00 00 00` |
| 4–7 | the session number the server gave us | the same number with its first byte moved to the end, see below |
| 8–15 | the packet counter | the same counter |

The session number has two parts (this is how boringtun builds it, and the
captures agree): one byte is the counter of sessions, growing by one with every
handshake; three bytes are the number of the client on the server.

| | Byte 4 | Byte 5 | Byte 6 | Byte 7 |
|---|---|---|---|---|
| Our packet | counter of sessions | client, byte 1 | client, byte 2 | client, byte 3 |
| The refusal | `00` in every capture | client, byte 1 | client, byte 2 | counter of sessions |

Example: ours `05 c5 fe 00`, the refusal `00 c5 fe 05`. The counter of sessions
was seen with the values `00`–`05` and stood in the last byte every time.

Not known: where the third byte of the client number goes. It was zero in every
capture, and byte 4 of the refusal was zero too. Either it moves to byte 4, or
it is lost and byte 4 is always zero.

The refusal comes 57–188 ms after our packet, from the address and port of the
server, one per packet. It is not signed.

## Behaviour

| Before | Now |
|---|---|
| A 16-byte datagram is dropped unread; after a return to Wi-Fi a WARP node is silent until the 15-second timer | A 16-byte datagram that is WARP's refusal of our current session starts a new handshake at once; the node is back in a fraction of a second |

A datagram is taken for the refusal when all of this holds:

- it is exactly 16 bytes long and its first byte is `cf`;
- the peer is WARP: it has the public key every WARP registration gets, or `reserved` bytes in the
  config. `reserved` alone is not the sign, WARP takes a node without it;
- it came from the address and port of a peer. "Our current session" is the one our last data
  packet to this peer went out in;
- its bytes 5–6 equal bytes 5–6 of that session's number as we send it, and its
  byte 7 equals our byte 4 (the counter of sessions). Byte 4 of the refusal is
  not compared. A refusal that repeats our four bytes unchanged is accepted too;
- its packet counter is not greater than the number of packets we have sent in
  that session. An exact match with a particular packet is not required.

What the core does then:

- starts a handshake with that peer. The current keys stay: if the refusal was
  false, or the old session is still good on the server, nothing is lost;
- does not start it more often than the handshake limits already allow: not
  while a handshake is already in flight, and not sooner than 5 seconds after the
  previous initiation — a refusal that comes earlier arms the handshake for that moment. After a
  change of the interface the 1.15 line does not wait for a refusal at all, see below;
- does not send it from the receive routine: `RequestHandshake` only arms the
  timer of the peer, and the initiation leaves from the timer's goroutine.

Anything else shorter than 32 bytes is dropped as before.

The log, at the debug level of the endpoint:

- when a refusal is taken: one line per handshake it starts —
  `WARP refused the session (refusal <16 bytes>), handshake started`. A line where byte 4 of
  the refusal is not zero answers the open question above. Our session number is not in the
  line; the 1.14 line writes it;
- when a 16-byte datagram from the address of a WARP peer is not taken, whatever its
  first byte: `16-byte datagram <16 bytes> is not a refusal of the current session`, not more
  often than once in 5 seconds per peer. Without it a change of the format on Cloudflare's side
  would look like the old silent pause.

What a user notices: a WARP node over WireGuard comes back within 0.2–0.4
seconds after a return to Wi-Fi (an estimate: 57–188 ms for the refusal plus
60–200 ms for the handshake), counted from the first packet sent on the new
network. Ordinary WireGuard and AmneziaWG servers do not send such datagrams and
see no change.

**A server that says nothing (the 1.15 line).** A refusal does not always come. On the emulator on 2026-12-25 a WARP
node over AmneziaWG got nothing for 14 seconds after Wi-Fi appeared: a 16-byte datagram from the address of the peer
would have been logged in any case. So when a change of the interface has reopened the socket,
the first data on the new one takes a handshake along, without waiting for a refusal or for the 15 seconds. One for each
reopening, for any server, at least a second after the last; the keys stay, and the data goes on in the old session until
the new one is there. The price is a handshake that a server which roams did not need.

Android announces a change twice, 1.5 seconds apart, the second time with the same interface. With AmneziaWG every
handshake is a burst of decoys and junk, so an update on the same interface makes none while the session is younger
than 5 seconds and the server answers; with no answer for a second a handshake follows. A sleep takes the mark of the
new socket off; if no data has met the change before the sleep, the keys go with it, and the wake starts with a
handshake. Tests: `TestInterfaceChangeSilentServer`, `TestSameInterfaceUpdate`; `TestDataOnNewSocket`,
`TestDataInSameNetwork` and `TestSleepOnNewSocket` in the fork.

There is no option.

## Not covered

- A false refusal. It is not signed; whoever sees our traffic can forge it. The
  price is one extra handshake per 5 seconds; the keys are not dropped and the
  connection does not break.
- A change of the format on Cloudflare's side. The pause returns to 15–20
  seconds, no worse than before; the log line of a datagram not taken shows it.
- A node with no traffic. The refusal answers our packet; with nothing sent
  there is nothing to answer, and the new handshake waits for the first packet.
- The first packets sent before the new handshake completes are lost and are
  repeated by the protocols above (TCP retransmits; UDP applications decide for
  themselves).

Not checked:

- Why WARP does not refuse a session behind AmneziaWG, and whether it is always so. On the 1.15 line the rule
  reads the datagram as it arrives, before AmneziaWG looks at it.
- A phone on a real mobile network. Everything was taken on the emulator and on
  a Mac.
- A change of the external address, not only of the port.
- A long idle before the return.

## Acceptance

The numbers in the status are of the 1.14 library. The tests of the 1.15 line on `sing-wireguard`:
`TestWarpRefusalStartsHandshake` (items 1 and 2, over a socket and over a detour) and
`TestWarpRefusalMatches` (items 2 and 4), `TestWarpRefusalOfAnotherServer` and `TestIsWARP` (another
server's 16 bytes start nothing and are not logged) in [`link_lx_test.go`](../../../transport/wireguard/link_lx_test.go), `TestRequestHandshakeKeepsSession` in the
fork. Items 3, 5 and 9 have no test there.

1. A test in the fork: a server that answers a transport packet with the refusal makes the peer start a handshake; the current keypair is still there until the new one arrives.
2. In the same test: a 16-byte datagram with another first byte, from another address, with another session number or with a packet counter above what was sent starts nothing.
3. A stream of refusals starts not more than one handshake per rekey timeout.
4. A refusal with byte 4 not zero and the rest matching is taken; a refusal that repeats our session number unchanged is taken.
5. The two log lines appear with the bytes, the second one not more often than once in 5 seconds per peer.
6. Against a live WARP, with the probe of [HISTORY](HISTORY.md): after a port change on the old session the answer comes in under a second, was 0 answers of 3 in 1.5 seconds.
7. On the emulator through the application: the pause after a return to Wi-Fi, in seconds, on the same scenario as on 2026-12-20, before and after.
8. An ordinary WireGuard server: a port change on the old session works as before, with no extra handshake.
9. A test in the fork: the socket is reopened while the initiation of a refusal is being sent, and under a stream of refusals; every reopening returns.

## Removal condition

Cloudflare accepts a session from a new address, or upstream `sing-wireguard`
handles the refusal itself. Then `link_refusal_lx.go`, its call in `linkDevice.Receive`, the
fields `sent` and `refusal` of `linkPeer` and `RequestHandshake` in the fork are removed. On every merge of
the fork look at the size checks in `Device.Receive` (`receive.go`).

## Related

- [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) — the self-heal on a dead path when nobody answers at all.
- [081](../081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.md) — how the receive path tells a data packet by our session number.
- [026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) — the `reserved` bytes of WARP in outgoing packets.
