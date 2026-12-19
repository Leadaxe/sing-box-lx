# ALGORITHM: 189 — refused connections

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md) · the contract is [SPEC.md](SPEC.md)

Approved by the owner on 2026-12-19 and written, except R3, which waits for SPEC 188.

## 1. Definitions

- **Refusal** — a `reject` rule of `route.rules` or `dns.rules` ended a connection or a query, by any
  method: an answer of refusal or silence.
- **Entry** — one or more identical refusals.
- **Key** — what makes refusals identical: the rule; TCP, UDP, ICMP or DNS; the inbound; the
  application (its package or path, else the user id); the destination name, else the address; the
  port; for DNS the query type instead of the port; the source address, if the source is not this
  device. A name is compared without regard to case.

## 2. What is recorded

- **R1.** The full pass: the matched rule is `reject` → refusal.
- **R2.** The early pass (before the stack): the verdict is "reject" or "drop" and the matched rule is
  `reject` → refusal. A packet that the `auto_redirect` queue hands on to the tun is recorded there
  once, by the same condition as the rule counter.
- **R3.** The pass for connections from a tunnel to the device (SPEC 188): the verdict is "reject" or
  "drop" → refusal.
- **R4.** `dns.rules`: the a `reject` rule ended the query → refusal. A match that a pending race
  overtakes is not, nor is `predefined`.
- **R5.** Not a refusal, so not recorded: ping answered by method `reply`; a failed `resolve`; a lost
  fake address; an error of the outbound; a `block` outbound — it is in the connection list.
- **R6.** A connection test ([SPEC 139](../139-CONNECTION_TEST/SPEC.md)) is not recorded.
- **R7.** One flow is one refusal, however many packets it repeats. A new attempt of the application
  is a new refusal.

## 3. Entry and store

- **E1.** An entry holds the fields of the key, the rule's number and text, the protocol if sniffed,
  the last address and source, the last method (refusal or silence), the count, the time of the
  first and the last refusal.
- **E2.** A refusal with a known key raises the count and the last time. A new key makes an entry.
- **E3.** At most 1000 entries, as many as closed connections. A new one over the limit replaces the entry with the oldest last time.
- **E4.** Recording goes on without subscribers: a client that connects later sees what was refused
  before it.
- **E5.** Entries live in memory only. A restart of the core or a config reload clears them.

## 4. Delivery

- **S1.** Refusals come in the stream of connections, to the client that asks for them in its
  subscription: all entries in the first message, then only new, updated and removed ones. Each
  kind is an event type of its own, with the id of the entry.
- **S2.** Changes are sent at the client's interval, at most once a second; a thousand refusals of one
  key in a second is one change.
- **S3.** A slow subscriber does not hold up routing: it gets the state at the moment of sending, not
  a queue of events.
- **S4.** After a reconnect the subscriber gets all entries again.
- **S5.** Who does not ask gets nothing new. The first message tells a client that asked whether this
  core reports refusals at all.

## 5. Invariants

- **I1.** A refusal is never an ordinary connection: it is not in the list of open and closed ones,
  the traffic sums or the stream of DNS queries.
- **I2.** The rule counters do not change. The sum of counts may be lower than a counter: entries are
  replaced (E3).
- **I3.** Recording does not change a verdict and does not wait for a client.

## 6. Scenarios

| # | Case | Result |
|---|---|---|
| S1 | An ad rule after `sniff`, the application tries 36 times | R1, E2: one entry, count 36 |
| S2 | A rule by address, before the stack | R2: one entry |
| S3 | A peer tries port 8080 of the device, the tunnel is closed | R3: an entry with the peer's address |
| S4 | A peer scans 3000 ports | E3: the last 1000 stay; the connection list is untouched |
| S5 | `dns.rules` refuses `ads.example.com`, types A and AAAA | R4: two entries |
| S6 | The client connects an hour later | E4, S1: the snapshot |
| S7 | A flood: the rule switches from refusal to silence, on the early pass | E1: the same entry, the method is silence |

## 7. Decisions for the owner

1. Refusals are shown, identical ones merged into one entry with a count — yes, 2026-12-19. Always on
   in builds with `with_lx_command`, without a key.
2. E3: the limit is the same as that of closed connections, 1000 — yes, 2026-12-19.
3. Section 4: the common stream of connections, for the clients that ask — yes, 2026-12-19. A
   separate call was the alternative.
