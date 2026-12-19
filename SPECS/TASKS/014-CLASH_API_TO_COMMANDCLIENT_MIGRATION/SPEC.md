# SPEC: 014 — CLASH_API_TO_COMMANDCLIENT_MIGRATION

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — a change of the core control channel (client-side) |
| Status | C (complete) — `with_clash_api` dropped from the AAR in `v1.14.0-lx.1-rc.1`; the box.go fix in `rc.3`; the desktop regression fixed in `rc.17` (§3.4) |

**Moving core control from the Clash API to the native libbox CommandClient — on Android.** LxBox stops using the Clash REST API and moves to the native gRPC channel `StartedService` (over a unix socket). `with_clash_api` is removed from the **AAR build** — the Clash HTTP server and the related attack surface go away. **Desktop/CLI keep `with_clash_api`** (external dashboards use the Clash REST API; the CLI has no native CommandClient channel) — see §3.4.

This SPEC records **the move itself and its consequences**. The command-protocol changes needed for CommandClient to replace the Clash API in functionality (per-node delay, the rules table, pull snapshots of groups, a fix for lost groups) are moved to a separate **[SPEC 015 — COMMAND_PROTOCOL_RPC_EXTENSIONS](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md)**.

Scope: **client/command side only** (§3.1 client-only).

---

## 1. Problem / context

Graphical sing-box clients historically controlled the core through two channels: the Clash REST API (`experimental.clash_api`, under the build tag `with_clash_api`) and the native libbox **CommandClient**. The Clash API is a compatibility layer for third-party dashboards; for a device's **own** client the developers intend precisely CommandClient (gRPC over a local unix socket).

LxBox moves to CommandClient as the only control channel, because:
- it is a native, richer interface (closed-connections history, per-event connection deltas, ProcessInfo in separate fields, NQ/STUN/Tailscale tools) — what Clash REST does not cover;
- the Clash API is an extra HTTP server in the process and an open local port (attack surface), not needed when the client uses the native channel;
- by removing `with_clash_api` we reduce the diff and the AAR size.

---

## 2. Goal

LxBox (Android) controls the core **only** through CommandClient; `with_clash_api` is not part of the **AAR build**. A config that refers to `experimental.clash_api` fails fast with a clear error (rather than silently degrading). Functional parity with the Clash API for the needed UI capabilities is reached by extending CommandClient — see [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md).

> **Important (corrected):** dropping `with_clash_api` applies **only to the Android AAR**. Desktop/CLI binaries (mac/windows/linux) are controlled by external dashboards (yacd/MetaCubeXD) **precisely through the Clash REST API** — they have no native CommandClient channel outside gomobile/libbox. Therefore `with_clash_api` **stays** in the desktop `LX_TAGS`. Originally (rc.1) the tag was mistakenly removed from the desktop set too — see §3.4.

---

## 3. Requirements

### 3.1 Dropping `with_clash_api` — **Android AAR only**
- Remove `with_clash_api` from `sharedTags` ([cmd/internal/build_libbox/main.go](https://github.com/Leadaxe/sing-box-lx/blob/lx/cmd/internal/build_libbox/main.go), the `// lx:` block). **The desktop `LX_TAGS` (`Makefile.lx`) keeps the tag** — see §3.4.
- Without the tag (in the AAR) `include/clashapi_stub.go` is linked in — a config with `experimental.clash_api` gets `clash api is not included in this build, rebuild with -tags with_clash_api` (fail-fast, **not** a silent refusal).
- lx configs on Android do not use `clash_api` — control goes through CommandClient.
- Done in `v1.14.0-lx.1-rc.1` (commit `57b5b5e5`) — but originally it was mistakenly cut from desktop too, fixed in §3.4.

### 3.2 CommandClient changes → SPEC 015
The native CommandClient is poorer than the Clash API in a number of capabilities the UI needs (a per-node delay test, the rules table, pull snapshots of groups/nodes, the bug of losing single-node groups). All these changes are **in [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md)** (class §3.6, build tag `with_lx_command`). `URLTestOutbound` and `GetRules` are already shipped (rc.2); `GetGroups`/`GetOutbounds` + the `len<2` fix — target rc.4. Here they are only mentioned as part of the full move; the technical spec is in 015.

### 3.3 Follow-on fix — Android start fatal from the `with_clash_api` drop (rc.3)
Removing `with_clash_api` (§3.1) made **any start on Android fatal**:
`create clash-server: clash api is not included in this build` — **even without**
`clash_api` in the config. The root is in the upstream `box.go`: `PlatformLogWriter != nil`
(always on Android/libbox) forced `needClashAPI = true` (the Clash server was historically
the only observer of logs/traffic), and `needClashAPI` leads
to `NewClashServer()`. Desktop is not affected (`PlatformLogWriter == nil`).

**The fix (`box.go`, the `// lx:` seam, commit `029acd11`, prerelease `v1.14.0-lx.1-rc.3`):**
split the concerns — `PlatformLogWriter` raises a new `needObservable`
(`= needClashAPI || needAPIService || PlatformLogWriter != nil`) for the Observable
log factory + traffic/connection tracker; **only** an explicit `experimental.clash_api`
still raises `needClashAPI` → `NewClashServer`. The daemon is already nil-safe to
the absence of `clashServer` → Clash mode degrades softly. Checked: it starts without
`clash_api`; it still fails fast with it. **Device-verified** on a real device
(the Android start works on a real rc.3).

**WATCH — upstream issue [SagerNet/sing-box#4240](https://github.com/SagerNet/sing-box/issues/4240)**
(filed as a clean upstream repro, the fork NOT mentioned). When upstream fixes it —
**remove our `// lx:` seam in `box.go`** on the next rebase.

> ⚠️ **#4240 was DELETED** (as of 2026-06-26 the GitHub API returns `HTTP 410
> "This issue was deleted"`). Deletion ≠ fix and ≠ closed/not-planned — it is NOT
> a signal "the seam can be removed". The issue link as a removal criterion is no longer
> verifiable. **The new criterion for removing the seam:** check not the status of the issue, but the upstream
> code itself — whether the `PlatformLogWriter` path that forced the
> Clash server was fixed (the Android start without `with_clash_api`). Until confirmed in the code —
> we live on our own `// lx:` fix. (The account is NOT banned: #3858/#3806 closed as
> `completed`, #4093 + PR #4094 are alive; the deletion of #4240 is a separate story, not
> a ban.)

### 3.4 Fix — `with_clash_api` was mistakenly cut from desktop too (rc.17)

§3.1 in rc.1 removed `with_clash_api` from **both** tag sets: from the AAR `sharedTags`
and from the desktop `LX_TAGS` (`Makefile.lx`). For the AAR this is correct (LxBox uses
CommandClient). **For desktop it is a mistake:** a mac/windows/linux binary runs as
a CLI and is controlled by external dashboards (yacd, MetaCubeXD, clash-dashboard)
**exclusively through the Clash REST API** — the CLI has no native CommandClient channel outside
gomobile/libbox. Without `with_clash_api` the desktop user was left **with no way to
control the core**: a config with `experimental.clash_api` fails fast.

All release desktop/linux-musl builds take their tags from
`make -f Makefile.lx -s lx-print-tags` ([lx-release.yml](../../../.github/workflows/lx-release.yml)),
so the bug went silently into all desktop artifacts rc.1…rc.16 (the CI check
`lx-ci.yml BASE_TAGS` held clash_api, so compilation was green — the bug
is not visible in CI, only in the release artifact).

**The fix:** return `with_clash_api` to the desktop `LX_TAGS` (`Makefile.lx`). The AAR set
(`build_libbox`) **we do not touch** — the drop stays in force there. So the two tag sets
diverge **by design**: desktop = with the Clash API, AAR = without. Desktop builds are again
controlled through the Clash REST API out of the box.

---

## 4. Acceptance criteria

1. (✅ rc.1) A build without `with_clash_api`: compiles; a config with `experimental.clash_api` → fail-fast with a clear error; lx configs start.
2. (✅ rc.3) Android starts on a build without `with_clash_api` (`PlatformLogWriter` does not force the Clash server); desktop is not affected; device-verified.
3. Functional parity with Clash for the needed UI capabilities — the criteria are in [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md).
4. Files touched by the move: `cmd/internal/build_libbox/main.go` (`// lx:`, the tag drop), `Makefile.lx` (LX_TAGS), `box.go` (the `// lx:` seam §3.3).

---

## 5. Out of scope
- The technical spec of the CommandClient RPC changes — in [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md).
- Returning `with_clash_api` for the sake of delay tests (a hybrid) — rejected: parity is reached natively (SPEC 015).

---

## 6. References
- [SPEC 015 — COMMAND_PROTOCOL_RPC_EXTENSIONS](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) — the CommandClient changes up to Clash parity.
- CONSTITUTION §3.5 (distribution, `with_lx_command` in the AAR), §3.6 (the class of command extensions).
- `include/clashapi_stub.go` (fail-fast when the tag is absent); `box.go` (needClashAPI/needObservable).
- Memory: `lx-commandclient-extensions-spec014`.
