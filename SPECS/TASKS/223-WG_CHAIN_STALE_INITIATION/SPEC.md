# SPEC: 223 — WG_CHAIN_STALE_INITIATION

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — a chain of two WireGuard nodes waits five more seconds after the lower node has come up |
| Status | I (implemented) — the 1.15 line only, in releases since `v1.15.0-lx.1-rc.19`; checked on a loopback chain, not on a live WARP. The pauses of 7.2–7.6 s seen on a phone have another cause, which is not found ([HISTORY.md](HISTORY.md)) |
| Build tag | none: the rule is a part of the `wireguard` endpoint |
| Related | [211](../211-WARP_PROFILE/ALGORITHM.md) (the tag of the machine), [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) (the self-heal), [212](../212-WG_CHAIN_IPV4_FIRST/SPEC.md) (IPv4 first in a chain) |

## Problem

A WireGuard node works through another one. While the lower node has no session, it keeps the packets written to it and sends them together once its handshake is done. The handshake initiation of the upper node waits there as well.

If the lower handshake takes long, the upper node repeats its initiation, and two of them lie in the queue. They leave at the same moment. The server answers the first and drops the second, as it comes within 20 ms. The upper node has already forgotten the first one, so the answer is of no use. The next attempt is 5 s away.

It takes one lost handshake of the lower node and the second report of Android about the same network, which makes both nodes repeat theirs. On a loopback chain 4 rounds of 10 took 6.4–6.7 s, the others 1.5 s. Which one it is depends on the packet the server takes first.

## Rule

It holds for a node whose `detour` leads to a WireGuard or AmneziaWG node, directly, through groups or as a position of an outbound `chain`.

1. The first initiation leaves at once, as before. Written to the lower node, it wakes it and starts its handshake.
2. A repetition waits if the initiation before it still lies in the queue of the lower node and the lower handshake is under way.
3. When the lower node has its session, the repetition leaves 100 ms later: by then the first one is out of the way.
4. Only the latest repetition is kept. A newer one takes its place.
5. If the lower handshake has given up, its queue is gone. The next repetition of the upper node, by its own timer, does not wait and starts a new one. A repetition that waits already stays until then: about 5 s, or `rekey_timeout` of AmneziaWG on the upper node. If the upper handshake has given up as well, it stays until the lower node has a session, the upper one starts a new handshake or stops.
6. A repetition that waits is not sent, so the count of tagged initiations (211) and the count of those to IPv4 (212) do not include it. The same one counts when it leaves.
7. A stop of the node drops the repetition, and nothing is kept after it.

The timers do not change: an initiation is made when WireGuard would make it. A node with its own socket or over a proxy behaves as before. So does a chain in which the lower node answers in time.

## What it changes in other tasks

| Task | Change |
|------|--------|
| [211](../211-WARP_PROFILE/ALGORITHM.md) | none in the rules. An initiation that has not left does not use up the tag, as in S3 |
| [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) | none: the self-heal counts the attempts, those that wait included, and comes at the same time |
| [212](../212-WG_CHAIN_IPV4_FIRST/SPEC.md) | none in the rules: four initiations to IPv4, counted when they leave. Where the lower node was down for long, IPv6 joins later: its turn comes after four that have left |

## Price

The upper node comes up 100 ms later in the rounds that went well before: 1.57 s instead of 1.46 s. Nothing changes where the lower node has a session or answers before the first repetition.

## Limits

The rule does not see the lower node where the `detour` names an outbound `chain` itself, or a group that has picked a `chain`. Such a node behaves as before the rule. A node that is a position of a `chain` is covered.

Two initiations may still come together in two cases:

- the upper node makes the second while the first is being sent: the name of the server is being resolved, or the lower node is being built. What the first one did is known only when its send has ended;
- a repetition that has waited leaves less than 20 ms before the next one by the timer.

The cost is the old one, 5 s.

## Not solved

The pauses of 7.2–7.6 s on a phone, 3 changes of the network in 20, have another cause. In all three the lower handshake took 60–75 ms and the upper node had sent one initiation by then, so there was no pair. Our code loses nothing in the same sequence on loopback, in 15 rounds of 15. What is known and what has to be measured is in [HISTORY.md](HISTORY.md).

## Code

- The core: `transport/wireguard/link_carrier_lx.go`, called from `sendInitiation` in `link_lx.go`; `protocol/wireguard/carrier_lx.go` tells where the `detour` leads now. The address of the server is the one known already: no DNS is asked, as a stop of the node waits for the send.
- The fork of `sing-wireguard`: `Peer.Pending` in `lx.go`.

## Acceptance

1. Done: the lower node loses a handshake, both nodes get a second report, in either order. Six rounds take less than 4 s each; without the rule the same test fails with 6.3 s — `TestWGChain_lowerLosesHandshake`.
2. Done: the same where `inner` is a position of a `chain`; where both nodes slept and the network changed meanwhile; where the lower handshake gives up. Each test fails without its part of the rule.
3. Done: a stop and a close with a repetition waiting leave no goroutine — `TestHeldInitiationEndsWithLink`.
4. Done once by hand: the server of the lower node is silent for 8, 13 and 105 s. The chain is back in 2.5–2.9 s, past the end of a handshake (90 s) as well.
5. Not done: a live chain of two WARP nodes.

The 1.14 line stands on another library, `wireguard-go`. It was not checked there, and nothing is changed.

## Upstream

Removal condition: the module itself keeps one initiation of a link above in the queue, or a responder takes the second of two. On a merge check `tick` in `timers.go` and `stage` in `send.go` of `sing-wireguard`.
