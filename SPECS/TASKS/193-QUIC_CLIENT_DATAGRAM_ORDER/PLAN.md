# Plan

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

1. The fork repository `Leadaxe/sing-quic-lx` (a plain repository with the full history: GitHub
   refuses to fork the SagerNet repository). Branch `lx` from the pin of `lx`
   (`a512d1004402`), branch `lx-1.15` from the pin of `lx-1.15` (`5d931954bd65`).
2. On both branches: the author's commit cherry-picked with `-x`, then ours for `tuic` and
   `hysteria` — `loopMessages` calls `receiveMessages`, which handles each datagram on the reader
   goroutine; an order test per package.
3. The core: the submodule `submodules/sing-quic` (`.gitmodules` branch `lx` on `lx`, `lx-1.15` on
   `lx-1.15`), the `replace` block `lx:begin sing-quic-order` in `go.mod`, the `sing-quic` lines
   out of `go.sum`, an lx-ci step with the fork's order tests.
4. The fork branches are pushed before the core branches.
5. Docs: the lists of fork submodules (AGENTS, CONSTITUTION, IMPLEMENTATION_PROMPT, CONTRIBUTING,
   README, task [004](../004-BUILD_CI_RELEASE/SPEC.md), runbook §1, §2a, §3), the HOTFIXES row, the changelog.
