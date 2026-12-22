# PLAN: 163 — TLS_FRAGMENT_ACK_WAIT_HANG

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

1. A red test on darwin: the peer accepts and does not read, the receive window is full;
   a handshake with a 1 s deadline does not return.
2. `common/tlsfragment/conn_lx.go`: `Close` first breaks the wait, then
   closes the underlying connection; `writeAndWaitAckLx` builds a context from the
   config context, the close signal and a 10 s budget for the first write.
3. Two `// lx: SPEC 163` insertions in `common/tlsfragment/conn.go`: a field and a call.
   Do not touch `wait_*.go`.
4. A budget test inside the package (the budget is a variable, the test shortens it).
5. The FEATURE 004 register, the Roadmap in `SPECS/README.md`, `docs-lx/lx-changelog.md`.

Conflict zone on sync: two lines in `common/tlsfragment/conn.go`.
