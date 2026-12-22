# SPEC: 056 — LXD_APPLY_ROLLBACK

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — admin plane MVP of the `lxd` daemon: apply with validation, last-good, auto-rollback |
| Status | C (complete) — in the tree, units green, end-to-end demo on macOS live |
| Branch | `lx` |
| Base | `02357244a` ([SPEC 055](../055-LXD_DAEMON_SKELETON/SPEC.md) — skeleton) |
| Related | [SPEC 055](../055-LXD_DAEMON_SKELETON/SPEC.md) (skeleton), [FEATURE 014](../../FEATURES/014-LXD_DAEMON/FEATURE.md) (roadmap), owner's decision: admin transport = REST (launcher compatibility: stdlib client, win7 Go 1.20) |

**Touches:** package `lxd/` (rework of the daemon + new admin/store/apply files),
[cmd/sing-box/cmd_lxd_lx.go](../../../cmd/sing-box/cmd_lxd_lx.go) (flag
`--state-dir`, `-c` becomes optional). Upstream files are not touched.

## Why

The 055 skeleton could apply a config only by SIGHUP from disk and inherited the semantics of the core: the old instance was killed before the new one was parsed, a failure = FATAL without
rollback. The launcher needs a programmatic entry: submit a config as a string, get the verdict
and not lose the host on a bad config. The owner's requirement: the daemon comes up
without a config too — only the control plane runs, the core
comes alive on the first apply (the model of the upstream desktop daemon).

## Design

**One port, two planes.** Instead of a separate gRPC server the listener serves
an HTTP multiplexer (the pattern of the upstream api service): requests with
`Content-Type: application/grpc` (h2c) go to the gRPC `daemon.StartedService`,
the rest go to the admin REST. The launcher uses a stdlib client,
tools use grpcurl, both on the same address.

**Admin REST** (authentication: `Authorization: Bearer <secret>`,
constant-time comparison; an empty secret = no auth, loopback only):

| Endpoint | Semantics |
|---|---|
| `POST /admin/apply` | body = config (JSON/JSONC); the pipeline below; 200 applied / 422 failed validation / 500 start failure (+`rolled_back`) or an infrastructure failure (disk, inability to launch the validator — not 422: there is no verdict on the config) |
| `POST /admin/rollback` | apply last-good immediately (without revalidation); 404 if there is no last-good; 500 if last-good is unreadable (IO ≠ absence) |
| `GET /admin/config` | the active (applied) config |
| `GET /admin/status` | `{status, active_sha256, last_good_sha256, last_error, interrupted_apply}` |

**Apply pipeline** (serialized by a mutex; SIGHUP is the same entry):

```
stage: candidate into the state directory (atomically)
   ▼
validate: subprocess `<itself> check -c candidate` (timeout 10s)
   │        ← crash isolation: a validation panic does not kill the daemon
   ├─ FAIL → 422, the running instance is NOT TOUCHED   ← "check before killing"
   ▼
pending marker to disk → StartOrReloadService(candidate)
   ├─ OK  → last-good := candidate (atomically), marker removed, 200
   ▼
   FAIL (bind/tun — what check does not catch)
   → auto-rollback: StartOrReloadService(last-good), marker removed,
     500 {rolled_back: true|false, error}
```

**Config source at start** (in descending order): last-good from the state directory →
the `-c` file, if the flag is given explicitly (a successful start writes it as the first
last-good) → nothing: the daemon listens in IDLE and waits for the first apply. SIGHUP without
`-c` is a no-op with a log line. This does not break the run-state memory ([SPEC 057](../057-LXD_MTLS_SERVICE/SPEC.md)): a fresh state
(intent never written) with a config = start, `-c` on a clean host boots
without `--run`; after a restart only a core stopped by an explicit
`/admin/stop` stays down (the file `was_running` holds "1"/"0", absence = freshness).

**Crash invariant:** the pending marker is set before applying; a daemon that sees
it at start reports `interrupted_apply` in the status and loads last-good
(the candidate is never loaded).

**State directory** (`--state-dir`, default `lxd-state`): `last_good.json`,
`candidate.json`, `pending`; writes are atomic (tmp+fsync+rename).

Out of scope (feature roadmap): confirm/dead-man, version history
(content-addressed), SRS store, TLS, health probes deeper than "Start went through".

## Verification

- Units (green): the pipeline on a fake reloader (a validation fail does not touch the
  instance and removes pending; a start failure rolls back, last-good is not overwritten,
  status started + the reason in last_error; a failure without last-good = fatal; success
  overwrites last-good), store (atomicity of tmp files, pending lifecycle),
  admin (401 without bearer, 400 on an empty body).
- Build with the tag and without it (stub), gofmt clean.
- Live demo (macOS, build `1.14.0-lx.22-lxd2-demo`, port 19091, both
  planes): start WITHOUT `-c` → `status: idle`, 401 without a token, gRPC
  `GetVersion` on the same port; `POST /admin/apply` (JSONC with comments)
  brought the core up → `GetPool` returned the slots; a broken config → 422, the pool did
  not change; a config with the daemon's own port → validation passed, `Start` failed
  on bind → 500 `rolled_back: true`, status `started` + the reason in
  `last_error`, the pool is alive on last-good; one gRPC status stream saw the whole
  history (`idle→STARTING→STARTED→STOPPING→STARTING→FATAL{bind}→STARTING→
  STARTED`) without reconnecting; a daemon restart without `-c` came up by itself from
  last-good; SIGTERM — clean shutdown.
