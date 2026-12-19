# ALGORITHM: 191 — QUIC_REFUSAL_MEMORY

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

Status: approved by the owner 2026-12-19 in substance (four values, 30 seconds
from the last packet, no option) and reviewed on 2026-12-19; implemented.

## 1. How a refusal is forgotten now

- **A1.** The tun dispatcher (sing-tun `flow_dispatch.go`) judges the first packet
  of four values with `PreMatch`. With a `sniff` rule first, a fragment of a
  ClientHello gives "need more data", `PreMatch` answers "continue", and the
  dispatcher keeps "accept into the stack" for these values (5 minutes idle by
  default). Later packets go to the stack without `PreMatch`.
- **A2.** The stack opens a session and calls `routePacketConnection`.
  `actionSniff` reads packets until the domain is known or its timeout passes.
  A `reject` rule ends the session with an error; the stack answers ICMP and
  drops the session.
- **A3.** The next packet opens a new session (A1 skips `PreMatch`). The client has
  not seen a refusal it understands: the ICMP code the stacks send is a soft error
  for a connected UDP socket on Linux, or there is no ICMP at all (stack `system`).
  It retransmits a part of the ClientHello.
- **A4.** `actionSniff` waits for the rest until its timeout, leaves the domain
  empty and gives no fatal error. Rules on the domain do not match. This is the leak.
- **A5.** If `PreMatch` itself refuses (the whole ClientHello in one packet), the
  dispatcher keeps "reject" for the values and the leak is closed there. The
  `auto_redirect` queue does not keep it: it hands a UDP refusal to the tun, which
  judges the same packet again.

## 2. The memory

- **M1. Key:** inbound tag, source address and port, destination address and port,
  as the session came to the router, before any rule or fake address changes it.
  IPv4 mapped into IPv6 is the same address as IPv4. The inbound tag keeps apart
  two tunnels with the same inner addresses. For a connection from a tunnel peer to
  the device itself the endpoint replaces the destination with loopback before the
  full pass, so `PreMatch` and the full pass have different keys; each is
  consistent with itself, and R1 works.
- **M2. Value:** the index of the rule; the destination, domain, client and
  application as the rule saw them; the deadline. Rules do not change while the router lives.
- **M3. Limit:** 30 seconds from the last write or hit.
- **M4. Size:** at most 1024 entries. A write into a full memory first removes
  expired entries; if none has expired, it removes the one with the nearest
  deadline. Expired entries are also removed by the first write or miss later than
  30 seconds after the previous cleaning, so an unused memory becomes empty. There is no timer and no goroutine.
- **M5. Life:** the memory belongs to the router and starts empty with it.

## 3. Writing

- **W1.** `routePacketConnection`, branch `reject`: written if `metadata.Protocol`
  is `quic`. The sniffer sets
  it on a fragment too, so a `protocol: quic → reject` rule also writes.
- **W2.** `PreMatch`, branch `reject`: the same for UDP.
- **W3.** The `auto_redirect` queue does not write. The tun judges the same packet
  next; with an entry of the queue it would get "continue" (R2) instead of its own
  refusal, which the dispatcher keeps and the counters need.
- **W4.** Nothing is written for: another protocol, TCP, ICMP, an address that is a
  domain name, an error that is not a rule's `reject`, the method `reply` (not supported
  for UDP), a connection test (it carries a trace).

## 4. Reading

- **R1.** `routePacketConnection`, after the inbound detour and the DNS of the tun,
  before the rules: a live entry moves the deadline and ends the session with the
  answer of its rule. Nothing is sniffed, matched or dialled; the waiting packet is
  released with the session.
- **R2.** `PreMatch`, UDP, before the rules: a live entry gives "continue". The
  packet then comes to R1. `PreMatch` does not refuse by itself: the dispatcher
  would keep the refusal for 5 minutes of its own instead of 30 seconds (M3), and
  a packet the sniffer does not recognise could otherwise leave past the stack
  straight into a tunnel.
- **R3.** A hit goes through the rule that refused: it is counted as its match
  ([167](../167-RULE_MATCH_COUNTERS/SPEC.md)), its flood counter turns the refusal
  into silence after 50 in 30 seconds, and on the 1.15 line the record in the list
  of refusals grows. The destination, domain, protocol and application are taken
  from the entry, so the record is the same one. One debug line is written.
- **R4.** A connection test does not read the memory: it answers what the rules say.
- **R5.** With an empty memory the cost is one atomic read per UDP session.

## 5. Invariants

- **I1.** A connection no `reject` rule has refused is never refused by the memory.
- **I2.** 30 seconds without an attempt with the same values — the rules decide again.
- **I3.** The sniff timeout and the order of rules do not change.
- **I4.** Outside QUIC nothing changes, apart from R1 and R2 for the remembered values.

## 6. Scenarios

| # | Case | Result |
|---|---|---|
| S1 | Two fragments, the domain is banned; a second later one fragment | both refused; nothing is dialled |
| S2 | S1, repeats after 1, 3, 7, 15 s | all refused, the deadline moves each time |
| S3 | S1, then 31 s of silence, then a full ClientHello | judged by the rules, refused and written again |
| S4 | S1, then 31 s of silence, then one fragment | passes without a domain. The pauses between repeats double, so a client that never gives up on the handshake gets here after about 40 s; browsers give up earlier (Chrome — to be measured on the emulator) |
| S5 | The same site from another source port | judged by the rules: a full ClientHello, refused |
| S6 | Another site on the same IP address from another port | allowed |
| S7 | Another site on the same IP address from the same port within 30 s | refused by mistake; the browser takes TCP. Accepted by the owner |
| S8 | The rule set, the mode, a group or the network (SSID) changed within 30 s | refused until the client is silent for 30 s or takes another port |
| S9 | `method: drop` | repeats are dropped too |
| S10 | STUN, DTLS, BitTorrent refused by protocol | no entry, as before |
| S11 | More than 1024 refused connections in 30 s | the oldest entry is lost; its repeat is judged as before this task. A `protocol: quic → reject` rule on a busy router can reach this |
| S12 | The first attempt lost a fragment | not refused, no entry: passes without a domain as before (see SPEC, "Not covered") |

## 7. Insertions and tests

New file `route/udp_refusal_lx.go`, no build tag, like the other hotfixes of
upstream behaviour. Insertions in `route/route.go`, marked `// lx: SPEC 191`: the
key and R1 and W1 in `routePacketConnection`, R2 and W2 in `PreMatch`; one field
in `Router`. On the 1.15 line R1 stands before the deadline wrapper of the session, and
the pass for connections from a tunnel to the device (`JudgeHostIngressLx`) neither
reads nor writes the memory: it refuses a QUIC connection only without sniffing, and
those that need the domain go to the full pass.

`route/udp_refusal_lx_test.go`: S1 with real fragments of a Chromium ClientHello
through `routePacketConnection`, and the same with the memory switched off, which
must fail; S2–S7 and S9–S12 with a substituted clock; R2–R5, W1–W4; a race test
of the memory.
