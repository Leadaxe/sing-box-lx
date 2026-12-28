# ALGORITHM: 211 — WARP_PROFILE

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

Rules of the format of the official WARP client in the endpoint `wireguard` with `profile: cloudflare`. What was measured
and what was not is in [HISTORY](HISTORY.md).

## 1. Model

- **M1.** The **tag** is four bytes the server gives in its answer to a handshake. It names the Cloudflare machine the
  session lives on. Zero means "no tag".
- **M2.** A **tagged** packet is a WireGuard message in the new format, a **usual** one is a message as WireGuard makes it.
- **M3.** For every peer of the node the core keeps the **current session**: the number the server gave it, its format
  and its tag, and the same of the session before it. Until the first answer there is none.
- **M4.** For every peer it keeps the **count**: how many initiations have left since the last answer or since the last new socket.

## 2. The packets

| Wire byte | Tagged packet |
|---|---|
| 0 | the type with the bits `c0`: `c1`, `c2`, `c3`, `c4` |
| 1–4 | the tag |
| 5–6 | bytes 5–6 of the message |
| 7 | byte 4 of the message |
| 8 and on | as in the message |

- **P1.** A message becomes tagged after everything else is done with it: the MACs and the encryption know the usual form only.
- **P2.** Byte 7 of the message, the high byte of a session number, does not fit. The numbers the node gives to its own
  sessions have it zero; so do the server's.
- **P3.** On arrival a datagram of 32 bytes or more whose first byte is `c1`–`c4` is put back into the usual form
  before anything looks at its type: byte 0 without `c0`, byte 4 from byte 7, bytes 1–3 and 7 zero.
- **P4.** A usual message (first byte 1–4) that arrives gets bytes 1–3 zeroed: WARP puts `reserved` there, also when the
  config has none.
- **P5.** A datagram of 16 bytes is a refusal and is read as it came, before P3.
- **P6.** The decoys and the junk of AmneziaWG are not messages: they leave as they are.
- **P7.** A cookie reply of the node, which only a server under a flood of initiations would get, leaves in the usual form.

## 3. What is sent

- **S1.** An initiation is always tagged, whatever the format of the current session. It carries the tag of the current
  session, or zero when there is none, when that session is usual or when two initiations of the count have left already.
- **S2.** So the first initiation and its first repetition carry the tag, and zero goes with the third one, about 10 seconds
  after the first: from there the port chooses the machine, as at the first handshake. One lost datagram does not mean that the
  machine is gone, and another machine breaks every connection. Two in a row are taken for a sign that it is.
- **S3.** An initiation the socket did not take gives its own attempt back. The others of the count stay, and nothing is given
  back once the count has started anew.
- **S4.** A new socket starts the count anew: a change of the network, a wake, a nudge by the consumer. What was lost with the
  old socket says nothing about the machine, and the tag is what keeps the connections. The self-heal
  ([041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)) reopens the socket after unanswered initiations and leaves the count. It
  comes no sooner than ahead of the fourth initiation, so both attempts with the tag have left by then. The exception is
  initiations the socket did not take: the self-heal counts them and S3 does not, so an attempt with the tag may be left, and it
  goes on the new socket.
- **S5.** Data and keepalives go in the format and with the tag of the session they are encrypted for: the current one or
  the one before it, by the number in the packet. A rekey that changes the format so does not spoil the packets already queued.
- **S6.** A usual session gets `reserved` of the config in bytes 1–3, as a node without `profile`. A tagged one does not use it.
- **S7.** An answer to an initiation of the server, which WARP never sends, goes as the data of the current session.

## 4. What is remembered

- **R1.** The format and the tag are taken from the answer to a handshake, and only after the module has accepted that
  answer: its MAC, the session number and the cipher. A forged `c2` changes nothing.
- **R2.** The tag itself is covered by no key. Somebody on the path who rewrites it in a genuine answer cuts the session
  off; the same place lets him drop the answer.
- **R3.** Every accepted answer replaces both the format and the tag, and starts the count anew. A usual answer
  leaves no tag.
- **R4.** The tag in the server's data packets is not looked at.

## 5. Events

| Event | Format and tag | What happens |
|---|---|---|
| The network has changed | stay | data goes on from the new port in the same session, a handshake with the current tag goes along ([195](../195-WG_WARP_SESSION_REFUSAL/SPEC.md)) |
| The network was lost, the keys are dropped | stay | a handshake with the current tag: the same machine, the same exit address |
| The network leads to another data centre | stay until the answer | refusal, a handshake with the old tag; WARP answers it with a new tag (36 of 36 on the stand) |
| Refusal `cf` | stay | a handshake at once with the current tag; the refusal is not signed, so it takes no tag away. The numbers in bytes 5–7 are compared as in 195 |
| Rekey | current ones until the answer | S1, R3 |
| One initiation or its answer is lost | stay | after 5 seconds the initiation with the same tag: the same machine |
| Two in a row are lost, or the machine is gone | stay for the data | about 10 seconds after the first initiation, one with a zero tag: another machine as a rule, and another exit address |
| Sleep and wake | stay | as after a change of the network |
| The node is taken apart and built again ([097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md)), a restart of the core or a reload of the config | lost | the first handshake with a zero tag. Taken apart is only a node without connections |
| Another node behind `detour` | stay | as another network |

Several peers: each has a session and a tag of its own; the format is of the node.

## 6. The line is taken out of the config

The server remembers for a time that a registration spoke the new format and answers some usual initiations with `c2`:
6 of 30 on the stand, where the two formats took turns on one key. A node without `profile` drops `c2` unread. The
handshake is repeated after 5.0–5.3 seconds, and by the same count about one repetition in five is lost too: usually a
pause of 5 seconds, seldom 10. A rekey begins a minute before the keys end, so it hides the pause. A new
registration has none of this. The other way, `profile` on a key that worked without it, needs nothing: a usual answer is
followed (S6).

## 7. Cost

- A node without `profile`: one check of a flag per arrived datagram and per batch sent, the session numbers and the wire as before.
- With it: eight bytes rewritten in place in every packet, before the batch goes to the socket, so the batches and UDP GSO
  stay whole. Memory is taken once per handshake.
