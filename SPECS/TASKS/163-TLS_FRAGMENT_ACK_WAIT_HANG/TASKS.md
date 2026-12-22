# TASKS: 163 — TLS_FRAGMENT_ACK_WAIT_HANG

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] Reproduce the hang with a test on darwin (red before the fix).
- [x] `Close` breaks the ACK wait before closing the socket.
- [x] A 10 s budget for the wait in the first write.
- [x] Tests under `-race`, vet for linux/windows/darwin, a build with `LX_TAGS`.
- [x] The FEATURE 004 register, Roadmap, changelog.
- [ ] A Linux stand with a filter that cuts packets with data.
