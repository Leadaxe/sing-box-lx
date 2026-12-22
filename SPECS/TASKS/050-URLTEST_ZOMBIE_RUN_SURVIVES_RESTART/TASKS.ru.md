# TASKS: 050 — URLTEST_ZOMBIE_RUN_SURVIVES_RESTART

> 🌐 English version: **[TASKS.md](TASKS.md)**.

## Стенд (первым — красный тест до любого фикса)

- [x] 1. `transport/v2rayxhttp/deadline_test.go`: `hangingTransport` — RoundTrip входит и не возвращается, тело запроса не читается (модель полуживого узла); узлы пользователя не нужны
- [x] 2. Red-тест воспроизвёл баг: `SetWriteDeadline` → `invalid argument`, отмена ctx не освобождает `Write`

## Уровень 1 — дедлайны XHTTP-conn

- [x] 3. `writeDeadline` + `readDeadline` в `conn.go` (`// lx:begin 050 deadline-support`)
- [x] 4. `streamConn`: рабочие `SetDeadline`/`SetWriteDeadline`/`SetReadDeadline`; `Read` ждёт `created` и `readDeadline.dead` одновременно (до привязки reader'а закрывать нечего)
- [x] 5. `splitConn`: то же; reader связан сразу, поэтому истёкший read-дедлайн просто закрывает его
- [x] 6. Таймеры гасятся в `Close()`; `-race` чистый
- [x] 7. `NeedAdditionalReadDeadline` разобран: потребители (`route/route.go:111`, `dns/transport/udp.go:174`, `common/stun`) через `deadline.NeedAdditionalReadDeadline` оборачивают conn в `deadline.NewConn`. Наш read-дедлайн **одноразовый** (рвёт ожидание, не восстанавливает conn для следующего чтения), поэтому флаг оставлен `true` — обёртка нужна, менять значение было бы заявкой на семантику, которой нет

## Уровень 2 — отмена ctx рвёт хендшейк

- [x] 8. `watchDialContext` + сторож в `dialStreamOne`; выход по `conn.created` — сторож не переживает диал
- [x] 9. `protocol/vless/lx_encryption.go`: `wrapEncryption(ctx, conn)` ставит **write-**дедлайн ctx на время `Handshake` и снимает после (см. R1 ниже — сначала было `SetDeadline`, это оказалось регрессией)
- [x] 10. `protocol/vless/outbound.go`: **два** вызова (строки 190 и 237, не один), метка в lx-файле
- [x] 11. Тест `TestStreamOneDialCancelUnblocksWrite`: отмена диал-контекста освобождает висящий `Write`

**Решение по `dialStreamUp`:** сторож НЕ ставится. Его download-body уже открыт к моменту возврата (сервер ответил), а upload-`RoundTrip` живёт всё время соединения — сторож, привязанный к нему, рвал бы живые потоки (нарушение R4). Висящий upload там покрывается write-дедлайном.

## Уровень 3 — `Close()` отменяет прогон

- [x] 12. `URLTestGroup`: поле `cancel`, child-ctx в `NewURLTestGroup`, `g.cancel()` в `Close()` **до** раннего возврата по `ticker == nil`
- [x] 13. `testNodes`: `testCtx` от `batchCtx` вместо `g.ctx` — теперь и отмена группы, и контекст вызывающего доходят до задач
- [x] 14. Регрессия `protocol/group/urltest_cancel_lx_test.go`: 3 теста. `WaitGroup` в `Close` не понадобилась — отмены достаточно

## Верификация

- [x] 15. Green на стенде: все 4 теста XHTTP + 3 теста группы проходят
- [x] 16. `go build ./...` чистый; `go test -race` по `transport/v2rayxhttp`, `protocol/group`, `protocol/vless` — ok
- [x] 17. `gofmt -l` по всем затронутым файлам — пусто
- [x] 18. **Red/green проверен откатом**: со снятым `g.cancel()` тесты падают с «run survived Close() — this is the zombie that outlives box shutdown»; фикс возвращён
- [x] 19. R4 закрыт тестом `TestStreamOneCancelAfterStreamUpKeepsConnAlive`: отмена ctx после подъёма потока живое соединение не рвёт
- [x] 20. **Критерий №3 закрыт локально** — `lx-test/zombie`: полный `box.New` → `Start` → `Close` с реальным узлом `vless + xhttp(stream-one) + encryption` на молчащий listener, два цикла Stop → Start. Red/green на живом ядре: без фикса «cycle 1: 2 test goroutine(s) survived box.Close», с фиксом 0 сразу
- [x] 21. Device-верификация на полевой подписке — не проводилась, снята владельцем 2026-09-24 (эмулятор для этого не нужен — механизм воспроизведён в ядре; остаётся подтверждение на конфиге инцидента)

**Ловушка стенда (стоила первого ложно-зелёного):** нельзя отменять родительский ctx после `box.Close()`. На устройстве Stop → Start — это `Close()` плюс новый box, а процессный контекст живёт дальше; отмена родителя убирает горутины по пути, которого девайс не проходит, и стенд проходит **против** бага. Проверено: с откаченным фиксом вариант с `cancel()` даёт зелёный, вариант без него — красный.

- [~] 22. Регрессия на реальных XHTTP-узлах. Из бэкапа LxBox (14 подписок, 4273 vless-URI) извлечён 141 уникальный XHTTP-узел — 118 REALITY (`auto`→stream-one), 22 `packet-up`, 9 `stream-up`, 2 явных `stream-one`, 1 с mlkem-encryption; после отсева битых ключей 137 в конфиге, `check` проходит. A/B-бинари (с фиксом / с откаченным) собраны и прогнаны через Clash API. **Замер не состоялся не по вине фикса:** все 137 узлов отвечают на TCP, но URL-тест не проходит ни на одном — REALITY-узлы дают `tls: internal error` (подписка от 2026-08-02, ключи протухли), 0/137 живых на **обоих** бинарях одинаково. То есть A/B-разницы нет, но и положительного сигнала нет. Остаток: прогон на свежей подписке с живыми узлами
- [x] 23. Строка в реестр `SPECS/FEATURES/004-HOTFIXES/FEATURE.md` + разбор записи + перекрёстные ссылки из фич 002/007/012
- [x] 24. Релиз-rc: `v1.14.0-lx.20-rc.4` — секция `docs-lx/lx-changelog.md` + пользовательские ноты `docs-lx/releases/v1.14.0-lx.20-rc.4.md`; ветка запушена до тега

**Дрейф upstream на момент среза:** 235 коммитов (merge-base `c9e81856e` против tip `d1e283be4`). Мерж **сознательно отложен** — пробный прогон дал 65 конфликтных файлов (`go.mod`, `.gitmodules`, три подмодуля `clients/*`, пять генерённых `*.pb.go`, плюс почти все наши SPEC-зоны: 014/015/017/018/019/020/030/037/041/046/047). Это отдельная задача уровня [SPEC 005](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.ru.md), а не правка перед тегом.

С 050 их работа **не конфликтует** — проверено через merge-base (не через `git diff HEAD upstream`, который показывает нашу дельту наоборот): `transport/v2rayxhttp/conn.go` — 0 коммитов upstream, `protocol/vless/outbound.go` и `lx_encryption.go` — 0, `protocol/group/urltest.go` — 4, но все про другое (`InterfaceUpdated`, переименование `NewConnectionEx`→`NewConnection`) и все уже влиты. `URLTestGroup.Close`, `testNodes`, `batch`, `g.ctx` upstream не трогал. Отдельно сверены два коммита с подозрительными названиями — `eaa738d08 Fix inconsistent URLTest results` (5 строк в `adapter/outbound.go`) и `90bc53e64 daemon: Improve URLTest` (правит `daemon`): оба про другое, апстримный `Close()` по-прежнему не отменяет прогон. Страховочная ветка перед пробным мержем — `backup-pre-merge-235`.

## R1 — регрессия, найденная адверсариальным аудитом фикса (исправлена)

**Симптом:** соединение, выглядящее живым, падает на первом чтении.

**Механизм.** Дедлайны XHTTP-conn **одноразовые**: истёкший read-дедлайн закрывает
поздно связанный download-body (`readDeadline.expired` выставляется один раз,
`dead` закрыт навсегда), а `set(time.Time{})` только гасит таймер — вернуть тело
он не может. `wrapEncryption` при этом звал `conn.SetDeadline`, который взводит
**оба** направления. Итог: хендшейк, перевалив за дедлайн диала, но всё же
завершившись, отдавал наверх conn с уже мёртвой download-стороной.

**Почему это важно, а не теория:** дедлайн диала несёт urltest (`C.TCPTimeout`),
а `Handshake` по своей природе долгий — фрагментированный паддинг со `sleep`
между фрагментами. Обычный проксируемый трафик не пострадал бы (там дедлайна на
диале нет), но узлы помечались бы мёртвыми на ровном месте.

**Фикс:** сузить до `SetWriteDeadline`. Зависание, ради которого всё делалось, —
это блокировка **записи** в непрочитанное тело; read-дедлайн не давал ничего и
нёс весь риск. Остаточное поведение при перевалившем хендшейке корректное:
`i/o timeout` — обычная ошибка таймаута, узел считается мёртвым по делу.

**Страж:** `protocol/vless/lx_encryption_deadline_test.go` — проверяет сам
`wrapEncryption` (что тронут write и НЕ тронут read/both). Первая версия теста
проверяла свойство conn, а не вызов, и регрессию **не ловила** — проверено
возвратом `SetDeadline`: тест оставался зелёным. Настоящий стражевой тест на
регрессивном коде падает.

**Примечание к прогону:** `go test ./...` роняет `transport/wireguard` с «gVisor is not included in this build» — падение предсуществующее (воспроизводится на дереве без правок 050), лечится `-tags with_gvisor`, с которым пакет зелёный.
