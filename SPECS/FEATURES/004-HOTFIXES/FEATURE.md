# FEATURE 004 — HOTFIXES — what we fix behind upstream

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Process feature (ongoing work of the fork) |
| Build tag | — (the fixes are built into the core) |
| State | Live register |

The fork is not written from scratch — it builds on the SagerNet product. So part of
the work is not "add our own" but **fix what belongs to someone else**: upstream bugs
that hit our users are fixed here, because waiting for upstream costs more.

This brings an obligation an ordinary feature does not have: every hotfix is a patch
on top of someone else's base, and it must have a **shelf life**. While upstream
has not fixed the same thing, we hold the fix and pay for it on every merge;
as soon as it has, the fix must be removed, or it starts to conflict
or quietly diverge from the new logic.

So every entry carries a **removal condition**. The register of what has already been removed
and what to watch is [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.md).

## Promises

<!-- backfill 2026-07-31 · approved by the owner 2026-08-01 -->

- **P1. Every fix we hold has a removal condition.** A register entry without a
  removal condition is a debt without a due date: on every upstream merge we pay for the patch
  without knowing when to stop. The holder of the expectation is the fork maintainer.
  Witness: the case where, on a submodule bump or an upstream merge, the register
  row shows exactly what to check and when to remove the fix (010 was removed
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
  the case where a profile with ~20-30 pinged nodes stops
  without a 10-second hang. Mutation: removing the quiesce stage or the
  in-flight wake gate.
- **P5. A WG/AWG node with a dead path repairs itself — and fast.** If the
  flow state on the path has died (device sleep → stale NAT/DPI
  5-tuple), the node recreates its socket itself and recovers without a user
  reconnect: as a safety net on give-up (~90 s), early on a provably
  dead session (no keypair / handshake older than 180 s → ~15 s) and instantly
  on the consumer's event nudge (`RebindStaleEndpoints()` on device
  wake-up) *(v2, 2026-08-02 — extended after a field remainder, see
  HISTORY.md of task 041)*; in a healthy/sleeping state any trigger costs
  nothing; a pinned `listen_port` does not change (self-repair is then limited).
  Witness: the case where a node with a dead first socket recovers
  after give-up on its own; the case where a second give-up within the window does not cause a second
  recreation; the case where after device wake-up the node's ping
  is green within the first seconds, not in the second minute. Mutation: rebind without a port
  change when `listen_port` is not pinned; background polling/timer instead of
  event triggers; a nudge that wakes idle-sleeping nodes.

- **P6. The death of the system stack's acceptLoop is not fatal.** If acceptLoop
  dies because of outside interference with the listener fd (a real case — reload:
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
  that the TLS config was actually built.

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
  lives on IPv4: the v6 socket quietly does not open — as with EAFNOSUPPORT —
  instead of failing the whole `Open`, closing the already opened v4 socket and
  leaving the device with no sockets at all ("address family not supported by
  protocol" on every initiation). The port of the surviving socket is
  kept on degradation. Witness: the unit "v6 fails → v4 is alive and carries packets" (cross-
  platform) and a windows unit on WSAEINVAL (red on the base before the fix); the
  case where on the complainant's machine the tunnel comes up without changing the adapter
  settings. Mutation: returning the degradation filter to EAFNOSUPPORT alone;
  an unconditional `v4conn.Close()` in the v6 error branches; losing the port of the surviving
  socket on degradation.

- **P11. Stopping during startup does not bring down the process.** The daemon deliberately
  allows `CloseService` while `instance.Start()` is still running (a stop must not
  wait for a slow start), so `Box.Close` is legal at any point of
  `Box.Start` — and the WG/AWG endpoint must survive that: a start stage
  overlapped by a close either completes atomically and is immediately closed correctly,
  or cleanly refuses (`os.ErrClosed`), but does not touch the zeroed
  tun device. A double concurrent `Box.Close` is a clean refusal,
  not a double-close panic. Witness: a red/green unit "Close, then Start" on a
  nil-device harness (red = nil panic in the transport Start); a smoke test
  `Box.Start` ∥ `Box.Close` that sweeps the close across the whole start trajectory
  (without `-race`: the detector additionally sees three known upstream races outside
  WG — debugHTTPServer, the interface monitor, Router — they are outside the promise and
  documented in SPEC 072). Mutation: calling the transport `Start` outside
  `resumeMu`; returning the select-then-close idempotency of `Box.Close`.

- **P12. One dead detour node does not freeze the process's network machinery.**
  The dial of a WG bind through a detour is time-limited (`C.TCPTimeout`; the XHTTP dial
  parks itself until the HTTP layer has accepted the request body — SPEC 077, formerly
  the dial-context watchdog of SPEC 050): a half-dead node costs its
  endpoint a 15 s retry cycle, not an eternal grab of `connAccess` with the whole
  queue behind it (Send, Close, rebind). A FAILURE to bring a stream up (a
  RoundTrip error, non-200, a dead pooled XMUX conn) before the body is accepted fails the dial itself with the cause (SPEC 077), afterwards — tears the upload pipe itself: a blocked
  Write exits with the failure cause instead of hanging on a pipe nobody
  will read (the hole of the 2026-08-17 dump: the 050 watchdog was released on `created`,
  and `created` is also closed on failure). After the dial returns, the dial context
  has no effect on the conn — the `net.Dialer` contract the DNS transport pool relies on
  (SPEC 077). The life of a stream is not
  tied to the dial context: an expired dial deadline does NOT kill a live
  connection (otherwise — a reconnect cycle every 15 s), every packet-up upload POST
  is limited by its own budget, `Close` aborts hanging
  RoundTrips. The endpoint's reaction to pause events (`Down`/`Up`) runs
  outside the pause manager's lock — a subscriber stuck on device mutexes
  no longer stops delivery of pause/wake/network-change to the whole process;
  a burst of events converges to the last one (latest-wins), closing invalidates
  the queue. Witness: a red/green unit "a dial into a black hole returns
  within the budget and releases `connAccess`" (red = hangs forever);
  red/green units of raise failures and conn life (`raise_failure_test.go`: a raise
  failure fails the dial with the cause; the conn survives the dial deadline; a post is limited;
  Close tears a pending RoundTrip) and of the dial contract (`dial_ctx_contract_test.go`:
  cancellation right after return does not touch the conn; the dial waits for the body to be accepted;
  a half-alive node — an error from the dial at the deadline; a pool slot is handed back exactly once); units of the dispatch mechanics (does not block,
  latest-wins, invalidation by the close stamp); field dumps of 2026-08-12 and
  2026-08-17 as reference symptoms. Mutation: a dial under `connAccess` without
  a deadline; the raise error branch without breaking the pipe (only `setupReader`);
  returning XHTTP requests to the dial context; returning the conn from the XHTTP dial before
  the body is accepted (a watchdog outside the dial in any form — the DNS pool cancels the
  context before any bring-up); an unlimited upload POST; returning a
  synchronous `Down`/`Up` to the pause callback.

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
  or leave the watchdog on a successful connection (SPEC 161). The same goes for the SOCKS handshake, the `httpupgrade` exchange and the TLS handshake of ShadowTLS v3 on standard TLS: 15 s from the TCP setup with
  the node's server or cancellation by the caller, a `handshake timeout` error with `os.ErrDeadlineExceeded`,
  a successful connection without a watchdog. Witness: tests on loopback servers with a silent server,
  cancellation, an earlier caller deadline and a successful tunnel after the threshold.

**Non-promises:** removed and closed entries (010 — removed by upstream; 012 —
does not reproduce) carry no guarantees. Filing an issue with upstream is not promised —
the removal conditions are passive, checked by us on merges.

## Register

| Task | Symptom | Where the patch is | Removal condition | Status |
|---|---|---|---|---|
| [010](../../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) | A WG endpoint without `detour` cuts download on Android (0.44 Mbps) | submodule `conn/` | ✅ **done** — upstream `24ea133` | **REMOVED** |
| [028](../../TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) | Nested tunnels through `detour` do not work | `protocol/masque/outbound.go`, endpoint | Upstream itself sets `UDPFragmentDefault` for tunnel outbounds | holding; on Linux/Android in effect since sync 109 (before it the flag did not clear DF) |
| [029](../../TASKS/029-ENDPOINT_DETOUR_START_ORDER/SPEC.md) | An endpoint with `detour` is dead if the provider is declared later | `protocol/wireguard/endpoint.go` | ✅ cause eliminated — upstream `f39ab0e9` (lx.15). Remainder: upstream itself introduces early detour resolution with fail-fast | **partly removed** — we hold only the fail-fast |
| [030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md) | `box.Close()` hangs 10 s+ with ~30 nodes; a hung stop (issue #50) leaves no evidence | `box.go`, `route/reachability_common_lx.go`, `adapter/shutdown_quiesce_lx.go`, `protocol/wireguard/endpoint_quiesce_lx.go`, `transport/wireguard/endpoint_quiesce_lx.go`, `adapter/endpoint/manager_close_lx.go`; close watchdog — `common/lxclosewatch/`, `box_close_watchdog_lx.go` | Upstream introduces its own quiesce stage on shutdown and its own goroutine dump on a hung `Close` | holding; the pre-pass was restored 2026-10-23 by an explicit walk over endpoints (since lx.37 the pause broadcast did not do it — upstream `6364d9a5f`); the close watchdog was added 2026-10-23, has not fired in the field yet |
| [012](../../TASKS/012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/SPEC.md) | ↑517 ↓0, apps "hang" | — (no code) | — | closed: does not reproduce |
| [039](../../TASKS/039-REPORT_ARCHIVE_ROTATION/SPEC.md) | Report archives grow without limit — 427 MB / 575 folders in 19 days | `experimental/libbox/report.go` + a call in the OOM and crash paths | Upstream introduces its own report archive rotation | holding |
| [040](../../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) | The acceptLoop of the system stack silently dies from someone else's close of the fd → all new TCP gets an instant RST until the VPN is restarted (LxBox §047: "browser dead, QUIC alive") | fork `submodules/sing-tun` (`stack_system.go`: warn with errno + relisten with retries + a counter; `EMFILE` and the like — wait on the same listener) | Upstream makes acceptLoop resilient (or replaces the system stack mechanics) | holding |
| [041](../../TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) | WG/AWG nodes after device sleep are in ERR forever (dead 5-tuple), only a reconnect heals them; v2 — healing in ~90 s is read by the user as "went stale" | fork `submodules/wireguard-go` (`device/`: rebind on give-up + early on a stale predicate) + marker block `transport/wireguard/endpoint.go` + lx files `protocol/wireguard/`, `experimental/libbox/` (the `RebindStaleEndpoints` nudge) | Give-up/early triggers: upstream introduces its own bind recreation on a failed handshake cycle (watch the give-up branch of `device/timers.go` on submodule bumps). Nudge: upstream provides its own wake API | holding |
| [045](../../TASKS/045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.md) | A Trojan/VLESS node with `"tls": {"enabled": false}` brings down the whole process with a nil panic on the first dial (incl. a URL test) | `protocol/trojan/outbound.go`, `protocol/vless/outbound.go` (`// lx: tls-disabled-dialer`) | Upstream adds a nil gate when creating the TLS dialer (as vmess has) or changes the `NewClientWithOptions` contract; check both files on a merge | **removed** by sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26): upstream `ef408a1e1` brings the same nil gate byte for byte, `trojan/outbound.go` equals the upstream one |
| [046](../../TASKS/046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md) | A DNS server with `detour` to a dead outbound stops ALL forwarding: hijack DNS is queued synchronously from the stack's packet loop, and the queueing hangs in `ConnPool.acquireShared` until the DNS timeout on every unique query | `route/dns.go`, `route/router.go` (`// lx: dns-hijack-async`, semaphore 256 + go-wrap) | Upstream makes exchange queueing non-blocking (watch `Client.ExchangeAsync` / `ConnPool` on merges) | holding |
| [048](../../TASKS/048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md) | TCP that did not reach established (node silent/RST/timeout) brings down the whole process with a nil panic: `performHandshake` zeroes `ep.h` and releases the mutex before `Close()`, and the `handleConnecting` gate checks the state but not `h` | on the 1.15 line — none: the fork submodule `submodules/gvisor` is gone together with gVisor ([155](../../TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.md)); on the 1.14 line — the fork submodule `submodules/gvisor` ([Leadaxe/gvisor-lx](https://github.com/Leadaxe/gvisor-lx), `// lx:begin handshake-nil-guard`) | ✅ on the 1.15 line upstream removed gVisor; in its own stack `tun.Go` the defect class is absent (checked by code on 2026-11-05). On the 1.14 line: upstream adds a nil guard in `handleConnecting` or zeroes `h` under the same mutex hold as the state change; check on every `sagernet/gvisor` bump | **REMOVED** on the 1.15 line |
| [047](../../TASKS/047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md) | `ResetNetwork` over the command protocol (a WiFi↔LTE switch at tunnel start) brings down the whole process with a nil panic: the gate checks `Box() != nil`, but `Box` is published before `Start()` — the `NetworkManager` fields are not assigned yet | `route/network.go` (`// lx:begin early-rpc-guard`), `experimental/libbox/command_server.go` (4 gates on `Ready()`), new `daemon/started_service_ready_lx.go` | Upstream introduces a readiness gate on early command RPCs or stops publishing `s.instance` until `Start()` completes; check both files on a merge | holding |
| [050](../../TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) | A URL test on a half-dead `vless + xhttp + encryption` node hangs forever and **survives the core stop**: the XHTTP conn has no deadlines (`Set*Deadline` → `os.ErrInvalid`), `encryption.Handshake` works without a ctx, and `URLTestGroup.Close()` does not cancel a running run — zombies pile up with every restart, hold the whole outbound array (2806 nodes at 396–428 MB) and the group stops publishing measurements ("the ping got lost") | `transport/v2rayxhttp/conn.go` (deadlines; the ctx watchdog was removed by SPEC 077 — the dial parks until the body is accepted), `protocol/vless/lx_encryption.go` + one line in `protocol/vless/outbound.go`, `protocol/group/urltest.go` (child ctx + `cancel` in `Close`) — marker `// lx: 050` | Upstream provides a `net.Conn` with working deadlines in streaming HTTP transports and a cancellable urltest run lifecycle (`Close()` stops a running test); check `urltest.go` and the consumers of `NeedAdditionalReadDeadline` on merges | holding — the fix is in the tree, red/green verified by reverting; the read side of the `encryption` handshake is limited by `guardHandshake` (criterion 2 of SPEC 050), the `lx-test/zombie` stand is green — it was red on lx.36 and on the released `v1.14.0-lx.39`; a live node and a device run were not done, no complaints in the field — closed by the owner 2026-09-24 |
| [052](../../TASKS/052-NETSTACK_CONNECT_DEADLINE/SPEC.md) | TCP dials through an endpoint's own userspace stack (`tun.Go` from sing-tun: WG/AWG, openvpn, openconnect, MASQUE, tailscale, tailcat) are the only class of dial paths without a timeout: on a quiet black hole (Wi-Fi cut UDP, a dead node) every dial silently hangs for the stack's SYN schedule (~63 s by the sing-tun constants; ~127 s of gVisor backoff on 1.14; domains — up to N times that), the group has nothing to react to; the field dump — 16 dials parked in `DialTCPWithBind` | `transport/device/connect_deadline_lx.go` (`ConnectContextLx`: budget + rationale) + 2-line seams before the stack's `DialTCP` in `transport/device/stack.go` (openvpn, openconnect, MASQUE), `transport/wireguard/device_stack.go`, `protocol/tailscale/endpoint.go`, `protocol/tailscale/tailcat_outbound.go` (marker `// lx: SPEC 052` everywhere): a one-shot connect deadline `C.TCPTimeout` (15s = the probe budget), dies with the connect through `defer cancel()` | Upstream limits the stack connect itself (watch the `DialTCP` calls of `tun.Go` and the SYN schedule in `stack_go_dial.go` on merges) | holding — stand (1.14, gVisor): blackhole `2m7.065s`→`15.050s`, warm/wake not affected; on 1.15 — the blackhole unit test through `transport/device` (15 s) |
| [053](../../TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.md) | REALITY nodes on an Xray server ≥ v26.7.11 **silently** go to the decoy site instead of the tunnel: the server there requires `minClientVer` ≥ 26.3.27 by default, while upstream announces a hard-coded version (`1.8.1` since 2023, `1.8.2` since 2026-11-14); the refusal gives no error (the pass-through to `dest` is deliberate, so a prober cannot tell REALITY by the shape of the refusal) | `common/tls/reality_client.go` (`// lx: SPEC 053`) — three bytes `SessionId[0..2]` = `26, 3, 27` | Upstream itself raises the constant (or starts taking it from the build version); the file is an upstream one and is touched actively (kTLS/ECH/TLS spoof) — check on every merge, a conflicting change silently removes the edit | holding — field ✅ 2026-09-13 on the SPEC 083 stand (v26.7.11: `26.3.27` passes, `1.8.1` is cut off) |
| [083](../../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-083) | REALITY nodes on an Xray server ≥ v26.9.8 **silently** go to the decoy site (`reality verification failed`): the server (`XTLS/REALITY@8cdf7bf`) requires the key_share `X25519MLKEM768` before X25519, while upstream itself cuts the hybrid out of the ClientHello (a crutch for utls 1.7.2) | `common/tls/reality_client.go` (`// lx: SPEC 083`) — the filter is removed, `AuthKey` by `Ecdhe`, on nil — `MlkemEcdhe` | Upstream removes the filter itself (issue #4520); check on a merge that the **unconditional** filter has not come back (after [089](../../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089) the filter is in the file — under `key_share: classical`; guard `TestLxRealityKeyShareDefaultKeepsHybrid`) and that `HelloChrome_Auto` carries the hybrid before X25519 | holding — DEVICE-VERIFIED on the stand (v26.9.9 passes, v26.7.11/v26.7.28 without regression); non-chrome fingerprints do not carry the hybrid in `metacubex/utls` — `firefox` is closed by the fork [086](../../TASKS/086-UTLS_FORK/HISTORY.md#task-086), `safari` — [087](../../TASKS/086-UTLS_FORK/HISTORY.md#task-087); `edge`/`ios`/`android`/`360`/`qq` — by the owner's decision stay, substituted in the apps |
| [084](../../TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md) | Switching a nested selector (Clash API / `SelectOutbound`) with a live connection through an outer group (DoH with `detour`) — an ABBA deadlock of `interrupt.Group`: the inner group's `Interrupt` holds its lock and closes the outer's wrapper, the DoH `Close` holds the outer and waits for the inner; after that every new conn through the group hangs in `NewConn` — traffic is dead until restart (issue #20, OpenWrt `lx.35`: 67 goroutines in `Mutex.Lock`). **Our regression** since `lx.25`: the inbound wrapper 064 v2 gave a second lock order, upstream does not have it | `common/interrupt/group.go`, `common/interrupt/conn.go` (`// lx: SPEC 084`) — under the lock only the entry removal, the underlying `Close` after `Unlock` | Upstream itself moves `Close` out from under `access` or the inbound wrapper 064 v2 goes away; on every merge check that `Interrupt` and the three `Close` do not hold the lock for the duration of the underlying `Close` | **removed** by sync 109 (2026-09-28): upstream accepted the same fix (`0ed951aa0`), `group.go` and `conn.go` equal the upstream ones, none of our 084 code is left in them |
| [085](../../TASKS/085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md) | socks5 outbound: TCP works, UDP **silently** does not with servers that answer UDP ASSOCIATE with BND.ADDR `0.0.0.0`/`::` (typical for public proxies; Cultsonfire's report 2026-09-14, the same proxies work in Xray). The sing client (`protocol/socks/client.go:161-167`, v0.9.0…v0.9.3, upstream `dev` too) dials the relay at this address as is, and for Go an unspecified host = the local system — datagrams go to `127.0.0.1`, no error | `protocol/socks/udp_associate_lx.go` (new: `relayDialer` — a dialer wrapper for `socks.NewClient`, intercepts the relay's UDP dial; we do not copy sing code, the handshake stays in the library) + `protocol/socks/outbound.go` (`lx:begin socks-udp-bind`, one seam in `NewOutbound`, +5 lines) — an unspecified/empty BND.ADDR → the server address from the config with the port from the reply (as Xray, `proxy/socks/client.go:97-100`); port 0 — an error; only `version: 5` | Upstream sing starts normalizing `response.Bind` in `Client.DialContext` — the guard `TestLxUpstreamSocksClientDialsUnspecifiedBind` will fail on a sing bump; then remove the seam, the file and the tests. **Watch** the contract: the relay is dialed through the passed dialer with the raw BND.ADDR (`client.go:162`) — if sing starts dialing bypassing the dialer, the fix falls off silently; caught by `TestLxRelayDialerNormalisesBind`. On a merge of `outbound.go` — the seam is in place (`TestLxNewOutboundUDPThroughUnspecifiedBind`) | holding (`lx.39`, task C) — a red/green unit (a recording dialer, the contract with sing) + a live round trip through a real `NewOutbound`, `-race`; on the reporter's nodes: the chosen one has BND `0.0.0.0` (fixed by address), but the server's UDP relay is dead for any client — the remainder of the complaint is server-side; TUN → socks UDP on an AVD confirmed by STUN; through a `detour` WARP MASQUE not checked. **Removed 2026-12-14**, after the lx.56 release: upstream closed it with the sync of 2026-12-13: sing [`d8ca16fe2`](https://github.com/SagerNet/sing/commit/d8ca16fe28c6f52beed3007e86fa6589af4419f6), bumped by [`4226bb92c`](https://github.com/SagerNet/sing-box/commit/4226bb92c3619ed7b0a877683c01a7a516dfe020) — done differently with the same effect, port 0 is no longer an error ([§6](../../TASKS/085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md#6-closed-upstream)); the seam and the patch file are gone, the behaviour tests stay |
| [086](../../TASKS/086-UTLS_FORK/HISTORY.md#task-086) | REALITY nodes with `fp=firefox` on Xray ≥ v26.9.8 **silently** go to the decoy site (`reality verification failed`) even after 083: the hybrid key_share `X25519MLKEM768` exists only in the chrome presets of `metacubex/utls` v1.8.7, `HelloFirefox_Auto` there = Firefox 120 without the hybrid; metacubex does not carry Firefox 148 (issues closed, external PRs not accepted), upstream sing-box sits on the same library; providers hand out `fp=firefox` right in the link (singbox-launcher#124) | the fourth fork submodule `submodules/utls` = [Leadaxe/utls-lx](https://github.com/Leadaxe/utls-lx): metacubex/utls `v1.8.7` + two cherry-picks from refraction — `fc716b2` (the `HelloFirefox_148` preset + reuse of one X25519 key in the hybrid and classical key share entries) and `ddebe39` (reuse through byte markers); no own library edits, the only conflict is the import block; a `replace` in `go.mod` (`lx:begin utls-firefox148`), the module path is unchanged — the `badtls`/`ktls` linknames resolve; guard `common/tls/utls_firefox148_lx_test.go` (`"firefox"` = Firefox 148; the hybrid before X25519 exactly once for `chrome`/`firefox`; reuse + the `AuthKey` contract 083) | metacubex releases a tag with Firefox 148 and reuse, or upstream sing-box moves to a library that has it — remove the `replace` and the submodule (`"firefox"` already points to `HelloFirefox_Auto`). Until then every bump of `metacubex/utls` in upstream = moving the fork's `lx` branch to the new tag with the same commits — since [087](../../TASKS/086-UTLS_FORK/HISTORY.md#task-087) there are three of them (runbook §1.1); the guard test fails if the `replace` slides to bare metacubex | holding — stand on the Mac 2026-09-16 (Xray v26.9.9: `fp=firefox` 204, the core before the fix — `reality verification failed`; v26.7.28/v26.7.11 and `chrome` without regression; the control with dest `www.cloudflare.com` — 204); both AARs — dry run `lx-release` ✅; field ✅ the node of the singbox-launcher#124 reporter through the launcher (lx.1 — failed, lx.2 — 204); released in v1.14.1-lx.2; remainder — the AAR on an AVD (LxBox after the bump) |
| [087](../../TASKS/086-UTLS_FORK/HISTORY.md#task-087) | REALITY nodes with `fp=safari` on Xray ≥ v26.9.8 **silently** go to the decoy site (`reality verification failed`) even after 086: in `metacubex/utls` v1.8.7 `HelloSafari_Auto = HelloSafari_16_0` — it has no hybrid key_share `X25519MLKEM768`; the fingerprint comes from the subscription, the user does not change it | the same fork submodule `submodules/utls` ([Leadaxe/utls-lx](https://github.com/Leadaxe/utls-lx)) — the third `cherry-pick -x` from refraction: `aa6edf4` "feat: add safari 26.3" (`HelloSafari_Auto = HelloSafari_26_3` + the preset, +110 lines); no conflicts, the preset does not use key reuse, still no own library edits; in the core — only the gitlink, the `replace` and the `"safari"` mapping did not change; the guard `common/tls/utls_firefox148_lx_test.go` extended (`safari` = Safari 26.3; the hybrid before X25519 exactly once for `chrome`/`firefox`/`safari`) | metacubex releases a tag with Firefox 148 + reuse **and** Safari 26.3, or upstream sing-box moves to a library that has them — remove the `replace` and the submodule. Until then every bump of `metacubex/utls` in upstream = moving the fork's `lx` branch to the new tag with the same **three** commits (runbook §1.1); the guard test fails if the `replace` slides to bare metacubex | holding — stand on the Mac 2026-09-16 (Xray v26.9.9: `fp=safari` 204 ×3, the lx.2 core — `reality verification failed` ×3; v26.7.28/v26.7.11 — 204, `chrome`/`firefox` without regression); released in v1.14.1-lx.3; remainder — the AAR on an AVD (LxBox after the bump) |
| [088](../../TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.md) | REALITY nodes **silently** ignore `fragment` / `record_fragment`: `RealityClientConfig.ClientHandshake` builds `utls.UClient` on the bare connection, bypassing the `tlsfragment` wrapper of the uTLS client; the default of [060](../../TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) did not reach REALITY. After 083 the ClientHello = 1720–1885 bytes, two TCP segments — on the LxBox #142 reporter's network it is lost | `common/tls/utls_client.go` (`wrapClientConn`, `// lx: SPEC 088`), `common/tls/reality_client.go` (`prepareClientHello` — a wrapper before `utls.UClient`) | Upstream routes fragmentation through REALITY itself — remove the helper in favor of its form. Check on a merge: `utls.UClient(` in `reality_client.go` receives the result of `wrapClientConn`, not the input `conn`; guard `TestLxRealityClientHelloGoesThroughFragmentConn` | holding — guards green, red-check passed, `lx-build` ✅ (2026-09-17); released in v1.14.1-lx.4; the field run on the #142 network is ahead — fragmentation there may not help |
| [089](../../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089) | *(an option, the counterweight of 083)* There is no way to bring back the classical REALITY ClientHello on a single node: 083 removed the upstream filter of `X25519MLKEM768` entirely, while networks where the two-segment hello is lost require a per-node choice; `fp=edge` gives the effect as a side effect | `option/tls.go` (`reality.key_share`), `constant/tls.go`, `common/tls/reality_client.go` (`// lx: SPEC 089`: `classical` = Build → filter → Build, `hybrid` = a share check) | Not a hotfix — nothing to remove. Guard: the filter only under `case C.RealityKeyShareClassical`, an unconditional one will fail `TestLxRealityKeyShareDefaultKeepsHybrid`; if an upstream option of the same meaning appears — move to its name | holding — guards green, `lx-build` ✅ (2026-09-17); released in v1.14.1-lx.4; remainder — wiring in LxBox/the launcher, the stand per 083 §2 |
| [090](../../TASKS/090-REALITY_SHORT_ID_OVERFLOW_PANIC/SPEC.md) | A REALITY `short_id` longer than 16 hex characters brings down the **whole process** with the panic `index out of range [8] with length 8` instead of a config error — in both the client and the server: `hex.Decode` writes `len(src)/2` bytes into `dst` without checking its capacity, so the write goes out of the `[8]byte` bounds **inside** `hex.Decode`, and the upstream check `decodedLen > 8` that follows is dead (control never reaches it). The code is upstream's, as old as REALITY (2023-02/03), and is verbatim the same in the current `upstream/stable`. An odd length and non-hex are caught by `hex.Decode` itself with an error — only the length is vulnerable | `common/tls/reality_client.go` + `common/tls/reality_server.go` (`// lx: SPEC 090`) — a `len(short_id) > 16` check **before** `hex.Decode`, the error text is upstream's (`invalid short_id`, on the server `invalid short_id[<i>]: <value>`); the dead check after decoding is removed | Upstream adds a length check before `hex.Decode` (or switches to `hex.DecodeString` + `len`) in both files. The files are upstream's and are touched actively (kTLS/ECH/key_share) — check the marker `// lx: SPEC 090` on every merge, a conflicting rewrite of the block will silently remove the patch | holding — red/green units in `common/tls/reality_client_lx_test.go` (`TestLxRealityShortIDTooLongRejected`, `TestLxRealityServerShortIDTooLongRejected`): before the fix both brought down the test process with a panic in `hex.Decode`, after — 18 hex → `invalid short_id`, 16 hex/empty → ok, `"abc"`/`"zz"` → `decode short_id`. Found by the DRIFT inventory of the LxBox contract on the pin `v1.14.1-lx.4`; the apps (LxBox §343, the launcher) discard such a value themselves, so their users were not hit |
| [091](../../TASKS/091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.md) (§1) | A `tuic.udp_relay_mode` with a typo silently means `native`: the upstream `switch` has no `default` branch, so `"qiuc"`, `"Native"`, `"udp"` and any other value pass as the documented default, and a user who misspelled `quic` gets the wrong UDP relay mode and no signal about it. The neighbouring option `congestion_control` with a typo gives the error `unknown congestion control algorithm: <value>` (from `sing-quic`) — the behaviour diverges inside one outbound. The upstream documentation knows exactly two values. The code is upstream's, the `switch` without `default` has been there since the tuic outbound appeared | `protocol/tuic/outbound.go` (`// lx: SPEC 091`) — a `default` branch with `unknown udp_relay_mode: <value> (expected native or quic)`; `""` is still `native`, the conflict check with `udp_over_stream` stays above | Upstream adds a `default` to the `switch` (or value validation in `option`). The file is upstream's — check the marker `// lx: SPEC 091` on every merge: a conflicting rewrite of the block will silently bring the quiet default back | holding — units `protocol/tuic/udp_relay_mode_lx_test.go` (`TestLxTUICUnknownUDPRelayModeRejected`, `TestLxTUICKnownUDPRelayModesAccepted`, `TestLxTUICUDPOverStreamConflictStillWinsOverTypo`), red-check passed — before the fix `"qiuc"` was constructed without an error. Found by the DRIFT inventory of the launcher contract (DRIFT 131 §8.3) |
| [092](../../TASKS/092-INIT_ERROR_NAMES_TAG/SPEC.md) | A `box.New` refusal on a config names the element **only by index**: `initialize outbound[0]: invalid short_id`. The consuming apps (LxBox §455, the launcher, `lxd apply`) show the core's text verbatim, and the user has a hundred nodes in a subscription, identified by tags, not numbers — by index they cannot find which node to fix. Meanwhile the type and tag in each of the six initialization loops are **already computed** nearby, for the logger name (`outbound/vless[proxy-de-1]`), and the error simply does not use them. The code is upstream's, the error form has not changed since the managers appeared | `box.go` (`// lx: SPEC 092`, six lines) — the tail ` <type>[<tag>]` before the colon in all six indexed loops (DNS server, endpoint, inbound, service, outbound, certificate provider): `E.Cause(err, "initialize outbound[", i, "] ", outboundOptions.Type, "[", tag, "]")`. The upstream prefix `initialize <kind>[<i>]` is kept verbatim — existing parsers may match on it; errors inside constructors are untouched | Upstream includes the type and/or tag in the `box.New` initialization error text (in any form — a tail, a prefix, a struct field). The file is upstream's and carries the seams of other SPECs — check the marker `// lx: SPEC 092` on every merge: a conflicting rewrite of the loop will silently bring back the bare index | holding — guard `lx-test/initerr/init_error_names_tag_lx_test.go` (`with_utls`): outbound `vless` with a tag → `initialize outbound[0] vless[proxy-de-1]: `, without a tag → `outbound[0] vless[0]`, inbound `mixed` → `initialize inbound[0] mixed[in-local]: `; red-check passed — before the fix all three gave the bare index. A wish from LxBox of 2026-09-18 after accepting lx.5 |
| [093](../../TASKS/093-GRPC_SERVICE_NAME_CUSTOM_PATH/SPEC.md) | The gRPC transport cannot do a **multi-segment** path: `service_name: "a/b"` goes on the wire as `/a%2Fb/Tun`, and an Xray server whose `serviceName` is given in the absolute-path form (`"/a/b/Tun"` — the documented Xray convention, the path comparison is strict) answers `v2ray-grpc: unexpected status: 404 Not Found`. The form `/a/b/Tun` did not exist for us at all: the leading `/` was simply escaped together with the whole name. A launcher request #130 (2026-09-18), the same class of complaints was handled on 2026-09-03 | `transport/v2raygrpclite/client.go` + `transport/v2raygrpclite/server.go` + `transport/v2raygrpc/custom_name.go` (`// lx: SPEC 093`) — the path and the stream name are taken from the fork-native helper `common/grpcname` (a verbatim port of Xray's `getServiceName`/`getTunStreamName`): a leading `/` = custom path (per-segment `PathEscape`, the last segment = the stream name, the tail `\|…` dropped), without a leading `/` — byte for byte the old behaviour. No options were added, no validation — the form is set by the content of `service_name`, as in Xray | Upstream accepts the custom path convention (or an equivalent — any way to set a multi-segment path) in `v2raygrpclite`. The files are upstream's — check the marker `// lx: SPEC 093` on every merge: a conflicting rewrite of the path line will silently bring back `%2F` and 404 against Xray. The helper `common/grpcname` is a fork-native package, not subject to removal (after the patch is removed it will simply stay unused) | holding — guards `transport/v2raygrpclite/service_name_lx_test.go` (an h2 stand "lite client → lite server" on loopback + the path on the wire), `common/grpcname/grpcname_test.go` (a table unit over all of §1.1) and `transport/v2raygrpc/custom_name_lx_test.go`; red-check passed — before the fix `/a/b/Tun` gave "bad path". ⚠️ Not run against a **live Xray** (checked against the Xray/grpc-go sources, SPEC §1.0); released in `v1.14.1-lx.8`, no complaints — closed by the owner 2026-09-24 |
| [060](../../TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) | A TLS outbound (VLESS/trojan/vmess/anytls/shadowtls/http/masque h2) through `detour` silently does not come up on some relays: `tls handshake: EOF` after 12–17 s or a foreign key. The relay (Xray `sniffing.destOverride` without `routeOnly`) reads the SNI from the ClientHello and routes the connection by that name; a ClientHello cut into TLS records is not parsed by the sniffer. The cause is **outside the core** — the setup of someone else's relay; the route action `tls_fragment` does not reach the inner dial. Until 2026-11-12 it was explained by a PMTU hole — see the HISTORY of the task | `common/tls/client.go` (`// lx: SPEC 060`) — `record_fragment` is enabled by default when `DialedThroughDetour`; +1 field in seven protocol outbounds | Removed together with the implementation of [019-SNIFF_GUARD](../019-SNIFF_GUARD/FEATURE.md) (task 060 was rewritten 2026-11-13): in the new model there is no default, protection is enabled explicitly. Until then — the files are upstream's, check on every merge. An explicit `"record_fragment": false` — opting out of the default ([156](../../TASKS/156-RECORD_FRAGMENT_EXPLICIT_FALSE/SPEC.md)). Since [165](../../TASKS/073-CHAIN/HISTORY.md#task-165) the node's packet-level `fragment` split on a connection without a kernel socket is removed by the filter `lx.detour.strip`; it does not touch `record_fragment` | holding until 019 is implemented — matrix 38/38 on live nodes |
| [064](../../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) | `interrupt_exist_connections` of `selector` is dead for user traffic: switching a node inside the group does not break active connections, the old node lives until its timeout, only Stop/Start helps. `urltest` does not have the bug. The defect is upstream's and as old as the feature itself (`c320be75a`, 2023-09-15, v1.10.0); filed twice in upstream (issues #4281, #2625), the fix PR #4285 stalled with a bloated diff | Was: `protocol/group/selector.go` — a wrapper of the inbound conn in `interruptGroup` (`NewConn`/`NewSingPacketConn`, the approach of PR #4285) and a port of `SingPacketConn` in `common/interrupt`. Now there is no code of ours | Done: upstream `03335338a` (v1.14.4) removed `Selector.NewConnection`/`NewPacketConnection`, the router expands groups and attaches the connection through `AttachConnection` | removed — the insertion went away with the v1.14.4 sync, `SingPacketConn` deleted 2026-11-12; guard `interrupt_selector_lx_test.go` |
| [069](../../TASKS/069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.md) | Windows: the default adapter is outside the v6 stack (the "IP version 6" checkbox cleared — a typical corporate/"optimized" machine) → `IPV6_UNICAST_IF` gives WSAEINVAL on every bind, `Open` closes the already opened v4 socket, `BindUpdate` has by then closed the old bind — a device without sockets, **all** WG/AWG endpoints dead from the start ("address family not supported by protocol"); the SPEC 041 rebinds hit the same wall | fork `submodules/wireguard-go` (`conn/bind_std.go` + `conn/lx_family_{default,windows}.go`, `// lx: SPEC 069`) | Upstream teaches `Open` to survive a per-family bind failure wider than EAFNOSUPPORT (or stops dropping the neighbouring socket); watch the error handling around `listenNet` in `conn/bind_std.go` on every submodule bump — a rewrite of the block will silently remove the patch | holding — units green (darwin `-race`), windows cross-build/vet clean; not run on the reporter's machine, in the field since `lx.27-rc.1` without complaints — closed by the owner 2026-09-24; sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166): upstream `afd160a` closed the port overwrite, our substitution is removed; the Windows predicate and the nil guard are held |
| [072](../../TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md) (absorbed 070 + 071) | A family of field failures in the WG endpoint lifecycle, three dumps: (1) a stop during a long start brought down the process with SIGSEGV (`CloseService` concurrent with `Box.Start`, nil tun device); (2) a half-dead detour node (VLESS+XHTTP) froze the process's network machinery for tens of minutes — a dial without a deadline in an unread upload pipe under `connAccess`, pause callbacks under a `sing` lock; (3) on rc.2 with both fixes — a 38-minute freeze again: the raise error branches closed `created` (the 050 watchdog was released) without breaking the pipe, and the 15 s dial deadline, riding on the request ctx, tore live detour conns (a reconnect cycle that multiplied entries into the hole); only a force-stop heals it | `protocol/wireguard/endpoint.go` + `box.go` (`// lx: SPEC 070`: `Start` under `resumeMu` + a `closing` gate, CAS in `Close`), `transport/wireguard/client_bind.go` + `endpoint.go` (`// lx: SPEC 071`: a `C.TCPTimeout` deadline on the dial + async latest-wins pause dispatch), `transport/v2rayxhttp/conn.go` (`// lx: SPEC 072`: `fail()` tears the upload pipe on a raise failure; conn-scoped request ctx; a per-post packet-up budget; `Close` tears a pending RoundTrip) | Mechanism 1: upstream serializes the lifecycle (watch the locks around `instance.Start()` in `daemon/started_service.go`). Mechanism 2: upstream limits the dial in `connect()`; `sing` stops calling pause callbacks under `d.access` (watch on bumps). Mechanisms 3–4 — a permanent contract of the fork-native package `v2rayxhttp`, no removal (the invariants are pinned by `raise_failure_test.go`) | holding — red/green units of all four mechanisms + `-race` suites green; not run on the dump's profile, in the field since `lx.27-rc.4` without complaints — closed by the owner 2026-09-24; 3 more upstream races without crashes live in the start/close window (see SPEC 072) |
| [111](../../TASKS/111-TAILSCALE_CONTROL_NOISE_443/SPEC.md) | A Tailscale node behind DPI is without contact with the coordinator for ~15 min after every start (console: offline; the exit node lives on the old map through DERP): the channel to port 80 freezes after `Upgrade`, tailscale sends requests into the same dead socket and switches to 443 only when the OS closes the socket | `protocol/tailscale/control_https_lx.go` (new file): `TS_FORCE_NOISE_443=true`, if not set explicitly | tailscale breaks the connection on a long-poll timeout, or switches to 443 itself, or sing-box provides a coordinator transport option (check on a `sagernet/tailscale` bump) | holding — unit green; a field check on a router after rollout |
| [113](../../TASKS/113-TAILSCALE_ALWAYS_DERP_REBIND_LEAK/SPEC.md) | `TS_DEBUG_ALWAYS_USE_DERP=true` + any magicsock `Rebind()`: the previous stub socket is not closed, the wireguard-go receive goroutine hangs, `device.Close()` waits for it forever — lxd Stop/Apply do not return | no patch (it would need a fork of `sagernet/tailscale` or an lx option `force_derp` in the endpoint) | tailscale upstream closes the previous pconn in the `debugAlwaysDERP()` branch of `bindSocket` (check on a `sagernet/tailscale` bump) | **not planned** — do not use the variable on stands with a regular Stop/Apply |
| [130](../../TASKS/130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC/SPEC.md) | Windows 7: the core since lx.14 does not start — `watch registry key …Tcpip\Parameters\Interfaces: The parameter is incorrect` ([issue #38](https://github.com/Leadaxe/sing-box-lx/issues/38)): the upstream DNS watcher of sing-tun `bca4bf0` registers `RegNotifyChangeKeyValue` with `REG_NOTIFY_THREAD_AGNOSTIC` (Win8+) | fork `submodules/sing-tun` (`monitor_windows.go`: a fallback without the flag + registration on a pinned thread, `// lx: SPEC 130`) | Upstream sing-tun stops requiring the flag or sing-box builds drop Win7 | **removed** by sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26, the owner's decision): upstream sing-tun `0f4b046` deleted the registry watcher, the fork's `monitor_windows.go` equals the upstream one, nothing to patch |
| [136](../../TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md) | `Box.Start` takes 10–16 s at the `Started` stage ([issue #49](https://github.com/Leadaxe/sing-box-lx/issues/49)): the upstream `ReferenceManager.Start` synchronously calls `update()` → `SetKeepIdleConnections(false)` on an unused mux outbound → sing-mux `Client.CloseIdleConnections` → `c.access.Lock()`, and the lock is held by a URL test from `PostStart` — `Client.offer` does not release `access` for the whole `offerNew()` (a network dial); the core start waits for someone else's handshake | `route/reference.go` (`// lx: SPEC 136`: the first `update()` in a goroutine before `loop()`, `update` stays single-threaded) | Upstream stops calling `update()` on the start path **or** sing-mux stops holding `access` over `offerNew()` | holding; a red/green unit + `-race`; not run on the reporter's device |
| [139](../../TASKS/139-CONNECTION_TEST/SPEC.md) | A data race on the `selectedOutboundTCP/UDP` of a urltest group: `performSelectionUpdate` writes under `updateAccess`, while `Select`/`Now`/`References` read without a lock (upstream); after SPEC 136 the first `update()` runs in a goroutine, and `References` hits the race at start — the SPEC 139 stand under `-race` is red on criterion 9 | `protocol/group/urltest.go` (`// lx: SPEC 139`: the fields are read through `selectedLx()`, written through `setSelected*Lx()` under a separate `selectedAccess sync.RWMutex` — readers do not wait for a probe under `updateAccess`), helpers in `urltest_selected_lx.go` | Upstream protects the `selectedOutbound*` reads with a lock or an atomic | **removed** by sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26): upstream `37fffa325` made `selectedOutboundTCP/UDP` atomics, `selectedAccess` deleted, `selectedLx`/`setSelected*Lx` are wrappers over `Load`/`Store` |
| [147](../../TASKS/147-CACHEFILE_RELEASE_TAKEOVER/SPEC.md) | A start after a hung stop fails with `initialize cache-file: timeout` ([issue #61](https://github.com/Leadaxe/sing-box-lx/issues/61)): the upstream `cachefile` holds `cache.db` until the last step of `Scope.Close` (the first internal service — closed last), bbolt holds a `flock` on its own open file description, and a second `Open` in the same process conflicts; a hung Box of the same process (LxBox, a consequence of 146) holds the file forever, the new one waits 10 s and fails, self-repair does not cure the lock | `experimental/cachefile/release_lx.go` (new: an idempotent `Release()`, a process registry by path, interception before `bbolt.Open`, seeding of the FakeIP metadata), `// lx: SPEC 147` insertions in `cache.go` (`releaseState`, `scope.Add(c.Release)`, a `released` flag in `view`/`batch`/`update`/`resetDB`) and `fakeip.go` (`FakeIPMetadata`/`FakeIPReset`); `box.go` untouched | Upstream stops holding `cache.db` until the end of `Scope.Close` (releases the file before the components or gives cachefile its own takeover) **or** gives `bbolt.Open` a path without waiting on a lock from the same process; on a merge a conflict in cachefile `Start`/`start` — check against SPEC §2 | holding; five units under `-race`, the package is in lx-ci; not run on a device; sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166): the FakeIP half (flushing and seeding of the metadata) is removed — upstream `e13e6ce67` writes the metadata synchronously and does not erase it on read; the `cache.db` takeover is held |
| [150](../../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) | `hysteria2`/`tuic` through a streaming `detour` (vless UDP/XUDP over ws, gRPC, XHTTP): quic-go reads a datagram into a 1452-byte buffer and closes the transport on any read error other than a temporary one and `EMSGSIZE`; a kernel socket silently truncates a longer datagram, while the sing readers (`vless.PacketConn.Read`, `XUDPConn.ReadPacket`) return `io.ErrShortBuffer` — a server PMTUD probe or a datagram with an obfuscation header beyond 1452 kills the session. The same defect in our `masque` h3 was measured on a stand 2026-11-01 (twelve WARP probes of 1453–1462 bytes); for hysteria2/tuic derived from the code, there was no live server behind a relay | `protocol/hysteria2/outbound.go`, `protocol/tuic/outbound.go` — one line each `Dialer: lxdatagram.Dialer(outboundDialer, logger)` (`// lx: SPEC 150`); the logic is in `common/lxdatagram` (a kernel socket passes through untouched, a streaming conn is read into a 65535 buffer and truncated to the caller's buffer) | Upstream (sing-quic or quic-go) starts surviving `io.ErrShortBuffer` on a detour conn — either `qtls.Dial`/`CreateTransport` wrap the conn themselves, or `Transport.listen` stops closing on it; on a merge check the marker in both `outbound.go` and the read in `basicConnectedConn.ReadFrom` | holding; units `common/lxdatagram`, red/green on the `masque` path; `protocol/hysteria2` and `protocol/tuic` added to lx-ci; not run against a live hysteria2/tuic server behind a relay |
| [152](../../TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.md) | A tunnel (`masque`, `trusttunnel`, `hysteria2`, `tuic`) with a `detour` to a selector stays on the old node after the selection changes, while the session is alive: the session's underlay is dialed in the context of the first user connection, the router marked it external, and a selector without `interrupt_exist_connections` does not break it. Upstream closed this for mux/anytls/ssh/snell (`ContextForMultiplexSession`), for hysteria2/tuic — not; our masque/trusttunnel repeated the pattern. WG/AWG are not affected (the bind dials from its own context) | `common/dialer/session_lx.go` (`NewSessionDialerLx`), a wrapper inside `lxdatagram.Dialer` (the hysteria2/tuic seam is the SPEC 150 line, no new edits in upstream files), the constructors of `protocol/masque` and `protocol/trusttunnel` | Upstream applies `ContextForMultiplexSession` to the hysteria2/tuic underlay — remove the seam in `lxdatagram.Dialer`; masque/trusttunnel — our code, stays | holding; units `common/dialer`, `common/lxdatagram`; a live stand for a node change was not run |
| [157](../../TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.md) | A `tcp` DNS server with a `detour` through a proxy loses queries in bursts — in the log series of `dns: short read` up to 190 per second ([issue #77](https://github.com/Leadaxe/sing-box-lx/issues/77)): streaming DNS is written into one connection from many goroutines without a lock on both sides of the tunnel, and the VLESS / sing-mux proxy connections (and shadowsocks on the client) write the protocol header in the first `Write` under a bare `bool`. The client (`queryMultiplexer.exchangeAsync`) sends the request header twice — the stream breaks silently (`EOF`); the server (`HandleStreamDNSRequest`, replies from `go writeStreamResponse`) sends the reply header twice — the client reads length 0, which is the `short read` | `dns/transport/multiplexer.go` (`// lx: SPEC 157`: `writeAccess` in `multiplexConn`, `options.write` under it); `protocol/dns/stream_write_lock_lx.go` (new: `serialWriteConn`), a wrapper before the loop in `route/dns.go`, `protocol/dns/outbound.go`, `service/resolved/service.go` (`// lx: SPEC 157`) | Client: upstream serializes the write in `queryMultiplexer` itself or stops writing into one connection from several goroutines. Server: upstream serializes the reply write in `HandleStreamDNSRequest` or sing-vmess / sing-mux make the first `Write` thread-safe. Guards — `multiplexer_write_lock_lx_test.go`, `handle_write_lock_lx_test.go` (through a real `Outbound.NewConnection`), `route/dns_stream_write_lock_lx_test.go`, `service/resolved/stream_write_lock_lx_test.go` | **removed** by sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26): upstream `3d071e6e4` serializes the write both in the multiplexer and in the streaming DNS replies; `stream_write_lock_lx.go` deleted, four files equal the upstream ones, the 157 guards are kept and pass on the upstream code |
| [158](../../TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.md) | A WG/AWG tunnel under load inflates the process memory by tens and hundreds of MB: the upstream `wireguard-go` reads a datagram and a packet from the TUN into a 64 KB buffer, and this buffer travels with the packet through the encryption or decryption queue and the peer queue; a 1.4 KB packet in the queue holds 64 KB, a thousand packets — 64 MB in each direction. Visible when the channel is faster than the CPU (routers, phones); the KeenProxy report — about 300 MB on a Keenetic at 300–400 Mbit/s ([wireguard-go-awg2-lx#5](https://github.com/Leadaxe/wireguard-go-awg2-lx/pull/5)). NanoPi: a queue of ~1000 packets — 66 MB on receive (117–130 MB on real sockets) and 64 MB on send | fork `submodules/wireguard-go` (`f1e73df`, [PR #6](https://github.com/Leadaxe/wireguard-go-awg2-lx/pull/6)): a new `device/lx_packet_sized.go` + marked insertions in `receive.go`, `send.go`, `pools.go`, `device.go` (+43 −13). On receive the message is copied into a 2 KB buffer on read, the slot stays with the receive routine; on send the TUN read buffer is taken by MTU. In the core — `transport/wireguard/port_merge_lx.go`: the `MergesWrites` method of the device wrapper, so a TUN with coalescing gets full buffers | Upstream (`WireGuard/wireguard-go` or `sagernet/wireguard-go`) stops carrying a `MaxMessageSize` buffer with a packet in queues — its own size-based allocation appears in `RoutineReceiveIncoming` and `RoutineReadFromTUN`; check on every upstream merge into the fork | holding; ships in lx.36. After the fix the queue costs 4 and 2 MB; the peak RSS between two instances of the core on a NanoPi is lower by 30–45 MB at the same speed; `-race` on darwin, the full `device`/`conn` suite on linux/arm64, a live run of the release candidate (10 start/stop cycles, SOCKS and TUN). On Linux with GSO on the TUN input the receive stays in slots (coalescing protection). Not checked: an Android device, a live channel |
| [160](../../TASKS/160-WG_DIRECT_SEND_COST/SPEC.md) | The upload of a WG/AWG tunnel without `detour` is about 22 % slower and 29 % more expensive in CPU per byte than the same tunnel through `detour` → `direct` (NanoPi: 120 vs 154 Mbit/s). The socket layer of the upstream `wireguard-go` after every send and every read zeroes all 128 prepared messages, although the tunnel stack hands over one packet at a time: about 7 % of the node's CPU. Also: a send retry after the system refused UDP GSO sent the first datagram with a tail of coalesced segments ([issue #81](https://github.com/Leadaxe/sing-box-lx/issues/81)) | fork `submodules/wireguard-go` (`34269a2`, [PR #7](https://github.com/Leadaxe/wireguard-go-awg2-lx/pull/7)): a new `conn/lx_messages.go` + three marked insertions in `conn/bind_std.go` — the cleanup goes up to the first untouched message, a read without kernel coalescing — only into messages with a buffer, on a retry the message's buffer list is replaced. The second cause of the break, an unconnected socket, is handled by the optional key `lx.wg.connected_socket` of the same task (`012c2e9`) — that is our setting, not a fix | Upstream (`sagernet/wireguard-go`) stops zeroing the whole stock on return — or the socket layer is replaced by another; check on every upstream merge into the fork | holding; ships in lx.36. The finished build on a NanoPi against the previous one: download 103.1 → 118.9 Mbit/s, upload 127.0 → 140.0, client CPU per byte −13 % and −8 %; the full `conn`/`device` suite on linux/arm64. Not checked: a real network card, a live tunnel on Windows and macOS |
| [161](../../TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) | The HTTP outbound holds goroutines and sockets without limit if the proxy accepted TCP and CONNECT and went silent ([issue #74](https://github.com/Leadaxe/sing-box-lx/issues/74)): `ConnectionManager.NewConnection` dials without a deadline, and the HTTP client from `sing` aborts waiting for the reply only on context cancellation — closing the client connection does not reach it. Stand on lx.33: 768 attempts → 780 goroutines and 1546 fds, not released after the proxy recovers | On the 1.15 line `transport/http/handshake_lx.go` (`handshakeContextLx`, a context limit of 15 s) + three marked places in `transport/http/client_h2.go` and `tunnel_client.go` (`// lx: SPEC 161`); on the 1.14 line `protocol/http/handshake_lx.go` (a dialer wrapper puts a watchdog after the underlying dial, 15 s) + two marked places in `protocol/http/outbound.go` | Upstream or `sagernet/sing` limits the CONNECT exchange itself — closing the socket on failure and not touching the lifetime of a successful tunnel; on a merge check `Client.DialContext` in `sing/protocol/http` and both markers, before removal run `handshake_lx_test.go` (the 1.14 line; for 1.15 see the status) | **removed** by sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26, the owner's decision): `sing` `963f5b53e` limits CONNECT itself (`HandshakeTimeout` = `C.TCPTimeout` after the underlying dial, the socket is closed by the context); `handshake_lx.go` deleted, `outbound.go` equals the upstream one. `TestLxHTTPConnectOutage` and `TestLxHTTPConnectWatchdogRace` guard the upstream mechanism. **Brought back** by sync [171](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171) (2026-12-01): upstream v1.14.7 (`67e6c92cd`) removed `HandshakeTimeout`, it is not in `sing` either; `handshake_lx.go` and both markers are in place — **holding**, ships in lx.44. **On the 1.15 line** the form is different: the HTTP outbound there is on the upstream `transport/http`, a wrapper over the `sing` client does not apply; upstream in `1.15.0-alpha.18` removed its own limits on the CONNECT exchange, instead there is the seam `handshakeContextLx` (`transport/http/handshake_lx.go`, `C.TCPTimeout`) in three marked places — `connectAndClose` and `roundTripHTTP2` in `client_h2.go`, `openTunnelHTTP1AndClose` in `tunnel_client.go`; guards — `TestLXConnectHandshakeBounded` and `TestLXConnectHandshakeBoundLeavesTunnel` (CONNECT over HTTP/1). Remove when upstream brings the limit back itself |
| [161](../../TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md#handshakes-of-other-proxy-nodes) (extension) | `socks`, `httpupgrade` (VLESS/VMess/Trojan) and `shadowtls` v3 on standard TLS hold the connection open without limit if the node's server accepted TCP and went silent: the SOCKS handshake and the ShadowTLS TLS wait on a context without a deadline, the upgrade exchange runs with no deadline and no context at all; the client leaving does not cancel the dial. On the SPEC 138 stand — a socks server under `kill -STOP` | `common/lxhandshake/` (a context limit after the TCP dial and a watchdog on the connection, 15 s) + marked places `// lx: handshake-timeout`: a dialer wrapper and blocks in `DialContext`/`ListenPacket` of `protocol/socks/outbound.go`, a block in `DialContext` of `transport/v2rayhttpupgrade/client.go`, a line in `protocol/shadowtls/outbound.go` (+ `protocol/shadowtls/handshake_lx.go`) | Per place: the `sing` SOCKS client limits the handshake by time itself; the `httpupgrade` client limits the upgrade exchange by time and context itself; `sing-shadowtls` or the call in `outbound.go` applies a timeout to `DefaultTLSHandshakeFunc`. On a merge check the markers; before removal run the `*handshake*_lx_test.go` of that place | **removed** by sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26, the owner's decision): upstream limited all three places itself (`8a1ddcebd` SOCKS, `27c872d81` httpupgrade, `c7f675a68` ShadowTLS); `common/lxhandshake/` and `protocol/shadowtls/handshake_lx.go` deleted, `socks`/`httpupgrade`/`shadowtls` equal the upstream ones in these places. The socks and httpupgrade tests stayed as guards of the upstream mechanism. SOCKS **brought back** by sync [171](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171) (2026-12-01): upstream v1.14.7 (`67e6c92cd`) removed `SetHandshakeTimeout`; `common/lxhandshake` (`Context` + `Dialer`) and the seams in `protocol/socks/outbound.go` are in place — **holding**, ships in lx.44. httpupgrade and ShadowTLS v3 are still limited by upstream, we have no seams there |
| [162](../../TASKS/162-HTTP_FORWARD_CLIENT_GONE/SPEC.md) | Proxy mode (`http`, `mixed`): a plain `http://` request to a silent site holds the connection through the node without limit even though the client has already left — while the proxy waits for the reply, nobody reads the client's socket ([issue #84](https://github.com/Leadaxe/sing-box-lx/issues/84)). CONNECT, SOCKS, TUN, HTTP/2 and HTTP/3 are not affected | the 1.15 line: `transport/http/forward_watch_lx.go` + `// lx: SPEC 162` insertions in `transport/http/forward.go` and `server_h2.go`; on 1.14 there is no patch | Upstream itself starts watching the client while waiting for the reply in the HTTP/1.x `serveForward` (as it does for HTTP/2 through the request context); on a merge check `forward.go` | holding on `lx-1.15` (2026-11-26, the package tests on loopback under `-race`, red/green); on 1.14 we do not fix — the owner's decision 2026-11-25; HTTP/2 and HTTP/3 — as in upstream |
| [163](../../TASKS/163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.md) | A node with `tls.fragment`: if the server accepts TCP but does not acknowledge the data, the handshake hangs until the box is closed ([issue #85](https://github.com/Leadaxe/sing-box-lx/issues/85)). The ACK wait between ClientHello pieces listens only to the TLS config context, and closing the connection on the handshake timeout waits until the wait loop releases the descriptor | `common/tlsfragment/conn_lx.go` (`Close` aborts the wait before closing the socket, 10 s budget for the first write) + a field and a call in `common/tlsfragment/conn.go` (`// lx: SPEC 163`) | Upstream starts interrupting the ACK wait on the handshake context or on connection close; on merge check `conn.go` and `wait_*.go`, before removal run `conn_ackwait*_lx_test.go` | kept — red/green test on darwin under `-race`; Linux not checked on a stand, tests do not run in lx-ci (no macOS job) |
| [170](../../TASKS/170-STUN_NAT_TYPE_RTO_CAP/SPEC.md) | NAT type detection in the STUN test through a cold node waits longer than the client timeout: the retransmit interval is `3 × the delay of the first request` with no upper bound, and the first request includes the proxy handshake; two silent filtering steps cost `14·RTO`, 33 s at a 0.8 s delay. RTO is capped at 1 s and recomputed from the smallest delay after the mapping check; retransmits are not cut. | `common/stun/rto_lx.go` + `// lx: SPEC 170` insertions in `common/stun/stun.go` | upstream caps RTO or starts computing it without the handshake | kept; loopback test, not run with a live server through a node; shipped in `v1.14.6-lx.43` |
| [173](../../TASKS/173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md) | Linux with `auto_redirect`: after sing-box stops, `rp_filter` stays 0 on all interfaces, `all` and `default` until reboot — address spoofing protection is off. Non-zero values are remembered before zeroing and restored when the last auto-redirect closes, if the key is still 0; a change, a restore and "nothing to remember" are written to the log; forwarding and `accept_ra` are as in upstream | fork `submodules/sing-tun` (`redirect_rpfilter_linux.go` + `// lx:` insertions in `redirect_linux.go`) | upstream starts restoring `rp_filter` when auto-redirect closes or stops zeroing it | kept; netns stand on an ubuntu runner: lx.45 leaves 0, with the fix the original values |
| [175](../../TASKS/175-TAILSCALE_STATE_RECOVERY/SPEC.md) | A Tailscale endpoint with a corrupted `tailscaled.state` (truncated, garbage, `null`) does not let the whole box start: tsnet cannot parse the file, `Start` returns a `json.Unmarshal` error, and the core stops everything. Any other start error of a tailscale endpoint takes the whole box down in the same way | `protocol/tailscale/start_failure_lx.go`; insertions in `endpoint.go`, `status.go`, `ping.go`, `certificate_provider.go` | Upstream starts surviving a broken state and the failure of a single endpoint on its own | kept since lx.50 |
| [177](../../TASKS/177-DNS_UDP_QUERY_RETRANSMIT/SPEC.md) | DNS server of type `udp`: one lost datagram hangs the query for the whole 10 s timeout. The transport writes the query once, and the client's repeated question waits behind the first exchange and never reaches the server. An unanswered query is repeated after 1, 2 and 4 s over the same connection, the first answer wins ([algorithm](../../TASKS/177-DNS_UDP_QUERY_RETRANSMIT/ALGORITHM.md)); `tcp`, `tls`, `https`, `h3`, `quic` are not affected | `dns/transport/udp_retransmit_lx.go` + two `// lx: SPEC 177` insertions in `dns/transport/udp.go` | Upstream starts repeating an unanswered UDP query on its own | kept since lx.51; rule tests under `-race`, the package is in lx-ci; NanoPi stand 2026-12-08: without the fix the first query after start hangs for 10 s, with the fix it is answered in 1 s, six starts out of six |
| [178](../../TASKS/178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md) | A config apply with a `tailscale` endpoint never returns: the close of the endpoint hangs in `netstack.Impl.Close` of tailscale v1.102.1, which cancels the only reader of the 512-packet outbound queue and then has gVisor `Stack.Close` write one RST per TCP endpoint into it with a blocking send; the queue is closed only later, in `Stack.Wait`, so the RST that does not fit waits forever | `protocol/tailscale/close_netstack_lx.go` (new: remove the NIC of the netstack before `tsnet.Server.Close`), one `// lx: SPEC 178` line in `endpoint.go` (`postStart`, `scope.Add`) | The 1.15 line (its tailscale has no gVisor netstack) **or** tailscale closes the queue before the aborts in `Impl.Close`; check on every bump of `github.com/sagernet/tailscale` | holding; three units, the package is in lx-ci under `-race`; not run on a router. **Removed 2026-12-14**, after the lx.56 release: upstream closed it with the sync of 2026-12-13: the backport of Tailscale's own fix into SagerNet/tailscale [`c303525bc`](https://github.com/SagerNet/tailscale/commit/c303525bc0f0370c516f81c34621eeca21a5db49), bumped by [`e57ec9b9f`](https://github.com/SagerNet/sing-box/commit/e57ec9b9f36b31161930024a8216678fe7c89341) — done differently, source named and not us ([§7](../../TASKS/178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md#7-closed-upstream)); the seam and the patch file are gone, the behaviour tests stay. On the 1.15 line the patch was never ported. |
| [179](../../TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.md) | *(behavior change without an option, owner's decision 2026-12-10)* UDP sessions from the tailnet never close: the UDP handler of the `tailscale` endpoint (`GetUDPHandlerForFlow` in `postStart`) hands flows to the router without a timeout, `route/conn.go` sets an idle timer only for a rule timeout or a known protocol, and `udp_timeout` of the endpoint is used nowhere; a router held 1097 sessions after 4 days | `protocol/tailscale/inbound_udp_timeout_lx.go` (new: `canceler.NewPacketConn` with `udp_timeout` on the connection from netstack, not in `metadata.UDPTimeout`), one `// lx: SPEC 179` line in `endpoint.go` (the UDP handler) | Upstream applies `udp_timeout` to the flows of this handler itself; check on every merge of `upstream/stable` | holding; stand tests in the package, lx-ci under `-race`; not run on a router. **Removed 2026-12-14**, after the lx.56 release: upstream closed it with the sync of 2026-12-13: [`dcd228151`](https://github.com/SagerNet/sing-box/commit/dcd22815181454fdc9d68a64b931a70321782207), rewritten on 2026-12-15 by [`810351fd0`](https://github.com/SagerNet/sing-box/commit/810351fd0367971bf7dbd90772ca860b32952d7e) into the same step as ours, source not known; on `lx-1.15` removed by [`3c376d02f`](https://github.com/Leadaxe/sing-box-lx/commit/3c376d02f77ef06a9ed3ffd95178241b5474cf03) ([§7](../../TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.md#7-closed-upstream)); the seam and the patch file are gone, the behaviour tests stay. On the 1.15 line removed 2026-12-19 with the sync to `cabe4b238`: upstream wraps the tailnet UDP flow in `canceler.NewPacketConn` with `udp_timeout` itself; the behaviour tests stay green. |
| [184](../../TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.md) | Every core start in the same process (Android: a command server per start, latency checks with the VPN off, quick Stop/Start, watchdog restarts) keeps the previous instance alive, 9–10 MB with ~1000 nodes: the std logger is never restored on close, the report recorders of a new server capture the previous instance's logger, and objects handed to the platform reach the instance | `daemon/instance_stdlogger_lx.go`, `experimental/libbox/platform_retain_lx.go` + `// lx:` lines in `daemon/instance.go`, `experimental/libbox/{monitor,service,dns,command_server,oom_report,power_report}.go` | Upstream restores the std logger on close, stops capturing `log.StdLogger()` in the recorders and hands the platform objects that do not reach the instance; each part can go on its own | holding — red/green tests; host stand with 986 nodes, a server per start: 18 → 63 MB and 6 live instances without the fix, 6 → 7 MB and none with it; emulator check pending. Parts 1–2 (the std logger, the report recorders) were **removed 2026-12-14**: since the sync of 2026-12-13 upstream no longer puts the instance logger into the std logger ([`402569b6f`](https://github.com/SagerNet/sing-box/commit/402569b6f98b8c55774343b19d3455f01128d0bd), done differently with the same effect; `log.StdLogger()` in libbox no longer writes into the instance log); `daemon/instance_stdlogger_lx.go` and `stdLoggerLx` are gone, part 3 (`platform_retain_lx.go`: the objects handed to the Android or Apple app — interface listener, tun options, DNS query context, network manager — reach the stopped instance; upstream has not touched it) is held ([closed upstream](../../TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.md#closed-upstream)). On the 1.15 line (sync of 2026-12-19, libbox on sing-ffi) the tun-options copy and the detached DNS exchange context of part 3 are gone too: sing-ffi hands the platform a value copy of the tun options and a cancellation token instead of the context; the listener proxy and the network-manager release stay. |
| [185](../../TASKS/185-OPENVPN_INLINE_PEM_CR/SPEC.md) | An `openvpn` node with an inline certificate or key given as lines split from a CRLF file does not start: every line keeps a `\r`, the END line becomes `-----END …-----\r` with no line feed after it, and `encoding/pem` does not find the block — `tls: failed to find any PEM data` | `protocol/openvpn/material_lx.go` + `// lx:` block in `protocol/openvpn/endpoint.go` | Upstream turns `\r\n` and bare `\r` into `\n` when joining inline material | holding — package tests; no live server |
| [186](../../TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/SPEC.md) | *(behavior change without an option, owner's decision 2026-12-13)* A TCP connection one side of which has finished is held without a limit: after a clean end of one direction `finishConnectionCopy` half-closes the other side and waits for the second direction forever, so a live peer that never closes its half keeps the copy goroutine and both sockets. A user's core reached 351 MB and 4665 goroutines; the NanoPi stand held 200 of 200 connections after 5 minutes on `direct`, WireGuard and MASQUE. Now, after a clean half-close, 2 minutes without a byte in either direction close the connection; data restarts the timer; UDP is not touched ([algorithm](../../TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/ALGORITHM.md)). Not covered: `tun.GoConn.Splice` of the 1.15 line | `route/conn_halfclose_idle_lx.go` + two `// lx: SPEC 186` lines in `route/conn.go` (`NewConnection`, `finishConnectionCopy`) | Upstream limits a half-closed connection itself in `route/conn.go` or in the `sing` copy; on merge check `finishConnectionCopy` and the start of the copies | holding; rule tests under `-race`, `./route/` is in lx-ci; NanoPi stand 2026-12-13 on both lines: 0 held connections after the limit, data keeps them alive; short connections +4–5 % CPU |
| [188](../../TASKS/188-HOST_INGRESS_RULES/SPEC.md) | 1.15 line only: a connection from a tunnel peer to the device's own tunnel address goes into the tun without asking `route.rules` (upstream "Forward endpoint local flows to tun"), so a `reject` for the endpoint, the `tunnel-ingress` preset included, does not close the device with sing-tun's own stack | `adapter/host.go` (two `// lx: SPEC 188` places), `adapter/host_ingress_lx.go`, `route/host_ingress_lx.go`, `route/rule/rule_unknown_lx.go` | Upstream's `JudgeHostFlow` or its callers ask the router. Check on a merge: remove the marked places and run `lx-test/hostingress`, see "When we remove it" in the SPEC; a new rule action or condition needs a look at the two `route` files | released in v1.15.0-lx.1-rc.6 |
| [190](../../TASKS/190-UPSTREAM_1_14_10_REVERTS_WATCH/SPEC.md) | *(watch, no code, 1.14 only)* Upstream v1.14.10 reverted two fixes that came in lx.56: a WireGuard tunnel that fails `device.Up()` after a network change no longer fails dials at once and is not retried (1d29ca925); the HTTP proxy no longer closes a plain `http://` request on a client read error (`sing` 46dcc7828494) | none: we do not keep our own versions on top of code upstream threw away | closes with the move to 1.15; earlier only if upstream brings the behavior back (check on every sync) or a field report makes the owner decide to fix it on 1.14 | watching (AI PM 2026-12-19, owner's command 2026-12-19) |
| [191](../../TASKS/191-QUIC_REFUSAL_MEMORY/SPEC.md) | *(behavior change without an option, owner's decision 2026-12-19)* A QUIC connection refused by a `reject` rule on the domain gets through when the client repeats it: the refusal is forgotten with the session, the repeat carries only a part of the ClientHello, the domain stays unknown and the rule does not match. A banned site opened in Chrome 4 times of 4. Now the refused connection is remembered by source and destination address and port until 30 seconds pass without a new attempt, and its repeats get the answer of the same rule ([algorithm](../../TASKS/191-QUIC_REFUSAL_MEMORY/ALGORITHM.md)) | `route/udp_refusal_lx.go` + `// lx: SPEC 191` insertions in `route/route.go` (`routePacketConnection`, `PreMatch`), a field in `route/router.go` | Upstream keeps the verdict of a refused UDP session, or does not let a QUIC session with an incomplete ClientHello past rules on the domain; on merge check `routePacketConnection`, `actionSniff` and the UDP part of the sing-tun dispatcher | holding; rule tests under `-race` on real ClientHello fragments, `./route/` is in lx-ci; not checked on the emulator |
| [193](../../TASKS/193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.md) | The `hysteria2`, `tuic` and `hysteria` clients of `sing-quic` start a goroutine per received QUIC datagram, so the packets of one UDP burst reach the session queue in scheduler order: on loopback 759 of 1000 packets of 900 bytes out of order, no loss; ~9.7 % reordered on a live game server (issue [#97](https://github.com/Leadaxe/sing-box-lx/issues/97), Grey0808); upstream `main` and the `stable`/`testing` pins have no fix, and no core seam sees the order | the fifth fork submodule `submodules/sing-quic` = [Leadaxe/sing-quic-lx](https://github.com/Leadaxe/sing-quic-lx): the line's pin + the `hysteria2` fix by Grey0808 (SagerNet/sing-quic#28) + the same change for `tuic`/`hysteria`, branches `lx` and `lx-1.15`; `replace` in `go.mod` (`lx:begin sing-quic-order`); queue size and drop policy unchanged | upstream `sing-quic` dispatches client datagrams in order and the `upstream/stable` pin carries it — remove the `replace` and the submodule. Until then every upstream `sing-quic` bump = the same two commits on top of the new pin (runbook §1.1) | holding — loopback stand 2026-12-21 on both lines: before 759/1000 (900 B) and 275/1000 (2000 B), after 0/1000; `tuic` 776 → 0; fork tests under `-race` in lx-ci; the reporter's live check on his fix |
| [054](../../TASKS/019-URLTEST/HISTORY.md#task-054) | *(behavior change without an option, owner's decision 2026-11-26; revised 2026-12-07)* `fastest` (formerly least_test) without lx options, including with `tolerance: false`, reacts to a dial error of a live TCP and UDP connection. The error does not erase the node's record and does not change the selection by itself; the connection is opened once through another node; if it opens, the first node gets a penalty and the selection does not move to the second; if it does not open, there is no penalty and the application gets the first error; the node gets an out-of-queue check. After three penalties the node is bad and is selected only if there are no good ones; the selection leaves it without `Interrupt`. Cap 12, halving on every `interval`, reset by a manual recheck, a network change, the "all bad" valve and a restart. On the same error, except close, cancel and timeout, upstream erases the leaf's history and immediately reselects with `Interrupt`; it has no second dial within the connection | `protocol/group/urltest_penalty_lx.go` (its header is marked `SPEC 168`), `urltest_policy_lx.go`; the history erase is one function `deleteHistoryOnDialError` (`protocol/group/conntest_lx.go`), its `// lx:` calls in `URLTest.DialContext` and `URLTest.ListenPacket` (`protocol/group/urltest.go`) | Upstream starts repeating a failed connection through another node on its own, or stops erasing history on a dial error. On merge check the error handling in `URLTest.DialContext` / `ListenPacket` and the reselection in `performUpdateCheck`. This is one check for TCP and UDP: both branches go through `deleteHistoryOnDialError`, and row 168 no longer checks the UDP branch | kept; units `urltest_penalty_lx_test.go`; the 2026-12-07 revision shipped in `v1.14.7-lx.49`; the model before it — [HISTORY](../../TASKS/019-URLTEST/HISTORY.md#task-054-history) §4 |
| [125](../../TASKS/019-URLTEST/HISTORY.md#task-125) | *(behavior change without an option, owner's decision 2026-11-26)* The tick run of least_test skips a node if its history is younger than `interval`. History is written after the probe answer, so on the next tick the node is still "fresh", and upstream probes nodes once per 2×`interval`. We have two changes: the freshness threshold is the time since the end of the previous tick run (at most `interval`), nodes are probed every `interval`; a tick that arrives earlier than `interval/2` after the end of the previous tick run is skipped entirely, and a group whose run is longer than `interval/2` probes once per 2×`interval`. The manual test and the SPEC 054 valve are not affected | `protocol/group/urltest_tick_lx.go`, the freshness threshold in `testNodes` (`protocol/group/urltest_hooks_lx.go`) + summary `// lx: … SPEC 125` marks in `protocol/group/urltest.go` (`urlTest`) | Upstream stops skipping nodes probed by the previous tick on its own: changes the `time.Since(history.Time) < interval` threshold in `urlTestBatch.test` or the ticker countdown. On merge check this condition and the ticker loop in `urlTest`. The `interval/2` pause has no counterpart upstream (there a run longer than `interval` is replaced by the next one immediately); when the threshold is removed, its fate is decided by the owner. The freshness window is also read by the urgent leave of 168 (`urltest_urgent_lx.go`): on removal it is replaced with `interval`, not deleted | kept; units `urltest_tick_lx_test.go` failed before the fix; A/B in the 2026-11-26 audit: a tick earlier than `interval/2` after the previous one is run by upstream, skipped by us |
| [168](../../TASKS/019-URLTEST/HISTORY.md#task-168) | *(behavior change without an option, owner's decision 2026-11-30)* `urltest` checks of a config without lx keys follow the rules of the common layer: a selector that is a group member is checked with a single request through the active item, instead of being expanded and having all its items checked; a nested `urltest` group gets one request in a scheduled run instead of starting its own run; a UDP dial error does not erase the node's history and does not reselect immediately, but starts a TCP check of the node, no more than once per 60 s; forced runs of one group converge into one (joining the running one, a result younger than 5 s is taken without probes), and a group outside the active routing tree skips the run on a network change. Revision 2026-12-07 (owner's decision 2026-12-07): in `fastest` a TCP connection error does not erase the node's history, a dial error gets a second attempt (row 054); the selected node is probed first; the selection urgently leaves a node without history before the end of the run, with `Interrupt` per `interrupt_exist_connections`, and the run's answers are written immediately from that moment. Upstream probes nodes in list order and selects only after the end of the run. Second revision 2026-12-07 (`v1.14.8-lx.51`): the group list `GetGroups` and every `SubscribeGroups` frame carry at most 10 nodes per group (the selected one first, then the node for UDP, then in config order) and carry no check state, penalties or settings; the full set is returned by the new `GetGroup(tag)`. Upstream sends all nodes of the group in a frame | `protocol/group/urltest_runs_lx.go`, `urltest_complaint_lx.go`, `urltest_policy_lx.go` + marked `// lx: SPEC 168` places in `protocol/group/urltest.go` (`urlTestBatch.test`, `CheckOutbounds`, `URLTest`, `ListenPacket`, `InterfaceUpdated`); group list — `daemon/started_service_command_lx.go` + `// lx: SPEC 168 §6.1` in `SubscribeGroups` (`daemon/started_service.go`) | Two checks, removed independently; these are hotfixes inside the urltest feature task. (1) Upstream stops expanding groups in the batch probe on its own — check `urlTestBatch.test` (`testGroupMemberLx`). (2) Upstream starts merging parallel runs of a group on its own — check the `checking` flag in `URLTestGroup.urlTest`. Erasing history on a UDP error is checked in row 054 | kept; units `urltest_runs_lx_test.go`, `urltest_ordered_lx_test.go`; loopback stand with a built core; not run on a device. The 2026-12-07 revision shipped in `v1.14.7-lx.49`. Group list — units `daemon/started_service_group_lx_test.go` |
| [194](../../TASKS/194-CLASH_API_DELAY_CORE_CONTEXT/SPEC.md) ([issue #96](https://github.com/Leadaxe/sing-box-lx/issues/96)) | A root from the `certificate` section is trusted by traffic and by the group's own checks, but not by the delay test of the Clash API: `/proxies/{name}/delay` answers 503, `/group/{name}/delay` an empty `{}`, as for a dead node. The handlers measure outside the core context (no `BaseContext`, the single test from `context.Background()`), so the HTTPS test loses the certificate store and the NTP clock | `experimental/clashapi/server.go` (`BaseContext` — the core context), `experimental/clashapi/proxies.go` (the single test from `server.ctx`), `// lx: SPEC 194`; guard `experimental/clashapi/delay_lx_test.go` | Upstream itself gives the delay handlers the core context (a base context of the server or of the test); on a merge check both markers, before removal run `delay_lx_test.go` | holding; red/green units, a loopback stand with a self-signed root on both lines; released in v1.14.10-lx.59 and v1.15.0-lx.1-rc.8 |
| [195](../../TASKS/195-WG_WARP_SESSION_REFUSAL/SPEC.md) | A WARP node over WireGuard is silent for 15–20 seconds after a return to Wi-Fi: WARP refuses the old session from a new address with a 16-byte datagram, the WireGuard library drops it unread. The core reads the refusal and starts a new handshake at once; the current keys stay | fork submodule `submodules/wireguard-go`: `device/lx_warp_refusal.go`, an insertion in `RoutineReceiveIncoming` of `device/receive.go` and a field in `device/peer.go` (`// lx: sing-box-lx SPEC 195`); guard `device/lx_warp_refusal_test.go` | Cloudflare accepts a session from a new address, or upstream `wireguard-go` handles the refusal itself — remove the file, the insertion and the field. On every merge of the fork look at the size check at the top of `RoutineReceiveIncoming` | holding; the fork's tests under `-race` on both lines; a live WARP on the 1.14 library 2026-12-21: after a port change the answer comes in 0.27 s in 7 changes of 8, was silence for more than 4 s in 6 of 8; in lx.59 |
| [198](../../TASKS/198-TOOLS_ENDPOINT_START/SPEC.md) ([issue #102](https://github.com/Leadaxe/sing-box-lx/issues/102)) | `sing-box tools … -o <tunnel endpoint>` fails at once with "not ready yet": the `tools` commands stop after the pre-start, and a tunnel endpoint comes up at post-start (on 1.15 the `masque-client` tunnel also comes up in the background) | `cmd/sing-box/cmd_tools.go` (`// lx: SPEC 198` in `createPreStartedClient()`), `box_lx_tools_endpoint.go`, `adapter/endpoint/manager_stage_lx.go`, `adapter/endpoint_ready_lx.go`, 1.15 `protocol/masque/tools_ready_lx.go`; guard `lx-test/startclose/tools_endpoint_start_lx_test.go`, 1.15 `protocol/masque/tools_ready_lx_test.go` | Upstream's `tools` commands bring the endpoint of `-o` up themselves, or endpoints become ready at the start stage; on a merge check `createPreStartedClient()` and the start stage of `protocol/wireguard/endpoint.go` and `protocol/masque/client.go`, before removal run the guard tests | holding; tests on both lines; the board against a live WARP 2026-12-22: `masque-client` on 1.15 and `wireguard` on 1.14 return the page in 1–2 s, was "not ready yet" |
| [199](../../TASKS/199-MASQUE_RESTART_VERSION_MARKS/SPEC.md) | A `masque-client` endpoint that fell back to HTTP/2 reopens the tunnel over HTTP/2 after a network change although HTTP/3 works in the new network: `RestartSession` wakes the reconnect loop before `ResetConnections` clears the remembered failure. 11 and 15 of 20 runs on a loopback stand | one `// lx: SPEC 199` line in `transport/masque/client.go` (`RestartSession`) | Upstream resets the connections before it wakes the loop; check `RestartSession` on every merge and run `TestRestartSessionRetriesHTTP3` before removing | kept; the 1.15 line only |
| [200](../../TASKS/200-SOCKS4_UDP_NETWORK/SPEC.md) ([issue #98](https://github.com/Leadaxe/sing-box-lx/issues/98)) | A `socks` outbound of version 4 or 4a reports the networks of its `network` field as they are (empty = TCP and UDP), though SOCKS4 has no UDP command: UDP routed to it fails at every dial with `socks4: udp unsupported`, a `urltest` group can select it for UDP, the Clash API shows `"udp": true`, and `network: "udp"` starts. `udp_over_tcp` helps version 4a only: it addresses the server by a domain name, which SOCKS4 cannot pass | `protocol/socks/outbound_network_lx.go` + one `// lx: SPEC 200` insertion in `NewOutbound` (`protocol/socks/outbound.go`); guard `protocol/socks/outbound_network_lx_test.go` | Upstream itself drops UDP from the networks of a SOCKS4 outbound (always for version 4, without `udp_over_tcp` for 4a); on a merge check the `NewAdapterWithDialerOptions` call in `NewOutbound`, before removal run the guard | holding; tests on both lines; a loopback stand with a live SOCKS4 server on both lines |

## Entry breakdown

A breakdown is written only for entries that carry a lesson — a conclusion that goes
beyond the fix itself and will help on other entries or on a merge. The other entries
get no breakdown: their substance is in the register row and in the task. The owner's
decision of 2026-12-21; breakdowns written before it stay.

**010 — GRO split-brain.** UDP_GRO was enabled while the receive path was
linux-only, so Android received coalesced packets and did not split them.
Our fix is a gate behind `!android`. During the migration to wireguard-go v0.0.3 upstream
did the same thing (`24ea133 «conn: harmonize GOOS checks…»`), and our patch
was removed. But a **trace** remained: GRO on Android now fully works and
needs a large `MaxSegmentSize` as fuel — see the CONSTRAINT entry
in [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.md).

**028 — DF in nested tunnels.** The lower UDP socket is opened through
`common/dialer`, which sets DF by default. With nesting, the outer
datagram is normally too large (encapsulation +32 for WG, +`s4` for AWG on every packet) —
with DF it is silently dropped instead of being fragmented. Direct nodes through the same detour
worked because their datagrams are small. The fix: endpoint and masque set
`UDPFragmentDefault=true` (opt-out, like direct/hysteria2/tuic); an explicit
`"udp_fragment": false` brings DF back.

**029 — start order.** The core orders the start by dependencies, and `detour`
takes part in these dependencies: a provider is guaranteed to start before the
consumer regardless of the order in the config. What broke was not the ordering —
the resolve **bypassed** it, leaking into the creation phase, which runs before start. A provider
declared later in the config was not yet registered at that moment, the miss was
cached forever, and the endpoint silently passed not a single byte; reordering the lines
in the config "fixed" it by accident.

The cause was removed **by upstream** (`f39ab0e9`, arrived with the merge in lx.15): the premature
resolve from the creation phase is gone, the probe moved to start. Our half of the fix,
which did the same thing, dissolved in the merge — there is no reason to keep it any more.

We keep only the second half: **an early detour resolve at start instead of a lazy one
at the first dial**. This is not a bug fix but a protection against a silent failure — with
a typo in the `detour` tag (or a removed provider) the config fails at start
with a clear error, whereas a lazy resolve would cache the miss forever
and give exactly the same symptom, "the node is dead, the logs are empty", whose debugging
started the whole task. Removal condition: upstream introduces the same early resolve
with fail-fast on its own.

**030 — slow shutdown.** `box.Close` tore down endpoints while the idle/urltest tick
was still sending wake pings; each `Endpoint.Close()` blocked on `resumeMu`,
waiting for a full device rebuild with a handshake (~0.5–5 s), and this added up
sequentially. A four-step fix; drain is deliberately **not touched** —
otherwise a use-after-free in the gVisor netstack (the 1.14 rationale; on 1.15 the rule stands — `Device.Close` waits for
its workers — and whether skipping the wait would be a use-after-free in `tun.Go` is not verified, see 030 §3). The pre-pass (closing sockets ahead)
since 2026-10-23 is an explicit walk over endpoints through `adapter.ShutdownQuiescer`, not
a broadcast `DevicePause()`: upstream removed the WG reaction to the device pause
(CONSTRAINT in [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.md)). On top of the close
pass, since 2026-10-23, there is a watchdog (issue #50): if the endpoints or the whole
`Box.Close` have not returned within 20 s, the core writes once to the log at `Warn` a full
goroutine dump in chunks of ≤ 3 KiB (for logcat) and the tags of the endpoints that have not
yet returned from `Close` — and keeps waiting. The close is not interrupted; this is gathering
evidence, not a fix.

**012 — an umbrella, not a bug.** The symptom was observed on different nodes, including WG,
so several causes stood behind it. The WG share was closed by 010. For non-WG
(VLESS/reality) there is no separate fix — the symptom does not reproduce, and we did not
close it with an invented explanation. Artifact: the `LX_CONN_TRACE` probe
(not run in production; the probe itself muted `ReadWaiter` and masked the bug —
make it transparent before a live run).

**039 — report archives without rotation.** Upstream writes every OOM/crash report into a new
folder and never deletes the old ones: deletion is left to the client side, and the client
cleans up only what has been uploaded. A report is heavy (two pprof profiles + a config copy, ~750 KB),
so a regular failure turns into hundreds of MB — on a device we found 575 folders and
427 MB accumulated over 19 days, a peak of 94 reports per day. The fix is pruning the archive before
writing a new report, by count and by size, shared by both paths. A subtlety: the
deletion order is by mtime only — collision suffixes (`-1..-1000`) break the
lexicographic order of names, and sorting by name would delete the wrong folders.
The fix does not clean up what has accumulated by itself: rotation fires only on the next report.

**040 — death of the system stack's acceptLoop.** The sing-tun system stack accepts all
TCP with one listener; when its fd is un-listened by foreign code (the trigger is a VPN
reload; `errno=EINVAL` in live logs shows that the socket was un-listened by
shutdown, not closed — which is why fdsan does not catch the culprit), acceptLoop
silently exited, and all new TCP got an instant RST until the VPN restarted,
while QUIC/UDP stayed alive — the symptom "the browser is dead, Telegram/YouTube are alive" (LxBox
§047). The fix is in the fork `submodules/sing-tun`: warn with errno + relisten + a counter of
recoveries. Device-verified: two live recoveries in the field.
Descriptor exhaustion (`EMFILE` and related errors) is not
counted as listener death: the loop waits with a 5 ms → 1 s pause on the same listener, and a failed
relisten is repeated while the stack is alive. The reason is the lex router, 2026-12-01: the process
hit `nofile`, the loop exited, TCP through tun was down for 9 hours while UDP was alive
([HISTORY](../../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/HISTORY.md)).

**041 — dead 5-tuple after sleep.** During sleep the per-flow state on the path
(NAT mapping and/or DPI classification) dies, and `wireguard-go`, after the handshake
cycle fails (90 s of retries, the give-up branch), keeps retrying forever
into the same socket — the same source port, the same dead 5-tuple. A manual
reconnect "cured" it exactly by changing the ephemeral port. The fix is passive
self-recovery: the give-up event (the existing timer path, fires
only under traffic demand) reopens the bind once — with a fresh port
if `listen_port` is not pinned — and immediately repeats the handshake; the masquerade
decoy `i1` goes out with the very first initiation of the new 5-tuple. In a healthy,
sleeping and closed state the cost is zero: no timers, no goroutines; on a
down device the rebind degenerates into a no-op (compatibility with SPEC 020 sleep —
from the device state machine).

**045 — nil TLS dialer with TLS disabled.** The upstream ECH commit
(`1f0308054`) replaced the dial-time check `tlsConfig != nil` with
`tlsDialer != nil`, and the dialer began to be created in the constructor under the gate
`options.TLS != nil` — without taking into account that for `enabled: false` the config
constructor by contract returns `(nil, nil)`. The result: a live dialer with a nil config,
SIGSEGV on the first handshake, the whole process dies (a panic in a core goroutine).
Trojan and vless are vulnerable; vmess was protected by upstream itself with the same gate, which we
then spread. It fires only when the TCP connect succeeds — so
a mine node from a subscription can stay silent for months (TSPU drops its TCP) and fire
when the path suddenly becomes passable. Diagnosed from a 4PDA crash bundle: the port in the stack
frame matched the only `enabled:false` node of the config. At the time of the fix the bug
is alive in upstream `testing`.

**046 — DNS hijack froze the packet loop.** Both branches of the tun stack call
DNS hijack **synchronously from the packet loop** (system — from `ForwardDispatcher`,
gvisor — from the UDP forwarder), and then the chain is synchronous all the way down to
`ConnPool.acquireShared`, which waits for the dial to finish. The `ExchangeAsync` method,
despite its name, blocks the caller: the delivery of the answer is asynchronous, not the
submission of the query. So a single DNS server with a `detour` to a silently dropped
node stopped **all** tunnel forwarding — other people's DNS, ICMP and new
connections of any protocols went dark, with completely clean logs (incoming
`inbound DNS packet` lines are there, no answering `dns: exchanged`). The background stream of
ru queries from Android apps (every ~5 s with a 10-second timeout)
was enough to keep the loop stopped almost continuously; the waves of "comes alive for 4–5 minutes and
dies again" are the dial timeouts being released. The fix is to move the exchange
into a goroutine under a semaphore (256, `TryAcquire` without blocking: an overflow
drops the query, and the UDP client retries). The bug is not stack-specific —
it was reproduced on both stacks. A secondary effect that lengthens the visible failure:
after a series of timeouts netd marks the VPN's DNS server unresponsive and for minutes more
answers "unknown host", even after the core has come alive.

**047 — an RPC overtakes the box start.** `NetworkManager.router` is assigned
exactly once, at the `StartStateInitialize` stage, while `Box` is published
earlier — before `Start()`. The gate for early command RPCs checked `Box() != nil`, that
is, the fact of creation, not readiness: a `ResetNetwork` that arrived in this window
(a WiFi↔LTE switch exactly at tunnel start) dereferenced a nil field and killed
the whole process. The fix is to gate on the service status (`ServiceStatus_STARTED`),
as `URLTest` and all our lx RPCs already did, plus an early nil guard in
`ResetNetwork` itself for another entry path. The window is narrow and opens only
under an external event, so the bug looked like a random crash at start.

**048 — nil handshake race in gvisor.** In the failure branch `performHandshake`
sets `ep.h` to nil, releases the mutex and only then goes to `Close()`; the
endpoint state in this window is still `SynSent`/`SynRecv`, so the gate
`handleConnecting` — it checks the state, but not `h` — lets an arriving
segment through to `ep.h.processSegments()`. The trigger is mundane: an unreachable node
(silent or sending RST) with live SYN retransmits. The bug is upstream's, but our path
**widens the window** — the sing-tun lazy mode calls `CreateEndpoint` deferred,
from the sniffer, that is, already from the routing pipeline. A defense on our side
is impossible: the panic is born in an internal gvisor goroutine, `recover()` in
someone else's goroutine does not work, and the window lies entirely between two points inside
the dependency — our single entry point is already past it by then. Hence
the third fork submodule, taken as a **snapshot of the pin without history**: all the weight of
upstream turned out to be in the history (1.45 GB against 7.3 MB of working tree). The test
travels together with the patch — if the guard is lost when moving to a new pin, it will be
red, not silent. On the 1.15 line the patch is gone together with gVisor and the submodule
([155](../../TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.md)): upstream's own stack `tun.Go` handles
incoming segments on a single engine goroutine, and the defect class is absent there by the code.

**050 — urltest zombie run.** Three defects, deadly only together:
the XHTTP conn has no deadlines (`Set*Deadline` → `os.ErrInvalid`, and `Write` goes
into an `io.Pipe` that nobody reads until `RoundTrip` from a neighboring goroutine
has raised the stream); `encryption.Handshake` works with a bare `net.Conn` without ctx
and is called after the conn is already created, so cancellation does not reach it;
`URLTestGroup.Close()` stops only the ticker and does not cancel a running run.
What matters here is that the third defect **cannot be fixed alone**:
`batch.Wait()` is a plain `wg.Wait()`, it does not listen to ctx cancellation at all,
so only deadlines and a ctx watchdog on the dial can wake the task.
The result in the field: runs outlive a full stop of the core, pile up in generations
with every restart, hold the outbound array from the previous subscription
(2806 nodes with 592 in the config) and do not publish measurements — the user reads
this as "the ping got lost", and only a config rebuild cures it.

**053 — stale REALITY client version.** A rare case for the register: foreign code
is not broken, a constant in it went stale. REALITY carries the client version in the first three
bytes of `SessionId`, upstream hardcoded `1.8.1` there in 2023 (raised to `1.8.2` on 2026-11-14),
while Xray, in commit `af7eb68` (v26.7.11), turned on the `minClientVer` cutoff **by default** —
before that an unset field meant "do not check at all". The threshold there is `26.3.27`,
the comparison is an integer one (`Value()` packs three bytes into one number), so
`1.8.1` and `1.8.2` miss by a wide margin.

The diagnostic trap here matters more than the fix itself: a version rejection is one of
four AND conditions, and on failure the server does not drop the connection but transparently
proxies it to the decoy `dest` with a real certificate. This is by design —
otherwise a prober could tell a REALITY server by the shape of the rejection. For the user this is
"the node does not work, but there is no error", for us — a symptom indistinguishable from a wrong
shortId, someone else's public key or drifted clocks. Hence the rule: a complaint
of this kind on a REALITY node is checked against the server version **before** looking
for the cause on our side.

The removal condition here is doubly passive. Upstream will one day raise the constant itself —
but it actively edits the file `common/tls/reality_client.go` (kTLS, ECH, TLS spoof),
so a counter-change can silently roll back our three bytes. And the threshold
on the Xray side may rise again: this is not tracked automatically, the signal
will be the same nodes that are dead for no reason.

**083 — ClientHello without a post-quantum share.** A continuation of 053 two months later:
Xray tightened the entry again, and again quietly. Commit `8cdf7bf` (v26.9.8) requires in
the hello a key_share `X25519MLKEM768` **before** the optional X25519 and without it
proxies the connection to `dest` — the same indistinguishable substitution. The irony is that
the Chrome utls spec carries this share, and it is our own code that cuts it off: upstream sing-box
in May 2025 cut the hybrid out of the ClientHello because utls 1.7.2 did not
distinguish the hybrid key from the pure X25519 one when computing `AuthKey`. Since utls 1.8 the keys
sit in separate fields (`Ecdhe` / `MlkemEcdhe`), the crutch had long been dead
weight — and became the cause of a rejection. Removing the filter plus a fallback to `MlkemEcdhe`
repeats the server's choice one to one.

A register lesson: a crutch for a specific version of a dependency should leave together
with it, otherwise it outlives its cause and one day becomes a bug itself. And a second,
already familiar one: silent REALITY cutoffs must be caught by a stand, not by a guess —
that is why 053 was closed right here, by the same run.

**084 — ABBA deadlock of nested groups.** A rare entry for the register: we broke it
ourselves. The inbound connection wrapper from 064 v2 was needed so that
`interrupt_exist_connections` could reach inbound traffic, but it also gave
nested selectors a second order of wrapper nesting: the inbound is closed
from inside out, the outbound through `detour` — from outside in. While `interrupt.Group`
held its mutex for the duration of someone else's `Close`, two orders were enough for a
classic ABBA: `Interrupt` of the inner group (a switch via the Clash API) stands on the lock of the
outer one, `Close` of a DoH connection — on the lock of the inner one, and then the registration
of every new connection hangs on the same locks — "traffic is dead until restart".
For upstream its "Close under the lock" costs nothing: it has no inbound-side nesting,
and the order is single. For us it became the price of 064. The fix went from the symptom to an
invariant: the primitive does not hold a lock for the duration of someone else's `Close` — and the wrapper
order stops mattering altogether.

A register lesson: a foreign primitive that is safe in a foreign topology must be reread
at every extension of the topology — a wrapper over a wrapper changes the lock order,
even if not a single line in the primitive itself is touched. And a second one: the reporter brought
a ready diagnosis with dumps — the stand was built from his stacks one to one, red before
the fix and green after.

**085 — a relay that does not exist.** An entry about foreign code that formally
follows the RFC and for that very reason does not work with half of the real servers. RFC
1928 tells the server to name the relay address in the UDP ASSOCIATE reply, and the sing client
believes it literally: it dials UDP exactly where it was told. But servers behind NAT and
public proxies massively answer `0.0.0.0` — "the same host you connected to" —
while Go, by its documentation, sends such a packet to the local system. The result is
silent: the handshake succeeds, the socket is "connected", `WriteTo` is happy, the reply
never arrives, the log is empty. From the outside it is "TCP works, UDP does not", and the first
suspicion falls on `detour`, MASQUE, anything but five lines in
a library. Xray passed this fork long ago and substitutes the proxy address.

The solution repeats Xray, but with one correction to the obvious: the address is taken from the
config, not from `RemoteAddr()` of the control connection — under `detour` that
address belongs to the hop, not to the SOCKS server. And with one addition: port 0 in the
reply is an error, not an address. A sing fork is not created for this, and sing code is not
copied: the rule lives in the dialer wrapper that the library receives in
`socks.NewClient` — the handshake stays in sing and changes together with it, and we
get exactly one UDP dial of the relay. The first variant of the fix was a copy of the client
branch and was rejected by the owner at once: upstream edits the handshake, the copy would
diverge silently. What to watch is the contract "the relay is dialed through the passed
dialer with the raw BND.ADDR": the test for it stands next to the guard.

The register lesson is about diagnostic precision. The mechanism was proven from primary sources
(sing code, Go documentation, Xray code, an experiment), but the link to the report was not,
and the release went out before BND.ADDR was taken from the reporter's nodes. A check after
the release split the complaint into two layers: the node he selected really
answers `0.0.0.0` — a fix by address — but the UDP relay of the same server answers
nobody, including at the address that Xray substitutes. `urltest` selects a node
by TCP and gladly makes such a node active. Hence the rule: a handshake with the reporter's
server is worth five minutes and is taken before the tag, not after. The second lesson is a guard
against upstream: a test that pins down a foreign defect and fails when it is fixed
turns the removal condition from a line in the register into a signal at a dependency bump.

**060 — a ClientHello read by a foreign relay.** The only register entry
where what is broken is neither our code nor upstream's, but **a foreign server on the path**. When
a TLS outbound goes through `detour`, a relay with Xray sniffing (`destOverride` without
`routeOnly`) reads the SNI from our hello and steers the connection by that name.
For a target whose SNI is a disguise (WARP with a foreign name, REALITY), this is the
connection going the wrong way: outward `tls handshake: EOF` after 12–17 s, that is, like
a dead node, or a foreign key. The same chain through another relay works — sniffing
is configured on each server separately.

The task was closed in August with a different explanation — a PMTU hole behind the relay —
and the cure turned out to be right for the wrong reason: splitting the ClientHello into TLS records also breaks
the sniffer's parsing. The mechanism was worked out later on the SPEC 150 stand (the owner's own Xray)
and checked against the Xray code: its TLS sniffer reads only the first TLS record,
and in a split ClientHello it breaks off in the middle of the extensions and is recognized as "not a
ClientHello" at once. The decision did not change: split by default exactly under `detour`, with a single
point in the common layer; only the handshake is split, there is no permanent tax on traffic.

Since 2026-11-13 this is no longer a hotfix. A sniffer can also stand in a local network (a router
with a VPN), and the split interferes with networks where DPI treats it as a signature (LxBox#215), so
the protection became a separate feature, [019-SNIFF_GUARD](../019-SNIFF_GUARD/FEATURE.md): together
with a QUIC decoy, enabled explicitly and learning by itself on which paths it is needed. The entry
is removed when the feature is implemented.

**086 — a fingerprint that had no share.** A continuation of 083 three days later, and already
not about our code. 083 removed the filter that cut the hybrid out of the ClientHello — but one can only cut
what exists, and in `metacubex/utls` the hybrid key share is carried only by the chrome
presets; `firefox` there is Firefox 120 without it, and the server rejects it just as
silently. There is nothing to wait for from the library: metacubex accepts no outside PRs, and upstream sing-box
sits on the same one. In Xray `fp=firefox` works because it has a different utls branch —
the refraction original, where Firefox 148 exists; the original is closed to us: the REALITY server and the
`badtls`/`ktls` linkname exports sit on the metacubex branch. Hence the
fourth fork submodule: metacubex as the base, two refraction commits on top.
What is carried over is not only the declarative preset but also the reuse of one X25519 key between
the hybrid and the classic records — this is logic inside `ApplyPreset`, it cannot be built in our
layer, and without it the hello will not match a real Firefox.

A register lesson: the boundary of a foreign fix may run along a dependency, not along code —
then the patch is not an "edit" but a move to another branch of the library, and its cost is
maintaining one more fork on every merge. And a second one, from 083 itself: "dead by
design, parity with Xray" turned out to be a wrong conclusion — there was no parity, Xray simply has a
different utls; one must compare libraries, not conclusions about them.

**087 — the same hole, a second fingerprint.** A day after 086 it turned out that its boundary
("only Firefox 148") rested not on a decision but on the fact that nobody looked further: `safari` in
`metacubex/utls` is Safari 16.0, no hybrid, and the server rejects it with the same silence. The fork was already
in place, the comparison method was already written, so the whole fix is one `cherry-pick -x` and two lines in the guard.
The question "what about the rest?" was closed along the way too: in refraction exactly three presets carry the hybrid share —
Chrome 131/133, Firefox 148 and Safari 26.3, while `edge`/`ios`/`android`/`360`/`qq` there are stuck on
Edge 106, iOS 14, 360 11.0, QQ 11.1 and Android 11 OkHttp. Xray-core sits on the same presets, so
under these names we are on equal footing with it, and the owner's decision is not to drag into the core what the
original does not have either: the substitution is done by the apps (LxBox §281, the launcher).

A register lesson: when a patch turns out to be cheap (a foreign commit, a foreign check, our gitlink), the boundary
of an entry costs exactly as much as it costs to recheck it. 086 closed on "only firefox"
because the entry price was high — but once the fork is set up, that price is no longer an
argument, and the rest of the boundary must be worked through at once, not wait for a second complaint. And the converse: a boundary
that coincided with the boundary of the original is no longer a debt but a fact; it can be closed by a decision, not by a
task.

**088/089 — the flip side of 083.** A day after 087 a complaint came from the other end: 083 made
the hello acceptable to new servers — and twice as long; from one TCP segment it became two,
and on one mobile operator such segments do not arrive (an Xray client does not get through there either, XTLS#6256
closed "not planned"). The core cannot choose for the user between "the server will reject" and "the network will lose",
so 089 hands the choice to the node (`reality.key_share`), bringing back the upstream filter under a flag. Analysis of the
complaint also uncovered 088: the only protection against losing a long ClientHello — fragmentation — never
reached REALITY, because upstream builds its UConn bypassing the wrapper; 060 recorded "REALITY gets the same
default", having checked the helper, not the path.

A register lesson: a fix that changes the size of the first packet must at once be checked at the other end — where the
packet is cut, and not only where it is accepted. And a second one: "one point for all engines" is right exactly
up to the engine that takes data from this point but applies it itself; the guard must look at
the wire, not at a struct field.

**090/091 — defects the apps were hiding.** Both entries came not from a complaint but
from the DRIFT inventory: the LxBox and launcher sessions compared which values they
accept themselves against what the core accepts. 090 — a REALITY `short_id` longer than
16 hex characters brings down the whole process: `hex.Decode` writes past the end of
`[8]byte`, and the upstream length check that follows is dead — control never reaches
it. The code is as old as REALITY, more than three years in upstream, and our users were
not hit only because LxBox and the launcher drop such a value themselves. 091 — a typo
in `tuic.udp_relay_mode` silently means `native`: the `switch` has no `default` branch,
while the neighbouring `congestion_control` answers the same typo with an error.

A register lesson: a check in the app does not close a defect in the core — the core has
consumers without it: a hand-written config, another client. Comparing consumers'
contracts finds what a complaint will never bring: while the app protects its users,
there is no one to complain. And a second one, about reading code: a check placed after
the operation it is meant to guard guards nothing; a check is read together with what
comes before it.

**072 — a window closed, not a class.** A family of field failures of a WG endpoint with
`detour` arrived as three dumps. On the first two (a 54-minute freeze on 2026-08-12 and a
SIGSEGV on 2026-08-16) rc.2 shipped two fixes: a start/stop gate and a deadline on the
bind dial. The third dump was taken on rc.2 with both fixes in the binary — and again a
freeze, 38 minutes. "Add a timeout to the dial" had already been done and did not work
because of two holes in XHTTP. The 050 watchdog was released on `created`, but `created`
also closes when raising the stream fails: the VLESS handshake Write hung in a pipe no
one would read, with no watchdog left. And XHTTP requests rode on the dial context, so
the 15-second deadline from rc.2, once it fired, tore down the live stream: every healthy
detour-conn was recreated every 15 s and rolled the dice on the same hole again. Two
weeks later (077) the same context struck from the other side: upstream's DNS pool
cancels the dial context right after the dial returns, as the `net.Dialer` contract
allows, and got a broken conn.

A register lesson: a dump taken after a fix checks the class, not the window; a fix based
on one dump closes exactly the path visible in it. And a second one: a deadline or a
cancellation belongs to the lifetime it bounds. The dial context ends with the dial; a
connection, a watchdog or a shared session tied to it either dies with it or lives
someone else's life. The same class later surfaced in 152: the underlay of a shared
tunnel session was dialed in the context of the first user connection, inherited its
"external" mark, and the selector did not tear it down on a node switch.

**136/139 — the patch shifted the timing, and the race was someone else's.** `Box.Start`
stalled for 10–16 s (issue #49): upstream `ReferenceManager.Start` called `update()`
synchronously, and through an unused mux outbound it ran into the sing-mux lock that the
URL test holds for the whole network dial. 136 moved the first `update()` into a
goroutine, and its unit test, `-race` included, was green. A week later the 139 stand
under `-race` went red elsewhere: upstream's `urltest` group writes the selected node
under a lock, while `Select`, `Now` and `References` read it without one. The race had
lived in upstream code before but stayed silent; after 136 the `References` read at start
coincided with the write of the selection. It was closed with a separate lock (139); sync
166 removed it — upstream made the fields atomics.

A register lesson: a patch that changes when and in which goroutine upstream code runs
changes not its own code but the schedule of its neighbours. Its own unit test checks
what it was made for — that the start does not wait — and does not see who else reads
the same fields. Such a patch is run under `-race` on the whole scenario, neighbours
included. Related to 084: there a wrapper changed the lock order, here a goroutine
changed the access order, and not a single line of the foreign code was touched.

**147/184 — a second start in the same process.** Upstream thinks of the core as a
process: the CLI ends the process together with the Box, and everything the process owns
goes with it. With us the core starts again inside a live process: LxBox on Android, a
command server for every latency check, a watchdog restart. 147 (issue #61): bbolt holds
`flock` on its own open file description, so a second `Open` in the same process
conflicts; `cache.db` is closed by the last step of `Scope.Close`, and a Box hung anywhere
in shutdown holds the file forever. The new Box waits 10 s for it and fails to start —
users were helped only by force-stop and by deleting the file, losing the cache. 184:
every start left the previous instance alive, 9–10 MB at a thousand nodes: the process
std logger pointed at the instance, report recorders of the new server captured the
previous instance's logger, objects handed to the platform held the instance. On a stand
with 986 nodes six starts gave 18 → 63 MB and six live instances. Upstream later closed
two parts of three itself.

A register lesson: everything process-wide — a file lock, a global logger, references
handed to the platform — in our model carries the previous instance into the next one,
as a lock or as memory. A "start and stop" test does not see this class; its stand is
several starts in a row in one process, including after a shutdown that did not return.

**150/157 — a detour-conn is not a socket.** Upstream code is written and tested against
a kernel socket and relies on its contract without naming it. `detour` puts a proxy
connection in place of the socket — the same interface, different behaviour. 150: a
kernel socket silently truncates a datagram that does not fit the buffer, while sing's
packet readers over a stream detour answer `io.ErrShortBuffer`; quic-go treats that as
fatal and closes the transport. Seconds after an h3 session is up WARP sends PMTU probes
1–10 bytes longer than 1452 — and every MASQUE h3 tunnel through such a detour died;
upstream `hysteria2` and `tuic` carry the same defect. 157: plain TCP survives parallel
`Write`s (`net.TCPConn` holds its own lock), while VLESS and sing-mux write the protocol
header on the first `Write` under a bare `bool`, and stream DNS from many goroutines sent
it twice — `short read` up to 190 per second. The third item of the same contract is
deadlines: 146 closed it in our MASQUE.

A register lesson: upstream tests on `net.Dial` and loopback cannot see such a defect by
construction — the kernel socket fulfils the contract itself. A new consumer of a
connection through `detour` is checked on three items — deadlines, a read into a short
buffer, parallel writes — and the stand goes through a stream detour, not a socket. The
fix goes into the consumer or into a wrapper that gives the detour-conn kernel semantics:
libraries that break the `net.Conn` contract are not forked for this.

**158/160 — the per-packet cost depends on the hardware.** 158 came from KeenProxy: on a
Keenetic a WG tunnel at 300–400 Mbit/s bloated memory to ~300 MB — upstream
`wireguard-go` carries a 64 KB buffer with the packet through the queues. Our first rework
copied the packet into a small buffer only when the queue was long: a measurement on a
Mac M1 Pro showed the copy cost +7–8 % per packet. On the NanoPi (Cortex-A55) the same
copy came out at −3.7 to +0.9 % against the base — the slot stays in cache — and the
budget mechanism bought speed that the target device class does not have, at the price
of 8 MB and a counter on which review had already found a leak. The profile KeenProxy
sent in reply showed, besides, that we were fixing the smaller half: the largest spot was
on the send side. 160 was found by the same stand: a tunnel without `detour` sent 22 %
slower than the same tunnel through `detour` → `direct`. An extra layer does not make a
path faster, so the shorter path was doing extra work: the socket layer zeroed all 128
prepared messages after every send.

A register lesson: the per-packet cost of a patch is measured on the target hardware
class, not on the developer's machine — on M1 the sign can be reversed; variants are
compared by a switch in one binary, because relinking alone shifts the result by
percents. And before the fix, take the reporter's profile: it shows which half to fix.

**161/162/163 — a wait that does not hear the client leave, and a removal that is not
forever.** Three entries in a row about one class: the server accepted TCP and went
silent, and resources are held without limit. 161: sing's HTTP client stops waiting for
the CONNECT reply only on context cancellation; closing the client connection never
reaches it — 768 attempts on the stand left 777 goroutines and 1546 fds. 162: while the
proxy waits for the site's reply, no one reads the client socket, and the client's
departure goes unnoticed. 163: the ACK wait between ClientHello pieces listens only to the
TLS config context, while the close on handshake timeout waits for that loop to release
the descriptor. In every case the departure arrives on one channel and the wait listens
to another.

161 was removed by sync 166: `sing` started bounding CONNECT itself. The tests were kept
as guards of the upstream mechanism, and on sync 171 they stopped compiling — v1.14.7
removed `HandshakeTimeout`; the patch was brought back. The return revealed that the
deleted patch file had carried someone else's load: the SPEC 138 translation of a
destination refusal in the HTTP outbound was called only from `handshake_lx.go`, sync 166
lost that part, and it never reached a stable release. In v1.14.10 upstream reverted two
more of its fixes that had arrived in lx.56 — one of them partly closed 162 on 1.14;
entry 190 tracks them.

A register lesson: for every network wait ask what will interrupt it if the peer is
silent and the client has left — and check that this signal reaches the wait. And a
second one: removal is not the end of an entry. Upstream may drop its fix in the next
version; on removal the behaviour tests stay as guards of the upstream mechanism, and
before a patch file is deleted, check who else calls it.

## Maintenance notes

- **We have not filed upstream issues.** For 028/029/030/039/040/041/045 nothing
  was sent upstream — which means their removal condition is passive ("upstream
  one day on its own"), and we have to check it ourselves on every merge. If the policy
  changes, filing an issue would make the removal date predictable.
- **Fixes in a submodule are a separate case.** 010 lived in `wireguard-go`,
  041 lives there too, 040 is in the `sing-tun` fork; there the removal happens
  not by an upstream merge but by a submodule version bump — and it is harder to notice
  (and an upstream gitlink bump coming the other way must not be accepted blindly on a merge,
  or the fix will silently roll back).
- **Field confirmation is part of the work.** A stand reproduces the mechanism, not
  the conditions, so a hotfix is considered closed either by a run on a device
  (040 — by live recoveries), or by an owner's decision based on the fact of
  operation: 028/029/030/041 have long been in releases, and the tail of tasks `I`/`O`
  was closed this way on 2026-09-24.
- **A new hotfix is a task of its own.** A hotfix with its own cause gets its
  own number in `SPECS/TASKS/` and a register row that points at that task,
  even when the code sits next to an existing one: written into another task,
  it gets lost in that task's history. The number is given at once, together
  with the brief. A hotfix goes in as a branch of an existing task only when
  the cause is the same: 087 (Safari) is a branch of 086 (Firefox), the second
  row of 161 is the same handshakes without a deadline on other proxies.
  Neighbouring code, a shared file or a shared area are no reason. A fix of
  our own code found along the way goes into the history of the task where it
  was found.
- **A register row for every removal check.** The register is kept by checks,
  not by folders. Every upstream patch that is removed separately gets its own
  row with its own removal condition, even inside one task (the two rows of
  161). One check with several branches is one row (054: erasing history on
  TCP and UDP). A hotfix inside a feature task is marked as a hotfix in its
  row (168 in urltest).
- **In force from 2026-12-21.** Entries opened earlier under the "one area —
  one task" rule (054, 125 and 168 in the urltest history) are not moved into
  folders of their own; their register rows are split by checks. Owner's
  decision of 2026-12-21: 193 and 194 were opened this way.
