# SPEC: 051 — UPSTREAM_MERGES

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md)

| Field | Value |
|------|----------|
| Type | R (sync) — a permanent task: all merges of `upstream/stable` into `lx`. Each merge is an entry in [HISTORY.md](HISTORY.md) |
| Status | O — live; closed only together with the fork |
| Base | `upstream/stable` = `45705f2fd` (v1.14.9, 2026-12-11), merge `4ff7b16ad`, drift 0 at the time of the merge |
| Related | [FEATURE 005](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md) (the watchlist DROP / REWORK / HOLD / CONSTRAINT), [runbook](../../../docs-lx/lx-release-runbook.md) (the ritual), [FEATURE 004](../../FEATURES/004-HOTFIXES/FEATURE.md) (the hotfix register), [155](../155-UPSTREAM_MIGRATION_1_15/SPEC.md) (the move to the 1.15 line — separately) |

Since 2026-12-08 syncs do not get their own numbers; all of them are kept here, under the number of the first sync task (the owner's decision). Before that a large merge was a separate task: 051, 095, 102, 109, 117, 140, 154, 166, 169, 171, 177. Their texts lie whole in [HISTORY.md](HISTORY.md): the own text of 051 (the merge of 235 commits of `upstream/testing`) is the entry [051](HISTORY.md#sync-051); the directories 095–171 no longer exist, their numbers are taken by Roadmap rows in [SPECS/README.md](../../README.md) (the owner's decision 2026-12-08); the number 177 went to another task. The directory was renamed from `051-UPSTREAM_MERGE_235` to `051-UPSTREAM_MERGES` (the owner, 2026-12-08).

## 1. How to keep it

- **A merge is an entry in HISTORY.md, at the top.** The heading is `## YYYY-MM-DD — v<X.Y.Z> + N`, preceded by the anchor `<a id="sync-YYYY-MM-DD"></a>` (the date of the merge commit). The row in the table of contents of HISTORY.md is also at the top. The sections of an entry follow the pattern of the latest syncs: what upstream brought (a table of commits), submodules, core conflicts, auto-merge, accepted behavior changes, dependencies, FEATURE 004 hotfixes, checks, the run by the runbook §1.4, what is left.
- **SPEC.md is rewritten for the new state** in the same commit: the base (§2), the last sync and its tail (§3), the behavior changes in force (§4), hotfixes (§5), the conflict zone (§6). What stopped being current stays only in the history.
- **Constraints that outlive syncs** (the outcomes DROP / REWORK / HOLD / CONSTRAINT) are kept in the watchlist of [FEATURE 005](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md); a sync entry links to a watchlist row instead of copying it.
- **A separate task** is needed only for a move to a new upstream minor line (like [155](../155-UPSTREAM_MIGRATION_1_15/SPEC.md)) or for work that a sync caused but that lives longer than it (a hotfix, a rework of a feature). A change of old behavior because of a sync is made in the task that owns that behavior.
- References from outside (changelog, release notes, issues) lead to the entry: `https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-YYYY-MM-DD`.

## 2. Current base

| | Value |
|---|---|
| `upstream/stable` in `lx` | `45705f2fd` — v1.14.9, merge `4ff7b16ad` (2026-12-11). Measure drift with the runbook §2 before every tag |
| `upstream.version` | `1.14.9` |
| Go | `go.version` = `go1.26.11`, as upstream; `go` in `go.mod` is `1.26.0` |
| `go.mod` | four `replace` on the fork submodules; `x/*`, `grpc`, `genproto`, `go-jose`, `pion/dtls`, `pion/transport` are newer than upstream, marked `lx:` |
| `CRONET_GO_VERSION`, NDK, JDK, protoc | match upstream or are marked `lx:` (NDK r28c) |

The fork submodules (gitlinks at `4ff7b16ad` and later):

| Submodule | Gitlink | What we hold on top of upstream (among other things) |
|---|---|---|
| `sing-tun` | `cab9bc0` — a merge of the upstream pin `9920e84` | [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) accept loop self-heal, [173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md) `rp_filter` restore |
| `wireguard-go` | `ab64027` | AWG, [025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md), [026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md), [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) |
| `gvisor` | `117243a` | [048](../048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md) |
| `utls` | `5b1d579` | [086](../086-UTLS_FORK/HISTORY.md#task-086), [087](../086-UTLS_FORK/HISTORY.md#task-087), [118](../086-UTLS_FORK/HISTORY.md#task-118), [122](../086-UTLS_FORK/HISTORY.md#task-122) |

## 3. The last sync and what is left from it

v1.14.9 (4 commits, merge `4ff7b16ad`, 2026-12-11) — the entry [2026-12-11](HISTORY.md#sync-2026-12-11). The build under `LX_TAGS`, the tests of the touched packages and lx-ci are green; the dry run of the release matrix, a router run and the AAR on the emulator were not done.

The previous one: v1.14.8 + 5 (17 commits, merge `474f5c2f3`, 2026-12-07) — the entry [177](HISTORY.md#sync-177); all its checks are green (177 §8, §10).

What is left:

- the v1.14.9 sync goes out in `v1.14.9-lx.54`; the macOS `auto_route` fix is not checked on a live Mac.
- A finding from 177 §10 and 171 §10 — the first A query after start hangs for 10 s — is handled by the owner's separate task [177 DNS_UDP_QUERY_RETRANSMIT](../177-DNS_UDP_QUERY_RETRANSMIT/SPEC.md) (in `lx`, shipped in `v1.14.8-lx.51`).

## 4. Upstream behavior changes in force

What upstream changed and we accepted without our own edit. Details and checks are in the history entries.

- **TLS fragmentation** also cuts the second ClientHello after a HelloRetryRequest (1.14.8; [177 §5](HISTORY.md#sync-177)).
- **UDP/QUIC sniffing** waits for no more than 16 buffers and one shared deadline (1.14.8; [177 §5](HISTORY.md#sync-177)).
- **TLS inbound:** `client_certificate_public_key_sha256` without `client_certificate` requires a client certificate, both keys together are a config error (1.14.8; [177 §5](HISTORY.md#sync-177)).
- **Taildrop:** the receive folder has `0700` permissions, a symlink pointing outside does not lead out (1.14.8; [177 §5](HISTORY.md#sync-177)).
- **Local rule sets:** the core does not watch a set that no rule references; replacing such a set in lxd answers `pending` ([SPEC 159](../159-LXD_RESOURCE_REPLACE/SPEC.md) §2.3; [177 §5](HISTORY.md#sync-177)).
- **auto-redirect:** DNS to an address from `route_address` is intercepted; the default marks are `0x2023`/`0x2024`/`0x2025` (1.14.7–1.14.8; [171 §5](HISTORY.md#sync-171), [177 §5](HISTORY.md#sync-177)).
- **The remote API client** does not request the gRPC service config (1.14.8; [177 §5](HISTORY.md#sync-177)).
- **macOS `auto_route`** does not remove the routes of other interfaces and sets the IPv6 interface prefix; **iOS/tvOS App Store builds** reject `tun.loopback_address` (1.14.9; [2026-12-11](HISTORY.md#sync-2026-12-11)).
- **REALITY:** on a verification failure an error at once, the decoy request to dest runs in the background ([171 §5](HISTORY.md#sync-171)).
- **The DNS pool:** the idle timer of the shared connection is in the multiplexer, together with EDNS0 TCP keepalive ([171 §5](HISTORY.md#sync-171)).
- **TUN:** DNS to port 53 at an arbitrary address is not intercepted at the TUN level, it is caught by `hijack-dns` rules ([171 §5](HISTORY.md#sync-171)).
- **The dialer:** with `auto_detect_interface`, `route.default_interface` does not override auto-detection ([171 §5](HISTORY.md#sync-171)).
- **uTLS:** with ALPN without `h2` the Chrome fingerprint does not send ALPS ([171 §5](HISTORY.md#sync-171)).
- **`ResetNetwork`** is not triggered by a change of the default interface with `routing_mark` without `auto_detect_interface`; with `default_interface` — only by its change ([169 §4](HISTORY.md#sync-169)).
- **urltest:** the selection is atomic, the history is written in a batch at the end of a run and notifies once per batch; a dial timeout does not erase a node's history; after the history is erased upstream itself reselects the node, on a dead path the selection is carried over by our [054](../019-URLTEST/HISTORY.md#task-054) ([166 §5](HISTORY.md#sync-166)).
- **Managers:** dependency sorting and reference checks are in `Initialize`; the rule for stands is in the watchlist of FEATURE 005 ([166 §4](HISTORY.md#sync-166)).
- **The lifecycle** of components is `Start(stage, scope)` with cleanup via `scope.Add`, without `Close`/`Remove` on the managers ([117](HISTORY.md#sync-117)).
- **The router resolves groups itself** (`OutboundChain`, `AttachConnection`); urltest is left on its own `DialContext` ([140 §3](HISTORY.md#sync-140)).

## 5. FEATURE 004 hotfixes after the last sync

A summary of outcomes for the hotfixes from the entries 166 §7, 169 §7, 171 §7 and [177 §7](HISTORY.md#sync-177). The source of truth and the removal conditions are the register [FEATURE 004](../../FEATURES/004-HOTFIXES/FEATURE.md).

| Hotfix | State |
|---|---|
| [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) | kept: upstream added a field `udpDelivered` to `stack_system.go`, did not touch the accept loop |
| [173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md) | kept: upstream has no `rp_filter` restore |
| [163](../163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.md) | kept: the seam moved to `writeClientHello` |
| [161](../161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) | kept: removed by sync 166, brought back by sync 171 — upstream removed the SOCKS/HTTP handshake limit ([171 §7](HISTORY.md#sync-171)) |
| [029](../029-ENDPOINT_DETOUR_START_ORDER/SPEC.md), [046](../046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md), [047](../047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md), [050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md), [054](../019-URLTEST/HISTORY.md#task-054), [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md), [085](../085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md), [088](../088-REALITY_FRAGMENT_BYPASS/SPEC.md), [125](../019-URLTEST/HISTORY.md#task-125), [150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md), [099](../099-GETURL_NAIVE_NIL_REMOTEADDR_PANIC/SPEC.md), [136](../136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md), [162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.md), [175](../175-TAILSCALE_STATE_RECOVERY/SPEC.md) | kept, upstream did not close their zones in the latest syncs |
| [069](../069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.md), [147](../147-CACHEFILE_RELEASE_TAKEOVER/SPEC.md) | kept in part: for 069 the Windows predicate (the half about the port was closed by upstream in the fork), for 147 the `cache.db` takeover |
| [045](../045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.md), [157](../157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.md), [130](../130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC/SPEC.md), the selection race from [139](../139-CONNECTION_TEST/SPEC.md), the FakeIP half of [147](../147-CACHEFILE_RELEASE_TAKEOVER/SPEC.md) | removed by sync 166 ([166 §7](HISTORY.md#sync-166)) |
| [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) | removed by sync 140 |
| [084](../084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md) | removed by sync 109, the guards stay |

## 6. The conflict zone of the next merge

Files where our delta lies inside upstream code. An auto-merge audit (the set of "+/−" lines of the lx delta before and after the merge) is done for each one that upstream touches.

- `go.mod`, `go.sum` — our `replace` and newer pins.
- `common/tlsfragment/conn.go` — the SPEC 163 seam in `writeClientHello`.
- `protocol/group/urltest.go`, `protocol/group/selector.go` — the SPEC 168 modes, the SPEC 054 selection carry-over, `References()`.
- `dns/transport/conn_pool.go`, `dns/router.go` — the SPEC 139 seams.
- `route/network.go` — the SPEC 047 gate; `route/route.go` — `lx.sniff_guard`; `route/router.go` — the rule-set watcher (SPEC 159).
- `protocol/tailscale/taildrop.go` — the SPEC 149 insertions.
- `common/tls/reality_server.go`, the `common/tls` clients — the REALITY and uTLS seams.
- The `sing-tun` fork: `stack_system.go` (SPEC 040), `redirect_*` (SPEC 173).
- The other zones and the rules for resolving them — runbook §3.
