# HISTORY: 198 — TOOLS_ENDPOINT_START

Журнал задачи. Актуальное состояние — в [SPEC.ru.md](SPEC.ru.md).

## 2026-12-21 — находка

При проверке узла `masque-client` командой `sing-box tools fetch -o <tag>`
команда сразу ответила `endpoint is not ready yet`, хотя тот же конфиг под
`sing-box run` работал. Причина апстримная: команды `tools` останавливаются
после pre-start, а туннельные endpoint поднимаются на post-start. Файлы `tools`
в форке совпадают с апстримом. Заведён [issue #102](https://github.com/Leadaxe/sing-box-lx/issues/102).

Команда владельца 2026-12-21: «делай спеку, код опусами, тесты прогоны на плате».

## 2026-12-22 — код и тесты

Линия 1.14:

- В `createPreStartedClient()` одна вставка `// lx: SPEC 198`: после
  `PreStart()` вызывается `Box.StartToolsEndpoint(<-o>)`.
- `Box.StartToolsEndpoint` (`box_lx_tools_endpoint.go`) собирает endpoint из
  `-o` и endpoint из его цепочки `detour` (обход в глубину, зависимости
  первыми; на outbound цепочка обрывается — outbound уже запущены), проводит их
  через стадии post-start и started и ждёт тех, кто умеет сообщить о
  готовности (`adapter.EndpointReadyWaiter`), не дольше `C.TCPTimeout`.
- Стадии идут через `Manager.StartEndpointStage` — тот же scope endpoint
  (SPEC 030), что у полного старта, поэтому закрытие box закрывает их как обычно.
- Почему только эти две стадии: после `PreStart()` у endpoint уже пройдены
  initialize и start (менеджер outbound вызывает `StartEndpoint` на стадии
  start). Не хватает post-start, где WireGuard ставит флаг готовности и
  поднимает пиры с доменом, и started — её полный старт тоже выполняет.
- Тест `TestToolsEndpointStart_LX` в `lx-test/startclose/`: три endpoint
  WireGuard с мёртвым пиром на 127.0.0.1, без сети. До шага все три «not
  ready»; пустой тег, тег outbound и несуществующий тег ничего не меняют; после
  шага с `wg-top` готовы `wg-top` и его `detour` `wg-base`, `wg-other` нет.
  Без исправления (пустая цепочка) тест падает.
- Бинарь с той же сборкой: `tools fetch -o wg` с мёртвым пиром больше не
  отвечает «not ready», а ждёт рукопожатия и заканчивается по таймауту.

Линия 1.15 — перенос того же коммита; в тесте тег сборки `with_wireguard` (на
1.15 нет gVisor) и `option.LegacyListable` для `AllowedIPs`. Плюс
`protocol/masque/tools_ready_lx.go`: `ClientEndpoint.WaitEndpointReady` будит
туннель, уснувший по SPEC 110, как это делает dial, возобновляет `on_demand` и
ждёт `Client.WaitReady`. Тесты в `protocol/masque/tools_ready_lx_test.go` на
сервере в памяти и поддельных часах: сразу после post-start dial получает отказ,
ожидание заканчивается через 400 мс, когда сервер ответил; `on_demand`
возобновляется ожиданием; туннель, который не поднимается, заканчивает ожидание
по сроку вызывающего. Без реализации (сразу `nil`) все три теста падают.

Плата (приёмка 4–6) не гонялась.

## 2026-12-22 — ожидание для остальных туннельных endpoint

По коду обеих линий разобрано, что делает dial сразу после post-start. Сразу
отказывают с `endpoint is not ready yet` клиенты OpenVPN и OpenConnect (обе
линии), IKEv2 и SSTP (1.15): туннель у них поднимается в фоне. Им добавлен
`adapter.EndpointReadyWaiter`, по одному файлу `tools_ready_lx.go` в пакете
протокола; ожидание стоит на `Client.WaitReady` библиотеки. У OpenVPN и
OpenConnect клиент сообщает о готовности раньше, чем endpoint применяет
конфигурацию туннеля, поэтому после клиента ожидание ждёт и её.

WireGuard ждёт рукопожатия под самим dial, серверные endpoint принимают
соединение сразу после старта — им ничего не добавлено. Tailscale без
сохранённого адреса по-прежнему отказывает сразу; код не менялся.

Тесты без сети на поддельных часах: сразу после старта отказ, после ожидания
dial принимается; туннель не поднялся — конец по сроку; клиент закрыт — конец
сразу; на 1.15 `on_demand` возобновляется. У IKEv2 и SSTP вторая сторона —
сервер самой библиотеки в памяти. С реализацией, которая сразу возвращает `nil`,
тесты падают. Живых серверов не было.

## 2026-12-22 — плата

NanoPi, сеть хоста, без TUN, живой WARP; по две сборки на линию — с исправлением
и без него (та же сборка с прежним `cmd_tools.go`).

- 1.15, `masque-client` с `profile: cloudflare`: без исправления
  `endpoint is not ready yet`; с исправлением `tools fetch -o` отдаёт
  `cdn-cgi/trace` с `warp=on` за 1–2 с, три раза из трёх; по IPv6-адресу тоже;
  `tools connect -o` соединяется.
- 1.14, `wireguard` (регистрация WARP): без исправления
  `WireGuard is not ready yet`; с исправлением `warp=on` за 1 с, три раза из трёх.
- Без `-o` и с `-o direct` на обеих линиях `warp=off` и адрес провайдера.

На плате без IPv6 узел WireGuard пишет при этом строку
`failed to send data packets: address family not supported by protocol`; на
результат команды она не влияет.

## 2026-12-22 — endpoint за outbound

Находка инспекции кода. Обход цепочки кончался на первом не-endpoint: команда с
`-o <прокси>`, у которого `detour` ведёт на `wireguard`, и с endpoint за таким прокси
по-прежнему падала с «not ready yet». Стало: обход идёт и через outbound; на группе он
кончается, как и раньше. Тест `TestToolsEndpointStartThroughOutbound_LX`.
