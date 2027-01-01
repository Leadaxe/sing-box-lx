# SPEC: 155 — UPSTREAM_MIGRATION_1_15

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md)

| Field | Value |
|------|----------|
| Type | R (sync) — moving the fork base from the 1.14 line (`upstream/stable`) to the 1.15 line (`upstream/testing`) |
| Status | I (implemented) — 2026-11-05: `lx-1.15` contains `upstream/testing` (alpha.13 + 2), from then on the branch is synced slice by slice (the current one — in the row below, the progress — §5a); build and tests are green, live run on the NanoPi, prereleases `v1.15.0-lx.1-rc.N`, the first one 2026-11-05; not merged into `lx` (§5); the tails of §5a and a run on Android remain |
| Branch | `lx-1.15` from `lx` = `ec4b85566` (v1.14.4-lx.31), worktree `../sing-box-lx-1.15` with its own copies of the four fork submodules (no symlinks) |
| Upstream slice | `upstream/testing` = `6ce13cc068` (`v1.15.0-beta.8`, 2026-12-31), the thirteenth sync, in the branch `lx-1.15-sync-beta8`; the first pass went on `9f1cd1ef7` (alpha.13 + 2, 2026-11-03). The branch is refilled by force-push: the hashes in §2–§4 are valid for the slice of the first pass |
| Related | [107](../107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md), [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) (MASQUE), [048](../048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md) (gvisor patch), [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) (is removed), [117](../051-UPSTREAM_MERGES/HISTORY.md#sync-117) (scope is already ours); the 1.14 migration went in the `lx-1.14` branch |

Owner's decision, 2026-11-05: "let's make a 1.15 branch and start preparing in it". At that moment upstream
was at alpha.13; since 2026-12-12 it is in beta. The line lives in its own branch `lx-1.15`, is released
as prereleases `v1.15.0-lx.1-rc.N` and is not merged into `lx` (§5).

## Contents

- [1. What 1.15 brings](#1-what-115-brings)
- [2. Dependencies and submodules](#2-dependencies-and-submodules)
- [3. Trial merge (2026-11-05, `--no-commit`, rolled back)](#3-trial-merge-2026-11-05---no-commit-rolled-back)
- [4. Work (order)](#4-work-order)
- [5. Owner's decisions (2026-11-05)](#5-owners-decisions-2026-11-05)
- [5a. Progress](#5a-progress)
- [6. Acceptance criteria](#6-acceptance-criteria)

## 1. What 1.15 brings

`upstream/stable..upstream/testing` = 44 commits, 366 files, +20.8k/−6.0k. By weight for us:

| Commit | Essence | What it touches in our code |
|---|---|---|
| `2a32d0a5d` Add go TUN stack, `3c5862c6b` Remove dependency on gVisor | Own TCP/IP stack in `sing-tun` (`tun.Go`); gVisor removed from WG, Tailscale, OpenVPN, OpenConnect; the `with_gvisor` tag is gone; the TUN option `stack` is deprecated (removal in 1.17) | `LX_TAGS`, `lx-ci.yml`, `build_libbox`, the `gvisor` fork submodule (patch 048), ~30 files of `protocol/tailscale` with the `with_gvisor` constraint, 28 lx files in `transport/wireguard` on top of the rewritten stack, the `masque` outbound on the gVisor stack |
| `3ddbc0450` Add MASQUE support, `c14e9c15f` Rewrite HTTP proxy protocol | `masque-client`/`masque-server` endpoints, shared `transport/http`, CONNECT-UDP | Shared packages `protocol/masque`, `transport/masque` with our outbound; no collisions by package symbols (checked by top-level declarations) — builds side by side. Moving to their transport — [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) |
| `6231b40d7` Fix outbound group resolution and interruption for nested groups | `Selector.NewConnection`/`NewPacketConnection` removed, `AttachConnection`, `flow_tracker` (later replaced by `adapter/host.go` in `1a55e9ed2`) | Hotfix 064 and `SingPacketConn` are removed; our `protocol/group` delta (019/054/020/073) is laid on the rewritten `RealTag`/`Selected(network)` |
| `298e7af3e` Add tailcat support | Tailcat inbound/outbound, DERP `verify_client_*` | The `protocol/tailscale` package — our 8 lx files (status, toggle, control_https, headroom) |
| `b7eb47b30`, `7350365e7`, `32479aa1b`, `acc4693f7` auto-redirect on Android, bridge | — | Not touched directly; changes `route/`, `protocol/tun` |
| `bb2f9f454` Rework forward NAT, `a9077d3f7` backpressure, `1a55e9ed2` host flows, `9f1cd1ef7` close UDP on address change | Endpoint infrastructure: `UpstreamPort`, `WaitWriteInboundBuffers`, `adapter/host.go` | `protocol/wireguard/endpoint.go`, our 020/097/106/112 |
| `da47aa948` certificate SHA-256 pinning, `b52cbde10` dns_server_address, `4ddc0dafe` Prefixable, `1ad040e34` schema validation | Options and schema | `option/tls.go`, `option/wireguard.go` (conflict), `sing-box schema` (our option types) |
| `20fd7be5c` anytls moved to its own library, `d541b8cb8` | The `sing-anytls` dependency | `protocol/anytls/outbound.go` (lx marker) |

The rest (process search, cache file, mmap rule-sets, systemd, Xcode, docs) — no delta of ours.

The old 1.15 commits from earlier reviews (`Close idle connections`, `power report`, `Start(stage, scope)`,
`Fix UDP fragmentation`, `Fix interrupt group`) are already ours through stable ([109](../051-UPSTREAM_MERGES/HISTORY.md#sync-109), [117](../051-UPSTREAM_MERGES/HISTORY.md#sync-117), [140](../051-UPSTREAM_MERGES/HISTORY.md#sync-140), [154](../051-UPSTREAM_MERGES/HISTORY.md#sync-154)).

## 2. Dependencies and submodules

The `testing` pins differ from ours by minutes — these are the same snapshots taken for another branch:

| Module | Our pin (stable) | `testing` | Difference |
|---|---|---|---|
| `wireguard-go` | `e4d85ef2ed38` | `fdf0ad046586` | +2 commits (`device: Add blocking per-peer packet injection`, `Apply pre-shared keys to lazily created peers`); not in the fork `lx-awg2-v007` (17 of ours on top of the merge-base) → merge into the fork |
| `sing-tun` | `620991cbdec9` | `7ac0256fa09d` | +8 commits (routed port, forward NAT, blocking inbound write, flow judge without blocking); not in the fork (13 of ours) → merge into the fork |
| `gvisor` | `20260727.0-sing-box-mod.1` | the same, only `// indirect` | decision §5.1 |
| `utls` | v1.8.7 | v1.8.7 | unchanged |
| `quic-go` | mod.12 | mod.12 | unchanged |
| `tailscale` | `79c1732442a9` | `670967df7dbf` | not a submodule; in the sagernet fork the netstack is rewritten for `tun.Go` |
| `sing` | `5dc452e537bf` | `03a6cce64bf7` | adjacent |
| `go.mod` `go` | 1.26.0 | **1.25.5** | `testing` is lower than `stable` — take ours; the 1.26.10 toolchain matches |

Default tags of `testing`: `with_quic,with_dhcp,with_wireguard,with_utls,with_acme,with_clash_api,with_tailscale,with_ccm,with_ocm,with_cloudflared,with_usbip,with_openvpn,with_openconnect,badlinkname,tfogo_checklinkname0` — without `with_gvisor`, with the new `with_acme`, `with_ccm`, `with_ocm`, `with_cloudflared`.

## 3. Trial merge (2026-11-05, `--no-commit`, rolled back)

348 files, +20.1k/−4.7k. **18 conflicts**: 15 by content, 3 modify/delete.

| File | Hunks / lines | Expected resolution |
|---|---|---|
| `transport/wireguard/endpoint.go` | 8 / 221 | The most expensive: our 020/041/072/097/106/112 on top of the `tun.Go` stack and `UpstreamPort`/host flows. By hand, reading both sides |
| `experimental/cachefile/cache.go` | 3 / 74 | Our `// lx` (147 interception of cache.db) against upstream's buffered write |
| `cmd/internal/build_libbox/main.go` | 1 / 67 | Our tag set against the removal of `with_gvisor` and the new tags |
| `route/reference.go` | 1 / 34 | Our `poolReferences` (109) against `OnDemand`/host |
| `option/wireguard.go` | 2 / 32 | Our AWG fields against `Prefixable`/validation |
| `dns/transport/fakeip/store.go` | 1 / 31 | lx marker against buffering |
| `protocol/tailscale/endpoint.go` | 3 / 31 | Our status/toggle against tailcat and the removal of gVisor |
| `experimental/deprecated/constants.go` | 1 / 27 | Our deprecated entries next to `stack` |
| `protocol/wireguard/endpoint.go` | 3 / 23 | 020/106 against `UpstreamPort`, scope |
| `protocol/http/outbound.go` | 1 / 20 | lx marker against the rewritten HTTP proxy |
| `experimental/cachefile/fakeip.go` | 1 / 19 | as `store.go` |
| `option/tailscale.go` | 1 / 8 | our keys against tailcat |
| `service/oomkiller/service.go` | 1 / 6 | |
| `transport/v2raygrpclite/server.go` | 1 / 5 | |
| `go.sum` | — | upstream side + `go mod tidy`, `replace` stays in place |
| `transport/wireguard/device_stack_gonet.go` | modify/delete | deleted by upstream; our edit is one marker; delete, carry the meaning over to the new stack. Done: the [SPEC 052](../052-NETSTACK_CONNECT_DEADLINE/SPEC.md) seam is in `transport/wireguard/device_stack.go` |
| `transport/openvpn/device_stack.go`, `transport/openconnect/device_stack.go` | modify/delete | the same. Done on 2026-12-10: both now dial through `transport/device/stack.go`, the [SPEC 052](../052-NETSTACK_CONNECT_DEADLINE/SPEC.md) seam is there |

Auto-merge also passed in 24 files with our markers (`common/dialer/default.go`, `route/route.go`,
`route/network.go`, `daemon/*`, `protocol/tun/inbound.go`, `transport/wireguard/port.go` …) — check by
build and by comparing the "+/−" lines per method [109](../051-UPSTREAM_MERGES/HISTORY.md#sync-109) §3 item 3, there will be no conflicts there.

The build after resolving the conflicts will not pass without the work of §4: `with_gvisor` files, the `masque` stack,
`SingPacketConn`.

## 4. Work (order)

1. **Submodules first** (runbook §1): merge `fdf0ad046586` into `wireguard-go` (`lx-awg2-v007`), merge
   `7ac0256fa09d` into `sing-tun` (`lx`), check the fork delta (AWG, [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md)), push before the core.
2. **Merge** `upstream/testing` into `lx-1.15`, 18 conflicts per §3. `go.mod`: `go 1.26.0` is ours.
3. **gVisor**: remove `with_gvisor` from `LX_TAGS`, `lx-ci.yml`, `build_libbox`; drop the
   `with_gvisor` constraint from our files in `protocol/tailscale` and `lx-test`; `include/*_stub.go`. The fate of the
   submodule — §5.1.
4. **WireGuard stack**: move the 28 lx files of `transport/wireguard` to `tun.Go` — which parts of [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)/[041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)/[072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md)/[097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md)
   (lazy build, suspend, quiesce, connect deadline, peer session) rely on gVisor types will be found out by the
   build. Repeat the [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) memory measurements (they were on gVisor).
5. **Groups**: remove [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) and `SingPacketConn` (the [084](../084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md) test stays as a guard test), move [019](../019-URLTEST/SPEC.md)/[054](../019-URLTEST/HISTORY.md#task-054)/[020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)/[073](../073-CHAIN/SPEC.md)
   to `Selected(network)`/`RealTag(detour, network)`.
6. **MASQUE**: the WARP layer per [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) on top of upstream's
   `masque-client`; our `masque` outbound (`protocol/masque/outbound.go`, `transport/masque/{masque,client_h2,profile,request}.go`,
   `connectip/`) lived next to it in the same packages from 2026-11-26 and was removed on 2026-12-21
   (decision 5.4).
7. **LxBox/launcher tags**: the `kCoreBuildTagsPin` pin without `with_gvisor` — a task in their repositories.
8. Build without tags, with `LX_TAGS`, tests of the affected packages, `lx-test` stands, `lx-check`; cross-build for
   android/linux/windows; a dry run of `lx-release.yml`.
9. Prereleases `v1.15.0-lx.1-rc.N` from the `lx-1.15` branch; promotion to `lx` — decision §5.3.

## 5. Owner's decisions (2026-11-05)

| # | Question | Decision |
|---|---|---|
| 5.1 | The `gvisor` fork submodule (patch 048) | **Remove together with `with_gvisor`** — follow upstream. Check defect 048 (`handleConnecting` on a zeroed `h`) in `tun.Go` **by the code**, without a stand; the result goes as a line in 048 |
| 5.2 | Release line | **Only prereleases from `lx-1.15`; do not merge into `lx`.** `lx` stays on stable 1.14.x |
| 5.3 | Promotion moment | **Not earlier than the 1.15 beta.** The beta is out (`v1.15.0-beta.1`, 2026-12-12), the promotion is not done: `lx` stays on the stable line, 1.15 ships from its own branch until upstream moves 1.15 to `stable` ([runbook §6.1](../../../docs-lx/lx-release-runbook.md)) |
| 5.4 | MASQUE | **Upstream's `masque-client` with our thin layer — [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md), and next to it our `masque` outbound** (2026-11-26: "add our masque so that it sits next to masque-client"; both types are available, `lx.masque.idle_timeout` applies to `masque` again). Before the seams, recheck whether upstream has gained its own WARP support (at `9f1cd1ef7` — no: the token is a constant, `ADDRESS_REQUEST` is unconditional, no profiles). **Since 2026-12-21 only `masque-client`:** the `masque` outbound is removed from the line, `lx.masque.idle_timeout` acts on `masque-client` ([110 §12–13](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md)) |
| 5.5 | New upstream tags `with_acme`, `with_ccm`, `with_ocm`, `with_cloudflared`, `with_usbip` | **Take into `LX_TAGS`** |
| 5.6 | `go.mod` `go` directive | **The fresh one (our 1.26.0)**, not 1.25.5 from `testing` |
| 5.7 | Order | First the drop of gVisor (§4.3), then the rest — otherwise the build does not pass |

## 5a. Progress

- 2026-11-05: §4.1 done. Forks: `wireguard-go` branch `lx-1.15` = `c1d6138` (merge `fdf0ad046586`; conflict in `device/send.go` — the AWG layout `outboundLayout` was moved inside upstream's `newInputElement`, upstream removed `InputPacket`, four lx tests were switched to a helper over `InputPackets`); `sing-tun` branch `lx-1.15` = `02095c3` (merge `7ac0256fa09d`, 32 commits; conflict in `stack_system.go` — the [040](../040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) fields and upstream's `dispatchStage`/`processAccess` together). The device/conn/tun and selfheal tests are green; `TestGoKernel*` in sing-tun fail with "operation not permitted" on the clean pin too — they need a TUN, not a regression. Both branches are pushed to the fork remotes; the gitlinks in `lx-1.15` are updated.

- 2026-11-05 (night): §4.2–4.6 done in a first pass, a merge commit in `lx-1.15` (the commit message is
  the full list). Build without tags, with `LX_TAGS` (+`with_lx_idle_suspend`), cross linux/amd64,
  linux/arm64, android/arm64; `lx-check` on 9 configs; tests of all packages and the `lx-test` stands
  (chain, conntest, initerr, startclose, zombie) are green. Removed: [071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md) (our own ordering stamp
  of pause events — upstream applies the event in the `go updateNetworkPause()` goroutine itself), [048](../048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md) (gVisor
  is gone; the `tun.Go` check by code is in [SPEC 048](../048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md)). Hotfix [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) was not removed by this migration: its call site in `selector.go`
  was gone already with the v1.14.4 sync (the router expands groups), and the unused
  `SingPacketConn` wrapper was deleted on 2026-11-12 in both lines. Open tails of the first pass:
  - ~~`Endpoint.ActiveTCPFlows()` returns 0 — `tun.Go` has no counter of established flows~~ — closed
    2026-12-11: the stack device counts the TCP connections that end in it
    (`transport/wireguard/device_stack_flows_lx.go`, [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)).
  - ~~`on_demand` and `lx.wg.idle_suspend` — two suspend mechanisms on one device~~ — closed
    2026-11-12: [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) reachability is taken from upstream's `ReferenceManager`, our own walk and the invalidation
    points in the groups are deleted; upstream's `on_demand` and the wake-up from the transport go through
    our state accounting, the keys combine (SPEC 020, layers 1–2). Not checked on a device.
  - `lx.masque.idle_timeout`: from 2026-11-13 it was a load error, since 2026-11-26 it applies again —
    for the returned `masque` outbound, since 2026-12-19 for `masque-client` too, now for it alone ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.md)).
  - In `TestDevicePauseLeavesSocketOpen` the first port bind in a loaded run exceeded 2 s —
    the wait window was widened to 10 s; the cause was not investigated.
  - AAR: `with_usbip` is still not enabled (decision 5.5 concerned `LX_TAGS`).
  - [SPEC 162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.md): a client leaving during a plain `http://` request
    through `http`/`mixed` — fixed on this line in `transport/http` (not fixed on 1.14, 2026-11-25).

- 2026-11-05 (morning): MASQUE moved to upstream's `masque-client` with the WARP layer
  ([110 §12](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md)); the old `masque` type gives an
  explanatory error. Live run on the NanoPi (arm64, OpenWrt): WARP MASQUE h3/h2, WG and AWG through
  `detour` to `masque-client`, hysteria2 and vmess+ws+tls from a public subscription — traffic flows.
  The run found a porting defect: the lazy WG endpoint did not get `Initialize` and failed on the first dial —
  fixed, the test passes all start stages. Control measurements on the 1.14 core on the same host:
  direct WG to WARP (UDP 2408) does not pass on either core — the stand's network; 93 vless nodes of the public
  list are dead on both cores. Not checked live: Tailscale, OpenVPN, OpenConnect (no stand),
  idle-suspend (in the scenario the node was reachable and was not suspended), TUN inbound, Android.

- 2026-11-05: the prerelease **`v1.15.0-lx.1-rc.1`** was cut from `lx-1.15` (`52e257f44`) after a green dry run
  of `lx-release.yml` (13 builds, including AAR and Win7). The `lx.N` numbering of the 1.15 line is its own, so as not to
  take numbers of the 1.14 line — the executor's decision, the owner may rename. The test range for
  acceptance: NanoPi, `/root/lx15-test` (`README.txt`, `./run.sh <scenario>`).

- 2026-11-12: after the prerelease. The `cloudflare` profile does not fall back to HTTP/1.1 ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md), S8; trying
  16 request forms on the tunnel's h1 gave nothing). `lx` up to `v1.14.4-lx.33` was merged into `lx-1.15`: the object
  `lx.quic_sniff_decoy`, the removed `lx.awg_masquerade`, carrier records (SPEC [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md), [153](../153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md)). Conflicts —
  docs and the deleted `protocol/masque/outbound.go`; its decoy seam was replaced by a wrapper
  `lxdatagram.Dialer` on the UDP dialer of `masque-client`, which also brought back the datagram truncation of [SPEC 150](../150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md)
  that `masque-client` did not have in rc.1. The type in `outbound_type` on this line is
  `masque-client`. Docs (`README`, `lx-config` §4) rewritten for [SPEC 110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md): in rc.1 they still
  called the WARP layer not done. NanoPi: h3, h2, WG/AWG through `masque-client`, lazy WG,
  hysteria2 from a subscription — traffic flows; `version: 1` with a profile is rejected at start.
  The tails of the first pass above are open.
- **2026-11-12, a repeat sync after the force-push of `testing`** (`9f1cd1ef7` → `a13dbe1f7`). The branch
  was rewritten: the merge-base with it rolled back to `stable` `8eb4395a3`, a direct `git merge` would have reconciled 85
  commits with their own previous versions. Done as a three-way merge with an explicit base — the previous slice
  (`git merge-tree --merge-base=9f1cd1ef7`), the commit is recorded as a merge with the second parent `a13dbe1f7`;
  now merge-base == tip. The substantive difference between the slices is 29 files (+338/−146): the zone
  of link-local addresses in `common/dialer`, `common/listener`, the DNS router, `direct`, tailscale/tailcat,
  the order of closing auto-redirect, bumps of `sing`, `sing-quic`, `quic-go` mod.13, `sing-tun` and others.
  There are two conflicts: `common/dialer/default.go` (the upstream zone block next to the SPEC 139 seam — both
  kept) and `go.sum`. Check for silent losses: for each of the 29 files the difference from upstream after
  the merge matches our delta before it. The `sing-tun` fork was merged with the same technique (`dev` was also
  refilled, base `7ac0256`, target `79ed0653fdc6`): one conflict in the `System` fields — our atomic
  ports of SPEC 040 plus upstream's `identification`. Build darwin, linux arm64/mipsle, windows,
  android; tests of the affected packages are green (`TestDevicePauseLeavesSocketOpen` failed once in
  the full run on a busy UDP port, passes on its own). This slice was not run on the NanoPi.
- **2026-11-15, `lx` merged up to `v1.14.4-lx.35` and the third sync with `testing`** (`a13dbe1f7` → `3dd8aa48d`,
  the branch was refilled again, explicit base). `lx.sniff_guard` (SPEC 060) replaced `lx.quic_sniff_decoy`:
  `masque-client` is a guarded node (h3 — `lxdatagram.Dialer` by the node's tag, h2 — opening the tunnel inside
  `Node.Dial`), the wrapper over outbounds got a variant for the 1.15 HTTP outbound. Submodules:
  `wireguard-go` — `lx-awg2-v007` merged (SPEC 041 by choice, AWG 3.x without allocations), `sing-tun` — the pin
  `testing` `40bd6cff5647` (also refilled, base `79ed065`), `utls` — `v1.9.0-alpha.1`, as on `lx`.
  The `testing` sync after the `lx` merge changed only 5 doc files: the upstream edits of the slice had already come
  through `stable`. The per-file delta check — not one moved further from upstream. Build with tags and without,
  cross linux arm64/mipsle, windows, android; tests of the affected packages are green, except the network
  `tlsfragment` ones (live 1.1.1.1) and the known `TestQuiesceForShutdown*`.
- **2026-11-23, `lx` merged up to `v1.14.4-lx.36` and the fourth sync with `testing`** (`3dd8aa48d` → `039d829d2`,
  the branch was refilled again). From `lx`: SPEC 157 (DNS write lock), 158 (WireGuard queue buffers sized by
  packet — through the fork; the fork's new stand test was moved to the `InputPackets` helper, upstream
  1.15 removed `InputPacket`), 159 (`lxd`), the `stable` sync of 2026-11-23. The `lx` merge on its own does not
  build: the `stable` backports (the resolver for ECH, the auto-redirect DNS hook in `sing-tun`) are written for
  the 1.14 API; their 1.15 form came with the next `testing` merge, after it build and tests are green.
  Sync conflicts: the ECH query (our `withoutSniffGuardLx` on top of upstream's query options),
  the HTTP outbound and `masque-client` (the domain resolver in `NewClientWithTLS`). Per-file delta: only
  `service/resolved/service.go` moved further from upstream — this is the SPEC 157 seam. The `sing-tun` fork — the pin
  `4486c14ba472` (refilled, base `40bd6cf`).

- **2026-11-26, `lx` merged up to `v1.14.4-lx.37-rc.2` and the fifth sync with `testing`** (`039d829d2` →
  `bce809172`, refilled again). From `lx`: SPEC 138, 163, 164 (`with_lx_impair` in `LX_TAGS` and the AAR), 165,
  the atomic selector, the audit fixes, the `stable` sync SPEC 166 (hotfixes 161/130/157/045 removed, as on
  `lx`). The resolution rule: an upstream file without an `lx` delta stays the 1.15 version (all 64 commits of
  `stable` from sync 166 are in `testing` by title), its edits are brought by the `testing` merge. A trap:
  seams that appeared inside the resolution of a `stable` merge (not as a separate commit) are invisible to this rule by
  authorship — this is how the SPEC 148 case in `resetDue` got lost; it was found by an exact per-file delta check
  (`stable..lx` against `testing..lx-1.15`) and brought back. The issue #75 protection was moved onto the atomic
  1.15 device, the gVisor files `device_stack_close_lx.go`/`device_stack_coalesce_lx.go` were removed.
  By the owner's decision the `masque` outbound came back (decision 5.4); `mtu_align`, `sniff_guard` and
  `copyAlignable` of SPEC 165 know both types. Submodules: `wireguard-go` — `lx-awg2` `5e0ba64` merged
  (the upstream pin `testing` `57cdac3` can no longer be found: `dev` was refilled on 11-26; by content it is
  `afd160a` plus two commits we already have — an assumption); `sing-tun` — the pin `testing`
  `2e93ae4`, of ours only SPEC 040 remained (SPEC 130 removed: upstream dropped the registry watcher).
  Build with tags and without, cross linux amd64/arm64 and windows, AAR through gomobile; vet; tests of the affected
  packages and `lx-check`. `masque`: a unit test of the adapter (UDP both ways, Close during Read, -race),
  `sing-box check` with `masque` and `masque-client` in one config; not checked live — a loop on
  127.0.0.1 to upstream's `masque-server` does not pass traffic to addresses of the same machine, for
  `masque-client` too. `testing` moved ahead after the slice (`3e6a65787`: Go 1.26, tailscale v1.106.1,
  quic-go v0.66, new fork pins) — the next sync.

- **2026-11-26, the sixth sync with `testing` (`bce809172` → `3e6a65787`) and `lx` up to `v1.14.4-lx.37-rc.3`.**
  `testing` requires `go 1.26.11` (`go.version` go1.26.11; the Windows 7 leg of the release — Go 1.27.4 per
  the upstream script), quic-go 0.66, tailscale 1.106.1, sing-tun `24464fe` and a new `wireguard-go`
  `5825d80`: upstream rebuilt the data plane (slab `packetBuf`, small buffers, queues, PQ), the core calls
  the new `conn.ReceiveFunc(slab, []ReceivedPacket)`. The `lx-1.15` fork was merged with it per the owner's decisions
  of 2026-11-26 (SPEC 158/160): the AWG layout — its own buffer per packet with S4 or 3.x tails;
  `send_by_mtu` defaults to `false`, `true` — reading into its own buffer; a new `receive_copy`
  (default `memory`); `read_datagram_count` is accepted with a warning and does nothing;
  the SPEC 160 message cleanup and the zeroing of reserved are upstream's. The AWG wire format is not affected: the
  retry bit is set only for hybrid handshakes, AWG receive reads the type by 32 bits. Checked:
  the fork tests (including a TUN batch in the shared slab under S4 = 100 and tails, red on mutation), a stand
  old↔new on 127.0.0.1 — WG, AWG 2.x with H headers above 2³¹, AWG 3.x, 20 MB both ways
  (reserved cannot be checked on such a stand on any core), lx-ci, the AAR and the LxBox APK. Not
  checked: live AWG/WARP, a measurement of `send_by_mtu` on the NanoPi. In the same push — SPEC 162 (issue #84).
- **2026-12-09, `lx` merged up to `v1.14.8-lx.52` + 2 (`555240438`) and the seventh sync with `testing`**
  (`3e6a65787` → `bbfdc9d5c`, `1.15.0-alpha.18`; the branch was refilled again, explicit base; 126 files,
  +3691/−1842). Everything from `lx.37-rc.3` to `lx.52` came from `lx`: the `urltest` modes
  ([019](../019-URLTEST/SPEC.md)) with the `fastest` revision, the rule counters
  ([167](../167-RULE_MATCH_COUNTERS/SPEC.md)), STUN through the router and the RTO cap (139 §3.5,
  [170](../170-STUN_NAT_TYPE_RTO_CAP/SPEC.md)), the rule-set inspector
  ([174](../174-RULE_SET_INSPECT/SPEC.md)), `ClearDNSCache`, the lightweight `GetGroups` and `GetGroup`, `lxd`
  (Tailscale state, auto-cleanup, `update` — [129](../129-LXD_UPDATE/SPEC.md)), the DNS retransmit over UDP,
  the `stable` syncs up to `v1.14.8` + 5. The order is the same: forks, the `lx` merge, the `testing` sync; the `lx` merge on
  its own does not build (the `stable` backports for the 1.14 API), it builds after the sync.
  - Forks. `wireguard-go` `lx-1.15` = `79944c3`: the AWG decoys and junk without reserved bytes
    ([026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md)) were moved onto the 1.15 multi-socket send path —
    `SendVerbatim` next to upstream's `SendTo`; the upstream pin is the same (`5825d80`). `sing-tun`
    `lx-1.15` = `49887af`: the pin `testing` `decb0699c650` (refilled, base `24464fe`; a conflict in the
    `System` fields — our atomic fields of SPEC 040 and upstream's `udpDelivered`), on top — descriptor
    exhaustion (040) and the `rp_filter` restore ([173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md)).
  - The resolution rule. An upstream file without an `lx` delta stays the 1.15 version; with a delta that did not
    change in the range — too; with one that changed — a 3-way from a "pure base" (the `stable` file merged with
    the merge base).
  - SPEC 161 in the 1.15 form. Upstream in `alpha.18` removed its own limits on the CONNECT exchange, as earlier in
    `stable` (`67e6c92cd`). The 1.14 line wrapper `protocol/http/handshake_lx.go` sits over the client from
    `sing`, which the 1.15 HTTP outbound does not use, so it was not taken. Instead —
    `transport/http/handshake_lx.go` (`handshakeContextLx`, `C.TCPTimeout`) in the three places where
    upstream had the limit: `connectAndClose`, `roundTripHTTP2`, `openTunnelHTTP1AndClose`.
    The insertions stand where upstream's lines were removed: the difference between the slices in `client_h2.go` and
    `tunnel_client.go` is only these three deletions, the code that detaches the handshake context from the
    established connection did not change. Guards for CONNECT over HTTP/1:
    `TestLXConnectHandshakeBounded` (a silent proxy; red without the limit) and
    `TestLXConnectHandshakeBoundLeavesTunnel` (the tunnel works after the deadline; red if the
    connection stays bound to the context). h2 and the `masque-client` tunnel have no test of their own.
    SOCKS — the `lxhandshake` seams, as on `lx`.
  - Moved to the 1.15 API: the SPEC 167 counter seam in `protocol/tun/inbound.go` (on
    `adapter.JudgeFlow`); the walk over IP sets of the SPEC 174 inspector on `ipset.Set` (`Ranges4`/`Ranges6`);
    `trusttunnel` on the new `sing-quic` API; `daemon/started_service*.pb.go` regenerated
    (upstream's `TailscaleReauthenticate`). `protocol/tailscale/start_failure_lx.go`
    ([175](../175-TAILSCALE_STATE_RECOVERY/SPEC.md)) came under the `with_gvisor` tag, which does not exist on
    this line, and was not in the build — moved to `with_tailscale`. `pion/dtls`
    3.1.13, above the upstream pin, is kept.
  - Two tests from `lx` were adjusted to the line's behavior. The `FormatConfig` snapshot: the default
    `send_by_mtu` here is `false`, canonicalization removes it, not `true`. The fakeip pool wrap counter
    (SPEC 139): upstream rewrote the storage in `alpha.18` — addresses are reserved several allocations
    ahead, and the old records of these addresses are erased already at reservation, so a domain loses its address
    before the pool pointer reaches it. The counter counts a wrap as before, at the moment the
    pointer returns to the start of the range.
  - A difference from 1.14 for the consumer: the rule-set inspector prints a single address without a mask
    (`1.2.3.4`, on 1.14 — `1.2.3.4/32`), as upstream itself does on this line.
  - Delta check (`stable..lx` against `testing..lx-1.15`, per-file numstat): of the 134 upstream
    files with our delta, 125 changed the same way on both lines, 9 are explained — generation of
    `*.pb.go`, `go.mod`/`go.sum` (also in `test/`), the other form of SPEC 161.
  - Checked: build of all packages with `LX_TAGS` (+`with_lx_idle_suspend`) and without tags, `go vet` with
    tests, gofmt of lx files; tests of `common/srs`, `protocol/group`, `common/lxhandshake`,
    `protocol/socks`, `protocol/http`, `transport/http`, the `sing-tun` selfheal tests, the SPEC 026 test
    of the fork (red on mutation); `lx-ci` on the branch is green in full
    ([48190706562](https://github.com/Leadaxe/sing-box-lx/actions/runs/48190706562)). A loopback stand on 127.0.0.1: the line's binary as a proxy through its own
    `http` and `socks` nodes, data flows through the tunnel after 18 s of idle (longer than the handshake deadline).
  - For L×Box. AAR: `lx-build` [48188822671](https://github.com/Leadaxe/sing-box-lx/actions/runs/48188822671)
    from commit `fd6f819ae` (further in the branch — only tests and docs), artifact
    `android-aar-lx-1.15-sync-20261209`, sha256 of `libbox.aar` =
    `2cc4209b68086bd236d4c6d483e37b422a22c01ab04848e7bc306f5fad485faa`. The Java surface against the AAR
    `v1.14.7-lx.49` from the L×Box working copy: not one class or method is removed or changed; the Go side of
    `experimental/libbox` against `lx` (`lx.52`) differs only in additions; the app
    must implement two new `PlatformInterface` methods (`usePlatformAutoRedirect`,
    `createAutoRedirect`), the rest are additions. `sing-box check` with the line's binary accepts the configs of the
    L×Box develop generator: golden `avd_v0` and `rich_v0` (without the fixture's local rule-sets), the blocks
    `lx.detour.mtu_align`, `lx.sniff_guard`, `lx.masque`, the `masque` outbound, the `urltest` modes.
    Warnings: `stack` of TUN is deprecated (`gvisor` and `mixed` without `with_gvisor` silently become
    `sing-tun`'s own stack), `read_datagram_count` does nothing.
  - Not checked: a live network, the NanoPi, a device; an APK build with this AAR; the h2 CONNECT path and the tunnel
    under a silent proxy. `TestQuiesceForShutdownClosesSocket` on macOS fails on a precondition
    (port) — the same was noted in the entry of 2026-11-15, not re-checked on the previous slice; in CI on
    Linux it passes.
- **2026-12-10, `lx` merged up to `e5501c16f` (`v1.14.8-lx.52` + 36, the unreleased `lx.53`)**, six
  merges of `lx` (`14d080c22` … `233fcd7a0`), no `testing` sync.
  - The WireGuard self-heal under constant traffic ([041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)):
    `wireguard-go` `lx-1.15` = `fd44b0d` (`79944c3` plus the same fix); the incoming `lx` gitlink is not taken.
  - The log lines of `auto_redirect` about the `rp_filter` save and restore
    ([173](../173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md)): `sing-tun` `lx-1.15` = `7e38043`.
  - The specs in English with Russian copies `.ru.md` and the `lx-docs-check` target; the texts of the 1.15
    line were kept and translated.
  - Task [178](../178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md) is not ported: the hang lives in the gVisor
    netstack of the 1.14 tailscale, which this line does not have. A guard of its own on `tun.Go`
    (`close_open_flows_lx_test.go`): 300 TCP connections inside the netstack, then the close of the box under 10 s.
  - Task [179](../179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.md) in the 1.15 form: the 1.14 entry point does not
    exist here, so `NewPacketConnectionEx` wraps the connection with `udp_timeout`; the stand test is red without the fix.
  - The connect bound of [052](../052-NETSTACK_CONNECT_DEADLINE/SPEC.md) extended to the shared stack device
    `transport/device` (openvpn, openconnect, the masque endpoints and outbound); `lx-ci` runs its tests.
  - Two incomplete ports of 1.14 code found on re-reading and fixed, each red before the fix: the network wake
    starts a new peer session ([114 §2](../114-WG_PEER_STATUS/SPEC.md), former 145), and a network wake after the
    shutdown pre-pass no longer brings the device up ([030](../030-FAST_BOX_SHUTDOWN/SPEC.md)). The macOS flake of
    the quiesce tests (see the entry of 2026-12-09) was the test's own port probe: it bound the port while the
    device was binding it; the probe no longer binds.
  - Not checked: a device, a live tailnet.
- **2026-12-11, `lx` merged up to `4773043b9` (`v1.14.8-lx.52` + 92, the unreleased `lx.53`)**, one merge of
  `lx`, no `testing` sync; the gitlinks of the fork submodules did not move.
  - The `lxd` work of [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) (`daemon.json` by sections, the core's own
    directory, the old flat form converted by the daemon, `lxd update` keeping `daemon.json` for a rollback,
    node directories `0700`) and [182](../182-LXD_CORE_CLOSE_DEADLINE/SPEC.md)
    (the close deadline of the core, procd `respawn 3600 5 0`) came in as on `lx`: the touched `lxd/` files did not
    differ on this line, and the Tailscale options they rely on (`state_directory`, `taildrop_directory`) resolve
    the same way here. [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) and [183](../183-LXD_FOREIGN_DIRS/SPEC.md),
    FEATURE 022 SECURITY — documents only.
  - The one upstream-file insertion of 182, `defer s.observeCloseLx()()` as the first statement of `Box.Close`,
    sits in the same place: `Box.Close` of 1.15 has the same shape, and `Start` and `PreStart` call `s.Close()` on
    a failed start. The `BoxClose` tests run in `lx-ci` through the root package filter; without the line the
    tests of a plain close and of the close in a failed start are red.
  - The comment change of `close_netstack_lx.go` (178) is not taken: the file is not on this line; the 178 spec
    keeps its 1.15 paragraph next to the new text of `lx`.
  - Not checked: a router, procd, a live tailnet.
- **2026-12-11, `lx` merged up to `8456c71f3` (`v1.14.8-lx.52` + 112, the unreleased `lx.53`)**, one merge of
  `lx`, no `testing` sync; the gitlinks of the fork submodules did not move.
  - [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) (Taildrop files belong to `taildrop_owner`) and
    [183](../183-LXD_FOREIGN_DIRS/SPEC.md) (trusted folders, the refused start on a foreign state directory with
    waiting, restart limits procd `respawn 600 5 10` and systemd `StartLimitBurst=10`) came in as on `lx`: `lxd/`
    is byte for byte the one of `lx`.
  - The hook of 181 sits where it does on 1.14: sing-box's own Taildrop receiver, right after the partial file is
    opened, a resumed receive included; Tailscale 1.106 is not on that path. The owner test was built under
    `with_gvisor` and would not compile here; it is `with_tailscale && unix` now, and without the insertion it is
    red. The root step of `lx-ci` keeps the HTTP step of this line next to it.
  - Not checked: the root tests (they run in `lx-ci`), a router, a live tailnet.
- **2026-12-11, `lx` merged up to `acbcc45ec` (`v1.14.9-lx.54` + 3 commits of documents)**, one merge of
  `lx`, no `testing` sync; the `sing-tun` gitlink moved to `7934284` (below), the other fork gitlinks did not.
  - REALITY `client_version` ([053](../053-REALITY_MIN_CLIENT_VER/SPEC.md) §1.5) and the CONNECT-IP bound of
    the outbound `masque` ([108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md) §2.4) came in as on `lx`: the REALITY
    files are the same on both lines, and the `masque` outbound differs only in its two device lines. Upstream's
    endpoint `masque-client` already bounds the opening of its tunnel by 15 s.
  - The upstream `v1.14.9` sync that came with `lx` (`upstream/stable` `45705f2fd`) is not carried over: the
    upstream files, `go.mod`, `test/go.*`, `upstream.version`, `docs/changelog.md` and the `clients/*`
    gitlinks stay as on `testing` `bbfdc9d5c`. Of its three fixes, `61c433762` (a goroutine left
    behind by a failed dial of the v2ray HTTP/2 and gRPC lite transports) and `62d6fd375` (`loopback_address`
    refused in App Store builds) are backported verbatim in separate commits. For `8bc288a08` (macOS auto route) its
    sing-tun commits `076c8b8` and `9920e84` are merged into the `lx-1.15` branch of the fork (`7934284`,
    a merge of upstream `9920e8469dfc` without conflicts); the gitlink points there. `upstream/testing` has since been rebased onto `v1.14.9`
    and carries all three.
  - Not checked: a device, a live WARP.
- **2026-12-12, the eighth sync with `testing`** (`bbfdc9d5c` → `f2f39e661`, `v1.15.0-beta.1`, the
  first upstream beta). The branch was refilled again, now on top of `v1.14.9`; `bbfdc9d5c` is not in it.
  A three-way merge with the explicit base `bbfdc9d5c` (`git merge-tree --merge-base`), recorded as a merge
  commit with `upstream/testing` as the second parent, so the next sync counts from `f2f39e661`. 156 files
  upstream, 17 conflicts, all on lx seams.
  - Forks. `sing-tun` `lx-1.15` = `0aaab12`: upstream `5f062b671157` (the `go.mod` pin) merged with the base
    `decb0699c650`, no conflicts, the lx delta against upstream is byte for byte the same before and after.
    `wireguard-go` and `utls` did not move.
  - MASQUE ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md)). Upstream `c0a7b0242` added to
    `masque-client` the keys `protocol`, `http2_connect_mode`, `capsule_include_context_id` and `address`.
    Three seams of the `cloudflare` profile have the same meaning there: the `cf-connect-ip` token, static
    addresses without ADDRESS_REQUEST, DATAGRAM capsules without a context ID on a stream. The profile now fills
    these upstream keys when the config leaves them unset; the fork's own `address` key is dropped (upstream's has
    the same name, type and meaning; the auto-merge had left both, the outer one shadowing ours). Kept as a seam:
    the plain CONNECT on HTTP/2 with `Cf-Connect-Proto`/`Pq-Enabled` and `Capsule-Protocol` — upstream's `plain`
    mode sends no `Capsule-Protocol` and was not checked against WARP. The HTTP/3 CONNECT budget, setting `0x276`
    and the HTTP/1.1 refusal did not change. Upstream `597cf4e12` (HTTP/3 falls back when the QUIC handshake times
    out) is a different place from our budget (silence after the handshake); both stay, but they now interact:
    with version fallback allowed, upstream's QUIC dial gets half of the remaining deadline, so inside our 3 s budget
    the QUIC handshake of the `cloudflare` profile is limited to 1.5 s (before, the handshake and the CONNECT answer
    shared the 3 s). Not checked against WARP; a slow path moves to HTTP/2 sooner.
  - HTTP/2 on `net/http` (`transport/http2client`). SPEC 161: upstream still does not bound the CONNECT exchange;
    `handshakeContextLx` sits in `roundTripHTTP2`, `connectAndClose`, `openTunnelHTTP1AndClose` and the HTTP/3
    `openStream`. v2ray HTTP and gRPC lite: our dial-leak fixes are subsumed by `http2client`; the SPEC 093 paths
    moved onto the new gRPC lite client and server; the SPEC 082 tests keep the body-read half, the late-setup half
    went with the code it covered.
  - Moved: SPEC 092 to the new place where certificate providers are created (`89a10bd48`, before endpoints);
    SPEC 175 inside the new `Start` stage of the Tailscale certificate provider; the router fields of SPEC 020/046/167
    on top of upstream's find-process levels; REALITY keeps the SPEC 122 release with upstream's wrapped fallback conn;
    `file_descriptor` of TUN is gone upstream, only our seams remain in `protocol/tun/inbound.go`.
  - `with_ikev2` (new upstream endpoint) is in `LX_TAGS`, the `lx-ci` base set and the AAR, like `with_openvpn`.
  - Delta check: per-file numstat of `bbfdc9d5c..` before against `f2f39e661..` after — 27 differences, all
    explained (the seams above, and upstream code we already had before the base: `UnderAppStore`, `build.yml`).
  - Checked: build with `LX_TAGS` and without tags; tests of `transport/http`, `http2client`, `transport/masque`,
    `protocol/masque`, `v2raygrpclite`, `v2rayhttp`, `v2rayxhttp`, `trusttunnel` (`TestHTTP2Preface` included),
    `common/tls`, `transport/wireguard`, `protocol/wireguard`, `protocol/group`, `protocol/tailscale`,
    `protocol/tun`, `route`, `option`, `daemon` and the root package; `lx-ci` on the branch is green
    ([49006857651](https://github.com/Leadaxe/sing-box-lx/actions/runs/49006857651)).
  - Not checked: live WARP, IKEv2 against a server, a device, the AAR of this slice.
- **2026-12-19, `lx` merged up to `61884abf1` (`v1.14.9-lx.56` + 23) and the ninth sync with `testing`**
  (`f2f39e661` → `cabe4b238`, `v1.15.0-beta.3` + 7, 190 commits over `36e3f16fb`). The branch was refilled
  again; `f2f39e661` is not in it, so the three-way merge takes it as the explicit base, recorded with
  `upstream/testing` as the second parent. Merges: `be825e366` and `4b803aebf` (`lx`, with `lx.fast_fail`
  of [187](../187-FAST_FAIL/SPEC.md) and the hotfix removals of 2026-12-14), `a9ed5b201` (`testing`).
  - Forks. `sing-tun` `lx-1.15` = `9bd8573` (upstream `1f4fbb5fdec8`, no conflicts), `wireguard-go` `lx-1.15`
    = `3fcd424` (upstream `1f513125c8ed`: the listen port kept after a failed bind); the lx delta of both is the
    same before and after. `utls` did not move.
  - libbox on sing-ffi (`f084c7b87`): upstream dropped gomobile, `cmd/internal/build_libbox` and the iterators.
    The lx types of `experimental/libbox` moved to the same form — values with slice fields, results by value,
    handler callbacks by value; the Java/Kotlin API of the AAR changes for upstream's and our types alike.
    The AAR is built by `make -f Makefile.lx lx-libbox`: a copy of `ffi.json` with the lx tags (minus
    `with_clash_api`, `with_usbip`, plus `with_xhttp`, `with_awg`, `with_lx_command`, `with_lx_chain`,
    `with_lx_idle_suspend`, `with_trusttunnel`, `with_lx_impair`) and the NDK of our CI; `lx-ci`, `lx-build`
    and `lx-release` call it. SPEC 016's accumulator went with upstream's `Connections`, its mutex is back in the new type; of SPEC 184 part 3
    only the listener proxy and the network-manager release are left.
  - TLS `fragment` is one method (`segment`, `disorder`, `record`); `record_fragment` and the bool are
    deprecated upstream. SPEC 060/156/163/165 sit on the method; an explicit `record_fragment: false` is kept
    by `RecordFragmentSetLx` and written back. REALITY now wraps the ClientHello itself (as SPEC 088) and dropped
    the MLKEM filter (as SPEC 083).
  - Upstream WireGuard and Tailscale disco sniffers replaced ours; the protocol name is `tailscale-disco`. The
    WireGuard shapes upstream's leaves (WARP reserved bytes, transport data) stay in `sniff.WireGuardLx` after it.
  - `resolveOutbound` takes the metadata; `lx.fast_fail` resolves on a copy. S1–S20 pass on 1.15.
  - WireGuard endpoint on upstream's `idle` flag; `RebindIfSessionStale` leaves an idle or paused device alone,
    like upstream's `BindUpdate`. SPEC 161 sits in `openHTTP2` (upstream's own open timeout of HTTP/3 stays);
    SPEC 093 on the gRPC lite request path. SPEC 179 removed: upstream applies `udp_timeout` itself.
  - `pion/dtls` v3.1.16 and `klauspost/compress` v1.20.5 kept ahead of upstream's pins.
  - Checked: build with `LX_TAGS`, without tags, linux/arm64; `go vet` of the tree with `LX_TAGS`; tests of
    `route`, `option`, `common/tls`, `common/tlsfragment`, `common/sniff`, `transport/wireguard`,
    `transport/http`, `transport/v2raygrpclite`, `transport/v2rayxhttp`, `protocol/masque`,
    `protocol/wireguard`, `protocol/openvpn`, `protocol/openconnect`, `protocol/tailscale` (UDP),
    `experimental/libbox`, `daemon`; `lx-ci` on the branch.
  - Not checked: the AAR on a device and in L×Box, live WARP, IKEv2 and SSTP against a server.

- **2026-12-24, the tenth sync with `testing`** (`cabe4b238` → `744473e94`, 198 commits), in the branch
  `lx-1.15-sync-20261224`. Upstream moved WireGuard and Tailscale out of `wireguard-go` and the Tailscale fork
  into `sing-wireguard` and `sing-tailscale` (`916921c7f`).
  - Forks. New: `sing-wireguard` (timings of AWG 3.x, MACs over the type word of the wire, `RequestHandshake`,
    `SendResponse`, `SendHandshake`, a listen that forgives a missing address family, a suspend that closes the sockets first, a cookie reply that keeps the bytes behind the type) and `sing-tailscale` (path, last
    handshake, health, login with a new key, `OnCreate` and the sender ID of Taildrop). `sing-tun` = `eec8477`: `spliceCheckUpload` is
    gone, our idle timer of a half-closed connection is armed in `spliceFlushUpload`. `sing-quic` dropped
    ([193](../193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.md)). `wireguard-go` stays as the peer of the AmneziaWG tests.
  - WireGuard. `transport/wireguard` is all ours now: `awg_layer.go` and `awg_template.go` (AmneziaWG),
    `link_lx.go` (what every datagram passes), `link_heal_lx.go`, `link_refusal_lx.go`, `link_detour_lx.go`.
    `protocol/wireguard/endpoint.go` is upstream's with seams; `tunnel_lx.go` makes the tunnel swappable,
    `flows_lx.go` counts TCP flows, `endpoint_start_lx.go` has our start and close.
  - Removed with the code they corrected: [111](../111-TAILSCALE_CONTROL_NOISE_443/SPEC.md),
    [112](../112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.md), [178](../178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md),
    the rest of [179](../179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.md); `lx.wg.buffers` does nothing
    ([158](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.md)).
  - `masque-client`: upstream renamed `capsule_include_context_id` to `disable_capsule_context_id` and turned its
    meaning over. The old key is a load error that says what to write; the `cloudflare` profile sets the new one.
  - References to outbounds carry parameters now (`OutboundReference`); our passes over the config read the tags.
    The auto-merge had left wrong stream numbers in `started_service_grpc.pb.go`; the file is regenerated.
  - NetBird came with the code and is not in our tags.
  - Checked: `go vet` and the tests of the tree with `LX_TAGS` on darwin; `lx-ci` on the branch; the AmneziaWG layer against
    the fork (11 profiles, both initiators, cookies under load); two cores over the loopback, this one against
    `v1.15.0-lx.1-rc.10` both ways (WireGuard, AWG 1, 2, 3.1).
  - Not checked: live WARP, AWG and Tailscale servers, a device, the AAR, the cost per packet on a router.

- **2026-12-25, `lx` merged up to `18c801bbe` (`v1.14.11-lx.61`)**, in the branch `lx-1.15-rc12-tails`; no `testing` sync.
  - The fixes of the 1.14 line since the last merge (2026-12-22) had been brought here one by one, each in a commit of
    its own, and the three ports of lx.61 came from this line, so the merge changes no code of 1.15 except the traffic counters
    of batched reads in `common/lxdatagram`. The tip of `upstream/stable`, `404d5d746`, had come with `testing`.
  - Not taken: the changelog sections of lx.60 and lx.61 (the notes in `docs-lx/releases/` are), the forks
    `sing-quic`, `gvisor` and `wireguard-go` of 1.14, the `masque` outbound.
  - After the merge: `protoc-gen-go-grpc` v1.6.2 as in upstream, `gofumpt` pinned; `sing-tun` = `bcbfab1`
    ([205](../205-GO_STACK_ZERO_WINDOW_PROBES/SPEC.md)).
  - Delta check: per-file numstat against `upstream/testing` before and after the merge — only the files named here and
    the records of the 1.14 line differ.

- **2026-12-28, the eleventh sync with `testing`** (`744473e94` → `c2884a85c`, about 57 commits, 250 files; refilled again,
  explicit base), in the branch `lx-sync-rc16` from `v1.15.0-lx.1-rc.15`.
  - Forks: `sing-wireguard` on `f65efc98dbd8`, `sing-tailscale` on `b7f6094fbc98`, `sing-tun` on `a487cbded42e`, all
    refilled too. `sing-wireguard`: the link has the states of upstream, and `RebindFresh` starts a link whose first
    bind has failed instead of reporting a socket that is not there.
  - `on_demand`. Upstream starts such an endpoint suspended and refuses a connection while it is; only the reference
    manager wakes it, and it tells a decision once. WireGuard keeps our wake by a dial
    ([020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)) and brings the sleep back by itself. For the others the members of a
    `urltest` group in use count as in use (`probedMembersLx`), `tools` commands wake their endpoint, Tailscale keeps
    the last order through its switch ([149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.md)), a held `masque-client` is not
    woken by a use ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.md), R4, R7).
  - MASQUE: upstream cancels an attempt through its context; our mark stays next to it, and the causes are ours, so a
    pause is no failure of the path.
  - Tailscale: the state directory is locked; a broken state is set aside under the lock only
    ([175](../175-TAILSCALE_STATE_RECOVERY/SPEC.md)).
  - `urltest`: upstream restarts the ticker after a run; our freshness window stays, `failover` and `round_robin` do
    not reach upstream's line.
  - `wintun.dll` is no longer inside `sing-tun`: it goes into the Windows archives, checked against the digest
    `sing-tun` asks for, and into the binary set of the service ([103](../103-LXD_WINDOWS_SERVICE/SPEC.md)).
  - Delta check: for each of the 46 files both sides change the difference from upstream before and after is the same,
    except `protocol/tailscale/{endpoint,port}.go`, `protocol/wireguard/{endpoint,peer}.go`, `route/reference.go`,
    `transport/masque/client.go` and `common/tls` seams adapted to the new types.
  - Checked: `lx-ci` on the branch.
  - Not checked: a device, the AAR, live WARP, AWG and Tailscale, the cost per packet on a router.

- **2027-01-01, the thirteenth sync with `testing`** (`1914b7044e` → `6ce13cc068`, `v1.15.0-beta.8`; 80 files, +836/−665;
  refilled again, explicit base), in the branch `lx-1.15-sync-beta8` from `225b9a080`.
  - Upstream removed the endpoint manager: the outbound manager creates, sorts, starts and lists the endpoints. Our
    layer moved there: the parallel close with its watchdog ([030](../030-FAST_BOX_SHUTDOWN/SPEC.md)), the single stage
    of `tools` ([198](../198-TOOLS_ENDPOINT_START/SPEC.md)), the stand-in of a refused node
    ([219](../219-SECURITY_FEATURES/SPEC.md)). Every walk over "the endpoints, then the outbounds" became one.
  - Upstream declares the detours of Tailscale and NetBird as dependencies, and a missing one or a loop stops the
    box. With us they only order the start (`adapter.StartAfterLx`): such a detour is skipped with a warning.
  - A change of the network reaches the endpoints ahead of the groups, as before the merge: a group starts a run on it.
  - sing-wireguard: a failed rebind leaves the device running, so that its next initiation opens the socket
    ([041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)); upstream suspends it until the next change of the network.
  - sing-tailscale: a failed Tailnet Lock check no longer stops the node, and the state `NeedsTailnetLock` is gone.
    The reason stays in `health` with us, upstream only logs it.

- **2026-12-28, the twelfth sync with `testing`** (`c2884a85c` → `1914b7044e`, `v1.15.0-beta.7`; 70 files, +396/−3088;
  refilled again, explicit base), in the branch `lx-sync-beta7` from `2155ef322`.
  - Upstream took back a part of the previous slice, and we follow it with no copies of our own: the
    `congestion_control` key of the tunnels (TCP inside them is always on BBR), the `wrong-ttl` method with `spoof_ttl`
    and `tls_spoof_ttl`, the NetBird posture checks, client keys in PKCS#11 and TPM. `congestion_control` of
    `tuic` and `quic_congestion_control` of `naive` and `trusttunnel` are other keys and stay.
  - Upstream also removed the notification about a Tailscale login; it stays with us, sent by a file of our own
    ([149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.md), §3).
  - New: BBR on the QUIC connections of the `quic` transport, the DNS servers `quic` and `h3`, the HTTP/3 clients.
    XHTTP over HTTP/3 stays on Cubic ([104](../104-XHTTP_HTTP_VERSION_PARITY/SPEC.md), §10).
  - Forks: `sing-tailscale` on `612e413d9fa9`, our delta is the same before and after; the pins of the others did not move.
  - Conflicts: `go.sum`, `option/wireguard.go`, `protocol/wireguard/endpoint.go`, `route/conn.go`. The seam
    `common/tls/client_hello_lx.go` follows the type of `spoof`, a string again.
  - Delta check: for each of the 20 files both sides change the difference from upstream before and after is the same,
    except the `sing-tailscale` lines of `go.sum`, which we do not keep.
  - Checked: `lx-ci` on the branch.
  - Not checked: a device, the AAR, the release build, live servers, BBR on QUIC against cubic.

## 6. Acceptance criteria

1. `lx-1.15` contains `upstream/testing` entirely (merge-base == tip), the fork submodules are on the `testing` pins
   plus our delta.
2. Build without tags and with `LX_TAGS` (without `with_gvisor`), tests of the affected packages, stands, `lx-check`.
3. The delta of each auto-merged lx file matches before/after (method [109](../051-UPSTREAM_MERGES/HISTORY.md#sync-109)).
4. A run on a device: WG/AWG, idle-suspend, masque, Tailscale — on the new stack.
5. The prerelease from the branch is built by `lx-release.yml`.
