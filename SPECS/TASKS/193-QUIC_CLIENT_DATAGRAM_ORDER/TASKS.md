# Tasks

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] Reproduce on loopback on both lines: Hysteria 2 759/781 of 1000 out of order at 900 bytes,
      TUIC 776 of 1000.
- [x] Confirm the cause in the code of both pins; check upstream `main`, `stable` and `testing`
      pins — no fix.
- [x] Read the author's diff in full; run his tests under `-race`.
- [x] The fork `Leadaxe/sing-quic-lx`, branches `lx` and `lx-1.15`, two commits each.
- [x] Order tests for `tuic` and `hysteria`; the TUIC test fails with the old dispatch.
- [x] Submodule, `replace`, `go.sum`, lx-ci step; `go list -m` resolves to the submodule.
- [x] Loopback stand after the fix: 0 of 1000 on both lines for Hysteria 2 and TUIC.
- [x] lx-ci green on both working branches; merged into `lx` and `lx-1.15`.
- [ ] The AAR build with the new submodule (`lx-release` dry run or the next release).
- [ ] Remove the fork when upstream carries the fix (removal condition).
