# PLAN: 124 — LXD_DEFAULT_EXEC_DIR_CREATE

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) · contract — [SPEC.md](SPEC.md)

## Files

| File | What changes |
|------|--------------|
| `lxd/service_darwin.go` | `checkExecDir(…, leafOnly)`: for the default, first `checkRootOwnedChain` of the parent (no parent — a refusal with a reason), then `ensureRootOwnedDir` with `dirCreate`/`dirPlan`; `placeCopy` and `planExecCopy` always create/plan, `leafOnly = !createExecDir`; the comments of `defaultExecDir`, `serviceEnv.createExecDir` |
| `lxd/service_darwin_test.go` | `TestServiceDefaultExecDirCreated`; the check "the default is not created" is removed from `TestServiceExecDirAndLegacyLayout` |
| `cmd/sing-box/cmd_lxd_lx.go` | the `--exec-dir` usage |
| `docs-lx/lxd-daemon.md`, `.ru.md` | the flag table, the paragraph about the directory |
| `SPECS/TASKS/100-…/SPEC.md`, `SPECS/FEATURES/014-LXD_DAEMON/FEATURE.md`, `SPECS/README.md`, `docs-lx/lx-changelog.md` | a note about the replacement, rows 124 |

## What does not change

- `ensureRootOwnedDir`, `checkRootOwnedChain`, the invariant [100 §2.2](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) — no edits.
- status, uninstall, `--exec-dir`, Windows/linux.

## Verification

- `gofmt`, `go vet`, `go test -tags "$(make -s -f Makefile.lx lx-print-tags)" -ldflags=-checklinkname=0 ./lxd/` (go1.26.8).
