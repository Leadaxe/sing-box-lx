# SPEC: 223 — WG_CHAIN_FAST_RETRY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — a chain of two WireGuard nodes is silent for 7 seconds after a change of the network |
| Status | I (implemented) — the 1.15 line only, not released; checked by tests, not on a live WARP chain |
| Build tag | none: the rule is a part of the `wireguard` endpoint |
| Related | [195](../195-WG_WARP_SESSION_REFUSAL/SPEC.md) (the handshake after a change of the network), [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) (the self-heal), [212](../212-WG_CHAIN_IPV4_FIRST/SPEC.md) (IPv4 first in a chain) |

## Problem

A WARP node works through another WARP node. When a phone changed between Wi-Fi and the mobile network every 15 s, the connection was gone for 7.2–7.6 s in 3 changes of 20. All three were among the 10 changes from Wi-Fi to the mobile network. With a change every 63 s the longest pause of 20 was 1.66 s. Measured on rc.16, 2026-12-28.

What the log shows, in seconds from the command to change the network:

| Time | Event |
|------|-------|
| +0.25 | the network is gone, both nodes stop |
| +0.3 | the network is back, both nodes open their sockets |
| +0.5…0.8 | the first initiation of the upper node. The lower one holds it until its own handshake is done, 60–75 ms. No answer in 6 changes of 10 |
| +1.8 | Android reports the same network a second time. The upper node opens its socket anew and repeats the initiation at once. In the three pauses this one had no answer either |
| +6.9…7.1 | the third initiation, by the timer. The answer comes in 65 ms |

WireGuard repeats an initiation after 5 s. Each loss costs that much, and the answer itself takes less than a tenth of a second.

## Rule

It holds for a WireGuard or AmneziaWG node with a `detour`, whatever the `detour` leads to, and only after a change of the network.

1. The first two repetitions of an initiation come 1 s after the one before, plus the usual random part of up to 0.33 s. The ones after that come after 5 s, as before, or after `rekey_timeout` of AmneziaWG.
2. A change of the network is a report of the system that the interface has changed, the second report about the same network included, or a return of the network after it was gone. Each begins the count anew.
3. A session that has come up ends the count.
4. A node with its own socket, a wake from idle sleep, a start and a failure of the server with no change of the network behave as before.

The expected worst pause is about 3 s. This is a calculation, not a measurement.

## Price

- **More initiations to a silent server.** After a change of the network three go out in the first 2–3 seconds instead of one. An AmneziaWG node sends its masquerade burst with each.
- **The self-heal comes sooner.** With no live session the core opens another socket ahead of the fourth initiation ([SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)). After a change of the network that is now about 7 s into the handshake, not 15.
- **IPv6 joins sooner.** In a chain with a server given by name the fifth initiation goes to IPv6 as well ([SPEC 212](../212-WG_CHAIN_IPV4_FIRST/SPEC.md)): now about 12 s into the handshake, not 20. IPv4 still gets four initiations.
- **The count may outlive the change.** If the session goes on after the change and no handshake is needed, the two fast repetitions wait for the next handshake.

## What was not done

- **Skipping the second report about the same network.** The upper node still opens its socket anew on it, unlike a node with its own socket. What the `detour` leads through resets its own connections on such a report, and the node would stay on a dead one.
- **Waiting of the upper node for the session of the lower one.** It does not help if the first initiation is lost beyond the lower node, and the log shows it leaving right after the handshake of the lower node.

## Not known

Where the first two initiations are lost: in the lower node or at WARP, which may not know the new session yet. Packets sent while the lower node replaces its socket are not lost: the send waits for the new one. The rule shortens the wait whatever the cause.

One more pause, of 17.37 s, came at the first change of a run whose log has no handshakes. An application waited there for 15 s on a connection opened before the change, and a new connection opened in 0.24 s. When the tunnel came back is not known, and this task does not claim to fix it.

## Code

- The fork of `sing-wireguard`: `HastenRetries` and `retransmitAfter` in `lx.go`, the field `hasty` in `peer.go`, one line in `tick` in `timers.go`.
- The core: `hastenOverDetour` in `transport/wireguard/link_lx.go`, called from `rebindWith` (a report about the interface) and `DropSessions` (the network has gone and come back).

## Acceptance

1. Done: two repetitions a second apart, the next one after 5 s — `TestHastenRetries` in the fork.
2. Done: the same over a `detour` after a new interface, a second report about the same one and a return of the network; no change and a wake from sleep keep 5 s — `TestDetourHastensAfterNetworkChange`.
3. Not done: a live chain of two WARP nodes on a phone, 20 changes of the network, one every 15 s. The longest pause is to be about 3 s, was 7.2–7.6.

The 1.14 line stands on another library, `wireguard-go`. The pause was not measured there, and nothing is changed.

## Upstream

Removal condition: upstream repeats an initiation sooner after a change of the network, or a chain no longer loses the first ones. On a merge check `tick` in `timers.go` of `sing-wireguard`.
