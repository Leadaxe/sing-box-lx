# FEATURE 004 — HOTFIXES — what we fix behind upstream

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Process feature (ongoing work of the fork) |
| Build tag | — (the fixes are built into the core) |
| State | Live register |

## Contents

- [Purpose](#purpose)
- [Promises](#promises)
- [Register](#register)
- [Entry breakdown](#entry-breakdown)
  - [010 — GRO split-brain](#010--gro-split-brain)
  - [028 — DF in nested tunnels](#028--df-in-nested-tunnels)
  - [029 — start order](#029--start-order)
  - [030 — slow shutdown](#030--slow-shutdown)
  - [012 — an umbrella, not a bug](#012--an-umbrella-not-a-bug)
  - [039 — report archives without rotation](#039--report-archives-without-rotation)
  - [040 — death of the system stack's acceptLoop](#040--death-of-the-system-stacks-acceptloop)
  - [041 — dead 5-tuple after sleep](#041--dead-5-tuple-after-sleep)
  - [045 — nil TLS dialer with TLS disabled](#045--nil-tls-dialer-with-tls-disabled)
  - [046 — DNS hijack froze the packet loop](#046--dns-hijack-froze-the-packet-loop)
  - [047 — an RPC overtakes the box start](#047--an-rpc-overtakes-the-box-start)
  - [048 — nil handshake race in gvisor](#048--nil-handshake-race-in-gvisor)
  - [050 — urltest zombie run](#050--urltest-zombie-run)
  - [053 — stale REALITY client version](#053--stale-reality-client-version)
  - [083 — ClientHello without a post-quantum share](#083--clienthello-without-a-post-quantum-share)
  - [084 — ABBA deadlock of nested groups](#084--abba-deadlock-of-nested-groups)
  - [085 — a relay that does not exist](#085--a-relay-that-does-not-exist)
  - [060 — a ClientHello read by a foreign relay](#060--a-clienthello-read-by-a-foreign-relay)
  - [086 — a fingerprint that had no share](#086--a-fingerprint-that-had-no-share)
  - [087 — the same hole, a second fingerprint](#087--the-same-hole-a-second-fingerprint)
  - [088/089 — the flip side of 083](#088089--the-flip-side-of-083)
  - [090/091 — defects the apps were hiding](#090091--defects-the-apps-were-hiding)
  - [072 — a window closed, not a class](#072--a-window-closed-not-a-class)
  - [136/139 — the patch shifted the timing, and the race was someone else's](#136139--the-patch-shifted-the-timing-and-the-race-was-someone-elses)
  - [147/184 — a second start in the same process](#147184--a-second-start-in-the-same-process)
  - [150/157 — a detour-conn is not a socket](#150157--a-detour-conn-is-not-a-socket)
  - [158/160 — the per-packet cost depends on the hardware](#158160--the-per-packet-cost-depends-on-the-hardware)
  - [161/162/163 — a wait that does not hear the client leave, and a removal that is not forever](#161162163--a-wait-that-does-not-hear-the-client-leave-and-a-removal-that-is-not-forever)
- [Maintenance notes](#maintenance-notes)

## Purpose

The register of the upstream defects that the fork fixes itself: for each one, what breaks for the
user, what is done and where, when the fix goes away and what state it is in. We fix a defect here when
it hits our users and waiting for upstream costs more.

Every hotfix is a patch on top of someone else's base, and we pay for it on every merge. So every entry
carries a removal condition: once upstream has fixed the same thing, the patch is removed, otherwise it
starts to conflict or quietly diverges from the new logic. What is already removed and what to watch on
a merge is in [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.md).

## Promises

<!-- backfill 2026-07-31 · approved by the owner 2026-08-01 -->

- **P1. Every fix we hold has a removal condition.** A register entry without a
  removal condition is a debt without a due date: on every upstream merge we pay for the patch
  without knowing when to stop. The holder of the expectation is the fork maintainer.
  Witness: the case where, on a submodule bump or an upstream merge, the register
  row shows exactly what to check and when to remove the fix ([010](../../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) was removed
  exactly this way). Mutation: a new "hold" entry without a removal condition.
- **P2. Nested tunnels through `detour` carry traffic.** Encapsulation
  inflates the outer datagram; without the fix it was silently dropped because of DF.
  Witness: the case where AWG-over-AWG through `detour` comes up and
  moves data; the case where an explicit `"udp_fragment": false` brings back
  DF. Mutation: the lower leg of a tunnel outbound forces DF by default again.
- **P3. A typo in `detour` is visible at startup.** A node with a nonexistent
  provider fails at startup with a clear error instead of living "dead,
  nothing in the logs". Witness: the case where a config with a typo in the tag
  is rejected at startup. Mutation: a return to lazy resolution with
  caching of the miss.
- **P4. Stopping the tunnel finishes fast.** `box.Close()` with dozens of
  WG/AWG nodes takes fractions of a second, nothing is left half-closed. Witness:
  the case where a profile with ~20–30 pinged nodes stops
  without a 10-second hang. Mutation: removing the quiesce stage or the
  in-flight wake gate.
- **P5. A WG/AWG node with a dead path repairs itself — and fast.** If the
  flow state on the path has died (device sleep → stale NAT/DPI
  5-tuple), the node recreates its socket itself and recovers without a user
  reconnect: early, when three handshake requests went unanswered and there is no valid session
  (~15 s), at the end of the handshake cycle when the old session is still valid (~75 s), and instantly
  on the consumer's event nudge (`RebindStaleEndpoints()` on device
  wake-up); in a healthy/sleeping state any trigger costs
  nothing; a pinned `listen_port` does not change (self-repair is then limited).
  Witness: the case where a node with a dead first socket recovers
  on its own; the case where a second trigger within 90 s does not cause a second
  recreation; the case where after device wake-up the node's ping
  is green within the first seconds, not in the second minute. Mutation: rebind without a port
  change when `listen_port` is not pinned; background polling/timer instead of
  event triggers; a nudge that wakes idle-sleeping nodes.
- **P6. The death of the system stack's acceptLoop is not fatal.** If acceptLoop
  dies because of outside interference with the listener fd (a field case — reload:
  `errno=EINVAL`, the socket was un-listened by shutdown, not closed), the stack logs
  a warn with the errno, reopens the listener and keeps accepting TCP — new
  TCP does not stay with an instant RST forever while QUIC/UDP is alive. Witness:
  two live recoveries recorded on a device. Mutation: a silent
  exit from acceptLoop without relisten.
- **P7. A node with TLS disabled is plain TCP, not a crash.** A Trojan/VLESS node
  with `"tls": {"enabled": false}` (a legal config, typical for public
  subscriptions) dials over plain TCP; it cannot bring down the core process —
  neither on a URL test nor on live traffic. Witness: the case where a config
  with a plain-trojan node passes `check`, and its dial does not produce a TLS handshake;
  red/green units of both packages. Mutation: creating a TLS dialer without checking
  that the TLS config was built. Since sync 166 upstream holds this (`ef408a1e1`); there is no code of ours.
- **P8. An RPC that arrives before the service is ready is a no-op, not a crash.** A core
  control command (network reset on an interface change, WiFi-state polling)
  delivered in the window between the creation of the box and the end of its startup is quietly
  ignored; the process does not crash. Witness: the case where a
  WiFi↔LTE switch exactly at the moment the tunnel starts does not crash the app; a red/green
  unit on `ResetNetwork` without a completed initialization stage. Mutation: gating
  early RPCs on object presence (`Box() != nil`) instead of a readiness status.
- **P9. A failed TCP dial does not bring down the process.** A connection that did not reach
  established (the node is silent, RST, timeout) drops off on timeout like an
  ordinary error — it cannot kill the core together with the tunnel, however many
  SYN retransmits follow. Witness: the case where a stream of
  connects to a "black hole" with sniffing enabled is survived without a
  panic; a red/green unit in the gvisor fork on an endpoint with a zeroed handshake
  in the `connecting` state. Mutation: dereferencing `ep.h` in
  `handleConnecting` under a gate that checks only the endpoint state.
- **P10. A bind failure of one address family does not take down the other.** A WG/AWG node
  on a machine where the default interface does not take part in the IPv6 stack (a typical case —
  the "IP version 6" checkbox cleared on the adapter: `IPV6_UNICAST_IF` → WSAEINVAL),
  lives on IPv4: the v6 socket does not open, and the tunnel listens on the other one instead of being left
  with no sockets at all ("address family not supported by protocol" on every initiation). The
  surviving socket keeps the port from `listen_port`. Witness: the case where on the complainant's machine
  the tunnel comes up without changing the adapter settings. Mutation: the option `AllowPartial` not set on
  Windows; closing the opened v4 socket when v6 fails.
- **P11. Stopping during startup does not bring down the process.** During a start,
  the daemon's `CloseService` and reload cancel the context of the starting
  instance, wait for `instance.Start()` to return and only then close it
  (upstream `cfddedb3d`, 2026-08-30), so `Box.Close` concurrent with `Box.Start`
  no longer comes through the daemon. A program that embeds the core through `box.New`
  can still close it during the start, so for `Box` itself the promise stays:
  `Box.Close` is legal at any point of `Box.Start`, and the WG/AWG endpoint
  must survive that: a start stage
  overlapped by a close either completes atomically and is immediately closed correctly,
  or cleanly refuses (`os.ErrClosed`), but does not touch the zeroed
  tun device. A double concurrent `Box.Close` is a clean refusal,
  not a double-close panic (upstream's `Scope.Close`). Witness: a red/green unit "Close, then Start" on a
  nil-device harness (red = nil panic in the transport Start); a smoke test
  `Box.Start` ∥ `Box.Close` that sweeps the close across the whole start trajectory
  (without `-race`: the detector additionally sees three known upstream races outside
  WG — debugHTTPServer, the interface monitor, Router — they are outside the promise and
  documented in [SPEC 072](../../TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md)). Mutation: calling the transport `Start` outside
  `resumeMu`.
- **P12. One dead detour node does not freeze the process's network machinery.**
  The dial of a WG socket through a detour is time-limited (`C.TCPTimeout`; the XHTTP dial
  parks itself until the HTTP layer has accepted the request body — [SPEC 077](../../TASKS/077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md)): a half-dead node costs its
  endpoint a 15 s retry cycle, not an eternal grab of its lock with the whole
  queue behind it (send, close, rebind). A failure to bring a stream up (a
  RoundTrip error, non-200, a dead pooled XMUX conn) before the body is accepted fails the dial itself with the cause ([SPEC 077](../../TASKS/077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md)), afterwards — tears the upload pipe itself: a blocked
  Write exits with the failure cause instead of hanging on a pipe nobody
  will read (the hole of the 2026-08-17 dump: the [050](../../TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) watchdog was released on `created`,
  and `created` is also closed on failure). After the dial returns, the dial context
  has no effect on the conn — the `net.Dialer` contract the DNS transport pool relies on
  ([SPEC 077](../../TASKS/077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md)). The life of a stream is not
  tied to the dial context: an expired dial deadline does not kill a live
  connection (otherwise — a reconnect cycle every 15 s), every packet-up upload POST
  is limited by its own budget, `Close` aborts hanging
  RoundTrips. The endpoint's reaction to pause events runs
  outside the pause manager's lock — a subscriber stuck on device mutexes
  no longer stops delivery of pause/wake/network-change to the whole process;
  upstream's handler (`updateNetworkPause`) runs in its own goroutine under
  `stateAccess` and applies an event only if it matches the current pause state, and an event
  that comes after the close finds no device. Witness: a red/green unit "a dial into a black hole returns
  within the budget" (`TestDetourDialTimeout`, red = hangs forever);
  red/green units of raise failures and conn life (`raise_failure_test.go`: a raise
  failure fails the dial with the cause; the conn survives the dial deadline; a post is limited;
  Close tears a pending RoundTrip) and of the dial contract (`dial_ctx_contract_test.go`:
  cancellation right after return does not touch the conn; the dial waits for the body to be accepted;
  a half-alive node — an error from the dial at the deadline; a pool slot is handed back exactly once); field dumps of 2026-08-12 and
  2026-08-17 as reference symptoms. Mutation: a dial without
  a deadline; the raise error branch without breaking the pipe (only `setupReader`);
  returning XHTTP requests to the dial context; returning the conn from the XHTTP dial before
  the body is accepted (a watchdog outside the dial in any form — the DNS pool cancels the
  context before any bring-up); an unlimited upload POST; returning a
  synchronous suspend or start to the pause callback.
- **P13. A silent HTTP proxy does not hold CONNECT requests forever.** After
  the underlying connection is established, the CONNECT exchange is limited to 15 s. On expiry the
  socket is released and the error `CONNECT handshake timeout` is returned; on
  success the limit is lifted. An earlier cancellation by the caller is kept,
  the context of the underlying session does not get a new deadline. Witness: the
  case where a loopback proxy is silent or sends an incomplete reply, and the dial
  ends with a timeout and the proxy sees the socket closed; the case where a
  tunnel through `detour` passes data after the threshold has expired; the case
  where the reply arrives at the same moment as the expiry and the caller gets either a
  working tunnel or a timeout. On the stand: three waves of 256 requests, the number of
  goroutines and fds returns to the initial value. Mutation: remove the CONNECT limit
  or leave the watchdog on a successful connection ([SPEC 161](../../TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md)). The same goes for the SOCKS handshake, the `httpupgrade` exchange and the TLS handshake of ShadowTLS v3 on standard TLS: 15 s from the TCP setup with
  the node's server or cancellation by the caller, a `handshake timeout` error with `os.ErrDeadlineExceeded`,
  a successful connection without a watchdog. Witness: tests on loopback servers with a silent server,
  cancellation, an earlier caller deadline and a successful tunnel after the threshold. For `httpupgrade` and
  ShadowTLS v3 upstream holds the limit, with no seams of ours; ours are HTTP CONNECT and SOCKS.

Not promised: anything for entries with the status "removed" or "closed", and filing an issue with
upstream. We check the removal conditions ourselves on merges.

## Register

| Task | What breaks | What is done and where | Removal condition | Status |
|---|---|---|---|---|
| [010](../../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) | A WG endpoint without `detour` cuts download on Android (0.44 Mbps) | Was: submodule `conn/` | Met: upstream `24ea133` | **removed** — upstream `24ea133` did the same |
| [028](../../TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) | Nested tunnels through `detour` do not work | `protocol/masque/client.go`, `protocol/wireguard/endpoint.go` | Upstream itself sets `UDPFragmentDefault` for tunnel outbounds | **holding** — on Linux/Android in effect since sync [109](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-109) (before it the flag did not clear DF) |
| [029](../../TASKS/029-ENDPOINT_DETOUR_START_ORDER/SPEC.md) | An endpoint with `detour` is dead if the provider is declared later | `protocol/wireguard/endpoint.go` | For the cause — met: upstream `f39ab0e9` (lx.15). For the remainder — upstream itself introduces early detour resolution with fail-fast | **partly removed** — we hold only the fail-fast |
| [030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md) | `box.Close()` hangs 10 s+ with ~30 nodes; a hung stop (issue #50) leaves no evidence | `box.go`, `route/reachability_common_lx.go`, `adapter/shutdown_quiesce_lx.go`, `protocol/wireguard/endpoint_quiesce_lx.go`, `adapter/outbound/endpoint_close_lx.go`; close watchdog — `common/lxclosewatch/`, `box_close_watchdog_lx.go` | Upstream introduces its own quiesce stage on shutdown and its own goroutine dump on a hung `Close` | **holding** — the pre-pass was restored 2026-10-23 by an explicit walk over endpoints (since lx.37 the pause broadcast did not do it — upstream `6364d9a5f`); the close watchdog was added 2026-10-23 |
| [012](../../TASKS/012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/SPEC.md) | ↑517 ↓0, apps "hang" | — (no code) | — | **closed** — does not reproduce |
| [039](../../TASKS/039-REPORT_ARCHIVE_ROTATION/SPEC.md) | Report archives grow without limit — 427 MB / 575 folders in 19 days | `experimental/libbox/report_prune_lx.go` + a call on the OOM (recorder, app, manual report), crash and power report paths | Upstream introduces its own report archive rotation | **holding** |
| [040](../../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) | The acceptLoop of the system stack silently dies from someone else's close of the fd → all new TCP gets an instant RST until the VPN is restarted (LxBox §047: "browser dead, QUIC alive") | fork `submodules/sing-tun` (`stack_system.go`, `stack_system_selfheal_{nonwindows,windows}.go`: warn with errno + relisten with retries + a counter; `EMFILE` and the like — wait on the same listener) | Upstream makes acceptLoop resilient (or replaces the system stack mechanics) | **holding** |
| [041](../../TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) | WG/AWG nodes after device sleep are in ERR forever (dead 5-tuple), only a reconnect heals them; v2 — healing in ~90 s is read by the user as "went stale" | 1.15: `transport/wireguard/link_heal_lx.go`; 1.14: the fork `submodules/wireguard-go` (`device/`) and a marker block in `transport/wireguard/endpoint.go`; both: `protocol/wireguard/endpoint_rebind_lx.go`, `experimental/libbox/` (the `RebindStaleEndpoints` nudge) | Triggers: upstream reopens the socket itself when a handshake cycle fails (watch `giveUp` and `requestHandshake` in `sing-wireguard/timers.go`, `handshake.go` on every bump). Nudge: upstream provides its own wake API | **holding** |
| [045](../../TASKS/045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.md) | A Trojan/VLESS node with `"tls": {"enabled": false}` brings down the whole process with a nil panic on the first dial (incl. a URL test) | Was: `protocol/trojan/outbound.go`, `protocol/vless/outbound.go` (`// lx: tls-disabled-dialer`) | Upstream adds a nil gate when creating the TLS dialer (as vmess has) or changes the `NewClientWithOptions` contract; check both files on a merge | **removed** — by sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26): upstream `ef408a1e1` brings the same nil gate byte for byte, `trojan/outbound.go` equals the upstream one |
| [046](../../TASKS/046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md) | A DNS server with `detour` to a dead outbound stops all forwarding: hijack DNS is queued synchronously from the stack's packet loop, and the queueing hangs in `ConnPool.acquireShared` until the DNS timeout on every unique query | `route/dns.go`, `route/router.go` (`// lx: dns-hijack-async`, semaphore 256 + go-wrap) | Upstream makes exchange queueing non-blocking (watch `Client.ExchangeAsync` / `ConnPool` on merges) | **removed** — 2026-12-22: upstream `04b42a812` (sync v1.14.4+9) dispatches the exchange from the multiplexer off the caller, the other transports wait for the network in goroutines of their own; `route/dns.go` equals the upstream one. The guard `route/dns_hijack_async_lx_test.go` is kept: it runs the real DNS router over a hung dial |
| [048](../../TASKS/048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md) | TCP that did not reach established (node silent/RST/timeout) brings down the whole process with a nil panic: `performHandshake` zeroes `ep.h` and releases the mutex before `Close()`, and the `handleConnecting` gate checks the state but not `h` | on the 1.15 line — none: the fork submodule `submodules/gvisor` is gone together with gVisor ([155](../../TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.md)); on the 1.14 line — the fork submodule `submodules/gvisor` ([Leadaxe/gvisor-lx](https://github.com/Leadaxe/gvisor-lx), `// lx:begin handshake-nil-guard`) | on the 1.15 line upstream removed gVisor; in its own stack `tun.Go` the defect class is absent (checked by code on 2026-11-05). On the 1.14 line: upstream adds a nil guard in `handleConnecting` or zeroes `h` under the same mutex hold as the state change; check on every `sagernet/gvisor` bump | **removed** on the 1.15 line |
| [047](../../TASKS/047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md) | `ResetNetwork` over the command protocol (a WiFi↔LTE switch at tunnel start) brings down the whole process with a nil panic: the gate checks `Box() != nil`, but `Box` is published before `Start()` — the `NetworkManager` fields are not assigned yet | `route/network.go` (`// lx:begin early-rpc-guard`), `experimental/libbox/command_server.go` (4 gates on `Ready()`), new `daemon/started_service_ready_lx.go` | Upstream introduces a readiness gate on early command RPCs or stops publishing `s.instance` until `Start()` completes; check both files on a merge | **holding** |
| [050](../../TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) | A URL test on a half-dead `vless + xhttp + encryption` node hangs forever and survives the core stop: the XHTTP conn has no deadlines (`Set*Deadline` → `os.ErrInvalid`), `encryption.Handshake` works without a ctx, and `URLTestGroup.Close()` does not cancel a running run — zombies pile up with every restart, hold the whole outbound array (2806 nodes at 396–428 MB) and the group stops publishing measurements ("the ping got lost") | `transport/v2rayxhttp/conn.go` (deadlines; the ctx watchdog was removed by [SPEC 077](../../TASKS/077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md) — the dial parks until the body is accepted), `protocol/vless/lx_encryption.go` + one line in `protocol/vless/outbound.go`, `protocol/group/urltest.go` (child ctx + `cancel` in `Close`) — marker `// lx: 050` | Upstream provides a `net.Conn` with working deadlines in streaming HTTP transports and a cancellable urltest run lifecycle (`Close()` stops a running test); check `urltest.go` and the consumers of `NeedAdditionalReadDeadline` on merges | **holding** — the fix is in the tree, red/green verified by reverting; the read side of the `encryption` handshake is limited by `guardHandshake` (criterion 2 of [SPEC 050](../../TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md)), the `lx-test/zombie` stand is green — it was red on lx.36 and on the released `v1.14.0-lx.39`; a live node and a device run were not done, no complaints in the field — closed by the owner 2026-09-24 |
| [052](../../TASKS/052-NETSTACK_CONNECT_DEADLINE/SPEC.md) | TCP dials through an endpoint's own userspace stack (`tun.Go` from sing-tun: WG/AWG, openvpn, openconnect, MASQUE, tailscale, tailcat) are the only class of dial paths without a timeout: on a quiet black hole (Wi-Fi cut UDP, a dead node) every dial silently hangs for the stack's SYN schedule (~63 s by the sing-tun constants; ~127 s of gVisor backoff on 1.14; domains — up to N times that), the group has nothing to react to; the field dump — 16 dials parked in `DialTCPWithBind` | `transport/device/connect_deadline_lx.go` (`ConnectContextLx`: budget + rationale) + one seam before the stack's `DialTCP` in `transport/device/stack.go` (marker `// lx: SPEC 052`), which all endpoints with a stack of their own go through: a one-shot connect deadline `C.TCPTimeout` (15s = the probe budget), dies with the connect through `defer cancel()` | Upstream limits the stack connect itself (watch the `DialTCP` calls of `tun.Go` and the SYN schedule in `stack_go_dial.go` on merges) | **holding** — stand (1.14, gVisor): blackhole `2m7.065s`→`15.050s`, warm/wake not affected; on 1.15 — the blackhole unit test through `transport/device` (15 s) |
| [053](../../TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.md) | REALITY nodes on an Xray server ≥ v26.7.11 silently go to the decoy site instead of the tunnel: the server there requires `minClientVer` ≥ 26.3.27 by default, while upstream announces a hard-coded version (`1.8.1` since 2023, `1.8.2` since 2026-11-14); the refusal gives no error (the pass-through to `dest` is deliberate, so a prober cannot tell REALITY by the shape of the refusal) | The ClientHello declares client version `26.3.27` (`SessionId[0..2]`): the default is in `common/tls/reality_client_version_lx.go`, it is written by `common/tls/reality_client.go` (`// lx: SPEC 053`). Another version for one node is set by `tls.reality.client_version` (`option/tls.go`), since `v1.14.9-lx.54` and `v1.15.0-lx.1-rc.2` | Upstream itself raises the constant (or starts taking it from the build version); the file is an upstream one and is touched actively (kTLS/ECH/TLS spoof) — check on every merge, a conflicting change silently removes the edit | **holding** — checked 2026-09-13 on the [SPEC 083](../../TASKS/083-REALITY_KEY_SHARE/SPEC.md) stand (v26.7.11: `26.3.27` passes, `1.8.1` is cut off) |
| [083](../../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-083) | REALITY nodes on an Xray server ≥ v26.9.8 silently go to the decoy site (`reality verification failed`): the server (`XTLS/REALITY@8cdf7bf`) requires the key_share `X25519MLKEM768` before X25519, while upstream itself cut the hybrid out of the ClientHello (a workaround for utls 1.7.2) until `v1.14.5` | `common/tls/reality_client.go` (`// lx: SPEC 083`) — `AuthKey` by `Ecdhe`, on nil — `MlkemEcdhe`; upstream returns the error `nil ecdheKey` there. Was: the removed filter | For the filter — met: upstream removed it in `v1.14.5` (`39501357a`, issue #4520). For the `MlkemEcdhe` fallback — upstream adds the same one. Check on a merge that the unconditional filter has not come back (after [089](../../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089) the filter is in the file — under `key_share: classical`; guard `TestLxRealityKeyShareDefaultKeepsHybrid`) and that `HelloChrome_Auto` carries the hybrid before X25519 | **partly removed** — ours is only the `MlkemEcdhe` fallback, which no current preset uses ([SPEC 083](../../TASKS/083-REALITY_KEY_SHARE/SPEC.md)). Checked on the stand (v26.9.9 passes, v26.7.11/v26.7.28 without regression). `firefox` and `safari` carry the hybrid too ([086](../../TASKS/086-UTLS_FORK/HISTORY.md#task-086), [087](../../TASKS/086-UTLS_FORK/HISTORY.md#task-087)); `edge`/`ios`/`android`/`360`/`qq` — by the owner's decision stay, substituted in the apps |
| [084](../../TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md) | Switching a nested selector (Clash API / `SelectOutbound`) with a live connection through an outer group (DoH with `detour`) — an ABBA deadlock of `interrupt.Group`: the inner group's `Interrupt` holds its lock and closes the outer's wrapper, the DoH `Close` holds the outer and waits for the inner; after that every new conn through the group hangs in `NewConn` — traffic is dead until restart (issue #20, OpenWrt `lx.35`: 67 goroutines in `Mutex.Lock`). Our regression since `lx.25`: the inbound wrapper [064](../../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) v2 gave a second lock order, upstream does not have it | Was: `common/interrupt/group.go`, `common/interrupt/conn.go` (`// lx: SPEC 084`) — under the lock only the entry removal, the underlying `Close` after `Unlock` | Upstream itself moves `Close` out from under `access` or the inbound wrapper [064](../../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) v2 goes away; on every merge check that `Interrupt` and the three `Close` do not hold the lock for the duration of the underlying `Close` | **removed** — by sync [109](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-109) (2026-09-28): upstream accepted the same fix (`0ed951aa0`), `group.go` and `conn.go` equal the upstream ones, none of our [084](../../TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md) code is left in them |
| [085](../../TASKS/085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md) | socks5 outbound: TCP works, UDP silently does not with servers that answer UDP ASSOCIATE with BND.ADDR `0.0.0.0`/`::` (typical for public proxies; Cultsonfire's report 2026-09-14, the same proxies work in Xray). The sing client (`protocol/socks/client.go:161-167`, v0.9.0…v0.9.3, upstream `dev` too) dials the relay at this address as is, and for Go an unspecified host = the local system — datagrams go to `127.0.0.1`, no error | Was: `protocol/socks/udp_associate_lx.go` (new: `relayDialer` — a dialer wrapper for `socks.NewClient`, intercepts the relay's UDP dial; we do not copy sing code, the handshake stays in the library) + `protocol/socks/outbound.go` (`lx:begin socks-udp-bind`, one seam in `NewOutbound`, +5 lines) — an unspecified/empty BND.ADDR → the server address from the config with the port from the reply (as Xray, `proxy/socks/client.go:97-100`); port 0 — an error; only `version: 5` | Met: sing itself substitutes the server address for an unspecified BND.ADDR. The behaviour is guarded by `TestLxNewOutboundUDPThroughUnspecifiedBind` | **removed** — 2026-12-14, after the lx.56 release: upstream closed it with the sync of 2026-12-13: sing [`d8ca16fe2`](https://github.com/SagerNet/sing/commit/d8ca16fe28c6f52beed3007e86fa6589af4419f6), bumped by [`4226bb92c`](https://github.com/SagerNet/sing-box/commit/4226bb92c3619ed7b0a877683c01a7a516dfe020) — done differently with the same effect, port 0 is no longer an error ([§6](../../TASKS/085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md#6-closed-upstream)); the seam and the patch file are gone, the behaviour tests stay. Before the removal the fix shipped since `lx.39`; the UDP relay of the server the reporter had selected answers no client, that part of the complaint is server-side |
| [086](../../TASKS/086-UTLS_FORK/HISTORY.md#task-086) | REALITY nodes with `fp=firefox` on Xray ≥ v26.9.8 silently go to the decoy site (`reality verification failed`) even after [083](../../TASKS/083-REALITY_KEY_SHARE/SPEC.md): the hybrid key_share `X25519MLKEM768` existed only in the chrome presets of `metacubex/utls` v1.8.7, `HelloFirefox_Auto` there = Firefox 120 without the hybrid; upstream sing-box sits on the same library; providers hand out `fp=firefox` right in the link (singbox-launcher#124) | Now nothing of ours: `firefox` = Firefox 148 comes from `metacubex/utls`. Was: the fourth fork submodule `submodules/utls` = [Leadaxe/utls-lx](https://github.com/Leadaxe/utls-lx) with two cherry-picks from refraction, `fc716b2` (the `HelloFirefox_148` preset with one X25519 key in both key share entries) and `ddebe39` (reuse through byte markers). The submodule and the `replace` in `go.mod` (`lx:begin utls-firefox148`) stay for the Chrome 155 preset and the release of the handshake state ([SPEC 086 §2](../../TASKS/086-UTLS_FORK/SPEC.md#2-the-utls-fork-now)). Guard `common/tls/utls_firefox148_lx_test.go`: `"firefox"` = Firefox 148; the hybrid before X25519 exactly once; the `AuthKey` contract [083](../../TASKS/083-REALITY_KEY_SHARE/SPEC.md) | Met: `metacubex/utls v1.9.0-alpha.1` carries Firefox 148 with key reuse, and upstream sing-box pins it since `v1.14.5`. The guard stays: on every bump of `metacubex/utls` it checks that the preset still carries the hybrid | **removed** — the cherry-picks left the fork with the move to `v1.9.0-alpha.1` (`v1.14.4-lx.35`); the fix was in releases since `v1.14.1-lx.2`. Stand on the Mac 2026-09-16 (Xray v26.9.9: `fp=firefox` 204, the core before the fix — `reality verification failed`; v26.7.28/v26.7.11 and `chrome` without regression); in the field — the node of the singbox-launcher#124 reporter through the launcher (lx.1 — failed, lx.2 — 204) |
| [087](../../TASKS/086-UTLS_FORK/HISTORY.md#task-087) | REALITY nodes with `fp=safari` on Xray ≥ v26.9.8 silently go to the decoy site (`reality verification failed`) even after [086](../../TASKS/086-UTLS_FORK/SPEC.md): in `metacubex/utls` v1.8.7 `HelloSafari_Auto = HelloSafari_16_0` — it has no hybrid key_share `X25519MLKEM768`; the fingerprint comes from the subscription, the user does not change it | Now nothing of ours: `safari` = Safari 26.3 comes from `metacubex/utls`. Was: a third `cherry-pick -x` from refraction in the same fork submodule, `aa6edf4` (`HelloSafari_Auto = HelloSafari_26_3` + the preset); in the core only the gitlink changed. The guard `common/tls/utls_firefox148_lx_test.go` holds `safari` = Safari 26.3 and the hybrid before X25519 exactly once | Met: `metacubex/utls v1.9.0-alpha.1` carries Safari 26.3, and upstream sing-box pins it since `v1.14.5`. The guard stays, as in the 086 row | **removed** — together with the cherry-picks of the 086 row (`v1.14.4-lx.35`); the fix was in releases since `v1.14.1-lx.3`. Stand on the Mac 2026-09-16 (Xray v26.9.9: `fp=safari` 204 ×3, the lx.2 core — `reality verification failed` ×3; v26.7.28/v26.7.11 — 204, `chrome`/`firefox` without regression) |
| [088](../../TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.md) | REALITY nodes silently ignore `fragment` / `record_fragment`: `RealityClientConfig.ClientHandshake` builds `utls.UClient` on the bare connection, bypassing the `tlsfragment` wrapper of the uTLS client; the split of [060](../../TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) did not reach REALITY either. After [083](../../TASKS/083-REALITY_KEY_SHARE/SPEC.md) the ClientHello = 1720–1885 bytes, two TCP segments — on the LxBox #142 reporter's network it is lost | `common/tls/utls_client.go` (`wrapClientConn`, `// lx: SPEC 088`), `common/tls/reality_client.go` (`prepareClientHello` — a wrapper before `utls.UClient`) | Upstream routes fragmentation through REALITY itself — remove the helper in favor of its form. Check on a merge: `utls.UClient(` in `reality_client.go` receives the result of `wrapClientConn`, not the input `conn`; guard `TestLxRealityClientHelloGoesThroughFragmentConn` | **holding** — guards green, red-check passed, `lx-build` passes (2026-09-17); released in v1.14.1-lx.4; field run by the LxBox #142 reporter 2026-09-18 |
| [089](../../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089) | *(an option, the counterweight of [083](../../TASKS/083-REALITY_KEY_SHARE/SPEC.md))* There is no way to bring back the classical REALITY ClientHello on a single node: [083](../../TASKS/083-REALITY_KEY_SHARE/SPEC.md) removed the upstream filter of `X25519MLKEM768` entirely, while networks where the two-segment hello is lost require a per-node choice; `fp=edge` gives the effect as a side effect | `option/tls.go` (`reality.key_share`), `constant/tls.go`, `common/tls/reality_client.go` (`// lx: SPEC 089`: `classical` = Build → filter → Build, `hybrid` = a share check) | Not a hotfix — nothing to remove. Guard: the filter only under `case C.RealityKeyShareClassical`, an unconditional one will fail `TestLxRealityKeyShareDefaultKeepsHybrid`; if an upstream option of the same meaning appears — move to its name | **holding** — guards green, `lx-build` passes (2026-09-17); released in v1.14.1-lx.4; remainder — wiring in LxBox/the launcher, the stand per [083](../../TASKS/083-REALITY_KEY_SHARE/SPEC.md) §2 |
| [090](../../TASKS/090-REALITY_SHORT_ID_OVERFLOW_PANIC/SPEC.md) | A REALITY `short_id` longer than 16 hex characters brings down the whole process with the panic `index out of range [8] with length 8` instead of a config error — in both the client and the server: `hex.Decode` writes `len(src)/2` bytes into `dst` without checking its capacity, so the write goes out of the `[8]byte` bounds inside `hex.Decode`, and the upstream check `decodedLen > 8` that follows is dead (control never reaches it). The code is upstream's, as old as REALITY (2023-02/03), and is verbatim the same in the current `upstream/stable`. An odd length and non-hex are caught by `hex.Decode` itself with an error — only the length is vulnerable | `common/tls/reality_client.go` + `common/tls/reality_server.go` (`// lx: SPEC 090`) — a `len(short_id) > 16` check before `hex.Decode`, the error text is upstream's (`invalid short_id`, on the server `invalid short_id[<i>]: <value>`); the dead check after decoding is removed | Upstream adds a length check before `hex.Decode` (or switches to `hex.DecodeString` + `len`) in both files. The files are upstream's and are touched actively (kTLS/ECH/key_share) — check the marker `// lx: SPEC 090` on every merge, a conflicting rewrite of the block will silently remove the patch | **holding** — red/green units in `common/tls/reality_client_lx_test.go` (`TestLxRealityShortIDTooLongRejected`, `TestLxRealityServerShortIDTooLongRejected`): before the fix both brought down the test process with a panic in `hex.Decode`, after — 18 hex → `invalid short_id`, 16 hex/empty → ok, `"abc"`/`"zz"` → `decode short_id`. Found by the DRIFT inventory of the LxBox contract on the pin `v1.14.1-lx.4`; the apps (LxBox §343, the launcher) discard such a value themselves, so their users were not hit |
| [091](../../TASKS/091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.md) (§1) | A `tuic.udp_relay_mode` with a typo silently means `native`: the upstream `switch` has no `default` branch, so `"qiuc"`, `"Native"`, `"udp"` and any other value pass as the documented default, and a user who misspelled `quic` gets the wrong UDP relay mode and no signal about it. The neighbouring option `congestion_control` with a typo gives the error `unknown congestion control algorithm: <value>` (from `sing-quic`) — the behaviour diverges inside one outbound. The upstream documentation knows exactly two values. The code is upstream's, the `switch` without `default` has been there since the tuic outbound appeared | `protocol/tuic/outbound.go` (`// lx: SPEC 091`) — a `default` branch with `unknown udp_relay_mode: <value> (expected native or quic)`; `""` is still `native`, the conflict check with `udp_over_stream` stays above | Upstream adds a `default` to the `switch` (or value validation in `option`). The file is upstream's — check the marker `// lx: SPEC 091` on every merge: a conflicting rewrite of the block will silently bring the quiet default back | **holding** — units `protocol/tuic/udp_relay_mode_lx_test.go` (`TestLxTUICUnknownUDPRelayModeRejected`, `TestLxTUICKnownUDPRelayModesAccepted`, `TestLxTUICUDPOverStreamConflictStillWinsOverTypo`), red-check passed — before the fix `"qiuc"` was constructed without an error. Found by the DRIFT inventory of the launcher contract (DRIFT 131 §8.3) |
| [092](../../TASKS/092-INIT_ERROR_NAMES_TAG/SPEC.md) | A `box.New` refusal on a config names the element only by index: `initialize outbound[0]: invalid short_id`. The consuming apps (LxBox §455, the launcher, `lxd apply`) show the core's text verbatim, and the user has a hundred nodes in a subscription, identified by tags, not numbers — by index they cannot find which node to fix. Meanwhile the type and tag in each of the six initialization loops are already computed nearby, for the logger name (`outbound/vless[proxy-de-1]`), but the error does not use them. The code is upstream's, the error form has not changed since the managers appeared | `box.go` (`// lx: SPEC 092`, six lines) — the tail ` <type>[<tag>]` before the colon in all six indexed loops (DNS server, endpoint, inbound, service, outbound, certificate provider): `E.Cause(err, "initialize outbound[", i, "] ", outboundOptions.Type, "[", tag, "]")`. The upstream prefix `initialize <kind>[<i>]` is kept verbatim — existing parsers may match on it; errors inside constructors are untouched | Upstream includes the type and/or tag in the `box.New` initialization error text (in any form — a tail, a prefix, a struct field). The file is upstream's and carries the seams of other SPECs — check the marker `// lx: SPEC 092` on every merge: a conflicting rewrite of the loop will silently bring back the bare index | **holding** — guard `lx-test/initerr/init_error_names_tag_lx_test.go` (`with_utls`): outbound `vless` with a tag → `initialize outbound[0] vless[proxy-de-1]: `, without a tag → `outbound[0] vless[0]`, inbound `mixed` → `initialize inbound[0] mixed[in-local]: `; red-check passed — before the fix all three gave the bare index. A wish from LxBox of 2026-09-18 after accepting lx.5 |
| [093](../../TASKS/093-GRPC_SERVICE_NAME_CUSTOM_PATH/SPEC.md) | The gRPC transport cannot do a multi-segment path: `service_name: "a/b"` goes on the wire as `/a%2Fb/Tun`, and an Xray server whose `serviceName` is given in the absolute-path form (`"/a/b/Tun"` — the documented Xray convention, the path comparison is strict) answers `v2ray-grpc: unexpected status: 404 Not Found`. The form `/a/b/Tun` did not exist for us: the leading `/` was escaped together with the whole name. A launcher request #130 (2026-09-18), the same class of complaints was handled on 2026-09-03 | `transport/v2raygrpclite/client.go` + `transport/v2raygrpclite/server.go` + `transport/v2raygrpc/custom_name.go` (`// lx: SPEC 093`) — the path and the stream name are taken from the fork-native helper `common/grpcname` (a verbatim port of Xray's `getServiceName`/`getTunStreamName`): a leading `/` = custom path (per-segment `PathEscape`, the last segment = the stream name, the tail `\|…` dropped), without a leading `/` — byte for byte the old behaviour. No options were added, no validation — the form is set by the content of `service_name`, as in Xray | Upstream accepts the custom path convention (or an equivalent — any way to set a multi-segment path) in `v2raygrpclite`. The files are upstream's — check the marker `// lx: SPEC 093` on every merge: a conflicting rewrite of the path line will silently bring back `%2F` and 404 against Xray. The helper `common/grpcname` is a fork-native package, not subject to removal (after the patch is removed it will simply stay unused) | **holding** — guards `transport/v2raygrpclite/service_name_lx_test.go` (an h2 stand "lite client → lite server" on loopback + the path on the wire), `common/grpcname/grpcname_test.go` (a table unit over all of §1.1) and `transport/v2raygrpc/custom_name_lx_test.go`; red-check passed — before the fix `/a/b/Tun` gave "bad path". Not run against a live Xray (checked against the Xray/grpc-go sources, SPEC §1.0); released in `v1.14.1-lx.8`, no complaints — closed by the owner 2026-09-24 |
| [060](../../TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) | A TLS outbound (VLESS/trojan/vmess/anytls/shadowtls/http/masque h2) through `detour` silently does not come up on some relays: `tls handshake: EOF` after 12–17 s or a foreign key. The relay (Xray `sniffing.destOverride` without `routeOnly`) reads the SNI from the ClientHello and routes the connection by that name; a ClientHello cut into TLS records is not parsed by the sniffer. The cause is outside the core — the setup of someone else's relay; the route action `tls_fragment` does not reach the inner dial | Was: `common/tls/client.go` — `record_fragment` enabled by default when `DialedThroughDetour`. The protection is now a separate feature, enabled explicitly by the root block `lx.sniff_guard` ([019-SNIFF_GUARD](../019-SNIFF_GUARD/FEATURE.md)); without the block the handshake is the same as upstream's | Met: the default is gone together with the implementation of 019-SNIFF_GUARD | **removed** — in `v1.14.4-lx.34`, the task moved to the feature 019-SNIFF_GUARD; the earlier mechanism is in the [HISTORY](../../TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) of the task |
| [064](../../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) | `interrupt_exist_connections` of `selector` is dead for user traffic: switching a node inside the group does not break active connections, the old node lives until its timeout, only Stop/Start helps. `urltest` does not have the bug. The defect is upstream's and as old as the feature itself (`c320be75a`, 2023-09-15, v1.10.0); filed twice in upstream (issues #4281, #2625), the fix PR #4285 stalled with a bloated diff | Was: `protocol/group/selector.go` — a wrapper of the inbound conn in `interruptGroup` (`NewConn`/`NewSingPacketConn`, the approach of PR #4285) and a port of `SingPacketConn` in `common/interrupt`. No code of ours is left | Met: upstream `03335338a` (v1.14.4) removed `Selector.NewConnection`/`NewPacketConnection`, the router expands groups and attaches the connection through `AttachConnection` | **removed** — the insertion went away with the v1.14.4 sync, `SingPacketConn` deleted 2026-11-12; guard `interrupt_selector_lx_test.go` |
| [069](../../TASKS/069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.md) | Windows: the default adapter is outside the v6 stack (the "IP version 6" checkbox cleared — a typical corporate/"optimized" machine) → `IPV6_UNICAST_IF` gives WSAEINVAL on every bind, `Open` closes the already opened v4 socket, `BindUpdate` has by then closed the old bind — a device without sockets, all WG/AWG endpoints dead from the start ("address family not supported by protocol"); the [SPEC 041](../../TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) rebinds hit the same wall | 1.15: the option `AllowPartial` of the fork `submodules/sing-wireguard` (`udp/transport.go`), set on Windows in `transport/wireguard/link_lx.go`; 1.14: the fork `submodules/wireguard-go` (`conn/bind_std.go`) | Upstream makes `ListenPair` of `sing-wireguard/udp` survive a failure of one family wider than `EAFNOSUPPORT`; watch it on every bump | **holding** — units green (darwin `-race`), windows cross-build/vet clean; not run on the reporter's machine, in the field since `lx.27-rc.1` without complaints — closed by the owner 2026-09-24; sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166): upstream `afd160a` closed the port overwrite, our substitution is removed; the Windows predicate and the nil guard are held. On 1.15 the option has no test of its own |
| [072](../../TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md) (absorbed [070](../../TASKS/070-WG_START_CLOSE_RACE_CRASH/SPEC.md) and [071](../../TASKS/071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md)) | A family of field failures in the WG endpoint lifecycle, three dumps: (1) a stop during a long start brought down the process with SIGSEGV (`CloseService` concurrent with `Box.Start`, nil tun device); (2) a half-dead detour node (VLESS+XHTTP) froze the process's network machinery for tens of minutes — a dial without a deadline in an unread upload pipe under `connAccess`, pause callbacks under a `sing` lock; (3) on rc.2 with both fixes — a 38-minute freeze again: the raise error branches closed `created` (the [050](../../TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) watchdog was released) without breaking the pipe, and the 15 s dial deadline, riding on the request ctx, tore live detour conns (a reconnect cycle that multiplied entries into the hole); only a force-stop heals it | `protocol/wireguard/endpoint_start_lx.go` (SPEC 070: `Start` under `resumeMu` + a `closing` gate), `transport/wireguard/link_detour_lx.go` (SPEC 071: a `C.TCPTimeout` deadline on the dial; on 1.14 `client_bind.go`), `transport/v2rayxhttp/conn.go` (`// lx: SPEC 072`: `fail()` tears the upload pipe on a raise failure; conn-scoped request ctx; a per-post packet-up budget; `Close` tears a pending RoundTrip) | Mechanism 1: nobody can call `Box.Close` during `Box.Start` any more. Met in the daemon by upstream `cfddedb3d` (2026-08-30, in `upstream/stable`: `CloseService` cancels the start and waits for it under `lifecycleAccess`), but a program that embeds the core through `box.New` can still do it, so the gate is held. The other way to remove it: our nil-ing of the tun device in `endpoint_close_lx.go` ([020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)) goes, the crash comes from it. The `closing` flag stays in either case: [030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md) and [097](../../TASKS/097-LAZY_WG_DEVICE_BUILD/SPEC.md) need it. Mechanism 2: upstream limits the dial in `connect()`. Mechanisms 3–4 — a permanent contract of the fork-native package `v2rayxhttp`, no removal (the invariants are covered by `raise_failure_test.go`) | **holding** — red/green units of all four mechanisms + `-race` suites green; not run on the dump's profile, in the field since `lx.27-rc.4` without complaints — closed by the owner 2026-09-24; 3 more upstream races without crashes live in the start/close window (see [SPEC 072](../../TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md)). Removed, upstream does it itself: the CAS in `Box.Close` (`Scope.Close`) and the async pause dispatch (`cc022098f`) |
| [111](../../TASKS/111-TAILSCALE_CONTROL_NOISE_443/SPEC.md) | A Tailscale node behind DPI is without contact with the coordinator for ~15 min after every start (console: offline; the exit node lives on the old map through DERP): the channel to port 80 freezes after `Upgrade`, tailscale sends requests into the same dead socket and switches to 443 only when the OS closes the socket | 1.15: none; 1.14: `protocol/tailscale/control_https_lx.go`, `TS_FORCE_NOISE_443=true` if not set explicitly | tailscale breaks the connection on a long-poll timeout, or switches to 443 itself, or sing-box provides a coordinator transport option (check on a `sagernet/tailscale` bump) | 1.15: **removed** 2026-12-24 together with the official client; its replacement `sing-tailscale` reads no `TS_*` variables. 1.14: **holding** — the unit is green; not run on a router |
| [113](../../TASKS/113-TAILSCALE_ALWAYS_DERP_REBIND_LEAK/SPEC.md) | `TS_DEBUG_ALWAYS_USE_DERP=true` + any magicsock `Rebind()`: the previous stub socket is not closed, the wireguard-go receive goroutine hangs, `device.Close()` waits for it forever — lxd Stop/Apply do not return | — (no code; it would need a fork of `sagernet/tailscale` or an lx option `force_derp` in the endpoint) | tailscale upstream closes the previous pconn in the `debugAlwaysDERP()` branch of `bindSocket` (check on a `sagernet/tailscale` bump) | **not planned** — do not use the variable on stands with a regular Stop/Apply. On 1.15 there is nothing to use it on: `sing-tailscale` does not read the variable |
| [130](../../TASKS/130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC/SPEC.md) | Windows 7: the core since lx.14 does not start — `watch registry key …Tcpip\Parameters\Interfaces: The parameter is incorrect` ([issue #38](https://github.com/Leadaxe/sing-box-lx/issues/38)): the upstream DNS watcher of sing-tun `bca4bf0` registers `RegNotifyChangeKeyValue` with `REG_NOTIFY_THREAD_AGNOSTIC` (Win8+) | Was: fork `submodules/sing-tun` (`monitor_windows.go`: a fallback without the flag + registration on a pinned thread, `// lx: SPEC 130`) | Upstream sing-tun stops requiring the flag or sing-box builds drop Win7 | **removed** — by sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26, the owner's decision): upstream sing-tun `0f4b046` deleted the registry watcher, the fork's `monitor_windows.go` equals the upstream one, nothing to patch |
| [136](../../TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md) | `Box.Start` takes 10–16 s at the `Started` stage ([issue #49](https://github.com/Leadaxe/sing-box-lx/issues/49)): the upstream `ReferenceManager.Start` synchronously calls `update()` → `SetKeepIdleConnections(false)` on an unused mux outbound → sing-mux `Client.CloseIdleConnections` → `c.access.Lock()`, and the lock is held by a URL test from `PostStart` — `Client.offer` does not release `access` for the whole `offerNew()` (a network dial); the core start waits for someone else's handshake | `route/reference.go` (`// lx: SPEC 136`: the first `update()` in a goroutine before `loop()`, `update` stays single-threaded) | Upstream stops calling `update()` on the start path or sing-mux stops holding `access` over `offerNew()` | **holding** — a red/green unit + `-race`; not run on the reporter's device |
| [139](../../TASKS/139-CONNECTION_TEST/SPEC.md) | A data race on the `selectedOutboundTCP/UDP` of a urltest group: `performSelectionUpdate` writes under `updateAccess`, while `Select`/`Now`/`References` read without a lock (upstream); after [SPEC 136](../../TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md) the first `update()` runs in a goroutine, and `References` hits the race at start — the [SPEC 139](../../TASKS/139-CONNECTION_TEST/SPEC.md) stand under `-race` is red on criterion 9 | Was: `protocol/group/urltest.go` (`// lx: SPEC 139`: the fields are read through `selectedLx()`, written through `setSelected*Lx()` under a separate `selectedAccess sync.RWMutex` — readers do not wait for a probe under `updateAccess`), helpers in `urltest_selected_lx.go` | Upstream protects the `selectedOutbound*` reads with a lock or an atomic | **removed** — by sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26): upstream `37fffa325` made `selectedOutboundTCP/UDP` atomics, `selectedAccess` deleted, `selectedLx`/`setSelected*Lx` are wrappers over `Load`/`Store` |
| [147](../../TASKS/147-CACHEFILE_RELEASE_TAKEOVER/SPEC.md) | A start after a hung stop fails with `initialize cache-file: timeout` ([issue #61](https://github.com/Leadaxe/sing-box-lx/issues/61)): the upstream `cachefile` holds `cache.db` until the last step of `Scope.Close` (the first internal service — closed last), bbolt holds a `flock` on its own open file description, and a second `Open` in the same process conflicts; a hung Box of the same process (LxBox, a consequence of [146](../../TASKS/146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md)) holds the file forever, the new one waits 10 s and fails, self-repair does not cure the lock | `experimental/cachefile/release_lx.go` (new: an idempotent `Release()`, a process registry by path, interception before `bbolt.Open`, seeding of the FakeIP metadata), `// lx: SPEC 147` insertions in `cache.go` (`releaseState`, `scope.Add(c.Release)`, a `released` flag in `view`/`batch`/`update`/`resetDB`) and `fakeip.go` (`FakeIPMetadata`/`FakeIPReset`); `box.go` untouched | Upstream stops holding `cache.db` until the end of `Scope.Close` (releases the file before the components or gives cachefile its own takeover) or gives `bbolt.Open` a path without waiting on a lock from the same process; on a merge a conflict in cachefile `Start`/`start` — check against SPEC §2 | **holding** — five units under `-race`, the package is in lx-ci; not run on a device; sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166): the FakeIP half (flushing and seeding of the metadata) is removed — upstream `e13e6ce67` writes the metadata synchronously and does not erase it on read; the `cache.db` takeover is held |
| [150](../../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) | `hysteria2`/`tuic` through a streaming `detour` (vless UDP/XUDP over ws, gRPC, XHTTP): quic-go reads a datagram into a 1452-byte buffer and closes the transport on any read error other than a temporary one and `EMSGSIZE`; a kernel socket silently truncates a longer datagram, while the sing readers (`vless.PacketConn.Read`, `XUDPConn.ReadPacket`) return `io.ErrShortBuffer` — a server PMTUD probe or a datagram with an obfuscation header beyond 1452 kills the session. The same defect in our `masque` h3 was measured on a stand 2026-11-01 (twelve WARP probes of 1453–1462 bytes); for hysteria2/tuic derived from the code, there was no live server behind a relay | `protocol/hysteria2/outbound.go`, `protocol/tuic/outbound.go` — one line each `Dialer: lxdatagram.Dialer(outboundDialer, logger)` (`// lx: SPEC 150`); the logic is in `common/lxdatagram` (a kernel socket passes through untouched, a streaming conn is read into a 65535 buffer and truncated to the caller's buffer) | Upstream (sing-quic or quic-go) starts surviving `io.ErrShortBuffer` on a detour conn — either `qtls.Dial`/`CreateTransport` wrap the conn themselves, or `Transport.listen` stops closing on it; on a merge check the marker in both `outbound.go` and the read in `basicConnectedConn.ReadFrom` | **holding** — units `common/lxdatagram`, red/green on the `masque` path; `protocol/hysteria2` and `protocol/tuic` added to lx-ci; not run against a live hysteria2/tuic server behind a relay |
| [152](../../TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.md) | A tunnel (`masque`, `trusttunnel`, `hysteria2`, `tuic`) with a `detour` to a selector stays on the old node after the selection changes, while the session is alive: the session's underlay is dialed in the context of the first user connection, the router marked it external, and a selector without `interrupt_exist_connections` does not break it. Upstream closed this for mux/anytls/ssh/snell (`ContextForMultiplexSession`), for hysteria2/tuic — not; our masque/trusttunnel repeated the pattern. WG/AWG are not affected (the bind dials from its own context) | `common/dialer/session_lx.go` (`NewSessionDialerLx`), a wrapper inside `lxdatagram.Dialer` (the hysteria2/tuic seam is the [SPEC 150](../../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) line, no new edits in upstream files), the constructors of `protocol/masque` and `protocol/trusttunnel` | Upstream applies `ContextForMultiplexSession` to the hysteria2/tuic underlay — remove the seam in `lxdatagram.Dialer`; masque/trusttunnel — our code, stays | **holding** — units `common/dialer`, `common/lxdatagram`; a live stand for a node change was not run |
| [157](../../TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.md) | A `tcp` DNS server with a `detour` through a proxy loses queries in bursts — in the log series of `dns: short read` up to 190 per second ([issue #77](https://github.com/Leadaxe/sing-box-lx/issues/77)): streaming DNS is written into one connection from many goroutines without a lock on both sides of the tunnel, and the VLESS / sing-mux proxy connections (and shadowsocks on the client) write the protocol header in the first `Write` under a bare `bool`. The client (`queryMultiplexer.exchangeAsync`) sends the request header twice — the stream breaks silently (`EOF`); the server (`HandleStreamDNSRequest`, replies from `go writeStreamResponse`) sends the reply header twice — the client reads length 0, which is the `short read` | Was: `dns/transport/multiplexer.go` (`// lx: SPEC 157`: `writeAccess` in `multiplexConn`, `options.write` under it); `protocol/dns/stream_write_lock_lx.go` (new: `serialWriteConn`), a wrapper before the loop in `route/dns.go`, `protocol/dns/outbound.go`, `service/resolved/service.go` (`// lx: SPEC 157`) | Client: upstream serializes the write in `queryMultiplexer` itself or stops writing into one connection from several goroutines. Server: upstream serializes the reply write in `HandleStreamDNSRequest` or sing-vmess / sing-mux make the first `Write` thread-safe. Guards — `multiplexer_write_lock_lx_test.go`, `handle_write_lock_lx_test.go` (through a real `Outbound.NewConnection`), `route/dns_stream_write_lock_lx_test.go`, `service/resolved/stream_write_lock_lx_test.go` | **removed** — by sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26): upstream `3d071e6e4` serializes the write both in the multiplexer and in the streaming DNS replies; `stream_write_lock_lx.go` deleted, four files equal the upstream ones, the [157](../../TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.md) guards are kept and pass on the upstream code |
| [158](../../TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.md) | A WG/AWG tunnel under load inflates the process memory by tens and hundreds of MB: the upstream `wireguard-go` reads a datagram and a packet from the TUN into a 64 KB buffer, and this buffer travels with the packet through the encryption or decryption queue and the peer queue; a 1.4 KB packet in the queue holds 64 KB, a thousand packets — 64 MB in each direction. Visible when the channel is faster than the CPU (routers, phones); the KeenProxy report — ~300 MB on a Keenetic at 300–400 Mbit/s ([wireguard-go-awg2-lx#5](https://github.com/Leadaxe/wireguard-go-awg2-lx/pull/5)). NanoPi: a queue of ~1000 packets — 66 MB on receive (117–130 MB on kernel sockets) and 64 MB on send | fork `submodules/wireguard-go` (`f1e73df`, [PR #6](https://github.com/Leadaxe/wireguard-go-awg2-lx/pull/6)): a new `device/lx_packet_sized.go` + marked insertions in `receive.go`, `send.go`, `pools.go`, `device.go` (+43 −13). On receive the message is copied into a 2 KB buffer on read, the slot stays with the receive routine; on send the TUN read buffer is taken by MTU. In the core — `transport/wireguard/port_merge_lx.go`: the `MergesWrites` method of the device wrapper, so a TUN with coalescing gets full buffers | Upstream (`WireGuard/wireguard-go` or `sagernet/wireguard-go`) stops carrying a `MaxMessageSize` buffer with a packet in queues — its own size-based allocation appears in `RoutineReceiveIncoming` and `RoutineReadFromTUN`; check on every upstream merge into the fork | 1.15: **removed** 2026-12-24, `sing-wireguard` allocates by the size of the packet and `lx.wg.buffers` does nothing. 1.14: **holding** — in releases since `lx.36`. After the fix the queue costs 4 and 2 MB; the peak RSS between two instances of the core on a NanoPi is lower by 30–45 MB at the same speed; `-race` on darwin, the full `device`/`conn` suite on linux/arm64, a live run of the release candidate (10 start/stop cycles, SOCKS and TUN). On Linux with GSO on the TUN input the receive stays in slots (coalescing protection). Not checked: an Android device, a live channel |
| [160](../../TASKS/160-WG_DIRECT_SEND_COST/SPEC.md) | The upload of a WG/AWG tunnel without `detour` is 22 % slower and 29 % more expensive in CPU per byte than the same tunnel through `detour` → `direct` (NanoPi: 120 vs 154 Mbit/s). The socket layer of the upstream `wireguard-go` after every send and every read zeroes all 128 prepared messages, although the tunnel stack hands over one packet at a time: 7 % of the node's CPU. Also: a send retry after the system refused UDP GSO sent the first datagram with a tail of coalesced segments ([issue #81](https://github.com/Leadaxe/sing-box-lx/issues/81)) | fork `submodules/wireguard-go` (`34269a2`, [PR #7](https://github.com/Leadaxe/wireguard-go-awg2-lx/pull/7)): a new `conn/lx_messages.go` + three marked insertions in `conn/bind_std.go` — the cleanup goes up to the first untouched message, a read without kernel coalescing — only into messages with a buffer, on a retry the message's buffer list is replaced. The second cause of the break, an unconnected socket, is handled by the optional key `lx.wg.connected_socket` of the same task (`012c2e9`) — that is our setting, not a fix | Upstream (`sagernet/wireguard-go`) stops zeroing the whole stock on return — or the socket layer is replaced by another; check on every upstream merge into the fork | 1.15: **removed** 2026-12-24, the send path is that of `sing-wireguard`; the key `lx.wg.connected_socket` stays. 1.14: **holding** — in releases since `lx.36`. The finished build on a NanoPi against the previous one: download 103.1 → 118.9 Mbit/s, upload 127.0 → 140.0, client CPU per byte −13 % and −8 %; the full `conn`/`device` suite on linux/arm64. Not checked: a physical network card, a live tunnel on Windows and macOS |
| [161](../../TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) | The HTTP outbound holds goroutines and sockets without limit if the proxy accepted TCP and CONNECT and went silent ([issue #74](https://github.com/Leadaxe/sing-box-lx/issues/74)): `ConnectionManager.NewConnection` dials without a deadline, and the HTTP client from `sing` aborts waiting for the reply only on context cancellation — closing the client connection does not reach it. Stand on lx.33: 768 attempts → 780 goroutines and 1546 fds, not released after the proxy recovers | On the 1.15 line `transport/http/handshake_lx.go` (`handshakeContextLx`, a context limit of 15 s) + four marked places in `transport/http/client_h2.go`, `tunnel_client.go` and `client_h3.go` (`// lx: SPEC 161`); on the 1.14 line `protocol/http/handshake_lx.go` (a dialer wrapper puts a watchdog after the underlying dial, 15 s) + two marked places in `protocol/http/outbound.go` | Upstream or `sagernet/sing` limits the CONNECT exchange itself — closing the socket on failure and not touching the lifetime of a successful tunnel; on a merge check `Client.DialContext` in `sing/protocol/http` and both markers, before removal run `handshake_lx_test.go` (the 1.14 line; for 1.15 see the status) | **holding** — in releases since `lx.36` and `v1.15.0-lx.1-rc.2`. Sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) removed the patch: `sing` `963f5b53e` bounded CONNECT itself. Sync [171](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171) (2026-12-01) brought it back: upstream v1.14.7 (`67e6c92cd`) removed `HandshakeTimeout`; in releases again since `lx.44`. Guards — `TestLxHTTPConnectOutage` and `TestLxHTTPConnectWatchdogRace` on the 1.14 line. On the 1.15 line the form is different: the HTTP outbound there is on the upstream `transport/http`, a wrapper over the `sing` client does not apply; upstream in `1.15.0-alpha.18` removed its own limits on the CONNECT exchange, instead there is the seam `handshakeContextLx` (`transport/http/handshake_lx.go`, `C.TCPTimeout`) in four marked places — `connectAndClose` and `roundTripHTTP2` in `client_h2.go`, `openTunnelHTTP1AndClose` in `tunnel_client.go`, the HTTP/3 CONNECT in `client_h3.go`; guards — `TestLXConnectHandshakeBounded` and `TestLXConnectHandshakeBoundLeavesTunnel` (CONNECT over HTTP/1), the same with the suffixes `HTTP2` and `HTTP3`. Remove when upstream brings the limit back itself |
| [161](../../TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md#handshakes-of-other-proxy-nodes) (extension) | `socks`, `httpupgrade` (VLESS/VMess/Trojan) and `shadowtls` v3 on standard TLS hold the connection open without limit if the node's server accepted TCP and went silent: the SOCKS handshake and the ShadowTLS TLS wait on a context without a deadline, the upgrade exchange runs with no deadline and no context at all; the client leaving does not cancel the dial. On the [SPEC 138](../../TASKS/019-URLTEST/HISTORY.md#task-138) stand — a socks server under `kill -STOP` | SOCKS: `common/lxhandshake/` (a context limit after the TCP dial and a watchdog on the connection, 15 s) and the seams `// lx: SPEC 161` in `protocol/socks/outbound.go` — a dialer wrapper and blocks in `DialContext`/`ListenPacket`. `httpupgrade` and `shadowtls` v3 — was: a block in `transport/v2rayhttpupgrade/client.go` and `protocol/shadowtls/handshake_lx.go`; upstream bounds them, no seams of ours are left | SOCKS: the `sing` client limits the handshake by time itself; on a merge check the markers, before removal run `protocol/socks/handshake_timeout_lx_test.go`. For `httpupgrade` and `shadowtls` — met | **partly removed** — we hold only SOCKS, in releases since `lx.44` and `v1.15.0-lx.1-rc.2`. Sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) removed all three places: upstream limited them itself (`8a1ddcebd` SOCKS, `27c872d81` httpupgrade, `c7f675a68` ShadowTLS). Sync [171](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171) (2026-12-01) brought SOCKS back: upstream v1.14.7 (`67e6c92cd`) removed `SetHandshakeTimeout`. The httpupgrade test guards the upstream mechanism |
| [162](../../TASKS/162-HTTP_FORWARD_CLIENT_GONE/SPEC.md) | Proxy mode (`http`, `mixed`): a plain `http://` request to a silent site holds the connection through the node without limit even though the client has already left — while the proxy waits for the reply, nobody reads the client's socket ([issue #84](https://github.com/Leadaxe/sing-box-lx/issues/84)). CONNECT, SOCKS, TUN, HTTP/2 and HTTP/3 are not affected | the 1.15 line: `transport/http/forward_watch_lx.go` + `// lx: SPEC 162` insertions in `transport/http/forward.go` and `server_h2.go`; on 1.14 there is no patch | Upstream itself starts watching the client while waiting for the reply in the HTTP/1.x `serveForward` (as it does for HTTP/2 through the request context); on a merge check `forward.go` | **holding** — the 1.15 line only, released since `v1.15.0-lx.1-rc.2`; the package tests on loopback pass under `-race`, red without the patch; the stand of the task has not been run. HTTP/2 and HTTP/3 are as in upstream. On 1.14 we do not fix — the owner's decision 2026-11-25 |
| [163](../../TASKS/163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.md) | A node with `tls.fragment`: if the server accepts TCP but does not acknowledge the data, the handshake hangs until the box is closed ([issue #85](https://github.com/Leadaxe/sing-box-lx/issues/85)). The ACK wait between ClientHello pieces listens only to the TLS config context, and closing the connection on the handshake timeout waits until the wait loop releases the descriptor | `common/tlsfragment/conn_lx.go` (`Close` aborts the wait before closing the socket, 10 s budget for the first write) + a field and a call in `common/tlsfragment/conn.go` (`// lx: SPEC 163`) | Upstream starts interrupting the ACK wait on the handshake context or on connection close; on merge check `conn.go` and `wait_*.go`, before removal run `conn_ackwait*_lx_test.go` | **holding** — red/green test on darwin under `-race`; Linux not checked on a stand, tests do not run in lx-ci (no macOS job) |
| [170](../../TASKS/170-STUN_NAT_TYPE_RTO_CAP/SPEC.md) | NAT type detection in the STUN test through a cold node waits longer than the client timeout: the retransmit interval is `3 × the delay of the first request` with no upper bound, and the first request includes the proxy handshake; two silent filtering steps cost `14·RTO`, 33 s at a 0.8 s delay | RTO is capped at 1 s and recomputed from the smallest delay after the mapping check; retransmits are not cut. Code: `common/stun/rto_lx.go` + `// lx: SPEC 170` insertions in `common/stun/stun.go` | upstream caps RTO or starts computing it without the handshake | **holding** — loopback test, not run with a live server through a node; shipped in `v1.14.6-lx.43` and `v1.15.0-lx.1-rc.2` |
| [173](../../TASKS/173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md) | Linux with `auto_redirect`: after sing-box stops, `rp_filter` stays 0 on all interfaces, `all` and `default` until reboot — address spoofing protection is off | Non-zero values are remembered before zeroing and restored when the last auto-redirect closes, if the key is still 0; a change, a restore and "nothing to remember" are written to the log; forwarding and `accept_ra` are as in upstream. Code: fork `submodules/sing-tun` (`redirect_rpfilter_linux.go` + `// lx:` insertions in `redirect_linux.go`) | upstream starts restoring `rp_filter` when auto-redirect closes or stops zeroing it | **holding** — netns stand on an ubuntu runner: lx.45 leaves 0, with the fix the original values |
| [175](../../TASKS/175-TAILSCALE_STATE_RECOVERY/SPEC.md) | A Tailscale endpoint with a corrupted `tailscaled.state` (truncated, garbage, `null`) does not let the whole box start: tsnet cannot parse the file, `Start` returns a `json.Unmarshal` error, and the core stops everything. Any other start error of a tailscale endpoint takes the whole box down in the same way | A state file that does not parse is renamed to `tailscaled.state.corrupt-<unix>` and the node starts without a registration; on 1.15 a state sealed with a TPM by the official client is set aside too; any other start error takes down only this endpoint. Code: `protocol/tailscale/start_failure_lx.go`; insertions in `endpoint.go`, `status.go`, `ping.go`, `certificate_provider.go` | Upstream starts surviving a broken state and the failure of a single endpoint on its own | **holding** — since lx.50 and v1.15.0-lx.1-rc.2 |
| [177](../../TASKS/177-DNS_UDP_QUERY_RETRANSMIT/SPEC.md) | DNS server of type `udp`: one lost datagram hangs the query for the whole 10 s timeout. The transport writes the query once, and the client's repeated question waits behind the first exchange and never reaches the server | An unanswered query is repeated after 1, 2 and 4 s over the same connection, the first answer wins ([algorithm](../../TASKS/177-DNS_UDP_QUERY_RETRANSMIT/ALGORITHM.md)); `tcp`, `tls`, `https`, `h3`, `quic` are not affected. Code: `dns/transport/udp_retransmit_lx.go` + two `// lx: SPEC 177` insertions in `dns/transport/udp.go` | Upstream starts repeating an unanswered UDP query on its own | **holding** — since lx.51 and v1.15.0-lx.1-rc.2; rule tests under `-race`, the package is in lx-ci; NanoPi stand 2026-12-08: without the fix the first query after start hangs for 10 s, with the fix it is answered in 1 s, six starts out of six |
| [178](../../TASKS/178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md) | A config apply with a `tailscale` endpoint never returns: the close of the endpoint hangs in `netstack.Impl.Close` of tailscale v1.102.1, which cancels the only reader of the 512-packet outbound queue and then has gVisor `Stack.Close` write one RST per TCP endpoint into it with a blocking send; the queue is closed only later, in `Stack.Wait`, so the RST that does not fit waits forever | Was: `protocol/tailscale/close_netstack_lx.go` (new: remove the NIC of the netstack before `tsnet.Server.Close`), one `// lx: SPEC 178` line in `endpoint.go` (`postStart`, `scope.Add`) | The 1.15 line (its tailscale has no gVisor netstack) or tailscale closes the queue before the aborts in `Impl.Close`; check on every bump of `github.com/sagernet/tailscale` | **removed** — 2026-12-14, after the lx.56 release: upstream closed it with the sync of 2026-12-13: the backport of Tailscale's own fix into SagerNet/tailscale [`c303525bc`](https://github.com/SagerNet/tailscale/commit/c303525bc0f0370c516f81c34621eeca21a5db49), bumped by [`e57ec9b9f`](https://github.com/SagerNet/sing-box/commit/e57ec9b9f36b31161930024a8216678fe7c89341) — done differently, source named and not us ([§7](../../TASKS/178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md#7-closed-upstream)); the seam and the patch file are gone, the behaviour tests stay. On the 1.15 line the patch was never ported, and the netstack that hung is gone. |
| [179](../../TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.md) | *(behavior change without an option, owner's decision 2026-12-10)* UDP sessions from the tailnet never close: the UDP handler of the `tailscale` endpoint (`GetUDPHandlerForFlow` in `postStart`) hands flows to the router without a timeout, `route/conn.go` sets an idle timer only for a rule timeout or a known protocol, and `udp_timeout` of the endpoint is used nowhere; a router held 1097 sessions after 4 days | Was: `protocol/tailscale/inbound_udp_timeout_lx.go` (new: `canceler.NewPacketConn` with `udp_timeout` on the connection from netstack, not in `metadata.UDPTimeout`), one `// lx: SPEC 179` line in `endpoint.go` (the UDP handler) | Upstream applies `udp_timeout` to the flows of this handler itself; check on every merge of `upstream/stable` | **removed** — 2026-12-14, after the lx.56 release: upstream closed it with the sync of 2026-12-13: [`dcd228151`](https://github.com/SagerNet/sing-box/commit/dcd22815181454fdc9d68a64b931a70321782207), rewritten on 2026-12-15 by [`810351fd0`](https://github.com/SagerNet/sing-box/commit/810351fd0367971bf7dbd90772ca860b32952d7e) into the same step as ours, source not known; on `lx-1.15` removed by [`3c376d02f`](https://github.com/Leadaxe/sing-box-lx/commit/3c376d02f77ef06a9ed3ffd95178241b5474cf03) ([§7](../../TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.md#7-closed-upstream)); the seam and the patch file are gone, the behaviour tests stay. On the 1.15 line removed 2026-12-19 with the sync to `cabe4b238`: upstream wraps the tailnet UDP flow in `canceler.NewPacketConn` with `udp_timeout` itself; the behaviour tests stay green. |
| [184](../../TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.md) | Every core start in the same process (Android: a command server per start, latency checks with the VPN off, quick Stop/Start, watchdog restarts) keeps the previous instance alive, 9–10 MB with ~1000 nodes: the std logger is never restored on close, the report recorders of a new server capture the previous instance's logger, and objects handed to the platform reach the instance | Objects handed to the Android or Apple app (interface listener, tun options, DNS query context, network manager) no longer reach the stopped instance. Code: `experimental/libbox/platform_retain_lx.go` + `// lx:` lines in `experimental/libbox/`. The std logger and the report recorders — was: `daemon/instance_stdlogger_lx.go`; no code of ours is left | Upstream hands the platform objects that do not reach the instance. For the std logger and the recorders — met: upstream no longer puts the instance logger into the std logger ([`402569b6f`](https://github.com/SagerNet/sing-box/commit/402569b6f98b8c55774343b19d3455f01128d0bd)) | **partly removed** — we hold only the platform objects, in releases since `lx.55` and `v1.15.0-lx.1-rc.2`; the std logger and the recorders were removed 2026-12-14 ([closed upstream](../../TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.md#closed-upstream)). Red/green tests; host stand with 986 nodes, a server per start: 18 → 63 MB and 6 live instances without the fix, 6 → 7 MB and none with it; the emulator check is pending. On the 1.15 line (sync of 2026-12-19, libbox on sing-ffi) the tun-options copy and the detached DNS exchange context of part 3 are gone too: sing-ffi hands the platform a value copy of the tun options and a cancellation token instead of the context; the listener proxy and the network-manager release stay. |
| [185](../../TASKS/185-OPENVPN_INLINE_PEM_CR/SPEC.md) | An `openvpn` node with an inline certificate or key given as lines split from a CRLF file does not start: every line keeps a `\r`, the END line becomes `-----END …-----\r` with no line feed after it, and `encoding/pem` does not find the block — `tls: failed to find any PEM data` | Line breaks of inline material are brought to `\n` before parsing. Code: `protocol/openvpn/material_lx.go` + `// lx:` block in `protocol/openvpn/endpoint.go` | Upstream turns `\r\n` and bare `\r` into `\n` when joining inline material | **holding** — package tests; no live server |
| [186](../../TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/SPEC.md) | *(behavior change without an option, owner's decision 2026-12-13)* A TCP connection one side of which has finished is held without a limit: after a clean end of one direction `finishConnectionCopy` half-closes the other side and waits for the second direction forever, so a live peer that never closes its half keeps the copy goroutine and both sockets. A user's core reached 351 MB and 4665 goroutines; the NanoPi stand held 200 of 200 connections after 5 minutes on `direct`, WireGuard and MASQUE | After a clean half-close, 2 minutes without a byte in either direction close the connection; data restarts the timer; UDP is not touched ([algorithm](../../TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/ALGORITHM.md)). Not covered: `tun.GoConn.Splice` of the 1.15 line. Code: `route/conn_halfclose_idle_lx.go` + two `// lx: SPEC 186` lines in `route/conn.go` (`NewConnection`, `finishConnectionCopy`) | Upstream limits a half-closed connection itself in `route/conn.go` or in the `sing` copy; on merge check `finishConnectionCopy` and the start of the copies | **holding** — rule tests under `-race`, `./route/` is in lx-ci; NanoPi stand 2026-12-13 on both lines: 0 held connections after the limit, data keeps them alive; short connections +4–5 % CPU |
| [188](../../TASKS/188-HOST_INGRESS_RULES/SPEC.md) | 1.15 line only: a connection from a tunnel peer to the device's own tunnel address goes into the tun without asking `route.rules` (upstream "Forward endpoint local flows to tun"), so a `reject` for the endpoint, the `tunnel-ingress` preset included, does not close the device with sing-tun's own stack | `adapter/host.go` (two `// lx: SPEC 188` places), `adapter/host_ingress_lx.go`, `route/host_ingress_lx.go`, `route/rule/rule_unknown_lx.go` | Upstream's `JudgeHostFlow` or its callers ask the router. Check on a merge: remove the marked places and run `lx-test/hostingress`, see "When we remove it" in the SPEC; a new rule action or condition needs a look at the two `route` files | **holding** — 1.15 line only, in releases since `v1.15.0-lx.1-rc.6` |
| [190](../../TASKS/190-UPSTREAM_1_14_10_REVERTS_WATCH/SPEC.md) | *(watch, no code, 1.14 only)* Upstream v1.14.10 reverted two fixes that came in lx.56: a WireGuard tunnel that fails `device.Up()` after a network change no longer fails dials at once and is not retried (1d29ca925); the HTTP proxy no longer closes a plain `http://` request on a client read error (`sing` 46dcc7828494) | — (no code): we do not keep our own versions on top of code upstream threw away | closes with the move to 1.15; earlier only if upstream brings the behavior back (check on every sync) or a field report makes the owner decide to fix it on 1.14 | **watching** — AI PM 2026-12-19, owner's command 2026-12-19 |
| [191](../../TASKS/191-QUIC_REFUSAL_MEMORY/SPEC.md) | *(behavior change without an option, owner's decision 2026-12-19)* A QUIC connection refused by a `reject` rule on the domain gets through when the client repeats it: the refusal is forgotten with the session, the repeat carries only a part of the ClientHello, the domain stays unknown and the rule does not match. A banned site opened in Chrome 4 times of 4 | The refused connection is remembered by source and destination address and port until 30 seconds pass without a new attempt, and its repeats get the answer of the same rule ([algorithm](../../TASKS/191-QUIC_REFUSAL_MEMORY/ALGORITHM.md)). Code: `route/udp_refusal_lx.go` + `// lx: SPEC 191` insertions in `route/route.go` (`routePacketConnection`, `PreMatch`), a field in `route/router.go` | Upstream keeps the verdict of a refused UDP session, or does not let a QUIC session with an incomplete ClientHello past rules on the domain; on merge check `routePacketConnection`, `actionSniff` and the UDP part of the sing-tun dispatcher | **holding** — rule tests under `-race` on real ClientHello fragments, `./route/` is in lx-ci; not checked on the emulator |
| [193](../../TASKS/193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.md) | The `hysteria2`, `tuic` and `hysteria` clients of `sing-quic` start a goroutine per received QUIC datagram, so the packets of one UDP burst reach the session queue in scheduler order: on loopback 759 of 1000 packets of 900 bytes out of order, no loss; ~9.7 % reordered on a live game server (issue [#97](https://github.com/Leadaxe/sing-box-lx/issues/97), Grey0808); upstream `main` and the `stable`/`testing` pins have no fix, and no core seam sees the order | 1.15: none; 1.14: the fifth fork submodule `submodules/sing-quic` = [Leadaxe/sing-quic-lx](https://github.com/Leadaxe/sing-quic-lx): the line's pin + the `hysteria2` fix by Grey0808 (SagerNet/sing-quic#28) + the same change for `tuic`/`hysteria`, branches `lx` and `lx-1.15`; `replace` in `go.mod` (`lx:begin sing-quic-order`); queue size and drop policy unchanged | upstream `sing-quic` dispatches client datagrams in order and the `upstream/stable` pin carries it — remove the `replace` and the submodule. Until then every upstream `sing-quic` bump = the same two commits on top of the new pin (runbook §1.1) | 1.15: **removed** 2026-12-24: upstream `1a2916e` delivers datagrams in order in all three clients, 1000 packets of a burst arrive in order on the loopback. 1.14: **holding** — loopback stand 2026-12-21 on both lines: before 759/1000 (900 B) and 275/1000 (2000 B), after 0/1000; `tuic` 776 → 0; fork tests under `-race` in lx-ci; the reporter's live check on his fix; in releases since `lx.59` and `v1.15.0-lx.1-rc.8` |
| [054](../../TASKS/019-URLTEST/HISTORY.md#task-054) | *(behavior change without an option, owner's decision 2026-11-26; revised 2026-12-07)* On a dial error of a live connection, except close, cancel and timeout, upstream erases the leaf's history and immediately reselects with `Interrupt`; it has no second dial within the connection | `fastest` (formerly least_test) without lx options, including with `tolerance: false`, reacts to a dial error of a live TCP and UDP connection. The error does not erase the node's record and does not change the selection by itself; the connection is opened once through another node; if it opens, the first node gets a penalty and the selection does not move to the second; if it does not open, there is no penalty and the application gets the first error; the node gets an out-of-queue check. After three penalties the node is bad and is selected only if there are no good ones; the selection leaves it without `Interrupt`. Cap 12, halving on every `interval`, reset by a manual recheck, a network change, the "all bad" valve and a restart. Code: `protocol/group/urltest_penalty_lx.go` (its header is marked `SPEC 168`), `urltest_policy_lx.go`; the history erase is one function `deleteHistoryOnDialError` (`protocol/group/conntest_lx.go`), its `// lx:` calls in `URLTest.DialContext` and `URLTest.ListenPacket` (`protocol/group/urltest.go`) | Upstream starts repeating a failed connection through another node on its own, or stops erasing history on a dial error. On merge check the error handling in `URLTest.DialContext` / `ListenPacket` and the reselection in `performUpdateCheck`. This is one check for TCP and UDP: both branches go through `deleteHistoryOnDialError`, and row [168](../../TASKS/019-URLTEST/HISTORY.md#task-168) no longer checks the UDP branch | **holding** — units `urltest_penalty_lx_test.go`; the 2026-12-07 revision shipped in `v1.14.7-lx.49` and `v1.15.0-lx.1-rc.2`; the model before it — [HISTORY](../../TASKS/019-URLTEST/HISTORY.md#task-054-history) §4 |
| [125](../../TASKS/019-URLTEST/HISTORY.md#task-125) | *(behavior change without an option, owner's decision 2026-11-26)* The tick run of least_test skips a node if its history is younger than `interval`. History is written after the probe answer, so on the next tick the node is still "fresh", and upstream probes nodes once per 2×`interval` | Two changes: the freshness threshold is the time since the end of the previous tick run (at most `interval`), nodes are probed every `interval`; a tick that arrives earlier than `interval/2` after the end of the previous tick run is skipped entirely, and a group whose run is longer than `interval/2` probes once per 2×`interval`. The manual test and the [SPEC 054](../../TASKS/019-URLTEST/HISTORY.md#task-054) valve are not affected. Code: `protocol/group/urltest_tick_lx.go`, the freshness threshold in `testNodes` (`protocol/group/urltest_hooks_lx.go`) + summary `// lx: … SPEC 125` marks in `protocol/group/urltest.go` (`urlTest`) | Upstream stops skipping nodes probed by the previous tick on its own: changes the `time.Since(history.Time) < interval` threshold in `urlTestBatch.test` or the ticker countdown. On merge check this condition and the ticker loop in `urlTest`. The `interval/2` pause has no counterpart upstream (there a run longer than `interval` is replaced by the next one immediately); when the threshold is removed, its fate is decided by the owner. The freshness window is also read by the urgent leave of [168](../../TASKS/019-URLTEST/HISTORY.md#task-168) (`urltest_urgent_lx.go`): on removal it is replaced with `interval`, not deleted | **holding** — units `urltest_tick_lx_test.go` failed before the fix; A/B in the 2026-11-26 audit: a tick earlier than `interval/2` after the previous one is run by upstream, skipped by us |
| [168](../../TASKS/019-URLTEST/HISTORY.md#task-168) | *(behavior change without an option, owner's decision 2026-11-30)* Upstream expands a selector that is a group member and checks all its items; a nested `urltest` group starts its own run; a UDP dial error erases the node's history and reselects immediately; parallel runs of one group do not merge; nodes are probed in list order, and the selection waits for the end of the run; a frame of the group list carries all nodes of the group | `urltest` checks of a config without lx keys follow the rules of the common layer: a selector that is a group member is checked with a single request through the active item, instead of being expanded and having all its items checked; a nested `urltest` group gets one request in a scheduled run instead of starting its own run; a UDP dial error does not erase the node's history and does not reselect immediately, but starts a TCP check of the node, no more than once per 60 s; forced runs of one group converge into one (joining the running one, a result younger than 5 s is taken without probes), and a group outside the active routing tree skips the run on a network change. Revision 2026-12-07 (owner's decision 2026-12-07): in `fastest` a TCP connection error does not erase the node's history, a dial error gets a second attempt (row [054](../../TASKS/019-URLTEST/HISTORY.md#task-054)); the selected node is probed first; the selection urgently leaves a node without history before the end of the run, with `Interrupt` per `interrupt_exist_connections`, and the run's answers are written immediately from that moment. Second revision 2026-12-07 (`v1.14.8-lx.51` and `v1.15.0-lx.1-rc.2`): the group list `GetGroups` and every `SubscribeGroups` frame carry at most 10 nodes per group (the selected one first, then the node for UDP, then in config order) and carry no check state, penalties or settings; the full set is returned by the new `GetGroup(tag)`. Code: `protocol/group/urltest_runs_lx.go`, `urltest_complaint_lx.go`, `urltest_policy_lx.go` + marked `// lx: SPEC 168` places in `protocol/group/urltest.go` (`urlTestBatch.test`, `CheckOutbounds`, `URLTest`, `ListenPacket`, `InterfaceUpdated`); group list — `daemon/started_service_command_lx.go` + `// lx: SPEC 168 §6.1` in `SubscribeGroups` (`daemon/started_service.go`) | Two checks, removed independently; these are hotfixes inside the urltest feature task. (1) Upstream stops expanding groups in the batch probe on its own — check `urlTestBatch.test` (`testGroupMemberLx`). (2) Upstream starts merging parallel runs of a group on its own — check the `checking` flag in `URLTestGroup.urlTest`. Erasing history on a UDP error is checked in row [054](../../TASKS/019-URLTEST/HISTORY.md#task-054) | **holding** — units `urltest_runs_lx_test.go`, `urltest_ordered_lx_test.go`; loopback stand with a built core; not run on a device. The 2026-12-07 revision shipped in `v1.14.7-lx.49` and `v1.15.0-lx.1-rc.2`. Group list — units `daemon/started_service_group_lx_test.go` |
| [194](../../TASKS/194-CLASH_API_DELAY_CORE_CONTEXT/SPEC.md) ([issue #96](https://github.com/Leadaxe/sing-box-lx/issues/96)) | A root from the `certificate` section is trusted by traffic and by the group's own checks, but not by the delay test of the Clash API: `/proxies/{name}/delay` answers 503, `/group/{name}/delay` an empty `{}`, as for a dead node. The handlers measure outside the core context (no `BaseContext`, the single test from `context.Background()`), so the HTTPS test loses the certificate store and the NTP clock | `experimental/clashapi/server.go` (`BaseContext` — the core context), `experimental/clashapi/proxies.go` (the single test from `server.ctx`), `// lx: SPEC 194`; guard `experimental/clashapi/delay_lx_test.go` | Upstream itself gives the delay handlers the core context (a base context of the server or of the test); on a merge check both markers, before removal run `delay_lx_test.go` | **holding** — red/green units, a loopback stand with a self-signed root on both lines; in releases since `lx.59` and `v1.15.0-lx.1-rc.8` |
| [195](../../TASKS/195-WG_WARP_SESSION_REFUSAL/SPEC.md) | A WARP node over WireGuard is silent for 15–20 seconds after a return to Wi-Fi: WARP refuses the old session from a new address with a 16-byte datagram, the WireGuard library drops it unread | The core reads the refusal and starts a new handshake at once; the current keys stay. 1.15: `transport/wireguard/link_refusal_lx.go` and `Peer.RequestHandshake` of the fork `submodules/sing-wireguard`, tests `TestWarpRefusal…`; 1.14: the fork `submodules/wireguard-go`, `device/lx_warp_refusal.go` and an insertion in `device/receive.go` | Cloudflare accepts a session from a new address, or the upstream library handles the refusal itself | **holding** — the fork's tests under `-race` on both lines; a live WARP on the 1.14 library 2026-12-21: after a port change the answer comes in 0.27 s in 7 changes of 8, was silence for more than 4 s in 6 of 8; in releases since `lx.59` and `v1.15.0-lx.1-rc.8` |
| [198](../../TASKS/198-TOOLS_ENDPOINT_START/SPEC.md) ([issue #102](https://github.com/Leadaxe/sing-box-lx/issues/102)) | `sing-box tools … -o <tunnel endpoint>` fails at once with "not ready yet": the `tools` commands stop after the pre-start, and a tunnel endpoint comes up at post-start (on 1.15 the `masque-client` tunnel also comes up in the background) | `cmd/sing-box/cmd_tools.go` (`// lx: SPEC 198` in `createPreStartedClient()`), `box_lx_tools_endpoint.go`, `adapter/outbound/endpoint_stage_lx.go`, `adapter/endpoint_ready_lx.go`, `protocol/openvpn/tools_ready_lx.go`, `protocol/openconnect/tools_ready_lx.go`, 1.15 `protocol/{masque,ikev2,sstp}/tools_ready_lx.go`; guard `lx-test/startclose/tools_endpoint_start_lx_test.go`, 1.15 `protocol/masque/tools_ready_lx_test.go` | Upstream's `tools` commands bring the endpoint of `-o` up themselves, or endpoints become ready at the start stage; on a merge check `createPreStartedClient()` and the start stage of `protocol/wireguard/endpoint.go` and `protocol/masque/client.go`, before removal run the guard tests | **holding** — tests on both lines; the board against a live WARP 2026-12-22: `masque-client` on 1.15 and `wireguard` on 1.14 return the page in 1–2 s, was "not ready yet" |
| [199](../../TASKS/199-MASQUE_RESTART_VERSION_MARKS/SPEC.md) | A `masque-client` endpoint that fell back to HTTP/2 reopens the tunnel over HTTP/2 after a network change although HTTP/3 works in the new network: `RestartSession` wakes the reconnect loop before `ResetConnections` clears the remembered failure. 11 and 15 of 20 runs on a loopback stand | the reconnect loop waits until `ResetConnections` returns, outside the client's lock: three `// lx: SPEC 199` lines in `transport/masque/client.go` (`RestartSession`, `loop`, a field), `client_restart_lx.go` next to it | Upstream resets the connections before it wakes the loop; check `RestartSession` on every merge and run `TestRestartSessionRetriesHTTP3` and `TestRestartSessionStuckCloseKeepsPacketPath` before removing | **holding** — 1.15 line only |
| [200](../../TASKS/200-SOCKS4_UDP_NETWORK/SPEC.md) ([issue #98](https://github.com/Leadaxe/sing-box-lx/issues/98)) | A `socks` outbound of version 4 or 4a reports the networks of its `network` field as they are (empty = TCP and UDP), though SOCKS4 has no UDP command: UDP routed to it fails at every dial with `socks4: udp unsupported`, a `urltest` group can select it for UDP, the Clash API shows `"udp": true`, and `network: "udp"` starts. `udp_over_tcp` helps version 4a only: it addresses the server by a domain name, which SOCKS4 cannot pass | `protocol/socks/outbound_network_lx.go` + one `// lx: SPEC 200` insertion in `NewOutbound` (`protocol/socks/outbound.go`); guard `protocol/socks/outbound_network_lx_test.go` | Upstream itself drops UDP from the networks of a SOCKS4 outbound (always for version 4, without `udp_over_tcp` for 4a); on a merge check the `NewAdapterWithDialerOptions` call in `NewOutbound`, before removal run the guard | **holding** — in releases since `v1.14.10-lx.60` and `v1.15.0-lx.1-rc.9`; tests on both lines; a loopback stand with a live SOCKS4 server on both lines |
| [201](../../TASKS/201-CACHEFILE_LOST_DATABASE_FLUSH_LOOP/SPEC.md) | 1.15 line only: if a corrupted `cache.db` cannot be created anew (no permission, the disk is full or read-only), the queue of delayed writes of the DNS cache and `rdrc` grows without limit and `save cache: …` lines fill the log: every flush puts the writes back into the queue | Without a database `Flush` drops the queue; a write error with the database open keeps it, as upstream. Code: `experimental/cachefile/lost_database_lx.go` + the call `// lx: SPEC 201` in `pending.go` | Upstream itself stops putting the writes back without a database or tries to open it again; check `Flush` and `resetDB` on every merge, before removal run `TestLostDatabaseDropsPendingWrites` | **holding** — in releases since `v1.15.0-lx.1-rc.9`; the test runs under `-race` in lx-ci |
| [202](../../TASKS/202-STATUS_TRAFFIC_AFTER_RESTART/SPEC.md) | `SubscribeStatus` counts the speed as the difference of two traffic totals in a row and keeps the previous total across a restart of the core, while the new core counts from zero: the first frame after a restart or a config reload carries a negative `uplink`/`downlink`, or a wrong positive one when the new core is already past the old total | `daemon/status_traffic_lx.go` + two `// lx: SPEC 202` insertions in `SubscribeStatus` (`daemon/started_service.go`); guard `daemon/status_traffic_lx_test.go` | Upstream itself counts the speed after a restart from zero of the new core; on a merge check `SubscribeStatus`, before removal run the guard | **holding** — in releases since `v1.14.10-lx.60` and `v1.15.0-lx.1-rc.9`; package test on both lines |
| [110](../../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md#15-waiting-for-the-tunnel) (H1–H6) | *(behavior change without an option, owner's decision 2026-12-24 for the 1.14 line)* `openvpn-client`, `openconnect`, `sstp-client` and `ikev2-client` without `on_demand` refuse every connection at once with `endpoint is not ready yet` while the tunnel is coming up: after the start of the core, a network change, a drop. On the board with OpenVPN on 1.15: 13 refusals in the first 3.5 s after the start | One bring-up window of 15 s per node: a connection that comes inside it waits for the tunnel; after it, and for a delay measurement, the refusal is at once as before. `common/lxready/`, `ready_wait_lx.go` in `protocol/{openvpn,openconnect,sstp,ikev2}` and one `// lx: SPEC 110` insertion in each `client.go` (`waitReady`, in `sstp` `waitForTunnel`; on 1.14 `openvpn` and `openconnect` only, two insertions each); guard `common/lxready/wait_test.go` and `ready_wait_lx_test.go` of each node | Upstream itself holds a connection without `on_demand` until the tunnel is up; on a merge check `waitReady` / `waitForTunnel` of the four nodes and that `DialContext` and `ListenPacketWithDestination` still go through it, before removal run the guard | **holding** — in releases since `v1.15.0-lx.1-rc.10` and `v1.14.11-lx.61`; package tests on both lines. Not checked: OpenConnect, SSTP and IKEv2 against a live server |
| [205](../../TASKS/205-GO_STACK_ZERO_WINDOW_PROBES/SPEC.md) | 1.15 line only: the `go` stack of `sing-tun` probes a closed receive window without a limit. A client of a WireGuard node that vanished in the middle of a download leaves on the server a connection, its unsent data and the socket to the destination until the core stops; a probe a minute starts the handshakes with the dead peer again | After 15 unanswered probes in a row the connection is closed with a reset, in 9–16 minutes; any segment from the peer starts the count again. Fork `submodules/sing-tun`: `stack_go_persist_lx.go`, a call in `expirePersist` and a field in `GoConn`; guard `stack_go_persist_lx_test.go` | Upstream bounds the unanswered probes itself; on a merge check `expirePersist`, before removal run the guard | **holding** — in releases since `v1.15.0-lx.1-rc.12`; the fork's tests under `-race`, two cores on the loopback before and after |
| [212](../../TASKS/212-WG_CHAIN_IPV4_FIRST/SPEC.md) | A WireGuard or AmneziaWG node over another one, its server given by a name with IPv4 and IPv6 addresses: a handshake goes to all of them and the first answer takes the session. Over IPv6 HTTPS through the chain does not open: WARP loses the parts of an IPv6 packet that does not fit the lower tunnel | The first four initiations go to IPv4 alone (two on 1.14), unless the config asks for IPv6. `protocol/wireguard/ipv4_first_lx.go`, `transport/wireguard/ipv4_first_lx.go` over `sing-wireguard`, its fork untouched, `dns/strategy_lx.go`; guards `ipv4_first_lx_test.go`, `endpoint_ipv4_first_lx_test.go`. 1.14 also has insertions in the `wireguard-go` fork | Upstream keeps such a node off IPv6 itself, or its packets over IPv6 get through the lower tunnel; on a merge check `send` in `udp/endpoint.go` of `sing-wireguard`, before removal run the guards | **holding** — in `rc.16`; tests on both lines; on a live WARP 2026-12-28 measured with two initiations, 23 requests of 24 (was 9), not with four |
| [213](../../TASKS/213-XHTTP_PADDING_X/SPEC.md) | Our own bug: with `x_padding_obfs_mode` off, the default, the XHTTP padding in `Referer` was a run of `0`, Xray sends `X`. An Xray server checks the length only, but there are servers that check the character and answer `400` to every request, in every mode. On HTTP/2 and HTTP/3 the padding was also shorter than set: `0` compresses, `X` does not. The URL in `Referer` repeated the session id and the packet number, in Xray it holds the base path | `applyXPadding`, `generatePadding` in `transport/v2rayxhttp/xpadding.go`, `newRequest` in `client.go`; guards `xpadding_test.go`, `xpadding_http3_test.go` | None: the transport is ours, upstream has no XHTTP. If Xray changes its filler, follow it | **holding** — in releases since `v1.14.12-lx.64` and `v1.15.0-lx.1-rc.17`; tests on both lines; the answers of the server taken from a live one 2026-12-29, the fix not checked there |
| [215](../../TASKS/215-VMESS_AUTO_CIPHER/SPEC.md) | *(behavior change without an option)* A `vmess` node with TLS or REALITY and `security: "auto"`, the default, turns `auto` into `zero`, no encryption of the body. Xray removed `none` and `zero` on 2026-07-07 (#6303), and its servers since v26.7.11 close every connection of such a node | `NewOutbound` in `protocol/vmess/outbound.go`: `"zero"` gave way to `autoSecurityLx()` (`// lx: SPEC 215`, `outbound_security_lx.go`): `aes-128-gcm` with AES in the processor, else `chacha20-poly1305`, as in Xray; explicit `zero` and `none` stay; guard `outbound_security_lx_test.go` | Upstream stops turning `auto` into `zero` under TLS; on a merge check that `"zero"` has not come back into `NewOutbound` | **holding** — in releases since `v1.14.12-lx.64` and `v1.15.0-lx.1-rc.17`; tests on both lines; a stand with live Xray v26.12.22 and v26.6.27 and sing-box servers |
| [216](../../TASKS/216-XHTTP_UPLOAD_409/SPEC.md) | Our own bug: a site answers in the middle of an upload and closes, the server ends the uplink of the XHTTP session, and the client closes the download with the answer in it. The user sees a broken connection instead of `403` or `413`. `packet-up` and `stream-up` | The download is read to its end, at most 15 s without a new byte and 30 s in all; `Write` returns the error after that. `transport/v2rayxhttp/late_reader.go`, `packetup.go`, `conn.go`, `xmux.go`; guards `upload_end_test.go`, `upload_end_http3_test.go` | None: the transport is ours, upstream has no XHTTP | **holding** — in releases since `v1.14.12-lx.64` and `v1.15.0-lx.1-rc.17`; tests on both lines; a stand with an Xray server and a server that answers `409`, 2026-12-29: 30 of 30, was from 0 to 24; the live server not checked |
| [221](../../TASKS/221-MASQUE_PAUSE_CUT/SPEC.md) | *(behavior change without an option)* A `masque-client` node pauses after a failed attempt, up to a minute, and refuses every connection meanwhile; the return of the network does not end the pause. WARP does not work after the sleep of a phone until the VPN is restarted. A tunnel the server has forgotten during the sleep passes for an open one for up to 30 s | A connection or a forwarded packet begins the next attempt, no earlier than 5 s after the failure. After a sleep a tunnel without an answer in 3 s is reopened (`client_wake_lx.go`). `transport/masque/client_pause_cut_lx.go`, calls in `protocol/masque`; guards `pause_cut_lx_test.go`, `client_pause_cut_lx_test.go`, after a sleep `client_wake_lx_test.go` | Upstream begins an attempt on a connection that finds the node in a pause: the guards pass without `CutPauseLx`. The check after a sleep goes when upstream itself notices a tunnel that died in it: `client_wake_lx_test.go` passes without `CheckAfterSleepLx` | **holding** — in releases since `v1.15.0-lx.1-rc.18`, the check after a sleep since `v1.15.0-lx.1-rc.19`; tests only, not checked on a phone |
| [223](../../TASKS/223-WG_CHAIN_STALE_INITIATION/SPEC.md) | A WireGuard node over another one: while the lower one has no session, the initiation of the upper one and its repetition lie in its queue and leave together. The server answers the first, whose index is forgotten, and drops the second. Five more seconds of silence | A repetition waits for the session of the lower node and leaves 100 ms after it; the timers are not touched. `transport/wireguard/link_carrier_lx.go`, `protocol/wireguard/carrier_lx.go`, `Peer.Pending` in the fork of `sing-wireguard`; guard `TestWGChain_lowerLosesHandshake` | The module keeps one initiation of a link above in its queue; on a merge check `tick` in `timers.go` and `stage` in `send.go` of `sing-wireguard` | **holding** — in releases since `v1.15.0-lx.1-rc.19`; a loopback chain, not a live WARP |
| [224](../../TASKS/224-WINDOWS_FIREWALL_REAL_PATH/SPEC.md) | Windows, stacks `system` and `mixed`: the firewall rule for the core is made from the path of the command line. A short path (`RUNNER~1`) is refused by Windows, and a rule for a symlink, a junction or a name from `PATH` never matches, so TCP does not go through the tunnel; the log is silent | The rule gets the real path of the file, a failure is a `WARN` in the log. Fork submodule `submodules/sing-tun`: `stack_system_firewall_windows.go`, insertions `// lx: SPEC 224` in `stack_system_windows.go` and `stack_system.go`; guard `stack_system_firewall_windows_test.go` (`lx-ci`, Windows) | Upstream sing-tun itself takes the real path in `fixWindowsFirewall` and reports the error; check at every bump of `sing-tun`, before removal run the guard | **holding** — in releases since `v1.14.13-lx.66` and `v1.15.0-lx.1-rc.19`; a stand on Windows with the firewall on, both lines, before and after |
| [226](../../TASKS/226-WG_START_WITHOUT_ROUTE/SPEC.md) | A WireGuard or AmneziaWG node started without a default route stays down: upstream brings it up only when the network is not paused, and without a default route it is. A router or a server without the internet takes no connections from its local network, and a client does not reach a server there | A pause that was there before the start does not hold the node; the next event of the network puts the rule of upstream back. Applications of a phone wait as before. `endpoint_no_route_lx.go` in `transport/wireguard` (1.14) and `protocol/wireguard` (1.15); guards `TestBringUp_noDefaultRoute` and `TestStartWithoutDefaultRoute` | Upstream brings a node up without a default route itself: the guards pass without `noteStartPause` | **holding** — in releases since `v1.14.13-lx.66` and `v1.15.0-lx.1-rc.19`; a Linux stand without a default route 2027-01-02, both lines; not on a router |
| [230](../../TASKS/230-SMALL_DEFECTS/SPEC.md) | `tls.fragment` and `tls.record_fragment` cut the ClientHello at a random place of the first label of the server name, its start included: then the whole name is in the second chunk. Always so for a first label of one letter. On 1.14 a name with an empty label brings the core down. The task also closes five defects of our own | The cut lies inside the first label of two letters or more. `common/tlsfragment/split_lx.go`, insertions `// lx: SPEC 230` in `conn.go`; guards `TestLxSplitInsideServerName` and `TestLxSplitOddServerName` | Upstream itself does not cut the name at its start: the first guard passes without `splitOffsetLx` | **holding** — in no release yet; checked by tests on both lines 2027-01-02, not on a live network |
| [228](../../TASKS/228-WINDOWS_FIREWALL_STALE_RULES/SPEC.md) | Windows, stacks `system` and `mixed`: the firewall rules of the core are never removed. A program that starts the core from a new folder after every update leaves a rule for each folder | After a start the core removes, in the background, the rules it made for files that no longer exist on a local disk that is present. Fork submodule `submodules/sing-tun`: `stack_system_firewall_stale_lx_windows.go`, `internal/winfw/remove_lx.go`, an insertion `// lx: SPEC 228` in `stack_system.go`; guard `stack_system_firewall_stale_lx_windows_test.go` (`lx-ci`, Windows) | Upstream sing-tun removes stale rules itself or stops making a rule per path; check at every bump of `sing-tun`, and check there that the name `sing-tun (<path>)` is the same | **holding** — not released; a stand on Windows with the firewall on, both lines, before and after |

## Entry breakdown

A breakdown is written only for entries that carry a lesson — a conclusion that goes beyond the fix
itself and will help on other entries or on a merge. The other entries get no breakdown: their
substance is in the register row and in the task. The owner's decision of 2026-12-21; breakdowns
written before it stay.

### 010 — GRO split-brain

UDP_GRO was enabled while the receive path was linux-only, so Android received coalesced packets and
did not split them. Our fix is a gate behind `!android`. During the migration to wireguard-go v0.0.3
upstream did the same thing (`24ea133 «conn: harmonize GOOS checks…»`), and our patch was removed. A
consequence stayed: GRO on Android works now and needs a large `MaxSegmentSize` — see the CONSTRAINT
entry in [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.md).

### 028 — DF in nested tunnels

The lower UDP socket is opened through `common/dialer`, which sets DF by default. With nesting, the
outer datagram is routinely too large (encapsulation +32 for WG, +`s4` for AWG on every packet) —
with DF it is silently dropped instead of being fragmented. Direct nodes through the same detour
worked because their datagrams are small. The fix: the WireGuard and `masque-client` endpoints set `UDPFragmentDefault=true`
(opt-out, like direct/hysteria2/tuic); an explicit `"udp_fragment": false` brings DF back.

### 029 — start order

The core orders the start by dependencies, and `detour` takes part in these dependencies: a provider
is guaranteed to start before the consumer regardless of the order in the config. What broke was not
the ordering — the resolve bypassed it, leaking into the creation phase, which runs before start. A
provider declared later in the config was not yet registered at that moment, the miss was cached
forever, and the endpoint silently passed not a single byte; reordering the lines in the config
"fixed" it by accident.

The cause was removed by upstream (`f39ab0e9`, arrived with the merge in lx.15): the premature
resolve from the creation phase is gone, the probe moved to start. Our half of the fix, which did
the same thing, dissolved in the merge — there is no reason to keep it any more.

We keep only the second half: an early detour resolve at start instead of a lazy one at the first
dial. This is not a bug fix but a protection against a silent failure — with a typo in the `detour`
tag (or a removed provider) the config fails at start with a clear error, whereas a lazy resolve
would cache the miss forever and give exactly the same symptom, "the node is dead, the logs are
empty", whose debugging started the whole task. Removal condition: upstream introduces the same
early resolve with fail-fast on its own.

### 030 — slow shutdown

`box.Close` tore down endpoints while the idle/urltest tick was still sending wake pings; each
`Endpoint.Close()` blocked on `resumeMu`, waiting for a full device rebuild with a handshake (~0.5–5
s), and this added up sequentially. A four-step fix; drain is deliberately not touched — otherwise a
use-after-free in the gVisor netstack (the reasoning of the 1.14 line). On 1.15 the rule stands:
`Device.Close` waits for its workers; whether skipping the wait would be a use-after-free in `tun.Go` is
not verified ([030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md) §3). The pre-pass (closing sockets ahead) since 2026-10-23 is an
explicit walk over endpoints through `adapter.ShutdownQuiescer`, not a broadcast `DevicePause()`:
upstream removed the WG reaction to the device pause (CONSTRAINT in
[UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.md)). On top of the close pass, since 2026-10-23, there
is a watchdog (issue #50): if the endpoints or the whole `Box.Close` have not returned within 20 s,
the core writes once to the log at `Warn` a full goroutine dump in chunks of ≤ 3 KiB (for logcat)
and the tags of the endpoints that have not yet returned from `Close` — and keeps waiting. The close
is not interrupted; this is gathering evidence, not a fix.

### 012 — an umbrella, not a bug

The symptom was observed on different nodes, including WG, so several causes stood behind it. The WG
share was closed by [010](../../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md). For non-WG
(VLESS/reality) there is no separate fix — the symptom does not reproduce, and we did not close it
with an invented explanation. Artifact: the `LX_CONN_TRACE` probe (not run in production; the probe
itself muted `ReadWaiter` and masked the bug — make it transparent before a live run).

### 039 — report archives without rotation

Upstream writes every OOM/crash report into a new folder and never deletes the old ones: deletion is
left to the client side, and the client cleans up only what has been uploaded. A report is heavy
(two pprof profiles + a config copy, ~750 KB), so a regular failure turns into hundreds of MB — on a
device we found 575 folders and 427 MB accumulated over 19 days, a peak of 94 reports per day. The
fix is pruning the archive before writing a new report, by count and by size, shared by both paths.
A subtlety: the deletion order is by mtime only — collision suffixes (`-1..-1000`) break the
lexicographic order of names, and sorting by name would delete the wrong folders. The fix does not
clean up what has accumulated by itself: rotation fires only on the next report.

### 040 — death of the system stack's acceptLoop

The sing-tun system stack accepts all TCP with one listener; when its fd is un-listened by foreign
code (the trigger is a VPN reload; `errno=EINVAL` in live logs shows that the socket was un-listened
by shutdown, not closed — which is why fdsan does not catch the culprit), acceptLoop silently
exited, and all new TCP got an instant RST until the VPN restarted, while QUIC/UDP stayed alive —
the symptom "the browser is dead, Telegram/YouTube are alive" (LxBox §047). The fix is in the fork
`submodules/sing-tun`: warn with errno + relisten + a counter of recoveries. Device-verified: two
live recoveries in the field. Descriptor exhaustion (`EMFILE` and related errors) is not counted as
listener death: the loop waits with a 5 ms → 1 s pause on the same listener, and a failed relisten
is repeated while the stack is alive. The reason is the lex router, 2026-12-01: the process hit
`nofile`, the loop exited, TCP through tun was down for 9 hours while UDP was alive
([HISTORY](../../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/HISTORY.md)).

### 041 — dead 5-tuple after sleep

During sleep the per-flow state on the path (NAT mapping and/or DPI classification) dies, and WireGuard, after
the handshake cycle fails, keeps retrying forever into the same socket — the same source port, the same
dead 5-tuple. A manual reconnect "cured" it exactly by changing the ephemeral port. The fix is passive self-recovery:
every repetition of an unanswered request goes out from a new port, with the decoy `i1` ahead of it. With a pinned
`listen_port`, a `detour` or a live session of another peer the socket is reopened ahead of the fourth request, no more than
once per 90 s. While the old session is still valid, the
core waits until the end of the cycle. Without traffic the node stays silent: no trigger starts a handshake for a peer
nobody sends to. In a healthy, sleeping and closed state the cost is zero: no timers, no goroutines; a sleeping
endpoint is left alone ([SPEC 020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)).

### 045 — nil TLS dialer with TLS disabled

The upstream ECH commit (`1f0308054`) replaced the dial-time check `tlsConfig != nil` with
`tlsDialer != nil`, and the dialer began to be created in the constructor under the gate
`options.TLS != nil` — without taking into account that for `enabled: false` the config constructor
by contract returns `(nil, nil)`. The result: a live dialer with a nil config, SIGSEGV on the first
handshake, the whole process dies (a panic in a core goroutine). Trojan and vless are vulnerable;
vmess was protected by upstream itself with the same gate, which we then spread. The crash needs a
successful TCP connect, so such a node from a subscription can do nothing for months while its TCP
does not get through, and bring down the core once the path opens. Diagnosed from a 4PDA crash
bundle: the port in the stack frame matched the only `enabled:false` node of the config. Upstream
closed it with the same gate (`ef408a1e1`), and our patch was removed by sync
[166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166).

### 046 — DNS hijack froze the packet loop

Both branches of the tun stack call DNS hijack synchronously from the packet loop (system — from
`ForwardDispatcher`, gvisor — from the UDP forwarder), and then the chain is synchronous all the way
down to `ConnPool.acquireShared`, which waits for the dial to finish. The `ExchangeAsync` method,
despite its name, blocks the caller: the delivery of the answer is asynchronous, not the submission
of the query. So a single DNS server with a `detour` to a silently dropped node stopped all tunnel
forwarding — other people's DNS, ICMP and new connections of any protocols went dark, with clean
logs (incoming `inbound DNS packet` lines are there, no answering `dns: exchanged`). The background
stream of ru queries from Android apps (every ~5 s with a 10-second timeout) was enough to keep the
loop stopped continuously; the waves of "comes alive for 4–5 minutes and dies again" are the dial
timeouts being released. The fix is to move the exchange into a goroutine under a semaphore (256,
`TryAcquire` without blocking: an overflow drops the query, and the UDP client retries). The bug is
not stack-specific — it was reproduced on both stacks. A secondary effect that lengthens the visible
failure: after a series of timeouts netd marks the VPN's DNS server unresponsive and for minutes
more answers "unknown host", even after the core has come alive.

### 047 — an RPC overtakes the box start

`NetworkManager.router` is assigned exactly once, at the `StartStateInitialize` stage, while `Box`
is published earlier — before `Start()`. The gate for early command RPCs checked `Box() != nil`,
that is, the fact of creation, not readiness: a `ResetNetwork` that arrived in this window (a
WiFi↔LTE switch exactly at tunnel start) dereferenced a nil field and killed the whole process. The
fix is to gate on the service status (`ServiceStatus_STARTED`), as `URLTest` and all our lx RPCs
already did, plus an early nil guard in `ResetNetwork` itself for another entry path. The window is
narrow and opens only under an external event, so the bug looked like a random crash at start.

### 048 — nil handshake race in gvisor

In the failure branch `performHandshake` sets `ep.h` to nil, releases the mutex and only then goes
to `Close()`; the endpoint state in this window is still `SynSent`/`SynRecv`, so the gate
`handleConnecting` — it checks the state, but not `h` — lets an arriving segment through to
`ep.h.processSegments()`. The trigger is mundane: an unreachable node (silent or sending RST) with
live SYN retransmits. The bug is upstream's, but our path widens the window — the sing-tun lazy mode
calls `CreateEndpoint` deferred, from the sniffer, that is, already from the routing pipeline. A
defense on our side is impossible: the panic is born in an internal gvisor goroutine, `recover()` in
someone else's goroutine does not work, and the window lies entirely between two points inside the
dependency — our single entry point is already past it by then. Hence the third fork submodule,
taken as a snapshot of the pin without history: all the weight of upstream turned out to be in the
history (1.45 GB against 7.3 MB of working tree). The test travels together with the patch — if the
guard is lost when moving to a new pin, it will be red, not silent.

On the 1.15 line the patch is gone together with gVisor and the submodule
([155](../../TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.md)): upstream's own stack `tun.Go` handles incoming
segments on a single engine goroutine, and the code has no such defect class.

### 050 — urltest zombie run

Three defects that hang the core only together: the XHTTP conn has no deadlines (`Set*Deadline` →
`os.ErrInvalid`, and `Write` goes into an `io.Pipe` that nobody reads until `RoundTrip` from a
neighboring goroutine has raised the stream); `encryption.Handshake` works with a bare `net.Conn`
without ctx and is called after the conn is already created, so cancellation does not reach it;
`URLTestGroup.Close()` stops only the ticker and does not cancel a running run. The third defect
cannot be fixed apart from the other two: `batch.Wait()` is a plain `wg.Wait()`, it does not listen
to ctx cancellation, so only deadlines and a ctx watchdog on the dial can wake the task. The result
in the field: runs outlive a full stop of the core, pile up in generations with every restart, hold
the outbound array from the previous subscription (2806 nodes with 592 in the config) and do not
publish measurements — the user reads this as "the ping got lost", and only a config rebuild cures
it.

### 053 — stale REALITY client version

The foreign code is not broken: a constant in it went stale. REALITY carries the client version in
the first three bytes of `SessionId`, upstream hardcoded `1.8.1` there in 2023 (raised to `1.8.2` on
2026-11-14), while Xray, in commit `af7eb68` (v26.7.11), turned on the `minClientVer` cutoff by
default — before that an unset field meant "do not check at all". The threshold there is `26.3.27`,
the comparison is an integer one (`Value()` packs three bytes into one number), so neither `1.8.1`
nor `1.8.2` passes.

A version rejection does not show itself: the version is one of four AND conditions, and on failure
the server does not drop the connection but transparently proxies it to the decoy `dest` with that
site's certificate. This is deliberate: otherwise a prober could tell a REALITY server by the shape
of the rejection. For the user this is "the node does not work, but there is no error", for us — a
symptom indistinguishable from a wrong shortId, someone else's public key or drifted clocks. Hence
the rule: a complaint of this kind on a REALITY node is checked against the server version before
looking for the cause on our side.

The removal condition is passive on two sides. Upstream will one day raise the constant itself — but
it actively edits the file `common/tls/reality_client.go` (kTLS, ECH, TLS spoof), so a
counter-change can silently roll back our three bytes. And the threshold on the Xray side may rise
again: this is not tracked automatically, the signal will be the same silent failures of live nodes.

### 083 — ClientHello without a post-quantum share

A continuation of [053](../../TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.md) two months later: Xray
tightened the entry again, and again quietly. Commit `8cdf7bf` (v26.9.8) requires in the hello a
key_share `X25519MLKEM768` before the optional X25519 and without it proxies the connection to
`dest` — the same indistinguishable substitution. The Chrome utls spec carries this share, but
sing-box itself cut it off: upstream in May 2025 removed the hybrid out of the ClientHello because
utls 1.7.2 did not distinguish the hybrid key from the pure X25519 one when computing `AuthKey`.
Since utls 1.8 the keys sit in separate fields (`Ecdhe` / `MlkemEcdhe`), the workaround was no
longer needed, and then it became the cause of a rejection. Removing the filter plus a fallback to
`MlkemEcdhe` repeats the server's choice one to one. Upstream removed its filter in `v1.14.5`; the
fallback is still only ours.

A register lesson: a workaround for a specific version of a dependency should leave together with
it, otherwise it outlives its cause and one day becomes a bug itself. And a second, already familiar
one: silent REALITY cutoffs must be caught by a stand, not by a guess — that is why
[053](../../TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.md) was closed right here, by the same run.

### 084 — ABBA deadlock of nested groups

We introduced this deadlock ourselves. The inbound connection wrapper from
[064](../../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) v2 was needed so that
`interrupt_exist_connections` could reach inbound traffic, but it also gave nested selectors a
second order of wrapper nesting: the inbound is closed from inside out, the outbound through
`detour` — from outside in. While `interrupt.Group` held its mutex for the duration of someone
else's `Close`, two orders were enough for a classic ABBA: `Interrupt` of the inner group (a switch
via the Clash API) stands on the lock of the outer one, `Close` of a DoH connection — on the lock of
the inner one, and then the registration of every new connection hangs on the same locks — "traffic
is dead until restart". For upstream its "Close under the lock" costs nothing: it has no
inbound-side nesting, and the order is single. For us it became the price of
[064](../../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md). The fix went from the symptom to
an invariant: the primitive does not hold a lock for the duration of someone else's `Close` — and
the wrapper order stops mattering.

A register lesson: a foreign primitive that is safe in a foreign topology must be reread at every
extension of the topology — a wrapper over a wrapper changes the lock order, even if not a single
line in the primitive itself is touched. And a second one: the reporter brought a ready diagnosis
with dumps — the stand was built from his stacks one to one, red before the fix and green after.

### 085 — a relay that does not exist

An entry about foreign code that formally follows the RFC and for that very reason does not work
with servers that do not name their address. RFC 1928 tells the server to name the relay address in
the UDP ASSOCIATE reply, and the sing client believes it literally: it dials UDP exactly where it
was told. But servers behind NAT and public proxies answer `0.0.0.0` — "the same host you connected
to" — while Go, by its documentation, sends such a packet to the local system. The result is silent:
the handshake succeeds, the socket is "connected", `WriteTo` returns no error, the reply never
arrives, the log is empty. From the outside it is "TCP works, UDP does not", and the first suspicion
falls on `detour`, MASQUE, anything but five lines in a library. Xray substitutes the proxy address
in this case.

Our fix (removed on 2026-12-14: upstream closed the defect itself) repeated Xray with one
correction: the address was taken from the config, not from `RemoteAddr()` of the control connection
— under `detour` that address belongs to the hop, not to the SOCKS server. And with one addition:
port 0 in the reply is an error, not an address. We did not fork sing for this and did not copy its
code: the rule lived in the dialer wrapper that the library receives in `socks.NewClient`, so the
handshake stayed in sing and changed together with it, and we got only the UDP dial of the relay.
The owner rejected the first variant, a copy of the client branch: upstream edits the handshake, and
the copy would diverge silently.

The register lesson is about diagnostic precision. The mechanism was proven from primary sources
(sing code, Go documentation, Xray code, an experiment), but the link to the report was not, and the
release went out before BND.ADDR was taken from the reporter's nodes. A check after the release
split the complaint into two layers: the node he selected answers `0.0.0.0` — our case — but the UDP
relay of the same server answers nobody, including at the address that Xray substitutes. `urltest`
selects a node by TCP and makes such a node active. Hence the rule: a handshake with the reporter's
server is captured before the tag, not after. The second lesson is a guard against upstream: a test
that pins down a foreign defect and fails when it is fixed turns the removal condition from a line
in the register into a signal at a dependency bump.

### 060 — a ClientHello read by a foreign relay

What is broken here is neither our code nor upstream's, but a foreign server on the path. When a TLS
outbound goes through `detour`, a relay with Xray sniffing (`destOverride` without `routeOnly`)
reads the SNI from our hello and steers the connection by that name. For a target whose SNI is a
disguise (WARP with a foreign name, REALITY), this is the connection going the wrong way: outward
`tls handshake: EOF` after 12–17 s, that is, like a dead node, or a foreign key. The same chain
through another relay works — sniffing is configured on each server separately.

The task was closed in August with a different explanation — a PMTU hole behind the relay — and the
cure turned out to be right for the wrong reason: splitting the ClientHello into TLS records also
breaks the sniffer's parsing. The mechanism was worked out later on the
[SPEC 150](../../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) stand (the owner's own Xray) and checked
against the Xray code: its TLS sniffer reads only the first TLS record, and in a split ClientHello
it breaks off in the middle of the extensions and is recognized as "not a ClientHello" at once. All
that time the core split the ClientHello by default under `detour`.

A sniffer can also stand in a local network (a router with a VPN), and the split interferes with
networks where DPI treats it as a signature (LxBox#215). So in `v1.14.4-lx.34` the default was
removed, and the protection became a separate feature,
[019-SNIFF_GUARD](../019-SNIFF_GUARD/FEATURE.md): it has a QUIC decoy too, is enabled explicitly and
learns by itself on which paths it is needed.

### 086 — a fingerprint that had no share

A continuation of [083](../../TASKS/083-REALITY_KEY_SHARE/SPEC.md) three days later, and already not
about our code. [083](../../TASKS/083-REALITY_KEY_SHARE/SPEC.md) removed the filter that cut the
hybrid out of the ClientHello — but one can only cut what exists, and in `metacubex/utls` v1.8.7 the
hybrid key share was carried only by the chrome presets; `firefox` there was Firefox 120 without it,
and the server rejected it just as silently. metacubex accepts no outside PRs, and upstream sing-box
sits on the same library. In Xray `fp=firefox` worked because it has a different utls branch — the
refraction original, where Firefox 148 exists; the original is closed to us: the REALITY server and
the `badtls`/`ktls` linkname exports sit on the metacubex branch. Hence the `utls` fork submodule:
metacubex as the base, two refraction commits on top. They carried over not only the declarative
preset but also the reuse of one X25519 key between the hybrid and the classic records — this is
logic inside `ApplyPreset`, it cannot be built in our layer, and without it the hello does not match
Firefox's. metacubex took both itself in `v1.9.0-alpha.1`, and the two commits left the fork; the
submodule stays for Chrome 155 and the release of the handshake state.

A register lesson: the boundary of a foreign fix may run along a dependency, not along code — then
the patch is not an "edit" but a move to another branch of the library, and its cost is maintaining
one more fork on every merge. And a second one, from
[083](../../TASKS/083-REALITY_KEY_SHARE/SPEC.md) itself: "dead by design, parity with Xray" turned
out to be a wrong conclusion — there was no parity, Xray simply has a different utls; one must
compare libraries, not conclusions about them.

### 087 — the same hole, a second fingerprint

A day after [086](../../TASKS/086-UTLS_FORK/SPEC.md) it turned out that its boundary ("only Firefox
148") rested not on a decision but on the fact that nobody looked further: `safari` in
`metacubex/utls` v1.8.7 was Safari 16.0, no hybrid, and the server rejected it with the same silence. The
fork was already in place, the comparison method was already written, so the whole fix is one
`cherry-pick -x` and two lines in the guard. The question "what about the rest?" was closed along
the way too: in refraction exactly three presets carry the hybrid share — Chrome 131/133, Firefox
148 and Safari 26.3, while `edge`/`ios`/`android`/`360`/`qq` there are stuck on Edge 106, iOS 14,
360 11.0, QQ 11.1 and Android 11 OkHttp. Xray-core sits on the same presets, so under these names we
are on equal footing with it, and the owner's decision is not to drag into the core what the
original does not have either: the substitution is done by the apps (LxBox §281, the launcher).

A register lesson: when a patch turns out to be cheap (a foreign commit, a foreign check, our
gitlink), the boundary of an entry costs exactly as much as it costs to recheck it.
[086](../../TASKS/086-UTLS_FORK/SPEC.md) closed on "only firefox" because the entry price was high —
but once the fork is set up, that price is no longer an argument, and the rest of the boundary must
be worked through at once, not wait for a second complaint. And the converse: a boundary that
coincided with the boundary of the original is no longer a debt but a fact; it can be closed by a
decision, not by a task.

### 088/089 — the flip side of 083

A day after [087](../../TASKS/086-UTLS_FORK/HISTORY.md#task-087) a complaint came from the other
end: [083](../../TASKS/083-REALITY_KEY_SHARE/SPEC.md) made the hello acceptable to new servers — and
twice as long; from one TCP segment it became two, and on one mobile operator such segments do not
arrive (an Xray client does not get through there either, XTLS#6256 closed "not planned"). The core
cannot choose for the user between "the server will reject" and "the network will lose", so
[089](../../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089) hands the choice to the node
(`reality.key_share`), bringing back the upstream filter under a flag. Analysis of the complaint
also uncovered [088](../../TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.md): the only protection against
losing a long ClientHello — fragmentation — never reached REALITY, because upstream builds its UConn
bypassing the wrapper; [060](../../TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) recorded "REALITY
gets the same default", having checked the helper, not the path.

A register lesson: a fix that changes the size of the first packet must at once be checked at the
other end — where the packet is cut, and not only where it is accepted. And a second one: "one point
for all engines" is right exactly up to the engine that takes data from this point but applies it
itself; the guard must look at the wire, not at a struct field.

### 090/091 — defects the apps were hiding

Both entries came not from a complaint but from the DRIFT inventory: the LxBox and launcher sessions
compared which values they accept themselves against what the core accepts.
[090](../../TASKS/090-REALITY_SHORT_ID_OVERFLOW_PANIC/SPEC.md) — a REALITY `short_id` longer than 16
hex characters brings down the whole process: `hex.Decode` writes past the end of `[8]byte`, and the
upstream length check that follows is dead — control never reaches it. The code is as old as
REALITY, more than three years in upstream, and our users were not hit only because LxBox and the
launcher drop such a value themselves. [091](../../TASKS/091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.md)
— a typo in `tuic.udp_relay_mode` silently means `native`: the `switch` has no `default` branch,
while the neighbouring `congestion_control` answers the same typo with an error.

A register lesson: a check in the app does not close a defect in the core — the core has consumers
without it: a hand-written config, another client. Comparing consumers' contracts finds what a
complaint will never bring: while the app protects its users, there is no one to complain. And a
second one, about reading code: a check placed after the operation it is meant to guard guards
nothing; a check is read together with what comes before it.

### 072 — a window closed, not a class

A family of field failures of a WG endpoint with `detour` arrived as three dumps. On the first two
(a 54-minute freeze on 2026-08-12 and a SIGSEGV on 2026-08-16) rc.2 shipped two fixes: a start/stop
gate and a deadline on the bind dial. The third dump was taken on rc.2 with both fixes in the binary
— and again a freeze, 38 minutes. "Add a timeout to the dial" had already been done and did not work
because of two holes in XHTTP. The
[050](../../TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) watchdog was released on
`created`, but `created` also closes when raising the stream fails: the VLESS handshake Write hung
in a pipe no one would read, with no watchdog left. And XHTTP requests rode on the dial context, so
the 15-second deadline from rc.2, once it fired, tore down the live stream: every healthy
detour-conn was recreated every 15 s and could hit the same hole again. Two weeks later
([077](../../TASKS/077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md)) the same context broke connections in
another place: upstream's DNS pool cancels the dial context right after the dial returns, as the
`net.Dialer` contract allows, and got a broken conn.

A register lesson: a dump taken after a fix checks the class, not the window; a fix based on one
dump closes exactly the path visible in it. And a second one: a deadline or a cancellation belongs
to the lifetime it bounds. The dial context ends with the dial; a connection, a watchdog or a shared
session tied to it either dies with it or outlives it with someone else's properties. The same class
later surfaced in [152](../../TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.md): the underlay of a
shared tunnel session was dialed in the context of the first user connection, inherited its
"external" mark, and the selector did not tear it down on a node switch.

### 136/139 — the patch shifted the timing, and the race was someone else's

`Box.Start` stalled for 10–16 s (issue #49): upstream `ReferenceManager.Start` called `update()`
synchronously, and through an unused mux outbound it ran into the sing-mux lock that the URL test
holds for the whole network dial. [136](../../TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md)
moved the first `update()` into a goroutine, and its unit test, `-race` included, was green. A week
later the [139](../../TASKS/139-CONNECTION_TEST/SPEC.md) stand under `-race` went red elsewhere:
upstream's `urltest` group writes the selected node under a lock, while `Select`, `Now` and
`References` read it without one. The race had lived in upstream code before but stayed silent;
after [136](../../TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md) the `References` read at start
coincided with the write of the selection. It was closed with a separate lock
([139](../../TASKS/139-CONNECTION_TEST/SPEC.md)); sync
[166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) removed it — upstream made the fields
atomics.

A register lesson: a patch that changes when and in which goroutine upstream code runs changes not
its own code but the schedule of its neighbours. Its own unit test checks what it was made for —
that the start does not wait — and does not see who else reads the same fields. Such a patch is run
under `-race` on the whole scenario, neighbours included. Related to
[084](../../TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md): there a wrapper changed the lock
order, here a goroutine changed the access order, and not a single line of the foreign code was
touched.

### 147/184 — a second start in the same process

Upstream expects one core per process: the CLI ends the process together with the Box, and
everything the process owns goes with it. With us the core starts again inside a live process: LxBox
on Android, a command server for every latency check, a watchdog restart.
[147](../../TASKS/147-CACHEFILE_RELEASE_TAKEOVER/SPEC.md) (issue #61): bbolt holds `flock` on its
own open file description, so a second `Open` in the same process conflicts; `cache.db` is closed by
the last step of `Scope.Close`, and a Box hung anywhere in shutdown holds the file forever. The new
Box waits 10 s for it and fails to start — users were helped only by force-stop and by deleting the
file, losing the cache. [184](../../TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.md): every start
left the previous instance alive, 9–10 MB at a thousand nodes: the process std logger pointed at the
instance, report recorders of the new server captured the previous instance's logger, objects handed
to the platform held the instance. On a stand with 986 nodes six starts gave 18 → 63 MB and six live
instances. Upstream later closed two parts of three itself.

A register lesson: everything process-wide — a file lock, a global logger, references handed to the
platform — in our model carries the previous instance into the next one, as a lock or as memory. A
"start and stop" test does not see this class; its stand is several starts in a row in one process,
including after a shutdown that did not return.

### 150/157 — a detour-conn is not a socket

Upstream code is written and tested against a kernel socket and relies on its contract without
naming it. `detour` puts a proxy connection in place of the socket — the same interface, different
behaviour. [150](../../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md): a kernel socket silently
truncates a datagram that does not fit the buffer, while sing's packet readers over a stream detour
answer `io.ErrShortBuffer`; quic-go treats that as fatal and closes the transport. Seconds after an
h3 session is up WARP sends PMTU probes 1–10 bytes longer than 1452 — and every MASQUE h3 tunnel
through such a detour died; upstream `hysteria2` and `tuic` carry the same defect.
[157](../../TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.md): plain TCP survives parallel `Write`s
(`net.TCPConn` holds its own lock), while VLESS and sing-mux write the protocol header on the first
`Write` under a bare `bool`, and stream DNS from many goroutines sent it twice — `short read` up to
190 per second. The third item of the same contract is deadlines:
[146](../../TASKS/146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md) closed it in our MASQUE.

A register lesson: upstream tests on `net.Dial` and loopback cannot see such a defect by
construction — the kernel socket fulfils the contract itself. A new consumer of a connection through
`detour` is checked on three items — deadlines, a read into a short buffer, parallel writes — and
the stand goes through a stream detour, not a socket. The fix goes into the consumer or into a
wrapper that gives the detour-conn kernel semantics: libraries that break the `net.Conn` contract
are not forked for this.

### 158/160 — the per-packet cost depends on the hardware

[158](../../TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.md) came from KeenProxy: on a Keenetic a WG
tunnel at 300–400 Mbit/s bloated memory to ~300 MB — the `wireguard-go` of the 1.14 line carries a 64 KB buffer
with the packet through the queues. On 1.15 neither fix is needed: `sing-wireguard` came instead of it. Our first rework copied the packet into a small buffer only when
the queue was long: a measurement on a Mac M1 Pro showed the copy cost +7–8 % per packet. On the
NanoPi (Cortex-A55) the same copy came out at −3.7 to +0.9 % against the base — the slot stays in
cache — and the budget mechanism bought speed that the target device class does not have, at the
price of 8 MB and a counter on which review had already found a leak. The profile KeenProxy sent in
reply showed, besides, that we were fixing the smaller half: the largest spot was on the send side.
[160](../../TASKS/160-WG_DIRECT_SEND_COST/SPEC.md) was found by the same stand: a tunnel without
`detour` sent 22 % slower than the same tunnel through `detour` → `direct`. An extra layer does not
make a path faster, so the shorter path was doing extra work: the socket layer zeroed all 128
prepared messages after every send.

A register lesson: the per-packet cost of a patch is measured on the target hardware class, not on
the developer's machine — on M1 the sign can be reversed; variants are compared by a switch in one
binary, because relinking alone shifts the result by percents. And before the fix, take the
reporter's profile: it shows which half to fix.

### 161/162/163 — a wait that does not hear the client leave, and a removal that is not forever

Three entries in a row about one class: the server accepted TCP and went silent, and resources are
held without limit. [161](../../TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md): sing's HTTP client
stops waiting for the CONNECT reply only on context cancellation; closing the client connection
never reaches it — 768 attempts on the stand left 780 goroutines and 1546 fds.
[162](../../TASKS/162-HTTP_FORWARD_CLIENT_GONE/SPEC.md): while the proxy waits for the site's reply,
no one reads the client socket, and the client's departure goes unnoticed.
[163](../../TASKS/163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.md): the ACK wait between ClientHello pieces
listens only to the TLS config context, while the close on handshake timeout waits for that loop to
release the descriptor. In every case the departure arrives on one channel and the wait listens to
another.

[161](../../TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) was removed by sync
[166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166): `sing` started bounding CONNECT itself.
The tests were kept as guards of the upstream mechanism, and on sync
[171](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171) they stopped compiling — v1.14.7 removed
`HandshakeTimeout`; the patch was brought back. The return revealed that the deleted patch file had
also carried the code of another task: the [SPEC 138](../../TASKS/019-URLTEST/HISTORY.md#task-138)
translation of a destination refusal in the HTTP outbound was called only from `handshake_lx.go`,
sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) lost that part, and it never reached
a stable release. In v1.14.10 upstream reverted two more of its fixes that had arrived in lx.56 —
one of them partly closed [162](../../TASKS/162-HTTP_FORWARD_CLIENT_GONE/SPEC.md) on 1.14; the
register row [190](../../TASKS/190-UPSTREAM_1_14_10_REVERTS_WATCH/SPEC.md) tracks them.

A register lesson: for every network wait ask what will interrupt it if the peer is silent and the
client has left — and check that this signal reaches the wait. And a second one: removal is not the
end of an entry. Upstream may drop its fix in the next version; on removal the behaviour tests stay
as guards of the upstream mechanism, and before a patch file is deleted, check who else calls it.

## Maintenance notes

- **We have not filed upstream issues.** For [028](../../TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md)/[029](../../TASKS/029-ENDPOINT_DETOUR_START_ORDER/SPEC.md)/[030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md)/[039](../../TASKS/039-REPORT_ARCHIVE_ROTATION/SPEC.md)/[040](../../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md)/[041](../../TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)/[045](../../TASKS/045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.md) nothing
  was sent upstream — which means their removal condition is passive ("upstream
  one day on its own"), and we have to check it ourselves on every merge. If the policy
  changes, filing an issue would make the removal date predictable.
- **Fixes in a submodule are a separate case.** On 1.15 a part of [041](../../TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md),
  [069](../../TASKS/069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.md) and [195](../../TASKS/195-WG_WARP_SESSION_REFUSAL/SPEC.md) lives in the
  `sing-wireguard` fork, [040](../../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) in the `sing-tun` fork; on 1.14 the first
  three are in `wireguard-go`. There the removal happens not by an upstream merge but by a submodule version bump — and it
  is harder to notice (and an upstream gitlink bump coming the other way must not be accepted blindly on a merge,
  or the fix will silently roll back).
- **Field confirmation is part of the work.** A stand reproduces the mechanism, not
  the conditions, so a hotfix is considered closed either by a run on a device
  ([040](../../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) — by live recoveries), or by an owner's decision based on the fact of
  operation: [028](../../TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md)/[029](../../TASKS/029-ENDPOINT_DETOUR_START_ORDER/SPEC.md)/[030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md)/[041](../../TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) have long been in releases, and the tail of tasks `I`/`O`
  was closed this way on 2026-09-24.
- **A new hotfix is a task of its own.** A hotfix with its own cause gets its
  own number in `SPECS/TASKS/` and a register row that points at that task,
  even when the code sits next to an existing one: written into another task,
  it gets lost in that task's history. The number is given at once, together
  with the brief. A hotfix goes in as a branch of an existing task only when
  the cause is the same: [087](../../TASKS/086-UTLS_FORK/HISTORY.md#task-087) (Safari) is a branch of [086](../../TASKS/086-UTLS_FORK/SPEC.md) (Firefox), the second
  row of [161](../../TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) is the same handshakes without a deadline on other proxies.
  Neighbouring code, a shared file or a shared area are no reason. A fix of
  our own code found along the way goes into the history of the task where it
  was found.
- **A register row for every removal check.** The register is kept by checks,
  not by folders. Every upstream patch that is removed separately gets its own
  row with its own removal condition, even inside one task (the two rows of
  [161](../../TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md)). One check with several branches is one row ([054](../../TASKS/019-URLTEST/HISTORY.md#task-054): erasing history on
  TCP and UDP). A hotfix inside a feature task is marked as a hotfix in its
  row ([168](../../TASKS/019-URLTEST/HISTORY.md#task-168) in urltest).
- **In force from 2026-12-21.** Entries opened earlier under the "one area —
  one task" rule ([054](../../TASKS/019-URLTEST/HISTORY.md#task-054), [125](../../TASKS/019-URLTEST/HISTORY.md#task-125) and [168](../../TASKS/019-URLTEST/HISTORY.md#task-168) in the urltest history) are not moved into
  folders of their own; their register rows are split by checks. Owner's
  decision of 2026-12-21: [193](../../TASKS/193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.md) and [194](../../TASKS/194-CLASH_API_DELAY_CORE_CONTEXT/SPEC.md) were opened this way.
