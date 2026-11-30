# SPEC: 126 — URLTEST_FAILOVER_DEGRADATION

**Фича:** [007-URLTEST_BALANCE](../../FEATURES/007-URLTEST_BALANCE/FEATURE.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — уход с узла, который отвечает намного медленнее соседей |
| Статус | D (done) для правила в релизах с октября 2026, закрыта владельцем 2026-11-14. **O (open)** — правило снимается: решение владельца 2026-11-30, делается задачей [168](../168-URLTEST_MODE_POLICIES/SPEC.md); до её релиза правило в коде действует ([HISTORY.md](HISTORY.md)) |
| Ветка | `lx` |
| История | [HISTORY.md](HISTORY.md) — правило, пороги, отвергнутые варианты |
| Связано | [116](../116-URLTEST_FAILOVER_MODE/SPEC.md) (удержание узла), [168](../168-URLTEST_MODE_POLICIES/SPEC.md) (политики режимов) |

## Состояние

Ухода с медленного, но живого узла в `urltest` нет. Узел, который отвечает на проверку, считается
живым при любой задержке:

- `fastest` с `tolerance: false` держит узел до отказа ([SPEC 116](../116-URLTEST_FAILOVER_MODE/SPEC.md));
- `failover` идёт по порядку списка, скорость в выборе не участвует
  ([SPEC 168](../168-URLTEST_MODE_POLICIES/SPEC.md));
- кому нужно уходить на более быстрый узел, берёт `fastest` с числовым `tolerance`.

Правило в [алгоритме задачи 168](../168-URLTEST_MODE_POLICIES/ALGORITHM.md) — H4.

## Что удаляется из кода

- `protocol/group/urltest_failover_lx.go` — `failoverDegraded`, `slowerBy`, пороги 2× и 1,5×,
  ветки подтверждающей пробы и медленного узла в плановом прогоне и в выборе;
- `protocol/group/urltest_hooks_lx.go` — поле `failoverSlow`;
- `protocol/group/urltest_degrade_lx_test.go` — тесты правила.

## Критерий приёмки

Удерживаемый узел отвечает в девять раз медленнее соседа — плановый прогон делает одну проверку и
выбор не меняет ([алгоритм 168](../168-URLTEST_MODE_POLICIES/ALGORITHM.md#8-проверка-по-сценариям),
сценарий 21).
