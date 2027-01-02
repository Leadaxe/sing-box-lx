# TASKS: 162 — HTTP_FORWARD_CLIENT_GONE

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

Preparation (2026-11-25):

- [x] Analyze the defect on 1.14 and 1.15, the affected paths.
- [x] Compare the options for 1.14 (watchdog, a `sing` fork) — [HISTORY.md](HISTORY.md).
- [x] Owner's decision: do not fix on 1.14, on 1.15 — in `transport/http`.
- [x] The algorithm and placement were checked on Fable.

Implementation (after the move to 1.15, branch `lx-1.15`):

- [x] Check the line numbers of `forward.go`, `server_h2.go` against the current `upstream/testing` (`3e6a65787`).
- [x] The test "GET to a silent node" — red without the watchdog, green with it.
- [x] `transport/http/forward_watch_lx.go` and the `// lx: SPEC 162` insertions.
- [x] Tests under `-race`: the client leaving, keep-alive, pipelining, a connection without deadlines; the package in lx-ci. Not written: POST 1 MB, Upgrade to 101, a client over TLS.
- [ ] Decide with the owner: a hard break of the pipe in HTTP/2 / HTTP/3 as well.
- [ ] A loopback stand: `mixed` + `direct` + a silent server.
- [x] A build with `LX_TAGS` and without tags.
- [x] The HOTFIXES register, Roadmap, changelog.
- [ ] IMPLEMENTATION_REPORT.
- [ ] A reply in issue #84 with a link to the commit.
