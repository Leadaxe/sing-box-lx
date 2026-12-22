# TASKS: 170 — STUN_NAT_TYPE_RTO_CAP

> 🌐 English version: **[TASKS.md](TASKS.md)**.

[SPEC](SPEC.ru.md) · [PLAN](PLAN.ru.md)

- [x] Разбор проверки L×Box сверен с кодом `common/stun/stun.go` (совпадает с `upstream/stable`)
- [x] Подход согласован с владельцем 2026-12-01: потолок 1 с и тёплая задержка, повторы не урезаются
- [x] `common/stun/rto_lx.go`: `maxRTOLx`, `clampRTOLx`
- [x] `common/stun/stun.go`: вставки `// lx: SPEC 170` в `Run` и `detectNATMapping`
- [x] `rto_lx_test.go`: `TestClampRTO_LX`, `TestNATTypeSlowFirstRequest_LX` (красный на апстримном коде: 17,3 с)
- [x] `common/stun` добавлен в шаг тестов `lx-ci` (раньше пакет в CI не тестировался)
- [x] STUN-тесты демона (явный тег и путь через роутер) зелёные с `-race`
- [x] Реестр [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md), строка в дорожной карте
- [x] Релиз `v1.14.6-lx.43`
- [ ] Живой прогон по критерию 3 SPEC: L×Box на эмуляторе на пине `v1.14.6-lx.43`
