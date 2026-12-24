# HISTORY: 173 — AUTO_REDIRECT_RP_FILTER_RESTORE

Как пришли к текущему решению. Текущее состояние — в [SPEC.ru.md](SPEC.ru.md).

## 2026-12-22 — след аварийной остановки появляется в журнале (только 1.14)

Сверка справочников с кодом. Было: строка `rp_filter is already 0 everywhere, nothing to restore on stop` (п. 5 контракта) в работающем ядре не появлялась. TUN поднимается раньше auto-redirect, и sing-tun сам пишет ему `rp_filter=2`; `saveRPFilter` запоминал этот ключ, поэтому условие «ничего не запомнено» не выполнялось, а в журнал шла строка `setting rp_filter to 0 (was: tun0=2)`.

Стало: `saveRPFilter` собственный TUN пропускает. На линии 1.15 дефекта нет: там апстрим пишет TUN'у `2`, только если действующее значение — `1`, и при нулях везде ключ TUN тоже `0`.

Тест: `TestRPFilterLogOwnTun` в `redirect_rpfilter_linux_test.go` форка sing-tun. Собран для Linux, на Linux при правке не запускался.
