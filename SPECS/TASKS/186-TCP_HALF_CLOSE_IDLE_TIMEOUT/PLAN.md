# Plan

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

The logic is in [ALGORITHM.md](ALGORITHM.md); the code is written by its rules.

1. `route/conn_halfclose_idle_lx.go`: the watcher `lxHalfCloseConn` (counter
   wrapper, state, timer), `lxHalfCloseWatch`, `(*ConnectionManager).lxHalfCloseArm`.
   The limit is the package variable `lxHalfCloseIdleTimeout`, so tests can shorten it
   and a change of the number is one line.
2. Two `// lx: SPEC 186` lines in `route/conn.go`: the wrap of `remoteConn` before
   the copies start in `NewConnection`, the arming at the end of the clean branch
   of `finishConnectionCopy`.
3. Rule tests with the number in the name and a copy benchmark —
   `route/conn_halfclose_idle_lx_test.go`; `./route/` is already in lx-ci in both
   steps (with and without tags).
4. A linux/arm64 build for the NanoPi stand (`.work/halfclose/rerun.sh`): the
   `hold` and `deadafter` variants must show no held copies after the limit.
5. The register of FEATURE 004, the Roadmap in `SPECS/README.md`, the feature
   index, `docs-lx/lx-changelog.md`.

`conn_halfclose_lx.go` ([SPEC 138](../019-URLTEST/HISTORY.md#task-138)), sing, sing-tun and UDP are not touched.

The conflict zone on sync: two lines in `route/conn.go`. On the 1.15 line the
first one goes after the `spliceConnection` branch, at the same text place.
