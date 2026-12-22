# FEATURE 005 — UPSTREAM_SYNC — synchronization with upstream

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Process feature (the fork's permanent work) |
| Upstream | [SagerNet/sing-box](https://github.com/SagerNet/sing-box), branch `stable` (`testing` is the next minor line in alpha, drift is not measured against it) |
| Our branch | `lx` (release; `lx-1.14` is the archived migration anchor) |
| State | A live watchlist; syncs are one task, [051](../../TASKS/051-UPSTREAM_MERGES/SPEC.md) |

The fork lives on top of someone else's base, and the base moves. This feature is about making sure
upstream's movement does not break us quietly.

The naive model ("merge, resolve conflicts, go") catches only one
class of problems — text conflicts. The second class is more dangerous: upstream **changed
the logic under our patch**, the patch still applies cleanly, the tests are green,
and the behavior is no longer what was intended. A merge does not find this — only
an explicit watchlist does.

## Four outcomes

For each of our deltas there are four possible reactions to an upstream change:

| Outcome | What happened | What we do |
|-------|---------------|------------|
| **DROP** | Upstream fixed the same thing | We delete our patch |
| **REWORK** | It changed the logic under the patch — it applies, but the semantics differ | We rewrite for the new base |
| **HOLD** | It did not touch it | We keep it as is |
| **CONSTRAINT** | Its change puts a restriction on us | Not code but a rule: "do not do X" |

`CONSTRAINT` is the least obvious and the most dangerous: it is visible neither in the diff
nor in tests, and it gets violated half a year later by someone who does not know the history.

## Watchlist

| Ours | What we keep | Trigger (what to watch) | Outcome | Action |
|---|---|---|---|---|
| [010](../../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) | — (patch removed) | `conn/bind_std.go` receive gates; `device/queueconstants_android.go` | **CONSTRAINT** | **Do not roll `MaxSegmentSize` back from 65535 to 2200**: GRO on Android is now native and needs a large buffer. Treat memory from multi-WG by the number of devices ([ENERGY](../008-ENERGY/FEATURE.md)), not by buffer size |
| [013](../../TASKS/013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.md) | The test only | `NewPackageNameRegexItem` / `Match` | **DROP** + test | The impl dissolved into the 1.14 base (became native upstream). We keep the test on purpose: upstream does not ship its own, this is the only coverage |
| [029](../../TASKS/029-ENDPOINT_DETOUR_START_ORDER/SPEC.md) | The start-order fix | `startOutbounds`, `DetourDialer.Upstream()` | **HOLD** | If upstream moves detour resolution under the toposort barrier → DROP |
| [028](../../TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) | `UDPFragmentDefault` on the WireGuard and `masque-client` endpoints | `common/dialer` DF defaults | **HOLD** | Sync 109: the flag began to set the option explicitly (`IP_PMTUDISC_DONT`), on Linux/Android the fix started to work only with it; upstream removed the flag from its own QUIC protocols; for `masque-client` over HTTP/3 the fork sets it. If upstream itself marks tunnel outbounds → DROP |
| [084](../../TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md) | — (patch removed) | `common/interrupt/group.go`, `conn.go` | **DROP** | Upstream moved `Close` out from under the mutex (`0ed951aa0`), the files equal upstream's. The 084 guards remain: if upstream returns the close under the lock, they fail on merge |
| [157](../../TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.md) · [045](../../TASKS/045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.md) | — (patches removed) | `dns/transport/multiplexer.go`, `protocol/dns/handle.go`; `protocol/{trojan,vless}/outbound.go` | **DROP** | Sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166): upstream `3d071e6e4` serializes the DNS write on both sides, `ef408a1e1` brings in the nil gate of the TLS dialer. The 157 guards remain: if upstream returns a write without a lock, they fail on merge |
| [064](../../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) | — (patch removed) | `protocol/group/selector.go`, `common/interrupt` | **DROP** | Upstream `03335338a` (v1.14.4) removed `Selector.NewConnection`/`NewPacketConnection` and attaches the connection through `AttachConnection`; the insertion went away with the sync, `SingPacketConn` was deleted 2026-11-12. The guard is `interrupt_selector_lx_test.go` |
| [019](../../TASKS/019-URLTEST/HISTORY.md#task-019) · [109](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-109) | The `balancer` pool in `References()` | `route/reference.go`, `URLTest.References`, `adapter.Referrer` | **CONSTRAINT** | Upstream considers used only what is named in `References()`/`Dependencies()`; it closes idle connections for the rest. Any entity of ours that dials nodes not from this list (a pool, a chain, a DNS group) must name them |
| [030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md) | `QuiesceForShutdown` (router → a walk over `EndpointManager` → the WG endpoint's `QuiesceForShutdown`) | `box.Close`, `Endpoint.Close`, `resumeMu`, `adapter.ShutdownQuiescer` | **HOLD** | If upstream introduces its own quiesce stage → REWORK (not DROP: our parallel close stays useful) |
| [030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md) · [020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) | — (a rule) | `transport/wireguard/endpoint.go` `onPauseUpdated` / `applyPauseEvent` | **CONSTRAINT** | Upstream `6364d9a5f` ("Fix WireGuard endpoint stopping on device sleep", ours since v1.14.0-lx.37) **removed the WG device's reaction to `EventDevicePaused`/`EventDeviceWake`**: WG lives through device sleep, and SPEC 020 relies on this. The rule: **hang nothing on the broadcast `DevicePause()`** as a way to quiet a WG device — the SPEC 030 pre-pass was dead for a month and a half exactly this way (lx.37 … v1.14.3-lx.22), unnoticed by any test. Closing sockets before stopping — only by an explicit `QuiesceForShutdown`; `DevicePause()` in `Router.QuiesceForShutdown` stays only to stop the pause tickers (urltest) |
| [020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) | idle-suspend | The signatures of `Endpoint`, `outbound.Manager`, `EndpointManager` | **HOLD** | An interface change = a rebase risk; the tick walks `Endpoints()`, a regression test guards the gap |
| [019](../../TASKS/019-URLTEST/HISTORY.md#task-019) | The pool and sticky in urltest | `protocol/group/urltest.go`, `metadata.Domain`, `NewURLTestGroup` | **HOLD** | The merge of 2026-07-30 touched upstream urltest (`history` → `*urltest.HistoryStorage`, `InterfaceUpdated`), but did NOT reach node selection — our pool/sticky apply as is. A full REWORK is still ahead |
| [014](../../TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md) · [019](../../TASKS/019-URLTEST/HISTORY.md#task-019) | — (a rule) | `NewURLTestGroup`, the `box.go` registration of `urltest.HistoryStorage` | **CONSTRAINT** | Upstream made the history storage **mandatory**: if it is not in ctx, the group fails with `missing URL test history storage` (before, it was silently created). This does not break us — `box.go` unconditionally puts the storage into ctx if it is not there, regardless of `with_clash_api`; **checked live**: a config with a `round_robin` group passes `check` on the AAR tag set without `with_clash_api`. A rule for the future: **do not remove this registration from `box.go`** and do not rely on ClashServer as its source — there is none in the AAR |
| [014](../../TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md) | Two sets of build tags | `release/DEFAULT_BUILD_TAGS` | **CONSTRAINT** | `with_clash_api` is turned off **only in the AAR**; desktop/CLI must keep it (external dashboards) |
| [025](../../TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) · [026](../../TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) | Fixes in the submodule | The `wireguard-go` tag | **HOLD** | Removal happens by a submodule bump, not by a core merge — check separately |
| [040](../../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) | The `sing-tun` fork submodule + `replace` | Upstream commits `Update sing-tun` (a `go.mod` bump) | **HOLD** | ⚠️ **An upstream bump cannot be taken blindly — it may be OLDER than our base.** The sync of 2026-08-01: `Update sing-tun` (`c8f7676`) led to the revision of 27.07, our fork is based on 29.07 (`2d9b8aed5fe2`) — taking it would have rolled sing-tun back and wiped out the `replace`. The rule: compare the date/revision of the bump with our base; take it only if upstream is **newer**, and then rebase the submodule patch |
| [193](../../TASKS/193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.md) | The `sing-quic` fork submodule + `replace`: the line's pin plus two commits (the datagram order in the `hysteria2`, `tuic` and `hysteria` clients) | Upstream commits that bump `sing-quic` in `go.mod`; SagerNet/sing-quic#28 | **HOLD** | A bump means a merge or a re-graft of the two commits onto the new pin, before the core merge. If upstream delivers received datagrams in order in all three clients → DROP: remove the submodule and the `replace` |
| [136](../../TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md) | The first `update()` outside the start path of `ReferenceManager.Start` | `route/reference.go` (`Start`, `loop`); sing-mux `client.go` (`offer`, `CloseIdleConnections`) — a `go.mod` bump | **HOLD** | If upstream moves the first `update()` out of `Start` itself → DROP. If sing-mux stops holding `access` over `offerNew()` → DROP (the patch becomes harmless but superfluous). A conflict in `Start` on merge = `update` stays single-threaded, `loop` is the only second caller |
| [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) | — (a rule) | `TransportManager.Initialize`, `outbound.Manager.Initialize`, `adapter.Referrer` | **CONSTRAINT** | Since `9e0a6a393`/`4d6bcb1a5` dependency sorting and the reference check are in `Initialize`, `Start` runs only the sorted result. The rule: stands and any code that assembles managers by hand call `Initialize` after creating all nodes and check its error (Go silently lets you drop it). A new lx node that dials others names them in `References()` of the new signature `(outbounds, dnsServers)` |

## The merge ritual

1. **Check upstream drift** before any release tag — and usually
   merge before the build, not after.
2. ⚠️ **Upstream rewrites history by force-push** (in summer 2026 `testing` was rewritten
   this way, then our base). The `git rev-list` counter lies — and so does `<merge>^2`: after a history rewrite the second
   parent points to a dead branch. The only reliable sign of "no drift" is
   `merge-base == tip upstream/stable`. If the merge-base moved away, compare **by commit
   subjects** (`git log --format=%s`), not by hashes: after a force-push already merged
   commits have other hashes, and git shows them as new. A technique that worked:
   `comm -23 <(upstream subjects) <(our subjects)` — what is left is what is really
   new. This is how on the merge of 2026-07-30 out of "210 commits ahead" only 5 turned out
   to be really new; they were taken by `cherry-pick`, not by a second merge (a second merge would have
   brought back 49 already resolved conflicts).
3. Walk the watchlist: for each trigger check whether the outcome changed.
4. Build, `gofmt -l` on the lx files, `lx-check` — and only then the tag.
5. The `wireguard-go` submodule: after `make lx-proto` it may stay `-dirty`
   because of `gofumpt` — restore with `git checkout -- .` inside the submodule.
6. **Record the sync in [051](../../TASKS/051-UPSTREAM_MERGES/SPEC.md)**: an entry in
   `HISTORY.md` at the top (anchor `sync-YYYY-MM-DD`, sections as in previous entries)
   and SPEC.md for the new state — the base, the sync tail, behavior changes,
   hotfixes, the conflict zone. A new task number is not created for a sync.

The detailed runbook is [docs-lx/lx-release-runbook.md](../../../docs-lx/lx-release-runbook.md). The 1.15
line (`lx-1.15` on top of `upstream/testing`) differs in the base, the submodules and the tags:
[section 6 of the runbook](../../../docs-lx/lx-release-runbook.md#6-the-115-line-what-differs).

## Tasks of the feature

| Task | Role | Status |
|--------|------|--------|
| [051 — UPSTREAM_MERGES](../../TASKS/051-UPSTREAM_MERGES/SPEC.md) | All merges of `upstream/stable` into `lx`: in SPEC.md — the current base, the tail of the last sync, the behavior changes in force, hotfixes, the conflict zone; each merge is an entry in HISTORY.md | O |
| [013 — PACKAGE_NAME_REGEX_RULE_ITEM](../../TASKS/013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.md) | A targeted backport of an upstream feature; the impl dissolved, the test remained | C |
| [155 — UPSTREAM_MIGRATION_1_15](../../TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.md) | Moving the base to the 1.15 line (`upstream/testing`, now v1.15.0-beta.4): branch `lx-1.15`, prereleases `v1.15.0-lx.1-rc.N`; gVisor removed by upstream, the `tun.Go` stack, groups rewritten | I |
| [110 — MASQUE_ON_UPSTREAM_TRANSPORT](../../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) | On the 1.15 line MASQUE and WARP run on the upstream `masque-client` endpoint; the fork's `masque` outbound is removed, the fork adds the short form `profile: cloudflare` (feature [MASQUE_WARP](../009-MASQUE_WARP/FEATURE.md)) | I |

Until 2026-12-08 every large sync was a task of its own. Their texts are entries
of the HISTORY.md of task 051. There are no directories 095–171, the numbers are taken by rows
of the Roadmap; number 177 was given to another task:

| Entry | What the sync brought |
|-----------|-----------------|
| [051 — UPSTREAM_MERGE_235](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-051) | The accumulated drift of 235 commits: merged (`f56680e0d`, 65 conflicting files), the fork submodules re-grafted onto the full upstream line (`a4da5d10f`, rc.6) |
| [095 — UPSTREAM_SYNC_1_14_1_PLUS_34](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-095) | v1.14.1 + 34 commits of `upstream/stable`; a re-graft of `wireguard-go` onto v0.0.7 (`lx-awg2-v007`) and a merge of the `sing-tun` pin 3e03774a; upstream closed SPEC 082 in two files and the race from 047; shipped in v1.14.1-lx.10 |
| [102 — UPSTREAM_SYNC_1_14_2](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-102) | v1.14.2 (7 commits): the `sing-tun` fork merged first with the pin ddaa4ca25e3b, `service/resolved` is the upstream form (the fork has no delta), the `route/network.go` seams intact; `upstream.version` 1.14.2 |
| [109 — UPSTREAM_SYNC_1_14_2_PLUS_15](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-109) | v1.14.2 + 15 commits without a tag: reference accounting and closing of idle connections, power reports, `Fix UDP fragmentation`, a pause in libbox; submodules unchanged; hotfix 084 removed, the `round_robin` pool added to `References()` |
| [117 — UPSTREAM_SYNC_SCOPED_LIFECYCLE](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-117) | v1.14.2 + 23 without a tag: the component lifecycle on `adapter.Scope` (`Start(stage, scope)`, cleanup via `scope.Add`, no `Close`/`Remove` on managers); the parallel close of endpoints (030) moved to a per-endpoint scope; chain and masque moved to `Lifecycle`, otherwise they would have silently not started and not closed |
| [140 — UPSTREAM_SYNC_1_14_4](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-140) | v1.14.4 (66 commits): the router itself unfolds groups (`OutboundChain`, `Selected`, `AttachConnection`, no `Now()`) — urltest is left on its own `DialContext` by trimming the chain (`resolveOutboundLx`), the SPEC 064 registration removed in favor of upstream's; the forks `wireguard-go` (sleep in key age) and `sing-tun` (upstream closed Windows 7, SPEC 130 simplified); Go 1.26.10 |
| [154 — UPSTREAM_SYNC_1_14_4_PLUS_9](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-154) | v1.14.4 + 9 commits without a tag: the DNS transport does not hold the TUN packet loop while a connection is being set up, request packing copies the message; the gVisor stacks of OpenVPN/OpenConnect close UDP on address change (the only conflict — our SPEC 052 timeout applied on top); the `sing-tun` fork at `620991c`; a cronet/naiveproxy bump |
| [166 — UPSTREAM_SYNC_1_14_4_PLUS_146](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) | v1.14.4 + 146: upstream's urltest is atomic, history is written in a batch, a dial error wipes the leaf and reselects (our hooks carried over, the SPEC 139 lock removed); sorting and the reference check are in `Initialize`; upstream closed 157, 045, the socks handshake and the FakeIP half of 147; the forks `wireguard-go` and `sing-tun` merged first |
| [169 — UPSTREAM_SYNC_1_14_6_PLUS_6](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-169) | v1.14.6 + 6 (18 commits): fixes of streaming DNS, network reset, auto-redirect, naive; conflicts only in `go.mod`/`go.sum`, the SPEC 168/139/047 seams merged without edits; the `sing-tun` fork at `7247a83`; Go 1.26.11, `upstream.version` 1.14.6 |
| [177 — UPSTREAM_SYNC_1_14_8_PLUS_5](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-177) | v1.14.8 + 5 (17 commits): Taildrop accepts files through the directory root, TLS fragmentation splits the second ClientHello after a HelloRetryRequest (the SPEC 163 seam carried over), UDP/QUIC sniffing limited, a bypass of client authentication on the TLS inbound closed, unpacking of the external UI ZIP; the `sing-tun` fork at `35c4fa5` (a conflict in `stack_system.go`, SPEC 040 in place) |
| [171 — UPSTREAM_SYNC_1_14_7](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171) | v1.14.7 (18 commits): asynchronous REALITY fallback, EDNS0 keepalive in DNS, DNS hijack by port in TUN removed, auto-redirect marks `0x2023…`; upstream removed the SOCKS/HTTP handshake timeouts — SPEC 161 restored; the `sing-tun` fork at `dcdf1d3` |

Watchlist entries refer to tasks of other features — this is normal: a task
may have two roles (what was fixed and what to watch).

## Maintenance notes

- **The register is filled from what is known.** The watchlist is assembled from what is already
  recorded in specs. A full inventory of the delta (314 files against
  `upstream/testing` at collection time) was not done — it is separate work on the scale
  of an audit ([AUDITS](../010-AUDITS/FEATURE.md)).
- **An invariant is stronger than review.** Where possible the guard of semantics is a cheap test
  (as in 013), not "look at it with your eyes on merge".
- **A full version migration is not an ordinary merge.** The move 1.13 → 1.14 cost
  a re-graft of the submodule; such moves are planned separately.
