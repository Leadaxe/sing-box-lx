# TASKS 139 — StartConnectionTest

> 🌐 English version: **[TASKS.md](TASKS.md)**.

Два релиза (SPEC §9). Релиз 1 закрывает #59;
состав релиза 2 определяется по его полевому опыту.

## Релиз 1

### Этап 0 — до кода

- [x] FEATURE 006: вызов в таблицу, правила и границы проверки как чёрный ящик (CONSTITUTION §3.1 в)

### Этап 1 — провод и каркас

- [x] `started_service.proto`: `rpc StartConnectionTest` и сообщения §3.1 SPEC внутри `lx:begin/end lx_command`
- [x] `make -f Makefile.lx lx-proto`; откатить шум protogen и gofumpt в `submodules/wireguard-go`
- [x] `common/lxtrace`: держатель, `Begin`/`End`/`Mark`/`Attr`/`LostRace`/`Routed`, вложенность через ctx, эмит в поток, ловля цикла резолва, потолок 512 стадий, корень по §5.2 SPEC; stub без тега
- [x] Handler + stub: валидация, семафор на 4, таймаут, метаданные источника (`PackageManager` только если есть), отмена
- [x] Через узел: путь [058](../058-GET_URL_VIA_OUTBOUND/SPEC.ru.md) + трасса
- [x] Через роутер: `net.Pipe` → `RouteConnectionEx`, ошибка из `onClose`
- [x] Вставка в `route/route.go`: `lxtrace.Routed` до трекеров (стадия `route` + останов `DEPTH_ROUTE`, TCP и UDP)

- [x] Вставка в `route/conn.go`: `dial` первого хопа вокруг `DialContext` / `DialSerialNetwork` (TCP и UDP) — отдельным коммитом
- [x] HTTP-клиент с `httptrace`: `target_tls`, `first_byte`, `http`
- [x] Корень, итог, `stagesTruncated`; все соединения проверки закрыты по концу (SPEC §5.14); `OnError` только на транспортный сбой (SPEC §3.3)

### Этап 2 — путь до узла

- [x] Вставки: `default.go` (`tcp_connect`, обёртка conn), `detour.go` (`detour`, вложенный `dial`), `resolve.go` (`lookup` + цикл)
- [x] Вставки в `protocol/wireguard/endpoint.go` `DialContext`: `lookup` по правилам, `tcp_connect` внутри туннеля
- [x] DNS: `client_log.go` → стадия `dns`; вставка в `dns/router.go` (сработавшее правило) — отдельным коммитом
- [x] TLS: вставка в `common/tls/client.go` (`tls`)
- [x] Наши пакеты: XHTTP `transport`, `chain`, группы (выбор, слот, `IsProbe` без штрафов, истории, деградации и sticky-привязок)
- [x] `proxy_header` `NO_ACK` по типу узла
- [x] Внешние модули: одна стадия `quic + auth` / `auth` на dial, классификация по ошибке

### Этап 3 — глубина и appDNS

- [x] `app_dns` для A, AAAA, HTTPS с метаданными источника; `DisableCache` от `fresh` передаётся напрямую
- [x] `DEPTH_DNS` (подразумевает `appDNS`), `DEPTH_ROUTE` (через `Routed`), `DEPTH_CONNECT` (конец `dial` первого хопа)
- [x] `network = "udp"` до маршрута
- [x] `connectIP` без выводов по fakeip

### Этап 4 — libbox и CLI

- [x] Запрос с сеттерами, handler, сессия, геттеры, итераторы
- [x] Страж [038](../038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.ru.md) без исключений
- [x] `api connection-test`

### Этап 5 — проверка

- [x] Стенд `lx-test/conntest`: в процессе shadowsocks ×2 + trojan/TLS, тестовый DNS по TCP, цель httptest (серверы AWG/Hysteria2/REALITY/XHTTP из приложения А в процессе не поднимаются — см. IMPLEMENTATION_REPORT)
- [x] Критерии приёмки SPEC 1, 3, 8, 9, 10, 11; критерий 2 без вывода
- [x] `-race` на пакетах `lxtrace`, `daemon`, затронутых пакетах; сборка с тегами и без
- [x] Строки в lx-ci для новых пакетов: lx-ci гоняет тесты только по явному списку
- [x] `gofmt` lx-файлов

### Этап 6 — документы

- [x] FEATURE 006: сверить с тем, что легло
- [x] SPEC §10: число вставок по факту
- [x] IMPLEMENTATION_REPORT.md
- [ ] Ответ в #59 со ссылкой на коммит, закрыть

## Релиз 2

### Этап 7 — переиспользование и fresh на вложенных уровнях

- [x] Атрибуты `app_dns` по полевому прогону (#59): `answer` на каждую запись, `authority` при NXDOMAIN / NODATA, `source` / `cache_age`; `cache_age` на кэшированной стадии `dns` (2 вставки в `dns/client.go`)
- [x] Вставки в `dns/client.go` (`DisableCache` от `lxtrace.Fresh`) и `conn_pool.go` (`created == false` → `REUSED`, `fresh` → новое соединение)
- [x] WG/AWG: `wake`, `wg_handshake`; `reuse=uncontrolled` для внешних модулей
- [x] MASQUE и TrustTunnel `auth`

### Этап 8 — REALITY и fakeip

- [x] Вердикт в `reality_client.go` (`accepted` / `dest_cert` / `invalid_cert`)
- [x] lx-доступ к хранилищу fakeip; вставка счётчика оборотов в `store.go`
- [x] `connectIP` из диапазона fakeip: `route` `FAILED` + выводы

### Этап 9 — выводы

- [x] `findings_lx.go`: все коды §6 SPEC (`ip_rules_not_evaluated` по индексу выбранного правила, без вставки в `matchRule`)
- [x] Юниты на синтетических трассах

### Этап 10 — проверка и документы

- [x] Стенд: добавить Hysteria2 в `lx-test/conntest`
- [x] Критерии приёмки SPEC 2 (вывод), 4, 5, 6, 7
- [x] `-race`, сборки, lx-ci, `gofmt` как в этапе 5
- [x] FEATURE 006, SPEC §10, IMPLEMENTATION_REPORT.md обновлены

### Этап 11 — после rc.3

- [x] Редирект — это ответ: `CheckRedirect` → последний ответ, `location` в `http`; ошибка закрытия маршрутизированного соединения после dial первого хопа — не обрыв пути (поле: 302 давал HTTP 0 без корня)
- [x] DoH / DoH3 при `fresh`: одноразовый клиент, `connection=new`, `pool=detached`
- [x] `wg_handshake`: атрибут `detour`
- [x] Внутренние стадии Hysteria2 / TUIC: не планируются, причины в SPEC §7

### Этап 12 — после lx.24

- [x] Fan DNS-группы: стадия `dns_member` на каждого спрошенного участника (subject = тег), его стадии dial — под ней; участник, закончивший после ответа победителя, — `SKIPPED` с `lost_race=<dns_member победителя>`; внутри `tls` и `dns`, оборванные отменой контекста запроса, — `SKIPPED` с `lost_race` (`Stage.EndRace`) — issue #59 переоткрыт: проигравшие DoT/DoH `tls` были FAILED, поддеревья без подписи
- [x] CI: `dns/transport/group` добавлен в шаг SPEC 139

### Этап 13 — заголовки ответа (2026-11-29)

- [x] `ConnectionTestResult.responseHeaders` / `headersTruncated` по правилам [SPEC 058](../058-GET_URL_VIA_OUTBOUND/SPEC.ru.md) §2.4; не в атрибутах стадий, трассе и логе
- [x] libbox `Headers()` / `HeadersTruncated()`; CLI печатает заголовки под строкой `http:`
- [x] Юнит: 302 — ответ, `Location` среди заголовков, в стадии ничего не утекает; живьём через WARP: `cdn-cgi/trace` 200 с `Server` и `Cf-Ray`, `http://google.com/` 301 с `Location`

### Этап 14 — STUN-тест через роутер (2026-12-01, §3.5)

- [x] SPEC §3.5, критерии 13–16, HISTORY.md; решение владельца: пустой тег `StartSTUNTest` идёт через роутер
- [x] Proto: lx-поля 100–103 в `STUNTestProgress` (`stage`, `routed`, `rootCause`, `stagesTruncated`), перегенерация
- [x] Демон: `started_service_stun_lx.go` (обработчик, трасса-проба, слот теста, отказ как ошибка и первопричина), `packet_pipe_lx.go` (двусторонняя пакетная труба), заглушка; один блок `// lx:` в `StartSTUNTest`
- [x] libbox: `StartSTUNTestWithStages`, `STUNTestStagesHandler`, `STUNTestStagesResult` (проваленный тест приходит в `OnResult` с `Error` и `RootCause`); апстримный `StartSTUNTest` не тронут
- [x] CLI: `sing-box api stun` печатает стадии
- [x] Стадия `group`: лист вложенной группы берётся по сети выбора (критерий 15)
- [x] Своего таймаута нет (страховочный потолок 2 мин); ожидание исхода дайла после провала STUN — не дольше 15 с
- [x] Тесты: критерии 13, 14, 16, busy, упавший первый хоп, труба (`-race`); критерий 15 на уровне группы
- [x] Релизы: `v1.14.6-lx.42-rc.1`, `v1.14.6-lx.42`
- [x] Живьём: роутер владельца через лаунчер (`stun.rtc.yandex.net` ушёл напрямую по правилу, стадии видны); L×Box dev.171 на эмуляторе с rc.1 (путь по правилам совпадает с явным узлом финала, правило уводит STUN в direct, дерево стадий совпадает с маршрутом, `reject` показывает упавшую `route`)
- [ ] Вывод стадий `sing-box api stun` против живого демона

### Этап 15 — тест качества сети через роутер (2026-12-01, §3.6)

- [x] SPEC §3.6, критерии 17–21, HISTORY.md; решения владельца: пустой тег `StartNetworkQualityTest` идёт через роутер, стадий нет
- [x] Утверждение раздела владельцем (2026-12-01); лимит: один тест качества через роутер одновременно
- [x] Разворот ручной группы на пути через `outboundTag` (§4, критерий 22), тест
- [x] Демон: lx-файл (дозвонщик через роутер, все соединения — пробы, слот теста, причина отказа роутера в ошибке соединения), заглушка; один блок `// lx:` в `StartNetworkQualityTest`
- [x] `http3` с пустым тегом — явная ошибка
- [x] Тесты: критерии 17–20 и 22 (`-race`); HTTP/3 с тегом не прогонялся (путь апстримный)
- [x] Замер на NanoPi (критерий 21): скорость в пределах 3,4 %, RPM ниже на 21–38 % (устройство замера), цифры в отчёте и changelog
- [x] Релиз: `v1.14.7-lx.44`
- [ ] Открыто: потолок скорости трубы на канале быстрее 100 Мбит/с; сравнимый RPM через роутер
- [ ] Открыто: HTTP/3 через роутер (труба с обратным давлением вместо отбрасывания)
