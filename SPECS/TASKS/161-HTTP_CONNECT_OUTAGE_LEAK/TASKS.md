# TASKS: 161 — HTTP_CONNECT_OUTAGE_LEAK

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] Reproduce the absence of a leak on an immediate 503 and the leak on a silent CONNECT.
- [x] Add one regression integration test and confirm the red result.
- [x] Limit only CONNECT, keeping the context of the underlying session and the response buffer.
- [x] Confirm the green result of the test, the build and the repeated stand.
- [x] Update the register, Roadmap, changelog and IMPLEMENTATION_REPORT.

- [x] Return an unambiguous timeout error, distinguishable from cancellation and 503.
- [x] Shorten the regression test and add the HTTP package to lx-ci.
- [x] Move the task to 158 after merging #78, then to 161: numbers 158–160 are taken in `lx`.
- [x] Check on a real HTTP proxy with a controlled failure.
- [x] A test for the watchdog race with a successful response; an insertion into the constructor without editing the upstream line.

There is no data from the original user incident's installation; the task does not
claim that 503 lines by themselves cause the leak.
