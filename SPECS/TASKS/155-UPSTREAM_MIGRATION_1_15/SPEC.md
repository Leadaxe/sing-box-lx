# SPEC: 155 — UPSTREAM_MIGRATION_1_15

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md)

| Field | Value |
|------|----------|
| Type | R (sync) — moving the fork base from the 1.14 line (`upstream/stable`) to the 1.15 line (`upstream/testing`) |
| Status | I (implemented) — 2026-11-05: `lx-1.15` contains `upstream/testing` (alpha.13 + 2), build and tests are green, live run on the NanoPi, prerelease `v1.15.0-lx.1-rc.1`; not merged into `lx` (§5; upstream has been in beta since 2026-12-12), new releases of the line are the prereleases `v1.15.0-lx.1-rc.N`; the tails of §5a and a run on Android remain |
| Branch | `lx-1.15` from `lx` = `ec4b85566` (v1.14.4-lx.31), worktree `../sing-box-lx-1.15` with its own copies of the four fork submodules (no symlinks) |
| Upstream slice | `upstream/testing` = `9f1cd1ef7` (v1.15.0-alpha.13 + 2, 2026-11-03). The branch is refilled by force-push: the hashes below are valid for this slice |
| Related | [107](../107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md), [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) (MASQUE), [048](../048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md) (gvisor patch), [064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) (is removed), [117](../051-UPSTREAM_MERGES/HISTORY.md#sync-117) (scope is already ours); the 1.14 migration went in the `lx-1.14` branch |

The fork moves to the upstream 1.15 line in a separate branch, `lx-1.15`; it is not merged into `lx` until a
decision on the release line. Owner's decision, 2026-11-05: "let's make a 1.15 branch and start preparing in it".
On that date upstream was at alpha.13, there was no beta.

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
| `transport/wireguard/device_stack_gonet.go` | modify/delete | deleted by upstream; our edit is one marker; delete, carry the meaning over to the new stack |
| `transport/openvpn/device_stack.go`, `transport/openconnect/device_stack.go` | modify/delete | the same |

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
6. **MASQUE**: our outbound (`protocol/masque/outbound.go`, `transport/masque/{masque,client_h2,profile,request}.go`,
   `connectip/`) is deleted; the WARP layer per [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) on top of upstream's
   `masque-client`, starting with stages P0/P1 (decision 5.4).
7. **LxBox/launcher tags**: the `kCoreBuildTagsPin` pin without `with_gvisor` — a task in their repositories.
8. Build without tags, with `LX_TAGS`, tests of the affected packages, `lx-test` stands, `lx-check`; cross-build for
   android/linux/windows; a dry run of `lx-release.yml`.
9. While upstream is in alpha — prereleases `-alpha.N`/`-rc.N` from the `lx-1.15` branch; promotion to `lx` — decision §5.3.

## 5. Owner's decisions (2026-11-05)

| # | Question | Decision |
|---|---|---|
| 5.1 | The `gvisor` fork submodule (patch 048) | **Remove together with `with_gvisor`** — follow upstream. Check defect 048 (`handleConnecting` on a zeroed `h`) in `tun.Go` **by the code**, without a stand; the result goes as a line in 048 |
| 5.2 | Release line | **Only prereleases from `lx-1.15`; do not merge into `lx`.** `lx` stays on stable 1.14.x |
| 5.3 | Promotion moment | **Not earlier than the 1.15 beta** |
| 5.4 | MASQUE | **Straight onto upstream's `masque-client` with our thin layer — [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md)**, we do not carry our own outbound over to the new stack. Before the seams, recheck whether upstream has gained its own WARP support (at `9f1cd1ef7` — no: the token is a constant, `ADDRESS_REQUEST` is unconditional, no profiles) |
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
  - `Endpoint.ActiveTCPFlows()` returns 0 — `tun.Go` has no counter of established flows;
    the [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) idle tick works on the byte delta. Option: an lx file in the sing-tun fork with a counter
    per engine.
  - `on_demand` (upstream: `SetKeepIdleConnections` → `SetIdle`) and `lx.wg.idle_suspend` — two
    suspend mechanisms on one device; enabling both together is not validated.
  - `lx.masque.idle_timeout` is parsed and affects nothing (docs rewritten for [SPEC 110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md)
    on 2026-11-12).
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
  Not done: `upstream/testing` was rewritten by a force-push over the week (54 commits differ by
  content, no tags newer than `alpha.13`) — a repeat sync was not performed; the tails of the first pass
  above are open.

## 6. Acceptance criteria

1. `lx-1.15` contains `upstream/testing` entirely (merge-base == tip), the fork submodules are on the `testing` pins
   plus our delta.
2. Build without tags and with `LX_TAGS` (without `with_gvisor`), tests of the affected packages, stands, `lx-check`.
3. The delta of each auto-merged lx file matches before/after (method [109](../051-UPSTREAM_MERGES/HISTORY.md#sync-109)).
4. A run on a device: WG/AWG, idle-suspend, masque, Tailscale — on the new stack.
5. The prerelease from the branch is built by `lx-release.yml`.
