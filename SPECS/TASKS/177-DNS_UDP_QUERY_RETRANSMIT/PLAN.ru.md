# План

> 🌐 English version: **[PLAN.md](PLAN.md)**.

Логика — в [ALGORITHM.md](ALGORITHM.ru.md); код пишется по его правилам.

1. `dns/transport/udp_retransmit_lx.go`: обёртка `exchangeAsyncLx` вокруг
   одного обмена мультиплексора и синхронная `exchangeLx` поверх неё. Интервал
   и потолок — переменные пакета, чтобы тесты их сокращали.
2. Две вставки `// lx: SPEC 177` в `dns/transport/udp.go`: `Exchange` и
   `ExchangeAsync` зовут обёртку вместо `t.multiplexer`.
3. Тесты в `dns/transport/udp_first_pair_lx_test.go` (стражи пары и потерянная
   датаграмма) и тесты правил R1–R8 и трассы T9 с номером в имени —
   `udp_retransmit_lx_test.go`; R8 в `udp_retransmit_fresh_lx_test.go` под
   тегом `with_lx_command`.
4. Прогон на NanoPi по стенду [синка v1.14.8 + 5, §10](../051-UPSTREAM_MERGES/HISTORY.md#sync-177)
   с `udp 1.1.1.1` — пункт 5 приёмки.
5. Реестр FEATURE 004, Roadmap в `SPECS/README.md`, `docs-lx/lx-changelog.md`;
   ссылка на эту задачу из единой спеки синков уже стоит
   ([SPEC 051](../051-UPSTREAM_MERGES/SPEC.ru.md)).

`multiplexer.go`, `conn_pool.go` и `dns/client.go` не трогаются.

Зона конфликта при синке: две строки в `dns/transport/udp.go`.

Итог и прогон на стенде — в [IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md).
