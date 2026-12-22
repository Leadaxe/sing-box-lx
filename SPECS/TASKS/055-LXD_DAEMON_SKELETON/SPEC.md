# SPEC: 055 — LXD_DAEMON_SKELETON

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — skeleton of the headless `lxd` daemon; the first task of feature 014 |
| Status | C (complete) — in the tree, units green, end-to-end demo on macOS live |
| Branch | `lx` |
| Base | `4676c31ea` (fix of GetRules attached panics — a direct prerequisite of the channel) |
| Related | [FEATURE 014](../../FEATURES/014-LXD_DAEMON/FEATURE.md) (full scope and roadmap), [FEATURE 006](../../FEATURES/006-OBSERVABILITY/FEATURE.md) (lx-RPCs that the channel serves for free), [SPEC 019](../019-URLTEST/SPEC.md) (pool, visible through GetPool), [SPEC 037](../037-RUNNING_CONFIG_RPC/SPEC.md) (running-config snapshot) |

**Touches:** new files only — [lxd/daemon.go](../../../lxd/daemon.go),
[lxd/stub.go](../../../lxd/stub.go), [lxd/daemon_test.go](../../../lxd/daemon_test.go),
[cmd/sing-box/cmd_lxd_lx.go](../../../cmd/sing-box/cmd_lxd_lx.go). Existing
upstream files are not touched: the subcommand registers itself
through `init()` (the pattern of the other `cmd_*.go`).

## Why

The owner's decision (dialogue of 2026-08-07, two research runs: the core +
the launcher): remote control of a server-side core is built on a daemon where the core
lives in-process behind a long-lived control channel — following the model of the upstream
desktop daemon (`experimental/boxdd`), but headless and in the form of a subcommand of the existing binary (one artifact, the launcher's extractor is not touched, version
skew is impossible). The skeleton proves the property the architecture rests on: the
channel survives a reload and a broken config. The admin plane appears on top of it
later.

## Design

`sing-box lxd run -c config.json --listen 127.0.0.1:9091 --secret …`
(tag `with_lxd`; without the tag there is no subcommand, the package is an empty stub).

> ⚠️ **The syntax of this task is outdated** (kept as history). Current state:
> the daemon is the bare command `sing-box lxd`, and there are no connection flags at all —
> settings live in `<state-dir>/daemon.json`. See
> [SPEC 057](../057-LXD_MTLS_SERVICE/SPEC.md) and the guide
> [docs-lx/lxd-daemon.md](../../../docs-lx/lxd-daemon.md).

Order inside: read the config → `daemon.NewStartedService` (owning mode,
the same code path as libbox/boxdd — NOT attached) → `daemon.NewServer` (gRPC,
Bearer interceptors, health, reflection) → listener → and only then
`StartOrReloadService(config as a string)`. A failed start or reload is logged,
and the daemon keeps listening in FATAL. SIGHUP: re-read the file → apply (since [SPEC 056](../056-LXD_APPLY_ROLLBACK/SPEC.md) — through the shared apply pipeline: a broken file is rejected by validation, the instance is
not touched; in the 055 skeleton this was a bare `StartOrReloadService` with FATAL). Swapping the
instance always happens under a live server. SIGINT/SIGTERM: `CloseService` →
`grpcServer.Stop` → `Close`.

Out of scope (feature roadmap): validation before killing the old
instance, auto-rollback, config versions, admin RPCs, SRS, TLS, `service install`.

## Verification

- `go build` with the tag and without it (stub) — both sides green; `gofmt -l` empty;
  `go test ./lxd/` — ok.
- End-to-end demo (macOS, darwin/amd64, build `1.14.0-lx.22-lxd-demo`,
  behavior of the 055 skeleton — before the 056 pipeline, see Design):
  `GetVersion`/`GetPool` respond; one `SubscribeServiceStatus` stream without
  reconnecting saw the full cycle: `STARTED → (SIGHUP, +node) STOPPING →
  STARTING → STARTED → (SIGHUP, broken config) FATAL{"unknown outbound type"}
  → (SIGHUP, fixed) STARTING → STARTED`; in the FATAL state the channel answered
  `GetVersion`; `GetPool` after the reloads reflected the new pool composition (2→3→1
  slots); SIGTERM ended the process cleanly. After 056 a broken SIGHUP config gives
  not FATAL but a rejection by validation (the instance lives) — the property
  "the channel survives a reload and a broken config" is covered by the unit
  `TestControlPlaneSurvivesBrokenApply` on a real core.
