# SPEC: 014 — CLASH_API_TO_COMMANDCLIENT_MIGRATION

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — a change of the core control channel (client-side) |
| Status | C (complete) — `with_clash_api` dropped from the AAR in `v1.14.0-lx.1-rc.1`; the box.go fix in `rc.3`; the desktop regression fixed in `rc.17` (§3.4) |

**Moving core control from the Clash API to the native libbox CommandClient — on Android.** LxBox stops using the Clash REST API and moves to the native gRPC channel `StartedService` (over a unix socket). `with_clash_api` is removed from the AAR build — the Clash HTTP server and the related attack surface go away. Desktop/CLI keep `with_clash_api` (external dashboards use the Clash REST API; the CLI has no native CommandClient channel) — see §3.4.

This SPEC records the move itself and its consequences. The command-protocol changes needed for CommandClient to replace the Clash API in functionality (per-node delay, the rules table, pull snapshots of groups, a fix for lost groups) are moved to a separate [SPEC 015 — COMMAND_PROTOCOL_RPC_EXTENSIONS](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md).

Scope: client/command side only (§3.1 client-only).

---

## 1. Problem / context

Graphical sing-box clients historically controlled the core through two channels: the Clash REST API (`experimental.clash_api`, under the build tag `with_clash_api`) and the native libbox CommandClient. The Clash API is a compatibility layer for third-party dashboards; for a device's own client the developers intend CommandClient (gRPC over a local unix socket).

LxBox moves to CommandClient as the only control channel, because:
- CommandClient gives what Clash REST does not cover (closed-connections history, per-event connection deltas, ProcessInfo in separate fields, NQ/STUN/Tailscale tools);
- the Clash API is an extra HTTP server in the process and an open local port (attack surface), not needed when the client uses the native channel;
- without `with_clash_api` the diff and the AAR size are smaller.

---

## 2. Goal

LxBox (Android) controls the core only through CommandClient; `with_clash_api` is not part of the AAR build. A config that refers to `experimental.clash_api` fails at start with a clear error (fail-fast). Functional parity with the Clash API for the needed UI capabilities is reached by extending CommandClient — see [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md).

> ⚠️ Dropping `with_clash_api` applies only to the Android AAR. Desktop/CLI binaries (mac/windows/linux) are controlled by external dashboards (yacd/MetaCubeXD) through the Clash REST API: they have no native CommandClient channel outside libbox. Therefore `with_clash_api` stays in the desktop `LX_TAGS`. In rc.1 the tag was mistakenly removed from the desktop set too — see §3.4.

---

## 3. Requirements

### 3.1 Dropping `with_clash_api` — Android AAR only
- `with_clash_api` is removed from the AAR tag set: the list `LX_FFI_TAGS_REMOVE` in [`Makefile.lx`](../../../Makefile.lx), which `lx-libbox` applies to a copy of upstream's `experimental/libbox/ffi.json`. **The desktop `LX_TAGS` (`Makefile.lx`) keeps the tag** — see §3.4.
- Without the tag (in the AAR) `include/clashapi_stub.go` is linked in — a config with `experimental.clash_api` gets `clash api is not included in this build, rebuild with -tags with_clash_api` (fail-fast, not a silent refusal).
- lx configs on Android do not use `clash_api` — control goes through CommandClient.
- Done in `v1.14.0-lx.1-rc.1` (commit `57b5b5e5`); at the same time the tag was mistakenly cut from desktop too, the fix is in §3.4.

### 3.2 CommandClient changes → SPEC 015
The native CommandClient lacks some Clash API capabilities the UI needs (a per-node delay test, the rules table, pull snapshots of groups/nodes, the bug of losing single-node groups). All these changes are in [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) (class §3.6, build tag `with_lx_command`). `URLTestOutbound` and `GetRules` shipped in rc.2, `GetGroups`/`GetOutbounds` and the `len<2` fix in rc.4.

### 3.3 Follow-on fix — Android start fatal from the `with_clash_api` drop (rc.3)
Our seam in `box.go` was removed in `v1.14.0-lx.34`: upstream itself stopped raising the Clash server
from `PlatformLogWriter`. Below are the defect and the fix that was in force before the removal.

Removing `with_clash_api` (§3.1) made any start on Android fatal:
`create clash-server: clash api is not included in this build` — even without
`clash_api` in the config. The root is in the upstream `box.go`: `PlatformLogWriter != nil`
(always on Android/libbox) forced `needClashAPI = true` (the Clash server was historically
the only observer of logs/traffic), and `needClashAPI` leads
to `NewClashServer()`. Desktop is not affected (`PlatformLogWriter == nil`).

**The fix (`box.go`, the `// lx:` seam, commit `029acd11`, prerelease `v1.14.0-lx.1-rc.3`):**
split the concerns — `PlatformLogWriter` raises a new `needObservable`
(`= needClashAPI || needAPIService || PlatformLogWriter != nil`) for the Observable
log factory + traffic/connection tracker; only an explicit `experimental.clash_api`
raises `needClashAPI` → `NewClashServer`. The daemon is already nil-safe to
the absence of `clashServer` → Clash mode degrades softly. Checked: it starts without
`clash_api`; with it, it stays fail-fast. The Android start on rc.3 was verified on a
device.

**Removing the seam.** The criterion was the upstream code, not the status of issue
[SagerNet/sing-box#4240](https://github.com/SagerNet/sing-box/issues/4240): it was deleted (since
2026-06-26 the GitHub API returns `HTTP 410`), and contributions to upstream are not available to the
fork. The criterion is met: in upstream's `box.go` only `experimental.clash_api` raises
`needClashAPI`, and the connection tracker is created when `needClashAPI`, `needAPIService` or a set
`PlatformLogWriter` is present.

### 3.4 Fix — `with_clash_api` was mistakenly cut from desktop too (rc.17)

§3.1 in rc.1 removed `with_clash_api` from both tag sets: from the AAR set
and from the desktop `LX_TAGS` (`Makefile.lx`). For the AAR this is correct (LxBox uses
CommandClient). **For desktop it is a mistake:** a mac/windows/linux binary runs as
a CLI and is controlled by external dashboards (yacd, MetaCubeXD, clash-dashboard)
only through the Clash REST API: the CLI has no native CommandClient channel outside
libbox. Without `with_clash_api` a desktop user cannot
control the core: a config with `experimental.clash_api` fails fast.

All release desktop/linux-musl builds take their tags from
`make -f Makefile.lx -s lx-print-tags` ([lx-release.yml](../../../.github/workflows/lx-release.yml)),
so the bug got into all desktop artifacts rc.1…rc.16. CI did not show it:
`lx-ci.yml BASE_TAGS` had clash_api, compilation stayed green.

**The fix:** return `with_clash_api` to the desktop `LX_TAGS` (`Makefile.lx`). The AAR set
(`LX_FFI_TAGS_REMOVE`) we do not touch — the drop stays in force there. The two tag sets
diverge on purpose: desktop with the Clash API, AAR without.

---

## 4. Acceptance criteria

1. (✅ rc.1) A build without `with_clash_api`: compiles; a config with `experimental.clash_api` → fail-fast with a clear error; lx configs start.
2. (✅ rc.3) Android starts on a build without `with_clash_api` (`PlatformLogWriter` does not force the Clash server); desktop is not affected; device-verified.
3. Functional parity with Clash for the needed UI capabilities — the criteria are in [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md).
4. Files touched by the move: `Makefile.lx` (`LX_TAGS`; the tag drop for the AAR — `LX_FFI_TAGS_REMOVE`), `box.go` (the `// lx:` seam §3.3, removed in `v1.14.0-lx.34`).

---

## 5. Out of scope
- The technical spec of the CommandClient RPC changes — in [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md).
- Returning `with_clash_api` for the sake of delay tests (a hybrid) — rejected: parity is reached natively ([SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md)).

---

## 6. References
- [SPEC 015 — COMMAND_PROTOCOL_RPC_EXTENSIONS](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) — the CommandClient changes up to Clash parity.
- CONSTITUTION §3.5 (distribution, `with_lx_command` in the AAR), §3.6 (the class of command extensions).
- `include/clashapi_stub.go` (fail-fast when the tag is absent); `box.go` (`needClashAPI`).
