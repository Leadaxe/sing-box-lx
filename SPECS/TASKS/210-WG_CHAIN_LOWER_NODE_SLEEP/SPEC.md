# SPEC: 210 — WG_CHAIN_LOWER_NODE_SLEEP

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [ENERGY](../../FEATURES/008-ENERGY/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) of our idle sleep: the lower WG/AWG node of a chain fell asleep under a live upper one |
| Status | I (implemented) — in releases since `v1.14.11-lx.62` and `v1.15.0-lx.1-rc.15`; reproduced and measured on a loopback stand ([HISTORY.md](HISTORY.md)) |
| Build tag | the tick and the ceiling need `with_lx_idle_suspend`; upstream's `on_demand` on the 1.15 line needs none |
| Related | [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (the sleep), [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md) (the ceiling of built devices), [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) (the self-heal that brought the chain back) |

## Problem

The upper WG/AWG node has a `detour` to the lower one, and the sleep of reachable nodes is on (`lx.wg.idle.suspend_reachable`, L×Box writes 5 minutes). An application keeps a silent TCP connection through the chain, a push connection for example. After about 5 minutes of silence the lower node is asleep and the upper one is not; the next site opened through the chain hangs.

| Node | What the tick saw | Decision |
|------|-------------------|----------|
| upper | a TCP connection ends in its stack | awake |
| lower | no dial for 5 minutes, no TCP connection, a few hundred bytes of keepalives and handshakes, under the threshold of 4096 | asleep |

The upper node dials its UDP socket through the lower one once and sends into it from then on. A sleeping node drops what is sent and returns no error, and only a new dial wakes it. The upper node dials again only when its own self-heal gives the path up ([SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)):

| Session of the upper node | Self-heal | Seen |
|---------------------------|-----------|------|
| expired: silent for more than 3 minutes, the case above | after three unanswered handshakes, about 15 s | 15.6–16.5 s |
| still valid: a handshake shortly before the lower node fell asleep | shortly before the handshake cycle ends, 75 s and later | 118.5–121.0 s |

With `teardown` the device below is closed after the sleep, the socket of the upper node fails at once and it dials again. That is why a long enough silence hid the defect.

## Rule

**A WG/AWG node does not fall asleep and is not torn down while another WG/AWG node keeps a socket open through it.** It holds for everything that puts a node to sleep on its own: the idle tick, the ceiling `build_max`, and upstream's `on_demand` (1.15), which tries again every 30 s.

- The upper node falls asleep by its own rules and closes its socket; the next tick puts the lower one to sleep. The whole chain sleeps, one tick (15 s with `suspend: 30s`) later than before at most.
- The manual switch ([SPEC 106](../106-WG_ENDPOINT_TOGGLE/SPEC.md)) is stronger than the rule: a node switched off goes down under any socket.
- A UDP flow of an application (DNS, QUIC) does not count, as before: otherwise nodes would stop sleeping.

**How a socket of a node is told apart.** The upper node puts a mark into the context of the dial of its socket. The dial carries it through selectors, `urltest`, chains and proxies that open a connection of their own for it, and every WG/AWG node it reaches counts the socket until its owner closes it. The mark is not a wrapper around the connection: the packet path is untouched, the cost is one context lookup per dial. A DNS query made on the way is not counted.

## Which upper nodes count

Only WG and AWG. The rule is safe because the upper node sleeps itself. A node that keeps its session for ever would keep the lower one awake for ever, also after the selector has moved away from both, and with `build_max` it would never give its slot back.

| Upper node | Counts | Why |
|------------|--------|-----|
| `wireguard`, plain and AmneziaWG | yes | sleeps by the same tick and closes its socket |
| `masque` (1.14), `masque-client` (1.15) | no | by default it does not sleep: `lx.masque.idle_timeout` is off. QUIC notices a silent path by its idle timeout, and the new connection is a dial, which wakes the lower node |
| `hysteria`, `hysteria2`, `tuic` | no | there is little to gain: they ping every 10 s, which by estimate keeps a reachable lower node awake already, and a silent connection is closed by the idle timeout (30 s for hysteria2) and dialed again |
| `tailscale` | no | no sleep. Its DERP connection is TCP, and when it goes through the same `detour`, the lower node stays awake by the TCP rule |
| `openvpn-client`, `openconnect` | no | no sleep; they reconnect by their own timeouts |

For these nodes nothing changes. A pause of up to their timeout is possible after the lower node has fallen asleep; it has not been measured. The estimate: a ping every 10 s moves about 6 KB in 5 minutes, over the threshold of 4096 bytes. `masque-client` pings every 10 s too, `masque` of the 1.14 line every 30 s, which is under the threshold.

## Cases checked

| Case | Answer |
|------|--------|
| The lower node behind a selector or `urltest` | the member that carries the socket counts it. When the group moves on, it closes the socket of the upper node, and the former member may sleep |
| `hysteria`, `hysteria2` or `tuic` between the two WG/AWG nodes | the socket is not counted, whether their connection is already open or not: they carry everything over one QUIC connection and open it on their own, not on the dial of the upper node. The lower node sleeps as before this task; see their row above |
| Both asleep, the upper one wakes | the upper node opens its socket through the lower one; that is a dial, it wakes the lower node and is counted at once |
| Both keep each other awake | impossible: a `detour` cannot make a loop, the core does not start with one, and the lower node does not keep the upper one awake |
| The network changes | the upper node closes the socket and opens another; the count follows. Between the two the lower node may fall asleep, and the new dial wakes it |
| The self-heal reopens the socket | the same |
| The tick races a dial | the dial counts its socket before it looks whether the node sleeps, the tick marks the sleep before it looks at the count: one of them always sees the other |
| The dial fails, or its deadline passes | the owner ends the count; a dial that comes through after that is not counted |
| The core stops, or the upper node is torn down or switched off | its socket is closed, and with it the count |
| `build_max` | a lower node in use is refused as a victim, like one with a live TCP connection; the upper one, when idle, is a victim and frees the lower one |

## A ceiling the chain does not fit in

With `build_max` full, the upper node built and the lower one not, the upper node used to hang for ever. The dial of its socket asks for a slot for the lower node, the ceiling picked the quiet upper node as the victim, and to put it to sleep its link waited for that same dial. The manual switch, the tick and the stop of the core then waited for the same locks. Two chains at once could pick each other.

**A node that is dialing its own socket through a `detour` is not a victim, whoever asks for the slot.** The ceiling first holds new dials of the candidate and then looks whether one is under way. If one is, the candidate is spared and the held dials go on at once. If not, the candidate falls asleep and the held dials end with it. So the ceiling never waits for a dial, neither one of its own chain nor one through a lower node shared with the asker. It does not wait for the candidate's lock either: when the tick or a wake holds it, the ceiling looks again shortly. The switch and the tick may wait for a dial, and a dial ends within 15 s.

| Nothing to tear down | What happens |
|----------------------|--------------|
| `build_overflow: "wait"` | the dial waits for a slot up to 15 s, then fails with `build budget exhausted` in the log and is tried again. A chain longer than `build_max` never comes up, connections through it end by their own timeout. With more live chains than slots the rest wait until some node falls asleep, from 30 s to 5 minutes with the settings of L×Box |
| `build_overflow: "build"` | the lower node is built over the ceiling at once, with a warning in the log |

The switch, the tick and the stop of the core wait no longer than the dial.

## Price

While the upper node is awake, the lower one is awake too, with its timers. An application that holds a TCP connection through the chain all night keeps both nodes up; before, the lower one slept and the connection was dead without anyone knowing. A chain nobody uses costs the same as before.

With `build_max` below the number of nodes in live chains a build now waits, or goes over the ceiling by `build_overflow`, where it used to cut a chain in use.

## Code

- `adapter/node_socket_lx.go` (new) — the mark: `ContextWithNodeSocket`, `CarryNodeSocket`, `NodeSocket.Closed`.
- `protocol/wireguard/endpoint_idle_lx.go`, `resumeOnDial` — the count; `endpoint_lazy_lx.go`, `fallAsleepLocked` — the refusal, one place for the tick, the ceiling and `on_demand`; `TeardownForBudget` — a dialing node is no victim.
- `adapter/socket_dial_gate_lx.go` (new) — `SocketDialGate`: the count of the dials under way and the hold of new ones.
- The owner of the socket: `transport/wireguard/client_bind.go` (`connect`, `wireConn.Close`).
- `transport/wireguard/client_bind_stop_lx.go` (new) — the dial of the socket is ended before the device goes down: the device closes the socket under a lock the dialing sender holds.

## Acceptance

1. On loopback, a chain of two nodes, 335 s of silence with an open TCP connection, the settings of L×Box: the first site after the silence opens without a wait. Five runs per line, before and after.
2. The same with a fresh session of the upper node and without `teardown`.
3. Without connections both nodes are asleep after the silence, as before. Five runs per line.
4. Guards under `-race`: `endpoint_chain_lx_test.go` (a live chain; the lower node directly, behind a selector, behind `urltest`; a network change; a UDP flow of an application) and `endpoint_node_socket_lx_test.go` (the ceiling, the switch, `on_demand`, a dial against the tick). The live chain is red on the old code.
5. A ceiling the chain does not fit in, one chain and two, `endpoint_chain_budget_lx_test.go`: the switch, the tick and the stop of the core end within the deadline of the dial; with `build` both nodes come up. `build_budget_window_lx_test.go`: a dial of the victim that begins right after the look, through a lower node shared with the asker. Both are red without the rule above.
