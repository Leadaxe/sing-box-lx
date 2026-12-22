# SPEC: 012 — TCP_DOWNLINK_STALL_ZOMBIE_CONNS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) · [RESEARCH](../../FEATURES/011-RESEARCH/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — investigation |
| Status | C (complete) — could not be reproduced on lx.14. The symptom was seen on different nodes, including WG: at least two roots fell under the "↓0" stall. The WG share was closed by the [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) GRO fix (shipped in lx.14, proven). For non-WG nodes (VLESS/reality) [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) is not applicable, there is no separate code fix: the symptom does not reproduce there, the explanation is not confirmed. See "Closing 22.06.2026". |
| Area | the `sing-box-lx` core — `route/conn.go` (`connectionCopy`, the common relay); the fix of the WG share — the submodule `wireguard-go` (GRO, [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md), UDP/WG-only) |
| Related | The WG share of the symptom = [010-WG_ENDPOINT_GRO_SPLIT_BRAIN](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) (closed, fix in lx.14). [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) is UDP/WG-only → does not explain the non-WG (VLESS) cases; "it hangs on VLESS too" is not strictly confirmed (see "Closing") |
| Artifacts | [PROBE.md](PROBE.md) — the probe (env gate `LX_CONN_TRACE`, not run in production mode); [instrumentation.patch](instrumentation.patch) — the probe diff; [RUN-PLAN.md](RUN-PLAN.md) — the run procedure (in case it shows up again) |

## Contents

- [Symptom](#symptom)
- [Evidence — a synchronized double tcpdump (tun0 + wlan0, a single phone clock), from the SYN](#evidence--a-synchronized-double-tcpdump-tun0--wlan0-a-single-phone-clock-from-the-syn)
- [Suspected place](#suspected-place)
- [What is not the cause (ruled out by measurements on hardware)](#what-is-not-the-cause-ruled-out-by-measurements-on-hardware)
- [Caveats on rigor](#caveats-on-rigor)
- [Clarifications 22.06.2026 (made while preparing the probe — they cancel the hypotheses of the first edition)](#clarifications-22062026-made-while-preparing-the-probe--they-cancel-the-hypotheses-of-the-first-edition)
- [Closing 22.06.2026 — does not reproduce on lx.14](#closing-22062026--does-not-reproduce-on-lx14)
- [Acceptance criteria (not reached — closed as no-repro, the fix is not in this investigation)](#acceptance-criteria-not-reached--closed-as-no-repro-the-fix-is-not-in-this-investigation)
- [Diagnostic method](#diagnostic-method)

---

## Symptom

In June 2026 chats and media did not load in WhatsApp and Telegram: download got stuck in the core. In the client (LxBox
Conns) the application had one TCP connection, and it was a zombie: `↑517/629 ↓0` — the ClientHello
went out, download=0, it hangs for tens to hundreds of seconds. A manual break → the application
reopens → the new connection is often a zombie again.

**Strict correlation (confirmed by the user + continuous 1-Hz polling
of `/connections`): zombie ↓0 ↔ application hang.** When the application hangs, it has
exactly one connection, and it is ↓0; there are no working ones next to it. The application is locked
on this socket (for it TCP is "established", keepalives go through), waiting for an application-level reply.

Reproduced on the CPH2411 (Android 15) 21–22.06.2026, WhatsApp and Telegram.

---

## Evidence — a synchronized double tcpdump (tun0 + wlan0, a single phone clock), from the SYN

The zombie `63.181.55.136:443` (WhatsApp edge), sport 51514, exit = the VLESS node
Netherlands (`154.83.159.64:8443`):

| Time (phone) | iface | Event |
|---|---|---|
| 318.124 | tun0 | app→core SYN |
| 318.129 | tun0 | core→app SYN-ACK (4 ms — inbound setup OK) |
| 318.155 | tun0 | app→core ClientHello 517B, the core `ack 518` (accepted) |
| **318.165** | **wlan0** | the core opens the upstream to the exit server: SYN (+10 ms after the ClientHello) |
| 318.204 | wlan0 | core→server 666B (the encrypted ClientHello) |
| **318.243** | **wlan0** | **the exit server replies 777B** (download physically arrived in the core, +40 ms) |
| 318.246 | wlan0 | core→server another 1104B |
| ∞ | tun0 | **nothing reached the application, ↓0** |

**Conclusion:** every link works except the last one. The ClientHello was delivered outward in
10 ms, the exit server replied 777B in 40 ms — but this data did not get from
upstream-recv to the application's tun socket. Download got stuck inside the core, on the
direction `remoteConn → conn`.

**The stuck is temporary:** some zombies "unstick" by themselves (the data arrives with a large
lag, we observed ↓0→↓2820), some the application abandons and reopens.

---

## Suspected place

`route/conn.go`:
- `NewConnection` (line ~94): after a successful dial (`TCPConnectTimeout=5s`
  covers only the establishment) 2 copy goroutines are started (lines 140-141).
- `connectionCopy` (line 262): `bufio.CopyWithIncreateBuffer(destination, source, …)`
  (sing v0.8.10) — a bare Read→Write without a read deadline.
- In `route/*.go` there is no TCP idle/response timeout (only `UDPTimeout=5min`).
  → the core neither closes nor re-raises a connection without download progress.

The download goroutine (`source=remoteConn`, `destination=conn` — the gVisor tun socket):
the data from upstream was received (visible on wlan0), but was not written/not flushed
into the application's tun socket in time. Hypotheses to check: (a) buffering/no flush of
download into the tun stack; (b) starvation of the download goroutine (a shared gVisor stack mutex
while the upload side is active); (c) a batch/coalesce change of the fork on RX.

---

## What is not the cause (ruled out by measurements on hardware)

- **Not MSS/MTU** — MSS is clamped by gVisor to 1240, the ClientHello arrives whole (the server ACKs).
- **Not the exit protocol** — it hangs on VLESS(reality+xtls-vision) and on WARP(AWG 1.5)
  equally (the user: "on any protocol").
- **Not the server/edge** — the exit server replies 777B; the edges change (54.179/63.181/54.116) — the symptom is the same.
- **Not a specific node** — Italy/Netherlands/Germany; neighboring conns through the same node download fine.
- **Not a server RST** — the observed RST storm was an artifact of `DELETE /connections` (close all), a false lead.
- **Not a node switch** — the user confirmed "not on switching" (although `PUT /proxies/<selector>` is a convenient quick trigger for a repro).
- **Not the [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) GRO split-brain** — that one is closed/verified, purely WG-AEAD on download; here it hangs on VLESS too (no WG/GRO/AEAD).

---

## Caveats on rigor

1. wlan0 is encrypted → the 777B are tied to the zombie by time (the upstream SYN is +10 ms after the
   ClientHello), not by content. The correlation is strong, but indirect.
2. The core log did not confirm it from inside: at the current level the core does not write per-conn events
   (1 line per run; on the CPH2411 stderr→/dev/null, output only through `/logs?source=core`).
3. "The stuck is exactly in `connectionCopy`" = a conclusion from the pcap + reading the code, not from the core log.
4. **The `lx-trace` probe logs in two forms.** `final` — at the tail of `connectionCopy`
   (after `CopyWithIncreateBuffer` returns); for a hanging zombie copy does not return
   → `final` comes out only on unsticking/a break. To see the stall at the moment of the hang,
   the probe prints a periodic `tick#k` (once per `LX_CONN_TRACE` period, default 5s) with
   the current `read`/`write` while copy is alive. On the fork `read=0` vs `read>0,write=0` both
   forms answer the same. Details — [PROBE.md](PROBE.md), caveat no. 3 and the section "Gate and overhead".

---

## Clarifications 22.06.2026 (made while preparing the probe — they cancel the hypotheses of the first edition)

Three facts established while preparing the instrumentation. Each removes a false lead
that was not in the first edition of the SPEC:

1. **`route/conn.go:262` from the first analysis pointed to the wrong place.** Line 262 in one of
   the working revisions is `canceler.NewPacketConn` (the UDP timeout), not the download copying.
   The download goroutine is started by the line `go m.connectionCopy(ctx, remoteConn,
   conn, true, …)`, and the loop itself is `CopyWithIncreateBuffer` inside `connectionCopy`.
   The probe is placed exactly there. The line numbers in the SPEC are approximate — the tree shifted
   (see item 3); rely on function names, not on numbers.

2. **`run_core.log` turned out not to be the core log.** The 47-byte `run_core.log` from the run
   contained `/bin/bash: line 37: timeout: command not found` — the launcher tried to
   start the core through `timeout`, which does not exist on macOS, and the core did not
   start through this wrapper. That is, "1 line per run" (caveat on rigor no. 2) is partly
   an artifact of a broken launcher, and not only of the scarcity of per-conn logs. We have no core log
   of exactly that run: the conclusion about the stall rests on the pcap + reading
   the code.

3. **The device was running the release core without the working lx changes.** During the session an unrelated
   prototype `LX_TCP_RESPONSE_TIMEOUT` lived in the working tree (`conn_response_timeout_lx.go`
   + a `conn.go` diff), which wrapped `remoteConn` on the download path. This gave rise to the hypothesis
   "our first-byte timeout breaks the relay". **The hypothesis is withdrawn:** the phone was running
   the latest release core, the prototype was not in it; by the time the probe was written the prototype
   had been removed from the tree, the tree is a clean release. The `LX_CONN_TRACE` probe is placed on top of the clean
   release — without a foreign prototype in the chain.

---

## Closing 22.06.2026 — does not reproduce on lx.14

**Facts:**

| Date | Core | The [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) fix (GRO) |
|---|---|---|
| 16–17.06 | lx.10/lx.11 (app v2.3.3-dev.9) | no |
| 18–19.06 | lx.12 / lx.13 | no |
| 21.06 evening | **lx.14** (`4d4027e4`, submodule wireguard-go `27290b6d`→`6513629`) | **yes** |
| 22.06 | lx.14 (+ the probe on a separate branch) | yes |

- The current core on the device = `sing-box 1.13.13-lx.14` (confirmed through clash_api `/version`).
- The §012 baseline was caught 21–22.06; the app has stood since 17.06 → the baseline was probably on a pre-lx.14 core
  (the [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) fix came out only on the evening of the 21st).
- On the same node (VLESS Netherlands `154.83.159.64:8443`) and the same network on lx.14 the download-stall
  bug does not reproduce — confirmed by the user, including under `LX_CONN_TRACE=0`
  (probe off, code = the clean release lx.14; the env was set through the Android `wrap.<pkg>` prop, checked
  in `/proc/<pid>/environ`).

**The symptom was on different nodes, including WG (confirmed by the user).**
At least two different roots on different transports fell under the "↑/↓0 download stall",
so the causes are analyzed per transport.

**What changed lx.12 → lx.14 in the download path, by transport:**
1. **WG nodes (WARP/AWG, UDP):** [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) GRO split-brain (`4d4027e4`) — the direct fix, proven on
   hardware ([SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) closed). The bump of the submodule `wireguard-go`. It closes the WG share of the symptom.
2. **VLESS+xhttp+reality (TCP):** [SPEC 011](../011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.md) stream-one downlink (`f2654e6a`) — changed
   `v2rayxhttp/{client,conn}.go` + `reality_detect.go`. A candidate if the node goes through xhttp.
3. **VLESS+reality directly (xtls-vision, TCP):** none of the lx.12→lx.14 changes affects it —
   [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) is UDP/WG-only (the submodule `wireguard-go`, imported only by `transport/wireguard/`);
   [SPEC 011](../011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.md) is xhttp-only; `route/conn.go` (the common relay) and `sing` (copy) were not changed in the window. For this
   share of the symptom there is no code explanation — either it was the same visual "↓0" that the
   encrypted pcap did not tell apart from the WG case, or an external factor.

[SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) AWG masquerade (QUIC/SIP/STUN Initial) is handshake masquerading, irrelevant to the relay download.

**Caveats (why "probably", not "exactly"):**
- [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) fixes only the WG share. For non-WG nodes (VLESS/reality) [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) is not applicable (UDP/WG-only,
  checked by the submodule's imports). "It hangs on VLESS too" relied on a correlation by time
  (wlan0 is encrypted, the core log was silent about the direction) — not strictly confirmed; possibly
  on VLESS there was a separate root or a visual artifact of the same "↓0".
- The counter-proof (run the baseline on a pre-lx.14 core on the same node → will the bug return)
  was not performed. Therefore the status is "could not reproduce", not "root proven".
- The bug was intermittent (some zombies unstuck by themselves ↓0→↓2820) — a negative result in one
  session does not prove that the cause is eliminated, especially for non-WG nodes.

**If the bug returns** — the probe is ready: the branch `lx-conn-trace-probe` (commit `b6d8c40a`,
left on `origin` deliberately as history — do not delete), activation through `wrap.<pkg>`
`LX_CONN_TRACE=…` ([RUN-PLAN.md](RUN-PLAN.md)). Before a production run the probe must be redone: the current probe wrapper mutes
`ReadWaiter`/`copyDirect` on the reality download (it does not implement `ReaderReplaceable`/`SyscallConn`) →
it may mask a bug of this class. The wrapper must become transparent.

---

## Acceptance criteria (not reached — closed as no-repro, the fix is not in this investigation)

1. ✅ ~~Instrument `connectionCopy`~~ — the probe is written, it builds, the correctness of the interception
   is analyzed. A production run did not take place: the bug disappeared before the probe run.
2. ~~Read the probe snapshot~~ — no longer relevant, nothing to read (no repro).
3. ~~Confirm the point of the stuck~~ — not confirmed from inside the core.
4. ~~A fix in `route/conn.go`~~ — was not needed; the symptom was eliminated by the [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) fix in lx.14 (probably).
5. ✅ Verification on hardware: on lx.14 on the same node/network there are no "hangs".

## Diagnostic method

A synchronized double tcpdump `tun0`+`wlan0` with one command (a single clock) from the moment of the
SYN + 1-Hz polling of `/connections`. Spot unsynchronized slices mislead
(a time skew was the source of many false conclusions during the investigation).
