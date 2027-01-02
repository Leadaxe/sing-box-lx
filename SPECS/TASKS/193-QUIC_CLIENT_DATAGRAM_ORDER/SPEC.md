# SPEC: 193 — QUIC_CLIENT_DATAGRAM_ORDER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream `sing-quic`: the Hysteria 2, TUIC and Hysteria clients hand incoming UDP packets of one burst to the application out of order |
| Status | I (implemented) — in `lx` and `lx-1.15`, released in `v1.14.10-lx.59` and `v1.15.0-lx.1-rc.8`; the fork's order tests under `-race` in lx-ci, a loopback stand on both lines. The Android AARs of these releases are built with the new submodule. Not checked: a live server on our side |
| Source | issue [#97](https://github.com/Leadaxe/sing-box-lx/issues/97) by Grey0808, 2026-12-20, with a fix branch for `hysteria2`; the owner's decision of 2026-12-21: a fork of `sing-quic` with the author's fix and the same for TUIC, merged into both lines |
| History | [HISTORY.md](HISTORY.md) |

> **The fork is not on the 1.15 line since 2026-12-24.** Upstream `sing-quic` handles the datagrams in the reader goroutine in all three clients (`1a2916e`), and `go.mod` takes the upstream module; checked on the loopback: 1000 packets of a burst arrive in order through each of the three ([SPEC 155](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)). The 1.14 line keeps the fork until the change reaches `stable`. Below is the 1.14 line; the numbers and the acceptance of `lx-1.15` are of 2026-12-21.

## Problem

The `hysteria2`, `tuic` and `hysteria` clients of `sing-quic` started a goroutine for every
received QUIC datagram. Each goroutine decoded its datagram and put it into the queue of its UDP
session, so the packets of one burst reached the queue in whatever order the scheduler ran the
goroutines. No packet was lost; the order was.

A loopback stand: our binary as both server and client, a UDP responder behind the server that
answers every request with five numbered datagrams, 100 bursts, two rounds — 1000 packets.

| Line, protocol | 900 bytes out of order | 2000 bytes out of order |
|---|---|---|
| `lx`, Hysteria 2 | 759 of 1000 | 275 of 1000 |
| `lx-1.15`, Hysteria 2 | 781 of 1000 | 282 of 1000 |
| `lx`, TUIC | 776 of 1000 | — |

On the reporter's live server a game saw about 9.7 % of packets reordered with zero loss. Games,
voice and video calls suffer from it. The servers of both protocols already handle the datagrams
in order.

No seam in the core can restore the order: the packets are reordered inside the library, after
`ReceiveDatagram` and before the session queue, and the real Hysteria server does not number
unfragmented packets. Upstream `main` and the pins of `upstream/stable` and `upstream/testing`
carry no fix, so a bump does not help.

## Behaviour

- The reader goroutine of the client decodes, reassembles and enqueues every datagram itself, in
  the order QUIC received them, as the servers do.
- The session queue keeps its size, 64 packets, and its drop rule: a full queue drops the packet
  at once. Nothing waits for the application, so one slow session does not hold up the other
  sessions of the same connection.
- Error handling is the same: a datagram that does not decode closes the connection, as before.

The fix lives in the fork submodule `submodules/sing-quic` (the fifth on `lx`, the fourth on `lx-1.15`) =
[Leadaxe/sing-quic-lx](https://github.com/Leadaxe/sing-quic-lx), connected by `replace` in
`go.mod` (block `lx:begin sing-quic-order`). The fork's `lx` branch is the pin of `lx`, its
`lx-1.15` branch is the pin of `lx-1.15`; each carries two commits on top:

1. `hysteria2: Preserve client UDP datagram receive order` — by Grey0808, offered upstream as
   SagerNet/sing-quic#28;
2. `tuic, hysteria: Preserve client UDP datagram receive order` — the same change for the two
   other clients, Grey0808 as co-author.

The same stand after the fix: 0 of 1000 for Hysteria 2 and TUIC at both sizes on both lines.

## Not covered

- Reordering that happens in the network before the packets reach the client: QUIC datagrams are
  unordered by design, and the fix keeps exactly the order QUIC delivered.
- The servers (`inbound`): they already handle the datagrams in order.
- The Hysteria v1 client was not run on the stand; its order test in the fork covers it.

## Acceptance

1. The fork's tests `TestClientReceive*` in `hysteria2`, `tuic` and `hysteria` pass under `-race`
   (lx-ci step "sing-quic fork"); the TUIC test fails when the per-datagram goroutine is put back.
2. `go list -m github.com/sagernet/sing-quic` resolves to `./submodules/sing-quic` on both lines.
3. The loopback stand above gives 0 out of order for Hysteria 2 and TUIC at 900 and 2000 bytes.

## Removal condition

Upstream `sing-quic` handles the client datagrams in order (SagerNet/sing-quic#28 or an equivalent
change), and the pin in `upstream/stable` carries it — remove the `replace` and the submodule.
Until then every upstream bump of `sing-quic` means the same two commits on top of the new pin
(runbook §1.1).

**Met on the 1.14 line** 2026-12-24: the pin `4e091c605615` carries `1a2916e` by Grey0808, the same
change for all three clients ([the sync](../051-UPSTREAM_MERGES/HISTORY.md#sync-2026-12-24)). The
fork stays until a separate decision and adds only the order tests.

## Related

- [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) — another defect on the datagram path of the
  same clients (a long datagram through a stream `detour`), fixed by a wrapper in the core.
- The other fork submodules and their sync — [runbook §1](../../../docs-lx/lx-release-runbook.md).
