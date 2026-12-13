# Tasks

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] Reproduce the leak on the NanoPi stand: 200 of 200 half-closed connections
      held after 5 minutes on `direct`, WireGuard and MASQUE (1.15), WireGuard (1.14).
- [x] Find the cause: `finishConnectionCopy` in `route/conn.go` waits for the
      second direction without a limit.
- [x] ALGORITHM.md, the limit from the owner (2 minutes, 2026-12-13), approved by AI PM.
- [x] The watcher and two `// lx: SPEC 186` insertions in the branch `lx-halfclose`.
- [x] The limit is a package variable; tests replace it from inside the package.
- [x] Rule tests with the number in the name, under `-race`; red without the arming
      line (R4, R7, R2, T9) and without activity tracking (R2).
- [x] `./route/` green with `LX_TAGS` and without tags; `gofmt`.
- [x] Copy benchmark with and without the watcher (loopback, M1): no difference beyond noise.
- [x] A linux/arm64 build for the stand, `LX_TAGS` without `with_naive_outbound` and `with_purego`.
- [x] The NanoPi stand with the fixed build on both lines: no held copies after the limit (2026-12-13).
- [x] Cost of `direct` on NanoPi before and after: a 2 GB stream within noise, short connections +4–5 % CPU.
- [x] The register of FEATURE 004, the Roadmap, the feature index, the changelog.
- [x] The move to the 1.15 line — cherry-pick of the task's commits into the branch `lx-1.15-halfclose`.
