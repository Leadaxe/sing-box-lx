# PLAN: 161 — HTTP_CONNECT_OUTAGE_LEAK

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

This is the plan of the 1.14 line. On the 1.15 line the bound is a context in `transport/http`, see [SPEC.md](SPEC.md#implementation).

1. Capture a red integration test on the original outbound and a loopback stand
   with the official lx.33. Use only own processes in a cgroup.
2. In `protocol/http/handshake_lx.go` a wrapper of the underlying dialer sets a watchdog
   on closing the already established connection. The exchange state is passed as a context
   value. Finishing CONNECT removes the watchdog on success and on error, keeps the
   original `CachedConn` and releases the reference to the timer. An atomic transition
   decides whether the client managed to finish CONNECT before the watchdog.
   On expiry return `CONNECT handshake timeout` with `os.ErrDeadlineExceeded`.
3. Two marked places in `protocol/http/outbound.go`: a block before the constructor
   literal that wraps the dialer (the upstream line `Dialer: detour` is not
   edited), and the start of `Client.DialContext` with the watchdog state. The client itself and the dependencies
   do not change. The context of the underlying session gets no new deadline.
4. `protocol/http/handshake_lx_test.go`: the integration test
   `TestLxHTTPConnectOutage`, real TCP sockets and an EOF from the proxy side, and
   `TestLxHTTPConnectWatchdogRace` — proxy responses around the moment of expiry.
   In the test, shorten the timeout temporarily, check the error classification and the `detour`
   context. Add running the package under `-race` to `.github/workflows/lx-ci.yml`.
5. Update the register `SPECS/FEATURES/004-HOTFIXES/FEATURE.md`, the Roadmap in
   `SPECS/README.md`, `docs-lx/lx-changelog.md` and the documents of this task
   (`SPEC.md`, `PLAN.md`, `TASKS.md`, `IMPLEMENTATION_REPORT.md`). This is the full
   list of changed files; dependencies, submodules and the launcher are outside the change.
6. The task number is the next free one in `SPECS/TASKS` at the moment of merging; now 161, it is not reserved in `lx`.
7. In an isolated export of HEAD with pinned gitlinks, run only the new
   test by name, a build without tags with `-checklinkname=0` and the canonical lx build. Compare the original and
   the fixed binary on a stand with a real HTTP proxy and a controlled
   failure. Do not run the full test set/vet.

Conflict zone on sync: `protocol/http/outbound.go` — the block inserted into the
constructor and one replaced line in `DialContext`.
The new files and the documentation are independent of upstream. The version and the release do not change.
Publication: a separate branch in the fork, atomic commits of the new code, upstream seams
and documentation; a draft PR to `Leadaxe/sing-box-lx:lx`. The report and the issue text describe
the defect itself and the reproduction, without personal paths, addresses and original logs.
