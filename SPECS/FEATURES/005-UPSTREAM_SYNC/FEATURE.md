# FEATURE 005 — UPSTREAM_SYNC — synchronization with upstream

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Process feature (the fork's permanent work) |
| Upstream | [SagerNet/sing-box](https://github.com/SagerNet/sing-box), branch `stable` (`testing` is the next minor line, drift is not measured against it) |
| Our branch | `lx` |
| State | A live watchlist; the current base and the syncs are in [SPEC 051](../../TASKS/051-UPSTREAM_MERGES/SPEC.md) |

## Purpose

The feature keeps the fork in step with upstream: it sets the order of merges and holds the list of
places where a move of upstream can break our changes without a conflict.

A merge itself catches only text conflicts. The second class of problems is more dangerous: upstream
changes the logic under our patch, the patch still applies cleanly, the tests are green, and the
behavior is no longer what was intended. The watchlist below exists for this class.

## Four outcomes

For each of our deltas there are four possible reactions to an upstream change:

| Outcome | What happened | What we do |
|-------|---------------|------------|
| **DROP** | Upstream fixed the same thing | We delete our patch |
| **REWORK** | It changed the logic under the patch: it applies, but the semantics differ | We rewrite for the new base |
| **HOLD** | It did not touch it | We keep it as is |
| **CONSTRAINT** | Its change puts a restriction on us | We write down a rule: "do not do X" |

`CONSTRAINT` is visible neither in the diff nor in tests. It is violated by someone who does not know
the history, so the rule and its reason are recorded here.

## Watchlist

A row refers to the task that owns the change; the task may belong to another feature.

| Ours | What we keep | Trigger (what to watch) | Outcome | Action |
|---|---|---|---|---|
| [010](../../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) | — (patch removed) | GRO gates of the receive path in `sing-wireguard/udp/batch_linux.go` | **CONSTRAINT** | GRO on Android comes from upstream and needs a 64 KiB read buffer: do not cut it. Reduce the memory of many WG nodes by the number of devices ([ENERGY](../008-ENERGY/FEATURE.md)), not by the buffer size |
| [013](../../TASKS/013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.md) | The test only | `NewPackageNameRegexItem` / `Match` | **DROP** + test | The implementation is part of upstream since 1.14. We keep the test: upstream does not ship its own, this is the only coverage |
| [029](../../TASKS/029-ENDPOINT_DETOUR_START_ORDER/SPEC.md) | The start-order fix | `startOutbounds`, `DetourDialer.Upstream()` | **HOLD** | If upstream moves detour resolution under the toposort barrier → DROP |
| [028](../../TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) | `UDPFragmentDefault` on the WireGuard and `masque-client` endpoints | `common/dialer` DF defaults | **HOLD** | The flag sets the option explicitly (`IP_PMTUDISC_DONT`) since sync [109](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-109); without that the fix does not work on Linux and Android. Upstream removed the flag from its own QUIC protocols, for `masque-client` over HTTP/3 the fork sets it. If upstream itself marks tunnel outbounds → DROP |
| [084](../../TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md) | — (patch removed) | `common/interrupt/group.go`, `conn.go` | **DROP** | Upstream moved `Close` out from under the mutex (`0ed951aa0`), the files equal the upstream ones. The guard tests of [084](../../TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md) remain: if upstream returns the close under the lock, they fail on merge |
| [157](../../TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.md) · [045](../../TASKS/045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.md) | — (patches removed) | `dns/transport/multiplexer.go`, `protocol/dns/handle.go`; `protocol/{trojan,vless}/outbound.go` | **DROP** | Sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166): upstream `3d071e6e4` serializes the DNS write on both sides, `ef408a1e1` adds the nil gate of the TLS dialer. The guard tests of [157](../../TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.md) remain: if upstream returns a write without a lock, they fail on merge |
| [064](../../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) | — (patch removed) | `protocol/group/selector.go`, `common/interrupt` | **DROP** | Upstream `03335338a` (v1.14.4) removed `Selector.NewConnection` and `NewPacketConnection` and attaches the connection through `AttachConnection`. The guard test is `interrupt_selector_lx_test.go` |
| [019](../../TASKS/019-URLTEST/HISTORY.md#task-019) · [109](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-109) | The `balancer` pool in `References()` | `route/reference.go`, `URLTest.References`, `adapter.Referrer` | **CONSTRAINT** | Upstream considers used only what is named in `References()` or `Dependencies()`; it closes idle connections of the rest. Any entity of ours that dials nodes (a pool, a chain, a DNS group) must name them there |
| [030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md) | `QuiesceForShutdown`: the router walks the endpoints of `outbound.Manager` and calls the method of every WG endpoint | `box.Close`, `Endpoint.Close`, `resumeMu`, `adapter.ShutdownQuiescer` | **HOLD** | If upstream introduces its own quiesce stage → REWORK, not DROP: our parallel close stays useful |
| [030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md) · [020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) | — (a rule) | `protocol/wireguard/endpoint.go` `onPauseUpdated` / `updateNetworkPause` | **CONSTRAINT** | Upstream `6364d9a5f` removed the reaction of the WG device to `EventDevicePaused` and `EventDeviceWake`: WG lives through device sleep, and [020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) relies on this. The rule: do not use the broadcast `DevicePause()` to quiet a WG device. No test noticed that the pre-pass of [030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md) had stopped working for this reason (lx.37 … v1.14.3-lx.22). Close sockets before stopping only by an explicit `QuiesceForShutdown`; `DevicePause()` in `Router.QuiesceForShutdown` only stops the pause tickers of urltest |
| [020](../../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) | idle-suspend | The signatures of `Endpoint`, `outbound.Manager` | **HOLD** | A change of these interfaces breaks the patch. The tick walks `Outbounds()`, the endpoints are there since `v1.15.0-beta.8`; a regression test guards it |
| [019](../../TASKS/019-URLTEST/HISTORY.md#task-019) | The modes, the pool and sticky in urltest | `protocol/group/urltest.go`, `metadata.Domain`, `NewURLTestGroup` | **HOLD** | The file is assembled from the upstream one with one-line insertions; our logic is in `urltest_*_lx.go`. On a merge check three seams: the atomic selection, the dial-error handling, the batched history write (sync [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166)) |
| [014](../../TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md) · [019](../../TASKS/019-URLTEST/HISTORY.md#task-019) | — (a rule) | `NewURLTestGroup`, the registration of `urltest.HistoryStorage` in `box.go` | **CONSTRAINT** | Without the history storage in the context a group fails with `missing URL test history storage`. `box.go` puts the storage there regardless of `with_clash_api`. Do not remove this registration and do not rely on ClashServer as the source: there is none in the AAR |
| [014](../../TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md) | Two sets of build tags | `release/DEFAULT_BUILD_TAGS` | **CONSTRAINT** | `with_clash_api` is turned off only in the AAR; desktop and CLI must keep it for external dashboards |
| [025](../../TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) · [026](../../TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) | The AmneziaWG layer `transport/wireguard/awg_layer.go` | The seams of the `sing-wireguard` fork (`lx.go`); message sizes and headrooms of the module | **HOLD** | After a bump run the tests of `transport/wireguard`: `awg_reference_test.go` holds the layer against the reference. A new message size or type word is dropped by the layer without an error |
| [040](../../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) | The `sing-tun` fork submodule and `replace` | Upstream commits `Update sing-tun` (a bump in `go.mod`) | **HOLD** | An upstream bump may be older than our base: on 2026-08-01 it pointed at the revision of 27.07, while the fork stood on 29.07. Compare the revision of the bump with our base; take it only if upstream is newer, and then rebase the submodule patch. Taken blindly, it rolls `sing-tun` back and wipes out `replace` |
| [193](../../TASKS/193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.md) | — (the fork submodule removed) | Upstream commits that bump `sing-quic` in `go.mod` | **DROP** | Upstream `1a2916e` hands over received datagrams in order in all three clients. The 1.14 line keeps the fork until the change reaches `stable` |
| [114](../../TASKS/114-WG_PEER_STATUS/SPEC.md) · [115](../../TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.md) · [149](../../TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.md) · [181](../../TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md) · [195](../../TASKS/195-WG_WARP_SESSION_REFUSAL/SPEC.md) | The `sing-wireguard` and `sing-tailscale` fork submodules and `replace` | Upstream commits that bump either of them in `go.mod` | **HOLD** | Upstream moves them together with `sing-tun`: carry our commits onto all the new pins before the core merge ([runbook §1.1](../../../docs-lx/lx-release-runbook.md#11-machine-check-the-forks-tip-against-gomod)). Taken blindly, the bump does not build: the core calls functions of the forks |
| [136](../../TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md) | The first `update()` outside the start path of `ReferenceManager.Start` | `route/reference.go` (`Start`, `loop`); sing-mux `client.go` (`offer`, `CloseIdleConnections`) — a bump in `go.mod` | **HOLD** | If upstream moves the first `update()` out of `Start` itself → DROP. If sing-mux stops holding `access` over `offerNew()` → DROP: the patch becomes superfluous. On a conflict in `Start` keep `update` single-threaded: `loop` is the only second caller |
| [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) | — (a rule) | `TransportManager.Initialize`, `outbound.Manager.Initialize`, `adapter.Referrer` | **CONSTRAINT** | Dependency sorting and the reference check are in `Initialize` (`9e0a6a393`, `4d6bcb1a5`), `Start` runs only the sorted result. Stands and any code that assembles managers by hand call `Initialize` after creating all nodes and check its error. A new lx node that dials others names them in `References()`, which returns `(outbounds, dnsServers)` |

## The merge ritual

1. **Check upstream drift** before any release tag and merge before the build, not after. The sign of
   "no drift" is `merge-base == tip upstream/stable`.
2. **Compare by commit subjects if the merge-base moved away** (`git log --format=%s`), not by hashes.
   Upstream rewrites history by force-push: already merged commits get other hashes, `git rev-list`
   counts them as new, and `<merge>^2` points at a dead branch. What is new is shown by
   `comm -23 <(upstream subjects) <(our subjects)`. If only a few commits are left, take them by
   `cherry-pick`: a second merge brings back the conflicts already resolved.
3. **Walk the watchlist**: for each trigger check whether the outcome changed.
4. **Build, run `gofmt -l` on the lx files and `lx-check`**, and only then set the tag.
5. **Restore the `wireguard-go` submodule** if it is `-dirty` after `make -f Makefile.lx lx-proto`:
   `gofumpt` touches it. Run `git checkout -- .` inside the submodule.
6. **Record the sync in [SPEC 051](../../TASKS/051-UPSTREAM_MERGES/SPEC.md)**: an entry at the top of
   its `HISTORY.md` and the new state in SPEC.md. No new task number is created for a sync.

## Tasks of the feature

| Task | Role | Status |
|--------|------|--------|
| [010 — WG_ENDPOINT_GRO_SPLIT_BRAIN](../../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) | The WG endpoint and GRO on Android: the patch is removed, a constraint on the buffer size remains (shared with [HOTFIXES](../004-HOTFIXES/FEATURE.md)) | D |
| [013 — PACKAGE_NAME_REGEX_RULE_ITEM](../../TASKS/013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.md) | A backport of an upstream feature; the implementation came with the base, the test remained | C |
| [051 — UPSTREAM_MERGES](../../TASKS/051-UPSTREAM_MERGES/SPEC.md) | All merges of `upstream/stable` into `lx`: the current base, the tail of the last sync, the behavior changes in force, the conflict zone; each merge is an entry in HISTORY.md | O |
| [110 — MASQUE_ON_UPSTREAM_TRANSPORT](../../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) | On the 1.15 line MASQUE and WARP run on the upstream `masque-client` endpoint; the fork's `masque` outbound is removed, the fork adds the short form `profile: cloudflare` (shared with [MASQUE_WARP](../009-MASQUE_WARP/FEATURE.md)) | I |
| [155 — UPSTREAM_MIGRATION_1_15](../../TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.md) | Moving the base to the 1.15 line (`upstream/testing`, now the slice of 2026-12-24), branch `lx-1.15`, prereleases `v1.15.0-lx.1-rc.N`; gVisor removed by upstream, the `tun.Go` stack, groups rewritten | I |

Until 2026-12-08 a large sync was a task of its own. Their texts are entries of the
[HISTORY.md](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md) of [SPEC 051](../../TASKS/051-UPSTREAM_MERGES/SPEC.md): [051](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-051), [095](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-095), [102](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-102), [109](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-109), [117](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-117), [140](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-140), [154](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-154), [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166), [169](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-169), [171](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171), [177](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-177).
There are no directories for the numbers 095–171, and number 177 was given to another task.

## Documentation

The merge and release ritual in detail —
[docs-lx/lx-release-runbook.md](../../../docs-lx/lx-release-runbook.md). The 1.15 line (`lx-1.15` on top of
`upstream/testing`) differs in the base, the submodules and the tags:
[section 6 of the runbook](../../../docs-lx/lx-release-runbook.md#6-the-115-line-what-differs).

## Maintenance notes

- **The watchlist is not a full inventory of the delta.** It is assembled from what the specs already
  record. A full inventory is separate work on the scale of an audit ([AUDITS](../010-AUDITS/FEATURE.md)).
- **A test guards semantics better than review.** Where possible, cover a watchlist row with a cheap
  test, as in [013](../../TASKS/013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.md), instead of relying on a look during the merge.
- **A move to a new minor line is not an ordinary merge.** The move 1.13 → 1.14 cost a re-graft of
  the submodule; such moves are planned separately.
