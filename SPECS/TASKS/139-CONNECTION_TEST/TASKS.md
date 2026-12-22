# TASKS 139 — StartConnectionTest

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

Two releases (SPEC §9). Release 1 closes #59;
release 2 is scoped from its field experience.

## Release 1

### Stage 0 — before code

- [x] FEATURE 006: the call in the table, rules and boundaries of the test as a black box (CONSTITUTION §3.1 в)

### Stage 1 — wire and skeleton

- [x] `started_service.proto`: `rpc StartConnectionTest` and the messages of SPEC §3.1 inside `lx:begin/end lx_command`
- [x] `make -f Makefile.lx lx-proto`; revert protogen noise and gofumpt in `submodules/wireguard-go`
- [x] `common/lxtrace`: holder, `Begin`/`End`/`Mark`/`Attr`/`LostRace`/`Routed`, nesting via ctx, stream emit, resolve-cycle check, stage cap 512, root cause per SPEC §5.2; stub without the tag
- [x] Handler + stub: validation, semaphore of 4, timeout, source metadata (`PackageManager` only when present), cancellation
- [x] Through a node: the [058](../058-GET_URL_VIA_OUTBOUND/SPEC.md) path + trace
- [x] Through the router: `net.Pipe` → `RouteConnectionEx`, error from `onClose`
- [x] Insertion in `route/route.go`: `lxtrace.Routed` before the trackers (`route` stage + `DEPTH_ROUTE` stop, TCP and UDP)

- [x] Insertion in `route/conn.go`: first-hop `dial` around `DialContext` / `DialSerialNetwork` (TCP and UDP) — separate commit
- [x] HTTP client with `httptrace`: `target_tls`, `first_byte`, `http`
- [x] Root, result, `stagesTruncated`; all test connections closed at the end (SPEC §5.14); `OnError` only for transport failures (SPEC §3.3)

### Stage 2 — path to the node

- [x] Insertions: `default.go` (`tcp_connect`, conn wrapper), `detour.go` (`detour`, nested `dial`), `resolve.go` (`lookup` + cycle)
- [x] Insertions in `protocol/wireguard/endpoint.go` `DialContext`: `lookup` by rules, `tcp_connect` inside the tunnel
- [x] DNS: `client_log.go` → `dns` stage; insertion in `dns/router.go` (matched rule) — separate commit
- [x] TLS: insertion in `common/tls/client.go` (`tls`)
- [x] Our packages: XHTTP `transport`, `chain`, groups (choice, slot, `IsProbe` without penalties, history, degradation and stickiness)
- [x] `proxy_header` `NO_ACK` by node type
- [x] External modules: one `quic + auth` / `auth` stage per dial, classified by the error

### Stage 3 — depth and appDNS

- [x] `app_dns` for A, AAAA, HTTPS with the source metadata; `DisableCache` from `fresh` passed directly
- [x] `DEPTH_DNS` (implies `appDNS`), `DEPTH_ROUTE` (via `Routed`), `DEPTH_CONNECT` (end of the first-hop `dial`)
- [x] `network = "udp"` up to the route
- [x] `connectIP` without fakeip findings

### Stage 4 — libbox and CLI

- [x] Request with setters, handler, session, getters, iterators
- [x] [038](../038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md) guard with no exceptions
- [x] `api connection-test`

### Stage 5 — verification

- [x] Stand `lx-test/conntest`: in-process shadowsocks ×2 + trojan/TLS servers, test DNS over TCP, httptest target (Appendix A's AWG/Hysteria2/REALITY/XHTTP servers are not in-process — see IMPLEMENTATION_REPORT)
- [x] SPEC acceptance criteria 1, 3, 8, 9, 10, 11; criterion 2 without the finding
- [x] `-race` on `lxtrace`, `daemon` and the touched packages; build with and without the tags
- [x] lx-ci entries for the new packages: lx-ci runs tests only from an explicit list
- [x] `gofmt` on lx files

### Stage 6 — documents

- [x] FEATURE 006: sync with what landed
- [x] SPEC §10: insertion counts as landed
- [x] IMPLEMENTATION_REPORT.md
- [ ] Reply in #59 with a link to the commit, close it

## Release 2

### Stage 7 — reuse and fresh at nested levels

- [x] `app_dns` attrs from the field run (#59): one `answer` per record, `authority` on NXDOMAIN / NODATA, `source` / `cache_age`; `cache_age` on the cached `dns` stage (2 insertions in `dns/client.go`)
- [x] Insertions in `dns/client.go` (`DisableCache` from `lxtrace.Fresh`) and `conn_pool.go` (`created == false` → `REUSED`, `fresh` → new connection)
- [x] WG/AWG: `wake`, `wg_handshake`; `reuse=uncontrolled` for external modules
- [x] MASQUE and TrustTunnel `auth`

### Stage 8 — REALITY and fakeip

- [x] Verdict in `reality_client.go` (`accepted` / `dest_cert` / `invalid_cert`)
- [x] lx access to the fakeip store; wrap-counter insertion in `store.go`
- [x] `connectIP` from the fakeip range: `route` `FAILED` + findings

### Stage 9 — findings

- [x] `findings_lx.go`: all codes of SPEC §6 (`ip_rules_not_evaluated` from the selected rule index, no `matchRule` insertion)
- [x] Unit tests on synthetic traces

### Stage 10 — verification and documents

- [x] Stand: add Hysteria2 to `lx-test/conntest`
- [x] SPEC acceptance criteria 2 (the finding), 4, 5, 6, 7
- [x] `-race`, builds, lx-ci, `gofmt` as in stage 5
- [x] FEATURE 006, SPEC §10, IMPLEMENTATION_REPORT.md updated

### Stage 11 — after rc.3

- [x] A redirect is the answer: `CheckRedirect` → last response, `location` on `http`; the routed close error after the first-hop dial is not a path failure (field: 302 gave HTTP 0 with no root)
- [x] DoH / DoH3 under `fresh`: a one-off client, `connection=new`, `pool=detached`
- [x] `wg_handshake`: `detour` attribute
- [x] Hysteria2 / TUIC internal stages: not planned, reasons in SPEC §7

### Stage 12 — after lx.24

- [x] DNS group fan: a `dns_member` stage per member asked (subject = tag), so its dial stages sit under it; a participant that ended after the winner answered is `SKIPPED` with `lost_race=<winner's dns_member>`; inside, `tls` and `dns` cut short by the cancelled request ctx are `SKIPPED` with `lost_race` (`Stage.EndRace`) — issue #59 reopened: losing DoT/DoH `tls` were FAILED, subtrees unlabeled
- [x] CI: `dns/transport/group` added to the SPEC 139 step

### Stage 13 — response headers (2026-11-29)

- [x] `ConnectionTestResult.responseHeaders` / `headersTruncated` under the rules of [SPEC 058](../058-GET_URL_VIA_OUTBOUND/SPEC.md) §2.4; not in stage attrs, the trace or the log
- [x] libbox `Headers()` / `HeadersTruncated()`; CLI prints the headers under the `http:` line
- [x] Unit test: a 302 is the answer with `Location` among the headers, nothing leaks into stages; live through WARP: `cdn-cgi/trace` 200 with `Server` and `Cf-Ray`, `http://google.com/` 301 with `Location`

### Stage 14 — STUN test through the router (2026-12-01, §3.5)

- [x] SPEC §3.5, criteria 13–16, HISTORY.md; the owner's decision: an empty tag of `StartSTUNTest` goes through the router
- [x] Proto: lx fields 100–103 of `STUNTestProgress` (`stage`, `routed`, `rootCause`, `stagesTruncated`), regenerated
- [x] Daemon: `started_service_stun_lx.go` (handler, probe trace, test slot, refusal as the error and the root cause), `packet_pipe_lx.go` (two-sided packet pipe), stub twin; one `// lx:` block in `StartSTUNTest`
- [x] libbox: `StartSTUNTestWithStages`, `STUNTestStagesHandler`, `STUNTestStagesResult` (a failed test arrives in `OnResult` with `Error` and `RootCause`); upstream `StartSTUNTest` untouched
- [x] CLI: `sing-box api stun` prints the stages
- [x] `group` stage: the leaf of a nested group follows the network of the pick (criterion 15)
- [x] No timeout of its own (safety cap 2 min); the wait for the dial's outcome after a STUN failure is at most 15 s
- [x] Tests: criteria 13, 14, 16, busy, a failed first hop, the pipe (`-race`); criterion 15 at group level
- [x] Released: `v1.14.6-lx.42-rc.1`, `v1.14.6-lx.42`
- [x] Live: the owner's router through the launcher (`stun.rtc.yandex.net` went direct by the rule, stages shown); L×Box dev.171 on the emulator with rc.1 (the routed path equals the explicit node of the final, a rule moves STUN to direct, the stage tree matches the route, `reject` shows a failed `route`)
- [ ] `sing-box api stun` stage output against a live daemon

### Stage 15 — network quality test through the router (2026-12-01, §3.6)

- [x] SPEC §3.6, criteria 17–21, HISTORY.md; owner's decisions: an empty tag of `StartNetworkQualityTest` goes through the router, no stages
- [x] The owner's approval of the section (2026-12-01); the limit: one quality test through the router at a time
- [x] Unfolding of a manual group on the `outboundTag` path (§4, criterion 22), a test
- [x] Daemon: the lx file (a dialer through the router, every connection a probe, a test slot, the router's refusal reason in the connection error), the stub; one `// lx:` block in `StartNetworkQualityTest`
- [x] `http3` with an empty tag — an explicit error
- [x] Tests: criteria 17–20 and 22 (`-race`); HTTP/3 with a tag was not run (the path is upstream)
- [x] Measurement on the NanoPi (criterion 21): speed within 3.4 %, RPM lower by 21–38 % (the way it is measured), figures in the report and the changelog
- [x] Release: `v1.14.7-lx.44`
- [ ] Open: the speed ceiling of the pipe on a channel faster than 100 Mbps; a comparable RPM through the router
- [ ] Open: HTTP/3 through the router (a pipe with backpressure instead of dropping)
