# Plan

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

1. `daemon/instance_stdlogger_lx.go` and two `// lx:` lines in
   `daemon/instance.go`: the instance restores the std logger it replaced.
2. `experimental/libbox/platform_retain_lx.go`: the listener proxy, the tun
   options copy, the detached exchange context, the release of the network
   manager and the forwarding std logger.
3. `// lx:` lines at the call sites: `monitor.go`, `service.go`, `dns.go`,
   `command_server.go`, `oom_report.go`, `power_report.go`.
4. Tests in `experimental/libbox/platform_retain_lx_test.go`, red without the
   fix; the package already runs in lx-ci under `-race`.
5. Host stand with the emulator's profile: a command server per start and a
   single server, with and without a platform that keeps its objects.
6. The same change on `lx-1.15`.
7. The register of FEATURE 004, the Roadmap in `SPECS/README.md`,
   `docs-lx/lx-changelog.md`.
8. The emulator check (acceptance item 3) — the emulator owner session.

The result and the stand run are in [IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md).
