# План

> 🌐 English version: **[PLAN.md](PLAN.md)**.

Логика — в [ALGORITHM.ru.md](ALGORITHM.ru.md); код пишется по её правилам.

1. `route/conn_halfclose_idle_lx.go`: наблюдатель `lxHalfCloseConn` (обёртка-счётчик,
   состояние, таймер), `lxHalfCloseWatch`, `(*ConnectionManager).lxHalfCloseArm`.
   Срок — переменная пакета `lxHalfCloseIdleTimeout`: тесты его укорачивают, а смена
   числа — правка одной строки.
2. Две строки `// lx: SPEC 186` в `route/conn.go`: обёртка `remoteConn` перед запуском
   копировщиков в `NewConnection`, взвод в конце чистой ветки `finishConnectionCopy`.
3. Тесты правил с номером в имени и бенч копирования —
   `route/conn_halfclose_idle_lx_test.go`; `./route/` уже есть в lx-ci на обеих
   ступенях (с тегами и без).
4. Сборка linux/arm64 для стенда NanoPi (`.work/halfclose/rerun.sh`): в вариантах
   `hold` и `deadafter` после срока не должно остаться висящих копировщиков.
5. Реестр фичи 004, Roadmap в `SPECS/README.md`, индекс фич, `docs-lx/lx-changelog.md`.

`conn_halfclose_lx.go` ([SPEC 138](../019-URLTEST/HISTORY.md#task-138)), sing, sing-tun и UDP не трогаются.

Зона конфликтов при синке: две строки в `route/conn.go`. На линии 1.15 первая
встаёт после ветки `spliceConnection`, в то же текстовое место.
