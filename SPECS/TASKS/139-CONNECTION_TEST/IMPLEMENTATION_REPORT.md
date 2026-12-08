# IMPLEMENTATION REPORT 139 — StartConnectionTest, releases 1 and 2

> 🌐 Русская версия: **[IMPLEMENTATION_REPORT.ru.md](IMPLEMENTATION_REPORT.ru.md)** (a Russian copy for reference; this English file is primary).

**Status:** I (implemented) — release 1 of SPEC §9 is on `lx` (2026-10-27,
`a0ec238b8` … `cdf9a297a`), release 2 on 2026-10-28 (`980c9145d` …
`1b4aa8317`, on top of the v1.14.4 sync, SPEC 140). Builds with and without
the lx tags, `go vet`, the unit tests of every touched package and the
acceptance stand pass under `-race`. Not done: a device run (LxBox screen,
router) and the field check of criterion 1 outside the stand. Release 2 is
described in its own section below.

## What landed

| Layer | Files | Content |
|-------|-------|---------|
| Trace holder | `common/lxtrace/` (`trace_lx.go`, `trace_stub.go`, `doc.go`, tests) | ctx-carried stage tree: `Begin`/`End`/`Mark`/`LostRace`, `BeginLookup` with the resolve-cycle check, `Routed` (route stage + selector unfolding + `DEPTH_ROUTE` stop), `WithStage`, `Options{Fresh, Probe, Depth, MaxStages, Emit, Outbounds}`, `Finish` with the §5.2 root-cause rule, stage cap 512, `Summary.Dropped` for end snapshots the stream buffer dropped. The stub twin costs one `ctx.Value` lookup |
| Wire | `daemon/started_service.proto` + regenerated `*.pb.go` | `rpc StartConnectionTest` and the ten messages of §3.1 inside the existing `lx_command` seam, plus `stagesTruncated` |
| Handler | `daemon/started_service_conntest_lx.go`, `daemon/conntest_lx.go`, `_stub.go`, tests | validation (§3.2), semaphore of 4, timeout 15 s / 60 s, source metadata (`InboundType = lx-connection-test`, package manager → uid when present), `app_dns` for A/AAAA/HTTPS, router path over `net.Pipe` → `RouteConnectionEx` (route and dial errors via `onClose`), node path, `httptrace` stages `target_tls`/`first_byte`/`http`, depths, synthesized `proxy_header` (NO_ACK) and `class=auth|quic` on failed hysteria2/tuic/naive dials, `RootCause = 0` on a completed path, every test connection closed at the end |
| Stage helpers (lx files) | `route/conntest_lx.go`, `common/dialer/conntest_lx.go`, `common/tls/conntest_lx.go`, `protocol/wireguard/conntest_lx.go`, `dns/client_trace_lx.go`, `dns/transport/conntest_lx.go`, `protocol/group/conntest_lx.go`, `protocol/chain/conntest_lx.go`, `transport/v2rayxhttp/conntest_lx.go` | `dial` (leaf node through selectors, `via_group`), `detour`, `lookup`, `tcp_connect`/`udp` (lost-race marking), `tls`, `dns` (rule, cache source, group attribution), `group` (mode, selected, slot) with `IsProbe` guards on penalties, history, retest, `lastSelected` and the round-robin counter, `chain`, `transport` (XHTTP: mode, method, path, late status as `transport_response`; pooled reuse marked `REUSED` with age; `fresh` opens a detached transport) |
| `// lx: SPEC 139` insertions | see SPEC §10 | one- or two-line calls into the helpers |
| Client | `experimental/libbox/command_client_conntest_lx.go`, `command_types_conntest_lx.go`, tests | request with setters, handler, session with `Cancel`, getters and iterators, gomobile-safe (`ErrorMessage()` instead of `Error()`), 038 guard passes |
| CLI | `cmd/sing-box/cmd_api_connection_test_lx.go` | `sing-box api connection-test <url>` with a flag per request field, tree output by `parent` |
| Stand | `lx-test/conntest/` | release 1 acceptance criteria (below) |
| CI | `.github/workflows/lx-ci.yml` | one `-race` step over every touched package and the stand |
| Hotfix | `protocol/group/urltest.go` + `urltest_selected_lx.go` | `selectedOutboundTCP/UDP` behind `selectedAccess`: a data race between `performSelectionUpdate` and `Select`/`Now`/`References`, exposed by the SPEC 136 async update; registered in [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) |

## Acceptance (stand `lx-test/conntest`, `-race`)

Topology: a server box with two `shadowsocks` inbounds (S1, S3) and a `trojan`
over TLS inbound (S2, self-signed), a test DNS server over TCP and an
`httptest` target; a client `StartedService` with N1 → S1, N2 → S2 (`server:
node2.test`, `detour: N1`, `domain_resolver: dns-detour`), N3 → S3,
`dns-detour` with `detour: N3`, selector `proxy` [N2, N1], urltest `balanced`,
a `mixed` inbound, a `reject` rule and `domain_suffix target.test → proxy`.

| Criterion | Result | Observed |
|-----------|--------|----------|
| 1 route matches production | PASS | `route` (`rule=domain_suffix=target.test`, `outbound=proxy`) and `group` (`selected=N2`) equal the connection-list entry of a real SOCKS connection from the same source; the test connection is listed as `lx-connection-test` |
| 2 nested tree (finding is release 2) | PASS | `route → group proxy → dial N2 (via_group=proxy) → { lookup node2.test → dns dns-detour → detour N3 → tcp_connect S3; detour N1 → tcp_connect S1; tls node2.test; proxy_header NO_ACK } → first_byte → http 200`, `rootCause = 0`. With S3 down: root = `tcp_connect` under `detour N3`, `dial N2` FAILED, `first_byte`/`http` SKIPPED |
| 3 resolve cycle | PASS | about 1 ms; `lookup node4.test` FAILED with `cycle_with` |
| 8 `DEPTH_ROUTE` opens nothing | PASS | zero accepted connections on S1, S2, S3 and the target; stages `route`, `group` only |
| 9 group state unchanged | PASS | selected node and urltest history equal before and after a test through a dead node; a control real connection does change them |
| 10 cancellation | PASS | S1, S2, S3 and the target see their connections closed, the probe's DNS pool connection included; no result sent; goroutines settle |
| 11 stub | PASS | `codes.Unimplemented` without `with_lx_command`; 038 guard passes |

Criteria 2 (the finding), 4, 5, 6, 7 belong to release 2 (SPEC §9).

## Deviations from the SPEC

- **`lost_race` carries `0`, not the winner id** (§5.13): the `DefaultDialer`
  insertion sees only `context.Canceled`; the race winner is known to
  `DialParallelNetwork`, not to the loser. The root-cause rule is unaffected.
- **`proxy_header` for detours is synthesized at `DEPTH_CONNECT` too**, since
  a detour's header is part of tunnel setup; §7 keeps only the first hop out.
- **XHTTP `http_status` arrives after the `transport` stage ends**: a late
  non-200 becomes a FAILED child `transport_response`, which becomes the root.
  HTTP/1.1 records no `REUSED` stage (each long request dials); HTTP/3 reuse is
  kind `quic`.
- **The `dns` stage ends through the client's log paths** (`emitQueryEvent`
  / `emitFailedQuery`), which a running box always has.
- **`DEPTH_ROUTE` through a node** writes nothing beyond `app_dns`: there is no
  router decision on that path.
- **The stand's topology is not Appendix A**: no AWG, Hysteria2, REALITY or
  XHTTP server in-process; shadowsocks-2022 was replaced by `aes-128-gcm`
  because sing-shadowsocks2 has its own data race (`shadowaead_2022/method.go`
  `requestSalt`) that reddens every `-race` run.

## Found on the way

- **`tls.NewDialer` bypassed `tls.ClientHandshake`** and called
  `aTLS.ClientHandshake` directly, so the `tls` stage never fired for VLESS,
  Trojan, VMess, WS, gRPC, DoT and DoH until the handshake path in
  `defaultDialer.dialContext` got its own `// lx:` pair.
- **The review found two crash-class bugs before the stand did:** a send on
  the closed emit channel (`emit` vs `Finish` without a shared lock) and a
  double close of `routeDone` when `net/http` redials after GOAWAY. Both are
  fixed and covered by tests (`TestFinishRacesEmitNoPanic`, review tests in
  `daemon/conntest_review_lx_test.go`).
- **`net/http` hands `DialContext` a context with cancellation stripped**, so a
  via-node timeout was misfiled as a lost race; the node path dials on the
  test ctx now.
- **`first_byte` must wait for both `WroteRequest` and the top-level `dial`
  end**: on the router path the pipe write completes when the sniffer consumes
  the request, before route and dial.
- **`gofumpt -w .` from `lx-proto` reformats eight tracked files and all four
  submodules**; revert them with `git checkout --` after regeneration.
- **lx-ci runs tests only from an explicit list**: `daemon/` and
  `experimental/libbox/` had no test step before this task.
- **`TestFailover_moveOnDialFailure`** in `protocol/group` is timing-based and
  flaps under load (20 ms vs 80 ms node delays).
- **A full `go build ./...` with `LX_TAGS` on a cold cache takes over ten
  minutes** on the owner's Mac; run it in the background.

## Verification

```
go build ./...  (no tags / LX_TAGS, -checklinkname=0)                 rc=0 / rc=0
go vet (LX_TAGS; -unsafeptr=false for daemon, libbox)                 clean
go test -race -count=1 -tags LX_TAGS ./common/lxtrace/ ./common/dialer/ ./daemon/
  ./experimental/libbox/ ./dns/ ./dns/transport/... ./protocol/group/
  ./protocol/chain/ ./transport/v2rayxhttp/ ./route/ ./protocol/wireguard/
  ./cmd/sing-box/ ./lx-test/conntest/                                 ok
go test -count=1 (no tags) ./common/lxtrace/ ./daemon/ ./experimental/libbox/
  ./lx-test/conntest/ ./dns/transport/ ./route/                       ok
gofmt -l on lx files                                                   clean
```

## Release 2

Implemented by three parallel agents on disjoint files, reviewed by a fourth
reading only the diff; the review's findings are fixed (below).

| Area | Files | Content |
|------|-------|---------|
| `fresh` and reuse at nested DNS levels | `dns/client.go` (+2), `dns/client_trace_lx.go`, `dns/transport/conn_pool.go` (+11), `dns/transport/conntest_lx.go` | `fresh` sets `DisableCache` in `beginExchange` and `Lookup` (no cache read or write, RDRC skipped); the pool gives a fresh test a connection of its own that is closed on release, never shared or idle; a reused pooled connection is a `REUSED` child `connection` stage (`reuse=pooled|joined`, `age`); `connection=new|reused` on the `dns` stage |
| WG/AWG | `protocol/wireguard/endpoint.go` (+1 in the lx idle-suspend block), `protocol/wireguard/conntest_lx.go` | `wake` (slept, resume/rebuild, FAILED when the endpoint stays down); `wg_handshake` before each TCP connect inside the tunnel (new — ends at the handshake time; existing — REUSED with age; none — FAILED and the root; unreadable — NOT_EVALUATED) |
| MASQUE, TrustTunnel | `protocol/masque/{outbound,conntest_lx}.go`, `protocol/trusttunnel/conntest_lx.go`, `transport/trusttunnel/{client,trace}.go` | `quic` and `auth` (status, `refused=access_denied` / `authentication_required`), reused tunnel or session REUSED with age. TrustTunnel gets a generic httptrace-style `ClientTrace` hook with no lxtrace import, so the file stays in upstream-ready form |
| `reuse=uncontrolled` | `daemon/conntest_lx.go` | under `fresh` on hysteria, hysteria2, tuic, naive, anytls, `multiplex.enabled` and the gRPC transport (from the running config), MASQUE and TrustTunnel |
| REALITY | `common/tls/reality_client.go` (+1), `common/tls/reality_conntest_lx.go` | `reality` child of `tls`: `accepted` / `dest_cert` / `invalid_cert` |
| fakeip | `dns/transport/fakeip/store.go` (+1), `store_lx.go` | read-only access (ranges, persistence, address ↔ domain) and a pool-wrap counter; `connectIP` in the range ends `route` FAILED with `fakeip=no_record` |
| Findings | `common/lxtrace/findings_lx.go`, `daemon/started_service_conntest_lx.go` | all 15 codes of §6 with levels, pure functions over the summary and the core state (TUN options and rules from the running config, the fakeip store, `router.Rules()`); libbox and the CLI already carried them |
| Root cause | `common/lxtrace/trace_lx.go`, handler | a failure inside a stage that ended OK after it is recovered (MASQUE h3→h2, TrustTunnel session retry) and is not the root; `DEPTH_CONNECT` with the first hop up has no root cause |
| Stand | `lx-test/conntest/conntest_hysteria2_lx_test.go` | Hysteria2 node: path, `reuse=uncontrolled` under `fresh`, wrong password → `class=auth` root |
| CI | `.github/workflows/lx-ci.yml` | fakeip, masque and the REALITY tests of common/tls added to the SPEC 139 step |

### Fixed after the review

- A transport retry left its failed first attempt as the root cause when a
  later stage failed: the root rule now skips failures recovered by an
  ancestor ending OK after them. The first version skipped any failure
  under an OK ancestor and broke the XHTTP late refusal (the lazily dialed
  transport returns before the server refuses); the timing condition keeps
  it.
- `fakeip_pool_wrapped` fired after a restart with a persisted store: the
  first pass resumes mid-range, so the interval is measured only between
  two wraps.
- `excluded_from_vpn` gave `include_uid` for a uid-only source under
  `include_package`: an include verdict now needs every list in use to be
  checkable.
- `reuse=uncontrolled` was missing for the gRPC transport.

### Deviations and limits (written into the SPEC)

- Appendix A changed: the WG endpoint's own detour and peer lookup run on
  the endpoint's context and never show; `wake` is a leaf, `wg_handshake`
  its sibling; `reality` is a child of `tls`.
- Hysteria2 and TUIC open QUIC on the client's long-lived context: the hop
  is one opaque `dial`, classified by the error. Tracing inside is not
  planned (§7): it would take a sing-quic fork for little gain.
- MASQUE success reports `status=2xx`: the transport does not return the
  exact code.
- Finding levels were not in the SPEC; chosen and written into §6.
  `quic_rejected` for TCP and `fakeip_pool_wrapped` are approximate (§7).
- Criterion 5: a wrong `public_key` gives `dest_cert` only with a publicly
  trusted dest certificate; with a self-signed one it is `invalid_cert`.

### Known, not fixed

- A probe touches shared state in upstream DNS code: a retry error on the
  test's own DoQ connection calls `Reset()` on the production pool
  (`dns/transport/quic/quic.go`), and closing a fresh multiplexed
  connection resets `demoteFailures` (`dns/transport/multiplexer.go`).
- A QUIC session opened by a test (TrustTunnel h3, MASQUE, a shared DoQ
  connection) keeps the dial context's values, the trace among them, for
  its lifetime (quic-go builds the connection context with
  `WithoutCancel`): memory only, no behaviour.

### After rc.3

- A redirect gave HTTP 0 with no root cause (field, phone, `https://ya.ru`
  answering 302 through the router). The HTTP client followed the
  redirect, the second connection was refused (one routed connection per
  test), and the routed pipe closing with a copy error after the exchange
  was taken for a path failure, so `http` was SKIPPED and the error lost.
  Now a 3xx is the answer (`CheckRedirect` returns the last response,
  `location` on `http`), and the routed connection's close error counts as
  a path failure only before the first-hop dial ended OK; after that the
  running exchange stage takes the client's error.
- DoH and DoH3 under `fresh` run on a one-off client closed after the
  exchange (`https_fresh_lx.go`, `quic/http3_fresh_lx.go`); the `dns`
  stage gets `connection=new`, `pool=detached`; a fresh query's timeout
  does not reset the production DoH client.
- `wg_handshake` names the endpoint's detour (`detour`).
- CI: `dns/transport/quic` added to the SPEC 139 step.

### After lx.24

- A DNS group's parallel query left its losers `FAILED` (field, LxBox
  v2.25.18-rc.3: under a group step that ended OK, two `tls` stages to a
  DoT server closed `FAILED` 5 ms after their TCP connect). The group runs
  every member on the request's context; once one answers, the DNS client
  cancels that context, and a member caught in its TLS handshake ends with
  `context canceled`. `lost_race` was set only on the dialer's socket
  stages, and the members' dial stages sat side by side under the group
  with only the server address (issue #59 reopened; the fastest election
  showed the same for DoT and DoH).
  - Each member the group asks gets a `dns_member` stage (subject = tag,
    `type`, `outbound`) in every path: single, survival, fan
    (`dns/transport/group/conntest_lx.go`). In the fan, `collectFan` closes
    the winner's stage OK, a participant that ended after it `SKIPPED` with
    `lost_race=<winner's dns_member id>`, and a participant that failed on
    its own while the request was alive `FAILED`.
  - `Stage.EndRace` (`common/lxtrace`) closes a stage that failed on a
    cancelled context — not a timed-out one — as `SKIPPED` with
    `lost_race=0`; the `tls` stage (`common/tls/conntest_lx.go`) and the
    `dns` stage of a failed lookup (`dns/client_trace_lx.go`) use it. The
    two `// lx: SPEC 139` calls in `common/tls/client.go` now pass the
    handshake's context; no new insertion in upstream files.
  - Tests: `TestEndRace`, `TestLxHandshakeCancelledLostRace` /
    `TestLxHandshakeTimeoutStaysFailed`, `TestDNSStageCancelledLostRace_LX`,
    `TestParallelOwnFailureStaysFailed_LX`, `TestSingleMemberStage_LX`, and
    `TestParallelLoserHandshakeLostRace_LX` — a real DoT member stalled in
    its handshake against a fast member through `dns.Client`, red before the
    fix with `context canceled`.
- CI: `dns/transport/group` added to the SPEC 139 step; the DNS group's
  tests ran in no CI step before.

### Verification

```
go build ./...  (no tags / LX_TAGS; windows, linux; android libbox with the AAR tags)   ok
go vet (LX_TAGS) on the touched packages                                                  clean
go test -race -tags LX_TAGS,with_lx_chain: common/lxtrace, common/dialer,
  common/trafficcontrol, common/interrupt, daemon, experimental/libbox, dns/...,
  protocol/{group,chain,masque/...,trusttunnel}, transport/{trusttunnel,v2rayxhttp},
  route, cmd/sing-box, lx-test/{conntest,chain}                                           ok
go test -race (CI wireguard step tags): transport/wireguard, protocol/wireguard, route,
  adapter/endpoint, common/lxclosewatch; lx-test/startclose                               ok
go test ./common/tls/ -run 'Reality|Lx'                                                   ok
make -f Makefile.lx lx-check                                                              ok
```

## Addition 2026-11-29 — response headers

The result carries the headers of the same response the test made
(`responseHeaders`, `headersTruncated`), under the rules of SPEC 058 §2.4,
shared helper `daemon/response_headers_lx.go`. They are not written to stage
attrs, the trace or the log. Redirects are still not followed; following one
is a new test on `Location`, started by the client. The CLI prints the headers
under the `http:` line. Checked by unit tests and live through WARP MASQUE
on 2026-11-29 (`cdn-cgi/trace` 200 with `Server` and `Cf-Ray`; `http://google.com/`
301 with `Location`).

## Addition 2026-12-01 — STUN test through the router (§3.5)

Built on `lx` in five commits (proto, daemon, libbox, CLI, group fix).

- **Upstream touch.** One `// lx:` block in `StartSTUNTest` (6 added lines with the markers)
  (`daemon/started_service.go`): an empty tag goes to `startSTUNTestLx`;
  the stub twin without `with_lx_command` answers "not handled", and the
  upstream path runs as before. One marked line in `cmd/sing-box/cmd_api_stun.go`.
  The proto gets fields 100–103 of `STUNTestProgress` inside the lx block.
- **Daemon.** `daemon/started_service_stun_lx.go`: the STUN client writes into
  an in-memory packet pipe (`daemon/packet_pipe_lx.go`) whose server end goes
  to `RoutePacketConnectionEx` with inbound type `lx-stun-test`, the server as
  given and a loopback source; the trace is a probe at full depth. The test
  takes one of the 4 slots (`busy`), answers `Unavailable` without a router,
  and repeats the last progress next to every stage. A refusal before
  `Routed` (a `reject` rule) is written as a `FAILED` `route` stage through
  the helper shared with the connection test (`beginRefusedRoute`).
- **The STUN clock.** The upstream RTO (500 ms, three sends, about 3.5 s)
  starts with the first packet, while the route and the first-hop dial are
  still running. When STUN fails before the dial has ended, the handler
  waits for the outcome of the path (at most the 15 s test timeout): a failed
  dial is the error and the root cause, not the STUN timeout.
- **libbox.** `StartSTUNTestWithStages`, `STUNTestStagesHandler`,
  `STUNTestStagesResult` in `_lx.go` files without a build tag, like the
  `StartConnectionTest` client: the proto fields exist in every build.
  Upstream `StartSTUNTest` and its types are untouched.
- **CLI.** `sing-box api stun` prints the stages of a routed test with the
  `connection-test` tree printer and the root cause of a routed failure.
- **Group stage (criterion 15).** Confirmed by a test, then fixed:
  `traceGroup` followed the picked member to its leaf for TCP. A flat member
  was right; a member that is itself a group with a different UDP node gave
  the TCP node in the `group` stage. The pick's network is now passed through.

Tests (`-race`, `LX_TAGS`): `daemon` (criteria 13, 14, a SOCKS first hop
that fails after 5 s, busy, the pipe: addresses both ways, deadlines on both
ends, Close unblocks both, a full queue drops, no goroutines left),
`protocol/group` (flat and nested UDP pick), `experimental/libbox` (event
dispatch, the 038 guard). Criterion 16: `daemon` without `with_lx_command`,
an empty tag fails on `route.final` (`block`) with no lx field set.

**Not as written / open.**

- **Root cause of a failed test in libbox** (fixed in review, 2026-12-01): in the
  first version a failed test went to `OnError` and its `RootCause` did not reach
  the client. `STUNTestStagesResult` got an `Error` field; a failed test arrives
  in `OnResult`, `OnError` is a transport failure only (§3.5).
- **Timeout** (fixed in review): the test was capped by the connection test's 15 s;
  on a slow path that cut the NAT type detection short and reported a stricter
  type. There is no timeout of its own now, as upstream; the safety cap is
  2 minutes, and the wait for the dial's outcome after a STUN failure is at most 15 s.
- A first-hop dial that succeeds only after the STUN binding has timed out
  ends as a STUN timeout with `rootCause` 0: the path came up, too late.

**Released.** `v1.14.6-lx.42-rc.1` (605e76feb, 2026-12-01), then
`v1.14.6-lx.42` (a285f281b, 2026-12-01). `lx-ci` green on the code commit
(run 46565184701); both release builds green (runs 46567273327 and
46575004555: 13 builds and both AARs).

**Live checks of rc.1 (2026-12-01).**
- The owner's router through the launcher: a STUN test to
  `stun.rtc.yandex.net` by the routing rules went direct by the rule for
  Russian services, the stages are shown.
- L×Box dev.171 on the emulator (Android 36.1): the external address by the
  rules equals the one through the explicit node of the final; a temporary
  rule `stun.cloudflare.com → direct-out` moves the test to the host's
  address; the stage tree (`route` → `group` → `dial` → `group` → `auth` →
  `dns`) matches the route; with a rule the tree is `route` → `dial direct`
  → `lookup` → `udp`; through an explicit node there are no stages; a
  `reject` rule gives the error `rejected` and a failed `route` stage. The
  same run found the NAT type detection timeout of a cold node, fixed in
  [SPEC 170](../170-STUN_NAT_TYPE_RTO_CAP/SPEC.md).

**Not verified.** The stage output of `sing-box api stun` against a live
daemon. Criterion 15 is checked on the group with stub nodes, not end to end
through the router with a real urltest run.

## Addition 2026-12-01 — network quality test through the router (§3.6) and a manual group by tag (§4)

Done on `lx` in one code commit (6b410d044).

- **Upstream.** One `// lx:` block in `StartNetworkQualityTest`
  (`daemon/started_service.go`, 7 lines with the markers): for an empty
  tag the dialer and the release of the limits come from
  `networkQualityDialerLx`; the rest of the function is upstream. The stub
  twin without `with_lx_command` returns the upstream dialer. Proto,
  libbox, the CLI and `common/networkquality` did not change.
- **Daemon.** `daemon/started_service_nq_lx.go`: each TCP connection of
  the test is a `net.Pipe`, the server end goes to `RouteConnectionEx`
  with the inbound type `lx-nq-test` and the destination as the test
  dialed it. The dialer implements `dialer.ResolveDialer`, so it takes
  the place of the upstream one with no resolution in advance. Each
  connection runs under its own probe trace without stage emission: the
  rule counters do not count it.
- **Router refusal.** The router closes the pipe before it reports the
  reason. The client end is wrapped: on a break with no byte received it
  waits for the reason up to 200 ms and returns it instead of EOF. In the
  error of the test it reads `fetch config: Get "…": rejected`.
- **Limits.** Its own slot for one quality test through the router and
  one test slot, both without waiting; taken — `busy`. `http3` with an
  empty tag is an error before the limits and the connections.
- **Manual group by tag.** `lxtrace.UnfoldSelectors` (a wrapper over the
  former `unfoldSelectors`, which now returns the node and the groups
  passed); `runViaNode` writes a `group` for each selector and names the
  node with `via_group` in `dial`. The dial goes through the group
  itself. At `DEPTH_ROUTE` by tag there are still no `group` stages:
  there is no dial.

**Checked by tests** (`./daemon/`, `./common/lxtrace/`, with `-race` and
without the tags): criteria 17–20 and 22. Criterion 17 is a full
`networkquality.Run` on a loopback stand: 63–64 `lx-nq-test` connections
through `direct` with `route.final = block`, the destination stayed a
domain, the rule counters did not move. `lx-ci` on 6b410d044 is green.

**Measurement on the NanoPi (criterion 21), 2026-12-01.** 4×Cortex-A55, a
VLESS + REALITY node and `direct`, 5 runs of each path alternating, the
default test (parallel, 20 s). Medians, test with a tag → through the
router:

| Pair | Down, Mbps | Up, Mbps | RPM down | RPM up | Idle, ms |
|------|------------|----------|----------|--------|----------|
| Node | 76.4 → 73.9 (−3.3 %) | 91.4 → 89.5 (−2.1 %) | 172 → 107 (−37.8 %) | 294 → 219 (−25.5 %) | 249 → 231 |
| `direct` | 72.8 → 72.8 (0 %) | 87.0 → 90.0 (+3.4 %) | 191 → 151 (−20.9 %) | 283 → 217 (−23.3 %) | 167 → 166 |

- **Speed and idle latency** do not differ: the difference of the medians
  is smaller than the spread between runs of one path (59–91 Mbps down on
  `direct`).
- **RPM through the router is lower by 21–38 %**, RPM down is lower in
  all ten pairwise comparisons. The cause is the way it is measured, not
  the channel: the test averages the TCP connect, TLS and first response
  times; a dial through the pipe yields no TCP connect time (only Go's
  network dialer reports it), and the connection setup lands in the TLS
  time. Instead of the mean of three values of one exchange each it is
  the mean of two, one of which is two exchanges. The explanation is
  derived from the code of `runProbe` and was not checked by a separate
  experiment.
- **CPU.** Under load the daemon takes about 100 % of one core through
  the router against 60–70 % with a tag; the board is not saturated
  (25–38 % of four cores).
- **Live** on the board: `http3` with an empty tag — `http3 through the
  router is not supported, pass an outbound tag`; a second simultaneous
  test — `busy`; the connections in the list are `lx-nq-test` through the
  node by the rule.

**Not checked.**
- The speed ceiling of the pipe itself: the board's channel topped out at
  70–90 Mbps, nothing higher was measured.
- HTTP/3 with an explicit tag (the path is upstream, unchanged).
- Criterion 22 live in the launcher and L×Box.

**In passing.** On a board without IPv6 the upstream test with the tag
`direct` occasionally fails on an AAAA address (`network is
unreachable`); through the router as well. This is the behaviour of the
upstream dial, outside this task.

## Open

- Device run: the LxBox screen against this core, `api connection-test` on
  a router with a real DNS detour; #59 stays open until then.
- The two known probe side effects above.
