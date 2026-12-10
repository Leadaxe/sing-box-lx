# Tasks

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] Reproduce the hang with a test: the server stays silent on one datagram
      (red on `lx` without the fix and on `upstream/stable`).
- [x] Guards: a pair of simultaneous queries on a fresh connection is not lost.
- [x] Find where the datagram vanishes on the stand (a probe on NanoPi).
- [x] ALGORITHM.md, the owner's approval (2026-12-08).
- [x] The wrapper and two `// lx: SPEC 177` insertions in the branch.
- [x] The interval and the cap are package variables; the insertions are marked `// lx: SPEC 177`.
- [x] Tests of the rules R1–R8 and of trace T9 with the number in the name, under `-race`.
- [x] `./dns/...` green, vet under linux/windows/darwin; a linux/arm64 build
      with `LX_TAGS` without `with_naive_outbound` and `with_purego`.
- [x] A run on NanoPi with `udp 1.1.1.1`: the lost query of the first pair after a
      cold start is answered within a second, six starts out of six.
- [x] The register of FEATURE 004 (status "keep"), the Roadmap.
- [ ] A build with the full `LX_TAGS` and the package tests in lx-ci — after push.
- [x] The changelog and release notes — `v1.14.8-lx.51` (the owner's decision 2026-12-08).
