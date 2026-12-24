# SPEC: 081 — AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — a reference pitfall on receive, inherited by the AWG 2.0 and 3.x port |
| Status | C (complete) — red/green e2e, owner's decision 2026-09-05 |
| Code | [`transport/wireguard/awg_layer.go`](../../../transport/wireguard/awg_layer.go), `decode`; on the 1.14 line — `submodules/wireguard-go`, `device/receive.go` |
| Related | [SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md) (§6 — where the pitfall is described) · [SPEC 005](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md) · [SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) |

The receiver classifies a datagram as transport by a live receiver index before
the handshake candidates, for which the type word is enough, check it. The
change is receive-only: the wire does not change, compatibility with any server
is kept.

---

## 1. Problem / context

Before the fix, with a wide `H1` range, the AWG receiver (then the `wireguard-go` fork) lost part of the data packets: it took
them for a handshake and dropped them. The reference receiver of amneziawg-go
(`DeterminePacketTypeAndPadding`) tries the message kinds in the order init →
response → cookie → transport. A handshake candidate is accepted by two signs:
the size (`== S_k + size_k`, and with `random_trailers` — `> S_k + size_k`) and
the type word at offset `S_k` in the range `H_k`. The content of a transport
packet at offset `S1` is ciphertext, i.e. 4 random bytes, and with a wide `H1`
range they fall into it with probability `width/2³²`.

Two manifestations:

- **AWG2, exact size.** A data datagram of exactly `S1 + 148` bytes (or `S2 + 92`,
  `S3 + 64`) is tried as init/response/cookie. For AWG2 exports with ranges
  like `43613244-384550127` that is ≈8 % of such packets. A size match is possible when
  `(S_k + size_k − S4 − 32)` is a multiple of 16 (plaintext alignment), for example `s1=28,
  s4=0` or `s1=44, s4=0`; with `s1=55, s4=12` (an AWG3 export) it is impossible without
  the 3.x additions.
- **AWG 3.1, `random_trailers`.** The size condition is relaxed to `>`, and
  every data packet longer than `S1 + 148` falls under the check; with a wide
  `H1` — the same ≈8 % loss on all the large traffic. AWG3 exports keep `h1–h4 =
  1..4`, where a false match is 2⁻³², so in their configuration the pitfall does
  not trigger.

A claimed packet is truncated to the handshake size, goes to the handshake queue, fails
MAC1 and is discarded. The loss is on our receive (downlink). The uplink is
classified by the server's receiver, the change does not reach it.

The [SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md) port carried over the reference order 1:1 and documented the
pitfall as a property of the protocol. This task closes our half (owner's
decision).

## 2. Goal

A data packet addressed to one of our live keys is never claimed by a handshake
candidate, regardless of size and the width of `H1–H3`. The set of accepted
packets does not shrink; nothing changes on the wire.

## 3. Solution

`awgLayer.decode`:

- The header cipher keystream is taken for bytes 0..8: the type word and
  the receiver index. The further XOR by message kind continues from byte 8 —
  the keystream is sequential, the sum is the same.
- Transport is the first candidate: `len ≥ S4 + 32`, the unmasked
  type word at offset `S4` ∈ `H4`, the unmasked receiver index (offset
  `S4 + 4`) belongs to a live session (`Device.HasIndex` of the `sing-wireguard` fork) → transport, the size is not
  checked for equality.
- A miss → the order of the reference: initiation, response, cookie, then transport by the type word alone.
  So the set of accepted packets is a superset of the reference's.

The reverse risk — an init/response taken for transport — requires both the type
word falling into `H4` and the index matching a live key: `(width of H4 / 2³²) ×
(live indexes / 2³²)`, with a single `h4` ≈ 2⁻⁶⁴, with the widest — on the order
of 10⁻¹⁰; such a packet will not pass AEAD, the handshake will repeat after
`rekey_timeout`. Costs: one index lookup in the layer for every datagram whose type word falls into `H4`; the module
looks the index up again when it takes the data.

## 4. Acceptance criteria — done

On the layer: `TestAWGAgainstReference`
([`awg_reference_test.go`](../../../transport/wireguard/awg_reference_test.go)) sends packets of 41 sizes both ways against
the `wireguard-go` fork. In the profile "headers with the top bit" `H1` is 100 million values wide, in "awg 3.1, trailers"
`H4` is 900 million wide. The table below was taken on the fork and was not repeated on the layer.

On the fork: `device/awg_classify_index_first_lx_test.go` (`TestAWGDataPacketOfInitSizeNotClaimedByWideH1`):
a pair of devices, `s1=44`, `s4=0`, `h1=5-4294967295` (any random type word is an "init"),
`h2/h3/h4 = 2/3/4`; after the session is established a 160-byte IP packet gives a data datagram
of exactly `44 + 148 = 192` bytes (a wire tap pins the size and type 4 in the clear).

| | Result |
|---|---|
| Reference order (before the change) | RED — the packet was not delivered in 20 s in either direction |
| With the change | GREEN — delivered A→B and B→A |
| `go test ./device ./conn`, `-race` on the AWG tests | green; the [SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md) e2e (AWG3 with trailers and header cipher) did not change |

## 5. Out of scope

- **Uplink** — the server's receiver on the reference. Full protection from the combination
  `random_trailers` × wide `h1–h4` remains by config only; the warning in the
  docs stays, with a note that our side is closed.
- The cookie-reply candidate and the handshake candidates are still accepted by the type word
  without a MAC1 check at the classification stage (the reference order is kept).

## 6. Sources

- amneziawg-go `device/receive.go` `DeterminePacketTypeAndPadding` (HEAD `b5928ef`).
- The analysis in [SPEC 080 §6](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md).
