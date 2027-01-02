# SPEC: 101 — WG_HANDSHAKE_GSO_RETRY_LOG_NOISE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md) (fork submodule `submodules/wireguard-go`, shared by WG and AWG)

UDP GSO on the fork's handshake paths caused two defects: a false ERROR in the log and a hung
network card. The course of the investigation is in [HISTORY.md](HISTORY.md).

| Field | Value |
|------|----------|
| Type | B (bug). Part 1 — log noise: a successful handshake resend without UDP GSO was printed as ERROR. Part 2 — the batch before the initiation went into UDP GSO with a segment size of 1–3 bytes and hung the network card |
| Status | Part 1 — D (done): submodule `d0568ce`, released in `v1.14.1-lx.13`, closed by the owner 2026-11-14. Part 2 — I (implemented), 2026-11-24: submodule `dc21fea`, released in `v1.14.4-lx.36`. Verified by the fork's tests and a run on the NanoPi (RK3568, `rk_gmac-dwmac`, Linux 6.1). Not verified: a phone where the kernel rejects such GSO (§4) |
| Branch | `lx`; submodule `submodules/wireguard-go`, branch `lx-awg2-v007` |
| Related | [issue #82](https://github.com/Leadaxe/sing-box-lx/issues/82) (part 2), [issue #81](https://github.com/Leadaxe/sing-box-lx/issues/81) and [160](../160-WG_DIRECT_SEND_COST/SPEC.md) (resending after a GSO refusal), [153](../153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md) (batch composition and its filter), [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) (the fork's handshake paths), [094](../094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md) (the same class as part 1), LxBox #95 |

**On the 1.15 line this code is gone** together with `wireguard-go` (since 2026-12-24, [SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)). Below is the 1.14 line. What 1.15 has in its place:

- Part 1. The module steps back from a refused UDP GSO by itself: it turns segmentation off for this socket and sends the same packets again, without an error to the caller and without a log line (`write` in [`batch_linux.go`](https://github.com/Leadaxe/sing-wireguard-lx/blob/238da1d51960788077dc268ee6da8370d3265065/udp/batch_linux.go)).
- Part 2. The rule stands: every datagram of the masquerade burst and the initiation behind it leave in a send of their own, so a short junk packet never becomes a segment size; the first failed send ends the burst and the attempt (`linkPeer.sendInitiation` in [`link_lx.go`](../../../transport/wireguard/link_lx.go)). It has no guard test of its own there and was not run on the board.

## 1. How the bind handles GSO

`conn/bind_std.go`, Linux and Android, an endpoint without `detour`:

- `coalesceMessages` merges consecutive datagrams of one `Send` call into one UDP GSO
  message, as long as each next one is not longer than the first. The segment size is the length of the first. A call with
  one datagram does not request segmentation.
- If the kernel rejected GSO (`errShouldDisableUDPGSO`), the bind turns offload off for this address
  family, resends the same batch without GSO and returns `ErrUDPGSODisabled{onLaddr, RetryErr}`.
  `RetryErr` is the resend error, `nil` when it succeeded. The wrapper says "offload
  turned off", not "the packet was not sent".

The Linux kernel has no lower bound on the segment size; it is set by the network card driver, if at all.

## 2. Part 1: a successful resend — Verbose, not ERROR

Three send paths unwrap the wrapper with one helper `unwrapGSODisabled`
(`device/lx_gso_unwrap.go`): the wrapper text is written at Verbose, then only `RetryErr` goes on.
`Errorf` stays for a non-zero remainder.

| Path | Where |
|---|---|
| data, `RoutineSequentialSender` | `device/send.go` |
| `SendHandshakeInitiation` | through `sendHandshakeDatagrams` (§3) |
| `SendHandshakeResponse` | `device/send.go` |

Callers ignore the return value of both handshake methods, so part 1 changes only the log.

Guard: `device/lx_gso_handshake_log_test.go` — a fake bind returns the wrapper with
`RetryErr == nil` and with `io.ErrClosedPipe`; in the first case the initiation and the response write Verbose, in
the second ERROR.

## 3. Part 2: the batch before the initiation goes one datagram per bind call

### 3.1. The defect

Before an initiation the fork assembles the masquerade batch: handshake decoys, `i1`–`i5`, `Jc`
junk datagrams — and the initiation itself. All of this was given to the bind in one `Send` call. Junk can be
as short as one byte (in Proton profiles `Jc = 3`, `Jmin = 1`, `Jmax = 3`), and the merge from §1
turned it into a segmentation request with a segment size of 1–3 bytes.

The consequence depends on the network card:

- **Hardware UDP segmentation with no lower bound in the driver** (`stmmac` before the 2026
  series of TSO fixes; Synopsys DWMAC requires an MSS of at least 64 bytes). The card stops transmitting. The reset
  is done by the transmit watchdog when the queue of 512 descriptors fills up: on an idle board
  more than a minute passed between the hang and the reset. All this time the machine has no outgoing
  traffic; inside sing-box only `network: missing default interface` is visible after the reset.
- **A card without TX checksum offload.** The kernel rejects the send, the bind turns UDP GSO off for the socket
  for good, including the data path (§4).

Plain WireGuard does not have the defect: the initiation goes alone, data packets are not shorter than 64 bytes,
a 32-byte keepalive does not get into one call with another keepalive.

### 3.2. The solution

`sendHandshakeDatagrams` (`device/lx_handshake_uncoalesced.go`) sends each datagram of the batch
and the initiation in a separate bind call. The insertion in `SendHandshakeInitiation` is one line with
the marker `// lx: SPEC 101`. `coalesceMessages` and the data path are untouched: the batch is several
datagrams per handshake, merging saves nothing there.

The batch composition, order and bytes on the wire are as before.

### 3.3. What changed in behaviour

- The device lock is taken per datagram, not for the whole batch. If a rebind or a change of the peer's
  address happens between them, part of the batch goes from the old socket, the initiation — from the
  new one. The handshake does not suffer from this.
- With several candidate peer addresses the datagrams alternate between addresses; the order for
  each address is as before.
- The first failed send breaks off the batch, as with a single call.
- The bind's activity counter (`SetIOActivityFuncs`, the power report) used to see the batch as one
  send the size of the first datagram, now it counts each one.
- `ClientBind` (an endpoint with `detour`) already wrote datagrams one at a time; for it there is no difference.

### 3.4. Guards

- `device/lx_handshake_uncoalesced_test.go` — a bind that records the size of every `Send` call:
  with `jc=3, jmin=1, jmax=3` and `i1` the initiation arrives in five calls of one datagram each, in
  the order `i1`, three junk, initiation. On the code before the fix — one call with five datagrams.
- `conn/lx_gso_single_test.go` — what the solution relies on: a batch in one call gives a segment
  of 2 bytes, the same datagrams one at a time do not request segmentation.

### 3.5. Check on the board

NanoPi (RK3568, `rk_gmac-dwmac`, Linux 6.1), `tx-udp-segmentation on`, an endpoint without `detour` to an
unreachable peer, three initiations per run. After each run the uplink was checked (`ping`).

| binary | config | runs | uplink after the run |
|---|---|---|---|
| with the fix | junk `jc 3 / jmin 1 / jmax 3` | 9 | alive in all |
| with the fix | no junk | 1 | alive |
| before the fix | no junk | 1 | alive |
| before the fix | junk `jc 3 / jmin 1 / jmax 3` | 2 | hung in both |

On a machine with the pre-fix core the defect is worked around with the command `ethtool -K eth0 tx-udp-segmentation off`.

## 4. Not verified

Part 1 started with the line `failed to send handshake initiation: disabled UDP GSO` in the logs of
phones on Proton AWG. The likely cause is the same merged batch: the kernel rejects such GSO, and
the bind turns it off for the socket for good. If so, part 2 keeps GSO for the data path on
such devices. This was not verified on a phone.

## 5. Boundaries

- Only the submodule and the gitlink in the superproject; the core is not touched.
- A lower bound on the segment size in `coalesceMessages` (do not start a GSO batch shorter than 64 bytes) is not
  introduced: it changes the shared send path, and every driver has its own threshold.
- Upstream wireguard-go carries the defect of part 1; a contribution is impossible (ban). The defect of part 2 is
  a property of grafting AWG onto `sagernet/wireguard-go`: in `amneziawg-go` the bind merges by copying
  into the spare capacity of the first buffer, and the junk buffers are allocated by size.

## 6. Acceptance criteria

1. The guards of §2 and §3.4 are red before the fixes and green after.
2. `go test ./device/ ./conn/` of the submodule; a core build with `LX_TAGS` under linux/arm64; the tests of
   `transport/wireguard`.
3. A board with hardware UDP segmentation does not lose the uplink on a junk batch (§3.5).
4. The submodule gitlink is updated, the submodule is pushed before the superproject.
