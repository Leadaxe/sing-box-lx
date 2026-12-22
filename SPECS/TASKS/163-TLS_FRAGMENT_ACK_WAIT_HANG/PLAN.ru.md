# PLAN: 163 — TLS_FRAGMENT_ACK_WAIT_HANG

> 🌐 English version: **[PLAN.md](PLAN.md)**.

1. Красный тест на darwin: пир принимает и не читает, окно приёма забито;
   рукопожатие с дедлайном 1 с не возвращается.
2. `common/tlsfragment/conn_lx.go`: `Close` сначала обрывает ожидание, потом
   закрывает нижнее соединение; `writeAndWaitAckLx` строит контекст из
   контекста конфига, сигнала закрытия и бюджета 10 с на первую запись.
3. Две вставки `// lx: SPEC 163` в `common/tlsfragment/conn.go`: поле и вызов.
   `wait_*.go` не трогать.
4. Тест бюджета внутри пакета (бюджет — переменная, тест её сокращает).
5. Реестр FEATURE 004, Roadmap в `SPECS/README.md`, `docs-lx/lx-changelog.md`.

Зона конфликта при синке: две строки в `common/tlsfragment/conn.go`.
