# CONSTITUTION — sing-box-lx

> 🌐 Русская версия: **[CONSTITUTION.ru.md](CONSTITUTION.ru.md)**.

Project principles. If this document conflicts with any SPEC/PLAN/FEATURE, this document wins.
Architectural landmarks and implementation references are in [README.md → "Landmarks
and references"](README.md#landmarks-and-references).

## Contents

- [1. Mission](#1-mission)
- [2. Implementation priorities (in descending order)](#2-implementation-priorities-in-descending-order)
- [3. Rules (prohibitions and invariants)](#3-rules-prohibitions-and-invariants)
  - [3.1 Scope](#31-scope)
  - [3.2 Isolation of changes](#32-isolation-of-changes)
  - [3.3 Edits of upstream files](#33-edits-of-upstream-files)
  - [3.4 Synchronization with upstream](#34-synchronization-with-upstream)
  - [3.5 Distribution](#35-distribution)
  - [3.6 Extensions of the libbox command protocol (app ↔ core bridge)](#36-extensions-of-the-libbox-command-protocol-app--core-bridge)
- [4. License](#4-license)

---

## 1. Mission

`sing-box-lx` is **a client core based on [SagerNet/sing-box](https://github.com/SagerNet/sing-box)
for the launcher, LxBox and routers.** What it gives, in order of value to the user:

1. **Compatibility with today's servers and networks.** Parity with current Xray and AmneziaWG
   where upstream lags or refused: REALITY with post-quantum key exchange, XHTTP,
   VLESS `encryption`, AmneziaWG 3.x, ClientHello fragmentation, WARP over MASQUE.
2. **A core that can be operated** by demanding consumers: daemon mode, observability
   over gRPC, power saving and idle suspend of idle tunnels, router builds.
3. **Additional capabilities**: chains, load balancing, DNS groups, protocol sniffers.
4. **Fixing bugs found in real practice**, each with a test and a removal condition.

The fork is permanent: the transport features it started with were rejected by upstream
([XHTTP](https://github.com/SagerNet/sing-box/issues/3550),
[AmneziaWG](https://github.com/SagerNet/sing-box/issues/4045)), and there is nowhere to merge them back.
Consistency with upstream is achieved differently — by a thin layer and a sync with every release
of `upstream/stable`: minimum code, minimum touched upstream files, because every line
of diff is a cost on every merge. The set of features grows, the method does not change: a feature that cannot be
fitted into §2–3 is rethought, not accepted.

The register of features with their current state is [FEATURES/](FEATURES/README.md); tasks are [TASKS/](README.md).

---

## 2. Implementation priorities (in descending order)

§1 says what matters to the product; this section says how it is done. The order here does not rank
features by value; it sets what to sacrifice when choosing between two implementations of the same feature.

1. **Consistency with upstream / minimal diff.** Of two implementations, the one chosen is the one
   with the cheaper merge of the next upstream release.
2. **Correctness and compatibility** with real servers: Xray (REALITY, XHTTP, VLESS),
   AmneziaWG 2.0/3.x, Cloudflare WARP.
3. **Mergeability** of changes: isolation, atomicity, markers; for generated code —
   reproducible regeneration from a marked source, not a manual merge of the artifact (§3.6).
4. **Convenience of implementing the feature itself.**

Wanting a feature opens the §3.1 test, it does not cancel it. In a conflict of "the feature is more convenient this way /
the merge is cheaper the other way", the cheap merge is chosen; if a feature cannot be built without sacrificing item 1,
the feature is rethought, not item 1.

---

## 3. Rules (prohibitions and invariants)

### 3.1 Scope

- **Accepted features only.** Any code outside features formalized through Spec Kit is out of scope.
- **Criteria for a new feature** (all are mandatory):
  - **(a1) Needed.** There is a request or task from one of the consumers — the priority ones: launcher,
    LxBox, routers — or a field report from a user. "It would be nice" does not pass.
  - **(a2) Upstream does not provide it.** The capability is absent in upstream in the surface that the fork
    ships (§3.5), and there will be no tag that fixes it — upstream refused, does not plan to, or
    deliberately keeps it in a channel we do not build. A cosmetic or duplicating
    repackaging of a capability already available to us does not pass. The criterion closes itself: as
    soon as upstream provides the capability in our surface, our implementation is removed (§3.4).
  - **(a3) Keeping it ourselves is cheaper than the alternative:** waiting for or pushing an upstream tag, bringing back a cut
    subsystem as a whole, solving it on the consumer side. The cost is recorded in the SPEC as a specific list
    of touched upstream files and the merge touch zone — an auditable number, not prose.
  - **(b) Isolated** per §3.2–3.3 (for command-protocol extensions — §3.6).
  - **(c) Goes through the full Spec Kit cycle, and the cycle starts with the feature:** `FEATURES/NNN-NAME/FEATURE.md`
    is written before tasks and before code and records the full scope as a black box ("what, not how"); then
    the scope is cut into tasks `TASKS/NNN-NAME`. Methodology — [README.md](README.md).
- **Protocol sides.** The client side is the first priority; the server and inbound side
  is in scope only where a feature is incomplete without it (owner's decision 2026-09-17), by the
  same criteria.
- **Hotfixes of upstream bugs.** A patch of our own is allowed if the bug is reproduced in real practice
  (device, router, stand with a live server), the scenario is recognized as real, and the patch has a test and a
  **removal condition** — an event in upstream after which the patch is removed. Every such patch is recorded in the register
  [HOTFIXES](FEATURES/004-HOTFIXES/FEATURE.md); the removal condition is checked on every merge.

### 3.2 Isolation of changes

- **New code goes in new files and packages.** Upstream files are not extended; neighbors are added
  next to them (`*_lx.go`, a package of its own).
- **Build tag — where a feature adds a subsystem, a dependency or changes default behavior**
  (`with_xhttp`, `with_awg`, `with_lx_command`, `with_lxd`, `with_lx_chain`, `with_trusttunnel`,
  `with_lx_impair`, `with_lx_idle_suspend`).
  A new field or type that behaves like upstream when not set does not require a tag. One invariant:
  **in a build without our tags and with a config without our fields our features are off; fixes for upstream bugs always apply.**
  Those fixes are the hotfixes of the [HOTFIXES](FEATURES/004-HOTFIXES/FEATURE.md) register: they
  change upstream behavior without an option, and each is named there.
- **The gating template is `include/*_stub.go`** (like upstream's `include/wireguard.go` +
  `wireguard_stub.go`): the real registration under the tag, a stub with a clear error without the tag.
- **The Go module path stays `github.com/sagernet/sing-box`**, the binary is `sing-box`; the `-lx` suffix
  lives only in the version.
- **One area of responsibility — one owner task.** If work (merge, refactor, fix, new
  feature) touches the area of an existing task, its `SPEC.md` is edited, and no parallel
  spec is created for "the same thing from another angle". A sign of violation: two specs describe the mechanism of one subsystem.
  The exception is hotfixes, that is patches of upstream code with a removal condition. A hotfix
  with its own cause gets its own task even inside the area of an existing one, and two such
  specs side by side are not a violation. When a hotfix is a task of its own and when it is a
  branch of an existing one is decided by [HOTFIXES](FEATURES/004-HOTFIXES/FEATURE.md).
- **SPEC.md = current state, not chronology.** Diary-style notes in SPEC.md are forbidden; when the
  architecture changes, SPEC.md is rewritten, and the old text with its rationale goes to `HISTORY.md` in the same folder.
- **Extensions of the libbox command protocol** are isolated under the special mode of §3.6 — the only
  relaxation of the isolation form, compensated by stricter conditions.

### 3.3 Edits of upstream files

- Allowed only where there is no other way: dispatchers, option structures, constant lists,
  `go.mod`, the seam in `daemon/*.proto` (§3.6). Regenerated artifacts (`*.pb.go`, `*_grpc.pb.go`)
  are not edited by hand and carry no markers: their form is set by the marked `.proto`, and on merge they
  are regenerated.
- Every edit is wrapped in a marker and carried over by hand on merge:
  ```go
  // lx:begin <feature>
  ...
  // lx:end <feature>
  ```
- Edits of upstream files go in **separate atomic commits**: one commit = one logical
  edit of one area (ritual — [IMPLEMENTATION_PROMPT.md](IMPLEMENTATION_PROMPT.md)).

### 3.4 Synchronization with upstream

- **Manual merge of `upstream/stable`, not rebase.** The `lx` branch is the working and release branch and is never
  force-pushed. Drift is measured by merge-base and only against `upstream/stable`: `testing` is
  the next minor in alpha, always ahead and rebuilt by force-push; the GitHub "behind
  testing" banner is not drift, and `rev-list` counters are wrong after a force-push. Ritual —
  [docs-lx/lx-release-runbook.md](../docs-lx/lx-release-runbook.md).
- `origin` = `Leadaxe/sing-box-lx`, `upstream` = `SagerNet/sing-box`; tags are pulled from `upstream`.
- **Fork submodules are part of the delta:** `submodules/sing-wireguard` (Leadaxe/sing-wireguard-lx),
  `submodules/sing-tailscale` (Leadaxe/sing-tailscale-lx), `submodules/sing-tun` (Leadaxe/sing-tun-lx),
  `submodules/utls` (Leadaxe/utls-lx), and `submodules/wireguard-go`
  ([Leadaxe/wireguard-go-awg2-lx](https://github.com/Leadaxe/wireguard-go-awg2-lx), tests only, not updated) — connected by `replace` in `go.mod`. Submodule drift is closed
  before the core merge; a counter-bump of these dependencies from upstream is not accepted blindly — it would silently
  roll back our patches.
- **Removing our own in favor of upstream's.** When upstream provides a capability or fixes a bug that we
  kept ourselves, our implementation is removed in favor of the upstream form (removal conditions are in the HOTFIXES
  register and in the "Removal condition" of every spec).

### 3.5 Distribution

Three surfaces, for three priority consumers; one JSON config for all:

- **Desktop — the `sing-box` binary** for the `singbox-launcher` launcher (drop-in `bin/sing-box`).
- **Android — `libbox.aar`** (+ `libbox-legacy.aar`, SDK 21) for LxBox: a build of
  `experimental/libbox` through `make -f Makefile.lx lx-libbox`, which runs upstream's `sing-ffi`
  on a copy of `ffi.json` with our tags (`LX_FFI_TAGS_ADD`, `LX_FFI_TAGS_REMOVE`). `with_clash_api` is dropped from the AAR on purpose: LxBox
  controls the core over the native CommandClient.
- **Routers — static builds** (linux-musl, mips/mipsle softfloat) with the `lxd` daemon and
  install scripts (`scripts-lx/`).

The build identity is in the version: `sing-box version` / `version()` of libbox (`LibboxKt.version()` from Java) → `X.Y.Z-lx.N`, the source is
the tag `vX.Y.Z-lx.N`. The tag sets of desktop and AAR differ on purpose (Clash API is needed only on desktop).

### 3.6 Extensions of the libbox command protocol (app ↔ core bridge)

A narrow isolation mode for the class "a new RPC in the native core-control protocol"
(`daemon/*.proto` + `experimental/libbox/`), where "a new file + its own build tag" is impossible for the RPC itself:
the RPC is declared inside the single upstream `service StartedService {}`, and
`*.pb.go`/`*_grpc.pb.go` are regenerated by protoc and erase markers. Allowed only under §3.1 and when
all of the conditions are met:

1. **The ceiling is a bridge.** The mode is only for passing a core capability outward — upstream's or ours
   (delay test, rule table, balancing pool, DNS group and chain state, DNS stream).
   Business logic is not introduced in `daemon/`: if an RPC pulls in a new logic package, the logic lives
   in its own package as a feature, and the RPC stays a thin bridge to it.
2. **Handlers and client methods go in new `*_lx.go` files** (`daemon/started_service_*_lx.go`,
   `experimental/libbox/command_client_*_lx.go`); in upstream files — zero lines beyond
   the dispatch seam behind a marker.
3. **The build tag `with_lx_command` is mandatory**, following the model of `daemon/started_service_usbip{,_stub}.go`:
   handlers behind `//go:build with_lx_command`, the twin `*_stub.go` returns `codes.Unimplemented`.
4. **The seam in `.proto` is behind a marker** `// lx:begin lx_command … // lx:end lx_command`, carried over by hand
   on merge.
5. **`.pb.go` is a regenerated artifact**: not edited by hand, regenerated from the merged
   `.proto` by the target `make -f Makefile.lx lx-proto` with pinned plugin versions
   (`LX_PROTOC_GEN_GO_VERSION`, `LX_PROTOC_GEN_GO_GRPC_VERSION`).
6. **The point where the tag is baked into the AAR** is `LX_FFI_TAGS_ADD` in `Makefile.lx`.
7. **CI proves both builds**: both compile; the `*_stub.go` stub is in the binary without the tag
   and absent from the binary with it.
8. **The merge cost is in the SPEC**: the list of touched shared files (`.proto`, the fact of regeneration,
   `LX_FFI_TAGS_ADD` in `Makefile.lx`). Going beyond "a few lines in `.proto` + regeneration + a tag line" means
   the feature is rethought.

This is the only relaxation of the isolation form in the constitution, and it sets no precedent for others.

---

## 4. License

Upstream is GPLv3. Code ported from third-party projects is kept in separate files, with the
original license headers preserved and the origin stated.
