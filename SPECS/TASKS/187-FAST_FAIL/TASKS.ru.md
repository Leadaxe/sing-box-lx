# Задачи

> 🌐 English version: **[TASKS.md](TASKS.md)**.

- [x] Стенд NanoPi 2026-12-19: «соединено, потом обрыв» за `sniff` на любом стеке; `reject` выше
      `sniff` даёт отказ за 3–4 мс.
- [x] Объём от владельца (2026-12-19).
- [x] ALGORITHM.md, SPEC.md, PLAN.md, FEATURE 023 — черновики.
- [x] Владелец утверждает алгоритм, включая открытые места ALGORITHM §8 (2026-12-19).
- [x] `option/lx_fast_fail.go`: формы, ошибки, перекрёстная проверка, каноническая форма; тесты.
- [x] `route/fast_fail_lx.go`: суждение, раскрытие групп, продолжение, строка лога.
- [x] Признаки выходов: `wireguard` (и геттер `allowed_ips` в транспорте), клиент `openvpn`,
      `openconnect`.
- [x] Правки `// lx: SPEC 187`: `route/route.go` (3 блока, 3 строки), `option/rule_action.go`,
      `option/rule.go`, `route/rule/rule_action.go`, `route/router.go` — отдельными коммитами.
- [x] Тесты раннего прохода S1–S20 с номерами правил в именах (S9 — через пустую первую
      датаграмму, тот же выход, что у QUIC-приветствия в двух пакетах); красные со снятыми вместе,
      а не по одной, вставками в `route/route.go`.
- [x] Счётчики [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.ru.md) под fast-fail (H1–H4).
- [ ] Бенчмарк `PreMatch` с fast-fail и без; решение по правке `route/router.go`.
- [x] `go vet`, `gofmt`, пакеты зелёные с `LX_TAGS` и без тегов; тесты openvpn и openconnect
      добавлены в lx-ci.
- [ ] Стенд NanoPi по матрице 2026-12-19, предупредив владельца.
- [ ] L×Box на эмуляторе Android, стек `system`: TCP и ICMP для UDP.
- [x] `docs-lx/lx-config.md` / `.ru.md`, строка changelog, статус FEATURE, Roadmap,
      индекс фич.

Линия 1.15 (`auto` и `ipv6_probe`, ALGORITHM §10, PLAN §7):

- [x] Решения владельца по форме, `auto` и пробе (2026-12-21 — 2026-12-22).
- [x] ALGORITHM §10, SPEC, PLAN §7, FEATURE 023 — черновики.
- [x] Владелец утверждает ALGORITHM §10 целиком, включая решения AI PM по Q1–Q7 (2026-12-22).
- [x] `option/lx_fast_fail.go` на `lx-1.15`: форма K1–K9; тесты.
- [x] Признаки `auto`: `network`, `direct` по интерфейсу, `socks` 4/4a, маршруты `tailscale`.
- [x] Проба: пометка, TLS-рукопожатие, `ttl`, сброс, строки лога; повод по первым байтам.
- [x] Тесты S23–S40, кроме живого случая S29, с номерами правил в именах; списки lx-ci.
- [ ] Стенд: узел без IPv6 и путь, режущий большие IPv6-пакеты, предупредив владельца.
- [x] `docs-lx/lx-config.md` / `.ru.md`, строка changelog, FEATURE 023.
- [ ] Генераторы L×Box.
