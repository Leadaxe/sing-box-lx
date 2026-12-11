# План

> 🌐 English version: **[PLAN.md](PLAN.md)**.

1. `daemon/instance_stdlogger_lx.go` и две строки `// lx:` в
   `daemon/instance.go`: экземпляр возвращает std-логгер, который подменил.
2. `experimental/libbox/platform_retain_lx.go`: прокси слушателя, копия опций
   tun, отвязанный контекст обмена, отпускание сетевого менеджера и
   пересылающий std-логгер.
3. Строки `// lx:` в местах вызова: `monitor.go`, `service.go`, `dns.go`,
   `command_server.go`, `oom_report.go`, `power_report.go`.
4. Тесты в `experimental/libbox/platform_retain_lx_test.go`, красные без
   исправления; пакет уже идёт в lx-ci под `-race`.
5. Стенд на хосте с профилем эмулятора: сервер команд на каждый старт и один
   сервер, с платформой, которая держит свои объекты, и без неё.
6. То же изменение на `lx-1.15`.
7. Реестр FEATURE 004, Roadmap в `SPECS/README.md`,
   `docs-lx/lx-changelog.md`.
8. Проверка на эмуляторе (пункт приёмки 3) — сессия-владелец эмулятора.

Итог и прогон стенда — в [IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md).
