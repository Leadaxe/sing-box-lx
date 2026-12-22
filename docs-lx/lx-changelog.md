# lx changelog

Changes in the `sing-box-lx` fork (the `lx` features layered on top of upstream
sing-box). Upstream's own changes are in [its releases](https://github.com/SagerNet/sing-box/releases); this file
tracks only the fork. Versions are tagged `vX.Y.Z-lx.N`; releases are built by
`lx-release.yml`. Tags carrying an `-rc.N` / `-alpha.N` / `-beta.N` suffix publish
as GitHub **pre-releases** and never become "Latest".

This file is the **engineering log** (SPEC links, implementation detail, one section
per tag). The user-facing release page body comes from `docs-lx/releases/v<version>.md`
when that file exists (bilingual, LxBox format — see `docs-lx/releases/TEMPLATE.md`;
required for stable tags); this changelog section is the fallback used for pre-releases.

Unlike the rest of `docs-lx/`, this file has no `.ru.md` twin, and its entries are written
in Russian: `lx-release.yml` takes the pre-release body from this path. The notes in
[`releases/`](releases/) are bilingual.

В отличие от остального `docs-lx/`, у этого файла нет пары `.ru.md`, а записи ведутся
по-русски: `lx-release.yml` берёт тело пререлиза из этого файла. Заметки в
[`releases/`](releases/) двуязычные.

#### Не выпущено

- ✨ **Состояние узла WARP по MASQUE — `GetMasqueStatus(tag)`** ([состояние туннеля MASQUE](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/203-MASQUE_STATUS/SPEC.ru.md), решение владельца 2026-12-23). Для узлов `masque-client`.
  - Было: приложение видело, что проверка узла не прошла, а причину приходилось искать в логе.
  - Стало: один вызов отвечает, поднят ли туннель (`connecting`, `up`, `down`, `asleep`), по какой версии HTTP (`h3`, `h2`), с какого времени, какой была последняя ошибка и когда. Причина, по которой HTTP/3 уступил HTTP/2, лежит отдельно: `http3Error`.
  - Вызов не открывает и не будит туннель. Счётчиков трафика в ответе нет.
  - Тот же вызов есть в libbox и в командной строке: `sing-box api masque [тег]`.
- 🐛 **Автогруппа больше не оставляет WARP без замера на 5 минут после старта и смены сети** ([повторная проверка узла, который не готов](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/019-URLTEST/ALGORITHM.ru.md#47-член-который-не-готов), решение владельца 2026-12-22). Задевало `urltest` во всех режимах с узлами `masque-client`, `openvpn`, `openconnect`, `sstp`, `ikev2` без `on_demand` и с узлами за `detour` на них.
  - Было: группа на старте ядра и при смене сети сразу проверяла все узлы; узел-туннель, который в эти доли секунды ещё поднимался, отвечал отказом и оставался без замера до следующей плановой проверки (по умолчанию 5 минут). Самый быстрый WARP проигрывал другому узлу, группа из одних WARP стояла на первом по списку.
  - Стало: проверка никого не ждёт, а такой узел, и только он, проверяется повторно через 5, 15 и 30 секунд. Первый ответ отменяет остальные повторы, и выбор пересматривается по правилам режима: `fastest` переходит при выигрыше больше `tolerance`, `failover` возвращается на узел выше в списке, `balancer` отдаёт только пустой или мёртвый слот. Числа — константы, ключа в конфиге нет.
  - Удержание (`fastest` с `tolerance: false`) и `balancer` на поднявшийся узел не возвращаются, пока жива замена, как и раньше.
  - У кого включён `interrupt_exist_connections`: при смене сети группа уходит с узла-туннеля и возвращается на него с разницей около 5 секунд, соединения рвутся оба раза; раньше возврат был через 5 минут.
- 🐛 **Долгая проверка одной группы больше не стирает свежий замер узла, сделанный другой группой** ([запись новее отказа не стирается](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/019-URLTEST/ALGORITHM.ru.md#10-предложено-при-составлении), П23). Задевало узел, который входит в две группы `urltest`.
  - Было: узел не ответил в начале долгой проверки одной группы, другая группа позже померила его удачно, а первая в конце своей проверки стирала этот замер; вторая группа оставалась на узле без замера до своей следующей проверки.
  - Стало: в конце проверки стирается только замер старше собственного отказа.

#### v1.15.0-lx.1-rc.9

Девятый пререлиз линии 1.15 с ветки `lx-1.15`, без синка с апстримом (база прежняя — `v1.15.0-beta.4`).

- 🐛 **Узел WARP через WireGuard больше не зависает вместе с остановкой ядра после смены сети** ([отказ WARP сессии WireGuard после смены адреса](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/195-WG_WARP_SESSION_REFUSAL/SPEC.ru.md)). Ошибка есть в `v1.14.10-lx.59` и `v1.15.0-lx.1-rc.8`, её принесла правка про быстрый ответ WARP после возврата на Wi-Fi.
  - Было: сразу после смены сети WARP отказывал старой сессии, пока ядро ещё меняло сокет узла, и узел больше не восстанавливался. Остановка и перезапуск ядра зависали вместе с ним. Чаще это задевает узел, сервер которого задан доменным именем: в этот момент ядро ждёт ответа на DNS-запрос.
  - Стало: смена сети и отказ WARP друг друга не ждут, узел продолжает работать, ядро останавливается. Быстрый ответ после смены сети сохранён.
  - На `v1.14.10-lx.59` и `v1.15.0-lx.1-rc.8` зависший узел возвращает только перезапуск процесса ядра.
- ⚠️ **Outbound `masque` удалён, WARP по MASQUE — только endpoint `masque-client`** ([MASQUE на апстримном транспорте](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md), решение владельца 2026-12-21). Конфиг с `"type": "masque"` в `outbounds` больше не загружается: `unknown outbound type: masque`. Старую запись ядро не переводит: узел переписывается вручную или генератором как `masque-client` в `endpoints` с `profile: cloudflare`, `private_key`, `public_key` и `address` — [таблица перехода](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/docs-lx/protocols-transports.ru.md#310-переход-с-outboundа-masque). Вместе с узлом ушли его ключи `vhttp`, `ip`, `ipv6`, `uri`, `network_list`, узловой `idle_timeout` и `profile: standard`; версию HTTP задаёт апстримный `version`, срок сна — один ключ `lx.masque.idle_timeout` на все `masque-client`.
  - Туннель `masque-client` идёт за выбором группы в `detour`: после смены узла в `selector` он поднимается через новый узел примерно за секунду, по HTTP/2 и по HTTP/3 (тест `TestMASQUEFollowsDetourGroup`).
- 📝 **Документация MASQUE переписана под `masque-client`**: раздел README, [справочник ключей](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/docs-lx/protocols-transports.ru.md#3-masque-connect-ip--warp), [раздел конфига](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/docs-lx/lx-config.ru.md#4-masque--cloudflare-warp), [как устроен MASQUE](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/docs-lx/masque-explained.ru.md), описание фичи. Уточнено, зачем нужен тег `with_quic`: с ним собирается HTTP/3, во всех поставляемых сборках он есть. В своей сборке без тега `masque-client` идёт по HTTP/2, а с `version: 3` конфиг не стартует.
- 🐛 **Команды `sing-box tools` работают через туннельный endpoint в `-o`** ([issue #102](https://github.com/Leadaxe/sing-box-lx/issues/102), хотфикс апстрима — реестр [HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/FEATURES/004-HOTFIXES/FEATURE.ru.md), [команды `tools` через туннельный endpoint](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/198-TOOLS_ENDPOINT_START/SPEC.ru.md)). `tools fetch`, `connect` и остальные команды с `-o <тег endpoint>` сразу падали с `endpoint is not ready yet`: команда поднимала ядро не до конца, а туннель включается на последней стадии старта. Теперь команда сама поднимает endpoint из `-o` (и те, через которые он идёт по `detour`) и ждёт готовности туннеля не дольше 15 секунд; остальное из конфига не запускается. Ожидание есть у `masque-client`, `wireguard`, `openvpn-client`, `openconnect`, `ikev2-client` и `sstp-client`. Outbound в `-o` и запуск без `-o` работают как раньше.
  - На плате с живым WARP: `tools fetch -o <masque-client>` отдаёт страницу через туннель за 1–2 с, три раза из трёх, в том числе по IPv6. OpenVPN, OpenConnect, IKEv2 и SSTP проверены тестами без сети, с живым сервером не проверялись.
  - `tailscale` без сохранённого входа по-прежнему отказывает сразу: ему нужен интерактивный вход.
- 🐛 **Узел `socks` версии 4 и 4a больше не числится несущим UDP** ([issue #98](https://github.com/Leadaxe/sing-box-lx/issues/98), хотфикс апстрима — реестр [HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/FEATURES/004-HOTFIXES/FEATURE.ru.md), [outbound SOCKS4 и UDP](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/200-SOCKS4_UDP_NETWORK/SPEC.ru.md); нашёл и предложил правку Grey0808). В SOCKS4 нет команды для UDP, но узел сообщал ядру TCP и UDP: UDP, направленный на него правилом, падал при каждом соединении с `socks4: udp unsupported`, группа `urltest` могла выбрать его под UDP при живых соседях, а Clash API показывал `"udp": true`. Теперь узел версии 4 — только TCP; узел 4a несёт UDP только с `udp_over_tcp`. UDP на такой узел получает отказ сразу: `UDP is not supported by outbound: <tag>`.
  - С версией 4 не помогает и `udp_over_tcp`: он обращается к серверу по доменному имени, а SOCKS4 передаёт только IPv4-адреса. Такой узел и раньше не нёс UDP (`lookup sp.v2.udp-over-tcp.arpa: no such host`), теперь он это и сообщает.
  - ⚠️ Конфиг с `network: "udp"` на узле версии 4 или на узле 4a без `udp_over_tcp` раньше запускался, не неся ни пакета, и перестаёт запускаться: `socks4 does not support UDP` или `socks4a does not support UDP; enable udp_over_tcp or use version 5`.
  - Версия 5 и пустая версия не затронуты. Проверено юнит-тестами и стендом на loopback с живым SOCKS4-сервером на обеих линиях; сервером был sing-box.
- 🐛 **`masque-client` с `mtu` больше 1408 не теряет крупные пакеты по HTTP/3** ([issue #100](https://github.com/Leadaxe/sing-box-lx/issues/100), [предел MTU по HTTP/3](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/196-MASQUE_H3_MTU_LIMIT/SPEC.ru.md)). По HTTP/3 внутренний пакет больше 1408 байт в туннель не помещается: он едет в одной датаграмме QUIC, а её не режут. С `mtu: 1440` TCP самого устройства подстраивался, а крупные UDP-датаграммы и пакеты других устройств сети пропадали молча. Теперь MTU туннеля по HTTP/3 не больше 1408, а по HTTP/2 остаётся `mtu` из конфига. При каждом открытии по HTTP/3 с большим `mtu` в журнале строка WARN: `mtu 1440 exceeds the HTTP/3 limit, using 1408`. Узлы поверх `masque-client` (WireGuard, Hysteria 2, TUIC и другие, через `detour`, группу или цепочку) тоже получают размер пакета не больше чем под 1408, если HTTP/3 не выключен через `version: 2`; раньше он считался от `mtu` из конфига, и крупные пакеты таких узлов в туннель не влезали. С `mtu` не больше 1408 ничего не меняется.
- ⚠️ **WARP на `masque-client` без ключа `mtu` работает с `mtu` 1300 вместо 1280** ([IPv6 через WARP: только целые пакеты](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/196-MASQUE_H3_MTU_LIMIT/SPEC.ru.md#ipv6-через-warp-только-целые-пакеты), решение владельца 2026-12-22). WARP теряет пакеты IPv6, разделённые на части, а первый пакет QUIC у Chrome по IPv6 — 1298 байт: с `mtu` 1280 такое соединение не поднималось, работал только TCP. На плате с живым WARP соединение QUIC с таким первым пакетом поднимается 12 раз из 12, с 1280 — ни разу. Меняются узлы с `profile: cloudflare`, в которых `mtu` не задан, по HTTP/3 и по HTTP/2; узлы поверх них (WireGuard, Hysteria 2, TUIC и другие) получают размер пакета от 1300. Узел с явным `mtu`, в том числе 1280, и узел без профиля (свой сервер, умолчание 1280) работают как раньше. На узких путях, от 1280 до 1500 байт, закачки с 1300 проходят там же, где и с 1280. Кого заденет: сети, которые теряют части внешних пакетов туннеля. На пути уже 1379 байт (1399, если сервер IPv6) узел с 1300 там переходит на HTTP/2 и поднимается около 7 с вместо 2; с 1280 так же бывает на пути уже 1359 (1379). Вернуть прежнее — `"mtu": 1280` в узле.
- 🐛 **Страницы и загрузки по IPv6 через WARP больше не виснут на узком пути по HTTP/3** ([issue #101](https://github.com/Leadaxe/sing-box-lx/issues/101), [закачки по IPv6 через WARP на узком пути](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/197-MASQUE_PATH_PROBE/SPEC.ru.md), решение владельца 2026-12-22). За другим VPN, на части мобильных и PPPoE-линий узел был подключён, DNS и мелкие запросы шли, а страницы и загрузки с серверов IPv6 висели; помогало только `version: 2` вручную. На пути уже 1361 байта (1381, если сервер WARP по IPv6) WARP сам выбрасывает крупные пакеты TCP по IPv6, при любом `mtu` узла. Теперь `masque-client` просит у серверов пакеты поменьше (MSS 1087 в SYN по IPv6), пока не узнает, что путь несёт полные, и остаётся на HTTP/3. На живом WARP закачки по IPv6 с таким размером проходят на путях 1280, 1340 и 1360, где с прежним висели все.
  - Узнаёт он это сам, по размеру пакетов, которыми WARP измеряет путь: на обычном пути в 1500 байт они приходят примерно через секунду после открытия туннеля. Дальше новые соединения идут с полным размером, в журнале одна строка DEBUG: `path carries full-size packets, new TCP connections over IPv6 use them`. Ключа в конфиге нет.
  - Кого заденет: соединения TCP по IPv6, открытые в первую секунду туннеля, до своего конца получают примерно на 12% больше пакетов; закачка 10 МБ с малым размером шла примерно на 13% дольше. И узлы WARP с `"udp_fragment": false`: туннель у них работает, но скорость может быть ниже, потому что ядро принимает и отправляет пакеты по одному, а не пачками. Без этого ключа и с `true` ничего не меняется.
  - Меняются только узлы WARP (`profile: cloudflare` или `protocol: cf-connect-ip`) по HTTP/3. IPv4, HTTP/2 и свои серверы работают как раньше. UDP и QUIC внутри туннеля меньше не становятся: если на узком пути нужны они, поставьте `version: 2`.
- ✨ **Новый ключ `lx.masque.receive_queue`: закачки через WARP по HTTP/3 быстрее** ([очередь приёма](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md#14-очередь-приёма-http3-lxmasquereceive_queue), решение владельца 2026-12-22). **Ускорение получает только тот, кто задал ключ**; рекомендуемая настройка — `"lx": { "masque": { "receive_queue": 512 } }`. Без ключа и с `0` всё как в апстриме: пока ядро отдаёт пакеты в `tun` по одному, библиотека QUIC держит 32 пакета, а остаток пачки теряет, и TCP шлёт его снова.
  - На плате роутерного класса (4 × Cortex-A55) с живым WARP, через `tun` по IPv4: закачка 20 МБ — 10,4 МБ/с вместо 9,0, вровень с HTTP/2; четыре закачки сразу — 9,0 МБ/с вместо 6,9. Через `mixed` одиночная закачка быстрее не стала. По IPv6 закачка 20 МБ — 1,77 с вместо 2,04.
  - Цена с `512`: до 0,7 МБ памяти на загруженный туннель, 14 КБ на открытый без нагрузки, ничего на спящий; худшая десятая часть пингов во время закачки — 64 мс вместо 47. Где памяти мало, ключ не ставьте.
  - Значение — целое от 0 до 1024, одно на все узлы `masque-client`; иначе конфиг не загружается, ошибка называет ключ. HTTP/2, исходящие пакеты и `masque-server` не меняются.
- 🐛 **После смены сети `masque-client` снова начинает с HTTP/3** (хотфикс апстрима — реестр [HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/FEATURES/004-HOTFIXES/FEATURE.ru.md), [отказ HTTP/3 и смена сети](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/199-MASQUE_RESTART_VERSION_MARKS/SPEC.ru.md)). В сети без UDP, например в гостиничном Wi-Fi, узел уходил на HTTP/2 и в следующей сети, где UDP работает, часто на нём и оставался. Бывало и так, что только что открытый туннель сразу закрывался и открывался ещё раз. Теперь смена сети сначала забывает прошлый отказ, и только потом туннель переподключается. Переподключение без смены сети помнит отказ как раньше (тест `TestRestartSessionRetriesHTTP3`).
- 🛡️ **Быстрый отказ знает больше об узлах и проверяет IPv6 пробой** ([быстрый отказ, вторая редакция](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/187-FAST_FAIL/SPEC.ru.md), решение владельца 2026-12-22). `lx.fast_fail` на 1.15 состоит из двух разделов:
  - `auto` — отказ сразу, без попытки соединения, там, где узел заведомо не довезёт: `ip_version` — IPv6 через SOCKS4, через `direct`, у интерфейса которого нет IPv6-адреса нужной области (локальный `::1` проходит всегда), и через туннели без IPv6; `allowed_ips` — адрес вне маршрутов Tailscale (как раньше для WireGuard); `network` — UDP через узел, который UDP не возит (SOCKS4 без `udp_over_tcp`, узел с `network: tcp`).
  - `ipv6_probe` — проба IPv6 через сам узел: одно и то же TLS-рукопожатие на `:443` сразу к IPv6- и IPv4-адресам из `addresses` (по умолчанию Cloudflare, Google и Alibaba DNS). Ответил кто-то по IPv6 — IPv6 через узел идёт; ответили только по IPv4 — IPv6 через узел отказывается сразу; не ответил никто — пометки нет: IPv6 через прокси-узел по-прежнему отказывается, а через `direct` и endpoint вне `exclude` идёт, как будто пробы нет. Повтор после такой тишины — не чаще раза в 5 минут и только вслед за трафиком, одной парой адресов (IPv6 и IPv4 одного провайдера, по кругу); ответ пары сразу запускает полную пробу. Пометка живёт `ttl` (30 минут), у `direct` и туннелей сбрасывается при смене сети или `detour`; туннели из `exclude` (по умолчанию WireGuard, OpenVPN, OpenConnect, MASQUE) не пробуются. Пока узел не проверен, IPv6 через него отказывается с причиной `IPv6 is not probed yet`, и клиент уходит на IPv4.
  - `true` включает всё; `tcp_lookahead.ip_version` на правиле теперь охватывает и пробу.
- ⚠️ **Прежняя плоская форма `lx.fast_fail` на 1.15 больше не загружается.** Конфиг с `"lx": {"fast_fail": {"ip_version": true}}` падает с ошибкой `lx.fast_fail.ip_version is the form of the 1.14 line; here it is lx.fast_fail.auto.ip_version` (так же для `allowed_ips`). Ключи переносятся в `lx.fast_fail.auto`; `"fast_fail": true` загружается как прежде и включает и `auto`, и пробу.
- 🐛 **WireGuard и AmneziaWG с недоступным сервером замолкают, когда трафика нет** ([самовосстановление узла WireGuard](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md)). После одного обращения узел слал рукопожатия каждые 5 секунд без конца, расходовал батарею и не засыпал. Теперь без трафика он замолкает примерно через 100 секунд и начинает заново с первым новым пакетом. Пока трафик идёт или в узле задан `persistent_keepalive_interval`, попытки продолжаются, как раньше. В логе такое срабатывание помечено `trigger=giveup, no traffic`.
- 🐛 **Мобильные сборки: засыпание узлов WireGuard больше не мешает соединениям** ([сон простаивающих узлов WireGuard](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md), [выключатель узла](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/106-WG_ENDPOINT_TOGGLE/SPEC.ru.md)).
  - Первое соединение после простоя проходит, даже если узел засыпал в этот же миг.
  - Узел, включённый вручную, не засыпает снова через несколько секунд.
- 🐛 **Опасные размеры AmneziaWG называет `sing-box check`** ([проверка параметров мусорных пакетов](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/008-AWG_JUNK_PARAM_VALIDATION/SPEC.ru.md)). Слишком большие `jc` и `jmax` съедали всю память, а с большим `s4` узел молча не передавал ни одного пакета. Теперь это ошибка загрузки с именем поля, например `amneziawg: jc (65536) must be <= 65535`; пачка `jc` × `jmax` — не больше 8 МБ. Ошибку дают и размеры `s1`–`s4`, которых не бывает ни в одной UDP-датаграмме (например, `s1` больше 65379), и `persistent_keepalive_interval` больше 65535.
  - Размер, с которым не поднимается только сам узел, конфиг не останавливает: ядро запускается, а в логе при старте есть предупреждение с именем поля, например `amneziawg: s1 (65370) is over 65359: the handshake initiation does not fit a datagram over IPv4, the node will not come up`. Такие предупреждения есть для `jmax`, `s1` и `s2`; `sing-box check` их не печатает.
  - Необычные, но рабочие значения, например `jc` 1000, работают как раньше.
- 🐛 **Команды `sing-box tools` работают и через прокси, у которого `detour` ведёт на туннельный endpoint** ([команды `tools` через туннельный endpoint](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/198-TOOLS_ENDPOINT_START/SPEC.ru.md)). Раньше `tools fetch -o <прокси>` в таком конфиге падал с `is not ready yet`.
- 🐛 **Скорость больше не становится на миг отрицательной после перезапуска ядра** ([трафик в потоке статуса после перезапуска](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/202-STATUS_TRAFFIC_AFTER_RESTART/SPEC.ru.md), хотфикс апстрима — [реестр](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/FEATURES/004-HOTFIXES/FEATURE.ru.md)). Приложение, которое берёт скорость из потока статуса ядра, после перезапуска или перезагрузки конфига один раз показывало отрицательное или заниженное число: новое ядро считает трафик с нуля, а вычитался итог прежнего. Теперь скорость нового ядра считается от нуля.
- 🐛 **Без файла `cache.db` ядро больше не копит записи в памяти** ([`cache-file`, оставшийся без базы](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/201-CACHEFILE_LOST_DATABASE_FLUSH_LOOP/SPEC.ru.md), хотфикс апстрима — [реестр](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/FEATURES/004-HOTFIXES/FEATURE.ru.md)). Если повреждённый `cache.db` не удавалось создать заново (нет прав, диск полон или только для чтения), записи DNS-кэша копились без предела, а строка `save cache` повторялась в логе без конца. Теперь ядро их отбрасывает: DNS работает, ответы не сохраняются на диск. Касается конфигов с `store_dns` или `store_rdrc`.
  - То же исправлено у прежнего экземпляра ядра, когда файл перешёл к новому ([передача `cache.db` новому ядру](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/147-CACHEFILE_RELEASE_TAKEOVER/SPEC.ru.md)).
- 🐛 **Автогруппа `urltest`: плановые проверки и смена сети** ([группа `urltest`](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/019-URLTEST/SPEC.ru.md)).
  - Группа внутри `balancer` не сбивается его плановой проверкой: при `tolerance: false` она остаётся на своём узле, у вложенного `balancer` сохраняется карантин. Раньше балансер каждый `interval` заново проверял все её узлы.
  - Смена сети во время идущей проверки запускает после неё одну новую. Раньше группа брала результат проверки, начатой в прежней сети. При частой смене сети проверок станет больше.
  - Проверка, оборванная по таймауту панели Clash API, не выдаётся другим запросам как полная.
  - Остановка ядра прерывает идущую проверку. На большой группе она могла продолжаться ещё минуты.
  - Ошибка соединения во время проверки группы не откладывает следующую внеплановую пробу узла на 15 секунд (UDP — на 60).
- 🐛 **XHTTP `packet-up`: данные, записанные прямо перед закрытием соединения, теперь отправляются на сервер** ([выгрузка XHTTP `packet-up`](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/141-XHTTP_PACKET_UP_PIPELINE/SPEC.ru.md)). Раньше они терялись всегда, если не успели уйти до закрытия. Это касается протоколов, где конец передачи обозначается закрытием: выгрузка по FTP, сетевая печать, отправка логов. Режим `packet-up` действует и при `auto` без REALITY.
  - На медленном канале самый конец большой выгрузки всё ещё может не дойти, как и у клиента Xray.
- 🐛 **XHTTP: меньше лишних подключений к недоступному серверу** ([пауза между попытками XHTTP](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/076-XHTTP_XMUX_BREAKER/SPEC.ru.md), [пул соединений XHTTP](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/059-XHTTP_XMUX/SPEC.ru.md)). После серии отказов новые соединения открываются с паузой до 3 секунд и при пуле по умолчанию; раньше пауза включалась, только когда в пуле не оставалось ни одного соединения. Параллельные подключения больше не превышают `max_concurrency`. Пока серия отказов не прервана, новый поток при занятом пуле может подождать до 3 секунд.
- 🐛 **`lx.sniff_guard` включает защиту и для XHTTP в режиме `packet-up`** ([lx.sniff_guard](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md)). Узел за релеем, который рвёт соединения по сниффингу, не поднимался никогда, если путь начинался с лейбла `clean`: неудачное рукопожатие не засчитывалось.
- 🐛 **TrustTunnel: одно медленное или оборванное соединение больше не закрывает остальные** ([узел TrustTunnel](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/133-TRUSTTUNNEL_OUTBOUND/SPEC.ru.md)).
  - После долгой тишины первое соединение с медленным сайтом обрывало через 3 секунды всю сессию узла. Теперь сессия закрывается, только если молчит сам сервер.
  - Если сервер сбросил один поток, отказывает только это соединение.
  - При смене сети узел сразу бросает зависшее подключение и открывает новое, а не ждёт таймаута.
  - Если сеть сменилась и во время повторного открытия сессии, соединение получает новую ошибку `trusttunnel: open session to <сервер>: interrupted by a network change or close`. Соединение, которое ждало, пока сессию откроет другое, выходит по своему сроку: `trusttunnel: wait for session to <сервер>: context deadline exceeded`.
  - Опоздавший ответ на `health_check` не закрывает сессию, если за время ожидания пришли данные.
  - HTTP/3: соединение, закрытое во время отправки, сервер видит как отмену потока. Раньше уходило то одно, то другое.
- ⚠️ **Входящий узел TrustTunnel держит не больше 1024 UDP-потоков на сессию клиента** ([inbound TrustTunnel](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/134-TRUSTTUNNEL_INBOUND/SPEC.ru.md)). Раньше предела не было, и один клиент с торрентом мог исчерпать память и сокеты сервера. Новый поток сверх предела занимает место того, который дольше всех молчит; вытесненный при следующем пакете откроется заново с другим исходящим портом.
- 🔒 **Входящий узел TrustTunnel сверяет пароль за постоянное время** ([inbound TrustTunnel](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/134-TRUSTTUNNEL_INBOUND/SPEC.ru.md)). Время ответа на неверный пароль не зависит от того, сколько символов совпало; неизвестное имя стоит столько же.
- 🐛 **HTTP-прокси по HTTP/2: медленное подключение больше не обрывается через 15 секунд** ([HTTP-прокси и молчащая сеть](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.ru.md)). Предел снова действует только на ответ прокси; время, за которое поднимаются TCP и TLS до него, не учитывается. Задевало прокси за медленным `detour`.
- ✨ **Быстрый отказ: `ikev2-client`, `sstp-client` и узлы только с UDP** ([быстрый отказ, вторая редакция](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/187-FAST_FAIL/SPEC.ru.md)).
  - `auto.ip_version` судит `ikev2-client` и `sstp-client` по поднятой сессии. IPv6 через туннель, которому сервер дал только IPv4 или MTU меньше 1280, отклоняется сразу, и программа уходит на IPv4.
  - Узел с `network: udp` пробой IPv6 не проверяется: она идёт по TCP. IPv6 через него решает только `auto`.
  - Свои серверы в `ipv6_probe.addresses` должны поддерживать TLS 1.3 с X25519MLKEM768, иначе узел считается не ответившим. Сервер, который отказал в рукопожатии, назван в логе уровня `debug`.
- 🐛 **Цепочки `chain`: верный путь в списке соединений и сохранение выключенных позиций** ([outbound `chain`](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/073-CHAIN/SPEC.ru.md)).
  - Когда правило ведёт на узел или группу внутри цепочки, список соединений показывает путь, по которому идёт трафик. Раньше там могли стоять выключенная позиция, `direct` или не выбранный узел вложенной группы. Сам трафик и раньше шёл верно.
  - Если быстро выключить две позиции, после перезапуска обе остаются выключенными.
- 🐛 **OpenVPN с `tls-auth` и `tls-crypt` распознаётся и при отставших часах** ([распознавание VPN и звонков](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.ru.md)). Например, на роутере, который после включения ещё не получил время.
- 🐛 **Проверка соединения доверяет корневым сертификатам и часам ядра** ([проверка соединения](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/139-CONNECTION_TEST/SPEC.ru.md), [HTTP-запрос через узел](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/058-GET_URL_VIA_OUTBOUND/SPEC.ru.md)). Проверка и запрос через узел берут корни из секции `certificate` и время из `ntp`. На роутере с неверными часами проверка больше не винит сертификат сайта.
- ✨ **Проверка соединения называет правило, которое сработало** ([проверка соединения](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/139-CONNECTION_TEST/SPEC.ru.md)). Видны номер правила в `route.rules`, действия, которые сработали до него, и правило, отклонившее соединение. Для UDP на порт 443 появился вывод о запрете QUIC.
  - ⚠️ Для программ, которые читают ответ проверки: атрибут `rule` стадии `route` теперь начинается с номера, `route[3] domain=…` вместо `domain=…`; появился атрибут `applied`. У отклонённой стадии `route` появились атрибуты `rule` и `action`.
- 🐛 **Проверки больше не мешают счётчикам и друг другу** ([проверка соединения](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/139-CONNECTION_TEST/SPEC.ru.md), [счётчики правил](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/167-RULE_MATCH_COUNTERS/SPEC.ru.md)). Проверка соединения и тест скорости не прибавляют свой трафик правилу, через которое прошли. Зависшее приложение больше не занимает место проверки соединения, теста STUN и теста скорости до перезапуска ядра: через 30 секунд место освобождается.
- 🐛 **Приложения со встроенным ядром: падения и лишние обрывы** ([перезапуск ядра](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.ru.md), [лимит памяти](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/148-OOM_KILLER_RUNTIME_MEMORY/SPEC.ru.md), [архив отчётов](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/039-REPORT_ARCHIVE_ROTATION/SPEC.ru.md), [список соединений в приложении](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/016-CONNECTIONS_MAP_MUTEX/SPEC.ru.md)).
  - Остановка VPN в момент смены сети больше не может уронить процесс ядра (Android и Apple).
  - Android с лимитом памяти: при нехватке памяти в системе соединения не обрываются сериями, пока само ядро далеко от своего лимита.
  - Архив отчётов о нехватке памяти и отчётов об энергопотреблении держит не больше 32 отчётов и 64 МБ. При автоматическом сохранении предела не было. Лишние старые отчёты удалятся.
  - Приложение не падает, когда список соединений читают два экрана сразу.
- 🐛 **`impair`: закрытие соединения сервером проходит через задержку и обрыв, как данные** ([тестовый узел `impair`](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/164-IMPAIR_OUTBOUND/SPEC.ru.md)). Раньше программа узнавала о закрытии сразу, даже при оборванной линии.
- 🐛 **DNS-группа: запрос во время запуска ядра больше не застаёт наполовину собранный список серверов** ([DNS-группа](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/033-DNS_GROUP_SERVER/SPEC.ru.md)).
- 🐛 **`sing-box api`: команды о пирах и Tailscale** ([состояние пиров WireGuard](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/114-WG_PEER_STATUS/SPEC.ru.md), [пути пиров Tailscale](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.ru.md)). `api peers` без тега работает в конфиге с Tailscale, раньше обрывался с `endpoint is not WireGuard`. У `api tailscale peers` появился флаг `--endpoint`: при нескольких узлах команда его просила, но не принимала.
- 🔒 **`lxd update`: защита от подмены файла и от обрыва питания** ([обновление lxd](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/129-LXD_UPDATE/SPEC.ru.md)).
  - На роутере с малым местом новый бинарь готовится в новом закрытом каталоге со случайным именем. Раньше имя в `/tmp` было известно заранее, и другой пользователь машины мог подменить файл, который запускает root.
  - Новый бинарь записывается на диск до подмены старого. Раньше после обрыва питания на флешке мог остаться пустой файл.
- 🐛 **`lxd update --prerelease` не ставит пререлиз чужой линии** ([обновление lxd](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/129-LXD_UPDATE/SPEC.ru.md)). Раньше хост на 1.14 мог получить пререлиз 1.15, а вернуться можно было только руками. Теперь флаг берёт более новый из двух: последний стабильный релиз или новейший релиз своей линии, считая пререлизы. Обычное обновление, как и раньше, ставит последний стабильный релиз любой линии. Справка флага: `take also the rc builds of the running version's line (default: the latest stable release)`.
- 🐛 **`lxd update` больше не пропускает проверку ядра** ([обновление lxd](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/129-LXD_UPDATE/SPEC.ru.md), [команды lxd](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/128-LXD_COMMANDS/SPEC.ru.md)).
  - При своей папке состояния и у службы без `daemon.json` проверка ядра и откат раньше пропускались.
  - ⚠️ Если папка состояния не найдена или `daemon.json` не читается, команда отказывает и ничего не меняет. Укажите `--state-dir` службы или замените бинарь без проверок с `--no-restart`.
  - Под systemd перезапуск службы больше не убивает само обновление, запущенное кнопкой. Обновление на эту версию ещё запускает прежний демон, поэтому правка действует начиная со следующего.
- 🔒 **lxd не трогает чужие папки** ([чужие папки и lxd](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/183-LXD_FOREIGN_DIRS/SPEC.ru.md), [команды lxd](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/128-LXD_COMMANDS/SPEC.ru.md)).
  - Папки `commands` и `hooks` рядом с логом демона, которые ему не принадлежат, демон не чистит и не использует. Причина видна в `/admin/info`, в поле `path_problems`; кнопки команд при этом отвечают `503`.
  - ⚠️ Явный `state_directory` узла Tailscale вне папок демона демон от root не создаёт, и права на нём не меняет. Если папки нет, узел не стартует, причина — в его статусе; папку нужно создать самому.
- 🐛 **lxd: клиенты и ресурсы** ([служба lxd](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/057-LXD_MTLS_SERVICE/SPEC.ru.md), [хранилище ресурсов](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/063-LXD_RESOURCE_STORE/SPEC.ru.md)).
  - Отозванный клиент сразу теряет и уже открытые потоки: лог, соединения.
  - `client add`, `list` и `remove` работают, когда в `api.listen` первым стоит LAN-адрес, а loopback — дальше в списке.
  - Набор правил, на который ссылается конфиг, не удаляется и не перезаписывается без проверки и тогда, когда папка ресурсов в `daemon.json` своя. Удаление отвечает `409`, негодная замена — `422`.
  - Имя клиента при подключении — от 1 до 64 печатных символов, иначе ответ `400`.
  - `GET /admin/clients-info` без источников отдаёт пустой список `sources`, а не `null`.
  - Команда не остаётся в состоянии `running` после перезагрузки машины: она получает состояние `lost`.
  - ⚠️ Для программ, которые читают итоги команд: в `<имя>.json` появилось поле `process`, до запуска `pid` равен `0`; файлы итогов создаются с правами `0600`.
- 🐛 **lxd: запуск, остановка и установка службы** ([служба lxd](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/057-LXD_MTLS_SERVICE/SPEC.ru.md), [служба Windows](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/103-LXD_WINDOWS_SERVICE/SPEC.ru.md), [срок закрытия ядра](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/182-LXD_CORE_CLOSE_DEADLINE/SPEC.ru.md), [хуки lxd](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/135-LXD_HOOKS/SPEC.ru.md)).
  - Остановка и перезапуск с подключённым лаунчером быстрее на 3 секунды.
  - Обрыв питания на самом первом старте не запрещает следующий запуск службы.
  - Windows: остановленная служба не поднимается сама, если ядро закрывалось дольше 10 секунд. `install` и `uninstall` ждут остановки службы до 70 секунд (было 30).
  - macOS: под `sudo` команды службы не трогают папку пользователя. `install-user` отказывает, `uninstall` снимает только системную службу. Если кроме агента пользователя снимать нечего, `uninstall` выходит с кодом 1 и подсказкой.
  - macOS и OpenWrt дают демону на остановку 50 секунд (было 20 и 30). Действует для новых установок и после повторной установки службы.
  - Linux: `daemon.json` из рецепта и установщика OpenWrt сразу закрыт от других пользователей и записан секциями; рецепт называет верный предел лога.
  - Новые заготовки хуков перечисляют все причины, с которыми демон их вызывает.
- 🐛 **Установщик для OpenWrt ставит последний стабильный релиз** ([обновление lxd](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/129-LXD_UPDATE/SPEC.ru.md)). Раньше он брал самую новую запись списка и мог поставить пререлиз линии 1.15, с которого `lxd update` на 1.14 не возвращает. Со страницы линии 1.15 установщик тоже ставит стабильный релиз, сейчас это линия 1.14.

#### v1.15.0-lx.1-rc.8

Восьмой пререлиз линии 1.15 с ветки `lx-1.15`, без синка с апстримом (база прежняя — `v1.15.0-beta.4`): те же три исправления, что на линии 1.14 в `v1.14.10-lx.59`.

- 🔎 **Что не проверено.** Выпущено по команде владельца без ожидания CI и без прогона тестов перед тегом; на плате и на устройстве эта сборка не запускалась.

- 🐛 **WARP через WireGuard больше не молчит 15–20 секунд после возврата на Wi-Fi** ([отказ WARP сессии WireGuard после смены адреса](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/195-WG_WARP_SESSION_REFUSAL/SPEC.ru.md)). Когда у устройства меняется адрес или порт, WARP не принимает старую сессию и отвечает на каждый пакет 16-байтным отказом; библиотека WireGuard выбрасывала его непрочитанным, и новое рукопожатие ждало 15-секундного таймера. Теперь ядро узнаёт отказ по текущей сессии и сразу начинает рукопожатие; старые ключи при этом не стираются. Обычные серверы WireGuard и AmneziaWG таких пакетов не шлют, для них ничего не меняется.
  - На живом WARP: после смены порта ответ приходит через 0,27 с, раньше его не было дольше 4 с. В приложении на эмуляторе, на телефоне в мобильной сети и с WARP через AmneziaWG не проверено.
  - В отладочном журнале WireGuard две новые строки: `WARP refused session … handshake started` и `Ignoring 16-byte datagram …` (не чаще раза в 5 секунд на узел).
- 🐛 **Hysteria 2, TUIC и Hysteria: входящие UDP-пакеты больше не переставляются** ([порядок датаграмм клиента](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.ru.md), [#97](https://github.com/Leadaxe/sing-box-lx/issues/97), решение владельца 2026-12-21; нашёл и исправил Hysteria 2 — Grey0808). Клиент обрабатывал каждый входящий пакет отдельной задачей, и пакеты одной пачки приходили в приложение вперемешку: на loopback 781 из 1000 пакетов по 900 байт вне порядка, в игре около 9,7 % при нуле потерь. Теперь пакеты идут в порядке прихода; очередь сессии (64 пакета) и отбрасывание при её переполнении прежние. Исправление в библиотеке `sing-quic`, поэтому новый форк-сабмодуль `submodules/sing-quic` = [Leadaxe/sing-quic-lx](https://github.com/Leadaxe/sing-quic-lx), ветка `lx-1.15`; клонировать с `--recurse-submodules`, как и раньше. Проверено стендом loopback (после правки 0 из 1000) и тестами форка в lx-ci; на плате и живом сервере не проверялось — живую проверку сделал автор.
- 🐛 **Проверка задержки через Clash API доверяет корневому сертификату из конфига** ([issue #96](https://github.com/Leadaxe/sing-box-lx/issues/96), хотфикс апстрима — реестр [HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/004-HOTFIXES/FEATURE.ru.md), [проверка задержки Clash API](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/194-CLASH_API_DELAY_CORE_CONTEXT/SPEC.ru.md); нашёл и предложил правку Grey0808). Если в секции `certificate` задан свой корневой сертификат, обычный трафик и автопроверка групп ему доверяли, а ручная проверка задержки через Clash API — нет: `/proxies/{name}/delay` отвечал 503, `/group/{name}/delay` — пустым `{}`, как для узла без связи. Теперь все три маршрута (узел, `selector`, `urltest`) меряют задержку до такого адреса; посторонний сертификат и конфиг без секции `certificate` отказывают, как раньше. Заодно проверка берёт часы ядра, если включён `ntp`.
  - Тот же дефект был в нашей проверке одного узла через протокол команд (`URLTestOutbound`, им пользуются LxBox и `lxd`; [протокол команд](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/015-COMMAND_PROTOCOL_RPC_EXTENSIONS/HISTORY.md)) — не хотфикс, исправлен там же, отмена вызова по-прежнему прерывает проверку.
  - То же в диагностическом запросе через узел (`GetURLViaOutbound`, [HTTP-пробник узла](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/058-GET_URL_VIA_OUTBOUND/HISTORY.md)): он собирал свой TLS-клиент и секцию `certificate` не видел. Теперь берёт корни и часы ядра; без секции на настольных системах — системные корни, как раньше.
  - Проверено юнит-тестами и стендом на loopback с самоподписанным сертификатом на обеих линиях; на устройстве не проверялось.

#### v1.15.0-lx.1-rc.7

Седьмой пререлиз линии 1.15 с ветки `lx-1.15`, без синка с апстримом (база прежняя — `v1.15.0-beta.4`): балансировщик `urltest` держит весь сайт на одном узле, а журнал отдаётся программам отдельными значениями. То же вышло на линии 1.14 в `v1.14.10-lx.58`, с одним отличием: на 1.15 демон и libbox отдают журнал только отдельными значениями, и L×Box с лаунчером до своего обновления покажут строки без времени, источника и цвета.

- 🔎 **Что не проверено.** Выпущено по команде владельца без ожидания CI и без пробной релизной сборки. Последний прогон lx-ci на `lx-1.15` красный: тест пакета XHTTP под детектором гонок не уложился в 10 минут; тот же коммит на соседней ветке прошёл зелёным. На плате и на устройстве эта сборка не запускалась; клиент с новым видом журнала не проверялся.

- ✨ **Балансировщик `urltest`: один сайт — один узел** ([привязка по сайту](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#sticky-base-domain-2026-12-20), [#95](https://github.com/Leadaxe/sing-box-lx/issues/95), решение владельца 2026-12-20). Новый компонент `base_domain` в `balancer.sticky_hash` — основной домен сайта по списку публичных суффиксов: `auth.example.com` и `api.example.com` идут через тот же узел, что `example.com`. Компоненты собираются в цепочку знаком `|`, берётся первый непустой: `base_domain|dest_ip`. Разбор имён — Grey0808.
  - Поддомену отказали на узле сайта, а через другой он ответил — туда переезжает весь сайт, не больше `pool` раз между двумя проверками группы. Поддомен, которому отказали везде, сайт за собой не тянет.
  - Узел сайта умер — сайты этого узла расходятся по живым, каждый целиком на один.
  - Группа помнит до 8000 хостов и сайтов с отказами (было 1024), около 1 МБ при полной таблице; это касается и старых списков.
  - Проверено юнит-тестами и на NanoPi с отказами выбранных узлов; живой трафик не проверен.
- ⚠️ **Умолчание `sticky_hash` изменилось** ([привязка по сайту](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#sticky-base-domain-2026-12-20)): было `["process", "domain"]`, стало `["process|source_ip", "base_domain|process|dest_ip"]`.
- ⚠️ **Что заметит пользователь ([привязка по сайту](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#sticky-base-domain-2026-12-20)):** в группе `balancer` без `sticky_hash` часть сайтов один раз сменит узел, дальше поддомены одного сайта идут через один; на роутере устройства сети расходятся по узлам. Прежнее поведение возвращает `"sticky_hash": ["process", "domain"]`. Список, записанный в конфиге явно, работает как раньше. Пустой или неизвестный компонент в цепочке — ошибка старта.

- ✨ **Строка журнала отдельными значениями** ([строка журнала объектом](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/192-PLATFORM_LOG_ENTRY/SPEC.ru.md), [issue #94](https://github.com/Leadaxe/sing-box-lx/issues/94), решение владельца 2026-12-20; идея и часть подхода — cyannuk). Программа, которая встраивает ядро, получала журнал одной строкой с кодами цвета терминала и секундами от старта ядра. Теперь приёмник с методом `WriteLogEntry` получает время, время от старта ядра, уровень, метку источника, номер и начало соединения и чистый текст по отдельности; каждый приёмник обслуживается сам по себе. Приёмник без метода получает ту же строку, что раньше.
- ⚠️ **Что заметит пользователь ([строка журнала объектом](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/192-PLATFORM_LOG_ENTRY/SPEC.ru.md)):** демон и libbox теперь отдают журнал только отдельными значениями, в `message` остался один текст. L×Box и лаунчер до своего обновления покажут строки без времени, источника и цвета. `sing-box api logs` печатает то же, что раньше.

#### v1.15.0-lx.1-rc.6

Шестой пререлиз линии 1.15 с ветки `lx-1.15`: синк с `upstream/testing` (`cabe4b238` = тег `v1.15.0-beta.4`, дрейф 0), короткая запись WARP на `masque-client`, сон `masque-client` по простою, `lx.fast_fail`, список отказанных соединений для клиента, и всё, что вышло на линии 1.14 в `v1.14.10-lx.57`. Сборки для Android (AAR) несут другой Java/Kotlin-API — клиенту под rc.5 нужна пересборка под новый.

- 🔎 **Проверено перед тегом (NanoPi, arm64, 2026-12-20, сборка с `08e7f94e1`).** Короткая запись WARP: h3 и h2 по 5 из 5 `warp=on` за 0,23–0,35 с, 50 МБ целиком; тот же узел полными ключами и полные ключи на rc.5 — так же; `profile` с `version: 1` не загружается с ожидаемым текстом. Сон при сроке 30 с: туннель засыпает через 30,0 с, сокет к WARP молчит 70 с, 10 из 10 пробуждений на h3 и на h2, первый запрос после сна 0,6–0,74 с; пробуждение пакетом из `tun` — 3 из 3. `urltest` из двух спящих узлов: 4 круга, узлы просыпаются, меряются и засыпают, недоступным не признан ни один. `lx.fast_fail` на узле WARP без IPv6-адреса: IPv6 получает отказ за 4 мс, спящий туннель от этого не просыпается, программа сразу идёт по IPv4. Нагрузка на стеке `system`: 2000 из 2000 TCP и UDP, память 54 → 106 → 77 МБ через 4 минуты; 20 из 20 восстановлений после сброса сети; 10 из 10 циклов старт–стоп на `system` и `go`. Повтор QUIC к запрещённому домену отказан пять раз из пяти без нового разбора.
- 🔎 **Сон на WARP наступает, когда через туннель не осталось открытых соединений.** Пока открыто хоть одно, даже молчащее со стороны программы, с дальней стороны примерно раз в 16 с приходит пакет, а по правилам сна каждый пакет — активность. Туннель засыпает через `lx.masque.idle_timeout` после закрытия последнего соединения. На телефоне с программами, которые держат соединения в фоне, сон может не наступать вовсе — не измерено.
- 🔎 **Что не проверено вживую.** Сон на телефоне с фоновыми программами. Долгий медленный поток на h3 (на h2 поток шёл 200 с без обрыва и без засыпания). UDP-половина `lx.fast_fail` (ответ ICMP «недостижим») на узле WARP. Нагрузка на rc.5 для сравнения не гонялась — сравнение с линией 1.14 в тот же день. Сборки для Android (AAR) с новым API на устройстве не запускались.

- 🔧 **Синк upstream/testing: v1.15.0-beta.4** ([SPEC 155](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md) §5a, решение владельца 2026-12-19). База — `upstream/testing` `cabe4b238` (на момент синка — `v1.15.0-beta.3` + 7 коммитов, теперь на нём тег `v1.15.0-beta.4`), дрейф от testing — 0; апстрим снова перезалил ветку, прошлый срез `f2f39e661` взят явной базой мержа. `sing-tun` и `wireguard-go` слиты с пинами апстрима раньше ядра. Из `lx` влиты `lx.fast_fail`, заголовки XHTTP и снятие хотфиксов. Что пришло от апстрима: libbox на sing-ffi вместо gomobile, перечисление методов TLS `fragment`, апстримные снифферы WireGuard и Tailscale disco, маршрутизация только по домену при резолве, новые endpoint'ы SSTP и IKEv2, WireGuard не делает rebind во сне и на паузе, порт `listen_port` переживает неудачный bind. Проверено: сборка под `LX_TAGS`, `go vet` всего дерева, тесты затронутых пакетов (S1–S20 `lx.fast_fail` зелёные), lx-ci. Живой WARP проверен на плате перед тегом (см. выше). Не проверено: AAR на устройстве и в L×Box, IKEv2 и SSTP против сервера.
- ⚠️ **Что заметит пользователь (синк):**
  - **AAR: другой Java/Kotlin-API.** libbox собирается sing-ffi: итераторов больше нет, списки — поля-массивы, объекты приходят по значению, колбэки хендлеров принимают значения, у вложенного необязательного объекта появился флаг `Has…`. Это касается и апстримных типов (`OutboundGroup.Items`, `Connection.Chain`, Tailscale), и наших (`GetGroups`, `GetOutbounds`, `DnsQuery`, тест соединения, STUN, статусы WireGuard и Tailscale, `InspectRuleSet` → строка). L×Box на этот AAR без переделки не встанет. В AAR теперь есть SSTP.
  - **Сниффер Tailscale называется `tailscale-disco`.** Правила с `protocol: tailscale` и `sniffer: ["tailscale"]` больше не совпадут; конфиг с таким именем в `sniffer` не загрузится. Распознавание WireGuard прежнее: апстримный сниффер плюс наш для reserved-байтов WARP и транспортных пакетов.
  - **TLS `fragment` — строка-метод:** `segment`, `disorder` или `record`. `fragment: true` и `record_fragment: true` читаются как раньше, но с предупреждением об устаревших ключах; оба сразу — ошибка загрузки (у `masque` с устаревшими ключами верхнего уровня тоже). Явный `record_fragment: false` по-прежнему отключает фрагментацию по умолчанию под `lx.detour`. Новый метод `disorder` фильтр `lx.detour` снимает так же, как `segment`.
  - **Устаревшие `fragment` и `record_fragment` одновременно у `masque`** — ошибка загрузки; раньше действовали оба.
- 🔧 **Синк upstream/stable: v1.14.10** ([SPEC 051](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-2026-12-19), решение владельца 2026-12-19). База — `upstream/stable` `b66874723` = тег `v1.14.10`, дрейф от upstream/stable — 0; номер версии апстрима в наших тегах — `1.14.10`. Влиты 19 коммитов апстрима; `sing-tun` слит с пином апстрима раньше ядра. Что пришло: таблицы потоков и обратного NAT system-стека TUN отдают память после пика соединений; закрытые соединения не держатся таймерами дедлайнов; `tcp_multi_path` действует и на IPv6; сервер OpenVPN находит пользователя по адресу в туннеле; вход OpenConnect через формы Fortinet в таблицах; UDP из tailnet закрывается по `udp_timeout` средствами самого endpoint'а Tailscale. Апстрим откатил два своих изменения из синка 2026-12-13: WireGuard после неудачного подъёма при смене сети больше не отвечает ошибкой на дайл, HTTP-прокси больше не замечает ошибку чтения из сокета клиента, пока ждёт сайт. Конфликты: `transport/wireguard/endpoint.go` (вместе с апстримным `resumeErr` ушли наши правки вокруг него; обработка паузы, сон и пересборка устройства на месте), `go.sum`. Хотфиксов снимать нечего. Go остаётся 1.27.5; ноги macOS 10.13 и Windows 7 вслед за апстримом — на патченом Go 1.26.12. Проверено: сборка под `LX_TAGS` (darwin), `check` всех `lx-test/config`, тесты затронутых пакетов и форка `sing-tun`, lx-ci. На линии 1.14 это вышло в `v1.14.10-lx.57` после полной релизной сборки и прогона на плате; на линии 1.15 — пробная релизная сборка без публикации зелёная (13 целей) и прогон на плате (см. выше).
- ⚠️ **Что заметит пользователь ([SPEC 051](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-2026-12-19)):** ключ с опечаткой или чужой ключ в действиях правил `route-options` и `reject` (маршрут и DNS) теперь ошибка загрузки (`json: unknown field`), раньше молча пропускался. Ключи `lx` и `tcp_lookahead` на `sniff` не затронуты.
- ⚠️ **Что заметит пользователь ([наблюдение за откатами апстрима в v1.14.10](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/190-UPSTREAM_1_14_10_REVERTS_WATCH/SPEC.ru.md)):** вернулись два случая, которые lx.56 закрывал исправлениями апстрима, а апстрим их откатил. WireGuard, не поднявшийся после смены сети, больше не отвечает ошибкой на соединение и не повторяет подъём на следующей смене сети: соединения через него ждут таймаута до следующей паузы и пробуждения сети или пробуждения из сна. HTTP-прокси (`http`, `mixed`) снова не закрывает обычный `http://`-запрос к молчащему сайту, когда соединение клиента сбрасывается. На 1.14 своих исправлений не делаем, следим до перехода на 1.15; на 1.15 случай HTTP закрыт нашим исправлением.

- 🐛 **XHTTP: заголовок из настроек узла больше не уходит рядом с подставленным** ([заголовки XHTTP](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/142-XHTTP_CLIENT_AUDIT/SPEC.ru.md)). Если имя в `headers` было написано не в каноническом регистре (`user-agent`), сервер получал два заголовка: из настроек и хромовский. То же касалось `accept`, `dnt`, `referer`, `content-type` и остальных, которые клиент пишет сам, а на HTTP/1.1 и `host`. Теперь регистр имён не важен, значение из настроек заменяет хромовское. Заголовки самого протокола (`Content-Type: application/grpc`, паддинг, сессия) по-прежнему главнее, как в Xray.
- ⚠️ **Что заметит пользователь:** `Host` в `headers` теперь действует, если поле `host` пусто; раньше вместо него уходил SNI или адрес сервера. На HTTP/1.1 имена своих заголовков уходят в каноническом виде (`x-foo` → `X-Foo`), как в Xray. Узлы без `headers` шлют то же, что раньше.

- 🐛 **Запрет сайта по домену больше не обходится через QUIC** ([память об отказанном QUIC-соединении](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/191-QUIC_REFUSAL_MEMORY/SPEC.ru.md), решение владельца 2026-12-19). Правило `reject` по домену отказывало первой попытке, а повтор браузера с того же порта приходил с частью первого сообщения: домен из неё не прочитать, правило не подходило, и сайт открывался. Теперь ядро помнит отказанное QUIC-соединение по адресу и порту отправителя и получателя, и повторы получают отказ от того же правила, пока не пройдёт 30 секунд без них. Ошибка апстримная, была и в прошлых выпусках. На устройстве не проверялось.
- ⚠️ **Что заметит пользователь:** если правила, режим или сеть сменились и соединение теперь разрешено, уже отказанная попытка QUIC остаётся отказанной, пока программа не замолчит на 30 секунд или не возьмёт другой порт.

- ✨ **`lx.fast_fail`: туннель сразу отказывает соединению, которое не довезёт** ([lx.fast_fail](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/187-FAST_FAIL/SPEC.ru.md), решение владельца 2026-12-19). Раньше программа, которая шла по IPv6 через туннель без IPv6, получала «соединено», потом обрыв, и на IPv4 не переходила. Теперь в раннем проходе правил выход-туннель отвечает настоящим отказом: TCP — сброс на первый пакет, UDP — ICMP «недостижим», и программа сразу берёт следующий адрес. Проверки две, обе из настроек, без проб и без пробуждения спящего туннеля: `ip_version` (у туннеля нет адреса этой версии IP; туннель с MTU меньше 1280 считается туннелем без IPv6) и `allowed_ips` (адрес вне разрешённых сетей). Судятся `wireguard` (WG, AWG, WARP), клиентские `openvpn` и `openconnect` — эти два только по `ip_version` и только при живой сессии; `selector` — по выбранному узлу, `urltest` — отказ, только если не может ни один узел. Включается ключом `"lx": {"fast_fail": true}` или объектом `{"ip_version": true, "allowed_ips": true}`; по умолчанию выключено, поведение прежнее. UDP проверяется сам; TCP — если на действии `sniff` стоит `tcp_lookahead` (`true` или `{"ip_version": [6], "allowed_ips": true}`): правила тогда проходятся дальше строки сниффинга без имени. `tcp_lookahead` может только сузить `lx.fast_fail`, иначе ошибка загрузки. Рекомендуемая форма для генераторов: `lx.fast_fail: true` и `"tcp_lookahead": {"ip_version": [6]}`. Замер на NanoPi: TCP по IPv6 через WireGuard без IPv6 — отказ за 3–4 мс и ответ по IPv4 за 31–40 мс на стеках `system`, `gvisor`, `mixed` (было: соединено, обрыв, ответа по IPv4 нет); UDP — ICMP за 4 мс (на `system` было 3 с тишины). На стенде не вызывались `openvpn`, `openconnect`, `urltest`, спящий туннель — их покрывают тесты.
- ⚠️ **Что заметит пользователь ([lx.fast_fail](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/187-FAST_FAIL/SPEC.ru.md)):** без ключа — ничего. С `tcp_lookahead` правило `reject`, совпавшее без имени (по адресу, порту или без условий), отказывает сразу, до сниффинга: конфиг «разрешено по списку доменов, остальное `reject`» перестаёт пускать ту версию IP, для которой включено продолжение. Для такого конфига ставится «граница» — вторая строка `sniff` без `tcp_lookahead` перед этим `reject`. Старое ядро конфиг с новыми ключами не загрузит.
- ✨ **`lx.fast_fail` судит и `masque-client`** ([lx.fast_fail](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/187-FAST_FAIL/SPEC.ru.md), решение владельца 2026-12-19: «сделать.»). Апстримный endpoint `masque-client`, в том числе WARP через MASQUE, теперь отказывает соединению версии IP, для которой у туннеля нет адреса. Если адреса заданы в `address`, суждение идёт по ним в любом состоянии, туннель не будится; если их выдаёт сервер — только при живой сессии, без сессии отказа нет. Проверки `allowed_ips` у него нет: маршруты сервер объявляет сам, в конфиге их нет. Outbound `masque` не судится, как раньше.
- ⚠️ **Что заметит пользователь (`masque-client`):** узел WARP с обоими адресами регистрации в `address` (так выглядит образец узла) — ничего. Узел с одним IPv4 в `address` или сервер, который выдал только IPv4, при включённом `lx.fast_fail` отвечает на IPv6 отказом, и программа сразу уходит на IPv4. Проверено тестами пакетов и lx-ci; на стенде и с живым WARP не проверялось.

- ✨ **WARP на `masque-client` снова пишется коротко** ([короткая форма](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md), решение владельца 2026-12-20: «Я хочу упростить написание конфигов»). Достаточно `profile: cloudflare`, ключей из регистрации `private_key` и `public_key` и адресов в `address`; остальное ядро подставляет при загрузке: токен протокола, заголовки, keepalive 30 с, имя сервера, клиентский сертификат, отпечаток ключа сервера. Ключ, написанный в конфиге, сильнее подставленного. Список правок узла приводит подставленные значения как есть, вместе с ключами; в журнал они не попадают.
- ⚠️ **Что заметит пользователь (короткая форма WARP):** узлы, записанные апстримными ключами целиком, работают как раньше. Профиль без ключей или без `address`, ключи без профиля и ключ вместе с сертификатом или отпечатком в `tls` — ошибка загрузки с именем узла. Проверено тестами пакетов; с живым WARP короткая форма не проверялась.
- 🔧 **Короткая форма WARP не принимает `version: 1`** ([короткая форма](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md), решение AI PM 2026-12-20). Туннеля поверх HTTP/1.1 у WARP нет: узел с `profile: cloudflare` и `version: 1` не загружается — так было и с прежним профилем в rc.1–rc.4; без проверки такой узел загружался бы, но туннель не поднимал. Текст ошибки: `endpoint[<тег>]: masque profile cloudflare has no HTTP/1.1 tunnel: use version 3 or 2`; лечится удалением `version` или `version: 2`.
- 🔧 **Клиентский сертификат короткой формы WARP выпускается на 10 лет** ([короткая форма](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md), решение AI PM 2026-12-20). Ядро делает его из `private_key` один раз при загрузке и не обновляет, а на роутере процесс живёт месяцами; срок был 24 часа от загрузки, теперь 10 лет, как у прежнего профиля. Outbound `masque` выпускает свой по-прежнему на 24 часа при каждом старте.

- ✨ **`masque-client` засыпает по простою** ([правила сна](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.ru.md), решение владельца 2026-12-19). `lx.masque.idle_timeout` теперь действует и на endpoint'ы `masque-client`: после такого срока без трафика туннель замолкает (ни keepalive, ни переподключений), следующее соединение или пакет его будит. Соединение ждёт туннель до 15 с, пакеты из `tun` ждут в очереди на 512 штук, а не теряются. Сетевой стек остаётся, открытые соединения не сбрасываются. Выбор узла спящий туннель не будит. Своего ключа у endpoint'а нет.
- ✨ **Журнал называет версию HTTP туннеля `masque-client`:** одна строка Info на каждый сеанс — `tunnel established over h3` либо `tunnel established over h2 (h3 failed: <ошибка>)`. Тест соединения теперь отличает `h1` от `h2`; раньше туннель поверх HTTP/1.1 показывался как `h2`.
- 🔧 **Отказ сайта через `masque-client` — не смерть узла:** endpoint сам сообщает группам, что идёт к сайту напрямую, как outbound `masque`. Для групп `urltest` итог прежний: endpoint'ы они распознавали и раньше.
- ⚠️ **Что заметит пользователь (`masque-client`):** без `lx.masque.idle_timeout` — только новую строку в журнале. Если ключ уже стоит ради outbound'а `masque`, узлы `masque-client` тоже начнут засыпать, и первое соединение после сна ждёт подъёма туннеля. Группа `urltest`, которая проверяет узлы чаще этого срока, уснуть им не даст. Проверено тестами пакетов; на стенде и с живым WARP не проверялось.

- 🐛 **Правила снова решают, доходит ли пир туннеля до самого устройства** ([соединения пира к устройству](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/188-HOST_INGRESS_RULES/SPEC.ru.md)). На стеке `go` линии 1.15 соединение из туннеля к собственному адресу устройства уходило в tun, не спрашивая `route.rules`: узел, закрытый правилом, был открыт. Теперь правила спрашивают первыми: TCP, UDP и ping, IPv4 и IPv6. Разрешённое по-прежнему приходит с настоящим адресом пира и теперь видно в списке соединений; без подходящего правила соединение доходит, как раньше.

- ✨ **Отказанные соединения и DNS-запросы видны клиенту** ([отказы правил](https://github.com/Leadaxe/sing-box-lx/blob/lx-1.15/SPECS/TASKS/189-REFUSED_CONNECTIONS/SPEC.ru.md)). Ядро запоминает, что закончило правило `reject`, сворачивает одинаковые попытки в одну запись со счётчиком и отдаёт в потоке соединений клиентам, которые попросили (`includeRefused`); остальные клиенты ничего нового не получают. CLI: `sing-box api connection refused`.

- 🐛 **MASQUE `auto` под `lx.sniff_guard` больше не застревает на HTTP/2** ([lx.sniff_guard](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md), решение владельца 2026-12-19). Если HTTP/3 молчал без защиты, узел должен был в следующий раз попробовать HTTP/3 с защитой, но успешный откат на HTTP/2 стирал эту пометку — сразу или при следующем подъёме на запомненном HTTP/2. Узел снова и снова ждал таймаут HTTP/3 без защиты и оставался на HTTP/2. Теперь пометку про HTTP/3 снимает только результат попытки по HTTP/3, и следующий HTTP/3 идёт с защитой. Проверено тестами пакетов и lx-ci; на живом узле не проверялось.

- 📝 **Документация: путь соединения через ядро** ([SPEC 187](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/187-FAST_FAIL/SPEC.ru.md), запрос владельца 2026-12-19). Новый документ [lx-connection-path](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lx-connection-path.ru.md) (EN + RU): что ядро видит от программы через `tun`, два соединения и пакетный режим, ранний и основной проходы правил с таблицей действий, сниффинг и его цена для TCP, `resolve`, порядок отказов относительно `sniff`, отказ для UDP, замеры стенда 2026-12-19; `lx.fast_fail` и `tcp_lookahead` — формы, алгоритм, примеры, приём «граница», ошибки загрузки, ограничения. `lx-block` — раздел `lx.fast_fail`; `lx-config` §13 — строки ключей; ссылки из `lx-sniff`, `lx-config` и README.

#### v1.15.0-lx.1-rc.5

Пятый пререлиз линии 1.15 с ветки `lx-1.15`: четыре исправления и смена ключей WARP у `masque-client` поверх rc.4, без синка с апстримом. Апстрим 13.12 снова перезалил ветку `testing` после `v1.15.0-beta.1` (среди нового — перевод libbox на sing-ffi); синк отложен в следующий пререлиз. Сабмодуль `wireguard-go` сдвинут (`cadd7a2`).

- ⚠️ **MASQUE (`masque-client`): WARP задаётся только апстримными ключами, профиля `cloudflare` больше нет** ([SPEC 110](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) §13). С `v1.15.0-beta.1` у апстримного `masque-client` есть ключи для всего, что нужно WARP: `protocol: cf-connect-ip`, `capsule_include_context_id: false`, `address`, `http2_connect_mode: plain` с заголовками `Cf-Connect-Proto` и `Pq-Enabled`, клиентский сертификат и пин в `tls`. Ключи `profile`, `private_key` и `public_key` у `masque-client` сняты, конфиг с ними не загрузится (`unknown field`); сертификат из ключа регистрации и пин теперь готовит приложение, образец узла — в SPEC 110 §13. Outbound `masque` (тип, который пишут L×Box и лаунчер) не менялся. Проверено на NanoPi с живым WARP: по h3, по h2 и в автовыборе `warp=on`; при закрытом QUIC автовыбор уходит на h2 за 2,3–7,5 с против 2,4–5,4 с у outbound `masque`. Что заметит пользователь: апстримный клиент не пишет в лог, по какой версии HTTP поднялся туннель.

- ⚠️ **Tailscale между двумя устройствами на ядре 1.15 снова поднимает туннель.** Между двумя узлами на ядре 1.15 туннель Tailscale не поднимался вовсе: Taildrop (буфер обмена и файлы) падал через 25 с с `context deadline exceeded`, а SSH, выходной узел, маршрутизатор подсети и любые соединения на адрес соседа в tailnet молча не проходили. При этом ping по Tailscale показывал прямой путь. С узлом на ядре 1.14 всё работало. Причина: Tailscale этой линии (capability version 152) между двумя узлами, которые это поддерживают, включает постквантовое («hybrid») рукопожатие WireGuard, а наша вставка AmneziaWG в `wireguard-go` распознавала рукопожатия только по классическим размерам и отбрасывала длинные как «unknown type». Исправлено в `wireguard-go` (`cadd7a2`, ветка `lx-1.15`): на чистом WireGuard (без параметров AmneziaWG) гибридные инициация и ответ распознаются, в том числе с битом повтора. С параметрами AmneziaWG поведение прежнее. По той же причине была сломана и связь ядра 1.15 с официальным клиентом Tailscale 1.106 и новее: он тоже включает такое рукопожатие (capability version ≥ 152). Проверено тестами пакета `device` и двумя узлами Tailscale против локального сервера управления: до правки соединение не открывалось за 10 с, после — ответ за миллисекунды. На устройствах и эмуляторе, в том числе в паре с официальным клиентом, не проверялось: живого прогона после сдвига сабмодуля (регламент §1.4) до пререлиза нет, проверку проведут тестеры беты (решение владельца 2026-12-13).

- 🐛 **TCP: полузакрытое соединение больше не держится вечно** ([SPEC 186](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/SPEC.md), решение владельца 2026-12-13). Когда одна сторона TCP-соединения заканчивала своё направление, а другая была жива и своё не закрывала, ядро ждало её без срока: горутина копировщика, буферы и оба сокета жили до остановки ядра. У пользователя ядро дошло до 351 МБ при пределе 200 МБ и 4665 таких горутин; стенд на NanoPi через 5 минут держал 200 соединений из 200 на `direct`, WireGuard и MASQUE. Теперь после чистого окончания одного направления соединение закрывается целиком, если 2 минуты ни в одну сторону не прошло ни байта; пока данные идут, отсчёт начинается заново. Одинаково для обоих направлений, только TCP, настройки нет; закрытие пишет строку уровня debug `connection upload finished, download idle for 2m0s: closing`. Splice, read-waiter и счётчики трафика не отключаются: наблюдатель — обёртка-счётчик, которую копирование снимает первой. Дефект апстримный, `finishConnectionCopy`. Код — `route/conn_halfclose_idle_lx.go` и две строки `// lx:` в `route/conn.go`. Проверено тестами пакета под `-race` на loopback-TCP (без исправления красные); на стенде NanoPi (200 соединений, WireGuard и `direct` на обеих линиях, MASQUE на 1.15) через 2,5 минуты висящих не осталось, а соединение, по которому данные шли раз в минуту, прожило все 7 минут со всеми данными; короткие соединения стоят на 4–5 % больше CPU, скорость потока не изменилась. На линии 1.15 покрыт и путь, где соединение копирует сам sing-tun (`tun.GoConn.Splice`, мимо этого кода): вход tun со стеком `go` (и стеки `go` у `transport/device` и WireGuard), выход — сокет ядра: `direct`, а также trojan и v2ray-http без TLS. Без исправления стенд держал через него 200 полузакрытых соединений из 200 двадцать минут (по fd и около 10 КБ на соединение, без горутин). Исправление — в форке sing-tun (коммит `lx/186`, файл `stack_go_splice_idle.go` и четыре строки `// lx:` в `stack_go_splice.go`): тот же срок 2 минуты на колесе таймеров движка, без горутин; активность — байт через сокет в любую сторону и данные, которые подтвердило приложение. Если первым закончило приложение и ему доставлено всё, что прислала удалённая сторона, по сроку оно получает FIN (чистый EOF); если первой закончила удалённая сторона или приложение перестало подтверждать данные, а остаток ответа ещё лежит в сокете, — RST, чтобы обрезанный ответ не выглядел целым; срок действует и когда закончены оба направления, а FIN приложению застрял за непрочитанными данными. Закрытие — через 2 минуты после последнего байта через сокет и от 2 до 4 минут, если осталась только доставка приложению. Строка debug без id соединения: `go: connection upload finished, download idle for 2m0s: closing <источник> => <назначение>`. Проверено тестами форка под root в `lx-ci` (без взвода красные); стенд NanoPi для этого пути — впереди.
- ⚠️ **Что заметит пользователь ([SPEC 186](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/SPEC.md)):** клиент, который отправил запрос, закрыл свою сторону и ждёт ответ дольше 2 минут без единого байта (пакетный запрос через `nc`, медленный HTTP/1.0-бэкенд), и приложение, которое полузакрыло соединение и 2 минуты не читает, теперь обрываются через 2 минуты. На линии 1.15, когда вход — tun со стеком `go`, а выход — `direct` (или trojan и v2ray-http без TLS), есть ещё один случай: сервер дописал ответ и закрыл свою сторону, а приложение держит свою открытой и 2 минуты ничего не шлёт — по сроку соединение сбрасывается, и следующее чтение или запись приложения вернёт ошибку «connection reset». Там же закрытие может прийти позже, через 2–4 минуты, если приложению оставалось только дочитать уже полученные данные. Обычные соединения, где обе стороны открыты, не затрагиваются.

- 🐛 **OpenVPN: сертификат из файла Windows больше не роняет старт** ([SPEC 185](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/185-OPENVPN_INLINE_PEM_CR/SPEC.md)). Если встроенный сертификат или ключ узла `openvpn` задан массивом строк, порезанных из файла с CRLF, у каждой строки оставался `\r`, строка END превращалась в `-----END …-----\r`, и `encoding/pem` блок не находил: `load TLS configuration: tls: failed to find any PEM data in certificate input`, весь box не стартовал. Теперь во встроенном материале каждый `\r\n` и голый `\r` становятся `\n`; текст без `\r` уходит как раньше, файлы `*_path` не трогаются (с CRLF они и так читались). Дефект апстримный. Код — `protocol/openvpn/material_lx.go` и блок `// lx:` в `endpoint.go`. Проверено тестами пакета на настоящей паре сертификат и ключ; на живом сервере не прогонялось.

- ⚠️ **Десктопная сборка больше не падает на ключах сна WireGuard** ([SPEC 098](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.md) §3, решение владельца 2026-12-13). L×Box по умолчанию пишет в конфиг `lx.wg.idle` (сон 30s/5m, `lazy_build`, `build_max`), даже без WireGuard-узлов. Такой конфиг, запущенный на компьютере, ронял ядро на старте: `lx.wg.idle.* is set but this build lacks idle-suspend support; …` (жалоба в чате поддержки 13.12, Linux). `sing-box check` эту ошибку не ловил: роутер он не запускает. Теперь сборка без `with_lx_idle_suspend` стартует, пишет один `WARN` `lx.wg.idle.* is ignored: this build lacks idle-suspend support (mobile-only feature), WireGuard endpoints stay up` и держит все endpoint'ы поднятыми, как и раньше без блока. Мобильная сборка не менялась. В том числе не действуют `lazy_build` и `build_max`: приёмка перед выпуском нашла, что ленивая сборка и лимит туннелей тегом закрыты не были, и с таким конфигом туннели на компьютере строились бы первым обращением, а при более чем пяти WG-узлах разбирали бы друг друга; теперь без тега их нет (`protocol/wireguard/lazy_build_stub_lx.go`). Проверено тестами пакета `route` без тега (ключи блока по одному и вместе, явный `teardown: "0"`, `buffers` и `connected_socket` без предупреждения) и тестом пакета `protocol/wireguard` в обоих вариантах сборки; собранное ядро с таким конфигом вживую не запускалось.

- 🔎 **Известное поведение: долгая пауза приёма рвёт соединение.** Если получатель за tun дольше примерно 77 с не подтверждает уже отправленные ему данные (программа поставила загрузку на паузу, устройство уснуло или сменило Wi-Fi), часть TCP-соединений на пути tun со стеком `go` обрывается сбросом или не отдаёт остаток после возобновления. Это предел повторов стека апстрима (8 повторов от 300 мс), к SPEC 186 не относится и есть в rc.4. Решение владельца 2026-12-14: оставить как есть.

- 🔎 **Что не проверено вживую.** Новая сборка `masque-client` против настоящего WARP не запускалась: 13.12 вживую (h3, h2, auto) проверены те же апстримные ключи на сборке до удаления профиля; код после этого только потерял ветку профиля, outbound `masque` не менялся. Коммиты по `masque-client` приняты по тестам пакетов и CI, без отдельного судьи (решение владельца 2026-12-14). Tailscale на устройствах проверят тестеры беты.

#### v1.15.0-lx.1-rc.4

Четвёртый пререлиз линии 1.15 с ветки `lx-1.15` (SPEC 155). Синк линии 1.15 с апстримом `v1.15.0-beta.1` (`upstream/testing` `f2f39e661`, 2026-12-12; SPEC 155):
у апстрима это первая бета. Ветку `testing` снова перезалили (теперь она стоит на `v1.14.9`), прежняя
база `bbfdc9d5c` в неё не входит, поэтому мерж трёхсторонний с явной базой `bbfdc9d5c`; вершина
`testing` теперь предок `lx-1.15`, следующий синк считается от неё. 17 конфликтов, все на швах lx.
Форк `sing-tun` влит до пина `5f062b671157` (ветка `lx-1.15` = `0aaab12`, без конфликтов, наша дельта
совпала байт в байт); `wireguard-go` и `utls` не менялись. Go 1.27.5, как у апстрима.

Что пришло от апстрима (главное):

- HTTP/2 у клиентов и серверов переведён на `net/http` (новый пакет `transport/http2client`):
  HTTP-прокси, MASQUE, v2ray HTTP, gRPC lite. HTTP/3 при таймауте QUIC-рукопожатия теперь уходит
  на HTTP/2.
- `masque-client`: ключи `protocol`, `http2_connect_mode` (`extended`/`plain`),
  `capsule_include_context_id`, `address` (статические адреса туннеля без ADDRESS_REQUEST).
- Новый endpoint IKEv2 (`ikev2-client`, `ikev2-server`) и DNS-сервер `ikev2`, тег `with_ikev2`.
- OpenVPN и OpenConnect на переделанных сессиях `sing-openvpn`/`sing-openconnect`; общая обработка
  DNS search domain у VPN.
- Поставщики сертификатов создаются до endpoint'ов и разрешаются одинаково для endpoint'ов и TLS.
- TUN: ключ `file_descriptor` убран (внешний дескриптор Linux теперь обрабатывает стек sing-tun);
  Android: auto-redirect и маршруты платформы, мостовой IPv4 на мобильной сети.
- Tailscale 1.106.3 и переавторизация; REALITY: фолбэк-запрос на `net/http`.

Что сделано у нас:

- 🔧 **MASQUE, профиль `cloudflare` на апстримных ключах** (SPEC 110). Три шва профиля апстрим
  сделал своими ключами с тем же смыслом: токен `cf-connect-ip` → `protocol`, статические адреса →
  `address`, капсулы без context ID → `capsule_include_context_id: false`. Профиль теперь заполняет эти
  ключи, если их нет в конфиге; наш ключ `address` снят, его место занял апстримный с тем же именем и
  смыслом, конфиги не меняются. Свой остался обычный CONNECT на HTTP/2 с заголовками
  `Cf-Connect-Proto`/`Pq-Enabled` и `Capsule-Protocol`: у апстримного `plain` провод другой (без
  `Capsule-Protocol`), против WARP он не проверялся. Срок ответа CONNECT на HTTP/3 (3 с), настройка
  `0x276` и отказ от HTTP/1.1 — без изменений, но апстримный фоллбэк по таймауту QUIC отдаёт рукопожатию
  половину оставшегося срока: внутри наших 3 с QUIC-рукопожатие WARP теперь ограничено 1,5 с. Две мелочи ушли с переходом: отладочная строка о
  проигнорированном ADDRESS_ASSIGN и context ID в капсулах HTTP/3 без датаграмм (WARP так не ходит).
- 🔧 SPEC 161 перенесён на новый HTTP/2: апстрим по-прежнему не ограничивает обмен CONNECT сам,
  `handshakeContextLx` стоит в `roundTripHTTP2`, `connectAndClose`, `openTunnelHTTP1AndClose` и в
  `openStream` HTTP/3.
- 🔧 gRPC lite: пути `service_name` в форме Xray (SPEC 093) — на новом клиенте и сервере. Наша правка
  утечки при неудачном дозвоне v2ray HTTP/2 и gRPC lite снята: новый `http2client` закрывает поток сам.
  Тест SPEC 082 оставлен на чтение тела; половина про отложенную установку ушла вместе с кодом.
- 🔧 SPEC 092 (имя и тег в ошибке создания) перенесён на новое место создания поставщиков сертификатов;
  SPEC 175 в поставщике Tailscale — внутрь новой стадии `Start`.
- 🆕 Тег `with_ikev2` добавлен в `LX_TAGS`, в базовый набор `lx-ci` и в AAR, как `with_openvpn`.

`lx-ci` на вершине синка зелёный ([49006857651](https://github.com/Leadaxe/sing-box-lx/actions/runs/49006857651)). Не проверено: живой WARP (оба вида CONNECT), IKEv2 на
живом сервере, устройство.

#### v1.15.0-lx.1-rc.3

Третий пререлиз линии 1.15 с ветки `lx-1.15` (SPEC 155): всё из `rc.2` и из `lx`
по `2f11bfb0c`.

- 🐛 **WireGuard/AWG: старт ядра больше не виснет при ленивой сборке и лимите туннелей** ([SPEC 097](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/097-LAZY_WG_DEVICE_BUILD/SPEC.md)) — перенесено с `lx`, тест воспроизводит дедлок на коде 1.15.

#### v1.15.0-lx.1-rc.2

Второй пререлиз линии 1.15 с ветки `lx-1.15` (SPEC 155), под выпуск L×Box на ядре 1.15. База —
`upstream/testing` `bbfdc9d5c` (sing-box `v1.15.0-alpha.18`), у апстрима это альфа; из `lx` влито
всё по `v1.14.9-lx.54` и невыпущенное `lx.55` (вершина `59d8a9e28`: после тега на `lx` — документы
TrustTunnel и страницы сторонних проектов и исправление SPEC 184). Ветка `lx` и линия `v1.14.x-lx.N` не затронуты. Синк апстрима
`v1.14.9` (`upstream/stable` `45705f2fd`), пришедший с `lx`, на 1.15 не переносится: база прежняя,
апстримные файлы и зависимости остаются как в `testing`. Из него перенесены бэкпортами две правки
апстрима: `61c433762` — неудачный дозвон транспортов v2ray HTTP/2 и gRPC lite больше не оставляет
висящую горутину; `62d6fd375` — `tun.loopback_address` в сборках App Store отклоняется с ошибкой
(наши сборки не App Store, поведение не меняется); интерфейс платформы libbox получил метод
`UnderAppStore()`, и приложение, которое его реализует, должно его добавить, как и на `lx.54`. Третья,
`8bc288a08` — macOS `auto_route` не удаляет маршруты других интерфейсов и ставит префикс IPv6
интерфейса, — живёт в `sing-tun`: её коммиты `076c8b8` и `9920e84` влиты в форк `sing-tun` линии 1.15.
Форк-сабмодули: `wireguard-go` (`fd44b0d`) и `sing-tun` (`7934284`) на ветках `lx-1.15` —
коммиты, которых требует
`go.mod`, плюс наша дельта; `utls` тот же, что в `lx.52`. Go 1.27.5 — свежий выпуск линии 1.27, апстрим собирает
`testing` на 1.27.4 (`go.version`, SPEC 049; на 1.14 по-прежнему 1.26.11); бинарь для старых macOS 10.13–12 — апстримным
Go 1.27.4 с заплатками SagerNet, как у апстрима. `pion/dtls` v3.1.13 и `pion/transport` v5 — наши, как на `lx`; NDK r28c.

- ⚠️ **Что не проверено.** Ограничение обмена CONNECT (SPEC 161) у туннеля `masque-client`
  тестом не покрыто (h1, h2 и h3 покрыты). На устройстве срез не запускался. На NanoPi: стенд самовосстановления WireGuard с
  искусственно оборванным путём и живой WARP — AWG (24 запуска, первое рукопожатие ни разу не
  потерялось, поэтому исправление на живой сети не показано) и MASQUE h2/h3 (узел поднимается,
  трафик идёт). Живой tailnet и `tailcat` с клиентами не проверялись.
- 🔀 **Влито невыпущенное `lx.53`** (2026-12-10): `auto_redirect` пишет в лог, что он обнулил в
  `rp_filter` и что вернул (SPEC 173, форк `sing-tun`); спеки на английском с русской копией
  `.ru.md`.
- 🐛 **DNS по UDP: запрос не теряется, когда пул соединений сбрасывается под ним** ([SPEC 177](../SPECS/TASKS/177-DNS_UDP_QUERY_RETRANSMIT/SPEC.ru.md), из
  `lx.54`). Первый запрос с EDNS0 больше 2048 сбрасывает пул, и соседний запрос, уже отправленный по старому
  соединению, кончался ошибкой `use of closed network connection`. Теперь он отправляется заново, не больше трёх
  раз. Код пула на 1.15 тот же, что на 1.14; тест гонки — 300 прогонов под `-race` на Mac.
- 🐛 **Android: перезапуск ядра больше не оставляет в памяти прошлый экземпляр** ([SPEC 184](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.md), из
  невыпущенного `lx.55`). Каждый Stop→Start VPN в том же процессе оставлял предыдущий экземпляр ядра в памяти,
  около 9–10 МБ за перезапуск: общий логгер, рекордеры отчётов сервера команд и объекты, отданные
  приложению, держали прежний экземпляр. Теперь остановленный экземпляр освобождается; API для L×Box не
  менялся. Код тот же, что на 1.14; на 1.15 проверено тестами libbox и lx-ci; на устройстве не прогонялось.
- 🔀 **Влито `lx.54`** (`v1.14.9-lx.54`, вершина `acbcc45ec`, 2026-12-11):
  - 🆕 REALITY: необязательное поле `tls.reality.client_version` — версия, которую клиент объявляет
    серверу; без поля по-прежнему `26.3.27`, неверное значение — ошибка при загрузке
    ([SPEC 053](../SPECS/TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.ru.md) §1.5). Код тот же, что на 1.14.
  - 🐛 MASQUE: ответ на CONNECT-IP ждут не дольше 15 с, затем ошибка
    `masque: no answer to CONNECT-IP within 15s: …`
    ([SPEC 108](../SPECS/TASKS/108-MASQUE_UNBOUNDED_WAITS/SPEC.ru.md) §2.4). На 1.15 это outbound
    `masque` (h3 и h2); endpoint апстрима `masque-client` и так ограничивает открытие туннеля своим
    сроком 15 с. Тесты пакета под `-race` на 1.15 зелёные.
  - Прочее: Taildrop, выключенный демоном из-за папки или негодного `tailscale.taildrop_owner`, виден в
    `/admin/info.path_problems` (папка, причина, что выключено), запись живёт до перезапуска службы;
    лаунчер больше не отправляет в консоль Tailscale
    ([SPEC 183](../SPECS/TASKS/183-LXD_FOREIGN_DIRS/SPEC.ru.md) §3.2). Тесты срока закрытия ядра `lxd`
    дают записи 30 с вместо 1 с. Документы: TrustTunnel (перенос узла из приложения AdGuard VPN),
    страница сторонних проектов, REALITY `client_version` в справочнике конфига.
- 🔀 **Влито `lx.53` (`8456c71f3`) и правка после него до `92d8e2a60`** (2026-12-11): работа демона `lxd`, как на линии 1.14.
  - `daemon.json` по секциям, своя папка ядра `core.dir`, старый плоский вид переводит сам демон, `lxd update`
    сохраняет `daemon.json` для отката, каталоги узлов `0700` ([SPEC 180](../SPECS/TASKS/180-LXD_DAEMON_JSON_SECTIONS/SPEC.ru.md)).
  - Taildrop под демоном: принятые файлы во временной папке системы, папка узла по тегу, явные пути
    Tailscale вне зоны остаются с `WARN` (SPEC 180).
  - Принятые через Taildrop файлы принадлежат `tailscale.taildrop_owner` (по умолчанию `nobody`), права
    `0600`, папки остаются за root; папка, которой нельзя пользоваться, выключает Taildrop на своих узлах
    ([SPEC 181](../SPECS/TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.ru.md)). Хук ядра на 1.15 стоит там же, где на
    1.14: в собственном приёмнике Taildrop sing-box сразу после открытия недокачанного файла, и срабатывает на
    каждый приём, в том числе при докачке; Tailscale 1.106 в этот путь не входит. Тест без вставки красный;
    тесты с настоящими владельцами идут под root в lx-ci, на Mac не запускались.
  - Папка, куда может писать другой пользователь, выключает свою функцию демона; чужая папка состояния —
    единственный отказ старта: под менеджером служб демон ждёт исправления, проверяя раз в минуту, и выходит
    через час; адреса канала управления ждёт так же, пробуя раз в 2 с. Пределы перезапусков: procd
    `respawn 600 5 10` вместо `3600 5 0`, systemd `StartLimitIntervalSec=600`, `StartLimitBurst=10`
    ([SPEC 183](../SPECS/TASKS/183-LXD_FOREIGN_DIRS/SPEC.ru.md)).
  - Срок на закрытие ядра: не закрылось — демон пишет строку в журнал, кладёт `core_close_timeout.json`
    и завершается, система служб поднимает его с последним рабочим конфигом
    ([SPEC 182](../SPECS/TASKS/182-LXD_CORE_CLOSE_DEADLINE/SPEC.ru.md)). Наблюдатель стоит первой строкой
    `Box.Close`, как на линии 1.14: и обычное закрытие, и закрытие при неудачном старте проходят через него
    (тест без строки красный).
  - Шаблоны службы OpenWrt перезапускают демон после выхода по сроку закрытия (SPEC 182); предел — в SPEC 183 выше,
    в английском и русском установщиках одинаковый.
- 🐛 **WireGuard/AWG: самовосстановление при постоянном трафике** ([SPEC 041](../SPECS/TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md),
  из `lx.53`). Узел с умершим путём не пересоздавал сокет, пока через него шёл трафик: каждый пакет
  перезапускал ожидание рукопожатия. Теперь трафик не сбивает идущее рукопожатие, и узел
  пересоздаёт сокет примерно на 15-й секунде. Форк `wireguard-go` на ветке `lx-1.15` — `fd44b0d`
  (`79944c3` плюс то же исправление, что на линии 1.14).
- ⚠️ **Обход зависания при закрытии `tailscale` на этой линии не нужен** ([SPEC 178](../SPECS/TASKS/178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.ru.md),
  из `lx.53`). Зависание сидит в gVisor-netstack tailscale линии 1.14; в tailscale линии 1.15
  netstack переписан на стек `sing-tun`, очереди, в которой вставало закрытие, нет. Правка 1.14 не
  перенесена, закрытие идёт апстримным путём. Страж — тест: 300 TCP-соединений внутри netstack
  работающего endpoint'а, закрытие ядра под ограничением 10 с; закрывается примерно за 10 мс.
- 🐛 **UDP-сессии из tailnet закрываются по `udp_timeout` и на этой линии** ([SPEC 179](../SPECS/TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.ru.md),
  из `lx.53`). Дефект на 1.15 тот же: netstack tailscale отдаёт UDP-поток из tailnet endpoint'у с
  выключенным сроком, и сессия держит две горутины и два сокета до остановки ядра. Тест стенда без
  правки красный (сессия жива и через 4 с при `udp_timeout: 1s`). Правка в форме 1.15 — срок
  ставится на соединение в начале `NewPacketConnectionEx`; сессия закрывается после `udp_timeout`
  тишины в обе стороны (по умолчанию 5 минут), сроки протоколов (DNS 10 с) не меняются. Тест
  зелёный; на роутере не прогонялось.
- 🐛 **`tailcat`: UDP-сессии клиентов закрываются после 5 минут тишины** ([SPEC 179](../SPECS/TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.ru.md) §5).
  Входящий `tailcat` отдавал UDP-поток клиента маршрутизатору без срока, и поток неизвестного
  протокола держал две горутины и два сокета до остановки ядра. Теперь сессия закрывается после
  5 минут тишины в обе стороны (срок ядра по умолчанию; своей опции у `tailcat` нет); пакет в
  любую сторону продлевает её, сроки протоколов (DNS 10 с) не меняются. Тест стенда с настоящими
  netstack и маршрутизатором, без правки красный; с живыми клиентами не прогонялось.
- 🐛 **WireGuard/AWG: статус пиров после паузы сети показывает новую сессию** ([SPEC 114](../SPECS/TASKS/114-WG_PEER_STATUS/SPEC.ru.md)).
  После паузы сети (на Android — после выключения экрана) статус пиров показывал время рукопожатия
  и счётчики сессии, которую пауза уже уничтожила. Теперь после пробуждения сети рукопожатие — `0`,
  счётчики сессии идут с нуля, после первого рукопожатия время новое. На линии 1.14 статус и раньше
  был верным: при переносе на 1.15 эта часть выпала. Тест на паре узлов через loopback; на устройстве не проверялось.
- 🐛 **WireGuard/AWG: пробуждение сети при остановке ядра не открывает сокет заново** ([SPEC 030](../SPECS/TASKS/030-FAST_BOX_SHUTDOWN/SPEC.ru.md)).
  Если сеть просыпалась, пока ядро останавливалось, узел поднимался и снова открывал сокет, который
  предварительный проход остановки только что закрыл; закрытие потом всё равно его гасило. Теперь
  после начала остановки пробуждение сети узел не поднимает.
- 🐛 **WireGuard/AWG: живое тихое TCP-соединение снова не даёт усыпить узел** ([SPEC 020](../SPECS/TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md)).
  На 1.14 усыпление узла по простою (`lx.wg.idle`, сборки L×Box) и вытеснение из бюджета сборки
  (SPEC 097) пропускали узел с открытым TCP-соединением: счётчик вёл стек gVisor. На 1.15 счётчик
  всегда был 0, и тихое соединение (push-сокет мессенджера) держало узел бодрым только трафиком:
  меньше 4 КБ за окно — и узел усыплялся под живым соединением: пока узел спит, данные по нему не
  доходят, а разборка узла его обрывает. Теперь устройство само считает TCP-соединения, которые
  кончаются в его стеке (открытые ядром через узел и открытые пиром в узел), и узел с таким
  соединением не усыпляется и не вытесняется, как на 1.14. Поток TUN, который роутер пересылает в
  узел пакетами (до маршрута нет `sniff`), не считается — так было и на 1.14. Тест на паре узлов
  через loopback; на устройстве не проверялось.
- 🔀 **Влит `lx` до `v1.14.8-lx.52`** (2026-12-09): всё, что вышло на линии
  1.14 с `lx.37-rc.3`, — секции ниже. Режимы `urltest` (`fastest`, `balancer`, `failover`) и новая
  модель штрафов `fastest`, счётчики правил в `GetRules`, STUN-тест через роутер со стадиями,
  `InspectRuleSet`, `ClearDNSCache`, лёгкий список групп и `GetGroup`, `lxd` (состояние Tailscale,
  автоуборка, `update`), повтор DNS-запроса по UDP, возврат `rp_filter` после `auto_redirect`,
  восстановление TCP через TUN после исчерпания дескрипторов, приманки AWG без байтов reserved.
  Форки `wireguard-go` и `sing-tun` — на ветках `lx-1.15` с теми же правками. SPEC 155 §5a.
- 🔀 **Седьмой синк с перезалитым `upstream/testing`** (`3e6a65787` → `bbfdc9d5c`, `1.15.0-alpha.18`):
  tailscale 1.106.3, свежие `sing`, `sing-quic`, `quic-go`, `sing-tun` (форк на пине
  `decb0699c650`), `TailscaleReauthenticate` в командном API.
- 🐛 **HTTP-узел не висит на молчащем прокси и на 1.15 (SPEC 161).** Апстрим в `alpha.18` убрал
  свои ограничения обмена CONNECT; они возвращены швом в `transport/http` (15 с после TCP-дозвона) —
  CONNECT по HTTP/1 и h2, открытие туннеля. SOCKS ограничен так же, как на линии 1.14.
- 🐛 **HTTP-узел с `version: 3` не висит на молчащем прокси** ([SPEC 161](../SPECS/TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.ru.md)).
  CONNECT по HTTP/3 остался без предела: прокси, который принял QUIC-соединение и не ответил на
  CONNECT, держал дозвон узла бесконечно, каждый повтор клиента добавлял ещё один. Теперь дозвон
  кончается ошибкой через 15 с, как по HTTP/1 и h2; установленный туннель предел не трогает. Тест
  с HTTP/3-сервером на loopback. Открытие туннеля `masque-client` по HTTP/3 вне профиля WARP по-прежнему
  ждёт ответа без предела.
- 🐛 **Узел OpenVPN или OpenConnect не висит минуту на молчащем адресе** ([предел дозвона через
  стек туннеля](../SPECS/TASKS/052-NETSTACK_CONNECT_DEADLINE/SPEC.ru.md)). На 1.15 апстрим перевёл
  оба протокола на общий стек, и предел с линии 1.14 потерялся: TCP-дозвон к адресу, который не
  отвечает, ждал все повторы SYN, около минуты. Теперь он, как у WireGuard, кончается ошибкой
  через 15 с; так же ограничены апстримные MASQUE-эндпоинты и аутбаунд tailcat.
- ⚠️ **`InspectRuleSet` печатает одиночный адрес без маски** (`1.2.3.4`, на линии 1.14 —
  `1.2.3.4/32`): так его отдаёт набор адресов апстрима на этой линии.
- 🧪 Проверено: сборка с `LX_TAGS` и без тегов, `go vet`, тесты затронутых пакетов, `lx-ci` на
  ветке, loopback-стенд с `http`- и `socks`-узлами, `check` на конфигах генератора
  L×Box, AAR (`lx-build` 48188822671, срез до вливания `lx.53`) и его Java-поверхность против линии 1.14, машинная сверка
  форков с `go.mod` и версий зависимостей с `testing` (runbook, разделы 1.1 и 2a). APK с этим AAR
  не собирался.
- 🐛 **HTTP-прокси замечает уход клиента при обычном `http://`-запросе** ([SPEC 162](../SPECS/TASKS/162-HTTP_FORWARD_CLIENT_GONE/SPEC.md),
  [issue #84](https://github.com/Leadaxe/sing-box-lx/issues/84)). Пока прокси ждёт ответа сайта, он в
  фоне следит за сокетом клиента; если клиент ушёл, соединение через узел закрывается целиком, без
  ответа 502 и без ERROR в логе.
- 📌 **Синк `upstream/testing` `3e6a65787`**: Go 1.26 (`go.version` go1.26.11), quic-go 0.66, tailscale
  1.106.1, форк `wireguard-go` на `dev` апстрима `5825d80` (slab-буферы, малые буферы для пакетов,
  датаплейн по очередям). Нога Windows 7 в релизе собирается Go 1.27.4 по скрипту апстрима.
- ⚠️ **`lx.wg.buffers` на новых буферах (SPEC 158/160).** `send_by_mtu` по умолчанию `false` (путь
  апстрима), `true` — чтение пакета сразу в свой буфер; новый ключ `receive_copy`
  (`auto` | `memory` | `speed`, по умолчанию `memory`); `read_datagram_count` принимается, ничего не
  делает и выдаёт предупреждение об устаревании.
- 🔧 **AmneziaWG на slab-буферах**: при S4 или хвостах AWG 3.x каждый исходящий пакет лежит в своём
  буфере, раскладка не залезает в соседний пакет пачки. Обычный WireGuard идёт путём апстрима.
- 🔧 **Профиль `cloudflare` не спускается на HTTP/1.1 (SPEC 110, Ш8).** `version: 1` с профилем —
  ошибка конфига; спуск на h1 в работе заканчивается ошибкой без запроса к серверу. Туннеля на h1
  у WARP нет (`404` на `Upgrade`, `400` на `CONNECT`, 16 форм запроса), раньше в лог попадал этот
  статус вместо причины.
- 🔀 **Влит `lx` до `v1.14.4-lx.36-rc.1`**: ключи сна WG переехали в `lx.wg.idle` (старые имена —
  ошибка загрузки), новые `lx.wg.buffers` (`read_datagram_count`, `send_by_mtu`) и
  `lx.wg.connected_socket` (SPEC 158 часть 2, SPEC 160), дешевле отправка на прямом пути — через
  форк `wireguard-go`.
- 🔀 **Четвёртый синк с перезалитым `upstream/testing`** (`3dd8aa48d` → `039d829d2`), SPEC 155 §5a.
- 🔀 **Влит `lx` до `v1.14.4-lx.36`**: пакетные буферы очереди WireGuard вместо 64 КиБ на пакет
  (SPEC 158, форк `wireguard-go`), замок записи потоковых DNS-ответов и запросов через
  мультиплексор (SPEC 157), замена rule-set, на который указывает конфиг, в `lxd` (SPEC 159),
  синк `upstream/stable` от 2026-11-23.
- 🔀 **Третий синк с перезалитым `upstream/testing`** (`a13dbe1f7` → `3dd8aa48d`): после мержа `lx` по
  существу совпадал — апстримные правки пришли через `stable`; изменились доки. SPEC 155 §5a.
- 🔀 **Влит `lx` до `v1.14.4-lx.35`**: `lx.sniff_guard` вместо `lx.quic_sniff_decoy` и дефолта
  разреза ClientHello под `detour` (SPEC 060), явное `record_fragment: false` (SPEC 156), гонка
  выбора urltest на пути dial (#69), отменённый запрос DNS-группы не штрафует участника (#68),
  самоисцеление rebind WG по выбору и одна инициация после него (SPEC 041), AWG 3.x без аллокаций на
  пакет, `xhttp.padding` в цепочках, форк `utls` на `v1.9.0-alpha.1`. Обёртка `lx.sniff_guard` над
  outbound'ами получила вариант для HTTP-outbound'а линии 1.15. Форки: `wireguard-go` с работой
  линии 1.14, `sing-tun` на пине `testing` `40bd6cff5647`.
- 🔀 **Влит `lx` до `v1.14.4-lx.33`**: объектный `lx.quic_sniff_decoy`, удалённый
  `lx.awg_masquerade`, путь через `direct` в `detour` (SPEC 151, 153).
- 🔧 **`masque-client`: усечение датаграмм (SPEC 150) и защита от сниффинга (SPEC 060).** В rc.1 у
  endpoint'а не было ни того, ни другого. С `lx.sniff_guard` endpoint — узел: h3 охраняется на
  сокете обёрткой UDP-диалера, h2 — открытием туннеля внутри попытки узла. В `nodes.outbound_type`
  тип называется `masque-client`.
- ✨ **Профиль `cloudflare`: ключи регистрации и умолчания (SPEC 110).** `private_key` — ядро само
  выпускает клиентский сертификат; `public_key` — пин ключа эндпоинта. Без явных значений профиль
  ставит SNI `www.cloudflare.com`, authority `cloudflareaccess.com`, keepalive 30 с и включает TLS.
  Узел WARP пишется сервером, двумя ключами и адресами.
- ✨ **Outbound `masque` вернулся рядом с `masque-client`** (решение владельца от 2026-11-26).
  Доступны оба: `masque` — outbound форка, как на `lx` (FEATURE 009, SPEC 021), вместе с
  `lx.masque.idle_timeout`; `masque-client` — endpoint апстрима со слоем WARP форка (SPEC 110).
  Без gVisor outbound работает на generic stack device апстрима (`transport/device`), GRO перед
  стеком нет. `lx.masque.idle_timeout` снова принимается и действует на outbound `masque`; у
  `masque-client` таймера простоя нет, усыпление — `on_demand`.
- 🔧 **`masque-client` через `detour`: дедлайн чтения для quic-go (SPEC 146)** — неудачный h3-dial
  через conn без `SetReadDeadline` больше не зависает.
- 🐛 **`masque-client` терял h3 на узком пути (SPEC 028).** quic-go запрещал фрагментацию на сокете
  поверх настройки диалера; первый пакет 1359 байт не проходил через путь уже него. Теперь
  фрагментация по умолчанию разрешена, как у outbound'а 1.14; `udp_fragment: false` её запрещает.
- 🔧 **Тест соединения (SPEC 139) видит `masque-client`**: стадия `auth` с возрастом и версией HTTP
  туннеля.
- 🔧 **Достижимость WG-узлов считает апстрим (SPEC 020).** Свой обход дерева маршрутизации и точки
  инвалидации в `selector`/`urltest` удалены; idle-тик, probe-гейт urltest и потолок сборки читают
  множество апстримного `ReferenceManager`. Сидами стали ещё входящие, сервисы, HTTP-клиенты и
  правила с учётом clash-режима. Пороги, освобождение устройств, ленивая сборка, потолок и
  выключатель без изменений.
- 🔧 **У WG-устройства один владелец сна (SPEC 020).** Апстримный `on_demand` усыпляет и будит узел
  через наш учёт состояний: узел виден как `asleep`, выключенный вручную не будится, ключ сочетается
  с `lx.wg.*`.
- 🐛 **Пакет будил усыплённый WG-узел мимо учёта.** Транспорт апстрима поднимал устройство на пути
  маршрутизируемых пакетов сам: узел работал в состоянии `asleep` и больше не усыплялся, узел,
  выключенный через `SetEndpointEnabled`, оживал. Пробуждение идёт через хук протокольного слоя.
- 🔀 **Синк с перезалитым `upstream/testing`** (`9f1cd1ef7` → `a13dbe1f7`, 29 файлов): зона
  link-local адресов в диалере и листенере, правки DNS-роутера, `direct`, tailscale, auto-redirect;
  `quic-go` mod.13, свежие `sing`, `sing-quic`, `sing-tun` (форк влит до `79ed0653fdc6`). SPEC 155 §5a.
- 🧹 Удалена неиспользуемая обёртка `interrupt.SingPacketConn` (остаток хотфикса SPEC 064; точка
  вызова ушла с синком v1.14.4). Тесты 064 и 084 остаются стражами.
- 📎 Доки `README` и `lx-config` §4 описывают WARP на outbound `masque` и на `masque-client`; в
  rc.1 они называли слой несделанным.
- 🔀 **Влит `lx` до `v1.14.4-lx.37-rc.2`**: тестовый outbound `impair` (SPEC 164, тег
  `with_lx_impair`), `tls.fragment` с сервером без подтверждений (SPEC 163), самоисцеление пула
  `round_robin` (SPEC 138), `chain` как перезапись `detour` и ключ `lx.detour` (SPEC 165), синк
  `upstream/stable` до `060f54a9a` (SPEC 166); хотфиксы 161, 130, 157, 045 сняты, как на `lx`.
  Выравнивание MTU и фильтры `lx.detour` охватывают и `masque`, и `masque-client`.
- 🔀 **Синк с перезалитым `upstream/testing`** (`039d829d2` → `bce809172`), SPEC 155 §5a.

#### v1.15.0-lx.1-rc.1

Первый пререлиз линии 1.15 с ветки `lx-1.15` (SPEC 155). База — `upstream/testing` `9f1cd1ef7`
(sing-box `v1.15.0-alpha.13` + 2), у апстрима это альфа. Ветка `lx` и линия `v1.14.4-lx.N` не
затронуты; в `lx` 1.15 не вливается раньше беты апстрима. Нумерация `lx.N` у линии 1.15 своя.
Форк-сабмодули: `wireguard-go` и `sing-tun` на ветках `lx-1.15` (пины `testing` + наша дельта),
`utls` без изменений, `gvisor` снят. Go 1.26.10; `go.mod` `go 1.26.0`.

- 📌 **Мерж `upstream/testing`** (44 коммита поверх v1.14.4): собственный TCP/IP-стек `sing-tun`
  вместо gVisor у WireGuard, Tailscale, OpenVPN, OpenConnect; endpoint'ы `masque-client` и
  `masque-server`; переписанный HTTP-прокси; `on_demand` у endpoint'ов; tailcat. 18 конфликтов,
  перечень — в сообщении merge-коммита и SPEC 155 §3.
- ⚠️ **Тег `with_gvisor` и сабмодуль `gvisor` сняты.** `LX_TAGS` без `with_gvisor`, с новыми
  `with_acme`, `with_ccm`, `with_ocm`, `with_cloudflared`, `with_usbip` (AAR `usbip` и `clash_api`
  не несёт). Приложениям — убрать `with_gvisor` из пина тегов. Дефект SPEC 048 в новом стеке
  проверен по коду: класса нет.
- ⚠️ **Outbound `masque` удалён, вместо него endpoint `masque-client`** с ключами форка `profile`
  (`standard` | `cloudflare`) и `address` (SPEC 110). Старый тип отдаёт поясняющую ошибку. WARP:
  `profile: cloudflare`, `address` из регистрации, `path: "/"`, `headers.Host:
  cloudflareaccess.com`, сертификат и пин — стандартным блоком `tls`. `lx.masque.idle_timeout`
  парсится и ни на что не влияет; усыпление — апстримный `on_demand`.
- 🔧 **WireGuard/AWG на апстримной модели состояния**: `Initialize` отдельно от конструктора,
  устройство под `stateAccess`; свой отвязанный pause-обработчик со штампом очерёдности (SPEC 071)
  снят — апстрим применяет pause-событие в отдельной горутине сам. Ленивая сборка (097), teardown (020), rebind
  (041), маскарад (009/153), статусы пиров (145) перенесены.
- 🐛 В порте найден и исправлен до пререлиза: ленивый WG-endpoint падал на первом dial
  (`Initialize` стоял после ветки lazy).
- ⚠️ **Известные ограничения пререлиза**: счётчик established-потоков для idle-тика SPEC 020
  недоступен (тик работает по дельте байтов); `on_demand` и `lx.wg.idle_suspend` вместе не
  валидируются; на Android и с TUN-inbound не запускалось; Tailscale, OpenVPN, OpenConnect
  проверены только сборкой и юнит-тестами.
- 🧪 Проверка: сборка без тегов, с `LX_TAGS`, кросс linux/arm64, linux/amd64, android/arm64,
  windows/amd64; тесты всех пакетов и стенды `lx-test`; `lx-ci` на ветке; живой прогон на
  OpenWrt arm64 — WARP MASQUE h3/h2, WG и AWG через `detour` на `masque-client`, hysteria2,
  vmess+ws+tls.

#### v1.14.10-lx.58

- ✨ **Балансировщик `urltest`: один сайт — один узел** ([привязка по сайту](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#sticky-base-domain-2026-12-20), [#95](https://github.com/Leadaxe/sing-box-lx/issues/95), решение владельца 2026-12-20). Новый компонент `base_domain` в `balancer.sticky_hash` — основной домен сайта по списку публичных суффиксов: `auth.example.com` и `api.example.com` идут через тот же узел, что `example.com`. Компоненты собираются в цепочку знаком `|`, берётся первый непустой: `base_domain|dest_ip`. Разбор имён — Grey0808.
  - Поддомену отказали на узле сайта, а через другой он ответил — туда переезжает весь сайт, не больше `pool` раз между двумя проверками группы. Поддомен, которому отказали везде, сайт за собой не тянет.
  - Узел сайта умер — сайты этого узла расходятся по живым, каждый целиком на один.
  - Группа помнит до 8000 хостов и сайтов с отказами (было 1024), около 1 МБ при полной таблице; это касается и старых списков.
  - Проверено юнит-тестами и на NanoPi с отказами выбранных узлов; живой трафик не проверен.
- ⚠️ **Умолчание `sticky_hash` изменилось** ([привязка по сайту](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#sticky-base-domain-2026-12-20)): было `["process", "domain"]`, стало `["process|source_ip", "base_domain|process|dest_ip"]`.
- ⚠️ **Что заметит пользователь ([привязка по сайту](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#sticky-base-domain-2026-12-20)):** в группе `balancer` без `sticky_hash` часть сайтов один раз сменит узел, дальше поддомены одного сайта идут через один; на роутере устройства сети расходятся по узлам. Прежнее поведение возвращает `"sticky_hash": ["process", "domain"]`. Список, записанный в конфиге явно, работает как раньше. Пустой или неизвестный компонент в цепочке — ошибка старта.
- ✨ **Строка журнала отдельными значениями — тому, кто попросил** ([строка журнала объектом](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/192-PLATFORM_LOG_ENTRY/SPEC.ru.md), [issue #94](https://github.com/Leadaxe/sing-box-lx/issues/94), решение владельца 2026-12-20; идея и часть подхода — cyannuk). Программа, которая встраивает ядро, получала журнал одной строкой с кодами цвета терминала и секундами от старта ядра. Теперь приёмник с методом `WriteLogEntry` получает время, время от старта ядра, уровень, метку источника, номер и начало соединения и чистый текст по отдельности; каждый приёмник обслуживается сам по себе. Клиент демона просит то же признаком `structured` в `SubscribeLog`, клиент libbox — опцией `StructuredLog`; сохранённый хвост журнала приходит со временем каждой строки. Кто не попросил, получает ту же строку, что раньше; старые клиенты и старые ядра совместимы в обе стороны. Для Go-клиентов `daemon`: запрос `SubscribeLog` теперь `SubscribeLogRequest`, а не `emptypb.Empty` (на проводе то же самое).

#### v1.14.10-lx.57

- 🔧 **Синк upstream/stable: v1.14.10** ([SPEC 051](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-2026-12-19), решение владельца 2026-12-19). База — `upstream/stable` `b66874723` = тег `v1.14.10`, дрейф от upstream/stable — 0; номер версии апстрима в наших тегах — `1.14.10`. Влиты 19 коммитов апстрима; `sing-tun` слит с пином апстрима раньше ядра. Что пришло: таблицы потоков и обратного NAT system-стека TUN отдают память после пика соединений; закрытые соединения не держатся таймерами дедлайнов; `tcp_multi_path` действует и на IPv6; сервер OpenVPN находит пользователя по адресу в туннеле; вход OpenConnect через формы Fortinet в таблицах; UDP из tailnet закрывается по `udp_timeout` средствами самого endpoint'а Tailscale. Апстрим откатил два своих изменения из синка 2026-12-13: WireGuard после неудачного подъёма при смене сети больше не отвечает ошибкой на дайл, HTTP-прокси больше не замечает ошибку чтения из сокета клиента, пока ждёт сайт. Конфликты: `transport/wireguard/endpoint.go` (вместе с апстримным `resumeErr` ушли наши правки вокруг него; обработка паузы, сон и пересборка устройства на месте), `go.sum`. Хотфиксов снимать нечего. Go остаётся 1.27.5; ноги macOS 10.13 и Windows 7 вслед за апстримом — на патченом Go 1.26.12. Проверено: сборка под `LX_TAGS` (darwin), `check` всех `lx-test/config`, тесты затронутых пакетов и форка `sing-tun`, lx-ci. Перед тегом: полная релизная сборка без публикации зелёная (13 целей, Go 1.27.5); прогон релизного `linux-arm64` на плате NanoPi против lx.56 — регрессов нет (подъём и остановка на `system`/`gvisor`/`mixed`, 100 МБ через WG и AWG по IPv4 и IPv6, WARP по MASQUE h3 и h2, 2000 TCP + 2000 UDP через TUN, 20 сбросов сети); конфиги-образцы L×Box и лаунчера проходят `check`. Не проверено: WARP по обычному WireGuard, смена интерфейса по умолчанию, телефон. Открытые наблюдения, те же на lx.56: 1–3 % коротких TCP через TUN в WireGuard не открываются за 15 с; память +0,9 МБ за сброс сети.
- ⚠️ **Что заметит пользователь ([SPEC 051](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-2026-12-19)):** ключ с опечаткой или чужой ключ в действиях правил `route-options` и `reject` (маршрут и DNS) теперь ошибка загрузки (`json: unknown field`), раньше молча пропускался. Ключи `lx` и `tcp_lookahead` на `sniff` не затронуты.
- ⚠️ **Что заметит пользователь ([наблюдение за откатами апстрима в v1.14.10](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/190-UPSTREAM_1_14_10_REVERTS_WATCH/SPEC.ru.md)):** вернулись два случая, которые lx.56 закрывал исправлениями апстрима, а апстрим их откатил. WireGuard, не поднявшийся после смены сети, больше не отвечает ошибкой на соединение и не повторяет подъём на следующей смене сети: соединения через него ждут таймаута до следующей паузы и пробуждения сети или пробуждения из сна. HTTP-прокси (`http`, `mixed`) снова не закрывает обычный `http://`-запрос к молчащему сайту, когда соединение клиента сбрасывается. На 1.14 своих исправлений не делаем, следим до перехода на 1.15; на 1.15 случай HTTP закрыт нашим исправлением.

- 🐛 **XHTTP: заголовок из настроек узла больше не уходит рядом с подставленным** ([заголовки XHTTP](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/142-XHTTP_CLIENT_AUDIT/SPEC.ru.md)). Если имя в `headers` было написано не в каноническом регистре (`user-agent`), сервер получал два заголовка: из настроек и хромовский. То же касалось `accept`, `dnt`, `referer`, `content-type` и остальных, которые клиент пишет сам, а на HTTP/1.1 и `host`. Теперь регистр имён не важен, значение из настроек заменяет хромовское. Заголовки самого протокола (`Content-Type: application/grpc`, паддинг, сессия) по-прежнему главнее, как в Xray.
- ⚠️ **Что заметит пользователь:** `Host` в `headers` теперь действует, если поле `host` пусто; раньше вместо него уходил SNI или адрес сервера. На HTTP/1.1 имена своих заголовков уходят в каноническом виде (`x-foo` → `X-Foo`), как в Xray. Узлы без `headers` шлют то же, что раньше.

- 🐛 **Запрет сайта по домену больше не обходится через QUIC** ([память об отказанном QUIC-соединении](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/191-QUIC_REFUSAL_MEMORY/SPEC.ru.md), решение владельца 2026-12-19). Правило `reject` по домену отказывало первой попытке, а повтор браузера с того же порта приходил с частью первого сообщения: домен из неё не прочитать, правило не подходило, и сайт открывался. Теперь ядро помнит отказанное QUIC-соединение по адресу и порту отправителя и получателя, и повторы получают отказ от того же правила, пока не пройдёт 30 секунд без них. Ошибка апстримная, была и в прошлых выпусках. На устройстве не проверялось.
- ⚠️ **Что заметит пользователь:** если правила, режим или сеть сменились и соединение теперь разрешено, уже отказанная попытка QUIC остаётся отказанной, пока программа не замолчит на 30 секунд или не возьмёт другой порт.

- ✨ **`lx.fast_fail`: туннель сразу отказывает соединению, которое не довезёт** ([lx.fast_fail](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/187-FAST_FAIL/SPEC.ru.md), решение владельца 2026-12-19). Раньше программа, которая шла по IPv6 через туннель без IPv6, получала «соединено», потом обрыв, и на IPv4 не переходила. Теперь в раннем проходе правил выход-туннель отвечает настоящим отказом: TCP — сброс на первый пакет, UDP — ICMP «недостижим», и программа сразу берёт следующий адрес. Проверки две, обе из настроек, без проб и без пробуждения спящего туннеля: `ip_version` (у туннеля нет адреса этой версии IP; туннель с MTU меньше 1280 считается туннелем без IPv6) и `allowed_ips` (адрес вне разрешённых сетей). Судятся `wireguard` (WG, AWG, WARP), клиентские `openvpn` и `openconnect` — эти два только по `ip_version` и только при живой сессии; `selector` — по выбранному узлу, `urltest` — отказ, только если не может ни один узел. Включается ключом `"lx": {"fast_fail": true}` или объектом `{"ip_version": true, "allowed_ips": true}`; по умолчанию выключено, поведение прежнее. UDP проверяется сам; TCP — если на действии `sniff` стоит `tcp_lookahead` (`true` или `{"ip_version": [6], "allowed_ips": true}`): правила тогда проходятся дальше строки сниффинга без имени. `tcp_lookahead` может только сузить `lx.fast_fail`, иначе ошибка загрузки. Рекомендуемая форма для генераторов: `lx.fast_fail: true` и `"tcp_lookahead": {"ip_version": [6]}`. Замер на NanoPi: TCP по IPv6 через WireGuard без IPv6 — отказ за 3–4 мс и ответ по IPv4 за 31–40 мс на стеках `system`, `gvisor`, `mixed` (было: соединено, обрыв, ответа по IPv4 нет); UDP — ICMP за 4 мс (на `system` было 3 с тишины). На стенде не вызывались `openvpn`, `openconnect`, `urltest`, спящий туннель — их покрывают тесты.
- ⚠️ **Что заметит пользователь ([lx.fast_fail](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/187-FAST_FAIL/SPEC.ru.md)):** без ключа — ничего. С `tcp_lookahead` правило `reject`, совпавшее без имени (по адресу, порту или без условий), отказывает сразу, до сниффинга: конфиг «разрешено по списку доменов, остальное `reject`» перестаёт пускать ту версию IP, для которой включено продолжение. Для такого конфига ставится «граница» — вторая строка `sniff` без `tcp_lookahead` перед этим `reject`. Старое ядро конфиг с новыми ключами не загрузит.

- 🐛 **MASQUE `auto` под `lx.sniff_guard` больше не застревает на HTTP/2** ([lx.sniff_guard](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md), решение владельца 2026-12-19). Если HTTP/3 молчал без защиты, узел должен был в следующий раз попробовать HTTP/3 с защитой, но успешный откат на HTTP/2 стирал эту пометку — сразу или при следующем подъёме на запомненном HTTP/2. Узел снова и снова ждал таймаут HTTP/3 без защиты и оставался на HTTP/2. Теперь пометку про HTTP/3 снимает только результат попытки по HTTP/3, и следующий HTTP/3 идёт с защитой. Проверено тестами пакетов и lx-ci; на живом узле не проверялось.

- 📝 **Документация: путь соединения через ядро** ([SPEC 187](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/187-FAST_FAIL/SPEC.ru.md), запрос владельца 2026-12-19). Новый документ [lx-connection-path](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lx-connection-path.ru.md) (EN + RU): что ядро видит от программы через `tun`, два соединения и пакетный режим, ранний и основной проходы правил с таблицей действий, сниффинг и его цена для TCP, `resolve`, порядок отказов относительно `sniff`, отказ для UDP, замеры стенда 2026-12-19; `lx.fast_fail` и `tcp_lookahead` — формы, алгоритм, примеры, приём «граница», ошибки загрузки, ограничения. `lx-block` — раздел `lx.fast_fail`; `lx-config` §13 — строки ключей; ссылки из `lx-sniff`, `lx-config` и README.

- 🔧 **Сняты четыре наших исправления, которые апстрим закрыл сам** ([хотфиксы](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/004-HOTFIXES/FEATURE.ru.md), решение AI PM 2026-12-13). После синка 2026-12-13 то же делает код апстрима: SOCKS5-клиент подставляет адрес сервера вместо неопределённого BND.ADDR ([SPEC 085](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md)); Tailscale закрывает очередь netstack до сброса стека ([SPEC 178](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md)); UDP-сессии из tailnet закрываются по `udp_timeout` ([SPEC 179](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.md)); экземпляр не ставит свой логгер в общий std-логгер (части 1–2 [SPEC 184](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.md); часть 3 остаётся). Отличия поведения: порт 0 в ответе SOCKS5 UDP ASSOCIATE больше не ошибка; `log.StdLogger()` в процессе libbox не пишет в журнал экземпляра. Тесты поведения (UDP через неопределённый BND.ADDR, закрытие box с Tailscale, сроки UDP из tailnet) оставлены и зелёные без наших правок; снятые тесты проверяли только удалённый код. Судья не привлекался, принято по тестам затронутых пакетов и lx-ci.

#### v1.14.9-lx.56

- 🔧 **Синк upstream/stable: v1.14.9 + 34** ([SPEC 051](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-2026-12-13), решение владельца 2026-12-13). База — `upstream/stable` `8e0803b53`, дрейф от upstream/stable — 0. Влиты 30 коммитов апстрима; `sing-tun` и `wireguard-go` слиты с пинами апстрима раньше ядра. Что пришло: WireGuard после неудачного подъёма при смене сети сразу отвечает ошибкой на дайл и повторяет подъём на следующей смене сети, а порт из `listen_port` переживает неудачный bind; system-стек TUN закрывает соединения без NAT-сессии и отдаёт память таблицы NAT; L3-форвардинг восстанавливается после исчерпания портов NAT; логин и пароль OpenVPN вводятся интерактивно; локальный DNS на старых Apple; системные интерфейсы OpenVPN, OpenConnect и WireGuard восстанавливаются после неудачной перенастройки. Апстрим сам починил то, что у нас уже закрыто своими правками (UDP-сессии и остановка Tailscale, SOCKS5 с ответом `0.0.0.0`, WireGuard под видом BitTorrent), — для пользователей без изменений. Апстрим удалил сервисы CCM и OCM (у нас они не собирались); новый апстримный шаблон баг-репорта (обязательная отметка об ИИ) и `AI_POLICY.md` не взяты, формы трекера остались нашими. Конфликты: `transport/wireguard/endpoint.go` (апстримная ошибка подъёма поверх нашей обработки паузы — спящее устройство `BindUpdate` не будит, пробуждение по дайлу и пересборка ошибку сбрасывают), `protocol/tun/inbound.go`, `daemon/instance.go`, `go.mod`/`go.sum`. Хотфиксы 178, 179, 085 и части 1–2 184 апстрим закрыл сам — код пока на месте, снятие — отдельным коммитом после выпуска lx.56. Проверено: сборка под `LX_TAGS` (darwin, linux, windows, android), тесты затронутых пакетов и обоих форков, lx-ci. Прогон на плате NanoPi (aarch64, статическая сборка из `933bc5595`, стенд локальный на плате): старт и `check`; HTTP через WireGuard и AmneziaWG, 20 из 20; URL-тест группы; 2000 соединений подряд через tun со стеком `system` без ошибок, память 66 → 82 МБ и дальше не растёт, число дескрипторов не меняется; пять сбросов сети (`ResetNetwork`), после каждого `udp bind has been updated` и трафик идёт; полузакрытое соединение закрыто через 2 минуты, открытое в обе стороны и молчавшее 190 с осталось живым; конфиг с `lx.wg.idle` и семью WG-endpoint'ами — одно предупреждение, все подняты сразу; пять циклов старт–стоп без паник. Полная релизная сборка без публикации зелёная (прогон 49162308236, все ноги и AAR). Не проверено: реакция сетевого монитора на настоящую смену интерфейса по умолчанию, пауза и пробуждение сети на телефоне, AAR на устройстве.

- 🐛 **TCP: полузакрытое соединение больше не держится вечно** ([SPEC 186](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/SPEC.md), решение владельца 2026-12-13). Когда одна сторона TCP-соединения заканчивала своё направление, а другая была жива и своё не закрывала, ядро ждало её без срока: горутина копировщика, буферы и оба сокета жили до остановки ядра. У пользователя ядро дошло до 351 МБ при пределе 200 МБ и 4665 таких горутин; стенд на NanoPi через 5 минут держал 200 соединений из 200 на `direct`, WireGuard и MASQUE. Теперь после чистого окончания одного направления соединение закрывается целиком, если 2 минуты ни в одну сторону не прошло ни байта; пока данные идут, отсчёт начинается заново. Одинаково для обоих направлений, только TCP, настройки нет; закрытие пишет строку уровня debug `connection upload finished, download idle for 2m0s: closing`. Splice, read-waiter и счётчики трафика не отключаются: наблюдатель — обёртка-счётчик, которую копирование снимает первой. Дефект апстримный, `finishConnectionCopy`. Код — `route/conn_halfclose_idle_lx.go` и две строки `// lx:` в `route/conn.go`. Проверено тестами пакета под `-race` на loopback-TCP (без исправления красные); на стенде NanoPi (200 соединений, WireGuard и `direct` на обеих линиях, MASQUE на 1.15) через 2,5 минуты висящих не осталось, а соединение, по которому данные шли раз в минуту, прожило все 7 минут со всеми данными; короткие соединения стоят на 4–5 % больше CPU, скорость потока не изменилась.
- ⚠️ **Что заметит пользователь ([SPEC 186](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/SPEC.md)):** клиент, который отправил запрос, закрыл свою сторону и ждёт ответ дольше 2 минут без единого байта (пакетный запрос через `nc`, медленный HTTP/1.0-бэкенд), и приложение, которое полузакрыло соединение и 2 минуты не читает, теперь обрываются через 2 минуты. Обычные соединения, где обе стороны открыты, не затрагиваются.

- 🐛 **OpenVPN: сертификат из файла Windows больше не роняет старт** ([SPEC 185](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/185-OPENVPN_INLINE_PEM_CR/SPEC.md)). Если встроенный сертификат или ключ узла `openvpn` задан массивом строк, порезанных из файла с CRLF, у каждой строки оставался `\r`, строка END превращалась в `-----END …-----\r`, и `encoding/pem` блок не находил: `load TLS configuration: tls: failed to find any PEM data in certificate input`, весь box не стартовал. Теперь во встроенном материале каждый `\r\n` и голый `\r` становятся `\n`; текст без `\r` уходит как раньше, файлы `*_path` не трогаются (с CRLF они и так читались). Дефект апстримный. Код — `protocol/openvpn/material_lx.go` и блок `// lx:` в `endpoint.go`. Проверено тестами пакета на настоящей паре сертификат и ключ; на живом сервере не прогонялось.

- ⚠️ **Десктопная сборка больше не падает на ключах сна WireGuard** ([SPEC 098](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.md) §3, решение владельца 2026-12-13). L×Box по умолчанию пишет в конфиг `lx.wg.idle` (сон 30s/5m, `lazy_build`, `build_max`), даже без WireGuard-узлов. Такой конфиг, запущенный на компьютере, ронял ядро на старте: `lx.wg.idle.* is set but this build lacks idle-suspend support; …` (жалоба в чате поддержки 13.12, Linux). `sing-box check` эту ошибку не ловил: роутер он не запускает. Теперь сборка без `with_lx_idle_suspend` стартует, пишет один `WARN` `lx.wg.idle.* is ignored: this build lacks idle-suspend support (mobile-only feature), WireGuard endpoints stay up` и держит все endpoint'ы поднятыми, как и раньше без блока. Мобильная сборка не менялась. В том числе не действуют `lazy_build` и `build_max`: приёмка перед выпуском нашла, что ленивая сборка и лимит туннелей тегом закрыты не были, и с таким конфигом туннели на компьютере строились бы первым обращением, а при более чем пяти WG-узлах разбирали бы друг друга; теперь без тега их нет (`protocol/wireguard/lazy_build_stub_lx.go`). Проверено тестами пакета `route` без тега (ключи блока по одному и вместе, явный `teardown: "0"`, `buffers` и `connected_socket` без предупреждения) и тестом пакета `protocol/wireguard` в обоих вариантах сборки; собранное ядро с таким конфигом вживую не запускалось.

- 🔎 **Открытое наблюдение со стенда** ([SPEC 051](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-2026-12-13)). В прогоне на плате NanoPi один раз проба urltest через WireGuard получила `connection was refused`, а сервер записал `report handshake success: connection refused` — в ту же секунду, когда стенд сбрасывал соединения (`DELETE /connections`) и ядро пересоздавало UDP-привязку. Следующая проба прошла. За 1400 повторных сбросов (пробы одновременно со сбросом, со сдвигами 0–50 мс, с пересозданием интерфейса и без) случай не повторился ни на `933bc5595`, ни на lx.55; цифры двух ядер неотличимы. Причина не установлена, код не менялся. При повторе у пользователей или на стенде разбирать по debug-журналу.

#### v1.14.9-lx.55

- 🐛 **WireGuard/AWG: старт ядра больше не виснет при ленивой сборке и лимите туннелей** ([SPEC 097](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/097-LAZY_WG_DEVICE_BUILD/SPEC.md), [план, «Порядок блокировок»](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/097-LAZY_WG_DEVICE_BUILD/PLAN.ru.md)). Конфиг, где ленивых WG/AWG-узлов больше, чем `lx.wg.idle.build_max` (в L×Box по умолчанию лимит 5), и автогруппа проверяет их сразу после старта: ядро не доходило до «запущено», проверка любого узла сразу отвечала ошибкой, остановка не срабатывала, процесс приходилось убивать. Полевой случай — 50 WARP-узлов в автогруппе, зависание на 4 минуты до принудительной остановки. Причина: узел, ждущий свободный слот, держит свой замок и, выбирая, какой туннель разобрать, спрашивает узлы у менеджера endpoint'ов, а менеджер на последней стадии старта под своим замком ждал замок этого узла. Теперь на этой стадии, где у WG-узла работы нет, замок не берётся. Даже без блокировки старт раньше мог стоять всё ожидание слота (до 15 с на узел) — это тоже ушло. Проверено тестом пакета с настоящим менеджером (без исправления красный) и `-race`; на эмуляторе и на устройствах пользователей не прогонялось. Лимит и порядок выбора жертвы не менялись: в большой WG-группе при лимите 5 узлы по-прежнему проверяются по очереди, и узел, не дождавшийся слота за 15 с, в этом круге получает ошибку — сколько таких, не измерено.
- 🐛 **Перезапуск ядра больше не оставляет в памяти прежний экземпляр** ([SPEC 184](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.md)). На Android каждый старт ядра в том же процессе VPN — проверка задержек узлов при выключенном VPN, быстрые Stop и Start, перезапуск сторожем, страховка старта — оставлял живым прежний экземпляр: около 9–10 МБ при подписке на ~1000 узлов, память процесса VPN росла до убийства системой. Причина апстримная: общий std-логгер после остановки не возвращался, рекордеры отчётов нового сервера команд захватывали логгер прежнего экземпляра (цепочка через все старты), а объекты, отданные платформе через gomobile, доставали до экземпляра. Теперь остановленный экземпляр освобождается; API для L×Box не менялся. Проверено тестами пакета (без исправления красные) и стендом на хосте с профилем эмулятора: шесть стартов с сервером команд на каждый — без исправления 18 → 63 МБ и 6 живых экземпляров, с ним 6 → 7 МБ и ни одного. На эмуляторе после исправления не прогонялось.
- 🧰 **Зависимости: `klauspost/compress` v1.20.5, `pion/dtls` v3.1.16** (уведомления Dependabot). `compress`: специально собранный zstd-кадр ронял распаковщик, а `utls` распаковывает им сертификат сервера до проверки — узел на пути мог уронить ядро (GHSA-fpmh-frq8-7rj8). `dtls`: обходы возобновления сессии на стороне сервера (GHSA-hhpj-h56m-9f2p, GHSA-cqhp-ggp7-58qj); клиент OpenConnect их не задевает, поднято, чтобы снять уведомления. Обе версии новее апстримных, помечены `lx:` в `go.mod`.
- 🔧 **Синк upstream/stable и Go 1.27.5** ([SPEC 051](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-2026-12-12), [SPEC 049](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.md) §2.4, решение владельца 2026-12-12). Влиты 4 коммита апстрима после `v1.14.9` (`36e3f16fb`), дрейф 0: gRPC lite читает поток после пустого сообщения; HTTP/2-транспорты v2ray снова переиспользуют и сбрасывают соединения под Go 1.27. Основная сборка ядра и AAR — на Go 1.27.5 (было 1.26.11); бинари для macOS 10.13–12 и Windows 7 — на патченом Go 1.26.11 апстрима его скриптами, как у апстрима. Вслед за апстримом в `LX_TAGS` и в теги AAR добавлен `http2legacy`: на Go 1.27 без него `x/net/http2` подменяется обёрткой `net/http`. TrustTunnel объявляет `MAX_FRAME_SIZE` 16384 явно — под Go 1.27 без этого ушло бы 1 МБ. Сборка и тесты пакетов — в lx-ci; AAR на устройстве не прогонялся.
- 🔧 **Автогруппа: смена узла всегда видна в журнале** ([SPEC 168](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#switch-log-2026-12-12)). В `fastest` и удержании две самые частые смены выбора — итог проверки («нашёлся узел быстрее») и переход после внеочередной проверки («узел не ответил») — в журнал ничего не писали. Теперь это строка `INFO` `urltest: <группа> switch (tcp): A [142ms] -> B [90ms]`; у узла без записи — `[no record]`. Поведение группы не менялось.

#### v1.14.9-lx.54

- 🆕 **REALITY: версия клиента задаётся на узле** ([SPEC 053](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.md) §1.5, issue [#88](https://github.com/Leadaxe/sing-box-lx/issues/88), решение владельца 2026-12-11). REALITY-клиент всегда объявлял серверу версию `26.3.27`. Сервер, где оператор выставил другие `minClientVer`/`maxClientVer` (например, обе `0.0.1`), молча уводил такой узел на камуфляжный сайт, а клиент видел `reality verification failed`. Новое необязательное поле `tls.reality.client_version` — три числа от 0 до 255 через точку, например `"0.0.1"`. Без поля по-прежнему `26.3.27`, существующие конфиги не меняются. Неверное значение, включая `""`, ведущие нули и пробелы, — ошибка при загрузке: `invalid reality client_version: "1.2" (expected three numbers from 0 to 255 separated by dots, without leading zeros, e.g. "26.3.27")`. Проверено юнит-тестами (версия, вскрытая из зашифрованного session id; отказы формата; встроенный REALITY-сервер с границами) и стендом на loopback с Xray 26.7.28: все шесть исходов таблицы из issue совпали. Полевые узлы автора issue не прогонялись.
- 🐛 **MASQUE: молчащий сервер больше не вешает узел** ([MASQUE unbounded waits](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/108-MASQUE_UNBOUNDED_WAITS/SPEC.md) §2.4, решение владельца 2026-12-11). Когда сервер принимал соединение (QUIC на h3, TCP+TLS на h2) и не отвечал на CONNECT-IP, дозвон узла висел без ошибки, пока живо соединение, и все дозвоны узла ждали за ним: при явных `vhttp: h3` и `h2`, на профиле `standard` и в `auto` после отказа запомненного h2. Теперь ответа ждут не дольше 15 с, как у CONNECT HTTP-прокси; затем узел выдаёт ошибку `masque: no answer to CONNECT-IP within 15s: …`, группа переключается по своим правилам, следующий дозвон пробует заново. Установленный туннель, дозвон через detour и рукопожатие QUIC/TLS срок не трогает. Проверено тестами пакета под `-race` на loopback-серверах HTTP/3 и TLS (без исправления дозвон висит); на живом WARP не прогонялось.
- 🐛 **DNS по UDP: сброс соединения больше не роняет запрос** ([SPEC 177](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/177-DNS_UDP_QUERY_RETRANSMIT/SPEC.md), правило R5a). Когда запрос с EDNS0 больше 2048 поднимал размер буфера транспорта, общее соединение сбрасывалось, и соседний запрос, который уже ждал ответа, изредка сразу получал ошибку `use of closed network connection`, хотя сервер на него ответил. Чаще всего это первая пара A + AAAA на свежем транспорте: запросы-разветвления серверов `local`, `resolved`, `tailscale`, `openvpn` и `openconnect` идут с EDNS0 16K. Теперь такой запрос сразу уходит заново по новому соединению, не больше трёх раз; закрытие транспорта по-прежнему завершает запрос сразу. Дефект апстримный, `updateUDPSize`. Проверено тестами пакета под `-race`: с задержкой 1 мс перед сбросом без исправления теряется 99–100 пар из 100, с исправлением 0 из 2000; на роутере не прогонялось.
- 🐛 **lxd: выключенный Taildrop виден в `/admin/info.path_problems`** ([SPEC 183](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/183-LXD_FOREIGN_DIRS/SPEC.md) §3.2). Когда Taildrop выключался из-за папки или негодного `tailscale.taildrop_owner`, причина была только в журнале службы, а `path_problems` оставался пустым — лаунчер показывал ложную строку «File sharing is off for this tailnet…» (видно на NanoPi). Теперь там записи `tailscale.taildrop_dir` (`off`: `Taildrop is off on the nodes without taildrop_directory`) и `tailscale.taildrop_owner` (`off`: `Taildrop is off on all nodes`); в тексте проблемы — что не так и `fix it and restart the service`. Записи живут до перезапуска службы, как и само выключение. Проверено модульным тестом `/admin/info`; на роутере не прогонялось.
- 🧰 **Русский установщик OpenWrt ограничивает перезапуски, как английский** ([SPEC 183](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/183-LXD_FOREIGN_DIRS/SPEC.md) §4.11). `lxd-openwrt-setup-ru.sh` писал голый `respawn`; теперь `respawn 600 5 10`, как английский с lx.53. Установщик берётся по raw-ссылке из ветки `lx` и работает так с момента коммита; до уже установленных роутеров доходит только при повторном запуске установщика.
- 🧰 **Синк upstream v1.14.9 (`45705f2fd`)** ([SPEC 051](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-2026-12-11)). База — sing-box `v1.14.9`, дрейф от `upstream/stable` — 0. Что пришло: macOS — `auto_route` больше не удаляет маршруты других интерфейсов при снятии своих и ставит префикс IPv6 интерфейса (форк sing-tun слит с апстримом до `9920e8469dfc`, наши патчи SPEC 040 и SPEC 173 на месте); v2ray-транспорты HTTP/2 и gRPC lite — неудачное соединение больше не оставляет висящую горутину; iOS/tvOS — `tun.loopback_address` в сборках App Store отклоняется с ошибкой (наши сборки не App Store, поведение не меняется). Конфликт один — `go.sum` (строки sing-tun не нужны при `replace` на сабмодуль, оставлены по-нашему).

#### v1.14.8-lx.53

- 🆕 **`auto_redirect`: смена `rp_filter` пишется в лог** ([SPEC 173](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md) §Контракт п. 5, решение владельца 2026-12-09). Linux. Перед записью `0` — `auto_redirect: setting rp_filter to 0 (was: all=1, default=1, eth0=2)`; при штатной остановке — `auto_redirect: rp_filter restored (…)`, ключи, изменённые кем-то за время работы, названы в той же строке; если при старте во всех ключах уже `0` — `auto_redirect: rp_filter is already 0 everywhere, nothing to restore on stop` (след прошлого запуска, убитого до возврата). Отклонённая запись при возврате раньше молчала, теперь `warn`. Значения и порядок возврата не менялись; возврат после аварийной остановки не делается. Проверено тестами форка sing-tun с подставным каталогом вместо `/proc`; с настоящим `auto_redirect` строки вживую не снимались.
- 🐛 **WireGuard/AWG: самовосстановление при постоянном трафике** ([SPEC 041](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) «Спрос трафика при идущем цикле», [HISTORY](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/HISTORY.md#demand-pending-cycle-2026-12-10)). Узел, у которого умер путь (рукопожатие без ответа), не пересоздавал сокет с новым портом, пока через него шёл трафик: каждый пакет перезапускал ожидание рукопожатия, и ни досрочное срабатывание (~15 с), ни обычное (~90 с) не наступало — узел оставался мёртвым, пока пакеты шли. Теперь трафик не сбивает идущее рукопожатие, и узел пересоздаёт сокет примерно на 15-й секунде. Сабмодуль `wireguard-go` → `65816f1`; дефект и исправление прислал внешний участник. Стенд на NanoPi, мёртвый первый порт, запрос каждые 0,3 с: без исправления за 120 с ни одного пересоздания и ни одного успешного запроса (3 прогона из 3), с исправлением — пересоздание на 15–16-й секунде (6 из 6). На устройствах пользователей не замерялось.
- 🐛 **Закрытие endpoint'а `tailscale` больше не виснет** ([SPEC 178](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md)). Роутер с lxd: применение конфига не вернулось, старое ядро встало на закрытии `tailscale`, новое не стартовало, туннеля не было до ручного перезапуска службы. Причина в tailscale v1.102.1: при закрытии netstack пишет по RST на каждое TCP-соединение в очередь на 512 пакетов, которую уже никто не читает и которая закрывается только после этого. Теперь ядро закрывает эту очередь до закрытия tsnet-сервера, и обрывы сразу получают ошибку. Пирам это ничего не меняет: RST при закрытии и раньше с узла не уходили. Проверено юнитами на локальном netstack (300 соединений, 601 сторона; полная очередь без читателя); на роутере не прогонялось.
- ⚠️ **UDP-сессии из tailnet закрываются по `udp_timeout`** ([SPEC 179](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.md)). Endpoint `tailscale`: UDP-поток, пришедший из tailnet (на адрес узла, через subnet router или exit node), раньше держал две горутины и два сокета до остановки ядра — на роутере за 4 суток набралось 1097 таких сессий. Теперь сессия закрывается после `udp_timeout` тишины в обе стороны (по умолчанию 5 минут, как и написано в документации опции); пакет в любую сторону продлевает её. Поток, который молчит дольше и потом возобновляется, уходит новой сессией с новым исходящим портом; кому нужна более долгая тишина — больший `udp_timeout` на endpoint. Сроки протоколов (DNS, NTP, STUN 10 с, QUIC 30 с) не меняются; правило маршрута с `udp_timeout` может укоротить срок такой сессии, но не удлинить сверх срока endpoint'а. Проверено стендом с настоящими tsnet и маршрутизатором; на роутере не прогонялось.

- 🐛 **WireGuard/AWG: пробуждение сети при закрытии ядра не открывает сокет заново** ([SPEC 030](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md) «Состояние»). При закрытии ядро сначала опускает каждое WG/AWG-устройство, чтобы закрыть его UDP-сокет до разбора endpoint'ов. Событие «сеть доступна», пришедшее после этого шага, поднимало устройство обратно, и сокет открывался снова, и закрытию приходилось закрывать его заново. Теперь после этого шага пробуждение сети устройство не поднимает. Проверено тестом на живом устройстве с портом на loopback (красный без исправления); на устройствах пользователей не замерялось.
- ⚠️ **lxd: `daemon.json` по секциям, своя папка ядра** ([SPEC 180](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/180-LXD_DAEMON_JSON_SECTIONS/SPEC.md), решения владельца 2026-12-10). Раньше под procd, systemd, launchd и в консоли демон работал из `/`, и относительные пути конфига — `cache.db` по умолчанию у `cache_file`, `tailscale` у `state_directory`, `Taildrop` — писались в корень диска (живой случай: роутер на lx.41 с лаунчером 2.4.8, вход Tailscale сломан, в `/` пустой `tailscale`). Теперь процесс на всех системах работает из `core.dir` (по умолчанию `<state_dir>/core`); не удалось создать или войти — ядро не стартует, демон работает и называет причину (SPEC 183 ниже). Пути самого демона (`--state-dir`, `-c`, лог) по-прежнему берутся от каталога запуска.
  - `daemon.json` сгруппирован по секциям: `api` (`listen`, `tls`, `secret`), `daemon.log`, `core` (`dir`, `log`), `resources.dir`, `tailscale` (`dir`, `taildrop_dir`, `state_gc`, сроки), `clients`, `commands`, `hooks`. Старый плоский файл читается как раньше; демон переписывает его по секциям после первого старта ядра и кладёт прежний в `daemon.json.bak`. После этого старый бинарь файл не прочтёт: откат руками — вернуть `.bak`. Откат `lxd update` до старта ядра находит старый файл; кроме того, со следующего обновления обновлятор сам сохраняет `daemon.json` в `daemon.json.update` и при откате возвращает его. Если ядро не должно стартовать, переведённый файл пишется через минуту работы демона.
  - Файл журнала ядра (`log.output` в файл) демон держит в пределах `core.log`: 3 МБ, одна копия, 24 часа, копированием с обрезкой.
  - Tailscale: путь, заданный в конфиге, остаётся как есть, вне зоны — с `WARN`; раньше демон заменял его на `<tag>-<hash>`. Принятые файлы Taildrop по умолчанию во временной папке системы (`/tmp/sing-box-lxd/taildrop`), имя папки узла — по тегу; после перезагрузки роутера они пропадают. Папка, которой нельзя пользоваться, выключает Taildrop с `WARN` (SPEC 181 ниже). `tailscale.state_gc: false` выключает автоудаление каталогов состояния. Два узла с одной папкой Taildrop — отказ `422`.
  - Папки демон создаёт с `0700`, файлы пишет с `0600`, включая старые копии логов. `/admin/info` отдаёт `core_dir`, `resources_dir`, `tailscale_dir`, `taildrop_dir`.
  - Старый `cache.db` не переносится — ни `/cache.db` на unix, ни `<state_dir>\cache.db` службы Windows, которая раньше работала из state-каталога: после обновления один раз сбросятся выбор узлов в группах и кеш наборов правил. На Windows относительные пути наборов правил и сертификатов в конфиге теперь тоже берутся от `<state_dir>\core`. Относительный `state_directory` вида `tailscale/<имя>` теперь раскрывается от `core.dir` и остаётся вне зоны как есть; у такого узла один раз новый вход.
  - Узел Tailscale, чья папка состояния после смены схемы путей оказалась на новом месте, входит в tailnet заново: старые папки не переносятся (решение владельца, перевход принят как плата). Если узел входил одноразовым ключом (`auth_key`), этот ключ уже израсходован — для lx.53 нужен новый ключ в конфиге; многоразовый ключ и вход через браузер работают как раньше.
  - Проверено юнит-тестами на macOS (umask 000 для прав) и кросс-сборкой под Linux и Windows; на роутере и под службой Windows не прогонялось. Скрипт установки на OpenWrt пишет старый плоский вид: его переводит сам демон, а уже стоящее старое ядро его ещё понимает.
- 🆕 **lxd: ядро не закрылось — демон завершается и поднимается заново** ([SPEC 182](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/182-LXD_CORE_CLOSE_DEADLINE/SPEC.md), решения владельца 2026-12-10). Роутер с lxd: применение зависло на закрытии старого ядра, запрос не вернулся, туннеля не было, пока службу не перезапустили руками; ни у одного закрытия ядра демоном срока не было. Теперь, если закрытие не вернулось, демон ждёт, пока сторож закрытия допишет дамп горутин (около 20 с), но не дольше 30 с, пишет в свой журнал строку `lxd: the core did not close within 21s (apply), exiting; the service restarts lxd` (мимо раздела `log` конфига, видна и при `"disabled": true`), кладёт `core_close_timeout.json` в каталог состояния и завершается с кодом 1, не позже 31 с от начала закрытия. Система служб поднимает его с последним рабочим конфигом; новый конфиг не применён, `interrupted_apply` — `true`; после остановки ядро остаётся остановленным. Запрос лаунчера, который ждал, обрывается без ответа. Ядро, которое не смогло стартовать и потом зависло, при загрузке с тем же конфигом и той же версией демона само не поднимается: статус `fatal` с причиной, применение или явный запуск принимаются; новая версия после `lxd update` пробует снова. `GET /admin/status` отдаёт `core_close_timeout` (`operation`, `at`, `waited_seconds`) до успешного применения, запуска или отката. Проверено модульными тестами и в CI под `-race`; стендом с настоящим процессом демона на macOS (тестовая сборка, закрытие виснет по метке: применение, остановка, откат, загрузка, остановка службы — выход на 20 с под сторожем, на 30 с вне его; после неудачного старта круга перезапусков нет) и под procd на NanoPi с OpenWrt 25.12 (procd поднимает демон после каждого выхода, с `respawn 3600 5 0` — семь выходов подряд, с голым `respawn` служба легла после шестого). На роутере с живым tailnet, под launchd и службой Windows не проверялось.
  - `interrupted_apply` теперь сбрасывается следующим успешным применением; раньше отметка держалась до перезапуска демона.
  - Шаблоны службы OpenWrt (установщик, рецепт `--service=install`, пример в руководстве) перезапускают демон после такого выхода: `procd_set_param respawn 600 5 10` (SPEC 183 ниже). Раньше голый `respawn` после пятого быстрого выхода подряд за час службу больше не поднимал. До уже установленных роутеров изменение доходит только при повторном запуске установщика: `lxd update` файл службы не переписывает.
- 🔒 **lxd: принятые через Taildrop файлы больше не принадлежат root** ([SPEC 181](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md), модель 2026-12-11). Под демоном, работающим от root, файл от участника tailnet ложился root-файлом и прошёл бы любую проверку «владелец root». Теперь файл с первого байта принадлежит `tailscale.taildrop_owner` (по умолчанию `nobody`), права `0600`: ядро зовёт один хук сразу после создания недокачанного файла. Папки Taildrop остаются за root (`0750`, группа владельца), пишет в них только root.
  - Папка, которой нельзя пользоваться (чужая, доступная на запись другим, симлинк не root, файловая система без владельцев), выключает Taildrop на своих узлах: в копию конфига для ядра ставится `disable_taildrop: true`, в журнале `WARN` с путём, владельцем и тем, что сделать. Запасной папки больше нет, старт демона из-за Taildrop не падает. Негодный `taildrop_owner` (`root`, группа `0`, нет такого пользователя) выключает Taildrop на всех узлах.
  - Чужое в `/tmp/sing-box-lxd` демон один раз отодвигает в `sing-box-lxd.foreign-<время>` и создаёт папку заново. На каждом старте файлы, принятые раньше, отдаются владельцу.
  - `taildrop_directory` подключения внутри папок демона (`state_dir`, `core.dir`, `resources.dir`, зона Tailscale вне своего узла, папка бинаря) — отказ `422`.
  - С `disable_taildrop` ядро не создаёт, не обходит и не читает свою папку Taildrop (вставка `// lx:` в `protocol/tailscale`).
  - Проверено юнит-тестами на macOS и тестами под root в lx-ci (настоящие владельцы: файл `nobody`, отодвигание чужой папки, проверка папки подключения); на роутере не прогонялось, USB-диск `vfat` не проверялся.
- 🔒 **lxd: в папке, куда может писать другой пользователь, функция демона выключается** ([SPEC 183](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/183-LXD_FOREIGN_DIRS/SPEC.md), решения владельца 2026-12-11). Владелец папки мог подменить файл ссылкой между проверкой демона и записью, и root писал, обрезал или удалял чужой файл (например, ротация журнала ядра обрезала бы `/etc/shadow`). Теперь демон работает в папке, только если каждый каталог до неё принадлежит root или пользователю демона и не пишется другими; ссылка на пути — только их же; sticky `/tmp` выше папки допустим. Иначе выключается одна функция, с одним `WARN` и записью в новом поле `/admin/info.path_problems`:
  - `core.dir` — ядро не стартует: `apply`, `start`, `rollback` отвечают `503`, загрузка пишет причину в `/admin/status`; демон и канал управления работают, после исправления ядро стартует без перезапуска. Раньше такой `core.dir` (или файл на его месте) ронял старт демона.
  - `resources.dir` — все маршруты `/admin/resources` отвечают `503`; `tailscale.dir` — неиспользуемое состояние не удаляется, `DELETE /admin/tailscale-state` отвечает `503`, папки узлов демон в зоне не создаёт.
  - `log.output` конфига — журнал ядра идёт в журнал демона (в копии для ядра `output` становится `""`); `daemon.log.file` — демон не берёт журнал на себя, строки идут в системный журнал, на macOS и Windows — в файл по умолчанию.
  - Журналы ротируются по дескриптору: файл открывается без следования по ссылке, копируется и обрезается через тот же дескриптор. Файлы аренды DHCP читаются, только если это обычный файл.
  - State-каталог проверяется по тому же правилу, и это единственный отказ старта: существующая установка, у которой он лежит в чужой папке (`sudo sing-box lxd` из домашней папки) или на USB-диске с записью для всех, на lx.53 не стартует и ждёт исправления; `lxd update` при этом не откатывается (процесс службы жив, канал управления молчит). Риск принят владельцем: проверка и смена папок приходят в одном релизе. Текст: `ERROR lxd: state directory <путь>: <что не так>. <что сделать>; checking again every minute, exiting after an hour`.
  - Под менеджером служб ошибка старта, которую перезапуск не исправит (state-каталог, `daemon.json`, который не читается, пересечение папок, копия для launchd не под root), больше не роняет процесс сразу: демон пишет её один раз, раз в минуту проверяет заново, сам стартует после исправления и выходит через час. Из терминала — выход сразу, как раньше.
  - Адрес канала управления, которого при загрузке ещё нет, или занятый порт: демон пробует раз в 2 с, пишет один `WARN … trying every 2 s, exiting after an hour`, выходит через час. Остановка службы сразу заканчивает любое ожидание.
  - Предупреждения проверки копии под root при перепроверке раз в минуту пишутся один раз за ожидание.
  - Пределы перезапусков: procd `respawn 600 5 10`, systemd `StartLimitIntervalSec=600` и `StartLimitBurst=10` — служба останавливается после 10 выходов подряд в первые 10 минут после старта. launchd и служба Windows без изменений.
  - Демон не от root проверяет папки Taildrop по тому же правилу, со всей цепочкой выше (SPEC 181 §6); непрошедшая папка выключает Taildrop на узле.
  - Проверено юнит-тестами на macOS (папки с правами `0777` и sticky) и тестами под root в lx-ci (чужой владелец, чужая ссылка в sticky-папке); на роутере, под launchd и службой Windows не прогонялось.
- 🧰 **Апстрим: синк отложен** ([SPEC 051](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/SPEC.md)). `upstream/stable` ушёл на 4 коммита дальше нашей базы `8c1ccdcbf`: исправление авто-маршрутов на macOS, утечка горутин в v2ray-транспортах HTTP/2 и gRPC lite при неудачном соединении, выключенный loopback в сборках App Store, бамп версии. Тега `v1.14.9` ещё нет; синк отложен до следующего релиза и пойдёт вместе с тегом.

#### v1.14.8-lx.52

- 🐛 **`last_check_time` в удержании** ([SPEC 019](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#hold-last-check-2026-12-08) §6.2). Группа `fastest` с `tolerance: false`, пока удерживаемый узел отвечает, пробует раз в интервал только его; поле при этом стояло, и клиент показывал группу спящей. Теперь плановая проверка удерживаемого узла тоже сдвигает поле. Остальные режимы без изменений.
- 🆕 **`sing-box lxd update` на macOS** ([SPEC 129](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/129-LXD_UPDATE/SPEC.md) §2.8, решение владельца 2026-12-09). Тот же поток, что на Linux: ассет по `Platform` (`darwin-arm64`, `darwin-amd64`, legacy), сумма из `SHA256SUMS`, `version` и `check`, подмена через `.old`/`rename`, рестарт `launchctl kickstart -k`, откат, если служба не `running` или ядро не `started`. До скачивания проверяется, что задание launchd загружено и его plist исполняет именно этот файл (служба работает из копии, [SPEC 100](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/100-LXD_ROOT_OWNED_BINARY/SPEC.md)); root — `system/…`, без root — `gui/<uid>/…`. Сайдкар копии переписывается под новый файл, при откате возвращается. Режима малого места нет. `--service=install` и `install-user` дописывают `"commands": {"update": "<бинарь службы> lxd update"}`, если команды `update` в `daemon.json` нет. `sing-box version` печатает `Update:` и на macOS. Для клиента: после обновления `--service=status` из более старого бинаря отвечает MISMATCH. Живой прогон на Mac, область пользователя, через `POST /admin/commands/update`: обновление за 13 с, обновление при остановленном ядре, откат при несостоявшемся старте ядра. Системная область: служба лаунчера обновилась командой, запущенной через лаунчер, при остановленном ядре; сайдкар переписан, `--service=status` из ядра лаунчера — OK. Откат в системной области и системная служба с поднятым TUN вживую не проверены. Linux на NanoPi (procd) — без регресса.
- 🐛 **Балансер: заполнение пула при прогоне** ([SPEC 019](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#balancer-fill-batch-2026-12-09) §2, [ALGORITHM_BALANCER](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/ALGORITHM_BALANCER.ru.md#5-действия) §5). History пачки проб пишется в её конце, и узел, ответивший и занявший мёртвый слот, до конца пачки выглядел мёртвым: следующий ответивший той же пачки забирал его слот, а сам узел возвращался в пул только итоговой раскладкой (на эмуляторе — через 29 с, пул в это время на двух слотах из трёх). Теперь слот узла, ответившего в идущей пачке, не отдаётся. Итоговая раскладка и выбор слота для соединения без изменений.

#### v1.14.8-lx.51

Стабильный релиз поверх `v1.14.7-lx.50`: под lxd состояние Tailscale переезжает в папку демона и убирается им же; список групп в API становится лёгким, полная группа — через `GetGroup`. Ответ `GetGroups` и кадры `SubscribeGroups` меняются без опции: клиентам нужен переход вместе с пином. База переходит на sing-box `v1.14.8` и пять коммитов `upstream/stable` после него ([SPEC 051](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-177)). Пользовательские ноты — [`releases/v1.14.8-lx.51.md`](releases/v1.14.8-lx.51.md).

- ⚠️ **Лёгкий список групп и `GetGroup`** ([SPEC 168](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-168) §6.1, решения владельца 2026-12-07). `GetGroups` и `SubscribeGroups`: не более 10 узлов на группу (`selected`, `selected_udp`, дальше порядок конфига), новые поля `items_total` (16) и `pool_size` (17); `tolerance`, `hold`, `interval_seconds`, `check_running`, `check_forced`, `check_urgent`, `last_check_time` и `penalties` узлов в списке не заполняются. Новый унарный `GetGroup(GetGroupRequest{tag})` → `Group` с полным набором; `InvalidArgument` / `NotFound` / `FailedPrecondition`, без `with_lx_command` — `Unimplemented`, и список там остаётся полным. libbox: `CommandClient.GetGroup(tag)`, `OutboundGroup.ItemsTotal`, `PoolSize`. `started_service.proto` изменился: лаунчеру ресинк `daemonpb`, L×Box — новая привязка. Вставки: одна строка в `SubscribeGroups` (`daemon/started_service.go`), одна в `cmd/sing-box/cmd_api_group_show.go` (`api group show` читает `GetGroup`). Строка 168 в реестре [HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/004-HOTFIXES/FEATURE.md). Досылка кадров подписки в начале и в конце проверки, написанная до этого решения, в релиз не вошла.
- 🆕 **lxd: путь состояния Tailscale ставит демон** ([SPEC 176](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/176-LXD_TAILSCALE_STATE_GC/SPEC.md) §3). В копии конфига для ядра (проверка, старт, перезагрузка, откат, старт демона) у `type: tailscale`: `state_directory`, если он не ровно один сегмент под `<state_dir>/tailscale`, заменяется на `<state_dir>/tailscale/<очищенный тег>-<8 hex sha256 тега>`; `taildrop_directory` — на `<каталог узла>/taildrop`, если он не внутри каталога узла. Правятся только эти два ключа в исходном тексте, без разбора в структуры опций. Хранится и хешируется присланный текст (`active_sha256`). Два узла с одним каталогом — `422`. Classic-режим не затронут.
- 🆕 **lxd: автоуборка каталогов состояния, `touch`, удаление по тегу** (SPEC 176 §4–§6, [ALGORITHM](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/176-LXD_TAILSCALE_STATE_GC/ALGORITHM.md)). Каталог под `<state_dir>/tailscale`, не занятый активным и last-good конфигом `tailscale_state_retention_days` суток (по умолчанию 7) времени работы демона, удаляется; записи — `tailscale_gc.json`, проход при старте и раз в час. `POST /admin/tailscale-state/touch {"tags": [...]}`, `DELETE /admin/tailscale-state?tag=`; в `GET` — `retention_seconds`, `tags`, `expires_in_seconds`. Удаление через `os.Root` с проверкой пути корня. `tailscale_state_roots` (дополнительные корни), написанные до решения владельца, в релиз не вошли.
- 🆕 **lxd: срок входящих Taildrop** (SPEC 176 §6а, ALGORITHM §4а). Обычный файл во входящих узла активного или last-good конфига, пролежавший `taildrop_retention_days` суток (по умолчанию 7) времени работы демона от первого прохода, который его увидел, удаляется: у работающего узла — вызовом ядра, который обслуживает `DeleteTaildropFile` (подписчики входящих получают обновление), иначе с диска через `os.Root`. `*.partial`, `*.deleted`, симлинки и каталоги не трогаются. Выдача файлов демоном в папку пользователя не делается: клиент скачивает через `DownloadTaildropFile`.
- 🔧 **Синк с апстримом `v1.14.8` + 5** (17 коммитов, [SPEC 051](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-177)). Что пришло для пользователя:
  - TLS-фрагментация режет и второй ClientHello после HelloRetryRequest; шов SPEC 163 перенесён, бюджет ожидания ACK общий на оба ClientHello.
  - Сниффинг UDP и QUIC ждёт не больше 16 пакетов и в пределах одного срока.
  - Taildrop принимает файлы через корень своей папки (`os.Root`), папка создаётся с правами `0700`.
  - Inbound с `client_certificate_public_key_sha256` без `client_certificate` требует сертификат клиента; конфиг с обоими ключами не загружается.
  - Внешний UI Clash API распаковывает ZIP только внутри своей папки.
  - auto-redirect перехватывает DNS на адрес из `route_address`; UDP NAT не теряет пачки (форк `sing-tun` на `35c4fa5`, конфликт в `stack_system.go`, самолечение SPEC 040 на месте).
  - Клиент удалённого API не запрашивает gRPC service config.
  - Ядро следит только за файлами локальных наборов правил, на которые ссылается правило. lxd под это поправлен ([SPEC 159](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/159-LXD_RESOURCE_REPLACE/SPEC.md) §2.3): замена набора без ссылок под работающим ядром отвечает `pending` сразу, а не ждёт 10 с и не отказывает с 422. Набор, который используется правилом, заменяется как раньше. Нашёл lx-ci на коммите мержа.
  - Исправления в OpenConnect (Fortinet), обёртке ошибок QUIC, TUN на Linux с внешним дескриптором, `unshare` на Linux arm64.
- 🐛 **`last_check_time` у `failover` и балансера считает плановые прогоны** (SPEC 168 §6.1). `runGate.lastEnd` ставится в конце `runLx`, кроме тика, пропущенного по `tickTooSoon`; прогон по жалобе не считается.
- 🐛 **DNS по UDP: потерянная датаграмма не подвешивает запрос на 10 с** ([SPEC 177](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/177-DNS_UDP_QUERY_RETRANSMIT/SPEC.md), [ALGORITHM](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/177-DNS_UDP_QUERY_RETRANSMIT/ALGORITHM.md)). Апстримный UDP-транспорт пишет запрос один раз и ждёт до дедлайна, а повторный вопрос клиента `dns.Client` ставит ждать первый обмен, и до сервера он не доходит. Теперь неотвеченный запрос повторяется по тому же соединению через 1, 2 и 4 с (датаграммы на 0, 1, 3 и 7-й секунде), побеждает первый ответ любой попытки. Дедлайн запроса, склейка одинаковых вопросов и переход на TCP при усечённом ответе не меняются; тест соединения с `fresh=true` не повторяется. Охват — сервер `udp` и транспорты на том же коде: `local`, `dhcp`, `resolved`, DNS Tailscale, OpenVPN и OpenConnect; `tcp`, `tls`, `https`, `h3`, `quic` не затронуты. Требование повтора — RFC 1035 §4.2.1, RFC 1123 §6.1.3.3. Код — `dns/transport/udp_retransmit_lx.go` и две вставки в `udp.go`; ключей конфига нет.
- 🐛 **uTLS: до соединения с отпечатком доходят правки апстримной обёртки** ([SPEC 086](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/086-UTLS_FORK/HISTORY.md#wrapper-2026-12-08)). `lxUTLSConn` (задача 122) отдавал апстримной `utlsALPNWrapper` пустой список протоколов и подменял ALPN своей копией её старой логики, поэтому апстримные `ac752224f` (фильтр ALPS, у нас с lx.44) и `0cdfc45e2` (перевод отказа ECH в `tls.ECHRejectionError`, у нас с lx.37) на uTLS-пути не действовали: Chrome при ALPN `http/1.1` слал ALPS с `h2`, повтор рукопожатия после отказа ECH не запускался. Теперь первое рукопожатие целиком делает апстримная обёртка, `lxApplyALPN` удалён; после успеха у обёртки забирается список протоколов, чтобы повтор не пересобирал освобождённое состояние. Повторный `HandshakeContext` после неудачи пересобирает ClientHello, как в апстриме. Тесты `utls_alps_lx_test.go` читают ALPN и ALPS из записи TLS, ушедшей в сокет, и получают отказ ECH от сервера `crypto/tls` с другим ключом. REALITY не затронут: `reality_client.go` собирает ClientHello сам и ALPN пресета не подменяет, как в апстриме. Ограничение: при отказе ECH библиотека uTLS сверяет сертификат с именем узла, а не с публичным именем ECH; на живом сервере не проверялось. Вживую правка проверена только на регресс (плата NanoPi, lx.51 против lx.50): свой сервер vless + TLS по `ws`, `httpupgrade`, `grpc` и tcp с `h2` — 204 на четырёх отпечатках; рукопожатия с серверами Cloudflare, Google и Microsoft — одинаковый ответ на обоих ядрах. Рабочего прокси-узла с отпечатком uTLS поверх обычного TLS не нашлось.
- 🐛 **masque: неприменимые ключи `tls` не роняют h2 и `auto`** ([SPEC 062](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/062-MASQUE_CONFIG_SCHEMA/HISTORY.md#ignored-keys-2026-12-08)). `buildH2TLSClient` отдавал блок `tls` в общий слой целиком, и ключи, про которые лог говорил «ignored», на `vhttp: h2` и в `auto` (умолчание) срывали создание outbound: `tls.utls` — `masque: h2 requires a standard TLS engine: unsupported usage for uTLS`, `tls.reality` — ошибка клиента REALITY, `tls.ech` — ошибка разбора либо включённый ECH, `tls.kernel_tx`/`kernel_rx` вне Linux — `kTLS is only supported on Linux`, `tls.engine: apple`/`windows` — `STDConfig is unsupported for the system TLS engine`. Теперь эти шесть ключей убираются из копии блока до общего слоя; предупреждение называет и `tls.utls` с `tls.engine` (раньше про них молчало) и стало одной строкой на узел: ``masque: ignored in `tls`: `alpn` (ALPN follows `vhttp`); `engine`, `ech`, `utls` (not supported for masque); …`` вместо строки на каждый ключ, прежние тексты `… is ignored — …` не пишутся. Файлы наши: `protocol/masque/outbound.go`, `legacy_options_lx.go`. Проверено юнит-тестами (`TestH2TLSClientIgnoresUnsupportedTLSKeys`, `TestWarnUnsupportedTLSOptions`) и на плате NanoPi с живым WARP: lx.50 с `tls.utls` на `h2` и `auto` не стартует, lx.51 на `h2`, `auto` и `h3` стартует, пишет одну строку и отдаёт `warp=on`.
- 🧪 Проверено: юнит-тесты `lxd` (подстановка пути, в том числе на конфигах с висячими запятыми, правило имени, 12 трасс автоуборки и 8 трасс входящих Taildrop, маршруты; Linux, macOS, Windows), `daemon`, `protocol/group`, `experimental/libbox`, `dns/transport` (правила повтора под `-race`), lx-ci; повтор DNS — на стенде NanoPi с `udp 1.1.1.1`: первый запрос после холодного старта отвечен за 1 с вместо 10, шесть стартов из шести ([отчёт](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/177-DNS_UDP_QUERY_RETRANSMIT/IMPLEMENTATION_REPORT.md)). Пробная сборка релиза на итоговом коде: AAR на эмуляторе Android — старт, TCP, QUIC, DNS, masque и WARP (`warp=on`). Не прогонялось: повтор DNS при двух потерях подряд на живой сети и на транспортах `local`, `dhcp`, `resolved`; вызовы из лаунчера и L×Box, живой узел tailnet под демоном с подставленным путём, удаление входящих через живое ядро (в тестах ядро заменено подставным объектом).

#### v1.14.7-lx.50

Стабильный релиз поверх `v1.14.7-lx.49` для лаунчера 2.4.8: устойчивость Tailscale-endpoint'а к битому состоянию и ошибкам старта, уборка каталогов состояния через lxd. База — sing-box `v1.14.7`, не менялась. Пользовательские ноты — [`releases/v1.14.7-lx.50.md`](releases/v1.14.7-lx.50.md).

- 🐛 **Битый `tailscaled.state` откладывается, ошибка старта роняет только endpoint** ([SPEC 175](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/175-TAILSCALE_STATE_RECOVERY/SPEC.md)). На стадии Initialize файл разбирается как в `ipn/store.NewFileStore` (`map[ipn.StateKey][]byte`); не разбирается или `null` — переименование в `tailscaled.state.corrupt-<unix>` и `WARN`, прежние отложенные копии удаляются (остаётся последняя, решение владельца), tsnet стартует без регистрации. Нет файла, пустой, нечитаемый, запечатанный TPM — не трогаются. Любая ошибка стадий Initialize/Start/PostStart и ошибка tsnet у провайдера сертификатов `tailscale` ядру не возвращаются: `ERROR`, закрытие scope endpoint'а, следующие стадии пропускаются; соединения — `Tailscale failed to start: …`, `IdleState` — `failed` (новое значение `adapter.EndpointStateFailed`), статус — `BackendState` `Failed` и ошибка в `Health`; поток статуса и ping больше не трогают незапущенный tsnet (без проверки — nil-паника на подписке демона). Изменение поведения без опции — строка 175 в реестре [HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/004-HOTFIXES/FEATURE.md). Вставки: заголовок `Start` в `endpoint.go` (тело — `startStage`), `status.go`, `ping.go`, `certificate_provider.go`; комментарий `endpointState` в `started_service.proto` без смены схемы.
- 🆕 **lxd: `GET /admin/tailscale-state`, `DELETE /admin/tailscale-state/{name}`** ([SPEC 176](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/176-LXD_TAILSCALE_STATE_GC/SPEC.md)). Корень — `<state_dir>/tailscale`; имя — один сегмент (`..`, `/`, `\`, NUL, на Windows `:` — 400), файл и симлинк — 400, корень-симлинк — 500; каталог, совпадающий, вложенный или содержащий каталог состояния или Taildrop tailscale-endpoint'а активного или last-good конфига, — 409 с `used_by`; нечитаемый конфиг — 500. Под `applyAccess`. Локальный демон на macOS (каталоги в DataDir лаунчера) и classic-режим корнем не покрыты.
- 🧪 Проверено: юнит-тесты `protocol/tailscale` (проверка файла сверена с настоящим `ipn/store` на десяти образцах; перенос на стадии Initialize настоящего `Endpoint.Start`; отказ старта — четыре стадии без ошибки, закрытый scope, ответы статуса, потока статуса, ping, соединения, UDP и переключателя без паники) и `lxd` (Linux, macOS, Windows), lx-ci. Попутно — гонка в тесте `TestPenalty_S5_secondAttemptAnyError` (SPEC 168): жалоба успевала увести выбор до проверки; проба придержана до проверки, логика ядра не менялась. Не прогонялось: живой узел tailnet с испорченным файлом, вызов маршрутов из лаунчера.

#### v1.14.7-lx.49

Стабильный релиз поверх `v1.14.7-lx.48`: новая редакция `fastest` и удержания (`fastest` с `tolerance: false`), решения владельца 2026-12-07. База — sing-box `v1.14.7`, не менялась. Пользовательские ноты — [`releases/v1.14.7-lx.49.md`](releases/v1.14.7-lx.49.md).

- 🐛 **`fastest`: срочное переключение с выбранного узла без записи** ([SPEC 168](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-168) §2.3, алгоритм S1, S9, S10, H3, H5). Повод — жалоба из чата поддержки: авто-группа на 983 узла после включения держалась за мёртвый первый узел 7–12 минут (замер на эмуляторе), перепроверка из приложения присоединялась к идущему прогону и ждала его конца; выбор пересчитывался только после последней пробы. Выбранные узлы (TCP, затем UDP, если другой) пробуются первыми. Пока у выбранного нет записи — проба не ответила, запись стёрта, холодный старт, — выбор сети сразу уходит на самого быстрого из ответивших в прогоне (хорошие раньше плохих), до первого ответа — на первого ответившего; свежая запись, из-за которой плановый прогон узел пропустил, считается ответом. С первого срочного состояния ответы пишутся в хранилище сразу, без него — одной пачкой в конце, как у апстрима. Окончательный выбор — в конце прогона по скорости и `tolerance`, в удержании после срочного переключения — самый быстрый. Обрыв соединений по `interrupt_exist_connections`, на холодном старте тоже; до двух обрывов за прогон на сеть (L15).
- 🔧 **`fastest`: новая модель ошибок соединений и штрафов** ([SPEC 054](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-054), алгоритм 168 S5–S8, S11, W4, N3). Ошибка боевого соединения запись не стирает ни в первой попытке, ни во второй, ни на пути через роутер (I8). Любая ошибка открытия TCP и UDP, кроме ухода клиента, — одна вторая попытка через первого по порядку выбора из остальных членов с записью, без `tolerance`; удалась — штраф первому, выбор не переносится; не удалась — штрафа нет; жалоба на первого (15 с TCP, 60 с UDP), при двойном провале — на обоих одним прогоном. Классификация «путь мёртв» / «ответ сайта» по типу листа (`penaltySiteOnOpen`) убрана из `fastest`. С 3 штрафов член плохой: выбор — самый быстрый из хороших, плохой только без хороших; уход с плохого без `Interrupt`. Потолок 12, половинение за каждый `interval` от последнего штрафа члена, по монотонным часам при обращении. Проба и удачные соединения штраф не снимают — отменено решение 2026-08-07 «никаких сбросов по времени» и сброс доказательством жизни. Обнуление: ручная перепроверка группы или родителя, сигнал смены сети (и у группы, пропустившей прогон по N2), собственный клапан, перезапуск и применение конфига; каскад от клапана родителя не обнуляет. Замер задержки через группу второй попытки и штрафа не получает (W4). Счётчик — у каждой группы свой, за листом. Цена: молчащий мёртвый узел при одном-двух соединениях уходит пробой по жалобе, до 30 с (было 15 с, после первого удачного запасного соединения; L11); пачка соединений к одному назначению = столько же штрафов (L10); сайт, недоступный только через выбранный узел, — два задержанных соединения на `interval` (L9). Изменение поведения конфига без lx-опций — строки 054 и 168 в реестре [HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/004-HOTFIXES/FEATURE.md). `failover` и `balancer` не менялись.
- 🆕 **Статус группы: штрафы и состояние прогона** (SPEC 168 §6). `Group`: `tolerance`, `hold`, `interval_seconds`, `check_running`, `check_forced`, `check_urgent`, `last_check_time`; `GroupItem`: `penalties` с учётом половинения. Блок `lx_command`, сборка с `with_lx_command`; поля добавочные. `started_service.proto` изменился: лаунчеру нужен ресинк `daemonpb`. Лог: `INFO` — срочное переключение и уход с плохого узла, `DEBUG` — каждый штраф.
- Ключей конфига редакция не добавляет: генераторы L×Box и лаунчера не меняются.
- 🧪 Проверено: юнит-тесты `protocol/group`, `route`, `daemon`, `experimental/libbox` под `-race` (группа из сотен узлов с медленными пробами, мёртвый выбранный узел в середине списка и на холодном старте, ручная перепроверка во время проверки, вторая попытка, штрафы, путь через роутер), lx-ci. Не прогонялось: прогон на эмуляторе с подпиской на 983 узла (после релиза, QA L×Box).

#### v1.14.7-lx.48

Стабильный релиз поверх `v1.14.7-lx.47`, без rc: одно исправление в отправке WireGuard. База — sing-box `v1.14.7`. Пользовательские ноты — [`releases/v1.14.7-lx.48.md`](releases/v1.14.7-lx.48.md).

- 🐛 **AWG decoy and junk packets are sent verbatim when reserved is set** ([SPEC 026](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) §3.4). Штамп reserved стоял в `Send` всех трёх bind и попадал в байты 1–3 каждой датаграммы, включая декои `i1..i5`, декои по рукопожатию и мусор `Jc`. Форк wireguard-go: необязательный `conn.VerbatimSender`, устройство шлёт через него пачку перед инициацией; реализуют `StdNetBind`, `WinRingBind` и ядровый `ClientBind`. Сообщения WireGuard штампуются как раньше. Полевой случай 2026-11-24 (WARP по AWG с reserved не держал соединение у домашнего провайдера) правка не объясняет: проверка на двух NanoPi после релиза разницы между lx.47 и lx.48 не показала (HISTORY спеки).
- 🧪 Проверено: тесты на реальном сокете через `StdNetBind` (форк) и `ClientBind` (ядро) — `i1` байт в байт, инициация с reserved; без правки падают с `c0a1b2c3…` на проводе. Не прогонялось: настоящий сервер WARP; reserved вместе с `S1..S4`/`H1..H4` — известное ограничение.

#### v1.14.7-lx.47

Стабильный релиз поверх `v1.14.7-lx.46`, без rc: один новый экспорт libbox, бинарь `sing-box` по поведению тот же. База — sing-box `v1.14.7`. Пользовательские ноты — [`releases/v1.14.7-lx.47.md`](releases/v1.14.7-lx.47.md).

- 🆕 **`InspectRuleSet` в libbox** ([SPEC 174](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/174-RULE_SET_INSPECT/SPEC.md)). `InspectRuleSet(path, listLimit) (*StringBox, error)`: JSON со счётчиками по видам условий, деревом с обрезанными списками (`<ключ>_total` у обрезанных) и вердиктом `flat`/`compound`. `.srs` и исходный `.json`, AdGuard строками. Домены обходятся потоком через зеркало структуры sing (`unsafe`, раскладку стережёт `TestLXDomainSetMirror` в `lx-ci`), без `Dump()`: пик хипа на уровне обычной загрузки (47 МБ против ~357 МБ у декомпиляции на 1,67 млн суффиксов). Апстримные файлы не тронуты.
- 🧪 Проверено: тесты `common/srs` и `experimental/libbox`; сверка с `Dump()` и замер хипа на пяти реальных наборах локально (macOS arm64); в AAR из полного прогона `lx-ci` есть `Libbox.inspectRuleSet(String, int)`. Не прогонялось: вызов на Android и из L×Box.

#### v1.14.7-lx.46

Стабильный релиз поверх `v1.14.7-lx.45`, без rc: legacy-сборка для старых Intel-маков и два исправления. База — sing-box `v1.14.7`. Пользовательские ноты — [`releases/v1.14.7-lx.46.md`](releases/v1.14.7-lx.46.md).

- 🆕 **Legacy darwin build без naive** ([SPEC 004](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/004-BUILD_CI_RELEASE/SPEC.md)). Новый ассет `sing-box-<ver>-darwin-amd64-legacy-macos-10.13.tar.gz` для Intel-маков на macOS 10.13–12, как `legacy_osx` апстрима: патченый Go 1.26.11 (`.github/setup_go_for_macos1013.sh`), `MACOSX_DEPLOYMENT_TARGET=10.13`, `LX_TAGS` минус `with_naive_outbound` и `with_purego`. Других модулей снимать не пришлось. Собирается дополнительными шагами ноги `build_darwin` amd64. arm64 legacy нет. Паспорт платформы legacy-бинаря называет свой ассет (`lxd.releasePlatformOverride`, задаётся при линковке), иначе клиент обновил бы ядро на обычный архив под macOS 13.
- 🐛 **`rp_filter` возвращается после остановки `auto_redirect`** ([SPEC 173](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md)). Апстримный sing-tun с `7247a83` обнуляет `rp_filter` на всех интерфейсах и не возвращает; форк запоминает ненулевые значения и возвращает их при закрытии последнего auto-redirect в namespace, если ключ всё ещё 0. Затронуты теги `v1.14.6-lx.41` … `v1.14.7-lx.45`, Linux. Проверено в namespace на ubuntu-раннере (run 46935348852); на роутере и в ветке iptables не прогонялось.
- 🐛 **`proxy_header` не теряется в проверке соединения** ([SPEC 139](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/139-CONNECTION_TEST/SPEC.md)). Стадию синтезирует горутина отправки стадий на конце dial; при быстром ответе обработчик успевал вызвать `Finish` раньше, и стадия не создавалась. `lxtrace.Trace.Flush` перед `Finish`. Проявлялось как плавающий `TestStartConnectionTest_ProxyHeaderDepthGate_LX` в `lx-ci`.
- 🧪 Проверено: dry run релизной матрицы на `27b854a7d` (run 46935049675) зелёный целиком: legacy-шаги дали `minos=10.13` и теги без naive, обычная сборка той же ноги — `minos=13.0`; архив скачан, `otool` показывает `LC_VERSION_MIN_MACOSX 10.13`, бинарь запускается на macOS 26 (Rosetta) и проходит `check` на конфиге с vless+uTLS. Имя платформы в паспорте добавлено после этого прогона: в логе ноги darwin/amd64 прогона 46947516365 legacy-бинарь печатает `Platform: darwin-amd64-legacy-macos-10.13` и `minos=10.13`, обычный — `minos=13.0`. Тот прогон (тег на `35eb6bca8`) релиз не опубликовал: шаг Verify legacy упал на проверке `strings … | grep -qx` под `pipefail`, проверка переписана на чтение вывода `version` (`fd31e9ea0`). Не прогонялось: запуск на настоящей macOS 10.13–12.

#### v1.14.7-lx.45

Стабильный релиз поверх `v1.14.7-lx.44`, без rc: две небольшие правки. База та же — sing-box `v1.14.7`. Пользовательские ноты — [`releases/v1.14.7-lx.45.md`](releases/v1.14.7-lx.45.md).

- 🆕 **`ClearDNSCache` в командном API** ([SPEC 172](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/172-CLEAR_DNS_CACHE_RPC/SPEC.md), [singbox-launcher#158](https://github.com/Leadaxe/singbox-launcher/issues/158)). В режиме демона лаунчер убирает `clash_api`, и очистить DNS-кэш было нечем. RPC в блоке `lx_command` вызывает `ClearCache()` DNS-роутера, как Clash API `/cache/dns/flush`; FakeIP не трогает; системный кэш ОС сбрасывается только при TUN-inbound. libbox `CommandClient.ClearDNSCache()`, CLI `sing-box api dns clear-cache`. `started_service.proto` изменился: лаунчеру нужен ресинк `daemonpb`.
- 🔧 **Таргет macOS у darwin-бинарей — 13.0** ([SPEC 004](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/004-BUILD_CI_RELEASE/SPEC.md)). Нога `build_darwin` задаёт `MACOSX_DEPLOYMENT_TARGET=13.0`; раньше clang брал таргет из SDK раннера (`minos 26.0`). 13.0 — порог статической `libcronet.a`. Verify-шаг сверяет `minos` через `otool`.
- 🧪 Проверено: тесты `daemon` и `libbox` с тегом и без, CLI против локального ядра, dry run релизной матрицы: `darwin/amd64` в CI с `minos 13.0`; нога `darwin/arm64` в CI раннер macOS не получила ни в одной попытке, поэтому arm64 собран локально той же командой — `minos 13.0`, бинарь запускается. Не прогонялось: лаунчер и L×Box с новым вызовом; запуск бинарей на macOS 13–15.

#### v1.14.7-lx.44

Стабильный релиз, сводит `v1.14.6-lx.44-rc.1` (не публиковался) и `v1.14.7-lx.44-rc.2`. База — sing-box `v1.14.7`, дрейф от `upstream/stable` 0. Кода сверх rc.2 нет: после его тега в ветке только документы. Пользовательские ноты — [`releases/v1.14.7-lx.44.md`](releases/v1.14.7-lx.44.md).

- 🔧 **Синк с апстримом `v1.14.7`** ([SPEC 171](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171)), 18 коммитов; состав — в секции rc.2.
- 🔧 **Тест скорости с пустым тегом идёт по правилам маршрутизации** ([SPEC 139](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/139-CONNECTION_TEST/SPEC.ru.md) §3.6). Один такой тест одновременно; `http3` с пустым тегом — ошибка. RPM по правилам на 21–38 % ниже, чем с тегом узла: ограничение принято владельцем 2026-12-01, два значения между собой не сравниваются.
- 🔧 **Служба `lxd` поднимает лимит открытых файлов до 1 000 000** ([SPEC 057](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/057-LXD_MTLS_SERVICE/SPEC.md)).
- 🐛 **TCP через TUN восстанавливается после исчерпания дескрипторов** ([SPEC 040](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md)), форк `sing-tun`.
- 🐛 **SOCKS и HTTP-узел не висят на молчащем прокси**: ограничение рукопожатия 15 с снова наше ([SPEC 161](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md)); HTTP-узел отличает отказ назначения от отказа узла ([SPEC 138](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-138)).
- 🐛 **Проверка соединения через ручную группу называет узел** (SPEC 139 §4).
- 🧪 Проверено: тесты пакетов, `go vet` на трёх ОС, dry run релизной матрицы, `auto_redirect` и замер теста скорости на NanoPi, AAR на эмуляторе Android (SPEC 171 §10–12). Не прогонялось: физическое Android-устройство; исчерпание дескрипторов на устройстве; тест скорости по правилам и ручная группа из интерфейса лаунчера и L×Box; тест скорости на канале быстрее ~90 Мбит/с.

#### v1.14.7-lx.44-rc.2

Пререлиз на новой базе: sing-box `v1.14.7` ([SPEC 171](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171)). Пререлиз `v1.14.6-lx.44-rc.1` не публиковался (darwin-arm64 не получил раннер macOS), поэтому его четыре правки впервые выходят здесь — тест скорости по правилам, узел ручной группы в проверке соединения, TCP через TUN после исчерпания дескрипторов, лимит дескрипторов `lxd`; описание — в секции rc.1 ниже. Сверх них — синк и возврат ограничения рукопожатия SOCKS и HTTP.

- 🔧 **Синк с апстримом `v1.14.7`** (18 коммитов). Что пришло для пользователя:
  - REALITY при провале проверки сервера отвечает ошибкой сразу; маскировочный запрос к dest идёт в фоне, не дольше `handshake_timeout`. Раньше соединение ждало его окончания.
  - DNS через TCP и TLS договаривается с сервером об EDNS0 keepalive; простаивающее общее соединение закрывает мультиплексор.
  - TUN больше не перехватывает DNS на порт 53 по любому адресу: на уровне TUN — только адреса `dns_address`, остальное ловят правила `hijack-dns`. Конфиги L×Box и лаунчера такие правила содержат.
  - auto-redirect: метки по умолчанию снова `0x2023`/`0x2024`/`0x2025`, исправлены DNS на link-local и приоритет наборов адресов (форк `sing-tun`).
  - При `auto_detect_interface` настройка `route.default_interface` не перекрывает автоопределение; сброс сети по интерфейсам уточнён.
  - Chrome-отпечаток uTLS при ALPN без `h2` (например, WebSocket) не шлёт ALPS.
  - Исправления в Hysteria Brutal, Shadowsocks, ShadowTLS, Snell, VMess, multiplex, Cloudflared, OpenConnect; общие ICMP-сокеты в `direct`; `fallback_delay` в route-options принимает число.
- 🐛 **SOCKS и HTTP-узел снова не висят на молчащем прокси** ([SPEC 161](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md)). Апстрим в `v1.14.7` убрал свои таймауты рукопожатия SOCKS и HTTP, на которые мы полагались с `v1.14.4-lx.37`: прокси, принявший TCP и замолчавший, держал бы соединение без предела (issue #74). Ограничение 15 с от установки TCP снова наше. Заодно HTTP-узел начал отличать отказ назначения от отказа узла ([SPEC 138](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-138)): эту часть потерял синк 166, и ни в один стабильный релиз она не попала.
- 🧪 Проверено тестами пакетов (затронутые — и под `-race`), `go vet` на трёх ОС, `lx-check`, dry run релизной матрицы.

#### v1.14.6-lx.44-rc.1

Пререлиз после `v1.14.6-lx.43`: тест скорости без выбранного узла идёт по правилам маршрутизации, проверка соединения называет узел ручной группы, TCP через TUN переживает исчерпание дескрипторов. База та же — sing-box `v1.14.6` + 6 коммитов `upstream/stable`. Апстрим 2026-12-01 выпустил `v1.14.7` (18 коммитов сверх базы): в этот пререлиз они не взяты, синк идёт отдельной задачей.

- 🔧 **Тест скорости с пустым тегом шёл мимо правил** ([SPEC 139](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/139-CONNECTION_TEST/SPEC.ru.md) §3.6). `StartNetworkQualityTest` без `outboundTag` открывал все соединения на `route.final`. Теперь каждое соединение теста входит в роутер как обычное: правила по домену и адресу, сниффинг, выбор в группах, detour. Явный тег работает как раньше; прежнее поведение — тег `route.final`, переданный явно. Протокол, libbox и CLI не менялись, стадий у теста нет.
  - Одновременно идёт один тест скорости по правилам, второй получает `busy`.
  - `http3` с пустым тегом отдаёт ошибку и просит передать тег узла.
  - Отказ роутера (правило `reject`, нет исходящего) приходит причиной в ошибке теста.
  - Соединения теста видны в списке соединений под типом входа `lx-nq-test`, их трафик входит в счётчики узлов.
  - Замер на NanoPi: скорость и задержка в покое совпадают с тестом с тегом (разница до 3,4 % при разбросе между прогонами 15–40 %). RPM по правилам ниже на 21–38 %: тест не получает времени TCP-соединения, и установка соединения попадает во время TLS. RPM двух путей между собой не сравним.
- 🐛 **Проверка соединения через ручную группу не называла узел** (SPEC 139 §4). С тегом ручной группы (selector) стадия `dial` называла саму группу. Теперь на каждую ручную группу цепочки пишется стадия `group` с выбранным узлом, а `dial` называет конечный узел и `via_group`, как на пути по правилам.
- 🐛 **TCP через TUN не восстанавливался после исчерпания дескрипторов** ([SPEC 040](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md)). Когда процесс упирался в лимит открытых файлов, цикл приёма соединений завершался, и TCP через TUN не работал до перезапуска при живом процессе и UDP. Теперь нехватку ресурсов цикл пережидает на том же листенере, а неудачное пересоздание листенера повторяет. Правка в форке `sing-tun`.
- 🔧 **Служба `lxd` поднимает лимит открытых файлов до 1 000 000** ([SPEC 057](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/057-LXD_MTLS_SERVICE/SPEC.md)). Рецепты procd и systemd задают лимит, а демон на Linux поднимает его себе при старте: уже установленные службы получают его с обновлением бинарника. Раньше служба работала с системным значением, на OpenWrt 4096.
- 🧪 Проверено тестами пакетов, `lx-ci` и замером на NanoPi. В лаунчере, в L×Box и на устройстве с этим ядром не прогонялось, в том числе правка TUN на Android — это проверка пререлиза перед стабильным тегом.

#### v1.14.6-lx.43

Стабильный релиз после `v1.14.6-lx.42`: один хотфикс апстримного кода. База та же — sing-box `v1.14.6` + 6 коммитов `upstream/stable`, дрейф 0; зависимости и тулчейн не менялись. Пользовательские ноты — [releases/v1.14.6-lx.43.md](releases/v1.14.6-lx.43.md).

- 🐛 **Определение типа NAT ждало дольше таймаута клиента** ([SPEC 170](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/170-STUN_NAT_TYPE_RTO_CAP/SPEC.md), фича HOTFIXES). Апстримный `common/stun` брал интервал повтора как `3 × задержка первого запроса` без потолка; первый запрос через холодный узел включает рукопожатие прокси, а два молчащих шага фильтрации ждут `14·RTO` — 33,6 с при задержке 0,8 с. RTO ограничен 1 с и перед фильтрацией пересчитывается по наименьшей задержке (запросы mapping идут по поднятому пути). Число повторов, задержка в результате и протокол не менялись. 13 изменённых строк в `common/stun/stun.go` под `// lx: SPEC 170`, расчёт — в `rto_lx.go`. Найдено проверкой L×Box на эмуляторе с `v1.14.6-lx.42-rc.1`.
- 🧪 Loopback-тест: 17,3 с на апстримном коде, 3,9 с с правкой. Пакет `common/stun` добавлен в `lx-ci`: раньше он в CI не тестировался. С живым сервером через узел не прогонялось — критерий 3 SPEC 170 закрывает клиент на этом пине.
- 📝 Документы [SPEC 139](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/139-CONNECTION_TEST/SPEC.ru.md) §3.5 дополнены: план, чеклист и итоги живых проверок `v1.14.6-lx.42-rc.1` (роутер через лаунчер, L×Box на эмуляторе).

#### v1.14.6-lx.42

Стабильный релиз после `v1.14.6-lx.41`: STUN-тест без узла идёт по правилам маршрутизации, DTLS-библиотека OpenConnect обновлена. База та же — sing-box `v1.14.6` + 6 коммитов `upstream/stable`, дрейф 0. Пользовательские ноты — [releases/v1.14.6-lx.42.md](releases/v1.14.6-lx.42.md).

- 🐛 **STUN-тест с пустым тегом идёт через роутер** ([SPEC 139](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/139-CONNECTION_TEST/SPEC.ru.md) §3.5) — как в `rc.1`: правила, сниффинг, выбор в группах; стадии проверки соединения и первопричина в том же потоке; libbox `StartSTUNTestWithStages`; стадия `group` называет UDP-узел вложенной группы. Проверено владельцем на роутере через лаунчер: запрос к `stun.rtc.yandex.net` ушёл напрямую по правилу, стадии видны.
- 🔐 **`pion/dtls/v3` 3.1.5 → 3.1.13** (GHSA-7c2r-jhm9-43vf: путаница схем подписи в DTLS-рукопожатии позволяла выдать себя за сервер OpenConnect). Версия выше, чем в `upstream/stable`; пометка `lx:` в `go.mod`, на синке взять пин апстрима, когда он будет не старше. Вместе с ней пришли `pion/transport/v5` и `testify` 1.12.1. Тестов у `sing-openconnect` нет, рукопожатие с живым сервером не прогонялось.
- 🧪 Полная релизная матрица с бампом собрана без публикации до тега (`lx-release` 46569352713: 13 сборок и AAR). L×Box на эмуляторе с этим ядром на момент тега ещё проверялся.

#### v1.14.6-lx.42-rc.1

Пререлиз после `v1.14.6-lx.41`: STUN-тест без выбранного узла идёт по правилам маршрутизации. База та же — sing-box `v1.14.6` + 6 коммитов `upstream/stable`, дрейф 0.

- 🐛 **STUN-тест с пустым тегом шёл мимо правил** ([SPEC 139](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/139-CONNECTION_TEST/SPEC.ru.md) §3.5). `StartSTUNTest` без `outboundTag` открывал сокет на `route.final` и не вызывал роутер: запрос уходил не туда, куда пошёл бы обычный трафик к этому серверу. Теперь пустой тег идёт через роутер как обычное UDP-соединение: правила по домену и адресу, сниффинг, выбор в группах, detour. Явный тег работает как раньше; прежнее поведение — тег `route.final`, переданный явно. Правила по inbound, процессу и адресу источника в тесте не срабатывают: источника в запросе нет.
- 🆕 **Стадии в STUN-тесте.** Тест через роутер отдаёт в том же потоке стадии проверки соединения (`route`, `group`, `dial` и глубже) и первопричину, если путь оборвался: правило `reject` или не открывшийся узел приходят ошибкой сразу, без ожидания таймаута STUN. В libbox — `StartSTUNTestWithStages`; апстримный `StartSTUNTest` не изменён и на новом ядре отдаёт фазы и результат без стадий. `sing-box api stun` печатает стадии.
- 🐛 **Стадия `group` называла TCP-узел для UDP** у вложенной группы, чей узел для UDP отличается от узла для TCP ([SPEC 168](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-168)).
- 🧪 Проверено loopback-тестами и `lx-ci`. На роутере, в лаунчере и в L×Box с этим ядром не прогонялось — это проверка пререлиза перед стабильным тегом.

#### v1.14.6-lx.41

Стабильный релиз после `v1.14.4-lx.40`; код тот же, что в `rc.1`. Пользовательские заметки — [releases/v1.14.6-lx.41.md](releases/v1.14.6-lx.41.md). База — sing-box `v1.14.6` + 6 коммитов `upstream/stable` (`7359b0432`), дрейф 0; Go `1.26.11`. Выпущен по команде владельца 2026-11-30 после прогона `rc.1` на роутере.

- 🔄 **Синк `upstream/stable` до `v1.14.6` + 6** ([SPEC 169](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-169)) — состав в секции `rc.1` ниже. Своих новых фич нет.
- 🔄 **`auto_redirect` не возвращает sysctl при остановке** (поведение апстрима, форк `sing-tun` `3281352`): на старте пишет `rp_filter = 0` всем IPv4-интерфейсам и включает форвардинг, при остановке оставляет как есть; раньше значения форвардинга восстанавливались.
- 🧪 **Прогон `rc.1` на NanoPi** (FriendlyWrt 25.12, aarch64; бинарь `linux-arm64` из релиза, checksum сверен). TUN на system-стеке с `auto_route` + `auto_redirect`, в TUN направлен только `1.0.0.1/32`, сторож на 300 с. Клиент в отдельном network namespace за veth-интерфейсом, которому до старта выставлен `rp_filter = 1`: ядро сбросило его в 0. Три круга: 9 соединений из 9 прошли через TUN (6 форвардных из namespace по HTTP и HTTPS, 3 локальных), ошибок в логе нет. После остановки `ip rule`, `ip -6 rule`, таблицы маршрутов и sysctl платы побайтно как до запуска, nftables — та же структура. Стенд убран.
- ⏸️ AAR на устройстве не прогонялся.

#### v1.14.6-lx.41-rc.1

Пререлиз после `v1.14.4-lx.40`: смена апстримной базы и тулчейна, своих новых фич нет. База — sing-box `v1.14.6` + 6 коммитов `upstream/stable` (`7359b0432`), дрейф 0.

- 🔄 **Синк `upstream/stable` до `v1.14.6` + 6** ([SPEC 169](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-169)). От апстрима: потоковый DNS (`tcp`, `tls`) не зависает на мёртвом переиспользованном соединении и закрывает его после 15 с простоя; ошибка DNS-exchange по правилам снова пишется в лог; auto-redirect не теряет форвардные пакеты на `rp_filter`; naive не зависает и не съедает память при сбросе сети (новый `cronet-go`); HTTP- и mixed-inbound ограничивают размер заголовка запроса; проверка дублей тегов в группах больше не квадратичная. Конфликты — только `go.mod`/`go.sum`; швы в `urltest.go` (SPEC 168), пуле DNS-соединений (SPEC 139) и `route/network.go` (SPEC 047) слились без правок. Хотфиксов этим синком апстрим не закрыл.
- 🔄 **Сброс сети при `routing_mark` и `default_interface`** (поведение апстрима). С `route.default_interface` сброс запускает только изменение этого интерфейса; с `routing_mark` без `auto_detect_interface` смена интерфейса по умолчанию сброс не запускает. Конфиги с `auto_detect_interface` (L×Box, лаунчер, скрипты OpenWrt) работают как раньше.
- 🔧 **Go `1.26.11`** (было `1.26.10`) — вслед за апстримом; Go 1.27 апстрим в stable попробовал и откатил, минор не менялся. `upstream.version` — `1.14.6`.
- 🔧 Форк `sing-tun` слит с апстримным `7247a83ce02d` (`3281352`), патчи self-heal сохранены; `wireguard-go`, `gvisor`, `utls` — без изменений.
- 🧪 Полная релизная матрица собрана без публикации до тега (`lx-release` 46462873711: 13 сборок и AAR на Go 1.26.11, Win7 — на своём патченном тулчейне). Зеркало musl-тулчейна под новый `cronet-go` залито. На устройстве и на роутере с `auto_redirect` не прогонялось — это проверка самого пререлиза перед стабильным `lx.41`.

#### v1.14.4-lx.40

Стабильный релиз после `v1.14.4-lx.39`; содержимое то же, что в `rc.1`. Пользовательские заметки — [releases/v1.14.4-lx.40.md](releases/v1.14.4-lx.40.md). База та же — sing-box `v1.14.4` + 150 коммитов `upstream/stable` (`a459df92d`). Выпущен сразу после `rc.1` по команде владельца 2026-11-30: релиз нужен, чтобы обновить L×Box и лаунчер.

- ⚠️ **Режимы `urltest` переименованы, `mode: failover` меняет смысл** ([SPEC 168](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-168)). `fastest` — прежний `least_test`, `balancer` — прежний `round_robin`; прежние имена принимаются с предупреждением при старте. `failover` теперь работает по порядку списка `outbounds`. Прежнее поведение `failover` (держать узел до отказа) даёт `mode: fastest` с `tolerance: false`. Конфиг со старым `mode: failover` стартует и начинает работать по порядку. Поле `mode` в статусе группы отдаёт новые имена.
- ✨ **`failover` по порядку списка** ([алгоритм](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/ALGORITHM.md)). Работает первый живой узел сверху, один на TCP и UDP. Каждый `interval` проверяются текущий узел и все выше него; узлы ниже проб не получают. Текущий узел ждётся до конца его проверки (ответ, отказ или таймаут 15 с); пока он молчит, замену ищет лесенка: через 5 с проверяется следующий по списку, затем каждую секунду ещё один ниже, ответивший узел останавливает спуск. Когда текущий признан мёртвым, группа встаёт на самого верхнего из ответивших; молчащий узел выше ответившего удерживает первенство 5 с; незавершённые проверки отменяются и ничего не записывают. Узел выше ответил — через 2 с повторная проверка, после двух ответов группа сразу возвращается на него. Принудительная проверка идёт тем же порядком. Ошибка боевого соединения запускает проверку текущего узла не чаще раза в 15 с, выбор меняет только проверка; несостоявшееся TCP-соединение один раз повторяется через найденную лесенкой замену, иначе через следующий по списку. Штрафов `fastest` в этом режиме нет. При старте — `WARN` про узел группы, не умеющий UDP.
- 🔄 **`tolerance` принимает число или `false`** ([SPEC 116](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-116)). `false` в `fastest` — удержание узла до отказа; `true` — ошибка старта. Уход с узла, который отвечает вдвое медленнее соседей, удалён ([SPEC 126](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-126)): узел, который отвечает, считается живым.
- 🔄 **Проверка членов-групп.** Селектор в составе `urltest` не раскрывается: один запрос через активный пункт вместо проверки всех пунктов. Вложенная `urltest`-группа в плановой проверке получает один запрос; собственную перепроверку она делает, только когда до неё дошла принудительная проверка родителя.
- 🔄 **Принудительные проверки одной группы сходятся в одну.** Запрос во время идущей проверки присоединяется к ней, запрос в течение 5 с после её конца получает готовый результат. Перепроверка из приложения, пришедшая во время плановой, ждёт её конца, а не возвращает пустой результат. Группа вне активного дерева маршрутизации пропускает проверку по смене сети.
- 🔄 **Ошибка UDP не стирает запись узла** (`fastest`, `failover`). Она запускает проверку узла по TCP, не чаще раза в 60 с; узел, не умеющий UDP по типу, проверку не запускает: такой поток отбивает роутер, как у апстрима. `balancer` по UDP не менялся.
- 🔄 **`URLTestOutbound` не пишет в хранилище задержек** ([SPEC 015](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md)). Задержка приходит только в ответе вызова; замер по цели приложения больше не меняет живость узла для групп и не появляется в `SubscribeGroups`/`SubscribeOutbounds`.
- 🆕 **`Group.selected_udp`** — узел для UDP в `fastest`-группе, когда он не совпадает с `selected`; в libbox — `OutboundGroup.SelectedUDP`.
- 🐛 **`GetOutboundConfig` читает снимок конфига с комментариями** ([SPEC 165](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/073-CHAIN/HISTORY.md#task-165)): вызов падал на конфиге с маркерами лаунчера; тест соединения тем же декодером определяет мультиплекс.
- 🐛 **`sing-box schema` снова строит схему.** В `rc.1` команда падала на ключе `tolerance` (`unmapped custom JSON type option.URLTestTolerance`): новый тип не описывал себя для генератора. Проверочная сборка `lx-ci` на `rc.1` из-за этого красная; остальное в `rc.1` и в этом релизе совпадает.
- 🧪 Юнит-тесты по правилам [алгоритма](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/ALGORITHM.md) и стенд с собранным ядром на NanoPi и на Mac, оба на loopback ([отчёт](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-168-implementation-report)); на устройстве с живыми узлами не прогонялось.
- ⏸️ **Синк `upstream/stable` отложен.** Апстрим впереди на 18 коммитов (`v1.14.6`, Go `1.26.11` и `1.27.4`); смена тулчейна требует прогона AAR на устройстве, синк — отдельной задачей.

#### v1.14.4-lx.40-rc.1

Пререлиз после `v1.14.4-lx.39`. База та же — sing-box `v1.14.4` + 150 коммитов `upstream/stable` (`a459df92d`).

- ⚠️ **Режимы `urltest` переименованы, `mode: failover` меняет смысл** ([SPEC 168](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-168)). `fastest` — прежний `least_test`, `balancer` — прежний `round_robin`; прежние имена принимаются с предупреждением при старте. `failover` теперь работает по порядку списка `outbounds`. Прежнее поведение `failover` (держать узел до отказа) даёт `mode: fastest` с `tolerance: false`. Конфиг со старым `mode: failover` стартует и начинает работать по порядку. Поле `mode` в статусе группы отдаёт новые имена.
- ✨ **`failover` по порядку списка** ([алгоритм](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/ALGORITHM.md)). Работает первый живой узел сверху, один на TCP и UDP. Каждый `interval` проверяются текущий узел и все выше него; узлы ниже проб не получают. Текущий узел ждётся до конца его проверки (ответ, отказ или таймаут 15 с); пока он молчит, замену ищет лесенка: через 5 с проверяется следующий по списку, затем каждую секунду ещё один ниже, ответивший узел останавливает спуск. Когда текущий признан мёртвым, группа встаёт на самого верхнего из ответивших; молчащий узел выше ответившего удерживает первенство 5 с; незавершённые проверки отменяются и ничего не записывают. Узел выше ответил — через 2 с повторная проверка, после двух ответов группа сразу возвращается на него. Принудительная проверка идёт тем же порядком. Ошибка боевого соединения запускает проверку текущего узла не чаще раза в 15 с, выбор меняет только проверка; несостоявшееся TCP-соединение один раз повторяется через найденную лесенкой замену, иначе через следующий по списку. Штрафов `fastest` в этом режиме нет. При старте — `WARN` про узел группы, не умеющий UDP.
- 🔄 **`tolerance` принимает число или `false`** ([SPEC 116](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-116)). `false` в `fastest` — удержание узла до отказа; `true` — ошибка старта. Уход с узла, который отвечает вдвое медленнее соседей, удалён ([SPEC 126](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-126)): узел, который отвечает, считается живым.
- 🔄 **Проверка членов-групп.** Селектор в составе `urltest` не раскрывается: один запрос через активный пункт вместо проверки всех пунктов. Вложенная `urltest`-группа в плановой проверке получает один запрос; собственную перепроверку она делает, только когда до неё дошла принудительная проверка родителя.
- 🔄 **Принудительные проверки одной группы сходятся в одну.** Запрос во время идущей проверки присоединяется к ней, запрос в течение 5 с после её конца получает готовый результат. Перепроверка из приложения, пришедшая во время плановой, ждёт её конца, а не возвращает пустой результат. Группа вне активного дерева маршрутизации пропускает проверку по смене сети.
- 🔄 **Ошибка UDP не стирает запись узла** (`fastest`, `failover`). Она запускает проверку узла по TCP, не чаще раза в 60 с; узел, не умеющий UDP по типу, проверку не запускает: такой поток отбивает роутер, как у апстрима. `balancer` по UDP не менялся.
- 🔄 **`URLTestOutbound` не пишет в хранилище задержек** ([SPEC 015](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md)). Задержка приходит только в ответе вызова; замер по цели приложения больше не меняет живость узла для групп и не появляется в `SubscribeGroups`/`SubscribeOutbounds`.
- 🆕 **`Group.selected_udp`** — узел для UDP в `fastest`-группе, когда он не совпадает с `selected`; в libbox — `OutboundGroup.SelectedUDP`.
- 🐛 **`GetOutboundConfig` читает снимок конфига с комментариями** ([SPEC 165](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/073-CHAIN/HISTORY.md#task-165)): вызов падал на конфиге с маркерами лаунчера; тест соединения тем же декодером определяет мультиплекс.
- 🧪 Юнит-тесты по правилам [алгоритма](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/ALGORITHM.md) и стенд с собранным ядром на NanoPi и на Mac, оба на loopback ([отчёт](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-168-implementation-report)); на устройстве с живыми узлами не прогонялось.
- ⏸️ **Синк `upstream/stable` отложен.** Апстрим впереди на 18 коммитов (`v1.14.6`, Go `1.26.11` и `1.27.4`); смена тулчейна требует прогона AAR на устройстве, синк — отдельной задачей.

#### v1.14.4-lx.39

Стабильный релиз после `v1.14.4-lx.38`. Пользовательские заметки — [releases/v1.14.4-lx.39.md](releases/v1.14.4-lx.39.md). База та же — sing-box `v1.14.4` + 150 коммитов `upstream/stable` (`a459df92d`). Go `go1.26.10`, зависимости и сабмодули не менялись; в `lx-ci.yml` к race-прогону добавлены пакеты `route` и `protocol/tun`.

- ✨ **Счётчики правил в `GetRules`** ([SPEC 167](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/167-RULE_MATCH_COUNTERS/SPEC.md)). У каждой записи `route.rules` и `dns.rules` — `Index` (позиция в итоговом конфиге), `MatchCount` (срабатывания с последнего старта ядра, нули тоже), `Upload`/`Download` (байты соединений, которым правило выбрало маршрут; у DNS — 0). Считаются ранний матчинг TUN (только завершающие вердикты) и очередь `auto_redirect` (drop, reject TCP, bypass); проверка соединения не считается. Цена — один атомарный инкремент на срабатывание, без аллокаций. Только с `with_lx_command`. Проверено юнитами, бенчмарком и стендом очереди на NanoPi; на устройстве не прогонялось.
- 🔄 **`GetRules` отдаёт запись финала** в конце каждого списка: `Type = "final"`, `Index` = длина списка, `Payload` — outbound или DNS-сервер финала, `Action = "route"`. Клиент, показывающий `GetRules` построчно, увидит две новые строки, пока не отличит их по `Type`.
- ✨ **Заголовки ответа и цепочка редиректов** ([SPEC 058](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/058-GET_URL_VIA_OUTBOUND/SPEC.md) §2.4, [SPEC 139](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/139-CONNECTION_TEST/SPEC.md) §3.3). `GetURLResult`: `Headers()`, `HeadersTruncated()`, `Redirects()` (шаги 3xx: `Link`, `Status`, `Location`, `RemoteAddr`, `Headers`); бюджет 16 KiB, конечный ответ первым, непоместившаяся пара пропускается целиком. Тест соединения отдаёт заголовки своего ответа, по редиректам не идёт. В лог и трассу заголовки не пишутся. Проверено живьём через WARP MASQUE.
- ⏸️ **Синк `upstream/stable` отложен.** Апстрим ушёл на 18 коммитов вперёд (`v1.14.6`, Go `1.26.11`). Релиз по команде владельца 2026-11-29 без синка; синк — отдельной задачей.

#### v1.14.4-lx.38

Стабильный релиз-хотфикс после `v1.14.4-lx.37`. Пользовательские заметки — [releases/v1.14.4-lx.38.md](releases/v1.14.4-lx.38.md). База та же — sing-box `v1.14.4` + 150 коммитов `upstream/stable` (`a459df92d`). Go `go1.26.10`, зависимости не менялись.

- 🐛 **`FormatConfig` даёт ту же форму блока `lx`, что снимок `GetRunningConfig`** ([SPEC 037](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/037-RUNNING_CONFIG_RPC/SPEC.md)). С `v1.14.1-lx.13` снимок канонизирует `lx` через `option.ResolveLX` ([SPEC 098](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.md)), а `FormatConfig` нет. L×Box сравнивает обе формы строкой и после каждой пересборки конфига показывал «Config changed — restart VPN to apply», а с Auto-restart лишний раз перезапускал туннель: шаблон пишет умолчание `lx.sniff_guard.nodes.sni_mismatch: true`, снимок его выбрасывает. Теперь `FormatConfig` зовёт `ResolveLX` перед кодированием; невалидный `lx` — ошибка формата. Решение product owner L×Box 2026-11-28, причина и отвергнутые варианты — в HISTORY.md задачи. Не затронуто: `daemon.StartedService.FormatConfig` (gRPC `lxd`) блок `lx` по-прежнему не канонизирует.
- 🐛 **`round_robin`: события одного тика часов больше не равны** ([SPEC 138](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-138), [#89](https://github.com/Leadaxe/sing-box-lx/issues/89)). Монотонные часы Go на Windows стоят до 15,6 мс; два события одного тика сравнивались как равные: второе соединение сразу после исхода первого считалось той же попыткой (K2 не срабатывал), выбор до конца раунда — выбором в паузе (лишний раунд по W5). Моменты событий берутся из строго растущих часов `rrNow`. Проверено юнитами с часами, квантованными до 15,625 мс; на стенде и на Windows не прогонялось.
- 🐛 **Тест соединения: отказ неожидаемой стадии не считается восстановленным** ([SPEC 139](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/139-CONNECTION_TEST/SPEC.md), [#89](https://github.com/Leadaxe/sing-box-lx/issues/89)). Отказ ответа XHTTP-загрузки, обработанный до возврата `DialContext` или в том же тике часов, засчитывался как восстановленный, и корневая причина выходила пустой. `Stage.Unawaited` помечает такую стадию.
- ⏸️ **Синк `upstream/stable` отложен.** Апстрим ушёл на 12 коммитов вперёд (`v1.14.5`, `v1.14.6`, Go `1.26.11`). Это хотфикс-релиз по решению владельца 2026-11-28; синк — отдельной задачей.

#### v1.14.4-lx.37

Стабильный релиз после `v1.14.4-lx.36`; сводка `rc.1`–`rc.3` и синка до `a459df92d`. Пользовательские заметки — [releases/v1.14.4-lx.37.md](releases/v1.14.4-lx.37.md). База — sing-box `v1.14.4` + 150 коммитов `upstream/stable` (`a459df92d`), дрейф 0. Go `go1.26.10`.

- ⚠️ **Ломающие изменения конфига** ([SPEC 165](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/073-CHAIN/HISTORY.md#task-165) §5): цепочка — перезапись `detour`, `idle_timeout`/`strip`/`strip_evasion` цепочки и корневой `lx.mtu_align` — ошибки загрузки, вместо них блок `lx.detour`; удалены `GetChainCloneConfig` и `GetChains`. Подробности — в секции `rc.2`.
- 🐛 **`round_robin` самовосстанавливается по отказу соединения** ([SPEC 138](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-138)); `least_test`/`failover`: отказ прокси-узла — «путь мёртв» ([SPEC 054](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-054)).
- ✨ **Тестовый outbound `impair`** с управлением на лету, в стандартных сборках и AAR ([SPEC 164](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/164-IMPAIR_OUTBOUND/SPEC.md)).
- 🐛 `tls.fragment`: рукопожатие с неподтверждающим сервером укладывается в таймаут ([SPEC 163](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.md)); AmneziaWG I1–I5 без гонки с рукопожатиями; атомарный `selector`.
- 🔄 **Синк `upstream/stable` до `a459df92d`** ([SPEC 166](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166)): сняты хотфиксы, закрытые апстримом; `sing-tun` слит с `adc31e26d330`, `wireguard-go` — снова на ветке `lx`.
- 🆕 `GetEffectiveConfig`, `GetOutboundConfig(tag)`; `sing-box api group pool`; `SetImpair`/`ScheduleImpair`/`GetImpairStatus` в libbox.

#### v1.14.4-lx.37-rc.3

Пререлиз после `v1.14.4-lx.37-rc.2`. База та же — sing-box `v1.14.4` + 146 коммитов `upstream/stable` (`060f54a9a`), дрейф 0. Конфиг не меняется.

- 🆕 **Управление `impair` на лету из Android-клиента** ([SPEC 164](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/164-IMPAIR_OUTBOUND/SPEC.md)). В `CommandClient` libbox появились `SetImpair`, `ScheduleImpair` и `GetImpairStatus` — те же операции, что у gRPC демона и `sing-box api impair`; ответ — объект `ImpairStatus` с JSON статуса. Нужны для отладочного API клиентов: менять канал тестового узла, не перезапуская ядро.
- 🐛 **AmneziaWG: смена I1–I5 на работающем устройстве больше не гоняется с рукопожатиями.** Цепочки I1–I5 хранятся атомарно, `IpcSet` можно звать во время отправки рукопожатий (форк `wireguard-go` `0d6763b`, по мотивам amneziawg-go `735cffbcb`).
- 🧰 Форк `wireguard-go` снова ведётся на ветке `lx`, релизная линия `lx-awg2-v007` в неё влита; пин сабмодуля и `.gitmodules` обновлены, код форка не менялся.

#### v1.14.4-lx.37-rc.2

Пререлиз после `v1.14.4-lx.37-rc.1`. База — sing-box `v1.14.4` + 146 коммитов `upstream/stable` (`060f54a9a`, 2026-11-26; нового тега нет), **дрейф 0** ([SPEC 166](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166)). Отложенный в rc.1 синк сделан. Go `go1.26.10` как у stable. Сабмодули: `wireguard-go` — `5e0ba64` (ветка `lx-awg2-v007`, принят апстримный `afd160a`), `sing-tun` — `53e0731` (принят апстримный `725b9b9`, 18 коммитов), `gvisor` и `utls` — как в rc.1. Версии модулей, отложенные в rc.1, взяты вместе с мержем: cronet-go `72c4e6f77628` (равен stable; зеркало musl-тулчейна под него собрано), `quic-go` `sing-box-mod.15`, `sing`, `sing-mux`, `sing-quic`, `sing-openvpn`, `sing-shadowtls`, `sing-snell`, `sing-vmess`, `sing-cloudflared`, `bbolt`, `netlink`, `tfo-go` v2.3.3. Наши отличия от stable прежние, с пометкой `lx:`: директива `go 1.26.0`, более новые `golang.org/x/*`, grpc v1.83.2, go-jose v4.1.4, NDK r28c. Полная релизная матрица без публикации прогнана на этих версиях (13 из 13).

**⚠️ Ломающие изменения конфига ([SPEC 165](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/073-CHAIN/HISTORY.md#task-165) §5).** Генераторам конфигов (LxBox, singbox-launcher) нужно поменять:

- **Ошибки загрузки — убрать из генератора:** `idle_timeout`, `strip` и `strip_evasion` в конфиге цепочки (звеньев больше нет; `strip` переехал в `lx.detour.strip`); корневой `lx.mtu_align` — теперь `lx.detour.mtu_align`, а `lx.mtu_align.except` — `lx.detour.except_outbounds`. Текст ошибки называет новое место ключа.
- **Поведение по умолчанию:** без ключа `lx.detour` (то же, что `true`) фильтры `strip` действуют на любой узел, чьё соединение пришло через `detour` без сокета ядра, а не только на звенья цепочек; выравнивание MTU — `clamp`. Поведение апстрима — `"lx": {"detour": false}`.
- **Новая ошибка загрузки у узлов на позициях ≥ 1 цепочки:** фиксированный локальный порт — WireGuard `listen_port`, Tailscale `listen_port` / `relay_server_port`, OpenConnect `dtls_local_port`. Поля сокета, которые апстрим под `detour` не применяет (`bind_interface`, `routing_mark`, `tcp_fast_open` и др.), ошибкой не становятся.
- **Собственный `detour` узла на позиции ≥ 1 перекрывается:** такой узел ходит путём цепочки везде, включая прямые маршруты и ручную диагностику.
- **Кольца и конфликты:** кольцо после перезаписи — апстримная ошибка `circular outbound dependency` с тегами хопов `<цепочка>#<i>`; узел или группа в двух цепочках, на двух позициях ≥ 1 одной цепочки или повтор тега — ошибка ядра «`<тег>` is needed on chain … and on chain …». Общий вход двух цепочек (`[A, B]` и `[A, C]`) — не конфликт. Генератор: для верхней позиции — копия группы без узлов, стоящих ниже; узел или группа в двух цепочках — копии под своими тегами (у WireGuard — разные ключи).
- **Списки исходящих:** появляются хопы типа `chain-hop` с тегами `<цепочка>#<i>`; в пользовательском конфиге тип запрещён, UI скрывает их по типу.
- **Ручки:** `GetChainCloneConfig` и `GetChains` удалены; новые `GetEffectiveConfig`, `GetOutboundConfig(tag)` и `GetChainStatus(tag)`. В позиции статуса цепочки нет полей звеньев (`clone`, `clonesCreated`, `clonesEvicted`, `liveClones`); `SetChainPositionEnabled` больше не отдаёт `warmupError`, в `libbox` возвращает только ошибку.

- 🔧 **Цепочка — перезапись `detour` вместо копий узлов ([SPEC 165](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/073-CHAIN/HISTORY.md#task-165), [ALGORITHM](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/073-CHAIN/ALGORITHM.md), [FEATURE 015](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/015-CHAIN/FEATURE.md), [LxBox#233](https://github.com/Leadaxe/LxBox/issues/233)).** Раньше цепочка на позиции ≥ 1 создавала копию выбранного узла с `detour` через позицию ниже, а оригинал жил дальше на своём пути. У WireGuard это ломало цепочку: группа на позиции проверяла оригиналы, их сессия держалась живой, копия с тем же ключом не проходила handshake, а группа оставалась зелёной. Теперь при загрузке каждому узлу, до которого цепочка доходит на позиции ≥ 1 (включая всех членов групп любой вложенности), ставится `detour` на внутренний хоп позиции ниже. У узла один экземпляр и один путь, группа на позиции меряет путь цепочки. Механизм звеньев (создание на лету, вытеснение по `idle_timeout`, прогрев позиций), своя MTU-логика цепочки и подмена узла звеном в точках дозвона групп удалены. Стенд критерия 1 — живой WireGuard на позиции 1 за группой на входе, как в LxBox#233.
- 🔧 **`lx.detour`: фильтры `strip` и выравнивание MTU — для любого узла с `detour` ([SPEC 165](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/073-CHAIN/HISTORY.md#task-165) §2.1, §2.3, [lx-chain](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lx-chain.ru.md)).** На рукопожатии без настоящего сокета ядра включённые фильтры не дают узлу применить механизм, который там не работает: разрез ClientHello (`tls.fragment`, в туннеле стоил 0,5–1,5 с на рукопожатие; явный `record_fragment` узла остаётся), `tls.spoof`, kTLS и движок `apple` (заменяется на `go`). В лог — строка на каждое снятое. Решение `sniff_guard` сильнее фильтра. Стенд `lx-test/chain`: trojan поверх TLS с фрагментацией на позиции 1 за shadowsocks — 300 мс пауз с `"detour": false`, ни одной по умолчанию.
- 🆕 **`GetEffectiveConfig` и `GetOutboundConfig(tag)` ([SPEC 165](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/073-CHAIN/HISTORY.md#task-165) §2.2).** Рядом с `GetRunningConfig` (конфиг как написан) — итоговый конфиг после перезаписей и конфиг одного узла: `original`, `effective` и список `changes` с полем, старым и новым значением и источником (`chain`, `chain_rewrite`, `lx.detour`, `mtu_align`). Принимает теги исходящих, endpoint'ов, хопов и групп. Поля сокета, которые апстрим под `detour` не применяет, видны в `changes` с `by.type: lx.detour`.
- 🔄 **Синк `upstream/stable` до `060f54a9a` ([SPEC 166](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166)).** 64 коммита апстрима: атомарный выбор urltest и запись истории пачкой в конце прогона, проверка ссылок и порядок старта endpoint'ов при создании box, детур-бинд WireGuard, ECH, FakeIP, OOM killer, DNS, ограничение рукопожатий SOCKS/HTTP/ShadowTLS v3/httpupgrade/websocket, бамп cronet-go. Апстрим закрыл наши хотфиксы — взята его форма, наши копии сняты: [157](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.md) (замок записи DNS), [045](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.md) (vless/trojan без TLS), гонка выбора [139](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/139-CONNECTION_TEST/SPEC.md), [161](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) целиком (рукопожатия теперь ограничивает апстрим; стражи проходят на его механизме), [130](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC/SPEC.md) (апстрим удалил наблюдатель реестра в sing-tun), FakeIP-половина [147](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/147-CACHEFILE_RELEASE_TAKEOVER/SPEC.md) (перехват `cache.db` остаётся). [SPEC 148](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/148-OOM_KILLER_RUNTIME_MEMORY/SPEC.md): после мержа режим `runtime_limit` молча перестал бы сбрасывать память второй раз — исправлено, есть тест. Изменения поведения, принятые от апстрима:
  - `least_test`: ошибка дозвона по таймауту, закрытию или отмене больше не стирает историю узла; штраф, запасной дозвон и перенос выбора [SPEC 054](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-054) работают как раньше;
  - апстрим сам переизбирает узел группы сразу после ошибки дозвона. Через группу у нас идёт каждое соединение, поэтому переизбор отгорожен: на мёртвом пути выбор переносит SPEC 054 через доказавший жизнь запасной узел, без обрыва соединений; у `round_robin` одного выбора нет, переизбор там ничего не делает; проба соединения ([SPEC 139](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/139-CONNECTION_TEST/SPEC.md)) группы своей цепочки не трогает. Стражи идут через настоящий дозвон группы и роутер и без гейтов красные;
  - прогон пишет историю в конце пачки: замена мёртвого слота `round_robin` во время прогона видит узел, упавший в той же пачке, живым до конца пачки — дыру закрывает раскладка в конце прогона;
  - группа переключается и на узел без истории; подписчики истории получают одно уведомление на пачку, а не на каждую пробу.

  NanoPi (aarch64, FriendlyWrt): WireGuard, WireGuard через `detour` и AWG2 под urltest-группой, DNS через туннель, гашение и подъём сервера; `round_robin` над теми же узлами; TUN-inbound на system-стеке; TUN с `auto_route` + `auto_redirect` и чистое снятие правил при выходе. Android и Windows без IPv6 не гонялись.
- 🧰 **`impair` ([SPEC 164](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/164-IMPAIR_OUTBOUND/SPEC.md)).** Запись датаграммы в носитель больше не выделяет память (было 16 Б на датаграмму); бенчмарки собираются под Windows (`getrusage` только на unix); под `detour` `impair` сам применяет `connect_timeout`, перезапись цепочки его сохраняет.

#### v1.14.4-lx.37-rc.1

Пререлиз после `v1.14.4-lx.36`. База та же — sing-box `v1.14.4` + 82 коммита `upstream/stable` (`f0fbf236f`, 2026-11-23). Go `go1.26.10`, `go.mod`, `go.sum` и cronet-go (`7a29333436ca`) без изменений с lx.36. Сабмодули: `wireguard-go` — `d624878` (SPEC 160 §4, строка в логе на подключение сокета), `sing-tun`, `gvisor`, `utls` — как в lx.36.

**Дрейф апстрима сознательно отложен.** `upstream/stable` ушёл на 64 коммита вперёд (до `060f54a9a`, 2026-11-25; нового тега нет, по-прежнему `v1.14.4`). Это пререлиз фичевой линии, и синк идёт отдельной задачей сразу после него: мерж двигает пины `wireguard-go` (`afd160a056dc`) и `sing-tun` (`725b9b9a17ff`), а значит и наши форк-сабмодули, и требует своего прогона на устройстве. Вместе с мержем отложены и расхождения версий со stable: cronet-go `72c4e6f77628`, `quic-go` `sing-box-mod.15`, `sing`, `sing-mux`, `sing-quic`, `sing-openvpn`, `sing-shadowtls`, `sing-snell`, `sing-vmess`, `sing-cloudflared`, `bbolt`, `netlink`, `tfo-go` v2.3.3. Наши собственные отличия `go.mod` (директива `go 1.26.0`, свежие `golang.org/x/*`, grpc v1.83.2, go-jose v4.1.4) — прежние, с пометкой `lx:`.

- ✨ **Тестовый outbound `impair` ([FEATURE 020](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/020-IMPAIR/FEATURE.md), [SPEC 164](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/164-IMPAIR_OUTBOUND/SPEC.md), [issue #86](https://github.com/Leadaxe/sing-box-lx/issues/86)).** Соединяется как `direct` или через `detour` и ухудшает соединения через него в обе стороны: узкое место с очередью, задержка и разброс, потери сериями, скачки скорости, остановки, обрывы. Параметры линии — один объект `link_params`, одинаковый у outbound'а, в подлинии, в записи расписания, в `impair set` и в профиле; плоские ключи линии у outbound'а — ошибка загрузки. `profile` в `link_params` — шаблон (встроенные `dsl` / `lte-walk` / `wifi-lossy` и свои в корневом `lx.impair_profiles`), остальные ключи его подстраивают. `sublinks` — вторая ступень для части соединений по `match` (домен, суффикс, `ip_cidr`, порт, сеть, `every`, `share`); `schedule` меняет линию и подлинии, `schedule_repeat` повторяет его кругом; `reset` — только в записи расписания, `impair set` и подлинии; выключение — `false`. `seed` для повторяемости. Нужен для проверки балансировки, failover и цепочек под плохой линией без root и netem. Тег `with_lx_impair` входит в `LX_TAGS` и AAR (около 150 КБ): `impair` есть в релизных бинарях и ничего не делает, пока его нет в конфиге. Документация — [lx-impair](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lx-impair.ru.md). Управление на лету: `sing-box api impair set|schedule [--repeat]|status` (gRPC `SetImpair`, `ScheduleImpair`, `GetImpairStatus` в `StartedService`) — менять линию и подлинии, запускать новый сценарий (от вызова или от первого трафика, один раз или кругом) и читать состояние без перезапуска ядра. Цена мержа: вставки `// lx:begin impair` в `include/registry.go` и `cmd/internal/build_libbox/main.go`.
- 🐛 **`tls.fragment`: рукопожатие с сервером, который не подтверждает данные, укладывается в таймаут ([SPEC 163](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.md), [issue #85](https://github.com/Leadaxe/sing-box-lx/issues/85)).** Баг апстрима. Перед каждым следующим куском ClientHello ядро ждёт подтверждения предыдущего и слушало при этом только контекст TLS-конфига, живущий до закрытия box. Когда таймаут рукопожатия закрывал соединение, закрытие ждало этот цикл, и замер узла висел до закрытия box или ~15 мин ретрансмитов. Теперь закрытие соединения сначала обрывает ожидание, а всё ожидание первой записи ограничено 10 с; после этого оставшиеся куски уходят без ожидания. Ключа конфига нет. Тест на darwin: рукопожатие с дедлайном 1 с возвращается за ~1 с, без правки не возвращалось. Linux на стенде не проверен. Цена мержа: поле и строка вызова в `common/tlsfragment/conn.go`.
- 🐛 **`round_robin` восстанавливается по отказу соединения, не дожидаясь плановой проверки ([SPEC 138](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-138), [ALGORITHM](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/ALGORITHM_BALANCER.md), [issue #76](https://github.com/Leadaxe/sing-box-lx/issues/76), [LxBox#191](https://github.com/Leadaxe/LxBox/issues/191)).** Раньше группа узнавала о смерти узла пула только на проверке раз в `interval`: с `interval` 10 мин убитый узел до 10 минут получал свою долю соединений. Теперь:
  - соединение, не открывшееся через узел, один раз повторяется через другой слот пула, и клиент запрос не теряет; убитый узел вычёркивается по сравнению своей пробы с пробой живого соседа, и его слот сразу занимает живой узел из запаса;
  - узел, который принимает соединения и молчит, обходится с 5-й секунды и вычёркивается примерно за 41 с;
  - прогон держит наготове запас — `pool + max(ceil(pool/2), 1)` живых ([SPEC 019](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-019)): узлы запаса трафик не несут и первыми встают на место вычеркнутых;
  - сайт, закрытый для одного узла, уходит на другой узел пула, остальной трафик остаётся на своих узлах по sticky-привязке;
  - узел, который рвёт соединения чаще остальных или вычеркнут дважды за интервал прогона, уходит в карантин до планового прогона;
  - обрыв своей сети ложных выводов не даёт: проверки без ответа живого узла никого не вычёркивают, прогон без ответа пул не меняет (ручной тест показывает неответившие узлы ошибкой, а их слоты остаются за ними до проверки с контролем); после пробуждения и смены сети группа 15 с ничего не трогает;
  - батарею бережёт пауза между раундами проверок: 15 с, после полного круга без ответа — 30, 60, 120 с, первый ответ возвращает 15 с; пробы самовосстановления всех групп идут через общую очередь — не больше 16 в полёте на ядро.

  Живой, но очень медленный узел, который примерно в половине проб не отвечает за 15 с, тоже вычёркивается — принятое ограничение. Ключей конфига нет. Стенд 10 на NanoPi (loopback, пул 3): убитый узел вычеркнут за 0,92 с, зависший — за 41,3 с, у клиента 0 потерь; обрыв сети на 8 с — ни вычёркиваний, ни сдвигов, ни счёта. Через `impair`: обрыв на всех узлах до 5 мин — пул тот же, паузы 30 → 60 → 120 с. Процессор и память — на уровне предыдущей сборки ([замеры](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-138-implementation-report)). Полевой проверки не было. Цена мержа: вставки `// lx: SPEC 138` в `protocol/group/urltest.go`, `adapter/inbound.go`, `route/route.go`, `route/conn.go`, `common/trafficcontrol/tracker.go`, `common/urltest/urltest.go`, `daemon/started_service.go`, `daemon/started_service.proto`.
- 🐛 **`least_test` и `failover`: отказ в подключении через прокси-узел — «путь мёртв» ([SPEC 054](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-054)).** Когда процесс сервера остановлен, а машина жива, подключение к узлу получает отказ. Раньше группа считала это ответом сайта: узел не получал штрафа, и выбор оставался на нём до следующего теста. Теперь у прокси-узла (VLESS, Trojan, Shadowsocks и другие) такой отказ — «путь мёртв»: узел получает штраф, а соединение один раз уходит через запасной узел. У `direct` и туннелей (WireGuard, AWG, Tailscale) отказ по-прежнему считается ответом сайта. Пауза после планового прогона (SPEC 125) теперь считается по монотонным часам: перевод системных часов её не сдвигает.
- 🐛 **socks, httpupgrade и shadowtls v3: рукопожатие с молчащим сервером ограничено 15 с ([SPEC 161](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md)).** Сервер узла, который принял TCP и замолчал, держал открытие соединения сколько угодно, и уход клиента его не отменял; для HTTP CONNECT это исправлено в lx.36. Теперь рукопожатие SOCKS, upgrade у VLESS/VMess/Trojan поверх `httpupgrade` и TLS-рукопожатие ShadowTLS v3 без uTLS обрываются через 15 с или когда клиент уходит. Предел действует только на рукопожатие: `detour`, `connect_timeout` и уже открытые соединения он не трогает. Ключа конфига нет. Проверено тестами на loopback-серверах (сервер остановлен `kill -STOP`); цена мержа — помеченные места в `protocol/socks/outbound.go`, `transport/v2rayhttpupgrade/client.go`, `protocol/shadowtls/outbound.go`.
- 🆕 **`sing-box api group pool <tag>` и новые поля `GetPool` ([SPEC 138](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#статус-и-логи), «Статус и логи»).** Команда (сборка с `with_lx_command`) печатает пул `round_robin`: сдвинутые ключи, проблемы в адресе, заморозку и таблицу слотов с задержкой, состоянием `live`/`dead`/`quarantined`, числом соединений и подтверждённых отказов. В `GetPool` по слоту добавлены `quarantined`, `connections`, `confirmedFailures`, по группе — `shiftedKeys`, `markedKeys`, `frozen`, `frozenSeconds`; в libbox — `GetPoolState`, `GetPool` отдаёт слоты с новыми полями. Старые клиенты видят прежние поля.
- 🐛 **Список соединений показывает узел `round_robin`, через который соединение реально пошло ([SPEC 138](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#статус-и-логи), «Статус и логи»).** Запись в списке создаётся до выбора узла, поэтому у `round_robin` в ней стоял узел предыдущего соединения группы. Теперь в записи узел, который группа выбрала, а после повтора — узел повтора; у вложенных групп — выбор каждой. Демон, узнав узел, ещё раз шлёт событие «новое соединение» с трафиком за тик.
- 🧰 **`lx.wg.connected_socket`: подключение и отключение сокета видно в debug-логе ([SPEC 160](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/160-WG_DIRECT_SEND_COST/SPEC.md) §4).** Раньше по логу нельзя было понять, подключён ли сокет туннеля вообще; при разборе WARP на роутере это пришлось выяснять перехватом трафика. Теперь эндпоинт пишет строку `connected socket: …` на каждое подключение, отключение (с причиной: сброс пути, ошибка отправки или чтения, второй адрес назначения) и неудачную попытку подключиться, а также когда режим не включился из-за порта. Только при включённом ключе. Форк `wireguard-go`: `SetConnectedSocketLog` в `conn/lx_connect_linux.go`, тест `TestConnectedSocketLog`; ядро — одна функция в `transport/wireguard/tuning_lx.go`.
- 🔧 **MASQUE: приём по HTTP/3 пачками ([SPEC 021](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md)).** Сокет MASQUE не отдаётся quic-go, чтобы внешняя датаграмма оставалась фрагментируемой, и каждый пакет туннеля стоил системного вызова, пробуждения и отдельного TCP-сегмента. Теперь сокет читается через `recvmmsg` (при идущем трафике — с паузой 2 мс между вызовами, чтобы пачка набралась), насос туннеля отдаёт стеку сразу всё, что уже пришло по CONNECT-IP, а стек склеивает пачку через GRO gVisor (только для MASQUE). На отправке убрана копия заголовка на каждый пакет. NanoPi, WARP h3, скачивание на полной скорости: 265 → 153–169 мс процессора на МБ; отдача без изменений. WireGuard и путь h2 не затронуты.
- 🐛 **`selector`: одновременные переключения на один и тот же узел срабатывают один раз ([SPEC 007](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.md)).** От снятого охранника селектора осталось разбиение апстримного атомарного `Swap` на чтение и запись: несколько одновременных переключений на один узел проходили проверку все и повторяли переключение — запись в кеш-файл, обрыв соединений, сброс достижимости (SPEC 020), запись в историю. Вернулась апстримная строка; сброс достижимости — одна помеченная строка после неё и срабатывает на каждое настоящее переключение один раз. Гонки переключений на разные узлы — как в апстриме.
- 🐛 **`least_test` с селектором в составе: неудачный дозвон стирает историю узла-листа ([SPEC 140](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-140)).** Апстрим при ошибке дозвона стирает историю последнего звена цепочки. Наш роутер обрезает цепочку на группе, поэтому стиралась история тега группы и её члена, а история листа за селектором, которую группа читает через `RealTag`, оставалась — и группа выбирала мёртвый лист до следующего прогона. Теперь стирается и история листа, как в апстриме.
- 🐛 **`round_robin`: пачка проб без ответа возвращает только то, что стёрли её собственные пробы ([SPEC 019](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-019)).** История задержек одна на ядро. Пачка без ответа восстанавливала историю, снятую до неё, и заодно возвращала то, что за это время стёрла своими неудачными пробами соседняя группа `least_test` с теми же узлами, — та снова выбирала мёртвый узел. Ручной тест помечает непроверенными только те узлы пула, историю которых стёрли его собственные пробы.

#### v1.14.4-lx.36

Стабильный релиз линии rc.1: всё из секции `v1.14.4-lx.36-rc.1` ниже плюс правки после неё. База та же — sing-box `v1.14.4` + 82 коммита `upstream/stable` (`f0fbf236f`, 2026-11-23), дрейф 0; Go `go1.26.10`, `go.mod` и cronet-go без изменений с rc.1. Сабмодули: `wireguard-go` — `dc21fea` (SPEC 101 часть 2), `sing-tun`, `gvisor`, `utls` — как в rc.1.

- 🐛 **AmneziaWG: пачка перед рукопожатием больше не попадает в UDP GSO с сегментом 1–3 байта ([SPEC 101](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/101-WG_HANDSHAKE_GSO_RETRY_LOG_NOISE/SPEC.md) часть 2, [issue #82](https://github.com/Leadaxe/sing-box-lx/issues/82)).** Декои, `i1..i5`, junk `Jc` и сама инициация уходили в bind одним вызовом и склеивались в GSO-сообщение с длиной junk как размером сегмента; карта с аппаратной сегментацией UDP без нижней границы в драйвере (`stmmac` на RK3568) переставала передавать до сброса watchdog'ом. Теперь пачка уходит по одной датаграмме на вызов; провод и data-путь прежние. Проверено на NanoPi: девять прогонов с правкой без зависаний, оба прогона прежнего ядра с junk — с зависанием.
- 🐛 **WireGuard endpoint: гонки подменяемых полей устройства с дозвонами ([issue #75](https://github.com/Leadaxe/sing-box-lx/issues/75), соавтор — dqzaexxpess).** `Teardown`, `Rebuild` и `Close` меняли `tunDevice`, `device`, `allowedIPs` и обёртку возвратного пути, пока дозвоны, поиск маршрута и `BindUpdate` читали их без общего замка: возможное разыменование nil и потерянный `AttachReturn` (3 прогона из 200 и без `-race`). Теперь поля читаются и пишутся через `deviceAccess` (`endpoint_snapshot_lx.go`), замок держится только на загрузку или запись, не через вызов на устройстве. TCP-дозвон стека устройства идёт через `dialTCPLx` и умирает вместе с устройством, так что `Close` не ждёт запоздавший connect (до 15 с на Android). Тесты `TestCloseRace_*` и `device_stack_close_lx_test.go` под `-race`. Пункт 3 issue (backoff `Send` в апстримном `ClientBind`) не взят — нет случая из практики.
- 🐛 **HTTP outbound: молчащий прокси больше не удерживает горутины и сокеты ([SPEC 161](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md), [issue #74](https://github.com/Leadaxe/sing-box-lx/issues/74), [PR #73](https://github.com/Leadaxe/sing-box-lx/pull/73), автор — Alex01d).** Подробности — ниже.
- 🆕 **`lxd update`: режим малого места ([SPEC 129](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/129-LXD_UPDATE/SPEC.md) §2.7, [issue #79](https://github.com/Leadaxe/sing-box-lx/issues/79)).** Когда проверка места не проходит или задан `--low-space`, обновление готовится в `os.TempDir()`: новый бинарь и gzip-копия старого в памяти, подготовленный бинарь запускается через `exec`, служба останавливается, старый бинарь удаляется, новый пишется, служба стартует. Неудачная запись, служба без здоровья или незапущенное ядро — откат из копии; если не удался и он — выход с кодом 3, копии остаются, команда ручного восстановления в логе. Юниты на фейковом хосте; живой прогон на роутере не делался.
- 🧰 **Релиз снова несёт `.upx.tar.gz`.** `ubuntu-latest` стал 26.04 без пакета `qemu-user-static`; необязательный шаг UPX падал, и релизы lx.30–lx.35 вышли без UPX-копий. Шаг ставит `qemu-user`, если `-static` нет.

Подробно о правке HTTP CONNECT:

- 🐛 **HTTP outbound: молчащий прокси больше не удерживает горутины и сокеты ([SPEC 161](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md), [issue #74](https://github.com/Leadaxe/sing-box-lx/issues/74), [PR #73](https://github.com/Leadaxe/sing-box-lx/pull/73), автор — Alex01d).** Если прокси принимал TCP и CONNECT, но не отвечал, дозвон ждал ответа без предела: роутер дозванивается без дедлайна, а HTTP-клиент из `sing` прерывается только по отмене контекста, и закрытие клиентского соединения до него не доходило. Стенд на lx.33: 768 попыток → 780 горутин и 1546 fd, после восстановления прокси они не освобождались. Теперь обмен CONNECT после нижележащего дозвона ограничен 15 с (`constant.TCPTimeout`): по истечении сокет закрывается, дозвон возвращает `CONNECT handshake timeout` (`os.ErrDeadlineExceeded`). При успехе сторож снимается, байты туннеля, пришедшие вместе с ответом, сохраняются. Дедлайн в контекст нижележащего дозвона не ставится, поэтому сессии `detour` и `connect_timeout` не меняются; отмена и более ранний дедлайн вызывающего и ответ прокси 503 возвращают свои ошибки. Ключа конфига нет. Тесты на настоящих сокетах под `-race`, включая ответ прокси в момент истечения; стенд со Squid 6.12 и приостановленным ACL-помощником: 24 зависших CONNECT и 10 → 58 fd на lx.33, 0 и 10 → 10 с правкой. Цена мержа: два помеченных места в `protocol/http/outbound.go`.

#### v1.14.4-lx.36-rc.1

Пререлиз после `v1.14.4-lx.35`. База — sing-box `v1.14.4` + 82 коммита `upstream/stable` (`f0fbf236f`, 2026-11-23, апстримного тега нет), дрейф 0; `go.mod` — по апстриму этой точки, Go `go1.26.10`. Сабмодули: `wireguard-go` — `012c2e9` (SPEC 158, SPEC 160), `sing-tun` — `ce427b7` (апстримный пин `294efeca1ba7`, самолечение acceptLoop сохранено), `gvisor` и `utls` без изменений. cronet-go — `7a29333436ca`, зеркало musl-тулчейна пересобрано под него.

- 🔧 **WireGuard / AmneziaWG: пакет в очереди держит буфер по своему размеру, а не 64 КБ ([SPEC 158](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.md), [wireguard-go-awg2-lx#5](https://github.com/Leadaxe/wireguard-go-awg2-lx/pull/5), [#6](https://github.com/Leadaxe/wireguard-go-awg2-lx/pull/6)).** Апстримный `wireguard-go` читает датаграмму и пакет из TUN в буфер `MaxMessageSize`, и буфер едет с пакетом через очередь шифрования или расшифровки и очередь пира: 1,4-КБ пакет в очереди держит 64 КБ, тысяча пакетов — 64 МБ в каждом направлении. Видно там, где канал быстрее процессора; отчёт KeenProxy — около 300 МБ на Keenetic при 300–400 Мбит/с.
  - Отправка: буфер чтения из TUN берётся по MTU (раскладка пути инъекции), данные не копируются. Пакет, прочитанный под меньший `s4`, переносится в больший буфер (раньше инъецированный пакет в этой ситуации отбрасывался). TUN, вернувший больше своего MTU, стоит одного пакета и возвращает устройство к буферам по 64 КБ.
  - Приём: транспортное сообщение до 2048 байт копируется в 2-КБ буфер при чтении, слот остаётся у приёмной рутины. Копию выбрали по замеру на Cortex-A55: от −3,7 до +0,9 % к базе на пакет (слот остаётся в кэше); расшифровка сразу в малый буфер давала +1,4…+4,5 %, вариант с бюджетом слотов держал 12 МБ вместо 4.
  - Полный буфер остаётся у TUN с пачками и `GRODevice`, у сообщений больше 2 КБ, на Windows и iOS (слоты там и так малы), у рукопожатий. Обёртка устройства в ядре сообщает форку о склейке на возвратном пути L3 (`MergesWrites`, новый `transport/wireguard/port_merge_lx.go`): **на Linux с GSO на TUN-входе приём всего endpoint'а остаётся в слотах, как раньше** — возвратный путь прикрепляется при первом потоке из TUN.
  - На Android предел очереди — 4096 малых буферов (8 МБ) вместо 4096 слотов (256 МБ); на устройстве не проверено.
  - NanoPi (4×A55): очередь в ~1000 пакетов — 66 → 4 МБ на приёме (на сокетах 117–130 → 4 МБ) и 64 → 2 МБ на отправке; между двумя экземплярами ядра пик RSS 137 → 92 МБ у клиента и 150 → 117 у сервера при тех же 97–128 Мбит/с; живой прогон релиз-кандидата — 10 циклов старт/стоп, SOCKS и TUN с прямой пересылкой, скорость на TUN-пути прежняя. Постоянные буферы приёмных рутин (16,4 МБ на endpoint без `detour`) эта часть не трогает — их число задаёт новый ключ `lx.wg.buffers.read_datagram_count`, см. ниже.
- ⚠️ **Ключи усыпления WG/AWG переехали в блок `lx.wg.idle` — старые имена дают ошибку загрузки ([SPEC 098](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.md)).** В `lx.wg` появились ключи, которые работают в любой сборке, поэтому правило стало одним: блок `idle` требует `with_lx_idle_suspend` (мобильные сборки), остальное в `lx.wg` работает везде. Смысл, значения по умолчанию и взаимные условия ключей не менялись.

  | Было | Стало |
  |---|---|
  | `lx.wg.idle_suspend` | `lx.wg.idle.suspend` |
  | `lx.wg.idle_suspend_reachable` | `lx.wg.idle.suspend_reachable` |
  | `lx.wg.idle_teardown` | `lx.wg.idle.teardown` |
  | `lx.wg.lazy_build` | `lx.wg.idle.lazy_build` |
  | `lx.wg.build_max` | `lx.wg.idle.build_max` |
  | `lx.wg.build_overflow` | `lx.wg.idle.build_overflow` |

  - Конфиг со старым ключом не загружается; ошибка называет новый: `lx.wg.idle_suspend is moved to lx.wg.idle.suspend`. Периода, когда действуют оба написания, нет.
  - Сборка без `with_lx_idle_suspend` отказывается только от действующего ключа блока `idle` (`lx.wg.idle.* is set but this build lacks idle-suspend support; …`); `lx.wg.buffers` и `lx.wg.connected_socket` в ней стартуют.
  - Генератор LxBox должен перейти на новые имена одним шагом с пином ядра.
- 🔧 **WireGuard / AmneziaWG без `detour`: отправка и приём дешевле на 8–13 % процессора, без настроек ([SPEC 160](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/160-WG_DIRECT_SEND_COST/SPEC.md), [wireguard-go-awg2-lx#7](https://github.com/Leadaxe/wireguard-go-awg2-lx/pull/7)).** Отдача такого туннеля была примерно на 22 % медленнее и на 29 % дороже по процессору на байт, чем того же туннеля через `detour` → `direct`. Главная причина: слой сокета после каждой отправки и каждого чтения обнулял все 128 заготовленных сообщений, хотя стек туннеля отдаёт по одному пакету, — около 7 % процессора узла. Теперь уборка идёт до первого нетронутого сообщения.
  - NanoPi (4×A55), два экземпляра ядра через loopback, готовая сборка против прежней: скачивание 103,1 → 118,9 Мбит/с, отдача 127,0 → 140,0; процессор клиента на байт −13 % и −8 %.
  - Заодно исправлен повтор отправки после отказа системы в UDP GSO ([issue #81](https://github.com/Leadaxe/sing-box-lx/issues/81)): первая датаграмма уходила с хвостом из склеенных сегментов и отбрасывалась на той стороне. Случалось один раз на сокет, на сетевой карте без аппаратного подсчёта контрольных сумм, когда за вызов уходит больше одной датаграммы (рукопожатие AmneziaWG).
  - Действует на всех платформах, где туннель без `detour` идёт через этот слой. На настоящей сетевой карте не измерено.
- 🆕 **`lx.wg.buffers` — число буферов приёма и выключатель буфера отправки по MTU ([SPEC 158](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.md) §9).** Любая сборка, действует на туннели без `detour`.
  - `read_datagram_count` (целое 1–128, по умолчанию 128, как в апстриме): сколько датаграмм туннель читает из сокета за раз. На каждую он держит буфер 64 КБ в каждой из двух приёмных рутин, пока жив: 16,4 МБ на туннель при 128, около 1 МБ при 8. Слабым машинам — `8`. Linux и Android; на macOS и Windows ключ принимается и ничего не меняет.
  - При значении меньше 128 сокет создаётся без склейки ядра на приём (UDP GRO): склеенную датаграмму можно разобрать только в полный набор буферов. Склейка на отправку (UDP GSO) остаётся.
  - NanoPi, готовая сборка, значение 8 против значения по умолчанию: скорость в пределах разброса (скачивание 124,1 против 118,9 Мбит/с, отдача 142,3 против 140,0), слоты приёма в куче клиента 12–15 → около 1 МБ, пик RSS клиента на скачивании 73,6 → 62,3 МБ. Значение по умолчанию не менялось: на loopback и на 100–150 Мбит/с пачки и GRO ничего не дают, на настоящей карте и быстром канале могут.
  - `send_by_mtu` (bool, по умолчанию `true`): `false` возвращает буферы чтения из стека туннеля к 64 КБ, как до этого релиза, — чтобы исключить буферы по MTU из подозреваемых при разборе проблемы. На плате `false` стоит 32–49 МБ пика RSS при той же скорости.
  - Много туннелей (NanoPi, 100 простаивающих туннелей без `detour`): куча Go 1740 МБ по умолчанию, 138 МБ при `8`, 58 при `2`, 44 при `1`; физически занято 94 МБ против 74–77. Куча входит в лимиты памяти, должна помещаться в 32-битное адресное пространство и сдвигает порог сборки мусора (при 1,74 ГБ — на 3,5 ГБ), поэтому для десятков и сотен туннелей рекомендация — `1` или `2`. Живая группа из сотни узлов на роутере не проверялась.
  - На Android действие `read_datagram_count` выведено из кода (16 → 1 МБ на неспящий туннель без `detour`), на устройстве не измерено.
- 🆕 **`lx.wg.connected_socket` — подключённый сокет туннеля, по умолчанию выключен ([SPEC 160](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/160-WG_DIRECT_SEND_COST/SPEC.md) §3).** Вторая причина дорогой отправки: сокет туннеля не подключён к адресу сервера, и система ищет маршрут на каждую датаграмму. Ключ (bool, любая сборка, Linux и Android) подключает сокет туннеля, у которого один пир, фиксированный адрес сервера и нет `listen_port`.
  - NanoPi, готовая сборка: отдача 140,0 → 146,4 Мбит/с, вместе с `read_datagram_count: 8` — 149,8 (+18 % к прежней сборке). На скачивании выигрыша нет.
  - Подключение — оптимизация, на которую ничто не опирается. При ошибке отправки, которая может быть из-за подключения, сокет отключается и пачка тут же уходит обычным путём. Ошибка ICMP на чтении не доходит до устройства и не останавливает приём. Когда рукопожатие остаётся без ответа или меняются маршруты, сокет отключается, три секунды слушает любой адрес и подключается заново со свежим исходным адресом.
  - Цена: подключённый сокет слышит только адрес сервера. Сервер, ответивший с нового адреса, будет услышан после ближайшего повтора рукопожатия, а не сразу.
  - Порт клиента для такого туннеля выбирает ядро, а не система: отключение сокета с системным портом отдало бы порт обратно.
  - Проверено на плате: перезапуск сервера под трафиком — трафик возвращается через 5 с, как и без ключа. Не проверено: телефон со сменой Wi-Fi ↔ LTE, настоящая сетевая карта. Поэтому по умолчанию выключен.
  - macOS не затронут: там сокет в этом режиме подключён и без ключа.
- 🐛 **Потоковый DNS через прокси: параллельные запросы и ответы портили общее соединение (SPEC 157, issue #77).** Полевой отчёт с роутера: DNS-сервер `tcp` через `urltest`-группу из узлов vless и shadowsocks + h2mux терял запросы пачками — 210 строк `dns: short read` за полтора часа, до 82 в одну секунду; сайт открывался с первого раза секунд за пять. Гонка одна, с обеих сторон туннеля: прокси-соединения VLESS и sing-mux (на клиенте ещё shadowsocks) отправляют заголовок протокола первым `Write` под голым `bool`, а пишут в них из многих горутин без замка. На клиенте это `queryMultiplexer.exchangeAsync`: заголовок запроса уходил дважды, сервер закрывал поток, запросы пропадали молча. На сервере (`hijack-dns`, `dns`-outbound, `resolved`) — ответы `HandleStreamDNSRequest`, каждый из своей горутины: заголовок ответа уходил дважды, клиент читал лишние `00 00` как длину 0 — это и есть `short read`. Теперь запись идёт под замком соединения с обеих сторон; чтение, пайплайнинг, `exchangeSingle` и проба reuse не меняются. Юниты на настоящих VLESS и h2mux: клиент — до правки падают 238–300 из 320 запросов, сервер — 34–45 из 50 соединений с `dns: short read`; после — 0. В поле: ядро только с клиентской половиной на роутере `short read` не убрало, так и найдена серверная; серверная действует на выходных узлах, там не проверялась.
- 🐛 **lxd: обновление набора правил, на который ссылается конфиг ([SPEC 159](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/159-LXD_RESOURCE_REPLACE/SPEC.md)).** `PUT /admin/resources/{имя}` для `.srs`/`.json`, на который ссылается активный или last-good конфиг, больше не отвечает 409, а заменяет файл: раньше обновлённый набор не доезжал до машины никогда (роутер владельца, демон lx.35, Deploy из лаунчера). До подмены набор загружается тем же путём, что в ядре (декодирование, `Upgrade`, сборка каждого правила), — негодный отвергается с 422 и на диск не попадает. Прежняя копия хранится рядом (`.prev-<имя>`), пока ядро не перечитало новую на ходу (ожидание до 10 с) или не стартовало с ней, и возвращается, если ядро набор не приняло или старт не удался — до отката на last-good. В ответе — `"replace": "confirmed"` или `"pending"`. Прочие файлы и `DELETE` занятого имени по-прежнему 409. Юниты с настоящим `LocalRuleSet` поверх нового апстримного кода перечитывания; живой прогон на отдельном демоне (macOS): `confirmed` за 0,11 с, отказ ядра на ходу → 422 и прежние байты, `pending` → подтверждение стартом, неудавшийся `apply` → прежние байты и откат на last-good. На Linux/OpenWrt и на роутере не проверено. Попутно исправлен дефект демона на Windows со времён SPEC 063: занятость ресурса искалась как `/resources/<имя>`, а конфиг с родными путями содержит `\\resources\\<имя>` — имя считалось свободным, отказ 409 не срабатывал; теперь разделители приводятся к `/`.
- 🔧 **Синк `upstream/stable` v1.14.4 + 82 (`f0fbf236f`, 11 коммитов от 2026-11-17…23).** Из апстрима: конфигурация ECH запрашивается через `domain_resolver` узла и теперь берётся из DNS и для QUIC; гонка между обновлением набора правил и сопоставлением; неограниченный рост ICMP-сокетов в `direct`; три исправления auto-redirect (DNS с link-local источников, ответы потоков TUN, трафик с метками других программ); жизненный цикл D-Bus-соединения с systemd-resolved; короткие буферы чтения в mux v2ray-plugin; вход Fortinet через SAML; сборка cronet-go под Go 1.27.4. Конфликты: `common/tls/ech.go` — опции запроса апстрима, обмен по-прежнему идёт в контексте без попытки sniff guard (SPEC 060); `go.sum` — без строк модулей, заменённых сабмодулями. Свой тест `TestLxSniffGuardECHExchangeHidesAttempt` получил контекст и резолвер, которые запрос теперь требует до обмена. Форк `sing-tun` слит с новым пином без конфликтов; дельта форка — прежние три файла.

#### v1.14.4-lx.35

Stable после `v1.14.4-lx.34`, без rc-линии. Одна тема: закрыт дрейф, отложенный в lx.34. База — sing-box `v1.14.4` + 71 коммит `upstream/stable` (`56bf27b23`, 2026-11-14, апстримного тега нет), дрейф 0; `go.mod` — по апстриму этой точки, Go `go1.26.10`. Сабмодули: `utls` — `5b1d579` (перенос на `metacubex/utls v1.9.0-alpha.1`), `sing-tun` — `5138715` (апстримный пин `78e734ea0994`), `wireguard-go` и `gvisor` без изменений. Поверх lx.34 своих изменений поведения нет, кроме перечисленных ниже следствий синка.

- 🔧 **Синк `upstream/stable` v1.14.4 + 71 (`56bf27b23`, 22 коммита от 2026-11-13/14).** Из апстрима: REALITY-клиент берёт время и корневой пул из конфигурации узла, запрос-прикрытие при несошедшейся проверке уходит до возврата ошибки и живёт в контексте рукопожатия, из ClientHello больше не вырезается X25519MLKEM768 (у нас так с SPEC 083) и снята недействующая подмена ALPN; ShadowTLS v2 — аутентификация клиента с X25519MLKEM768; из `random`-отпечатка uTLS убраны Edge 85 и iOS 14; SSH-outbound — таймаут рукопожатия; QUIC — размеры буферов сокетов, скрытых от quic-go; сниффер — ECH public name больше не перекрывает домен из DNS-отображения, снифферы не стирают обратное отображение, удалён неиспользуемый `override_destination` у действия `sniff`; обратное DNS-отображение учитывает адресные подсказки HTTPS-записей; auto-redirect — старые ядра Linux, чужие fwmark, работа без `nft_fib`/`nft_queue`, ENOBUFS на больших наборах правил; таблица соседей после переполнения netlink; интерфейс по умолчанию в контейнерах OpenVZ; правки документации. Зависимости: `metacubex/utls v1.9.0-alpha.1`, `quic-go mod.14`, `sing-quic`, `sing-shadowtls`, `sing-tun`, `netlink`, `nftables`. Конфликты мержа: `common/tls/reality_client.go`, `go.sum`.
- 🔧 **REALITY: версия клиента остаётся `26.3.27` ([SPEC 053](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.md)).** Апстрим поднял объявляемую версию до `1.8.2`; она по-прежнему ниже `minClientVer` Xray ≥ v26.7.11, поэтому наше значение сохранено. `reality.key_share` (SPEC 089), `fragment`/`record_fragment` в REALITY (SPEC 088), вердикт рукопожатия (SPEC 139) и освобождение состояния после него (SPEC 122) перенесены на новый код апстрима без изменения поведения.
- 🔧 **Форк `utls` перенесён на `metacubex/utls v1.9.0-alpha.1` ([SPEC 086](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/086-UTLS_FORK/HISTORY.md#task-086)).** Firefox 148 с общим X25519-ключом и Safari 26.3 теперь приходят из самого metacubex; поверх тега остались пять коммитов — пресет Chrome 155 с кодпоинтами ML-DSA (`chrome_155` включается явно, `chrome` = 133) и `UConn.ReleaseHandshakeState`. История metacubex между тегами пересобрана, поэтому ветка `lx` форка получила коммит с двумя родителями (старая линия и перенесённая) без форс-пуша; проверка дрейфа в ритуале теперь сравнивает деревья.
- 🐛 **AmneziaWG: QUIC-маскировка теряла transport parameters после бампа utls.** С `v1.9.0-alpha.1` вызов `SetTransportParameters` перезаписывает расширение в ClientHello, собранном из пресета; пустое значение, которое мы передавали ради запуска, стирало параметры Chrome/Firefox. Теперь передаются параметры самого расширения. Поймано тестами `TestQUICInitialBrowserFingerprint` и `TestQUICInitialCaptureParity`; в lx.34 ошибки нет — там прежний utls.
- 🧰 Известное: тесты закрытия сокета в `transport/wireguard` (`TestQuiesceForShutdown*`, `TestDevicePauseLeavesSocketOpen`) нестабильны на нагруженной машине — около трёх запусков из десяти, одинаково на чистых копиях lx.33 и lx.34; к синку отношения не имеют.

#### v1.14.4-lx.34

Stable после `v1.14.4-lx.33`, без rc-линии. База — sing-box `v1.14.4` + 49 коммитов `upstream/stable` (`b33a1a5c6`, 2026-11-10; мерж `7536c99e8`), `go.mod` — по апстриму этой точки, Go как в lx.33 (`go1.26.10`). Сабмодули: `sing-tun` — `3a0e66c` (апстримный пин `cb941cc824bf`, самолечение acceptLoop сохранено), `wireguard-go` — `3ed0471`, `gvisor` и `utls` без изменений. Известный дрейф: 22 коммита `upstream/stable` от 2026-11-13/14 (`56bf27b23`, апстримного тега нет) не взяты — в них бамп `metacubex/utls` до `v1.9.0-alpha.1` (перенос форка utls на новый тег) и правки REALITY-клиента; это отдельный синк с прогоном на устройстве.

- ⚠️ **Снят разрез ClientHello по умолчанию под `detour` — без ошибки загрузки ([SPEC 060](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md), [FEATURE 019](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/019-SNIFF_GUARD/FEATURE.md), [LxBox#215](https://github.com/Leadaxe/LxBox/issues/215)).** TLS-over-TCP узел через `detour` больше не режет ClientHello на записи сам: без блока `lx.sniff_guard` ядро ведёт себя как апстрим, разрез — только по узловым `fragment` / `record_fragment`. Конфиг без блока загружается, а TLS-узлы через релеи, которые перенаправляют соединение по SNI (Xray `sniffing.destOverride` без `routeOnly`), перестают подниматься. Минимальная замена: `"lx": {"sniff_guard": {"tls": {"method": "record_fragment"}}}` — релеи, кроме `ssh`/`socks`, стартуют с разрезом, прямой путь без него; все релеи сразу — плюс `"detour_type": {"ssh": "suspect", "socks": "suspect"}`. Блок режет только узлы с SNI ≠ `server`; прежний дефолт резал и узлы с собственным именем — для них `"nodes": {"sni_mismatch": false}`. Генераторы конфига (LxBox, singbox-launcher) добавляют блок вместе с бампом ядра. `detour` в группу с выбранным `direct` теперь прямой путь — случай LxBox#215 (DPI дропает разрезанный ClientHello) по умолчанию не режется.
- ⚠️ **`lx.quic_sniff_decoy` удалён — ошибка загрузки, замена `lx.sniff_guard.quic`.** Байт `0x00` перед QUIC Initial — метод `decoy_first_byte`: `"lx": {"sniff_guard": {"quic": {"method": "decoy_first_byte"}}}`. `send: always` ≈ стартовое `suspect`, `send: retry` ≈ стартовое `clean`; `mode`/`detour_type` → карта `detour_type`; `outbound_type` → `nodes.outbound_type` (общий для `tls` и `quic`). Ошибка — на любое значение ключа, включая `null`.
- 🆕 **`lx.sniff_guard` — единый блок защиты TLS и QUIC от перенаправления по SNI.**
  - Методы `tls`: `record_fragment` (разрез на записи, ноль по времени), `fragment` (TCP-сегменты, пауза `fragment_fallback_delay`), `delay` (одна запись двумя кусками с паузой, по умолчанию 300 мс); `quic`: `decoy_first_byte`, `delay` (второй Initial держится паузу).
  - Кого защищать — `nodes.sni_mismatch` (по умолчанию `true`: только узлы с SNI ≠ `server`, `false` — все узлы, которые умеют защиту), `nodes.outbound_type`; с какого состояния стартует путь — карта `detour_type` (`never|clean|suspect`, ключ `"*"`), секция может перекрыть её своей.
  - Метка пути (`direct` или тег ближайшего релея × протокол) учится по паре исходов на одном узле: упал без защиты и прошёл с ней → `suspect`, обратная пара → `clean`. Двигают метку только узлы с SNI ≠ `server`; узел с собственным именем (под защитой он только при `sni_mismatch: false`) получает личный отказ от защиты, метка не меняется. Проба на спуск и ожидающая пара — раз в 10 мин.
  - Смена сети сбрасывает `direct` и незашифрованные носители (`socks`, `http` без TLS); метки зашифрованных релеев её переживают, с `persist` — и перезапуск (бакет `experimental.cache_file`, отпечаток релея сверяется при загрузке). `override: true` — блок сильнее узловых ключей.
  - Швы: обёртка outbound'а (набор методов сверяется рефлексией, при расхождении узел без обёртки с warn), TLS-хук в std/uTLS/REALITY с решением на каждое рукопожатие, masque h2/h3 с порядком ног `auto`, trusttunnel h2/QUIC, XHTTP h2/h3, hysteria2/tuic (успех — когда соединение прожило 30 с), AmneziaWG (`ip: quic` или `i1`; решение на поколение сокета, метку не двигает).
  - Не защищаются: naive, `engine: apple|windows`, полный gRPC-транспорт, shadowtls v3 без uTLS; на прямом пути — shadowtls v2/v3 и узлы с `tcp_fast_open`.
  - Loopback-стенды против сниффера Xray (`lx-test/sniffguard/`): trojan+TLS, hysteria2, tuic, AmneziaWG через сниффящий релей и через middlebox на прямом пути — без блока не поднимаются, с каждым методом поднимаются, метки учатся по парам; `fragment` защищает и на прямом пути (апстрим выдерживает `fragment_fallback_delay`, когда ACK приходит быстрее 20 мс).
- 🐛 **XHTTP-узел в `chain` получал 400 от Xray ([FEATURE 015](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/015-CHAIN/FEATURE.md), [#65](https://github.com/Leadaxe/sing-box-lx/issues/65)).** Strip `xhttp.padding` (в наборе по умолчанию) ставил `x_padding_bytes: "1"` и удалял `x_padding_obfs_mode`. Сервер Xray проверяет длину паддинга по своему диапазону (100–1000 без настройки) и читает его из настроенного размещения, поэтому узел на позиции ≥ 1 не поднимался против сервера с дефолтным паддингом или с obfs-режимом. Теперь длина фиксируется на нижней границе диапазона узла (`100`, если диапазон не задан), размещение и obfs-режим не меняются; значение из одного числа и неразбираемое значение остаются как есть.
- 🐛 **Гонка на выборе узла urltest между дозвоном и переизбором ([SPEC 139](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/139-CONNECTION_TEST/SPEC.md), [#69](https://github.com/Leadaxe/sing-box-lx/issues/69)).** Штрафной путь читал `selectedOutboundTCP/UDP` без блокировки на каждом дозвоне (`pickForDialNode`), а `moveSelection` писал их под `g.access` мимо `selectedAccess`; поле — интерфейс, чтение могло быть рваным. Все чтения в `urltest_penalty_lx.go`, `urltest_failover_lx.go` и в `performSelectionUpdate` идут через `selectedLx()`, `moveSelection` пишет под `selectedAccess`. Регрессионный тест `TestSelectedOutboundConcurrentPickAndMove` под `-race`.
- 🐛 **Tailscale уходил на DERP до перезапуска после самолечения WG ([SPEC 041](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md), [#66](https://github.com/Leadaxe/sing-box-lx/issues/66), [#67](https://github.com/Leadaxe/sing-box-lx/pull/67)).** Пересоздание сокета по неотвеченным рукопожатиям было включено в форке `wireguard-go` для любого устройства и доставалось встроенному Tailscale. Его magicsock закрывает сокеты и не переоткрывает их, поэтому одно обращение к выключенному узлу tailnet через ~15 с отключало приём прямого UDP: все узлы, включая exit node, шли через DERP. Теперь механизм выключен, пока потребитель не вызвал `SetGiveUpRebind`; WG/AWG-endpoint вызывает его как раньше, поведение туннелей не меняется. Коммит сабмодуля `wireguard-go` — `eec0f4c`.
- 🐛 **Первое соединение после пробуждения ждало ~5 с при самолечении WG ([SPEC 041](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md), [#70](https://github.com/Leadaxe/sing-box-lx/issues/70)).** Приложение шлёт трафик сразу после пробуждения, инициация уходит в мёртвый сокет, следом приходит сигнал «устройство проснулось» и сокет пересоздаётся — но повторную инициацию глотал лимит `rekeyMinTimeout`, и туннель ждал таймер ретрансмита. Теперь пересоздание сокета снимает лимит с инициации, отправленной до него; досрочный триггер при этом шлёт одну инициацию, а не две подряд (вторую сервер отбрасывал как повтор). По юнит-тесту форка туннель поднимается за ~20 мс вместо 5,02 с; на устройстве не замерялось. Коммиты сабмодуля `7e80e35`, `3ed0471`.
- 🔧 **AWG 3.x: меньше работы на каждый пакет ([#70](https://github.com/Leadaxe/sing-box-lx/issues/70)).** В профилях с `header_protection_key` и S4 на каждый пакет в обе стороны создавался новый шифр ChaCha20 в куче (384 Б), а паддинг S4 заполнялся из `crypto/rand` — системный вызов на пакет на ядрах без vDSO `getrandom` (Android до 6.11). Шифр теперь живёт на стеке вызывающего, паддинг каждый воркер шифрования берёт из своего ChaCha8, засеянного из `crypto/rand`; nonce защиты заголовка остаётся непредсказуемым и неповторяющимся (тест на раздельные источники по воркерам). Формат пакетов не меняется, совместимость проверена автором против amneziawg-go 0.0.20250522. Микробенчмарк на Apple M: защита заголовка 162 нс и 1 аллокация → 147 нс и 0; паддинг 32 байта 176 нс → 15 нс. Коммиты сабмодуля `0beee41`, `34bcc31`.
- 🐛 **DNS-группа: отменённый запрос помечал здоровый сервер сбойным ([FEATURE 013](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/013-DNS_GROUP/FEATURE.md), [#68](https://github.com/Leadaxe/sing-box-lx/issues/68)).** Если вызывающий бросал запрос (соединение закрылось во время резолва), одиночный обмен и попытка в режиме выживания записывали серверу ошибку на `error_ttl`: медленный, но рабочий сервер терял статус текущего, группа могла уйти в режим выживания. Отмена вызывающим больше не пишет ошибку и не запускает веер; истёкший бюджет запроса по-прежнему считается отказом сервера. Веер эту проверку имел и раньше.
- 🔧 **Синк `upstream/stable` v1.14.4 + 49 (`b33a1a5c6`, 2026-11-10; мерж `7536c99e8`).** Из апстрима: OpenVPN (совместимость сертификатов Netscape, шифров и групп TLS, перезаключение ключей), AnyConnect (петли аутентификации) и OpenConnect (переподключение после разрыва сервером); Snell (усечение UDP, мёртвые и протекающие переиспользуемые сессии); мультиплекс VMess/VLESS при параллельных потоках; ShadowTLS (кадрирование записей), Shadowsocks UDP, SOCKS (конвейерные данные после запроса, UDP-релей принимал датаграммы чужих хостов), hysteria obfs; link-local IPv6 без зоны и link-local назначения в TUN, GSO-кадры длиннее пачки чтения TUN; перепривязка слушателей и Tailscale после пересоздания интерфейса и смены сети; auto-redirect (зависание после закрытия, ответы входящих потоков в tun); Cloudflare Tunnel (регион после failover, постоянный отказ); обратное DNS-отображение, порядок кешированных sniff-данных, утечки буферов на ошибках маршрутизации, гонка Read/Close в кешированных соединениях. Зависимости `sagernet/*` в `go.mod` подняты по апстриму. Форк `sing-tun` перенесён на апстримный пин `cb941cc824bf` (`3a0e66c`), самолечение acceptLoop сохранено. Конфликты мержа: `common/dialer/default.go` (апстримный блок зоны link-local перед стадией connect SPEC 139), `go.sum`.

#### v1.14.4-lx.33

Stable после `v1.14.4-lx.32`, без rc-линии. База, сабмодули, Go и `go.mod` — как в lx.32 (sing-box `v1.14.4` + 9 коммитов `upstream/stable`, `8eb4395a3`, дрейф 0). Одна тема: QUIC-обманка перестраивается после полевого случая 2026-11-06 (masque h3 через `socks` с UDP-over-TCP без сниффера на пути поднимался только с выключенным байтом). Решения владельца 2026-11-06/07.

- ⚠️ **`lx.quic_sniff_decoy` — только объект, байт по умолчанию на повторе ([SPEC 060](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) §3–4).** Форма `{mode, outbound_type, detour_type, send}`; строка (`"detour"`) и bool (`true`) из lx.30–lx.32 — ошибка загрузки `lx.quic_sniff_decoy must be an object: {mode, outbound_type, detour_type, send}`. `mode` (`off` дефолт / `direct` / `detour` / `all`) — на каких путях байт разрешён, как раньше. `outbound_type` (дефолт `["masque"]`; допустимы `masque`, `hysteria2`, `tuic`, `trusttunnel`, `vless`, `vmess`, `trojan`, `wireguard`) — какие узлы шлют байт; байт идёт только там, где узел открывает QUIC: masque h3, trusttunnel с `quic: true`, vless/vmess/trojan с xhttp по h3, wireguard перед QUIC-образной пачкой AmneziaWG. `detour_type` (дефолт `["vless"]`; любой тип, кроме групп) — через релеи каких типов; тип ближайшего релея читается при дозвоне по участнику, которого фактически выбрала группа (`adapter/carrier_lx.go`, запись из `DetourDialer` и `ResolveChainLeaf`). `send` (`retry` дефолт / `always`): первая попытка без байта, неудачная повторяется с байтом — сразу при быстрой ошибке не-таймауте, иначе на следующем дозвоне; память на outbound и путь `clean → armed → decoy`, неудача с байтом возвращает в `clean`. `always` — поведение lx.30–lx.32. На `wireguard` `send` не действует: байт на каждом рукопожатии, повторы идут по тому же сокету. hysteria2/tuic судят о неудаче косвенно (conn закрыт раньше 30 с после дозвона). Объект из одних дефолтов канонизируется в отсутствие ключа; env-переопределения нет.
  - Новые швы: `transport/trusttunnel/client_quic.go`, `transport/v2rayxhttp/http3.go`; masque — цикл попыток в `connectH3WithBudget` (в `auto` повтор с байтом до отката на h2); `common/lxdatagram/truncate.go` оборачивает conn hysteria2/tuic для оценки прошлого дозвона.
  - Что ретрай не ловит — SPEC 060 HISTORY §3.5: хендшейк, ушедший не туда без ошибки (tuic с `insecure`), молчащий релей (первый URL-тест падает, второй проходит), сниффинг TLS на h2.
  - Юниты `option/lx_test.go`, `common/lxdatagram/decoy_test.go`, `adapter/carrier_lx_test.go`, `transport/wireguard/handshake_burst_lx_test.go`; стендов на объектной форме ещё нет (стендовые цифры lx.30–lx.32 — SPEC 060 HISTORY §6).
- ⚠️ **Удалён `lx.awg_masquerade` ([SPEC 060](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) §3.4, [SPEC 153](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md)).** Любое значение — ошибка загрузки `lx.awg_masquerade is removed: the AmneziaWG masquerade burst is sent on every path`. Маскировочная пачка AmneziaWG шлётся на любом пути, как при дефолте `all` в lx.32; ветка фильтра `direct` снята, сам фильтр в `transport/wireguard/handshake_burst_lx.go` остаётся швом для байта по `outbound_type: wireguard`. Случай issue #64 (`ip=quic` через `detour` на релей со сниффингом) закрывается `lx.quic_sniff_decoy` с `wireguard` в `outbound_type`.
- 📎 **Клиентам.** Конфиг LxBox 2.25.x с `"quic_sniff_decoy": "detour"` или с `awg_masquerade` на этом ядре не стартует — решение владельца 2026-11-07. В LxBox бамп пина ядра идёт вместе с правкой генератора конфига (writer блока `lx`: объектная форма `quic_sniff_decoy`, ключ `awg_masquerade` не писать) и подсказок; пользовательский конфиг LxBox не переписывает — только свой writer. Остальные клиенты: убрать `awg_masquerade`, перевести `quic_sniff_decoy` в объект (`"detour"` → `{"mode": "detour"}`, `true` → `{"mode": "all"}`; прежнее поведение «байт на каждом дозвоне» — `"send": "always"`).

#### v1.14.4-lx.32

Stable после `v1.14.4-lx.31`, без rc-линии. База, сабмодули, Go и `go.mod` — как в lx.31 (sing-box `v1.14.4` + 9 коммитов `upstream/stable`, `8eb4395a3`, дрейф 0). Темы: определение прямого пути для `lx.awg_masquerade` и `lx.quic_sniff_decoy`, дефолт `lx.awg_masquerade`.

- 🔧 **`lx.awg_masquerade` по умолчанию `"all"` ([SPEC 153](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md)).** Решение владельца 2026-11-05: без ключа маскировочная пачка AWG идёт на любом пути, как до lx.31; `"direct"` (или `false`) — только на сокете ядра, через `detour` одна инициация. В lx.31 дефолтом был `"direct"`. Канонизация: `"all"`/`true` пишутся как отсутствие ключа. Случай issue #64 (`ip=quic` через `detour` на релей со сниффингом Xray) с дефолтами снова не поднимается — нужен `"direct"` либо `lx.quic_sniff_decoy: "detour"`/`"all"`.
- 🐛 **`detour` на селектор с выбранным `direct` считался путём через прокси ([SPEC 153](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md), [SPEC 060](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md)).** Проверка «сокет ядра под conn» останавливалась на пакетном адаптере, в который группа (selector, urltest) заворачивает `ListenPacket`-сокет участника: AWG-endpoint с доменным адресом peer'а или несколькими peer'ами при `awg_masquerade: "direct"` терял пачку, а `quic_sniff_decoy` выбирал не тот режим. Connect-путь (один peer по IP) классифицировался верно. Вторая причина того же симптома — счётчики power-report дефолтного дайлера (libbox/boxdd с включённым отчётом).
  - Проверка вынесена в `common/lxdatagram/kernel.go` (`IsKernelSocket`, `IsKernelPacketConn`), общая для SPEC 150/060/153; спускается по заменяемым ридерам, адаптерам групп и счётчикам до `syscall.Conn`, протокольный conn прокси-outbound'а обрывает спуск. Прямой путь — свойство conn после дайла: без `detour`, `detour` на `direct`, `detour` на группу любой вложенности с выбранным `direct`; группа, переключённая на прокси, считается detour со следующего дайла.
  - Юниты `common/lxdatagram/kernel_test.go` (сбой воспроизведён до правки); сборка под `LX_TAGS`, тесты `option`, `common/lxdatagram`, `transport/wireguard`, `protocol/masque`, `protocol/tuic` зелёные. Живой туннель и устройство не прогонялись.

#### v1.14.4-lx.31

Stable после `v1.14.4-lx.30`, без rc-линии. База — sing-box `v1.14.4` + 9 коммитов `upstream/stable` от 2026-11-03 (`8eb4395a3`, тега апстрима нет), дрейф 0 ([SPEC 154](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-154)); форк `sing-tun` на новом пине, Go 1.26.10 и остальные сабмодули не менялись; `go.mod` — бампы апстрима (cronet-go/naiveproxy v154, sing-openconnect, sing-tun). Темы: AWG с маскировкой через detour на сниффящий релей (SPEC 153, issue #64), туннель на старом узле после смены выбора в селекторе (SPEC 152), TrustTunnel в Android AAR, синк апстрима.

- 🆕 **TrustTunnel в Android AAR ([FEATURE 018](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/018-TRUSTTUNNEL/FEATURE.md)).** Решение владельца 2026-11-05 отменяет «только desktop и роутеры» от 2026-10-16: `with_trusttunnel` добавлен в `sharedTags` `build_libbox` (основной и legacy AAR), `type: trusttunnel` в LxBox больше не отвергается как «not included in this build». Тег теперь во всех сборках релиза.
- 🐛 **AWG с маскировкой через `detour` на релей со сниффингом Xray не поднимался ([SPEC 153](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md), issue #64).** Приманка QUIC Initial с SNI из `id` шла первой датаграммой ассоциации; Xray с `destOverride: ["quic"]` без `routeOnly` уводил весь WireGuard-поток на это имя. Чистый WG через тот же `detour` работал.
  - Хук форка `wireguard-go` `SetHandshakeBurstFunc`: маскировочная пачка (`i1`–`i5`, `ip=quic` и т. п.) уходит как голые payload'ы до headroom; корневой ключ `lx.awg_masquerade`: `"direct"` (по умолчанию) — пачка только на сокете ядра, через `detour` одна инициация без пачки; `"all"` — как раньше, на любом пути.
  - `lx.quic_sniff_decoy` (SPEC 060) достаёт до AWG: байт `0x00` перед QUIC-образной пачкой на выбранных путях (`direct`/`detour`/`all`).
  - Серверные поля AWG не тронуты. Loopback-стенд 2026-11-05 с Xray `v26.10.31`: все восемь строк матрицы режимов — контроль `all`+`off` 0/3 с подменой назначения, дефолты 3/3, `all`+`detour` 3/3 с байтом, прямой путь 3/3, чистый WG через релей 3/3. Устройство не прогонялось.
- 🐛 **Туннель с `detour` на селектор оставался на старом узле после смены выбора ([SPEC 152](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.md)).** `masque`, `trusttunnel`, `hysteria2`, `tuic` поднимали сессию в контексте первого пользовательского соединения; роутер помечал его внешним, и селектор без `interrupt_exist_connections` подложку не рвал — туннель жил через старый узел, пока жива сессия (жалоба LxBox «после смены узла в Направлении туннель надо перезапускать руками»). Апстрим закрыл то же у mux/anytls/ssh/snell через `ContextForMultiplexSession`, hysteria2/tuic — нет.
  - Помощник `dialer.NewSessionDialerLx` на дайлере подложки: конструкторы masque и trusttunnel, внутри `lxdatagram.Dialer` для hysteria2/tuic; апстримные файлы не тронуты. WG/AWG не затронуты; Tailscale (прямой путь мимо detour) и гонка «выбор до дайла» в селекторе — вне задачи (§4). Юниты; живой стенд не прогонялся.
- 🔧 **Синк `upstream/stable` v1.14.4 + 9 ([SPEC 154](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-154)).** Из апстрима: установка соединения DNS-транспорта больше не держит пакетный цикл TUN (`exchangeAsync` в горутине); упаковка DNS-запроса копирует сообщение вместо правки общего (гонка параллельных запросов); gVisor-стеки OpenVPN/OpenConnect закрывают UDP-сокеты при смене адресов туннеля — единственный конфликт мержа, наш таймаут connect-фазы SPEC 052 наложен поверх; `sing-openconnect` (повторная аутентификация GPST на HTTP 200, AnyConnect CSD, парсинг опций F5); naiveproxy v154.0.8037.49-2 (`CRONET_GO_VERSION` бамп, зеркало musl SPEC 023 перезапущено).
  - Форк `sing-tun` `94280f6` на пине `620991c`: strict route без IPv6 в ядре, маршрут по умолчанию при RAS-подключениях на Windows; патчи SPEC 040/130 целы. `wireguard-go`, `gvisor`, `utls` — пины прежние; `go list -m` — все четыре на `./submodules/*`.
  - Сборка под `LX_TAGS`, тесты `dns/...`, `common/tls`, `route` зелёные; на устройстве не прогонялось (раннбук §1.4 — долг релиза).

#### v1.14.4-lx.30

Stable после `v1.14.4-lx.29`, сводит `rc.1`–`rc.3` и три правки после `rc.3`. База — sing-box `v1.14.4`, `upstream/stable` `c005f3530`, дрейф 0, сабмодули и Go 1.26.10 не менялись; `go.mod` — бамп `rc.1` (полная релизная сборка прошла на `rc.1`–`rc.3`). Содержимое `rc.N` — в их разделах ниже; здесь только то, что изменилось после `rc.3`.

- 🔧 **`lx.quic_sniff_decoy` — режимы вместо bool ([SPEC 060](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) §4).** `"off"` (по умолчанию, как и отсутствие ключа), `"direct"` — только дозвоны на собственном сокете устройства (без `detour` или с `detour` на `direct`), `"detour"` — только дозвоны через другой outbound, `"all"`. Путь различается по тому, что лежит под QUIC: сокет ядра или conn другого outbound (та же проверка, что у усечения SPEC 150). `true`/`false` из `rc.3` принимаются и канонизируются в `"all"`/`"off"`; другая строка — ошибка загрузки. Стенд xr: `detour` через сниффящий релей 5/5, `direct` через тот же релей 0/5 (обманки на этом пути нет — так и задумано), `direct` без релея 5/5.
- ⚠️ **Удалена env-переменная `LX_QUIC_SNIFF_DECOY`** (была в `rc.3` как отладочный оверрайд). Единственный выключатель — ключ.
- ⚠️ **Удалены алиасы `route.lx_idle_suspend`, `route.lx_idle_suspend_reachable`, `route.lx_idle_teardown`** (SPEC 098, SPEC 020). Конфиг с ними не стартует: `unknown field`. Писать `lx.wg.idle_suspend`, `lx.wg.idle_suspend_reachable`, `lx.wg.idle_teardown`. `option/route.go` снова совпадает с апстримом байт в байт. LxBox и лаунчеру — проверить, что они пишут только `lx.wg.*`.

#### v1.14.4-lx.30-rc.3

Пререлиз после `v1.14.4-lx.30-rc.2`. База та же — sing-box `v1.14.4`, `upstream/stable` `c005f3530`, дрейф 0, сабмодули, `go.mod` и Go 1.26.10 не менялись. Одна тема: QUIC через чужой релей, который сниффит SNI (SPEC 060).

- 🆕 **QUIC-узлы через релей со сниффингом Xray ([SPEC 060](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md)).** Релей с Xray `sniffing` (`destOverride` с `quic`, без `routeOnly`) расшифровывал QUIC Initial, брал SNI и уводил поток на это имя: masque h3 падал с `different public key than pinned`, hysteria2/tuic с подставным SNI попадали на чужой хост. h2 через те же релеи работал (SPEC 060).
  - Ключ `lx.quic_sniff_decoy` (bool, по умолчанию выключен): каждый дозвон masque h3, hysteria2 и tuic шлёт один байт `0x00` перед первым Initial. Xray решает по первой датаграмме потока — QUIC-сниффер выбывает, назначение остаётся набранным. Сервер отбрасывает байт не разбирая (снят fixed bit QUIC). Без задержки и лишнего хендшейка. Отладка: `LX_QUIC_SNIFF_DECOY=1`/`0` сильнее ключа.
  - Стенд против Xray `v26.10.31`: masque h3 → WARP 0/5 → 5/5 (хендшейк 454–478 мс), 2 минуты жизни 12/12 без обрывов; hysteria2 и tuic на loopback 0/4 → 4/4. Port hopping hysteria2 (`server_ports`) не покрыт.
  - Прототип задержки второго Initial (SPEC 150 §3.2, `LX_H3_INITIAL_DELAY`) удалён: он стоил ~200 мс на хендшейк.

#### v1.14.4-lx.30-rc.2

Пререлиз после `v1.14.4-lx.30-rc.1`. База та же — sing-box `v1.14.4`, `upstream/stable` `c005f3530`, дрейф 0, сабмодули, `go.mod` и Go 1.26.10 не менялись. Одна тема: второй запрос LxBox по Taildrop (SPEC 149 §4). rc нужен LxBox и лаунчеру для пина под новый ключ и поле.

- 🆕 **Tailscale: выключатель Taildrop узла и отправитель полученного файла ([SPEC 149 §4](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.md)).** Узел принимал файлы от своих устройств всегда, если file sharing включён в админке; клиент мог только удалить файл после приёма.
  - Ключ endpoint'а `disable_taildrop` (bool, по умолчанию — как апстрим). При `true` peer API `/v0/put/` (PUT и GET докачки) отвечает 403 `Taildrop is disabled on this node` до апстримных проверок прав; `SendTaildropFiles` — `FailedPrecondition`; `canShareFiles = false`, у пиров `canReceiveFiles = false`. Файлы на диске остаются во входящих. Меняется reload'ом. Другие устройства по-прежнему видят узел получателем — это решает control, отказ они получают ответом 403.
  - `TaildropFile.senderID` (proto 5, блок `lx_command`; libbox `TaildropFile.SenderID`) — stable node ID отправителя рядом с `senderName`; в памяти, после перезапуска ядра пустой у файлов с диска.
  - В апстримных `taildrop.go`, `taildrop_send.go`, `endpoint.go`, `option/tailscale.go`, `adapter/tailscale.go`, `started_service_taildrop.go`, libbox `command_types_taildrop.go` — блоки и строки `// lx: SPEC 149`. Юниты в `protocol/tailscale` (под `-race`) и `daemon`; на живом tailnet не прогонялось, проверка — за LxBox.
- 🧰 В `rc.1` вошла и [SPEC 150](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) (`6d80663b9`): QUIC-клиент (`masque` h3, `hysteria2`, `tuic`) с UDP через потоковый `detour` больше не умирает на датаграмме длиннее буфера. Раздел `rc.1` её не называл.

#### v1.14.4-lx.30-rc.1

Пререлиз после `v1.14.4-lx.29`. База — sing-box `v1.14.4`, `upstream/stable` `c005f3530`, дрейф 0, сабмодули и Go 1.26.10 не менялись. Темы: вход по новому ключу и выключатель Tailscale-endpoint'а без перезапуска (SPEC 149, запрос LxBox), бамп `x/net`/`x/crypto`/`grpc` по govulncheck и строка режима oom-killer при старте (SPEC 148 §5). rc нужен LxBox для пина под SPEC 149 и служит полной релизной сборкой после смены зависимостей.

- 🆕 **Tailscale: вход с новым ключом и выключение endpoint'а без перезапуска box ([SPEC 149](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.md)).** Узел, которому control отказал (`invalid key: API key does not exist`), раньше брал новый ключ только правкой конфига и полным рестартом сервиса.
  - RPC `TailscaleLogin(endpointTag, authKey)` (блок `lx_command`) повторяет на работающем backend'е старт tsnet: `Start` с ключом и prefs старта, `editPrefs`, `StartLoginInteractive` в `NeedsLogin`; пустой ключ — интерактивный вход, AuthURL появляется в статусе endpoint'а. Вошедший узел (tsnet там ключ игнорирует) и выключенный — `FailedPrecondition`. Ключ не логируется.
  - Выключатель — `adapter.EndpointToggle` за прежним `SetEndpointEnabled` (SPEC 106): `WantRunning=false/true`, идентичность и состояние узла сохраняются. Дайлы и listen через выключенный endpoint отказывают сразу, до резолва домена, а не по таймауту gVisor; апстримный `Logout` выключенного отказывает. Выключение не переживает рестарт: tsnet ставит `WantRunning=true` при каждом старте.
  - `GetOutbounds.endpointState` для Tailscale: `up`/`disabled`/`down`. libbox — `CommandClient.TailscaleLogin`, javap-дельта — один метод `tailscaleLogin(String, String)`.
  - Логика в `protocol/tailscale/toggle_lx.go`, в апстримном `endpoint.go` четыре блока `// lx:`. `protocol/tailscale` добавлен в lx-ci — раньше его тесты не бежали ни в одном шаге. Против живого control (tailnet/Headscale) не прогонялось, проверка — за LxBox.
- 🔧 **Зависимости по govulncheck.** `golang.org/x/net` v0.57.0 → v0.62.0 (HTTP/2-сервер, квадратичный разбор HTML), `golang.org/x/crypto` v0.54.0 → v0.58.0 (SSH), `google.golang.org/grpc` v1.83.1 → v1.83.2; заодно `x/sys`, `x/text`, `x/term`, `x/sync`, `x/mod`, `x/tools`. govulncheck: 10 достижимых → 0. `x/net` ≥ v0.60 требует `go 1.26.0` в `go.mod` (апстрим — 1.25.5); сборки и раньше шли на `go.version`, Win7 тоже. Расхождение с апстримом — `// lx:` над директивой `go`, на синке брать пины апстрима, когда они не старше.
- 🧰 **oom-killer пишет режим и пороги при старте слежения (SPEC 148 §5):** `mode: runtime_limit, limit: 200 MB, trigger: 195 MB, armed: 190 MB`, `, report only` при `killer_disabled` — по просьбе LxBox после проверки lx.29 на AVD.
- 🧰 Мелочи: `lxd` снова собирается под freebsd (`Rlimit.Cur` там `int64`); нестабильный `TestLxNestedSelectorSwitchDuringDetourCloseNoDeadlock` ждёт асинхронного закрытия сокета узла вместо мгновенной проверки; комментарий `build_libbox` и ноты lx.38 — `ts_omit_taildrop` в AAR no-op, Taildrop в AAR есть.

#### v1.14.4-lx.29

Стабильный релиз после `v1.14.4-lx.28`, без rc-линии. База — sing-box `v1.14.4`, `upstream/stable` `c005f3530`, дрейф 0 (сабмодули, `go.mod` и Go 1.26.10 с lx.28 не менялись; dry run релизной сборки не требуется). Одна тема: лимит памяти oom-killer по памяти Go-рантайма вместо RSS процесса и память рантайма в `Status` (SPEC 148, issue #62). Пользовательские ноты — `docs-lx/releases/v1.14.4-lx.29.md`.

- 🆕 **Лимит памяти oom-killer сравнивается с памятью Go-рантайма, а не с RSS всего процесса; память рантайма — отдельным полем `Status` ([SPEC 148](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/148-OOM_KILLER_RUNTIME_MEMORY/SPEC.md), [issue #62](https://github.com/Leadaxe/sing-box-lx/issues/62)).**
  - LxBox встраивает libbox в процесс приложения: Go-ядро, Flutter и Dalvik — один PID. Пользовательский «лимит памяти» (200/384/512/768 МБ) приходит как `SetupOptions.OomMemoryLimit`, режим `memory_limit` сравнивал его с RSS всего процесса (`/proc/self/statm`). У репортёра RSS 461 МБ при лимите 200: первый опрос через 100 мс после старта пробивал порог → `ResetNetwork` (все соединения рвутся), `FreeOSMemory`, отчёт OOM; дальше таймер оставался в `triggered` навсегда (выход требует RSS < 190 МБ) и опрашивал statm 10 раз в секунду; любой лимит > 0 выключал слежение за свободной памятью системы. Живая Go-куча по allocs-профилю репортёра — 42 МБ.
  - Новый режим политики `runtime_limit` включается флагом `SetupOptions.OomMemoryLimitHeap` (bool, дефолт `false` — поведение апстрима) при лимите > 0. Величина — память, которую рантайм держит у ОС: `runtime/metrics` `/memory/classes/total:bytes − /memory/classes/heap/released:bytes` (ей управляет `debug.SetMemoryLimit`), читается без stop-the-world. Пороги `limit − 5 MiB` (сброс) / `limit − 10 MiB` (armed) и GC soft limit `limit*4/5` не меняются: «200 МБ» — цель GC 160 MiB, сброс при 195 MiB рантайма. Слежение за свободной памятью системы в этом режиме остаётся включённым, состояние — по любому из двух условий; нулевое показание `Available` считается неизвестным (macOS с cgo отдаёт 0 вне jetsam-лимита). Rate-trigger не меняется.
  - ✨ `Status.memoryRuntime` (10) / `StatusMessage.MemoryRuntime` рядом с `Memory`, который остаётся RSS процесса; отдаётся на каждом тике статуса независимо от настроек oom-killer. javap-дельта — один аддитивный геттер `getMemoryRuntime`. LxBox покажет «Core runtime: X / limit» рядом с RSS процесса.
  - Флаг, а не автоматика по платформе: тот же путь лимита обслуживает boxdd и lxd, где процесс — само ядро и RSS — правильная мера. Ключа конфига нет: поле опций сервиса внутреннее (`json:"-"`), как `MemoryLimitOverride`, режим доступен только через `SetupOptions`. Без флага, при лимите 0, на iOS NE, в boxdd и lxd ничего не меняется.
  - Логика — в новых `service/oomkiller/runtime_limit_lx.go` и пакете-помощнике `common/lxmemory`; в апстримных файлах только точки переключения `// lx: SPEC 148`: `policy.go` (`resolvePolicyMode`, `String`), `timer.go` (`readMemorySample`/`nextState`/`belowTrigger`/`logDetails`/`newAdaptiveTimer`, `explicitSafetyMargin`), `option/oom_killer.go`, libbox `setup.go`/`command_server.go`/`command_types.go`, daemon `started_service.go`/`instance.go`, proto. Девять юнитов под `-race` (`service/oomkiller` 6, `common/lxmemory` 3), оба пакета добавлены в lx-ci. На устройстве не прогонялось, проверка — за LxBox после тега: нет `memory threshold reached` на старте с WARP-группой WG и лимитом 200; `MemoryRuntime` ≠ `Memory` в `Status`; тестовая утечка кучи по-прежнему даёт сброс.
  - Тезис issue «GC soft limit 160 MiB сидит ниже живой кучи с пулами WG» allocs-профилем не подтверждён: живая куча 42 МБ, soft limit не связывающий. Оборот аллокаций там (WG-пулы 108 МБ за жизнь при 16 МБ живых, `x/net socket.recvMsg` 43 МБ) — тема SPEC 020. Rate-trigger на Android не армируется: baseline ставит только darwin-коллбэк давления.

- 🧰 **Сверка зависимостей (раннбук §2a)** — как в lx.28: Go `go1.26.10` = stable, `CRONET_GO_VERSION` совпадает, NDK `r28c` против `r28` осознанно, `upstream.version` = `1.14.4`; `grpc` v1.83.1 и `go-jose/v4` v4.1.4 — наши бампы по Dependabot (lx.22), остаются.

#### v1.14.4-lx.28

Стабильный релиз после `v1.14.4-lx.27`, без rc-линии. База — sing-box `v1.14.4`, `upstream/stable` `c005f3530`, дрейф 0 (сабмодули, `go.mod` и Go 1.26.10 с lx.27 не менялись; dry run релизной сборки не требуется). Две темы по двум пакам поддержки LxBox 2026-11-01: зависание остановки за masque-dial через detour (SPEC 146, issue #61 и #50) и перехват `cache.db` новым Box (SPEC 147, issue #61). Пользовательские ноты — `docs-lx/releases/v1.14.4-lx.28.md`.

- 🐛 **Остановка ядра висла навсегда, если в этот момент masque собирал h3-туннель через `detour` ([SPEC 146](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md), [issue #61](https://github.com/Leadaxe/sing-box-lx/issues/61), [issue #50](https://github.com/Leadaxe/sing-box-lx/issues/50)).** Два пака поддержки LxBox 2026-11-01 (ядро lx.26, Android), один стек в обоих: outbound `masque` с `vhttp: h3` и `detour` на selector, выбран vless + WebSocket; пинг узла ещё шёл, когда нажали Stop. `Box.Close` стоял в `masque.Outbound.Close` на `runMu`, который `ensureSession` держит на весь `connect`; dial висел в `quic.DialEarly`: одноразовый транспорт quic-go гаснет, `Transport.Close` делает `SetReadDeadline(now)` чужому `PacketConn` и ждёт выхода слушателя, а у WebSocket-conn `SetReadDeadline` — `os.ErrInvalid`, слои над ним пробрасывают вызов как есть, и слушатель спит на живом TCP к relay. Отмена контекста не помогала: `doDial` после `ctx.Done()` всё равно ждёт результат. Приложение бросало остановку по потолку, старый Box оставался в процессе с `cache.db` под блокировкой, следующий старт падал (#61; второй слой — SPEC 147). Гипотеза #50 про `bindAccess` WG-endpoint'а дампами не подтвердилась (WG в них нет); по решению владельца #50 считается тем же случаем.
  - `connectH3WithBudget` заворачивает UDP-conn от detour в `deadline.NewConn`, если `deadline.NeedAdditionalReadDeadline(udpConn)` (XUDPConn и vless.Conn его сообщают; websocket-, gRPC- и XHTTP-транспорты по этому признаку уже заворачивают conn для себя): чтение идёт через фоновую горутину, `SetReadDeadline(now)` его прерывает, `Transport.Close` возвращается, dial отдаёт ошибку. Прямой `*net.UDPConn` признак не несёт — путь без detour не меняется.
  - Состояние (`sess`, `closed`, новый `connectCancel`) — под отдельным `stateMu`, который не держится через I/O; `runMu` остаётся сериализатором сборки туннеля. `Close` под `stateMu` ставит `closed`, отменяет идущий connect и сносит сессию, `runMu` не берёт. Сессия, собравшаяся после `Close`, сносится в `ensureSession`, вызывающий получает `errOutboundClosed`. В `auto` отмена вызывающим по-прежнему не вердикт о ноге (SPEC 108).
  - Корень в quic-go (`Transport.Close` одноразового транспорта ждёт слушателя, не закрывая чужой conn) не трогаем, пин не правим. Апстримные hysteria2/tuic отдают quic-go detour-conn тем же способом и несут тот же латентный дефект — вне скоупа форка.
  - `protocol/masque/outbound.go` (`// lx: SPEC 146`), в `lifecycle_test.go` проверки состояния переведены на `stateMu`, новый `close_wedge_lx_test.go`: три юнита red/green под `-race` (dial на conn без дедлайнов возвращается; `Close` не ждёт dial в полёте; сессия, собранная после `Close`, сносится). На устройстве не прогонялось.
- 🐛 **Старт после зависшей остановки падал с `initialize cache-file: timeout` ([SPEC 147](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/147-CACHEFILE_RELEASE_TAKEOVER/SPEC.md), [issue #61](https://github.com/Leadaxe/sing-box-lx/issues/61)).** LxBox на Android: `start or reload service: initialize cache-file: timeout`, помогали force-stop и «сброс DNS-кэша» (удаление файла). bbolt держит `flock` на собственном открытом файловом описании, поэтому второй `Open` того же файла в том же процессе конфликтует; cache-file — первый внутренний сервис, его cleanup идёт последним в `Scope.Close`, и зависание любого компонента держит файл навсегда. LxBox работает в одном процессе: ограниченная остановка бросает зависший Box, новый Box ждёт файл 10 с (`Timeout: 1s`, десять попыток) и падает; самолечение реагирует только на повреждение файла, не на блокировку.
  - Новый `experimental/cachefile/release_lx.go`: идемпотентный `CacheFile.Release()` останавливает таймер отложенных метаданных FakeIP и синхронно их записывает, ставит флаг `released`, снимает регистрацию и закрывает bbolt вне `dbAccess`. После флага `view`/`batch`/`update` возвращают `os.ErrClosed` (`Scope.Close` его отфильтровывает), `resetDB` файл не переоткрывает.
  - Процессный реестр открытых экземпляров по пути: `start()` перед `bbolt.Open` зовёт `Release()` у чужих экземпляров на том же пути (Warn `cache-file: taking over <path> from a previous instance still holding it`) и открывает файл без 10 с ожидания; цикл ожидания остаётся как защита от чужого процесса. Cleanup в `Start` — `c.Release` вместо голого `db.Close()`: штатное закрытие тоже снимает регистрацию, реестр не копит мёртвые экземпляры.
  - Метаданные FakeIP: `FakeIPMetadata()` на старте читает и удаляет ключ, обратно его пишет `Store.Close` fakeip-хранилища, до которого зависший Box не доходит. Теперь `FakeIPMetadata()` засевает прочитанное в отложенные метаданные (если там пусто), `FakeIPReset()` их обнуляет, `Release()` всегда дописывает указатель — перехват не превращается в сброс FakeIP-выдач.
  - Отвергнуто: `Release()` первым шагом `Box.Close` (пункт 2 issue) — реестр закрывает внутрипроцессный случай целиком, межпроцессный не лечит ни один вариант, а ранний `Release` ломал бы запись метаданных fakeip-хранилища при каждом штатном стопе на всех платформах.
  - Если два Box живут одновременно (VPN и проба LxBox), старший теряет кеш: записи — `os.ErrClosed`, чтения — пустые значения; файл он испортить не может.
  - Вставки `// lx: SPEC 147` в `cache.go` и `fakeip.go`, `box.go` не тронут. Пять юнитов в `release_lx_test.go`, два из них красные без хуков (перехват без ожидания; указатель FakeIP после сессии без выдач); `go test -race` зелёный. Пакет добавлен в lx-ci — раньше его тесты нигде не бежали. На устройстве не прогонялось; страховка LxBox §703 (удалить файл и повторить старт) остаётся дежурной.

- 🧰 **Сверка зависимостей (раннбук §2a)** — как в lx.27: Go `go1.26.10` = stable, `CRONET_GO_VERSION` совпадает, NDK `r28c` против `r28` осознанно, `upstream.version` = `1.14.4`; `grpc` v1.83.1 и `go-jose/v4` v4.1.4 — наши бампы по Dependabot (lx.22), остаются.

#### v1.14.4-lx.27

Стабильный релиз после `v1.14.4-lx.26`, без rc-линии. База — sing-box `v1.14.4`, `upstream/stable` `c005f3530`, дрейф 0 (сабмодули, `go.mod` и Go 1.26.10 с lx.26 не менялись; dry run релизной сборки не требуется). Одна тема: статус пира WG/AWG по сессиям (SPEC 145, запрос LxBox). Пользовательские ноты — `docs-lx/releases/v1.14.4-lx.27.md`.

- 🐛 **Статус пира WG/AWG после включения или пробуждения показывал хендшейк уничтоженной сессии ([SPEC 145](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/114-WG_PEER_STATUS/HISTORY.md#task-145)).** `device.Down()` (тумблер SPEC 106, сон по простою SPEC 020, AWG-guard, пауза сети) стирает ключевые пары, но не `lastHandshakeNano` и rx/tx; после следующего `Up` пир в `up` показывал хендшейк прошлой сессии, и потребитель по CONSUMERS §2 видел его «на связи» до 180 с, хотя ключей нет. Карточка LxBox: выкл/вкл тумблером — зелёный пир с «1 min ago».
  - Сессия начинается при сборке устройства и при каждом `Up` после `Down`; `Up` уже поднятого устройства её не начинает. `lastHandshakeUnix` — только текущей сессии, хендшейк старше её начала отдаётся как `0`. Пока устройство лежит (`asleep`, `disabled`), ответ прежний — видна прошлая сессия.
  - ✨ `PeerStatus.sessionRxBytes`/`sessionTxBytes` (6/7) — байты с начала сессии; `rxBytes`/`txBytes` остаются итогом устройства с момента сборки. libbox — `SessionRxBytes`/`SessionTxBytes`; CLI `sing-box api peers` — колонки `RX (TOTAL)`/`TX (TOTAL)`: байты сессии, в скобках итог. Расширение, не изменение формы: старый клиент получает правильный `lastHandshakeUnix` без доработки.
  - `transport/wireguard/peer_session_lx.go` (снимок счётчиков и момент перед `Up`, вычитание в `PeerStatuses`); в `endpoint.go` — вызовы `// lx: SPEC 145` в `Suspend`/`Resume`/`Teardown`/`applyPauseEvent`. wireguard-go и amneziawg-go не тронуты; `TransferTotals` тика простоя читает сырые счётчики. Юниты и живой юнит выкл/вкл на паре endpoint'ов через loopback; на устройстве не прогонялось.

- 🧰 **Сверка зависимостей (раннбук §2a)** — как в lx.26: Go `go1.26.10` = stable, `CRONET_GO_VERSION` совпадает, NDK `r28c` против `r28` осознанно, `upstream.version` = `1.14.4`; `grpc` v1.83.1 и `go-jose/v4` v4.1.4 — наши бампы по Dependabot (lx.22), остаются.

#### v1.14.4-lx.26

Стабильный релиз после `v1.14.4-lx.25`, без rc-линии. База — sing-box `v1.14.4`, `upstream/stable` `c005f3530`, дрейф 0 (сабмодули, `go.mod` и Go 1.26.10 с lx.25 не менялись; dry run релизной сборки не требуется). Две темы: ключ `hosts` у DNS-группы (SPEC 143, issue #60) и поправки выравнивания MTU после полевого случая с WARP над большим селектором (SPEC 144). Пользовательские ноты — `docs-lx/releases/v1.14.4-lx.26.md`.

- 🐛 **`lx.mtu_align`: зажим IP-туннеля через прокси и ниже 1280 — IPv6 внутри туннеля молча умирал ([SPEC 144](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/120-MTU_ALIGN/HISTORY.md#task-144)).** Поле 2026-10-31 (CPH2411, 4G): WG-endpoint к WARP (`mtu` 1280, IPv4 + IPv6 внутри) с `detour` на selector из ~150 узлов — URLTest `-1`, IPv4 внутри работает, IPv6 висит без ошибки. Один член селектора (vless) ходил через группу с WG `mtu` 1280; по модели 120 «любой узел с `detour`» отдавал ёмкость detour'а наверх, минимум по группе давал 1280, и туннель зажимался до 1220 — а gvisor при MTU < 1280 не поднимает IPv6-endpoint (`calculateNetworkMTU` → `ErrInvalidEndpointState`). Ограничения на пути нет: WG-пакеты идут в vless байтами TCP-потока, TCP под ним сам берёт MSS. Полный отказ от `lxmtu` рассмотрен и отвергнут: он откатил бы дефолт «hysteria2 через WARP на IPv6-сервер работает» (#37, lx.14) и контракт звеньев `chain` 073 §3.5, а перепаковка на входе в туннель невозможна — другой конец чужой (WARP), датаграмма неделима, обратного сигнала к quic-go/стеку верхнего WG нет.
  - Ёмкость наверх несут только IP-туннели и группы; любой другой узел — граница с ∞, что бы ни лежало под его `detour` (прокси доставляет пакет верхнего узла целиком — потоком или своей нарезкой). Таблица классов по протоколам не заводится (пришлось бы сверять каждый протокол по коду на каждом синке, ошибка молчит); цена — транзит через `shadowsocks`/`socks` UDP с собственным `detour` на туннель больше не выравнивается, там явный `mtu` верхнему туннелю. Предупреждение tuic native снято: sing-quic режет крупные UDP-сообщения сам.
  - Пол 1280 для IP-туннелей с IPv6 внутри (WG с IPv6-префиксом в `address`; masque всегда): предел ниже 1280 поднимается до 1280, значение выше предела пути получает Warn `… leaves N bytes, below the IPv6 minimum 1280; outer packets will be fragmented`. Туннель только с IPv4 внутри опускается как раньше; явный `mtu` < 1280 не повышается.
  - AmneziaWG: `s4` входит в накладные (`32 + s4 + IP/UDP`), причина в логе — `− 80 ipv4 (s4 20)`.
  - `common/lxmtu` (`graph.go`, `map.go`, `table.go`), `protocol/chain/mtu.go`; апстримных файлов ноль. Юниты: полевой случай, граница, пол, `s4`, карта опций chain, пре-пасс `box_lx_mtu_test.go`. На устройстве не прогонялось.
- ✨ **DNS-группа: ключ `hosts` — локальные имена отвечаются до выбора сетевого сервера ([SPEC 143](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/143-DNS_GROUP_HOSTS_OVERLAY/SPEC.md), [issue #60](https://github.com/Leadaxe/sing-box-lx/issues/60)).** Адреса серверов outbound и endpoint резолвятся через `domain_resolver`, а он идёт в транспорт напрямую, минуя DNS-правила: ни `predefined`, ни правило `server: hosts` до них не доходят. Сам `hosts` резолвером по умолчанию быть не может — на любое имя вне списка он отвечает NXDOMAIN, — а в `servers` группы он запрещён: NXDOMAIN для группы — валидный ответ, и `hosts` выигрывал бы любой режим. Повод — LxBox#185: свой WireGuard-сервер и WARP по IPv4 и IPv6 под одним локальным именем, семейство выбирает `strategy`.
  - Необязательный ключ группы `hosts` — теги серверов типа `hosts`, опрашиваемых до выбора цели в порядке ключа. Попадание — запрос A/AAAA, участник знает имя (`PreferredDomain`) и ответил NOERROR: ответ отдаётся как есть, сетевые участники не опрашиваются. Пустой NOERROR для семейства, которого нет в записи, — тоже попадание: запись только с IPv4 на запрос AAAA в сеть не уходит, `strategy: ipv6_only` на таком имени адреса не даёт, как `/etc/hosts`. Промах (имя неизвестно, другой тип запроса, не NOERROR) — путь SPEC 033 без изменений во всех режимах.
  - Участники `hosts` без записей здоровья, вне веера и режима выживания, не становятся `current`, в `GetDNSGroups` не попадают; прото не менялось. На попадании — `effective` = тег `hosts`, одна проба `answered` и стадия `dns_member` проверки соединения (SPEC 139); промах трассу не меняет. Кеш без изменений.
  - Валидация: `servers` обязателен и непуст; `hosts`/`fakeip` в `servers` отвергаются на старте, ошибка для `hosts` называет ключ `hosts`; в ключе — только тип `hosts`, без дубликатов, без тега самой группы и пересечений с `servers`; теги `hosts` — зависимости старта группы. Конфиг без ключа ведёт себя как прежде.
  - Поле — в lx-блоке `option/dns.go`, логика — в пакете `dns/transport/group`; апстримных файлов не тронуто. Тесты пакета под `-race`, включая реальный транспорт `hosts` через менеджер. На устройстве не прогонялось.

- 🧰 **Сверка зависимостей (раннбук §2a)** — как в lx.25: Go `go1.26.10` = stable, `CRONET_GO_VERSION` совпадает, NDK `r28c` против `r28` осознанно, `upstream.version` = `1.14.4`; `grpc` v1.83.1 и `go-jose/v4` v4.1.4 — наши бампы по Dependabot (lx.22), остаются.

#### v1.14.4-lx.25

Стабильный релиз после `v1.14.4-lx.24`, без rc-линии. База — sing-box `v1.14.4`, `upstream/stable` `c005f3530`, дрейф 0 (сабмодули, `go.mod` и Go 1.26.10 с lx.24 не менялись; dry run релизной сборки не требуется). Три темы: конвейер аплинка XHTTP `packet-up` (issue #58, SPEC 141), шесть расхождений клиента XHTTP с Xray по инспекции (SPEC 142) и стадии участников DNS-группы с `lost_race` у проигравших её fan (SPEC 139, issue #59 переоткрыт). Пользовательские ноты — `docs-lx/releases/v1.14.4-lx.25.md`.

- 🐛 **Проверка соединения: стадия `dns_member` на каждого участника DNS-группы; проигравшие fan — `SKIPPED` с `lost_race`, не `FAILED` (SPEC 139 §4, §5.13, issue #59).** Поле (LxBox v2.25.18-rc.3 на lx.24, эмулятор, группа `dns_ru` = UDP + DoT + DoH, `fastest`, после истечения `win_ttl`): выборы гонят всех трёх, UDP отвечает, `tls` DoT и DoH закрыты `FAILED` `context canceled` через 1–2 мс после `tcp_connect`, рядом под группой, различимые только портом. Группа гонит участников на контексте запроса; после ответа победителя `dns.Client` делает `cancel()`. `lost_race` ставил только dialer на сокетных стадиях.
  - `dns/transport/group/conntest_lx.go`: стадия `dns_member` (subject = тег, `type`, `outbound`, `rcode` при SERVFAIL) на путях single, survival и fan. `collectFan`: победитель — OK; участник, закончивший после него, — `SKIPPED`, `lost_race=<id dns_member победителя>`; упавший сам при живом запросе — `FAILED`.
  - `Stage.EndRace(ctx, err)` в `common/lxtrace`: сбой при отменённом (не истёкшем) контексте → `SKIPPED`, `lost_race=0`; таймаут остаётся `FAILED` (§5.11). Им закрываются `tls` (`common/tls/conntest_lx.go`) и `dns` упавшего резолва (`dns/client_trace_lx.go`).
  - Цена мержа: два существующих вызова `// lx: SPEC 139` в `common/tls/client.go` передают контекст рукопожатия; новых вставок в апстримные файлы нет. Пакет группы — наш.
  - Тесты: `TestParallelLoserHandshakeLostRace_LX` (настоящий DoT-участник, застрявший в рукопожатии, против быстрого через `dns.Client`) до правки красный с `context canceled`; `TestParallelOwnFailureStaysFailed_LX`, `TestSingleMemberStage_LX`, `TestEndRace`, `TestLxHandshake*`, `TestDNSStageCancelledLostRace_LX`. Под `-race`: `common/lxtrace`, `common/dialer`, `common/tls` (lx), `dns`, `dns/transport/...`, `daemon`, стенд `lx-test/conntest`. На устройстве — нет.
- 🐛 **XHTTP `packet-up`: аплинк одного потока упирался в одну запись за RTT (issue #58, SPEC 141).** `sendPacket` ждал заголовки ответа каждого upload-POST и дочитывал тело до того, как верхний слой мог записать следующий кусок, а записи не склеивались: при записях 32 КиБ и 100 мс до сервера — около 2,6 Мбит/с при любом канале, для датаграмм поверх VLESS/XHTTP (WG-цепочка, запись = пакет ~1,4 КиБ) на порядок ниже. Задевало `auto` без REALITY — он разворачивается в `packet-up`, то есть большинство узлов за CDN. Теперь как у Xray (`splithttp/dialer.go`): записи копятся в буфере `sc_max_each_post_bytes`, цикл отправки забирает буфер целиком и переходит к следующему POST, как только тело предыдущего записано на провод (`httptrace.WroteRequest`, x/net h2 и quic-go его дают), ответы собираются в фоне — не больше 16 незавершённых на поток; сервер складывает пакеты по `seq` (`uploadQueue`, окно `sc_max_buffered_posts` = 30). На HTTP/1.1 — по одному POST (net/http без pipelining, SPEC 104), склейка действует. Сбой любого POST (ошибка, не-200, таймаут) роняет поток сразу — `Write` и `Read` возвращают причину (дыра в серверной очереди не заживает); таймаут поста растёт с размером (5 с + размер/16 КиБ/с), чтобы полный склеенный POST не валил медленный аплинк. `h_max_request_times`, брейкер SPEC 076 и `GetBody`-повтор, conn-контекст SPEC 072, дедлайны SPEC 050 — без изменений. `packetConn` переехал в `transport/v2rayxhttp/packetup.go`, апстримных файлов ноль. Тесты: стаб с удержанным ответом (POST 1 приходит до ответа POST 0 — проверка из issue), склейка, разбиение, потолок in-flight, сбой, `Close` с удержанным ответом; фикстура issue над живым h2c и над HTTP/3; `-race`. Фикстура репортёра на починенном дереве: 512 КиБ при задержке ответа 100 мс — 1615 мс → 4 мс, одним POST. Против живого Xray и на устройстве не прогонялось.
- 🐛 **XHTTP: шесть расхождений с Xray по инспекции клиента (SPEC 142).** Инспекция `transport/v2rayxhttp` против Xray `1b1647cd`, проведённая вместе с 141. (1) `stream-up`: горутина upload-POST дренировала ответ, не глядя на статус и конец, — сервер Xray в `packet-up` отвечает 400 на POST без seq, dial проходил, а `Write` висел на пайпе до дедлайна; теперь не-200 и конец ответа рвут пайп с причиной (`unexpected upload status` / `upload stream ended by server`), как у клиента Xray; наш `Close` нейтрален. (2) Слэш базового пути по правилу `GetNormalizedPath` (session или seq в пути → `<path>/`) применялся только к stream-one: при `session_placement` header/query/cookie и `seq_placement: path` (дефолт) download-GET шёл на `/up`, сервер сверяет префикс `/up/` → 404 на каждом dial; теперь правило для всех запросов, размещения вне пути оставляют путь как в конфиге (SPEC 002 §9). (3) h2-транспорт без `IdleConnTimeout`: ClientConn с висящим запросом на вытесненном из пула соединении (fresh-пробы SPEC 139 к молчащему узлу, `Close` packet-up во время POST) не закрывался никогда — теперь 300 с как у Xray, транспорт собирается в `http2.go`. (4) `h_keep_alive_period: 0` на HTTP/2 уходил как `ReadIdleTimeout 0` = без пингов; теперь 45 с (`ChromeH2KeepAlivePeriod`), отрицательное — выкл, как на HTTP/3. (5) Без `User-Agent` на провод шёл `Go-http-client/2.0`, на packet-up POST — `Content-Type: application/octet-stream`; теперь набор Chrome fetch() как `TryDefaultHeadersWith(header, "fetch")` (UA с версией от даты, client hints, `Sec-Fetch-*`, `Priority`, `Cache-Control`/`Pragma`, `Accept`), пользовательские заголовки не перезаписываются, `User-Agent: golang` оставляет дефолт net/http, другой UA — verbatim; `Content-Type` с POST снят. (6) `baseURL` ставил путь через `URLSetPath`: `/a%2Fb/` уходил как `/a/b/`, `/100%/` — ошибка парса; теперь путь буквальный, как у Xray. Тест на каждую находку (`audit_test.go`), `TestSessionPlacement/query` переведён на слэш; `-race` чистый; апстримных файлов ноль. В поле не прогонялось.
- 🧰 **lx-ci:** `dns/transport/group` добавлен в race-шаг SPEC 139 — тесты DNS-группы до этого не шли ни в одном шаге.
- 🧰 **Сверка зависимостей (раннбук §2a)** — как в lx.24.

#### v1.14.4-lx.24

Стабильный релиз после `v1.14.3-lx.23`, промоут rc-линии `lx.24` (rc.1–rc.3) плюс правки после rc.3. **База — sing-box `v1.14.4`**, `upstream/stable` `c005f3530`, дрейф 0. Форк-сабмодули, тулчейн и зависимости с rc.3 не менялись: dry run релизной сборки прогнан перед rc.3, rc.3 собран `lx-release` зелёным. Две темы: проверка соединения (SPEC 139, релизы 1 и 2) и синк апстрима до `v1.14.4` (SPEC 140). Пользовательские ноты — `docs-lx/releases/v1.14.4-lx.24.md`.

- 🆕 **`StartConnectionTest` (SPEC 139, issue #59, LxBox#176)** — подробности по rc в секциях rc.1 (протокол, стадии, CLI, libbox), rc.2 (полный ответ `app_dns`), rc.3 (выводы §6, `fresh` на вложенных уровнях, стадии REALITY / WG / MASQUE / TrustTunnel, правило корня). После rc.3:
  - **Редирект — это ответ.** HTTP-клиент проверки больше не идёт по 3xx (`CheckRedirect` → `http.ErrUseLastResponse`), у стадии `http` атрибут `location`. Полевой случай LxBox на rc.3: `https://ya.ru` → 302, второй маршрутизированный dial отбит правилом «одно соединение на проверку», а ошибка копирования после обмена в `onRouteClosed` ставила `pathFailed` → `http` SKIPPED, `http_status=0`, корня нет. Теперь `onRouteClosed` считает обрывом пути только ошибку до поднятого первого хопа (`dialFinished`). Тесты: `TestStartConnectionTest_RedirectNotFollowed_LX` (через узел), подтест стенда `RedirectIsTheAnswer` (через роутер).
  - **DoH и DoH3 под `fresh`** идут через одноразовый клиент (`HTTPSTransportWrapper` / `http3.Transport`), закрытый после обмена; стадия `dns` — `connection=new`, `pool=detached`. Таймаут под `fresh` не сбрасывает боевой клиент. Цена мержа: по две `// lx: SPEC 139` в `dns/transport/https.go` и `dns/transport/quic/http3.go`, логика в `https_fresh_lx.go` и `quic/http3_fresh_lx.go`. `dns/transport/quic` добавлен в race-шаг lx-ci.
  - **`wg_handshake` несёт `detour`** — тег detour'а endpoint'а из `Dependencies()`.
  - **Hysteria2/TUIC изнутри — не планируется** (SPEC §7): соединение долгоживущее, классификация ошибки покрывает частые случаи, видимость потребовала бы форка sing-quic.
  - Проверено под `-race`: `daemon`, `protocol/wireguard`, `dns/transport`, `dns/transport/quic`, стенд `lx-test/conntest`. Правки после rc.3 на устройстве не прогонялись; issue #59 открыт до прогона на устройстве.
- 🧰 **Синк `upstream/stable` до `v1.14.4` (SPEC 140)** — см. rc.3: роутер разворачивает группы сам, наш urltest остановлен на группе (`resolveOutboundLx`), сабмодули `wireguard-go` `7188e15`, `sing-tun` `1cb218d`.
- 🐛 **Гонка на `selectedOutboundTCP/UDP` urltest (хотфикс, реестр HOTFIXES)** — см. rc.1.
- 🧰 **Сверка зависимостей (раннбук §2a)** — как в rc.3: Go `go1.26.10` = stable, `CRONET_GO_VERSION` совпадает, NDK `r28c` против `r28` осознанно, `upstream.version` = `1.14.4`; алерты Dependabot (`grpc` < 1.83.2, `chi` < 5.4.0) не закрыты по той же причине.

#### v1.14.4-lx.24-rc.3

Кандидат после `v1.14.3-lx.24-rc.2`. **База — sing-box `v1.14.4`**, `upstream/stable` `c005f3530`, дрейф 0: синк 66 коммитов, отложенный на rc.1 и rc.2, закрыт (SPEC 140). Тулчейн и форк-сабмодули менялись — dry run релизной сборки прогнан перед тегом. Две темы: синк апстрима и релиз 2 проверки соединения.

- 🧰 **Синк `upstream/stable` до `v1.14.4` (SPEC 140).** Мерж `3ff086951`.
  - Апстрим теперь сам разворачивает группы в роутере (`metadata.OutboundChain`, `Selected(network)`, `AttachConnection`, `Now()` удалён) и отдаёт соединение конечному узлу. Наш urltest выбирает узел в `DialContext` во всех режимах: штрафы и переход на другой узел в том же соединении (SPEC 054), `round_robin` и sticky, failover. Поэтому роутер останавливается на urltest-группе (`resolveOutboundLx`) — поведение групп как в rc.2.
  - Регистрация Selector для `interrupt_exist_connections` (SPEC 064) снята в пользу апстримной; тесты 064 и дедлока вложенных селекторов (084) переведены и зелёные.
  - Список соединений по-прежнему показывает узел, а не группу (`displayChainLx`); detour-хвост (SPEC 017) — в `tracker_lx.go`.
  - Пауза WG применяется по текущему состоянию (апстрим `cc022098f`) внутри нашей асинхронной схемы SPEC 071, страж усыплённого устройства (SPEC 020) сохранён.
  - Ответ из кэша DNS, отклонённый правилами (новое в апстриме), виден в потоке DNS-запросов как `rejected (cached)`.
  - Форк-сабмодули: `wireguard-go` `7188e15` (сон учитывается в возрасте ключей и хендшейков, пауза вне замков таймеров), `sing-tun` `1cb218d` (апстрим закрыл реестр Windows 7, наш SPEC 130 упрощён).
- 🧰 **Сверка зависимостей (раннбук §2a).** Go `go1.26.10` = stable; `go`/`toolchain`, `CRONET_GO_VERSION` совпадают; NDK `r28c` против `r28` — осознанно; `upstream.version` = `1.14.4`; `require` отличается только нашими `grpc` v1.83.1 / `go-jose` v4.1.4 / `genproto` (lx.22). Алерты Dependabot (`grpc` < 1.83.2 — xDS-сервер, `chi` < 5.4.0 — `ClientIPFromXFF`) не закрыты: этот код не используется, а оба бампа тянут `golang.org/x/net` и `x/crypto` новее апстрима.
- 🆕 **Проверка соединения, релиз 2 (SPEC 139).** `.proto` и публичный API libbox не менялись.
  - **Выводы:** все 15 кодов §6 с уровнями `info` / `warning` / `problem` — зависимость от узла вне маршрута, резолв по правилам в контексте источника, цикл резолва, правила по адресу не вычислены, пакет вне VPN, fakeip (нет записи, адрес у другого домена, не сохраняется, пул оборачивается быстрее TTL, IPv6 без IPv6 у TUN), отклонённые HTTPS-запрос и QUIC, REALITY не признал клиента, обрыв после `NO_ACK`, частичное переиспользование.
  - **`fresh`** обходит кэш DNS на вложенных уровнях и берёт собственное соединение из пула DNS; переиспользованное соединение с DNS-сервером — стадия `connection` с `REUSED` и возрастом.
  - **Новые стадии:** `reality` (`accepted` / `dest_cert` / `invalid_cert`, дочерняя `tls`), `wake` и `wg_handshake` у WG/AWG, `quic` и `auth` у MASQUE и TrustTunnel; `reuse=uncontrolled` при `fresh` там, где модуль сам держит соединения (Hysteria, Hysteria2, TUIC, naive, AnyTLS, mux, gRPC, MASQUE, TrustTunnel).
  - **Корень:** сбой, который шаг сам пережил (MASQUE откатился с h3 на h2, TrustTunnel заменил протухшую сессию), больше не становится корневой причиной; `DEPTH_CONNECT` с поднятым первым хопом — без корня.
  - **fakeip:** `connectIP` из диапазона — `route` FAILED с атрибутом `fakeip=no_record`.
  - Границы (SPEC §7): собственный detour и lookup пира WG-endpoint'а, хоп Hysteria2/TUIC и соединения DoH/DoH3 в трассу не попадают.
  - Цена мержа: `dns/client.go` +2, `dns/transport/conn_pool.go` +11, по строке в `common/tls/reality_client.go`, `dns/transport/fakeip/store.go`, `protocol/wireguard/endpoint.go`.
  - Проверено под `-race`: юниты всех затронутых пакетов, стенд `lx-test/conntest` с новым узлом Hysteria2, сквозной REALITY-тест, независимое ревью диффа (четыре находки исправлены). На устройстве — нет.

#### v1.14.3-lx.24-rc.2

Кандидат после `v1.14.3-lx.24-rc.1`. База та же — sing-box `v1.14.3`, `upstream/stable` `d630fa94c`; дрейф по-прежнему отложен: `upstream/stable` впереди на те же 66 коммитов до `c005f3530` (`v1.14.4`), синк — отдельная задача перед стабильным `lx.24`. Тулчейн, зависимости и форк-сабмодули с rc.1 не менялись — dry run релизной сборки не требуется. Одна тема: стадия `app_dns` проверки соединения по полевому прогону rc.1 на LxBox v2.25.18-rc.1.

- 🆕 **`app_dns` отдаёт полный ответ DNS (SPEC 139, issue #59).** Только атрибуты, `.proto` и публичный API libbox не менялись.
  - **`answer` — по атрибуту на запись**, в порядке секции ответа, в формате представления без класса: `A 300 192.0.2.1`, `CNAME 300 youtube-ui.l.google.com.`, `HTTPS 300 1 . alpn="h2,h3" ech="…"`. Владелец пишется впереди, только когда отличается от запрошенного имени: после CNAME — `youtube-ui.l.google.com. A 300 142.251.154.119`. Значения SvcParam в кавычках, как печатает `dig`. Склеенный атрибут `answers` убран.
  - **`source`** — `network`, `cache` (с `cache_age` в секундах и `stale=true` для просроченного ответа, отданного на время фонового обновления) или `local` (fakeip и hosts: ядро ответило без запроса). Нет `source`, когда ответило само правило (`predefined`, `reject`).
  - **`authority` при NXDOMAIN/NODATA** — по атрибуту на запись секции authority в том же формате (`google.com. SOA 30 ns1.google.com. …`); TTL — тот, с которым отрицательный ответ лежит в кэше, min(TTL SOA, minimum).
  - Стадия `dns` при ответе из кэша (`REUSED`) несёт `cache_age` на любом уровне вложенности. Возраст = TTL, с которым запись положена в кэш, минус остаток её жизни; запись перечитывается только под трассой.
  - Цена мержа: две строки `// lx: SPEC 139` в `dns/client.go` (попадания в кэш в `beginExchange` и `questionCache`); логика в `dns/client_trace_lx.go`, `daemon/started_service_conntest_lx.go`, `common/lxtrace` (`Stage.Children`).
  - Проверено под `-race`: тест через настоящий DNS-роутер и клиент (UDP-сервер на loopback, CNAME-цепочка, NODATA, NXDOMAIN, fakeip, hosts), формула возраста на подложенной записи кэша, стенд `lx-test/conntest`. На устройстве — нет.

#### v1.14.3-lx.24-rc.1

Кандидат после `v1.14.3-lx.23`. База — sing-box `v1.14.3`, `upstream/stable` `d630fa94c`. **Дрейф отложен осознанно:** `upstream/stable` ушёл вперёд на 66 коммитов до `c005f3530` (`v1.14.4`: Go 1.26.10, бампы `sing`, `sing-tun`, `quic-go` mod.12, `sing-quic`, `sing-vmess`, `wireguard-go`, `tailscale`; фиксы «URL test failover for routed connections», «outbound group resolution and interruption for nested groups», «flow close racing with tracker attach», «WireGuard pause and sleep handling» и другие). Синк — отдельная задача по раннбуку §1–3 (сабмодули до ядра) перед стабильным `lx.24`; этот rc выпускается ради полевой проверки SPEC 139 на устройствах и роутере, не дожидаясь мержа. Тулчейн и зависимости с lx.23 не менялись — dry run релизной сборки не требуется. Одна тема: активная проверка соединения.

- 🆕 **`StartConnectionTest` — активная проверка соединения через весь конвейер ядра (SPEC 139, релиз 1; issue #59, LxBox#176).** Ядро выполняет настоящий запрос от имени источника (пакет, процесс, адрес устройства, inbound) и отдаёт потоком дерево стадий: DNS приложения → правило → группа → узел → его detour'ы → резолв адреса узла (потомок dial, со своим DNS-сервером и его detour'ом) → TCP → TLS → транспорт → HTTP. Глубина выбирается: только DNS (`DEPTH_DNS`), до выбора маршрута без соединений (`DEPTH_ROUTE` — закрывает оба вызова из #59: DNS через роутер и матч правила с развёрнутой цепочкой), до поднятого туннеля (`DEPTH_CONNECT`), до HTTP-ответа. Итог несёт корневую причину — самый глубокий сбой, остановивший конвейер, в том числе вне маршрута (мёртвый detour DNS-сервера, который резолвит адрес узла). Переиспользованное (кэш DNS, живое соединение пула XHTTP) помечается `REUSED` с возрастом, а не `OK` с нулём; протоколы без подтверждения (VLESS, VMess, Trojan, Shadowsocks) дают `proxy_header` `NO_ACK`, подтверждает только `first_byte`. Цикл резолва ловится сразу по предкам, не по таймауту. Проверка не меняет состояние групп (выбор selector'а, историю urltest, штрафы, деградацию failover, закрепления `round_robin`, счётчик ротации), все свои соединения закрывает по концу, включая соединение в пуле DNS-транспорта, и видна в списке соединений как `lx-connection-test`. Через роутер или напрямую через узел (`outboundTag`); `connectIP` вместо ответа DNS; `fresh` обходит кэш DNS и пул транспорта XHTTP; одновременно не больше 4 проверок, таймаут 15 с (потолок 60 с), тело до 256 KiB (потолок 1 MiB), потолок 512 стадий с признаком `stagesTruncated`. libbox: `NewConnectionTestRequest()` с сеттерами, `CommandClient.StartConnectionTest(request, handler)` с `OnStage`/`OnResult`/`OnError`, `Cancel()`; CLI `sing-box api connection-test <url>` с флагом на каждое поле. Словари стадий и выводов открыты: неизвестный `kind` клиент рисует как kind + subject + атрибуты. **Релиз 1 без выводов** (`findings` пусты): коды вроде `dependency_outside_route`, `fresh` на вложенных уровнях DNS, вердикт REALITY, стадии WG `wake`/`wg_handshake` и fakeip — релиз 2 по полевому опыту; протокол полон уже сейчас и в релизе 2 не меняется. Без `with_lx_command` — `Unimplemented`. Проверено на стенде `lx-test/conntest` под `-race` (критерии приёмки 1, 2 без вывода, 3, 8, 9, 10, 11), на устройстве и роутере — нет. Цена мержа: однострочные `// lx: SPEC 139` вызовы в `route/route.go`, `route/conn.go`, `common/dialer/{default,detour,resolve}.go`, `common/tls/client.go`, `protocol/wireguard/endpoint.go`, `dns/client.go`, `dns/router.go`, `dns/transport/conn_pool.go`, `protocol/group/urltest.go`; логика в `common/lxtrace` и `*_lx.go`; без трассы в ctx каждая вставка стоит одну проверку `ctx.Value`. ([SPEC 139](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/139-CONNECTION_TEST/SPEC.md), [отчёт](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/139-CONNECTION_TEST/IMPLEMENTATION_REPORT.md))
- 🐛 **Стадия `tls` у VLESS, Trojan, VMess, WS, gRPC, DoT и DoH не писалась:** `tls.NewDialer` звал `aTLS.ClientHandshake` напрямую, минуя `tls.ClientHandshake`. Путь handshake в `defaultDialer.dialContext` получил свою пару `// lx: SPEC 139`. Поведение без трассы не меняется.
- 🐛 **Гонка данных на `selectedOutboundTCP/UDP` группы urltest (хотфикс, реестр HOTFIXES).** `performSelectionUpdate` пишет поля под `updateAccess`, а `Select`/`Now`/`References` читают их без замка (апстрим); с lx.22 первый `update()` менеджера ссылок идёт в горутине (SPEC 136), и `References` ловит гонку на старте — стенд SPEC 139 под `-race` был красным на критерии 9. Поля теперь читаются через `selectedLx()` и пишутся через `setSelected*Lx()` под отдельным `selectedAccess sync.RWMutex`, читатели не ждут пробу failover под `updateAccess`. Условие снятия — апстрим защитит чтения замком или атомиком.
- 🧰 **lx-ci:** новый шаг `go test -race` для `common/lxtrace`, `common/dialer`, `daemon`, `experimental/libbox`, `dns`, `dns/transport`, `protocol/group`, `protocol/chain`, `transport/v2rayxhttp` и стенда `lx-test/conntest` — до этого `daemon/` и `experimental/libbox/` в lx-ci только `go vet`'ились. `common/tls` в шаг не включён: его собственный набор идёт минуты под `-race`, строки SPEC 139 там покрыты e2e-тестами `daemon`.
- 🧰 **Сверка зависимостей с `upstream/stable` (раннбук §2a).** Go `go1.26.8` против `1.26.10` у stable — отставание входит в отложенный синк; `go`/`toolchain` в `go.mod` и `CRONET_GO_VERSION` совпадают; NDK `r28c` против `r28` — осознанно (`lx:` в `lx-release.yml`); `upstream.version=1.14.3` против `v1.14.4` — база до мержа; `require` отличается нашими бампами `grpc` v1.83.1 / `go-jose` v4.1.4 / `genproto` (lx.22) и непринятыми бампами stable из тех же 66 коммитов. Форк-сабмодули с lx.23 не двигались.

#### v1.14.3-lx.23

Стабильный релиз после `v1.14.3-lx.22`, без rc-линии. База — sing-box `v1.14.3`, `upstream/stable` `d630fa94c`, дрейф 0 (сабмодули, `go.mod` и Go 1.26.8 с lx.22 не менялись; dry run релизной сборки не требуется). Три темы: `round_robin` обходит мёртвый слот пула (внешний вклад), восстановленный пре-пасс быстрого выключения, сторож закрытия с дампом горутин.

- 🐛 **Пре-пасс быстрого выключения (SPEC 030) был мёртв с `v1.14.0-lx.37` — восстановлен явным обходом endpoint'ов.** `box.Close` → `Router.QuiesceForShutdown` рассылал `DevicePause()` в расчёте, что каждый WG/AWG-endpoint в колбэке паузы сделает `device.Down()` и отпустит сокет до прохода закрытия. Апстримный `6364d9a5f` «Fix WireGuard endpoint stopping on device sleep» (2026-09-08) убрал реакцию транспортного endpoint'а на `EventDevicePaused` намеренно — WG живёт через сон устройства, SPEC 020 на это рассчитывает; у нас он с lx.37. С тех пор пре-пасс не закрывал ни одного сокета, каждый `device.Close()` ждал `stopping.Wait()` на своём `ReadFrom`, по одному. Регресс-тест лежал в `test/` (модуль не собирается) и не бегал; `endpoint_pause_dispatch_lx_test.go` проверял только диспетчеризацию через хук. Теперь `QuiesceForShutdown` обходит `EndpointManager.Endpoints()` и зовёт `adapter.ShutdownQuiescer.QuiesceForShutdown()` у каждого WG/AWG-endpoint'а: `closing` ставится сразу (все wake-пути отказываются), `device.Down()` идёт асинхронно под `pauseOpAccess` со штампом `pauseSeq` (контракт SPEC 071), устройство не закрывается — teardown остаётся за `Close`. Реакция на паузу — апстримная, без изменений. Регресс подтверждён красным тестом на живом устройстве (`TestQuiesceForShutdownClosesSocket`); стенд перенесён в `lx-test/startclose`; в lx-ci добавлен шаг `go test` для `transport/wireguard`, `protocol/wireguard`, `route` и стендов — апстримный `test.yml` на `lx` не срабатывает, и до сих пор эти пакеты лишь `go vet`'ились. CONSTRAINT про `6364d9a5f` — в FEATURE 005. Найдено при перечитывании путей закрытия по issue #50. ([SPEC 030](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md))
- 🔍 **Зависший stop сам пишет дамп горутин в лог (SPEC 030, issue #50).** Единственный репорт зависшей остановки на Android (~6 ч простоя) пришёл без дампа, а снять его клиент не успевает — система убивает сервис. Теперь, если закрытие endpoint'ов (SPEC 030) или весь `Box.Close` не вернулись за 20 с, ядро один раз пишет на уровне `Warn` полный `runtime.Stack` всех горутин кусками ≤ 3 КиБ по границам строк (чтобы logcat не обрезал), перед ним — теги endpoint'ов, ещё не вернувших `Close` (`not returned yet: [...]`), после — `completed after …`, если закрытие всё же завершилось. Закрытие сторож не прерывает и не ускоряет: это сбор доказательства для #50, не фикс. Быстрый stop в логе не меняется. Репортёру: прислать все записи `goroutine dump [i/M]` и строку `not returned yet` из лога ядра за минуту зависания. ([SPEC 030 §8](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md))
- 🐛 **`urltest` `round_robin`: мёртвый узел пула получал свою долю новых соединений весь простой, если живой замены нет (SPEC 138).** Полевой отчёт с роутера: пул 4 из 4 на двух серверах — простой одного сервера отправлял в него половину новых соединений, пул 3 из 4 — треть. Выбор теперь обходит слот, у узла которого нет history (последняя проба провалилась): с закреплением — ключи мёртвых слотов поровну расходятся по живым (по остатку хеша `hash / pool`) и возвращаются, как только узел ответит, ключи живых слотов не двигаются; без закрепления — ротация по живым слотам поровну; живых нет (холодный старт, тотальный простой) — как раньше. Пул, раскладка слотов, References и кэш достижимости не меняются; ошибка дайла пул по-прежнему не трогает. Обход начинается с провала пробы — до `interval` плюс таймаут пробы. Сигнал — общая history узла: несостоявшийся ручной тест задержки с коротким таймаутом или отказ дайла `least_test`-группы с тем же узлом тоже выводит его из ротации до ближайшего дотеста пула. На роутере (бэкпорт на v1.14.2-lx.11, пул 3 из 4) — 0 отказов с ~20 с простоя сервера против ~1/3 у стокового ядра весь простой. Одна строка в lx-блоке `urltest.go`, остальное в `urltest_balance_lx.go`. Внешний вклад: issue #53 и PR #54 от @tmmgn. ([SPEC 138](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-138))
- 🧰 **Сверка зависимостей с `upstream/stable` (раннбук §2a).** Go `go1.26.8` == stable; `go`/`toolchain` в `go.mod`, `CRONET_GO_VERSION`, `upstream.version` — совпадают; NDK `r28c` против `r28` — осознанно (`lx:`-комментарий в `lx-release.yml`); `require` отличается от stable только нашим бампом `grpc` v1.83.1 / `go-jose` v4.1.4 / `genproto/googleapis/rpc` из lx.22 (Dependabot). Форк-сабмодули с lx.22 не двигались. Тулчейн и зависимости не менялись — dry run релизной сборки не нужен.

#### v1.14.3-lx.22

Стабильный релиз после `v1.14.3-lx.21`, без rc-линии. База — sing-box `v1.14.3`, `upstream/stable` `d630fa94c`, дрейф 0 (сабмодули и зависимости с lx.21 не менялись, Go 1.26.8). Три темы: хуки жизненного цикла ядра в `lxd`, два хотфикса по полевым дампам — старт ядра ждал чужой mux-handshake (issue #49) и утечка закрытых Box'ов через masque `auto` (issue #52).

- 🐛 **masque `vhttp: auto`: закрытый Box оставался в памяти после каждого apply — GC-спираль на роутере (SPEC 137, issue #52).** Роутер владельца после 6,2 дня работы `lxd`: CPU 94 % на обоих ядрах при нулевом трафике, `heap_inuse` 227 МБ у `GOMEMLIMIT=200MiB`, 1,96 млн GC; снятие узлов из конфига и Stop/Start ядра не помогали. В куче ≈ 40 TUN'ов (GRO-таблицы sing-tun 72 МБ) при одном живом read-loop и 61 горутина `masque.(*Outbound).connect.func2.1` без единой `connectH3`: ветка «h3 отказал до таймера → h2 поднялся» звала `drainH3()` на уже потреблённый `h3Done`, дренаж ждал пустой канал вечно, его замыкание держало `Outbound` → `o.ctx` → весь закрытый Box (TUN, WG-устройства, NAT). Теперь дренаж только для ноги, которая ещё не отвечала (`!h3Returned`); тест `TestAutoFastH3FailureThenH2LeavesNoGoroutine` красный до правки, зелёный после. Код с lx.27 (SPEC 074). После рестарта процесса на том же конфиге: куча 108 МБ, CPU 6 %. `GOMEMLIMIT` инсталлятора не меняется. ([SPEC 137](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/137-MASQUE_DRAINH3_LEAK/SPEC.md))
- 🐛 **`Box.Start` стоял 10–16 с на стадии `Started`: `ReferenceManager.Start` ждал мьютекс sing-mux, занятый URL-тестом (SPEC 136, issue #49).** Апстримный `ReferenceManager.Start` синхронно вызывает `update()` → `SetKeepIdleConnections(false)` неиспользуемому mux-outbound'у → `Client.CloseIdleConnections` → `c.access.Lock()`; замок держит URL-тест с `PostStart`, потому что `Client.offer` не отпускает `access` на весь сетевой dial. Первый `update()` теперь уходит в горутину перед `loop()`, `update` остаётся однопоточным (`// lx: SPEC 136` в `route/reference.go`); юнит red/green + `-race`. ([SPEC 136](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md))
- ✨ **lxd: хуки жизненного цикла ядра — `<state_dir>/hooks/{pre_start,post_start,post_reload,post_stop}` (SPEC 135, FEATURE 014).** Ключ `hooks` в `daemon.json` (`enabled`, `timeout_seconds`, `unsafe_skip_owner_check`); демон создаёт каталог и заготовки на каждом старте, нетронутая заготовка = «не настроено». Скрипт получает факты о ядре в окружении (`LXD_EVENT`, `LXD_REASON`, `LXD_CLIENT`, `LXD_CONFIG_SHA`, `LXD_TUN_ADDRESS`/`LXD_TUN_INTERFACE`/`LXD_TUN_MTU`/`LXD_TUN_AUTO_ROUTE` и `_PREV`, `LXD_ERROR`); `pre_start` fail-closed, `post_*` идемпотентные; `post_stop(fatal)` после провального старта, `post_reload(rollback)` после отката; `hooks/core_snapshot.json` пишет демон → `post_stop(recover)` при загрузке после аварийного выхода. Синхронно, вывод в `<каталог лога>/hooks/<event>.log`, таймаут → `SIGKILL` группе, `flock` против гонки старого и нового демона под procd, root-owned гейт перед каждым запуском; `hooks` в `GET /admin/status`. Один `// lx:` аксессор `InterfaceName()` на tun-inbound. Инсталлятор OpenWrt ставит `term_timeout 30`. Главный сценарий — системный DNS на tun и обратно, политика у админа (issue #12). Unix; на Windows ключ игнорируется с WARN. ([SPEC 135](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/135-LXD_HOOKS/SPEC.md))

#### v1.14.3-lx.21

Стабильный релиз после `v1.14.3-lx.20`, без rc-линии. База — sing-box `v1.14.3`, `upstream/stable` `d630fa94c`, дрейф 0 (сабмодули и зависимости с lx.20 не менялись, Go 1.26.8). Три темы: TrustTunnel (outbound и inbound), роутерные сборки `linux-386`/`linux-riscv64` и UPX-копии для маленького overlay с поддержкой в `lxd update` и установщике OpenWrt.

- ✨ **trusttunnel: outbound и inbound протокола AdGuard TrustTunnel — в бинарях (SPEC 133/134, FEATURE 018, #46).** HTTP/2 поверх TLS или HTTP/3 поверх QUIC, прокси-`CONNECT` с Basic-авторизацией; TCP — `CONNECT host:port`, UDP — кадры `CONNECT _udp2`, `_check`. Два слоя: ядро протокола `transport/trusttunnel/` (клиент и сервер, H3 под `with_quic`, без импортов sing-box — годно к выносу) и адаптеры `protocol/trusttunnel/`; опции `option/trusttunnel.go`, регистрация `include/trusttunnel{,_stub}.go`, помеченные блоки `// lx:begin trusttunnel` в `include/registry.go` и `constant/proxy.go` (`TypeTrustTunnel`, подпись «TrustTunnel»), глобальный `lx.trusttunnel.idle_timeout`. Тег `with_trusttunnel` — в конце `LX_TAGS` (desktop + роутеры); в AAR (`sharedTags`) его нет. Сессия: одна на узел, без PING и keepalive, idle-teardown 5 мин без пакетов, stale-бюджет 3 с + одна пересборка, health check только по событиям. Преамбула H2 — SETTINGS `1:65536;2:0;4:6291456;6:262144` и `WINDOW_UPDATE 15663105` как у Chrome (окна через `http.HTTP2Config` + `http2.ConfigureTransports`); порядок параметров и `MAX_FRAME_SIZE 16384` остаются как в x/net, закреплено `TestHTTP2Preface`. Совместимость с официальными endpoint 1.1.0 и клиентом 1.1.11 снята на стенде `lx-test/trusttunnel/`; не сделано: ICMP, правила `client_random`, проверка на живом VPS. ([SPEC 133](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/133-TRUSTTUNNEL_OUTBOUND/SPEC.ru.md), [SPEC 134](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/134-TRUSTTUNNEL_INBOUND/SPEC.ru.md), [FEATURE 018](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/018-TRUSTTUNNEL/FEATURE.ru.md))

- 🖥️ **Сборки `linux-386` и `linux-riscv64`.** Обе входят в `build_linux_musl` по апстримному рецепту `linux-*-musl` (`GO386=sse2`); cronet поставляет `linux_386_musl` и `linux_riscv64_musl`, так что NaïveProxy на этих роутерах остаётся. Зеркало тулчейна получило те же две ноги.
- 🗜️ **UPX-копии `*.upx.tar.gz` для `linux-arm64` и `linux-mipsle-softfloat`** — для роутеров с маленьким overlay и без USB: ~17 МБ на флеше вместо 75–90 МБ ценой RAM и более долгого старта. Шаг необязательный внутри musl-ног: UPX 5.2.1 закреплён sha256, упакованный бинарь обязан отработать `version` под qemu-user до попадания в `dist/`, `continue-on-error` не даёт провалу UPX сорвать релиз. Копии режутся на каждом теге, включая rc: упаковка добавляет 40–66 с к ногам в ~4 мин параллельно с AAR (~10 мин), стенка времени не растёт.
- 🔄 **`lxd update` оставляет сжатый бинарь сжатым и проверяет место под новый.** Бинарь с магией загрузчика UPX в первых 4 КиБ обновляется на `sing-box-<ver>-<platform>.upx.tar.gz`; если копии в релизе нет (шаг CI необязательный), берётся обычный архив, и об этом пишется. Проверка свободного места раньше шла только против работающего бинаря: упакованные 17 МБ проходили, архив скачивался, а запись 75–90 МБ падала на полном overlay; теперь проверка идёт и против размера из tar-заголовка до первого байта. `/admin/info` отдаёт `packed`, чтобы клиент («Скачать ядро» в лаунчере) не тянул на маленький overlay обычный архив в 4–5 раз больше (Leadaxe/singbox-launcher#146). ([SPEC 129](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/129-LXD_UPDATE/SPEC.md))
- 🔧 **Самопроверка `lxd` при старте — только macOS и Windows (SPEC 132, #40).** На Linux проверка не могла ничего отвергнуть (она ключуется на метках launchd), а её WARN называл launchd и несуществующий там `--service=copy`; на прошивках с world-writable `/` ни один путь её не проходил. Linux и остальные платформы проверку пропускают.
- 📦 **Установщик OpenWrt 1.3.** `uname -m` `i686` → `linux-386`, `riscv64` → `linux-riscv64`; порог предупреждения о месте поднят под бинарь 75–90 МБ (было 50 МБ под ~41 МБ) и учитывает место уже установленного бинаря; `SHA256SUMS` забирается до архива; при менее чем 100 МБ свободных и наличии `.upx`-копии для архитектуры установщик предлагает её (по умолчанию да).
- 🐛 **`ProxyDisplayName` для `chain` отдаёт «Chain», а не «Unknown».** Через него идут `type` в Clash API и `Libbox.ProxyDisplayType`; для `TypeChain` не было `case`. Двухстрочный `lx`-блок в `constant/proxy.go` записан в SPEC 073.
- 📝 Документация: urltest — failover оставляет деградировавший узел (SPEC 126); страница донатов с криптоадресами, ссылка из README.

#### v1.14.3-lx.20

Стабильный релиз после `v1.14.3-lx.19`, без rc-линии. База — sing-box `v1.14.3`, `upstream/stable` `d630fa94c`, дрейф 0 (сабмодули и зависимости с lx.19 не менялись, Go 1.26.8). Одно изменение — прогресс скачивания в `lxd update`, запрос из окна Service лаунчера.

- ✨ **`lxd update` пишет прогресс скачивания.** После `downloading <asset>` тело ответа молча уходило в распаковку, и в окне Service лаунчера строка висела без движения всю закачку (на роутере — десятки секунд). Теперь тело обёрнуто в считающий reader: не чаще раза в секунду (`progressInterval`) печатается `update: downloading <asset>: 3.2 / 14.1 MiB (23%)`, итог — из `Content-Length` (у GitHub-ассетов есть; нет — только байты). Раз в секунду, а не на каждый процент: лог — файл, который демон отдаёт хвостом и лаунчер опрашивает раз в секунду, `\r` в нём не работает; на 15 МиБ выходит десятки строк. `fetch` в `updateEnv` возвращает ещё размер, часы — `now` (тесты подставляют свои). Тест `TestDownloadProgress`. ([SPEC 129](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/129-LXD_UPDATE/SPEC.md))

#### v1.14.3-lx.19

Стабильный релиз после `v1.14.3-lx.18`, без rc-линии. База — sing-box `v1.14.3`, `upstream/stable` `d630fa94c`, дрейф 0 (сабмодули и зависимости с lx.18 не менялись, Go 1.26.8). Один хотфикс по живому прогону `lxd update` lx.17 → lx.18 на RouteRich.

- 🐛 **`lxd update` из лаунчера откатывался: команда из `commands` наследовала fd TUN и держала интерфейс через рестарт службы (SPEC 128 §2.3).** Живой прогон lx.17 → lx.18 на RouteRich 2026-10-13: оба исправления SPEC 129 §2.6 отработали и всё равно `… is up but the core did not start: … TUNSETIFF: device or resource busy, rolled back`. Держал `lxd-tun0` не старый демон, а сам `update`: порождённый демоном detached-процесс получает копию таблицы дескрипторов, sing-tun открывает `/dev/net/tun` без `CLOEXEC`, и ядро держит интерфейс, пока открыта последняя копия — то есть пока `update` ждёт в шаге 8b, дольше 10 с ретрая демона. Теперь перед порождением любой команды (и перед `check` в apply) демон ставит `FD_CLOEXEC` всем своим дескрипторам выше stderr (`/proc/self/fd`; без `/proc` — перебор до soft-лимита, не выше 65536): в самом демоне ничего не закрывается, флаг срабатывает только на `exec` в потомке. Правка в lxd, не в форке sing-tun — до fd добирается только `commands`. Тесты `TestMarkInheritableCloseOnExec`, `TestCommandDoesNotInheritDescriptors`. **Переход с lx.17/lx.18 на эту версию кнопкой невозможен** — порождает ещё старый демон: один раз `stop` ядра → `update` → `start` из лаунчера (ядро остановлено, копировать нечего; после рестарта run-state `stopped`, `start` поднимает новое ядро) либо `sing-box lxd update` по SSH. ([SPEC 128](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/128-LXD_COMMANDS/SPEC.md), [SPEC 129](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/129-LXD_UPDATE/SPEC.md))

#### v1.14.3-lx.18

Стабильный релиз после `v1.14.3-lx.17`, без rc-линии. База — sing-box `v1.14.3`, `upstream/stable` `d630fa94c`, дрейф 0 (сабмодули и зависимости с lx.17 не менялись, Go 1.26.8). Одно изменение схемы конфига masque.

- 🧹 **masque: снят устаревший ключ `network` (SPEC 131, обещано SPEC 062).** С lx.26 версия HTTP задаётся `vhttp`, а `network` жил алиасом с предупреждением (на любом другом outbound `network` — список tcp/udp, то есть обратный смысл). Поле удалено из `option.MASQUEOutboundOptions` и из `resolveLegacyOptions`; конфиг с `network` у masque теперь не разбирается — `unknown field "network"`, лечение — переименовать в `vhttp` (значения те же). LxBox и лаунчер пишут `vhttp` с lx.27, лаунчер мигрирует сохранённые URI. Плоские TLS-алиасы (`sni`, `skip_cert_verify`, `fragment*`) не тронуты — по-прежнему с предупреждением `masque-legacy-fields`. ([SPEC 131](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-131), [SPEC 062](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-062))

#### v1.14.3-lx.17

Стабильный релиз после `v1.14.3-lx.16`, без rc-линии. База — sing-box `v1.14.3`, `upstream/stable` `d630fa94c`, дрейф 0 (сабмодули и зависимости с lx.16 не менялись). Один хотфикс по живому прогону `lxd update` на RouteRich.

- 🐛 **`lxd update` / рестарт под procd: ядро не поднималось после подмены бинаря (SPEC 129 §2.6).** Живой прогон lx.15-test128 → lx.16 на RouteRich: `/etc/init.d/sing-box-lxd restart` стартует новый процесс раньше, чем старый отпустил `lxd-tun0`, новое ядро получало `TUNSETIFF: device or resource busy` и демон уходил в `staying up` без VPN; update смотрел только на `running` у procd и честно вернул `done`, VPN лежал ~80 с до ручного restart. Два исправления: (1) загрузка демона повторяет старт каждые 500 мс до 10 с, пока ошибка — `EBUSY` (чинит и обычный `restart`); (2) шаг здоровья update после `running` у init ждёт `started` у `GET /admin/status` до 20 с — `fatal` или `idle` всё окно = провал здоровья с откатом (выход 2, текст `… is up but the core did not start: <last_error>`), проба без ответа — не вердикт (`core status unknown`, выход 0), пробы нет — `core status not checked: <почему>`. Для этого `GET /admin/status` стал ещё и операторским маршрутом (loopback + секрет без сертификата; пин для остальных не изменился). ([SPEC 129](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/129-LXD_UPDATE/SPEC.md))

#### v1.14.3-lx.16

Стабильный релиз после `v1.14.3-lx.15`, без rc-линии. База — sing-box `v1.14.3`, `upstream/stable` `d630fa94c` (влит один коммит — сборка Wayland-трея Linux-клиента в `build.yml`, на ядро не влияет), дрейф 0. Срез 12.10.2026.

- 🐛 **Windows 7: ядро с `lx.14` не стартовало — `watch registry key …\Tcpip\Parameters\Interfaces: The parameter is incorrect` (issue #38).** Апстримный sing-tun `bca4bf0` (пришёл с синком v1.14.3) следит за DNS-ключами реестра через `RegNotifyChangeKeyValue` с `REG_NOTIFY_THREAD_AGNOSTIC` — флагом Windows 8+; Win7 отвечает `ERROR_INVALID_PARAMETER`, ошибка фатальна для `NetworkUpdateMonitor.Start`. Форк `submodules/sing-tun` (`monitor_windows.go`, `// lx: SPEC 130`): на `ERROR_INVALID_PARAMETER` регистрация повторяется без флага, решение запоминается; без флага уведомление живёт, пока жив поток-регистратор, поэтому все регистрации идут в горутине цикла под `runtime.LockOSThread()`. На Win8+ флаг принимается с первой попытки. Проверка на Win7 — за репортёром. ([SPEC 130](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC/SPEC.md))
- ✨ **`sing-box lxd update` — самообновление ядра на Linux; кнопка Update в лаунчере.** Обновить ядро на роутере значило SSH: угадать ассет, скачать, сверить, остановить, подменить, запустить. Теперь бинарь делает это сам, зная то, чего скрипт не знал: свой путь (`os.Executable`), версию, релизный ассет (`platform` из 127 — `linux-armv7`, `linux-mipsle-softfloat`) и init хоста. `SHA256SUMS` последнего stable (`--prerelease` — новейший через API) даёт версию, имя и сумму одним запросом; та же версия — `already up to date`, установленная новее — отказ (даунгрейда нет); место ≥ размер × 1.1; архив льётся потоком в `<бинарь>.new` на той же ФС (sha256 → gunzip → tar, только запись `sing-box`, ничего в `/tmp`), сумма сверяется после записи; `new version` и `new check -c last_good.json`; `link(.old)` + атомарный `rename` — без `ETXTBSY`; рестарт через `detectInit` (`procd`/`systemd`/`openrc`, `--service` для другого имени); 15 с ожидания + 3 с стабильности, иначе откат (выход 2). Провал самой команды restart или нераспознанный init — бинарь остаётся, выход 0 с просьбой перезапустить. `--dry-run`, `--no-restart`; прокси — `HTTPS_PROXY`/`ALL_PROXY`; репозиторий зашит (якорь доверия). Код по сети не качается. `sing-box version` печатает `Platform:` / `Init:` / `Update:` (одна `// lx:`-строка-хук в `cmd_version.go`). Инсталлятор OpenWrt пишет `"commands": {"update": "$BIN lxd update"}`. Shell-скрипт (локальный, с raw-ветки, ассетом релиза) отвергнут. ([SPEC 129](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/129-LXD_UPDATE/SPEC.md))
- ✨ **`daemon.json` `commands`: именованные root-команды, которые лаунчер запускает по имени — обслуживание машины без SSH.** Демон под root не исполняет код клиента (граница SPEC 100), поэтому обновить ядро или перезапустить службу из лаунчера было нельзя. Теперь оператор перечисляет команды на хосте — `"commands": {"update": "/usr/bin/sing-box lxd update"}` (имя `[a-z0-9][a-z0-9_-]{0,31}`, плохое имя или пустая команда — демон не стартует), а клиент выбирает из списка: `GET /admin/commands` (текст и последний исход), `POST /admin/commands/{name}` (`202`/`404`/`409`; тело — `400 "commands take no input"`: клиент не передаёт ничего), `GET /admin/commands/{name}` с хвостом лога 64 КиБ. Модель `sudoers`: барьер тот же, что у остальных admin-маршрутов (решение владельца — однородно, без исключений). Команда исполняется detached (`setsid`, `/bin/sh -c`): рестарт службы убивает демон, а не её; код выхода пишет обёртка, исход (`<каталог лога>/commands/<name>.{json,log,exit}`, на роутере tmpfs) читается из файлов — `done`/`running`/`lost` видны и после рестарта демона. Окружение — факты от демона: `LXD_PLATFORM`, `LXD_VERSION`, `LXD_INIT_SYSTEM`, `LXD_STATE_DIR`, `LXD_BIN`, `LXD_CLIENT`, дефолтный `PATH` под procd. Unix; на Windows ключ игнорируется с предупреждением. Аудит в лог с именем клиента. ([SPEC 128](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/128-LXD_COMMANDS/SPEC.md))
- ✨ **`GET /admin/info` отдаёт платформенную карточку: `goos`, `goarch`, `platform`, `init_system`, `service`.** Лаунчер брал платформу машины из записи, введённой руками (дефолт `linux/amd64`; запись роутера владельца так и осталась `amd64` при реальном `aarch64` — «Download core» скачал бы чужой бинарь), а init-систему просил выбрать в окне Service. Теперь `goos`/`goarch` — `runtime` самого бинаря; `platform` — суффикс релизного ассета для его платформы (`linux-armv7`, `linux-mipsle-softfloat`, `windows-386-legacy-windows-7`) по `GOARM`/`GOMIPS` из build info — `GOARCH` один ассет для arm и mips не называет, а соглашение об именах живёт здесь, рядом с `lx-release.yml`; `init_system` — что за init на **хосте** (`procd` / `systemd` / `openrc` / `launchd` / `scm`, `""` — не распознан); `service` — запущен ли **этот процесс** под ним службой. Два поля вместо одного по решению владельца: демон, запущенный руками на systemd-хосте, отдаёт `systemd`/`false` — лаунчер видит, что службу можно установить, а единственная эвристика (`ppid 1` на linux) не трогает поле, по которому строятся рецепты. Детектор linux один для рецепта `--service` и для паспорта: `/proc/1/comm`, затем `/etc/openwrt_release`, `/run/systemd/system`, `/run/openrc` (новое: openrc). Считается раз при старте; поля есть всегда; `/admin/host` и `daemon.json` не тронуты. Тесты `TestDetectLinuxInit`, `TestDetectInitSystem`, `TestReleasePlatform`. ([SPEC 127](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/127-LXD_INFO_PLATFORM/SPEC.md))

#### v1.14.3-lx.15

Стабильный релиз после `v1.14.3-lx.14`, без rc-линии. База — sing-box `v1.14.3` (`upstream/stable` `7054cac51`), как у lx.14, дрейф 0. Срез 11.10.2026.

- 🧰 **Сверка зависимостей с `upstream/stable` (раннбук §2a).** Go `go1.26.8` == stable (вышел `go1.26.9`, stable на нём ещё не стоит — остаёмся); `go`/`toolchain` в `go.mod`, `CRONET_GO_VERSION`, `upstream.version`, JDK 17 — совпадают; NDK `r28c` против `r28` — осознанно (`lx:`-комментарий в `lx-release.yml`); `require` отличается от stable только нашим бампом `grpc` v1.83.1 / `go-jose` v4.1.4 / `genproto/googleapis/rpc` (пункт ниже); мажоры actions у нас не старше апстримных. Форк-сабмодули: wireguard-go и sing-tun содержат пины `go.mod`, utls — на `v1.8.7` плюс восемь коммитов, gvisor — снапшот `20260727.0-sing-box-mod.1`. Полная релизная сборка без публикации (dry run) — перед тегом.
- ⚡ **uTLS/REALITY-соединение больше не держит состояние рукопожатия до закрытия: −18…−25 КБ памяти на каждое живое соединение.** После рукопожатия utls оставлял в соединении ClientHello, приватные ключи key share (один ML-KEM-768 — 7,8 КиБ) и объекты расширений, хотя на TLS 1.3 больше их не читает. Теперь после успешного TLS 1.3-рукопожатия ядро обнуляет `HandshakeState` и `Extensions`, а новый метод `UConn.ReleaseHandshakeState` в форке utls (восьмой коммит, новый файл) — `clientHelloSpec` и ECH-контекст. ALPN транспорта подменяется в ClientHello один раз в первом `HandshakeContext` (флаг под мьютексом), а не на каждом вызове, как в апстримной обёртке, — повторный вызов не пересобирает ClientHello из освобождённых полей; провод не меняется. На TLS 1.2 состояние остаётся: браузерные пресеты включают ренегоциацию. Замер на 200 соединениях: Chrome 42,1 → 16,6 КБ, Firefox 36,1 → 18,4 КБ. Заметно на роутерах с сотнями–тысячами соединений. ([SPEC 122](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/086-UTLS_FORK/HISTORY.md#task-122))
- 🐛 **`fingerprint: "random"` и `"randomized"` могли до рестарта убить узлы REALITY к Xray ≥ v26.9.8.** Оба выбираются раз на процесс. `randomized` (`HelloRandomized`) решал гибридную группу `X25519MLKEM768` (0,71), гибридный шар (0,5) и ALPN (0,7) независимыми монетами: без шара новый Xray молча отвечает `reality verification failed`, без ALPN не поднимаются gRPC/XHTTP поверх h2 — с ними живо ~25 % процессов. Пул `random` включал `edge` и `ios` без гибрида — мёртв в 2 процессах из 5. Теперь `randomized` строится как `HelloRandomizedALPN` (как у Xray) с весами «гибрид в группах и в шарах всегда»; ClientHello несёт шары `X25519MLKEM768`, `X25519`, `P-256`, остальное (шифры, подписи, порядок и набор расширений, ALPS, padding) по-прежнему случайно, seed на процесс прежний. Пул `random` — `chrome`, `firefox`, `safari`. Одна `// lx:`-строка в конце `init` (`lxRandomFingerprints`), форк utls не тронут; стражи на 500 семенах и пул падают на старом поведении; `key_share: classical` для обоих по-прежнему вырезает гибрид. ([SPEC 123](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/086-UTLS_FORK/HISTORY.md#task-123))
- 🔒 **Зависимости: `google.golang.org/grpc` v1.79.1 → v1.83.1, `go-jose/v4` v4.1.3 → v4.1.4** — по алертам Dependabot на ветке `lx`. gRPC: GHSA-p77j-4mvh-x3m3 (critical, обход авторизации через `:path` без ведущего слэша), GHSA-vp52-pcj8-j9qc (OOM через фрагментацию DATA-фреймов HTTP/2), GHSA-2v4p-qf9q-27wj, GHSA-hrxh-6v49-42gf, GHSA-qc2q-p7wx-3px3; серверная сторона gRPC у нас живая — `lxd` (`daemon`) и `transport/v2raygrpc`. go-jose (транзитивно через `sing-cloudflared → go-oidc`): GHSA-78h2-9frx-2jm8, паника в JWE decryption. Апстрим на момент бампа сидит на тех же старых пинах — на синке принимать его версию, если она ≥. Алерты по `test/go.mod` (апстримный модуль, у нас не собирается — стенды в `lx-test/`) закрыты как «код не используется».
- ✨ **`urltest` `mode: failover` уходит с деградировавшего узла, а не только с мёртвого.** Раньше узел, отвечающий на пробу за секунды, удерживался до полного отказа. Теперь удерживаемый узел, ответивший больше чем в 2 раза медленнее лучшего соседа той же сети (по последней известной задержке соседа), сразу пробуется второй раз; если снова больше 2× — полный прогон, и группа переезжает на самого быстрого, только если он больше чем в 1,5 раза быстрее, иначе остаётся (просела сеть, а не узел — свежие задержки соседей гасят триггер на следующем тике). Строгий триггер и мягкий переезд не дают флапа. Ключа конфига нет; baseline-окно и `max_rtt` рассмотрены и отвергнуты (норма ползёт; абсолютный порог одинаково срабатывает на перегрузку и на смену Wi-Fi → LTE). Обычный тик — по-прежнему одна проба. ([SPEC 126](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-126))
- 🐛 **`urltest` пробовал узлы раз в 2×`interval`, а не в `interval` (`least_test` — все узлы, `failover` — удерживаемый).** Нефорсированный прогон пропускает узел с history моложе `interval`, а время в history ставится после ответа пробы — на следующем тике узел оказывался «моложе» на время пробы, и проба шла через тик: с дефолтом 3 мин — раз в 6 мин; переезд в `least_test` и обнаружение отказа в `failover` запаздывали вдвое. Теперь порог свежести тикового прогона — время с конца прошлого тикового прогона (кап `interval`, до первого прогона — `interval`): history прошлого тика свежей не бывает при любом размере группы, а свежая от ручного теста или тикера вложенной группы по-прежнему не дублируется. Тик, пришедший раньше чем через `interval/2` после конца прошлого тикового прогона, пропускается: прогон длиннее `interval` (сотни узлов с мёртвыми) больше не сменяется следующим встык из-за буферизованного тика — так было и в апстриме. Форсированные прогоны и `round_robin` не меняются. `least_test` теперь будит узлы вдвое чаще прежнего — ровно с той частотой, что задаёт `interval`. Тесты `urltest_tick_lx_test.go` падают до правки. ([SPEC 125](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-125))
- 🐛 **`lxd --service=install` и `--service=copy` падали на чистой macOS: нет `/Library/PrivilegedHelperTools`.** Каталог не входит в установку системы — его создаёт SMJobBless при первом root-помощнике, и на маке, где никто помощника не ставил (MacBook Pro 2016, macOS 12.7.6, lx.14), ядро отказывало с `exec dir … does not exist; it is part of macOS`. Так же падали кнопка Install и classic TUN лаунчера и `install-macos.sh`. Теперь install и copy создают последний компонент дефолта `root:wheel 0755` (`os.Mkdir`, явный chown 0:0, chmod 0755, повторная проверка цепочки) — то же, что `sudo mkdir -m 0755`; `/Library` должен существовать и проходить инвариант 100, существующий каталог проверяется как раньше и не «чинится», `--dry-run` печатает `would create`, status и uninstall каталог не создают; `--exec-dir` без изменений. Тест `TestServiceDefaultExecDirCreated`. ([SPEC 124](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/124-LXD_DEFAULT_EXEC_DIR_CREATE/SPEC.md))

#### v1.14.3-lx.14

Стабильный релиз после `v1.14.2-lx.13`, без rc-линии. База — sing-box `v1.14.3` (`upstream/stable` `7054cac51`), как у lx.13, дрейф 0. Два полевых репорта: issue #36 (XHTTP, query в `path`) и issue #37 (размер пакета над IP-туннелем). Срез 09.10.2026.

- 🐛 **XHTTP: `path` с query уходил на провод закодированным в путь — релеи на Cloudflare Workers отдавали 502 на сайты за Cloudflare (issue #36).** `NewClient` не делил `path` по `?`, `URLSetPath` кодировал его, и `"/?proxyip=149.56.109.62"` становился `:path = /%3Fproxyip=149.56.109.62/` (плюс завершающий слэш из 043). Релей edgetunnel читает `proxyip` из query (или из сегмента `/proxyip=…`), не видел его и оставался с дефолтом env — для CF-хостов это 502 через 20–60 с, не-CF ходили напрямую и работали; Shadowrocket и sing-box-extended шлют query как есть. Xray (`GetNormalizedPath`/`GetNormalizedQuery`) считает всё после первого `?` query запроса. Теперь `NewClient` режет по первому `?`, хвост хранится в `Client.query`, `baseURL()` ставит `u.RawQuery`; `setQuery` (сессия/seq/паддинг в query) уже добавлял параметры к существующим, отдельных сборок URL нет (все режимы, h1/h2/h3 — через `newRequest` → `baseURL`). Тесты `url_query_test.go`: stream-one `/?proxyip=…` → `RequestURI == "/?proxyip=…"`, packet-up `/base?x=1` → `/base/<sid>/<seq>?x=1`, сессия+seq в query рядом с пользовательским, паддинг в query, путь без `?` без изменений. Подтверждено автором репорта на релее (обход `path: "/proxyip=IP"` на lx.12 даёт `cdn-cgi/trace ip=149.56.109.62`); заодно показано, что голый VLESS-заголовок отдельным DATA-фреймом (без `sniff`) этот релей переживает — выравнивание с ожиданием первого payload у Xray не требуется. Парсеры ссылок лаунчера и LxBox срезают хвост `?…` у xhttp `path` на своей стороне (у лаунчера — правило реестра контракта, у LxBox — `xhttpFromMap` плюс то же правило реестра); правки подготовлены в обоих репо, выпускать только с ядром от этого тега. Upstream WS тоже шлёт `%3F`, но у WS-ветки Worker'а есть повтор «нет данных → переподключиться», поэтому там не проявлялось. ([SPEC 119](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/119-XHTTP_PATH_QUERY/SPEC.md))

- 🐛 **hysteria2 через `detour` на masque (WARP) молчал на IPv6-сервер, работал на IPv4 (issue #37).** quic-go внутри hysteria2 шлёт пакеты с UDP-payload 1280 байт: по IPv4 это IP-пакет 1308 байт, по IPv6 — 1328; оба не влезают в `mtu` 1280 туннеля, gvisor режет их на фрагменты, и WARP IPv4-фрагменты пропускает, а IPv6-фрагменты теряет. Замер на чистом канале 09.10.2026 (GL, WARP h3): при `mtu` 1280 по IPv6 проходит ≤ 1232 байт payload, при 1340 — ≤ 1280; порог там, где IPv6-пакет перестаёт помещаться в MTU туннеля. Прежде накладные под звеном вычитал только `chain` и только у туннелей; обычный `detour` не делал ничего, QUIC-прокси не выравнивались нигде. ([SPEC 120](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/120-MTU_ALIGN/HISTORY.md#task-120) §1)
- ✨ **`lx.mtu_align` — одно выравнивание MTU и размера пакета по пути для `chain` и `detour`.** Узел над IP-туннелем (через `detour`, группу под `detour`, транзитивный `detour`, звено `chain`) получает `mtu` (wireguard, masque) или `initial_packet_size` + `disable_path_mtu_discovery: true` (hysteria2, tuic, hysteria) под ёмкость узла снизу; ёмкость считается рекурсивно по типу (туннель — его эффективный `mtu`, tailscale — `system_interface_mtu`/1280, группа — min по членам на старте, узел с `detour` — транзитивно, прокси без уровня IP — без предела). Режимы `off` / `fill` / `clamp` (дефолт — контракт chain из 073: только понижать; явное значение, которое не влезает, в `clamp` понижается, в `fill` даёт предупреждение) и `except` — теги без правок; ключ принимает строку или объект `{"mode","except"}`. Для WARP по умолчанию hy2 получает 1232 (IPv6-сервер) / 1252 (IPv4), PMTUD off — quic-go умеет только искать вверх до 1452, по IPv4 пробы «проходят» фрагментацией. Накладные masque — 79/99 по семейству вместо оценки ≈ 90. Пре-пасс в `box_lx.go` правит типизированные опции до создания узлов — апстримные конструкторы hysteria2/tuic/hysteria читают их как раньше; `chain` перешёл на тот же пакет `common/lxmtu`. Каждое изменённое поле — Info-строка `mtu_align: <tag> <field> → <effective> (<причина>)`, предупреждения — Warn. Описание — [lx-block.ru.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lx-block.ru.md#lxdetourmtu_align--выравнивание-mtu-и-размера-пакета-по-пути).
- 🔧 **Внешний QUIC masque стартует с `InitialPacketSize` = `mtu + 51` (кламп 1200…1452; 1331 при 1280) вместо константы 1242.** quic-go считает бюджет датаграммы консервативно (`InitialPacketSize − 37` = 1205), а внутренний пакет 1280 с байтом context-id требует 1281; бюджет рос только по PMTUD (старт после подтверждения хендшейка, первая проба через 5 RTT) — окно ≈ 6 RTT после подъёма туннеля, в котором каждый внутренний пакет 1205…1280 байт отбивался `DatagramTooLarge` и молча пропадал. Берётся уже выровненный `mtu`, так что masque под WG получает согласованное значение; закрывает вопрос №8 из 110.
- 🔧 **ICMP Packet Too Big от masque называет фактический бюджет датаграммы** (минус context-id), а не константу 1280 — дефект из реестра 107; ниже 1280 не опускается (минимум IPv6).
- 🐛 **`vhttp: auto`: один быстрый отказ h3 больше не паркует WARP на h2 до рестарта** ([SPEC 121](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/121-MASQUE_AUTO_MEMORY_TTL/SPEC.md)). На стенде ~25 % подъёмов h3-туннеля к WARP падают сразу с `PROTOCOL_VIOLATION (remote)` и проходят повтором; память режима из 074 после такого сбоя запоминала h2 навсегда (до отказа h2). Теперь победа h2 помнится на окно по лестнице — 1 с, 10 с, 30 с, 5 мин, 10 мин, ступень за каждую следующую победу h2; победа h3 возвращает на первую ступень; подъём по памяти окно не продлевает. Один случайный отказ стоит один туннель на h2; постоянно закрытый h3 сходится к пробе раз в 10 мин.
- Апстримных файлов ноль: `common/lxmtu` (новый пакет без build-tag), `option/lx.go`, `box_lx.go`, `protocol/chain`, `protocol/masque`, `transport/masque/connectip`. Доки: lx-config §0/§4/§10/§13, protocols-transports §3.2, FEATURE 015 и 009.

#### v1.14.2-lx.13

Стабильный релиз, промоут `v1.14.2-lx.13-rc.1` плюс синк апстрима до `v1.14.3`: дельта от rc.1 — документация (результаты проверки на устройстве, статусы профилей) и мерж `upstream/stable`. База — sing-box `v1.14.3` (`upstream/stable` `7054cac51`), **дрейф 0**. Срез по подтверждению владельца 09.10.2026 после прогона rc.1 на LTE (CPH2411/Tele2) и на проводе; первый срез тега с базой `v1.14.2` удалён до публикации (Actions стояли на паузе) и перевыпущен с синком.

- 🐛 **Decoy `ip=quic` генерируется на каждый хендшейк, а не один раз на срок жизни endpoint'а.** Прежде `i1` запекался в CPS-блоб при создании endpoint'а, и перед каждым handshake initiation (старт, rekey каждые 120 с, пробуждение, реконнект) уходила байт-в-байт та же датаграмма с тем же DCID — хеш-сигнатура для DPI и постоянный идентификатор устройства. Теперь движок зовёт генератор перед каждым хендшейком (lx-хук `SetDecoyPacketsFunc` в форке wireguard-go `8a53421`) и шлёт свежий Initial с новыми DCID/SCID, random, key_share, раскладкой фреймов и шифртекстом. `dns`/`stun`/`sip` остаются статичным CPS с `<r>`-энтропией. ([SPEC 009](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) §3.1)
- 🐛 **`ib=chrome`/`firefox` слали TCP-ClientHello внутри QUIC Initial (с 18.06.2026, все релизы до этого).** uTLS-пресеты описывают TCP-ClientHello, а `SetTransportParameters` для пресетного ClientHello — заглушка: в decoy не было `quic_transport_parameters` (57), зато были TLS 1.2-шифры, GREASE-шифр и TCP-only расширения. Настоящий QUIC-сервер такой ClientHello отвергает. Исправлено профилями ниже.
- 🔧 **Профили `ib` перестроены в QUIC-ClientHello браузеров по захватам** (Chrome 133 — LxBox §618; Chrome 147 и Firefox 149 — `transport/wireguard/testdata/`, BSD-3 из wiresock-boringtun; тест паритета расшифровывает захваты и сверяет расширения и transport parameters). Статусы по прогону на устройстве 09.10.2026 (LTE, контроль — чистый WG не работает):
  - `chrome` — **device-verified** (LTE 1272 мс до хендшейка; провод 08.10 — 6/6 при контроле 0/3). `HelloChrome_155` без PQ key_share (~470 байт): три шифра TLS 1.3, 11 расширений Chrome в QUIC, transport parameters Chrome с `initial_rtt` и перемешанным порядком, GREASE-параметр 0–15 байт. Раскладка фреймов — копия `QuicChaosProtector` (quiche): 2–10 разрезов CRYPTO, 2–10 PING, PADDING размазан, Fisher–Yates; SCID пуст, pn_len 1, pn=1; один Initial 1250 байт. Снято правило «фрейм с offset 0 не первый» и фиксированные 6 фрагментов / 2 PING (LxBox §617: порядок фреймов проход не определяет).
  - `firefox` — **device-verified** (LTE 1227 мс). `HelloFirefox_148` без PQ (~665 байт) по захвату Firefox 149: три шифра в порядке NSS, 15 расширений в порядке захвата, группы без FFDHE, 13 transport parameters Firefox; заголовок neqo — SCID 3 байта, pn_len 2, случайный pn, пакет по размеру фреймов и нули после него до 1252; один CRYPTO, без PING.
  - `""`/`curl` — generic ClientHello ~294 байта, один CRYPTO плюс PADDING, pn=0; **device-verified** (LTE 1274 мс). Итог: к WARP проходят все однопакетные формы под MTU, содержимое ClientHello на проход не влияет.
  - GREASE-версия в `version_information` считается у нас (хелпер utls давал форму `?a?a?a?a` в 1 случае из 256).
- 🧪 **`ib=chrome-full` — Chrome 155 с ML-KEM в одном оверсайз QUIC Initial; экспериментальный, в клиентах (LxBox/лаунчер/UI) не реализуется.** Гибридный key_share `X25519MLKEM768` сохранён (ClientHello ~1.75 КБ), целиком в одном Initial ~1.9–2.1 КБ больше MTU (IP-фрагментация). Многопакетная инициация на пути к WARP давится (LxBox §618), поэтому один оверсайз-пакет. **На LTE не работает** (фрагменты не доходят) — только для стендов и путей, доносящих IP-фрагменты; против WireSock `amneziawg-proxy` на quinn — не проверялось. ([SPEC 009](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) §4)
- 🔧 **`ip=sip`: только INVITE, `i2` пуст.** Убран второй пакет `SIP/2.0 100 Trying` — ответ сервера в клиентском слоте. Явный пользовательский `i2` рядом с `ip=sip` больше не конфликт.
- 🔧 **`ip=dns`: EDNS без опций.** Убрана неизвестная EDNS-опция `0xFDE9` с 40 случайными байтами (наследие серверного S1-хвоста WireSock); запрос — заголовок, вопрос HTTPS и OPT с RDLENGTH 0, ~43 байта. На LTE 09.10.2026 `ip=dns` и `ip=sip` к WARP не поднимаются — к WARP проходит только QUIC-decoy; `dns`/`sip` — для серверов, отвечающих на такой decoy (WireSock proxy).
- 📝 Из кода и доков убрано объяснение «line-rate DPI парсит первый CRYPTO-фрейм как offset 0 и fail-open'ится» (опровергнуто §617); записано, что держит проход — валидный Initial с целым ClientHello в одном пакете под MTU. В EXAMPLES §3 — правило выбора `id`: домен decoy должен роутиться туда же, куда WG-endpoint (домен-роутинг по первому UDP-пакету на пути уводит весь 5-tuple).
- 🔄 **Синк апстрима до `v1.14.3`** (мерж `88c9b42e1`). После мержа SPEC 117 апстрим переписал `stable` force-push'ем: из 16 коммитов за merge-base новых три — «Reset network on DNS server changes» (darwin `systemconfig` + монитор libbox), «Exclude USB/IP from legacy macOS build», bump version; остальные 13 — уже влитые коммиты с новыми хешами, отличие одно: из «Use screen state to end device pause on iOS» апстрим убрал `RecordLockState` (у нас не используется — снят следом). Дерево = `lx` + `diff 3e21554de..upstream/stable`, lx-дельта побайтно прежняя. Форк-сабмодуль `sing-tun` → `4ebb772` (мерж апстримного `bca4bf029237` в lx-линию, патч SPEC 040 не задет); `upstream.version` = 1.14.3. Go 1.26.8, `go.mod`, cronet = stable. Проверка синка — сборка под `LX_TAGS` (darwin/windows/linux, компиляция android/ios), `lx-check`, тесты `experimental/libbox` и `sing-tun`; на устройстве синк не прогонялся.

#### v1.14.2-lx.13-rc.1

Пререлиз линии `v1.14.2-lx.13`. База — sing-box `v1.14.2` (`upstream/stable` `3e21554de`, как у lx.12); дрейф от апстрима не брался — релиз про decoy `ip=quic`. Форк-сабмодуль `wireguard-go` получил lx-хук `SetDecoyPacketsFunc`.

- 🐛 **Decoy `ip=quic` был статичным на весь срок жизни endpoint'а** (с появления 009): `i1` запекался в CPS-блоб при создании endpoint'а, и перед каждым handshake initiation — старт, rekey каждые 120 с, пробуждение, реконнект — уходила байт-в-байт та же датаграмма с тем же DCID (хеш-сигнатура для DPI, повтор Initial уже открытого соединения, постоянный идентификатор устройства). Теперь для `ip=quic` статичного `i1` нет: движок зовёт генератор перед каждым хендшейком (`SetDecoyPacketsFunc`, lx-хук в форке wireguard-go) и шлёт свежий Initial с новыми DCID/SCID, random, key_share, раскладкой и шифртекстом. `dns`/`stun`/`sip` остаются статичным CPS с `<r>`-энтропией. ([SPEC 009](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) §3.1)
- 🐛 **`ib=chrome`/`firefox` слали TCP-ClientHello внутри QUIC Initial (с 18.06.2026, все релизы).** uTLS-пресеты описывают TCP-ClientHello браузера, а `SetTransportParameters` uTLS для пресетного ClientHello — заглушка: в decoy не было расширения `quic_transport_parameters` (57), зато были TLS 1.2-шифры, GREASE-шифр и TCP-only расширения. Настоящий QUIC-сервер такой ClientHello отвергает (`rustls` в `amneziawg-proxy` WireSock отвечал бы `CONNECTION_CLOSE` вместо сертификата). На WARP не проявлялось (decoy там дропается молча); generic ClientHello (без `ib`) дефекта не имел. Исправлено профилями ниже. ([SPEC 009](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) §4)
- 🔧 **Профили `ib` перестроены в QUIC-ClientHello браузеров по захватам** (Chrome 133 — LxBox §618; Chrome 147 и Firefox 149 — `transport/wireguard/testdata/`, BSD-3 из wiresock-boringtun; тест паритета расшифровывает захваты нашим крипто и сверяет наборы расширений и transport parameters):
  - `chrome` — **device-verified на LTE 09.10.2026** (CPH2411/Tele2: контроль чистый WG не работает, `chrome` работает) и на проводе 08.10 (6/6 при контроле 0/3). `HelloChrome_155` без PQ key_share (ClientHello ~470 байт, Chrome с `PostQuantumKeyAgreementEnabled=false`): три шифра TLS 1.3, группы без GREASE, 11 расширений Chrome в QUIC (без `trust_anchors`, без GREASE-расширений и TCP-only `session_ticket`/`extended_master_secret`/`renegotiation_info`/`ec_point_formats`/`status_request`/SCT), `quic_transport_parameters` Chrome с `initial_rtt` (шлётся всегда) и перемешанным порядком, GREASE-параметр 0–15 байт. Раскладка фреймов — пошаговая копия `QuicChaosProtector` (quiche): 2–10 разрезов случайного CRYPTO в случайной точке, 2–10 PING, PADDING размазан, полный Fisher–Yates; SCID пуст, pn_len 1, pn=1; один Initial 1250 байт. Снято правило «фрейм с offset 0 никогда не первый» и фиксированные 6 фрагментов / 2 PING (LxBox §617: порядок фреймов проход не определяет). Полевой прогон с Мака 08.10 23:52: 6/6 на wartune.mail.ru и apteka.ru при контроле (чистый WG 0/3).
  - `firefox` — **device-verified на LTE 09.10.2026** (CPH2411/Tele2, при контроле чистый WG не работает). `HelloFirefox_148` без PQ (~665 байт) по захвату Firefox 149: три шифра в порядке NSS, 15 расширений **в порядке захвата** (у Firefox в QUIC есть `extended_master_secret`, `renegotiation_info`, `record_size_limit`; нет `ec_point_formats`, SCT, `session_ticket`), группы без FFDHE, 13 transport parameters Firefox; заголовок neqo — SCID 3 байта (= `initial_source_connection_id`), pn_len 2, случайный pn, QUIC-пакет по размеру фреймов и нули после него до 1252; один CRYPTO, без PING.
  - `""`/`curl` — generic ClientHello ~294 байта, один CRYPTO плюс PADDING, pn=0 (как раньше); **device-verified на LTE 09.10.2026**. Итог проверки на телефоне: проходят все однопакетные формы под MTU (`chrome`, `firefox`, `curl`), не проходит фрагментированный `chrome-full`.
  - GREASE-версия в `version_information` считается у нас (хелпер utls давал форму `?a?a?a?a` в 1 случае из 256).
- 🧪 **`ib=chrome-full` — Chrome 155 с ML-KEM в одном QUIC Initial (экспериментальный, в клиентах не реализуется).** Новое значение `ib` для `ip=quic`, только для стендов: тот же chrome-профиль, но гибридный key_share `X25519MLKEM768` сохранён первым (ClientHello ~1.75 КБ), целиком в одном Initial ~1.9–2.1 КБ больше MTU (IP-фрагментация на два пакета). Chrome шлёт такой ClientHello тремя Initial, но многопакетная инициация на пути к WARP давится (LxBox §618: все многопакетные формы, включая побайтовую копию живого Chrome, FAIL; одиночный Initial больше MTU проходил частично), поэтому один оверсайз-пакет. Проход зависит от IP-фрагментов на пути: **на LTE (CPH2411/Tele2, 09.10.2026) не работает** — профиль только для путей, доносящих фрагменты. ([SPEC 009](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) §3.1, §4)
- 🔧 **`ip=sip`: только INVITE, `i2` пуст.** Прежде вторым пакетом клиент слал `SIP/2.0 100 Trying` — ответ сервера в клиентском слоте (UAC такого не шлёт; серверная сторона WireSock отвечает на INVITE своим `100 Trying`). Явный пользовательский `i2` рядом с `ip=sip` больше не конфликт, проходит как есть.
- 🔧 **`ip=dns`: EDNS без опций.** Убрана неизвестная EDNS-опция `0xFDE9` с 40 случайными байтами (наследие серверного S1-хвоста WireSock, которого не шлёт ни один резолвер); запрос — заголовок, вопрос HTTPS и OPT с RDLENGTH 0, ~43 байта. Прогон на LTE 09.10.2026: `ip=dns` и `ip=sip` к WARP не поднимаются (как и в июне) — к WARP проходит только QUIC-decoy; `dns`/`sip` — для серверов, отвечающих на такой decoy.
- 📝 Из кода и доков (SPEC 009, `amneziawg-explained`, `protocols-transports`, EXAMPLES, README) убрано объяснение «line-rate DPI парсит первый CRYPTO-фрейм как offset 0, видит мусор и fail-open'ится» — опровергнуто §617. Записано, что держит проход: валидный Initial с целым ClientHello впереди потока. В EXAMPLES §3 — правило выбора `id`: домен decoy должен роутиться туда же, куда WG-endpoint (домен-роутинг по первому пакету UDP на пути уводит весь поток).

#### v1.14.2-lx.12

Стабильный релиз, сводящий линию `v1.14.2-lx.12-rc.1`…`rc.3`. База — sing-box `v1.14.2` + 26 коммитов (`upstream/stable` `3e21554de`), **дрейф 0**. Срез по подтверждению владельца после живой проверки rc.3; дельта от rc.3 — только документация (`lx-config` §3 как три режима `urltest`).

- ✨ **`urltest` `mode: failover`; ⚠️ `passive_check` удалён.** Третий режим группы: выбирается самый быстрый узел, и группа держится за него до отказа, даже если другой стал быстрее; каждый `interval` пробуется только он (одна проба вместо N). Не ответил на пробу — полный прогон и переезд на самый быстрый живой; дайл через него упал с «путь мёртв» (штрафы SPEC 054) — переезд без `Interrupt`. Ручной тест группы — всегда `force`: меряет всех и перевыбирает самый быстрый. `tolerance` не действует (предупреждение на старте), `balancer` — ошибка старта. Флаг `passive_check` из `least_test` удалён без периода совместимости: **конфиг с этим ключом не стартует** (неизвестное поле). ([SPEC 116](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-116))
- ✨ **Статус пиров WG/AWG — `GetWireGuardStatus(tag)`.** Унарный RPC: `endpointState`, `idleSinceSeconds` и `peers[]` (base64-ключ пира, текущий адрес — на сервере выученный из хендшейка клиента, время последнего хендшейка (`0` — не было), rx/tx). Вердикт «на связи» ядро не выносит, порог выводит приложение; секреты не отдаются, спящий узел не будится. Ошибки: `NotFound` / `InvalidArgument` / `FailedPrecondition`. `GetOutbounds` остаётся списком узлов (`GroupItem.peers` из rc.1 удалено, номер 7 зарезервирован; `endpointState`/`idleSinceSeconds` в `GroupItem` остались). libbox — `CommandClient.GetWireGuardStatus(tag).Peers()`; CLI — `sing-box api peers [тег]`. Руководство потребителя — [CONSUMERS.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/114-WG_PEER_STATUS/HISTORY.md#task-114-consumers). ([SPEC 114](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/114-WG_PEER_STATUS/HISTORY.md#task-114))
- ✨ **Путь к пиру Tailscale и `GetTailscaleStatus(endpointTag)`.** У `TailscalePeer` — `path` (direct / peer relay / DERP / none — вердикт ядра по выбору magicsock), `endpoint`, `peerRelay`, `derpRegionCode`, `lastHandshake`; у `TailscaleEndpointStatus` — `health` (предупреждения бэкенда). Унарный `GetTailscaleStatus` отдаёт свежий снимок того же вида, что поток `SubscribeTailscaleStatus`; поток остаётся событийным, без тика. libbox — `CommandClient.GetTailscaleStatus(tag)`, `TailscalePeer.Path` строкой, `Health()`; CLI — `sing-box api tailscale peers`. Руководство потребителя — [CONSUMERS.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/115-TAILSCALE_PEER_PATH_STATUS/CONSUMERS.md). ([SPEC 115](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.md))
- 🔧 **Синк `upstream/stable`: жизненный цикл компонентов на `adapter.Scope`.** Апстрим заменил `Start(stage)` + `Close()` на `Start(stage, scope)` с очисткой через `scope.Add`; у менеджеров нет `Close`/`Remove`, `LegacyStart` удалён. Наши швы перенесены: параллельное закрытие WG-endpoint'ов (SPEC 030) — свой scope на endpoint; `Close` WG-endpoint'а (сон, ленивая сборка, ручное выключение — SPEC 020/070/097/106) и остановка idle-тика регистрируются в scope; `chain` и `masque` переведены на новый интерфейс (со старыми `Start()`/`Close()` менеджеры их бы молча не запускали и не закрывали). Остальное из апстрима: `Fix usage and cache files overwritten when loading fails`, `Move auto-redirect and bridge index allocation out of constructors`, `tailscale: Fix SSH auth banners never sent`, `tun: Fix inconsistent DNS mode behavior without auto_route`, `Add roothide package to iOS jailbreak release`. ([SPEC 117](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-117))
- 📌 **Форк-сабмодуль `sing-tun` `29219b8`**: мерж sagernet `0e9e4a586ece` («Disable DNS mode by default without auto route») поверх lx-линии, дельта форка (self-heal `acceptLoop`, SPEC 040) без изменений. Модули: `sing-quic` → `75c3ac4fa12b`, `sing-cloudflared` → `c1255ae368f2`. Go 1.26.8, `go.mod`, cronet, JDK = stable; NDK r28c осознанно.
- 📝 SPEC 113 (Tailscale `TS_DEBUG_ALWAYS_USE_DERP` + Rebind) — не планируется, только документация.
- ℹ️ Известно, не чинится: при остановке ядра с `services: [{type: api}]` в лог пишется `close service/api[0]: use of closed network connection` — дефект апстрима (двойное закрытие listener'а в `service/api`), воспроизводится на чистом `upstream/stable`, на работу не влияет.

#### v1.14.2-lx.12-rc.3

Пререлиз линии `v1.14.2-lx.12`. База — sing-box `v1.14.2` + 26 коммитов (`upstream/stable` `3e21554de`), **дрейф 0** — отложенный в rc.1 и rc.2 синк закрыт.

- 🔧 **Синк `upstream/stable`: жизненный цикл компонентов на `adapter.Scope`.** Апстрим (`Refactor lifecycle to scoped cleanup`, `Remove unimplemented hot reload from managers`) заменил `Start(stage)` + `Close()` на `Start(stage, scope)` с очисткой через `scope.Add`; у менеджеров больше нет `Close`/`Remove`, `LegacyStart` удалён. Наши швы перенесены: параллельное закрытие WG-endpoint'ов (SPEC 030) — через собственный scope на каждый endpoint; наш `Close` WG-endpoint'а (сон, ленивая сборка, ручное выключение — SPEC 020/070/097/106) регистрируется в scope; остановка idle-тика — тоже. `chain` и `masque` переведены на новый интерфейс: со старыми `Start()`/`Close()` апстримные менеджеры их бы молча не запускали и не закрывали; звенья цепочки стартуют и закрываются через свой scope. Остальные коммиты: `Fix usage and cache files overwritten when loading fails`, `Move auto-redirect and bridge index allocation out of constructors`, `tailscale: Fix SSH auth banners never sent`, `tun: Fix inconsistent DNS mode behavior without auto_route`, `Add roothide package to iOS jailbreak release`. ([SPEC 117](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-117))
- 📌 **Форк-сабмодуль `sing-tun` `29219b8`**: мерж sagernet `0e9e4a586ece` («Disable DNS mode by default without auto route») поверх lx-линии, дельта форка (self-heal `acceptLoop`, SPEC 040) не изменилась. Модули: `sing-quic` → `75c3ac4fa12b`, `sing-cloudflared` → `c1255ae368f2`. Go 1.26.8, cronet, JDK = stable; NDK r28c осознанно.
- ℹ️ Известно, не чинится: при остановке ядра с `services: [{type: api}]` в лог пишется `close service/api[0]: use of closed network connection` — дефект апстрима (двойное закрытие listener'а в `service/api`), воспроизводится на чистом `upstream/stable`, на работу не влияет.
- Проверено локально: сборка darwin/linux/windows/android-libbox, тесты с полным набором тегов, с `with_lx_idle_suspend` и без тегов, `-race`, стенды `lx-test`, `lx-check`, стенд жизненного цикла WG (ленивая сборка → сон → разборка → пробуждение, три цикла старт/стоп за 0,03–0,05 с). Проверки на устройстве до тега не было.

#### v1.14.2-lx.12-rc.2

Пререлиз линии `v1.14.2-lx.12`. База — sing-box `v1.14.2`.

- ⚠️ **Статус пиров WG/AWG переехал из `GetOutbounds` в `GetWireGuardStatus(tag)`.** Решение владельца: у каждого типа endpoint'а свой унарный запрос статуса, `GetOutbounds` остаётся списком узлов. Поле `GroupItem.peers` из rc.1 удалено (номер 7 зарезервирован); `endpointState`/`idleSinceSeconds` в `GroupItem` остались. Ответ `WireGuardEndpointStatus` несёт `endpointState`, `idleSinceSeconds` и `peers[]` (`PeerStatus` без изменений), так что пустой список объясняется тем же ответом. Ошибки: `NotFound` / `InvalidArgument` / `FailedPrecondition`. libbox — `CommandClient.GetWireGuardStatus(tag).Peers()` вместо `OutboundGroupItem.Peers()`; CLI `sing-box api peers [тег]` ходит в новый RPC. Потребителю rc.1 (лаунчер) нужен переход. ([SPEC 114](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/114-WG_PEER_STATUS/HISTORY.md#task-114), [HISTORY](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/114-WG_PEER_STATUS/HISTORY.md#task-114-history))
- ✨ **Путь к пиру Tailscale и `GetTailscaleStatus(endpointTag)`.** У `TailscalePeer` — `path` (direct / peer relay / DERP / none — вердикт ядра по выбору magicsock), `endpoint`, `peerRelay`, `derpRegionCode`, `lastHandshake`; у `TailscaleEndpointStatus` — `health` (предупреждения бэкенда). Унарный `GetTailscaleStatus` отдаёт тот же снимок, что поток `SubscribeTailscaleStatus`, но свежий — для вкладки диагностики узла; поток остаётся событийным, без тика. libbox — `CommandClient.GetTailscaleStatus(tag)`, `TailscalePeer.Path` строкой, `Health()`; CLI `sing-box api tailscale peers`. Руководство потребителя — [CONSUMERS.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/115-TAILSCALE_PEER_PATH_STATUS/CONSUMERS.md). ([SPEC 115](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.md))
- ✨ **`urltest` `mode: failover`; ⚠️ `passive_check` удалён.** Третий режим группы: выбирается самый быстрый узел, и группа держится за него до отказа, даже если другой стал быстрее; каждый `interval` пробуется только он (одна проба вместо N, остальные узлы спят). Не ответил на пробу или дайл через него упал с «путь мёртв» (штрафы SPEC 054) — переезд на самый быстрый живой. Ручной тест меряет всех и перевыбирает самый быстрый. `tolerance` в этом режиме не действует (предупреждение), `balancer` — ошибка старта. Флаг `passive_check`, неявно делавший то же из `least_test`, удалён без периода совместимости: **конфиг с этим ключом не стартует** (неизвестное поле). ([SPEC 116](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-116))
- ⚠️ **Дрейф от `upstream/stable` по-прежнему отложен:** 26 коммитов после мержа lx.11 (к четырём из rc.1 добавились `tun: Fix inconsistent DNS mode behavior without auto_route`, `tailscale: Fix SSH auth banners never sent`, бампы `sing-tun` → `0e9e4a586ece` (форк-сабмодуль — брать только через перепрививку, §1 раннбука), `sing-quic`, `sing-cloudflared`). Мерж `Refactor lifecycle to scoped cleanup` (115 файлов) и бамп сабмодуля — отдельная задача после rc. Тулчейн, `go.mod` `go`/`toolchain`, cronet, JDK = stable; NDK r28c осознанно.
- Проверки на устройстве до тега не было; живой tailnet-прогон — через лаунчер.

#### v1.14.2-lx.12-rc.1

Пререлиз линии `v1.14.2-lx.12`.

- ✨ **Статус пиров WG/AWG в `GetOutbounds`.** У WG/AWG-узла `GroupItem.peers`: base64-ключ пира, текущий адрес (на сервере — выученный из хендшейка клиента), время последнего хендшейка (`0` — не было), rx/tx. Вердикт «на связи» ядро не выносит, порог выводит приложение; секреты не отдаются, спящий узел не будится. libbox — `OutboundGroupItem.Peers()`, CLI — `sing-box api peers [тег]`. Руководство потребителя — [CONSUMERS.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/114-WG_PEER_STATUS/HISTORY.md#task-114-consumers). ([SPEC 114](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/114-WG_PEER_STATUS/HISTORY.md#task-114))
- 📝 SPEC 113 (Tailscale `TS_DEBUG_ALWAYS_USE_DERP` + Rebind, не планируется) — только документация.
- ⚠️ **Дрейф от `upstream/stable` сознательно отложен:** 4 коммита после мержа lx.11 — `Refactor lifecycle to scoped cleanup` (115 файлов, задевает `box.go`, менеджеры и `protocol/wireguard/endpoint.go`), `Remove unimplemented hot reload from managers`, `Fix usage and cache files overwritten when loading fails`, `Move auto-redirect and bridge index allocation out of constructors`, а с ними бамп `sing-quic` и `sing-cloudflared`. Рефакторинг жизненного цикла нужно разбирать против нашего сна и ленивой сборки WG (SPEC 020/097/106) отдельной задачей синка, чтобы не смешивать его регрессии с новой фичей. Решение владельца 2026-10-07. Go 1.26.8 и cronet совпадают со stable.
- База — sing-box `v1.14.2`. Проверки на устройстве до тега не было.

#### v1.14.2-lx.11

Синк с `upstream/stable` на 4 коммита от 2026-09-29, отложенных в lx.10. Пользовательские ноты
(EN+RU): [`docs-lx/releases/v1.14.2-lx.11.md`](releases/v1.14.2-lx.11.md). База — sing-box
`v1.14.2` + 20 коммитов, нового тега у апстрима нет; дрейф 0 (merge-base = `3ff24dbe5`). Go 1.26.8,
cronet, NDK/JDK, `upstream.version` не менялись; `require` равен `stable`. Из-за смены версий
модулей перед тегом прогнан dry run `lx-release.yml` (зелёный).

- 📌 **Мерж `886bc48ec`**: `de52a8126` «Fix zero UDP checksum», `b93c30f2a` «Fix protocol input
  validation», `3ff24dbe5` «Fix connected UDP reads on BSD» (новый `common/dialer/udp_conn.go`),
  `834f4551d` документация. Конфликт — `go.sum`. В 17 автослитых файлах нашей дельты нет, они
  равны апстримным.
- 📌 **Форк-сабмодули сдвинуты до мержа ядра**: `wireguard-go` `64065e6` — мерж sagernet `6731c73`
  («conn: Fix connected socket receive on darwin», `n == 0` → `ErrRebindRequired`) поверх lx-линии,
  гейт `hasReserved` в `msgx_darwin.go` сохранён; `sing-tun` `6f56eca` — мерж sagernet
  `0bdadeb4c934` (`8ab0e83` zero UDP checksum, `0bdadeb` input validation), lx-дельта в
  `stack_system.go` не изменилась. `replace` на четыре форка на месте (`go list -m`).
- Проверки на устройстве до тега не было.

#### v1.14.2-lx.10

Хотфикс Tailscale (SPEC 112, issue #33). Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.2-lx.10.md`](releases/v1.14.2-lx.10.md). База — как в lx.9 (sing-box
`v1.14.2` + 16 коммитов); Go 1.26.8, cronet, NDK/JDK, `upstream.version` не менялись.

- 🐛 **Tailscale: трафик по прямому пути** (сабмодуль `wireguard-go` `9076fc9`, SPEC 112). Графт AWG
  обнулил `MessageEncapsulatingTransportSize`; устройство Tailscale собрано из того же форка
  (глобальный `replace`), а magicsock на прямом UDP-пути отвергает `offset != 8`. Константа
  возвращена к апстримным 8, запас добавлен в буферы рукопожатия, ответа, cookie, junk и `i1`–`i5`;
  путь данных уже учитывал его. Байты на проводе у WireGuard/AWG не изменились. Тесты:
  `device/lx_send_headroom_test.go` (WG, AWG 2.0, AWG 3.x), `protocol/tailscale/send_headroom_lx_test.go`.
  Проверки на устройстве до тега не было (решение владельца: проверка на пользователях).
- ⏸️ **Дрейф `upstream/stable` отложен**: 4 коммита от 2026-09-29 (`de52a8126` «Fix zero UDP
  checksum», `b93c30f2a` «Fix protocol input validation», `3ff24dbe5` «Fix connected UDP reads on
  BSD», документация) с бампами `wireguard-go` v0.0.8-pre и `sing-tun` v0.9.7-pre. Бампы требуют
  разбора форк-сабмодулей до мержа ядра (runbook §1); хотфикс выходит без них, мерж — отдельной
  задачей.

#### v1.14.2-lx.9

Хотфикс Tailscale (SPEC 111) и синк с `upstream/stable` на один коммит `f43d07faf` «Update
dependencies». Пользовательские ноты (EN+RU): [`docs-lx/releases/v1.14.2-lx.9.md`](releases/v1.14.2-lx.9.md).
База — sing-box `v1.14.2` + 16 коммитов, нового тега у апстрима нет; дрейф 0. Go 1.26.8, cronet,
NDK/JDK, `upstream.version` не менялись; форк-сабмодули на прежних пинах. Из-за смены версий
модулей перед тегом прогнан dry run `lx-release.yml`.

- 🐛 **Tailscale: канал к координатору — Noise поверх HTTPS (443) по умолчанию** (`eb2ad217c`,
  SPEC 111, реестр HOTFIXES). Клиент tailscale сначала дайлит `controlplane.tailscale.com:80` и
  делает `Upgrade` на Noise; за DPI, замораживающим поток после смены протокола, сторож долгого
  опроса (120 с) отменял запрос, а не соединение, и новые запросы уходили в тот же мёртвый сокет —
  переход на 443 наступал только после закрытия сокета ОС (~15 мин после каждого старта).
  Воспроизведено на роутере: `Send-Q 5186` на `:80`, `retr 0x0A`. Новый файл
  `protocol/tailscale/control_https_lx.go` ставит `TS_FORCE_NOISE_443=true`, если переменная не задана
  явно; апстримные файлы не тронуты. Полевой проверки на роутере до тега не было.
- 📌 **Мерж `b785b0957`**: `sing` v0.9.6, `sing-cloudflared` v0.1.3, `sing-mux` v0.3.9, `sing-quic`
  v0.7.1, `sing-tun` v0.9.6 — те же коммиты, что были, теперь под тегами. Новый код только в
  `sing-openvpn` v0.1.0 и `sing-openconnect` v0.1.0: «Add client suspend and resume», ядро эти
  методы пока не вызывает. Конфликт — `go.sum`; `replace` на форк-сабмодули не сдвинулся
  (`go list -m`).

#### v1.14.2-lx.8

Синк с `upstream/stable` поверх `v1.14.2-lx.7` (SPEC 109). Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.2-lx.8.md`](releases/v1.14.2-lx.8.md). База — sing-box `v1.14.2` + 15
коммитов (`a781ae655`), нового тега у апстрима нет; дрейф 0. Модули: `sing` 5f9aad7def20, `sing-mux`
v0.3.9-0.20260927144857, `sing-quic` 8601a428f4db, `sing-snell` bc5a12ac736f — `require` равен stable.
Go 1.26.8, cronet, NDK/JDK, `upstream.version` не менялись; форк-сабмодули на прежних пинах
(`wireguard-go` v0.0.7, `sing-tun` ddaa4ca25e3b, `gvisor`, `utls` v1.8.7). Из-за смены версий
модулей перед тегом прогнан dry run `lx-release.yml`.

- 📌 **Мерж `741d5ffa1`**: управление простаивающими соединениями (`route.ReferenceManager`,
  `adapter.IdleConnectionKeeper`, `adapter.Referrer`), power-отчёты, `Fix UDP fragmentation`,
  `Fix tun GSO check`, `Fix system TUN read loop stopping on write errors`, глобальные серверы
  systemd-resolved, пауза и пробуждение в libbox (`WakeNow`, `RecordScreenState`,
  `RecordLockState`). Конфликты: `common/interrupt/group.go`, `dns/transport_adapter.go`,
  `protocol/group/urltest.go`, `go.sum`. В 19 автослитых файлах с нашей дельтой набор наших строк
  не изменился.
- 🔧 **Хотфикс SPEC 084 снят**: апстрим вынес `Close` из-под мьютекса `interrupt.Group` тем же
  способом (`0ed951aa0`). `group.go` и `conn.go` равны апстримным. `NewSingPacketConn` и
  `SingPacketConn` — действующий хотфикс SPEC 064, не остаток 084 — вынесены в
  `common/interrupt/sing_packet_conn_lx.go` без изменения поведения.
- 🔧 **`urltest` `round_robin`: весь пул в `References()`** (`bd0b66934`) — апстримный учёт ссылок
  называл используемым только выбранный узел, остальным узлам пула закрывались бы простаивающие
  соединения после каждого использования.
- ⚠️ **SPEC 028 на Linux и Android начал действовать с этого релиза**: `UDPFragmentDefault = true`
  до `Fix UDP fragmentation` не ставил сокет-опцию, и ядро держало DF само. У `masque` по h3 флаг
  оставлен, хотя у своих QUIC-протоколов апстрим его убрал. Прогон вложенных туннелей и WARP по h3
  на устройстве не проводился.
- 🧰 `TestLazyStateTransitions` читает часы сна на тик позже (`1286271a7`) — падал под нагрузкой.
- ⚠️ XHTTP с `xmux` новых интерфейсов не реализует: его пул вне учёта ссылок и закрытия на паузе.

#### v1.14.2-lx.7

Хотфикс поверх `v1.14.2-lx.6`. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.2-lx.7.md`](releases/v1.14.2-lx.7.md). База — sing-box `v1.14.2`,
тулчейн и зависимости с lx.6 не менялись (Go 1.26.8 = stable, сабмодули на месте). `upstream/stable`
на 2026-09-28 впереди на те же 15 коммитов без нового тега; из-за них `require` расходится со stable
в четырёх модулях (`sing`, `sing-mux`, `sing-quic`, `sing-snell`). Синк снова отложен: релиз
несёт только исправления masque, а пробный мерж даёт конфликты в `common/interrupt/group.go`,
`dns/transport_adapter.go`, `protocol/group/urltest.go` и `go.sum` и меняет поведение
`Pause`/`Wake` в libbox — это отдельная задача с прогоном на устройстве. Из отложенного для нас
значимы `Fix UDP fragmentation` (на Linux/Android `UDPFragmentDefault` до него не снимает DF,
на это опирается SPEC 028) и `Fix interrupt group holding lock while closing connections`
(совпадает с нашим SPEC 084).

- 🐛 **masque: три ожидания без предела** (SPEC 108, находки исследования SPEC 107).
  - `vhttp: auto`: ветка запомненного h2 в `connect` (`protocol/masque/outbound.go`) при отказе
    возвращала ошибку и не трогала память — узел отказывал на каждом dial до рестарта. Теперь
    отказ не по отмене вызывающим сбрасывает память (`forgetNetwork`) и отдаёт управление общему
    пути `auto`; h2 в этой попытке повторно не пробуется, настенный таймер фолбэка выключен.
  - h2: `h2RawConn.Close` (`transport/masque/client_h2.go`) брал `writeMu` до закрытия сокета и
    вставал за записью без дедлайна. Теперь `SetWriteDeadline` на `h2CloseGrace` (1 с), `TryLock`,
    `RST_STREAM` только при свободном мьютексе, затем закрытие сокета.
  - h3: `ReadResponse` в `dialCONNECTIP` (`transport/masque/masque.go`) не принимал контекст.
    Обёртка `readResponse` на время чтения вешает на контекст `CancelRead`/`CancelWrite` и снимает
    привязку после ответа.
  - Тесты: `protocol/masque/auto_h2_recover_lx_test.go` (5), `transport/masque/hang_lx_test.go` (4).
    На живом WARP не прогонялось.
- 🧰 **Файлы masque переименованы**: `option/masque.go` → `option/masque_lx.go`,
  `test/masque_test.go` → `test/masque_lx_test.go`. Апстрим 1.15 кладёт по этим путям свой MASQUE
  (endpoint'ы `masque-client`/`masque-server`); код не менялся.
- 📌 **Исследование SPEC 107**: сравнение нашего masque-outbound с MASQUE апстрима 1.15 —
  совместимость с WARP, реестр дефектов обеих реализаций, варианты перехода на 1.15.

#### v1.14.2-lx.6

Хотфикс поверх `v1.14.2-lx.5`. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.2-lx.6.md`](releases/v1.14.2-lx.6.md). База — sing-box `v1.14.2`,
зависимости с lx.5 не менялись. `upstream/stable` на 2026-09-28 ушёл на 15 коммитов после `v1.14.2`
без нового тега (управление idle-соединениями, power-отчёты, `Fix UDP fragmentation`, `Fix tun GSO
check` и три коммита, отложенные в lx.5). Это полноценный синк, а не хотфикс: откладываем до
следующего релиза.

- 🔧 **XMUX: дефолт `max_connections 3` вместо `max_concurrency 1`** — `normalizeXmux`
  (`transport/v2rayxhttp/xmux.go`) при отсутствующей или полностью пустой секции `xmux` ставил
  `max_concurrency 1-1` (эталон sing-box-extended 2.6.4, SPEC 059), то есть TLS-соединение на каждый
  поток. Xray-core сменил дефолт на `maxConnections 6`, затем на `3` (`18e2839`, XTLS/Xray-core#6376):
  ТСПУ режет больше трёх соединений к серверу на мобильном интернете. Теперь дефолт —
  `max_connections 3-3`, `h_max_request_times 600-900`, `h_max_reusable_secs 1800-3000`; правило
  «всё или ничего» не менялось. Таблицы дефолтов в SPEC 059 §3, FEATURE 002-XHTTP и
  `protocols-transports` обновлены. Заявлено в
  [issue #32](https://github.com/Leadaxe/sing-box-lx/issues/32).

#### v1.14.2-lx.5

Хотфикс поверх `v1.14.2-lx.4`. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.2-lx.5.md`](releases/v1.14.2-lx.5.md). База — sing-box `v1.14.2`,
зависимости с lx.4 не менялись. `upstream/stable` на 2026-09-26 ушёл на три коммита после `v1.14.2`
(`Fix system TUN read loop stopping on write errors`, `Fix local DNS server ignoring systemd-resolved
global DNS servers`, чистка документации) без нового тега — сознательно не взяты в хотфикс, заберём
следующим релизом.

- 🐛 **`sing-box schema` падал на lx-типах** — генератор JSON-схемы апстрима (1.14) требует, чтобы
  каждый тип с собственным `UnmarshalJSON` описывал себя через `DescribeSchema`; наши `AWGRange`
  (`persistent_keepalive_interval`, `h1..h4`, тайминги AWG 3.x), `XmuxRange` (xmux XHTTP) и
  `rewrite` у `chain` этого не делали, и команда завершалась `FATAL unmapped custom JSON type
  option.AWGRange`. Теперь все три типа описаны (число или `"N-M"`; строка/число/`[min,max]`;
  объект «тип → merge-patch», для чего `rewrite` получил именованный тип `ChainRewrite` с тем же
  underlying `map[string]any`), а `xhttp` добавлен в union транспортов `V2RayTransport`, где список
  вариантов захардкожен апстримом. Страж-тест `TestSchemaGeneratesWithLXTypes` гоняет генератор
  под тегами сборки. Заявлено в
  [issue #30](https://github.com/Leadaxe/sing-box-lx/issues/30).

#### v1.14.2-lx.4

Поверх `v1.14.2-lx.3`. База — sing-box `v1.14.2`.

- ✨ **Ручной переключатель WG/AWG-endpoint'а** — gRPC `SetEndpointEnabled(tag, enabled)` в блоке
  `lx_command`. Выключение усыпляет узел механизмом SPEC 020 (установленные потоки рвутся) и отвергает
  дайлы, UDP-listen и L3-форвард ошибкой `WireGuard endpoint is disabled`; включение будит спящий узел
  сразу, разобранный или несобранный собирает следующий дайл через бюджет. Новое состояние `disabled`
  в `GroupItem.endpointState` (`GetOutbounds`), ответ RPC несёт состояние после вызова. Коды:
  `NotFound`, `InvalidArgument` (не WG/AWG), `FailedPrecondition` (ядро не запущено, узел закрывается),
  `Unavailable` (пробуждение не удалось). Не сохраняется: reload включает все узлы. Ядро без тега,
  работает и на десктопе. LxBox: `CommandClient.SetEndpointEnabled(tag, enabled)` → `EndpointToggleResult`
  с полем `State`.
  ([SPEC 106](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/106-WG_ENDPOINT_TOGGLE/SPEC.md))
- 🧰 **OpenWrt-инсталлятор 1.2** — `GOMEMLIMIT` = MemTotal/3 (64..512 МиБ) и `GOGC=50` в init-скрипт procd
  службы `lxd`; oom-killer ядра реагирует только у `memory_limit`, GC должен держать кучу заранее.
- 📄 `SECURITY.md` — приватный канал для сообщений об уязвимостях.

#### v1.14.2-lx.3

Хотфикс поверх `v1.14.2-lx.2`. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.2-lx.3.md`](releases/v1.14.2-lx.3.md). База — sing-box `v1.14.2`, дрейфа от
`upstream/stable` нет, зависимости с lx.2 не менялись.

- 🐛 **VLESS: Vision поверх VLESS-шифрования** — `flow: xtls-rprx-vision` вместе с `encryption` падал с
  `vision: not a valid supported TLS connection: *encryption.CommonConn`. Новый файл
  `protocol/vless/encryption/lx_vision.go` добавляет `*CommonConn` в закрытый реестр TLS-conn'ов Vision
  из sing-vmess (`//go:linkname` на `vless.tlsRegistry`): Vision читает `input`/`rawInput` слоя, прямое
  копирование идёт в conn под слоем, как `UnwrapRawConn` в Xray. Транспорт любой, XHTTP тоже. Страж-тест
  ловит переименование реестра при бампе sing-vmess. Стенд: живые узлы `tcp`+REALITY и `xhttp`+REALITY —
  204 и 20 МБ по HTTPS. ([#29](https://github.com/Leadaxe/sing-box-lx/issues/29),
  [SPEC 105](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/105-VISION_OVER_VLESS_ENCRYPTION/SPEC.md))
- 📝 `protocols-transports`: Vision поверх XHTTP работает только вместе с `encryption`.

#### v1.14.2-lx.2-rc.3

Пререлиз линии `v1.14.2-lx.2`; подробности — в секции `v1.14.2-lx.2` ниже.

- 🐛 **lxd: служба Windows падала на первом `/admin/apply`** (rc.1/rc.2) — тело службы получало контекст без реестра сервисов ядра, apply паниковал, клиент видел EOF. Теперь служба запускает демон на контексте ядра, как консольный `lxd`; `lxd.Run` без реестра отказывает сразу (`lxd: context without service registry`); паника в admin REST — JSON 500 и стек в `lxd.log`, в gRPC — `codes.Internal` и стек в лог (две строки `// lx:` в `daemon/server.go`); на Windows stdlib `log` (ошибки net/http) тоже пишется в `lxd.log`. ([SPEC 103 §4.4](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/103-LXD_WINDOWS_SERVICE/SPEC.md))
- ✨ **XHTTP: версия HTTP по `tls.alpn`** и 🪟 **служба Windows (SCM)** — из rc.2/rc.1.
- База — sing-box `v1.14.2`, дрейфа от `upstream/stable` нет.

#### v1.14.2-lx.2-rc.2

Пререлиз линии `v1.14.2-lx.2`; подробности — в секции `v1.14.2-lx.2` ниже.

- ✨ **XHTTP: версия HTTP по `tls.alpn`, как у Xray** — `["h3"]` → HTTP/3 по QUIC (узлы только с h3, [issue #25](https://github.com/Leadaxe/sing-box-lx/issues/25)), `["http/1.1"]` → HTTP/1.1, без TLS → HTTP/1.1 (было h2c), REALITY → HTTP/2, иначе HTTP/2. Отпечаток uTLS на HTTP/3 не применяется (предупреждение в логе), QUIC-рукопожатие — Chrome-подобное. Новых ключей нет. ([SPEC 104](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/104-XHTTP_HTTP_VERSION_PARITY/SPEC.md))
- 🪟 **lxd: служба Windows (SCM)** — из rc.1 ([SPEC 103](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/103-LXD_WINDOWS_SERVICE/SPEC.md)).
- База — sing-box `v1.14.2`, дрейфа от `upstream/stable` нет.

#### v1.14.2-lx.2

Стабильный релиз линии `v1.14.2-lx.2` — сводит rc.1–rc.3, код = rc.3. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.2-lx.2.md`](releases/v1.14.2-lx.2.md). База — sing-box `v1.14.2`, дрейфа от
`upstream/stable` нет.

**Что вошло:**

- 🪟 **lxd: служба Windows `sing-box-lxd`** — `--service=install|copy|status|uninstall`; служба SCM (`LocalSystem`,
  автозапуск до входа пользователя, recovery) исполняет защищённую копию `<ProgramFiles>\sing-box-lxd\` (exe +
  `libcronet.dll`), а не файл, из которого её поставили; данные — `<ProgramData>\sing-box-lxd\state\` и `…\logs\`
  (`lxd.log`), каталог захватывается до записи секрета. Install со stop → замена копии → configure → start и откатом на
  прежнюю копию при провале; status с кодами 0 `OK` / 2 `MISMATCH`·`UNSAFE` / 3 / 4 / 5 / 1; сайдкар
  `sing-box-lxd.install.json` с `files[]` и `warnings[]` (совет сменить секрет, если каталог был доступен чужому SID).
- 🐛 **Служба Windows на контексте ядра** (rc.3) — в rc.1/rc.2 первый `/admin/apply` под SCM паниковал, клиент видел EOF.
- 📝 **Паники admin REST и gRPC — в лог демона** со стеком, ответ JSON 500 / `codes.Internal`; на Windows stdlib `log`
  тоже в `lxd.log`.
- 🎟 **`--invite-out` / `--invite-name`** у `--service=install` (macOS, Windows) и `client add --invite-out` — инвайт в
  новый файл, существующий — отказ до изменений; имя по умолчанию `singbox-launcher`.
- 🏷 **Имя клиента** — после обрезки пробелов пусто или 1–64 печатных символа (`400 client name: …`); enroll по именному
  инвайту заменяет клиента с тем же именем.
- ✨ **XHTTP: версия HTTP по `tls.alpn`, как у Xray** — `["h3"]` → HTTP/3 по QUIC, `["http/1.1"]` и без TLS → HTTP/1.1
  (было h2c), REALITY → HTTP/2, иначе HTTP/2; новых ключей нет.

**Подробности:**

- 🪟 **lxd: служба Windows (SCM) с защищённой копией ядра**
  ([SPEC 103](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/103-LXD_WINDOWS_SERVICE/SPEC.md);
  решение владельца 2026-09-24, пара SPEC 141 лаунчера). На Windows `lxd` собирался, но `--service` был заглушкой,
  а лаунчер запускал ядро с правами администратора из `%LOCALAPPDATA%\singbox-launcher\bin` — каталога, куда пишет
  любой процесс пользователя: подмена `sing-box.exe` или `libcronet.dll` давала код с высокой целостностью (тот же
  класс дефекта, что SPEC 100 закрыл на macOS). Теперь модель SPEC 100 перенесена на SCM: служба `sing-box-lxd`
  исполняет защищённую копию, а не файл, из которого её поставили, и поднимает last-good до входа пользователя.
  Код — только пакет `lxd/`, `cmd/sing-box/cmd_lxd_lx.go` и новые `cmd/sing-box/*_windows_lx.go`; апстримных
  файлов ноль (с rc.3 — две строки `// lx:` в `daemon/server.go`, recover-интерсепторы gRPC).
  - Служба SCM `sing-box-lxd`: `LocalSystem`, автозапуск, зависимость `Tcpip`; `BinaryPathName` собирается
    `ComposeCommandLine` (путь копии в кавычках + `lxd --state-dir <abs>`); восстановление — три рестарта через 5 с,
    сброс через 86400 с, рестарт и при остановке с ненулевым кодом; DACL службы
    `D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x2008d;;;AU)` — Authenticated Users только читают конфигурацию и состояние.
    Демон под SCM идёт через `svc.Run`: `START_PENDING` → daemon.json → лог → самопроверка → `Chdir` в state-каталог →
    сразу `RUNNING`; stop/shutdown отменяют `lxd.Run` (новая ветка `ctx.Done()`, общая для всех платформ) со сторожем
    10 с.
  - Контекст службы (rc.3): тело службы запускает `lxd.Run` на контексте от `globalCtx` с отменой по стопу SCM, как
    консольный `lxd`; `lxd.Run` без реестра сервисов ядра отказывает сразу (`lxd: context without service registry`).
    В rc.1/rc.2 контекстом был `context.Background()`: первый `/admin/apply` паниковал (`missing service registry in
    context`), net/http рвал соединение (клиент — EOF), стек уходил в stderr, которого у службы нет. Паника в admin
    REST — стек в лог демона и JSON 500, если ответ ещё не начат; в gRPC — recover-интерсепторы (`daemon/server_recover_lx.go`,
    две строки `// lx:` в `daemon/server.go`), `codes.Internal` и стек в лог; на Windows stdlib `log` (ошибки
    net/http) тоже пишется в `lxd.log`. ([SPEC 103 §4.4](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/103-LXD_WINDOWS_SERVICE/SPEC.md))
  - Защищённая копия и набор: `<ProgramFiles>\sing-box-lxd\sing-box-lxd.exe` плюс `libcronet.dll`, если она лежит
    рядом с источником (`wintun.dll` встроен в `sing-tun` и в набор не входит). Замена члена набора — временный файл
    → DACL → сверка sha256 → `rename` старого в `.old` → временный на место; одинаковый набор не трогается
    (`binary set unchanged (…), copy skipped`), остатки `.old`/temp прошлого прогона убираются, незнакомый файл в
    каталоге копии — отказ с `Remove-Item`. Сайдкар `sing-box-lxd.install.json` — отдельная структура: `source`,
    `version`, `installed_at`, `service`, `files[{name, sha256}]`, `warnings[{code, text}]`; сайдкар macOS не изменился
    ни по ключам, ни по значениям (golden-тест).
  - Инвариант «защищённый путь»: каждое звено от корня тома открывается без следования ссылкам, владелец и DACL
    читаются с дескриптора; у предков — владелец SYSTEM/Administrators/TrustedInstaller и у чужих SID нет
    `DELETE`/`WRITE_DAC`/`WRITE_OWNER`/`GENERIC_WRITE`/`GENERIC_ALL`/`FILE_DELETE_CHILD`, у каталога копии и файлов
    набора — никакой чужой записи; reparse point, NULL DACL, неизвестный тип разрешающей ACE — нарушение; том —
    фиксированный NTFS. Предикат портируемый, табличный тест идёт на Linux.
  - Захват `<ProgramData>\sing-box-lxd` до записи секрета: `SeTakeOwnershipPrivilege`/`SeRestorePrivilege`, обход
    сверху вниз через дескрипторы без следования ссылкам; корень — владелец Administrators и защищённый DACL, узел
    ниже вне нормы — явный защищённый DACL, файлы демона с владельцем SYSTEM и унаследованными ACE — норма; строки
    `took ownership of …`, `replaced DACL on …` или `data dir … is protected`; reparse point и жёсткие ссылки — отказ.
    Секрет и серверная пара не перегенерируются; если чужой SID владел деревом или читал `state\`, install печатает
    `WARN: … rotate the admin secret …` и кладёт его в `warnings` сайдкара (у install под `runas` консоли нет).
  - `--service=install` (elevated): каталог данных → daemon.json (+ `log_file` = `<ProgramData>\sing-box-lxd\logs\lxd.log`,
    если ключа нет) → stop с ожиданием `STOPPED` до 30 с → замена образа → сайдкар → `CreateService`/`UpdateConfig`,
    recovery, DACL службы → start с ожиданием `RUNNING` → отчёт status (не `OK` — выход 1) → сводка с
    `Restart-Service sing-box-lxd`. Провал замены или конфигурации после остановки возвращает прежний образ и
    поднимает службу на нём (`install failed, previous service image restarted`). `--service=copy` — то же без SCM;
    `--service=uninstall [--keep-copy] [--purge] [--dry-run]` удаляет набор только при совпадении sha каждого файла с
    сайдкаром, дефолтный каталог копии — если опустел, `--purge` — весь `<ProgramData>\sing-box-lxd`;
    `--service=install-user` на Windows — отказ.
  - `--service=status` без прав (SCM открывается с `SC_MANAGER_CONNECT`, служба — только на запрос): блоки
    `[service]`/`[copy]`/`[data dir]` и вердикт с кодами 0 `OK` / 2 `MISMATCH`·`UNSAFE` / 3 `NOT INSTALLED` /
    4 `COPY ONLY` / 5 `NOT RUNNING` / 1 ошибка. Отличие от macOS: argv[0] службы не каноническая копия — `UNSAFE`;
    также `UNSAFE` — путь с пробелом без кавычек и DACL службы, дающий чужому SID смену конфигурации или владельца.
  - `--invite-out <файл>` / `--invite-name <имя>` у `--service=install` (macOS и Windows; на Linux, где install
    печатает рецепт, — отказ) и `client add --invite-out <файл>` на всех платформах: инвайт пишется в новый файл
    (Unix `O_CREAT|O_EXCL|O_NOFOLLOW` 0600, Windows `CREATE_NEW` и сверка `GetFinalPathNameByHandle`), существующий
    файл — отказ до любых изменений; имя по умолчанию при `--invite-out` — `singbox-launcher`; провал минта с
    `--invite-out` — выход 1 при установленной службе, файл удаляется. Без флагов поведение macOS прежнее.
  - Имя клиента (`--name`, `--invite-name`, поле `name` в `/admin/client-code`) нормируется на минте: после обрезки
    пробелов — пусто или 1–64 печатных символа, иначе отказ CLI и `400 client name: …`.
  - Enroll по именному инвайту заменяет клиента с тем же именем (старый сертификат отзывается); безымянный инвайт
    добавляет, как раньше. Так повторное сопряжение лаунчера не копит записи `singbox-launcher`.
  - Самопроверка при старте: на Windows `lxd` под SCM на незащищённом бинаре не стартует (`refusing to run as a
    Windows service from …`), повышенный `lxd`/`run` вне SCM и `--allow-unsafe-exec` — WARN, без повышения — не
    проверяется. Пройденная проверка в контексте службы пишет одну строку INFO — на Windows
    (`self-check ok: protected …, windows service sing-box-lxd`) и на macOS
    (`self-check ok: root-owned …, launchd service com.leadaxe.sing-box-lxd`).
  - Лог на Windows: `logs\lxd.log`, один дескриптор на всю жизнь процесса (`SetStdHandle` на stdout/stderr, подмена
    `os.Stdout`/`os.Stderr` и стандартного логгера), ротация копированием в `lxd.log.1` с усечением — `rename` живого
    файла без `FILE_SHARE_DELETE` невозможен; строки между копированием и усечением теряются.
  - Поиск DLL: `SetDefaultDllDirectories(APPLICATION_DIR | SYSTEM32)` в `init` любой сборки `with_lxd` на Windows (с
    проверкой процедуры — Windows 7 без KB2533623); если в наборе нет `libcronet.dll`, служба и повышенный `run`
    закрепляют её загрузку за каталогом exe, и naive-outbound получает ошибку вместо поиска по `PATH` под SYSTEM.
  - CI: `GOOS=windows go vet ./lxd/ ./cmd/sing-box/` в lint и джоба `test-windows` на `windows-latest` (`go vet` и
    `go test` пакетов `lxd` и `cmd/sing-box` с полным набором тегов).
  - Поведение macOS, Linux и Android не меняется, кроме перечисленного: флаги `--invite-out`/`--invite-name`, норма
    имени клиента, замена клиента именным enroll, строка INFO самопроверки на macOS. Win7-386 собирается без
    `with_lxd` — службы там нет. Живой прогон на Windows 10 через лаунчер (rc.1→rc.3): дефект контекста службы
    найден и закрыт в rc.3, цикл install/status/uninstall и сопряжение лаунчера через `--invite-out` подтверждены
    владельцем 2026-09-25 (SPEC 103 — D).

- ✨ **XHTTP: версия HTTP по `tls.alpn`, как у Xray — HTTP/1.1, HTTP/2, HTTP/3**
  ([SPEC 104](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/104-XHTTP_HTTP_VERSION_PARITY/SPEC.md),
  [issue #25](https://github.com/Leadaxe/sing-box-lx/issues/25)). Клиент был HTTP/2-only, и сервер Xray с
  `tlsSettings.alpn: ["h3"]` (слушает только QUIC) не поднимался. Теперь правило `decideHTTPVersion` Xray:
  `tls.alpn: ["h3"]` → HTTP/3 по QUIC/UDP через тот же `detour`; `["http/1.1"]` и конфиг без TLS → HTTP/1.1
  (без TLS раньше был h2c; сервер Xray принимает обе формы); REALITY → всегда HTTP/2, `tls.alpn` без `h2`
  заменяется на `["h2"]` с предупреждением; иначе HTTP/2 как раньше. Новых ключей нет.
  - HTTP/3: `quic.Config` как у Xray (`MaxIdleTimeout` 300 с, `KeepAlivePeriod` из `xmux.h_keep_alive_period`,
    `0` → 10 с, `MaxIncomingStreams: -1`, PMTUD выключен вне linux/windows/darwin, `ChromeParrot`); контроль
    перегрузки — Cubic (у Xray BBR). `utls.fingerprint` на HTTP/3 не применяется (предупреждение, как у Xray);
    uTLS-конфиг переводится в `crypto/tls` lx-файлом `common/tls/utls_client_std_lx.go`; `disable_sni` выключает
    профиль Chrome для узла; ECH — узел грузится, dial отвечает ошибкой. Без `with_quic` конфиг с `["h3"]`
    отвергается при загрузке.
  - HTTP/1.1: download-GET и потоковые запросы — каждый по своему соединению с `Connection: close`,
    upload-POST'ы `packet-up` — keep-alive.
  - Типы ошибок quic-go/http3 не выходят за conn (аналог SPEC 082): текст сохранён, `Timeout()`/`Temporary()`
    сняты, ошибки уровня соединения по-прежнему `net.ErrClosed`.
  - Живой стенд `lx-test/xhttp_h3/run.sh` (Xray 26.9.9 @ `60e2a0c`, h3-only inbound на loopback, конфиг
    репортёра #25): `packet-up`, `stream-up`, `stream-one` — OK. Апстримных файлов ноль.

#### v1.14.2-lx.1

- ⬆️ **База апстрима: sing-box v1.14.2** ([SPEC 102](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-102);
  решение владельца 2026-09-24 после lx.13, дрейф 0). Семь апстримных коммитов: сброс сети только по фактической смене
  интерфейса по умолчанию (`networkResetPending`, диспатч под `interfaceUpdateAccess`), а не на каждом старте, и без purge
  TCP-NAT (`sing-tun` ddaa4ca25e3b); `service/resolved` — D-Bus-методы резолва не виснут/не падают, `mDNS.ReverseAddr`,
  `deleteCallback` в `RevertLink`; hysteria2 realm STUN через default domain resolver и port hopping без ухода на другой
  резолвнутый адрес (`sing-quic` 6a3a24d65b99); hijack-dns отчитывается об успешном хендшейке до обработки;
  `common/dialer` переписан апстримом (нашей дельты нет); `adapter.DNSQueryOptionsFrom` удалён (не использовался).
  Ритуал: сабмодуль `sing-tun` слит первым (конфликт `monitor_shared.go` — форма апстрима; дельта форка = только SPEC 040
  self-heal), затем ядро — четыре конфликта (`go.mod`/`go.sum` с сохранением четырёх `replace`, `service/resolved` ×2 —
  форма апстрима: наша сторона была testing-формой тех же фиксов из SPEC 095). Швы SPEC 047/073 в `route/network.go`
  и SPEC 046 в `route/dns.go` целы; `box.go` уже нёс порядок `ConnectionManager` → `NetworkManager`. `upstream.version`
  → 1.14.2, линия релизов начинается с `v1.14.2-lx.1`. Тулчейн и CI-скрипты апстрим не менял, dry run не требовался.
  Прогон смены сети на устройстве — при перепине LxBox.

#### v1.14.1-lx.13

- 🧩 **Корневой блок `lx` конфига**
  ([SPEC 098](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.md);
  решение владельца 2026-09-24). Глобальные ручки форка собраны в одном блоке по подсистемам:
  `lx.wg` — `idle_suspend`, `idle_suspend_reachable`, `idle_teardown` (переехали из `route`, семантика SPEC 020 та же)
  и новые `lazy_build`, `build_max`, `build_overflow` (разбираются и валидируются, действуют с SPEC 097);
  `lx.masque.idle_timeout` — глобальное окно простоя для masque-узлов без своего ключа (ключ узла сильнее, явный
  `"0"` в узле держит туннель поднятым). `idle_timeout` узла masque стал указателем, чтобы `"0"` отличался от
  отсутствия. Старые `route.lx_idle_suspend` / `_reachable` / `_teardown` — алиасы на один релиз: предупреждение на
  каждый ключ, разные значения в двух местах — ошибка старта `route.lx_idle_suspend conflicts with
  lx.wg.idle_suspend`. Алиасы снимаются в релизе после перехода LxBox и лаунчера на `lx`. Ошибки валидации называют
  полный путь ключа; сборка без `with_lx_idle_suspend` отвергает любой ключ `lx.wg` текстом `lx.wg.* is set but this
  build lacks idle-suspend support…`. Running-config (SPEC 037) отдаёт блок в канонической форме. Подблок `lx.naive`
  зарезервирован за SPEC 096 и пока отвергается как неизвестный ключ. `make -f Makefile.lx lx-check` проверяет все
  `lx-test/config/*.json`, добавлен `lx_block.json`.
- 💤 **WG/AWG-устройство собирается при первом дайле; потолок собранных устройств**
  ([SPEC 097](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/097-LAZY_WG_DEVICE_BUILD/SPEC.md);
  профиль LxBox 519: 11 endpoint'ов держали 192 МБ стартовых буферов). Ключи `lx.wg` из SPEC 098 начали действовать
  (только сборки с `with_lx_idle_suspend`). `lazy_build: true` — endpoint стартует разобранным (уровень 3 SPEC 020),
  detour резолвится на старте, устройство собирается первым дайлом; узлы с `listen_port` не затрагиваются.
  `build_max: N` — не больше N собранных устройств: сборка (N+1)-го сначала разбирает жертву — сверх потолка →
  меньше ручных ссылок (выбор селектора, `final`, цель правила) → меньше авто-ссылок (urltest, detour, цепочка,
  DNS-detour) → давнее последнее обращение; узел с дайлом в процессе, TCP-потоком или трафиком ≥ 4096 Б с прошлой
  выборки не разбирается. Жертвы нет — `build_overflow: "wait"` ждёт до дедлайна дайла (не дольше 15 с),
  `"build"` собирает сверх потолка с предупреждением. `build_max` без `lazy_build` действует с первой пересборки.
  Лог: `lx idle: lazy <tag> (device not built)`, `lx idle: teardown <tag> by=budget`, `lx idle: build over budget
  N+1/N`, `build budget exhausted (N built, none idle)`. `GetOutbounds` отдаёт у WG/AWG-узлов `endpointState`
  (`never_built` / `building` / `up` / `asleep` / `torn_down` / `down`) и `idleSinceSeconds`; libbox
  `OutboundGroupItem` — `EndpointState`, `IdleSinceSeconds`. Замер на эмуляторе — за владельцем.
- 🔇 **WireGuard/AWG: успешная переотправка хендшейка без UDP GSO больше не ERROR**
  ([SPEC 101](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/101-WG_HANDSHAKE_GSO_RETRY_LOG_NOISE/SPEC.md);
  заявка LxBox #95, Proton AWG). Bind форка wireguard-go после отказа ядра от GSO выключает offload, переотправляет
  батч без него и возвращает `ErrUDPGSODisabled{RetryErr}`, где `RetryErr` — ошибка повтора (nil при успехе).
  Data-путь её разворачивал, а `SendHandshakeInitiation`/`SendHandshakeResponse` печатали обёртку целиком как
  `ERROR … failed to send handshake initiation: disabled UDP GSO on …`, хотя пакет ушёл. Теперь один хелпер
  `unwrapGSODisabled` на три пути: Verbose при успешной переотправке, ERROR только с реальной ошибкой повтора.
  Сабмодуль `submodules/wireguard-go` d0568ce; провод не тронут.
- ℹ️ **Дрейф от `upstream/stable` на срезе: v1.14.2** (7 фикс-коммитов: network reset, resolved, hysteria2 realm STUN и port hopping, отчёт хендшейка hijack-dns, `common/dialer`). Синк отложен в отдельную задачу: пробный мерж конфликтует в `go.mod`/`go.sum` и `service/resolved`. База lx.13 = v1.14.1+34 (SPEC 095).

#### v1.14.1-lx.12

- 🔤 **lxd: файл root-owned копии называется `sing-box-lxd`, а не ярлыком**
  ([SPEC 100](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/100-LXD_ROOT_OWNED_BINARY/SPEC.md);
  решение владельца 2026-09-24). Копия — `/Library/PrivilegedHelperTools/sing-box-lxd`, сайдкар —
  `/Library/PrivilegedHelperTools/sing-box-lxd.install.json`; поля, `--exec-dir`, инвариант, install/copy/status/
  uninstall/`--keep-copy` и проверка «каталог на месте копии» — как в lx.11. Причина: macOS усекает `comm` до 16
  символов; `sing-box-lxd` влезает целиком и содержит `sing-box` — `pgrep`/`pkill`/`ps -c` находят демон без `-f`
  (ярлык обрезался до `com.leadaxe.sing`). Ярлык службы, plist и `XPC_SERVICE_NAME` не меняются.
  Файл lx.11 `com.leadaxe.sing-box-lxd` и его сайдкар ядро не читает и не трогает; plist, исполняющий такой файл,
  status даёт `MISMATCH` (2) — «not an installed copy», до переустановки. Миграции нет (установок lx.11 нет).

#### v1.14.1-lx.11

- 🔒 **lxd: системная служба исполняет root-owned копию, а не бинарь из бандла — закрыто повышение
  привилегий** ([SPEC 100](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/100-LXD_ROOT_OWNED_BINARY/SPEC.md)).
  `--service=install` писал в `ProgramArguments[0]` plist'а LaunchDaemon путь `os.Executable()` — на практике
  бинарь в бандле лаунчера с владельцем-пользователем (и под `/Applications`, который `root:admin 0775`); launchd
  исполнял его от root на каждом старте — любой процесс пользователя, заменивший файл, получал root. Теперь
  install копирует себя в `/Library/PrivilegedHelperTools/com.leadaxe.sing-box-lxd` (`root:wheel 0755`; плоский файл с
  именем ярлыка по соглашению Apple, решение владельца 2026-09-24; каталог проверяется от `/`: каждый компонент — не
  симлинк, uid 0, без записи group/other; дефолтный каталог обязан существовать, `--exec-dir` создаётся `root:wheel
  0755`; каталог на месте копии — остаток папочной раскладки rc — отказ `target is a directory (legacy layout); remove
  it: sudo rm -rf <путь>`, сам не удаляется): временный файл с уникальным именем, fsync, chown, chmod, сверка sha256 с источником,
  `rename` (перезапись на месте запрещена — macOS убивает процесс со сменившимися подписанными страницами; xattr
  не копируются, переподписи нет); одинаковый бинарь не копируется (`binary unchanged (sha256 …), copy skipped`).
  Рядом — сайдкар `com.leadaxe.sing-box-lxd.install.json` (`source`, `sha256`, `version`, `installed_at`, `plist_path`, `label`; `0644`). В plist
  меняется только `ProgramArguments[0]`, `daemon.json`/клиенты не трогаются; support-каталог явно `root:wheel`
  (наследовал `admin`). Новое: `--exec-dir` (свой каталог копии под тем же инвариантом); `--service=copy` — копия и
  сайдкар без plist и launchd (для classic TUN лаунчера, SPEC 137 лаунчера; повтор — no-op `already up to date`,
  последующий install привязывает копию без повторного копирования); `--service=status` без root — plist,
  программа, владелец/режим, инвариант, хеши, сайдкар, `launchctl print`, вердикт с кодом выхода 0 `OK` /
  2 `MISMATCH`·`UNSAFE` / 3 `NOT INSTALLED` / 4 `COPY ONLY` / 5 `NOT RUNNING` (на диске исправно, job launchd не
  запущен — после живой проверки 2026-09-24, где статус говорил OK при незагруженной службе) / 1 ошибка; install
  после `bootout` ждёт исчезновения старого job'а (до 10 с, с сообщением) и повторяет `bootstrap` на «already in
  progress»/EIO — на живой проверке bootstrap сразу после bootout падал, и служба оставалась незагруженной ~3 с
  выгрузки живого ядра; uninstall удаляет копию только при
  совпадении sha с её сайдкаром (с plist или без), произвольный `ProgramArguments[0]` — никогда;
  `uninstall --keep-copy` снимает службу, а копию оставляет с отвязанным сайдкаром (→ `COPY ONLY`). Самопроверка при
  старте `lxd` и `run` под root: служба (`ppid 1` и `XPC_SERVICE_NAME` = ярлык) на не root-owned бинаре не
  стартует, с путём, uid и режимом в `lxd.log`; прочие запуски от root и `--allow-unsafe-exec` — WARN.
  `/admin/info` отдаёт `executable` и `executable_sha256` (хеш в фоне при старте). CI: `GOOS=darwin go vet` для
  `./lxd/ ./cmd/sing-box/` в lint — darwin-половина демона раньше на push не компилировалась. Тесты: табличные
  предиката/цепочки/самопроверки/копирования/сайдкара (на Linux без root), табличный тест переходов
  none → copy only → installed → none и аномалий (darwin, через подменяемое окружение); `go test -race ./lxd/
  ./cmd/sing-box/` зелёный на macOS. ⚠️ Системная служба, поставленная старым ядром, после обновления бинаря до
  lx.11 на ближайшем рестарте не стартует до `sudo sing-box lxd --service=install` (daemon.json и клиенты
  сохраняются). Старый лаунчер (до бампа пина) сравнивает пути и покажет «another core» — косметика. Ручная
  проверка под sudo — за владельцем.

#### v1.14.1-lx.10

- 🔄 **Синк с `upstream/stable`: v1.14.1 + 34 коммита, re-graft форков `wireguard-go` v0.0.7 и `sing-tun`
  3e03774a** ([SPEC 095](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-095)).
  Из апстрима: фикс начального WireGuard-хендшейка для доменных peer'ов (резолвер на устройстве,
  требует wireguard-go v0.0.7), `baderror.WrapH2` в `sing` v0.9.6 (типы h2-ошибок больше не утекают —
  наши обёртки SPEC 082 в `v2rayhttp`/`v2raygrpclite` сняты, в `v2rayxhttp` остаются), dial-контексты
  при живых соединениях, таймауты DNS при дедупликации, half-close через обёртки, ротация временных
  IPv6-адресов, спин read-loop на постоянных ошибках, крэш на битом cache-file, OOM-репорт при чистом
  завершении, `sing-mux` v0.3.8. Sing-tun: укрепление циклов чтения TUN (SPEC 040 остаётся — acceptLoop
  апстрим не трогал). Наши швы: SPEC 084 сохранён (апстрим всё ещё закрывает под замком), SPEC 018/035/022
  наложены на новую дедупликацию DNS аддитивно, флаг `started` SPEC 047 снят (причина ушла), nil-гейт
  остался. Конфликтов 6, все разобраны руками; автослитые файлы проверены по счётчику lx-маркеров.
  Живой прогон на эмуляторе (раннбук §1.4, 2026-09-24, три цикла, 8 узлов): регрессий нет; апстримный фикс
  хендшейка доменных пиров подтверждён (retry 0, переключение 1,1 с против 5,4–5,7 с на lx.9), счётчики
  SPEC 094 нулевые; libbox API +1 аддитивный метод `hasTunInbound`.
- 🧯 **Диагностика naive-узла роняла приложение** ([SPEC 099](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/099-GETURL_NAIVE_NIL_REMOTEADDR_PANIC/SPEC.md)).
  При живом туннеле Диагностика идёт через `GetURLViaOutbound`; обработчик звал `RemoteAddr().String()` на
  conn'е naive-узла (cronet-go `BidirectionalConn`), у которого адреса нет — nil-интерфейс, паника, конец
  процесса. Теперь nil-адрес даёт пустое поле `remoteAddr`, статус и тело доезжают. Страж
  `TestGetURLViaOutbound_NilRemoteAddrIsNotPanic_LX` (red-check пройден). Заявка 4PDA (Huawei P50 Pro, lx.9).

#### v1.14.1-lx.9

- 🧯 **XHTTP: наш же `Close()` больше не считается сбоем — ни для брейкера xmux, ни для лога**
  ([SPEC 094](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md),
  [LxBox#148](https://github.com/Leadaxe/LxBox/issues/148)). Симптом: XHTTP-узлы под urltest в
  selector'е с `interrupt_exist_connections: true` циклически вытеснялись (`xmux: evicted connection
  (cause=failing)`), а каждое нормально завершённое соединение писало
  `connection download closed: http2: response body closed` на ERROR — при том, что WS на том же
  сервере в логе чист. Два дефекта, оба в `transport/v2rayxhttp`: (1) `xmuxClient.roundTrip` отмечал
  сбой на любую ошибку, включая `context.Canceled` от conn-scoped `cancel()` нашего `Close()`
  (SPEC 077); три отмены подряд при смене выбора группы — и здоровое пуловое соединение уходило в
  `failing` с backoff'ом на новое (SPEC 076). Теперь `errors.Is(err, context.Canceled)` нейтрален:
  контекст отменяем только мы или вызывающий; `DeadlineExceeded`, `ECONNRESET`, `StreamError`,
  не-200 — по-прежнему сбои. (2) Наш `Body.Close()` будил заблокированный `Read` sentinel'ом x/net,
  которого `E.IsClosedOrCanceled` из sing не знает; под гейтом `localClosed` (SPEC 076) `Read` теперь
  отдаёт `net.ErrClosed`, а если тело закрыл истёкший read-deadline — `os.ErrDeadlineExceeded`;
  `io.EOF` не подменяется. Правка на границе conn по образцу SPEC 082, `route/conn.go` не тронут,
  закрывает и `dl=h1`/`dl=h3`. Стражи `TestRoundTripLocalCancelIsNeutral`,
  `TestReadAfterLocalCloseIsErrClosed` (red-check на обеих правках), пакет под `-race`, стенды
  `lx-test`. `option/`, провод, дефолты — без изменений. Между lx.4 и lx.8 xhttp не менялся, так что
  обновление до lx.8 жалобу не закрывало. Живой A/B 2026-09-24 на двух узлах `vless+xhttp+reality`
  под urltest в selector'е (auto, stream-up, флап из четырёх outbound; переключения на живом download):
  lx.8 — 13/13/15 строк ERROR `response body closed`, HEAD — 0/0/0 при тех же соединениях и всех curl
  200; `cause=failing` — 0 у обоих (на быстрых узлах дефект брейкера вживую не проявляется, его держит
  юнит). ⚠️ Подтверждение репортёра впереди.

#### v1.14.1-lx.8

- 🔗 **gRPC `service_name` с ведущим `/` = custom path в конвенции Xray**
  ([SPEC 093](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/093-GRPC_SERVICE_NAME_CUSTOM_PATH/SPEC.md),
  [singbox-launcher#130](https://github.com/Leadaxe/singbox-launcher/issues/130)).
  Симптом: сервер Xray с `serviceName: "/xxx/something/Tun"` (обычно за nginx с таким же `location`)
  недостижим — `v2ray-grpc: unexpected status: 404 Not Found`. Причина: lite-клиент экранировал всё
  значение целиком и слал `/%2Fxxx%2Fsomething%2FTun/Tun`. Теперь ведущий `/` включает форму Xray:
  сегменты экранируются по отдельности, последний сегмент — имя стрима, хвост `|…` отбрасывается;
  `/a/b/Tun` уходит на провод как `/a/b/Tun`. Без ведущего `/` всё байт в байт как было
  (`a/b` → `/a%2Fb/Tun`, = старая форма Xray) — страж `TestOldFormUnchanged`. Логика — форк-нативный
  пакет `common/grpcname` (порт `getServiceName`/`getTunStreamName`), правки с маркером
  `// lx: SPEC 093` в `transport/v2raygrpclite/{client,server}.go` и `transport/v2raygrpc/custom_name.go`.
  lite-сервер по-прежнему сравнивает декодированный путь (мягче Xray). Проверка: `:path` клиента
  снят голым h2c-листенером и сверен с тем, что вычисляет Xray; сверка с исходниками Xray и grpc-go
  (`:path` сырой, разрез по последнему `/`). ⚠️ Против живого Xray **не прогонялось** — ждём
  подтверждения репортёра. Дока: [protocols-transports §4.1](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/protocols-transports.ru.md).

#### v1.14.1-lx.7

- 🏷️ **Ошибка конфигурации называет элемент: тип и тег, а не только индекс**
  ([SPEC 092](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/092-INIT_ERROR_NAMES_TAG/SPEC.md)).
  Было: `initialize outbound[0]: invalid short_id`. Стало:
  `initialize outbound[0] vless[proxy-de-1]: invalid short_id`. Отказ `box.New` на конфиге называл
  элемент только порядковым номером, а приложения-потребители (LxBox §455, лаунчер, `lxd apply`)
  показывают текст ядра дословно — у пользователя в подписке сотня узлов с тегами, а не с номерами,
  и по индексу он не находит, какой именно узел чинить. При этом тип и тег в каждом цикле
  инициализации **уже вычислены** строкой выше, для имени логгера (`outbound/vless[proxy-de-1]`), —
  ошибка просто их не использовала. Новый хвост ` <type>[<tag>]` повторяет ровно эту форму, чтобы
  текст ошибки и строка лога читались как одно и то же имя. Правка в `box.go`, маркер
  `// lx: SPEC 092`, шесть индексированных циклов: DNS server, endpoint, inbound, service, outbound,
  certificate provider. Границы: апстримный префикс `initialize <kind>[<i>]` сохранён **дословно**
  (на него могут матчить существующие парсеры) — новое только между `]` и двоеточием; без явного
  тега хвост даёт `vless[0]`, тип всё равно полезен; слово «kind» апстримное, включая регистр
  (`DNS server`, `certificate provider`). Ошибки **внутри** конструкторов (`invalid short_id`,
  `unknown udp_relay_mode: …`) не менялись — тег добавляет обёртка в `box.New`, а не каждый
  протокол; формат логгеров, Clash API, gRPC/lxd и libbox-сигнатуры не тронуты. Страж
  `lx-test/initerr/init_error_names_tag_lx_test.go` (`with_utls`): три кейса — outbound `vless`
  с тегом → `initialize outbound[0] vless[proxy-de-1]: `, он же без тега → `outbound[0] vless[0]`,
  inbound `mixed` с `tls.enabled` без сертификата → `initialize inbound[0] mixed[in-local]: `;
  red-check пройден — до фикса все три давали голый индекс. Код апстримный; реестр
  [HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/004-HOTFIXES/FEATURE.md)
  дополнен: условие снятия — апстрим включит тип/тег в текст сам, файл апстримный и несёт швы других
  SPEC, маркер проверять на каждом мерже.
- 📎 **Кто попросил.** LxBox, 2026-09-18, после приёма пина `v1.14.1-lx.5`: экран ошибки конфигурации
  показывает строку ядра как есть, и на подписке из сотни узлов индекс не помогает найти виновника.
  Разбор текста на стороне приложения при этом не нужен — хвост добавлен так, что старый префикс
  остался на месте.
- 📌 **Не меняются:** конфигурация (новых ключей нет), провод любых протоколов, дефолты, формат
  логгеров, Clash API, gRPC/lxd и libbox-сигнатуры, наборы тегов desktop/router/AAR, Go-тулчейн
  1.26.8, четыре сабмодуля. База апстрима `v1.14.1` без изменений; известный дрейф `upstream/stable` —
  **10** коммитов (с бампом `wireguard-go` v0.0.7) — по-прежнему намеренно отложен на отдельный синк,
  см. ноты lx.4.

#### v1.14.1-lx.6

- 🧹 **`tuic.udp_relay_mode`: опечатка теперь ошибка конфигурации, а не тихий `native`**
  ([SPEC 091](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.md) §1).
  Было: в апстримном `switch` по `options.UDPRelayMode` нет ветки `default`, поэтому `"qiuc"`, `"Native"`,
  `"udp"` и любое другое значение молча означали `native` — пользователь, написавший `quic` с опечаткой,
  получал не тот режим UDP-релея и никакого сигнала об этом. Соседняя опция `congestion_control` при
  опечатке даёт ошибку `unknown congestion control algorithm: <value>` (из `sing-quic`), то есть
  поведение расходилось внутри одного outbound'а; документация апстрима знает ровно два значения —
  `native` и `quic`. Стало: `unknown udp_relay_mode: <value> (expected native or quic)` при загрузке
  конфига. Правка в `protocol/tuic/outbound.go`, маркер `// lx: SPEC 091`. Границы не меняются: пустая
  строка по-прежнему = `native` (документированный дефолт), а проверка конфликта `udp_over_stream` +
  `udp_relay_mode` осталась **выше** новой ветки — конфликт двух заданных опций важнее опечатки в одной.
  Стражи `TestLxTUICUnknownUDPRelayModeRejected`, `TestLxTUICKnownUDPRelayModesAccepted`,
  `TestLxTUICUDPOverStreamConflictStillWinsOverTypo` в `protocol/tuic/udp_relay_mode_lx_test.go`, red-check
  пройден — до фикса `"qiuc"` конструировал outbound без единой ошибки. Код апстримный, `switch` без
  `default` там с появления tuic-outbound'а; реестр
  [HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/004-HOTFIXES/FEATURE.md)
  дополнен: условие снятия — апстрим добавит `default` (или валидацию в `option`), файл апстримный,
  маркер проверять на каждом мерже.
- 🧹 **`masque`, `profile: "standard"` без `uri`: один текст ошибки вместо двух разных**
  ([SPEC 091](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.md) §2).
  Было: `resolveVHTTP` вызывался **раньше** проверки `uri`, поэтому забывший `uri` видел разное в
  зависимости от `vhttp`: при `h2` — `masque: vhttp h2 is not implemented for the standard profile`
  (верно по сути, но не про то — уводило чинить `vhttp`, после чего человек упирался во вторую ошибку), при
  `h3`/`auto`/не задано — `masque: uri is required for the standard profile`, которая не говорила, **что**
  туда писать. Стало: проверка `uri` поднята сразу за `resolveLegacyOptions` (legacy-поля могут его
  заполнять — поэтому не выше), и её текст самодостаточен:
  `masque: uri is required for the standard profile — set it to the server's CONNECT-IP request URI, e.g. https://<host>/.well-known/masque/ip/*/*/`.
  Значение уходит в запрос Extended CONNECT как есть — ядро в нём ничего не подставляет, поэтому в тексте
  форма полного туннеля RFC 9484 со звёздочками, а не выдуманные плейсхолдеры. Ошибка про h2 на `standard`
  осталась прежней, но теперь до неё доходят только конфиги, у которых `uri` есть. Профиль `cloudflare`
  (`uri` по умолчанию из профиля) не тронут. Правка в форк-нативном `protocol/masque/outbound.go`, маркер
  `// lx: SPEC 091`; стражи `TestLxMASQUEStandardWithoutURIIsOneError`,
  `TestLxMASQUEStandardH2StillRejectedWhenURIIsSet`, `TestLxMASQUECloudflareNeedsNoURI` в
  `protocol/masque/standard_uri_lx_test.go`, red-check пройден — до фикса `vhttp: h2` без `uri` давал
  ошибку про h2. Фраза про обязательность `uri` на `standard` добавлена в `docs-lx/lx-config.md` §4 и
  русскую пару.
- 📎 **Кто нашёл.** Обе заявки — от DRIFT-инвентаря контракта лаунчера (DRIFT 131 §8.3), 2026-09-18: ядро
  молча или невнятно реагировало на неверный конфиг. В лаунчере и LxBox свои гарды на оба поля остаются —
  UX-защита до текста ядра.
- 📌 **Не меняются:** конфигурация (новых ключей нет), провод tuic и masque, дефолты (`udp_relay_mode: ""`
  = `native`, `masque.uri` по профилю), наборы тегов desktop/router/AAR, Go-тулчейн 1.26.8, четыре
  сабмодуля. База апстрима `v1.14.1` без изменений; известный дрейф `upstream/stable` — **10** коммитов
  (с бампом `wireguard-go` v0.0.7) — по-прежнему намеренно отложен на отдельный синк, см. ноты lx.4.

#### v1.14.1-lx.5

- 💥 **REALITY `short_id` длиннее 16 hex-символов больше не роняет процесс**
  ([SPEC 090](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/090-REALITY_SHORT_ID_OVERFLOW_PANIC/SPEC.md)).
  Было: вместо ошибки конфигурации — паника `index out of range [8] with length 8`. `sing-box check`
  падал без внятного сообщения, `run` / libbox `Start` / `lxd apply` убивали **весь** процесс (не
  «узел с ошибкой», а мёртвый VPN), inbound `vless` + `tls.reality` на сервере/роутере — при старте.
  Причина: `encoding/hex.Decode` пишет `len(src)/2` байт в `dst`, не сверяясь с его ёмкостью, поэтому
  при `len(short_id) > 16` запись выходит за границы `[8]byte` **внутри** самого `hex.Decode`;
  стоящая следом апстримная проверка `decodedLen > 8` мёртвая — управление до неё не доходит.
  Стало: `len(short_id) > 16` отвергается **до** декодирования, с апстримным текстом `invalid short_id`
  (на сервере — `invalid short_id[<i>]: <value>`, как у соседней ошибки); проверка после декодирования
  снята как мёртвая. Правка в обеих точках — `common/tls/reality_client.go` и
  `common/tls/reality_server.go`, маркер `// lx: SPEC 090`. Легальные значения не меняются: пустая
  строка = нулевой short_id, 1…16 hex; нечётная длина (`"abc"`) и не-hex (`"zz"`) по-прежнему дают
  `decode short_id`, как раньше. Стражи `TestLxRealityShortIDTooLongRejected` и
  `TestLxRealityServerShortIDTooLongRejected` в `common/tls/reality_client_lx_test.go` (`with_utls`),
  red-check пройден на обеих сторонах — до фикса оба роняли процесс тестов паникой в `hex.Decode`.
  Код апстримный, ровесник REALITY (2023-02/03), в текущем `upstream/stable` дословно тот же; наших
  правок в этом месте не было. Найдено DRIFT-инвентарём контракта LxBox/лаунчера на пине
  `v1.14.1-lx.4`; приложения (LxBox §343, лаунчер) такое значение отбрасывают у себя, поэтому их
  пользователей не било — било голое ядро с рукописным конфигом, подписки с мусорным `sid=` при
  отключённом клиентском гарде и серверные конфиги. Реестр
  [HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/004-HOTFIXES/FEATURE.md)
  дополнен: условие снятия — апстрим добавит проверку длины до `hex.Decode`; файлы апстримные,
  маркер проверять на каждом мерже.
- 📌 **Не меняются:** конфигурация, провод, наборы тегов desktop/router/AAR, Go-тулчейн 1.26.8,
  четыре сабмодуля. База апстрима `v1.14.1` без изменений; известный дрейф `upstream/stable` —
  **10** коммитов (с бампом `wireguard-go` v0.0.7) — по-прежнему намеренно отложен на отдельный
  синк, см. ноты lx.4.

#### v1.14.1-lx.4

- ✂️ **REALITY-узлы больше не игнорируют `fragment` / `record_fragment`**
  ([SPEC 088](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.md)).
  Апстримный `RealityClientConfig.ClientHandshake` строит `utls.UClient` на голом соединении, минуя
  обёртку `tlsfragment`, которую получают STD- и uTLS-клиенты: опции принимались конфигом и молча не
  действовали, а дефолт [SPEC 060](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)
  (`record_fragment` под `detour`) до REALITY не доходил. Теперь uTLS- и REALITY-клиент берут обёртку из
  одного helper'а `wrapClientConn`. Новых ключей нет. Стражи в `common/tls/reality_client_lx_test.go`
  (тип `NetConn()` по матрице флагов; по проводу: без флагов одна TLS-запись, с `record_fragment` — две),
  red-check пройден. Поможет ли фрагментация на сети, где теряется длинный ClientHello, — решает сеть;
  полевой прогон у репортёра LxBox #142 впереди.
- 🔑 **`tls.reality.key_share`: `hybrid` / `classical`**
  ([SPEC 089](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089),
  противовес [SPEC 083](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-083)).
  По-узловой выбор, нести ли в REALITY ClientHello гибридный key share `X25519MLKEM768`. Повод —
  LxBox #142: на одном мобильном операторе гибридное приветствие `chrome` (1720 байт, два TCP-сегмента)
  теряется, апстримное (594 байта, один сегмент) проходит; у Xray-клиента тот же симптом (XTLS#6256).
  `""` — как несёт отпечаток (поведение 083 без изменений); `classical` — `X25519MLKEM768` вырезается из
  `supported_groups` и `key_share`, как делал апстрим до 083 (**только Xray < v26.9.8**, новые серверы
  такого клиента отвергают); `hybrid` — гибрид обязателен, на отпечатке без него (`edge`, `ios`, …)
  явная ошибка вместо тихого `reality verification failed`. Опечатка в значении отвергается при
  построении outbound'а. Контракт `AuthKey` 083 не тронут. Остаток — проводка в LxBox/лаунчер.
- 📌 **База и дрейф.** База upstream/stable без изменений — `9dddbefb2` = v1.14.1+2. Дрейф на момент
  среза: `upstream/stable` впереди на **10** коммитов — 5 отложенных ещё в lx.2/lx.3 (`103f3af14`
  network reset dispatch, TestFlight/App Store ×3, systemd reload) и 5 новых (`00004faf9` API dashboard
  default HTTP client, `930d04e8b` docs min_version, `96454e260` initial WireGuard handshake for domain
  peers, `55d370e5d` command client cancellation, `42ec517d5` implicit default DNS/outbound initialize
  stage) с бампом `wireguard-go` v0.0.6 → v0.0.7 и `asc-go`. WireGuard-часть требует сначала перевести
  форк-сабмодуль `submodules/wireguard-go` на v0.0.7 (раннбук §1), поэтому весь набор **сознательно
  отложен** на отдельный синк. Версии зависимостей (§2a) сверены: Go 1.26.8 = stable, `go.mod` `go 1.25.5`,
  cronet, JDK 17, protoc, `upstream.version` 1.14.1 совпадают; NDK r28c и мажоры actions — наши пины
  с `lx:`-причиной; расхождение `require` — только упомянутые два модуля из недомерженного апстрима.

#### v1.14.1-lx.3

- 🧭 **REALITY `fp=safari` проходит на Xray ≥ v26.9.8**
  ([SPEC 087](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/086-UTLS_FORK/HISTORY.md#task-087),
  продолжение [SPEC 086](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/086-UTLS_FORK/HISTORY.md#task-086)).
  Тот же приём, что для `firefox`: в форк `submodules/utls` ([Leadaxe/utls-lx](https://github.com/Leadaxe/utls-lx))
  перенесён третий коммит refraction `aa6edf4` — пресет `HelloSafari_26_3` с `X25519MLKEM768` перед
  `X25519`; `HelloSafari_Auto` = 26.3 (было Safari 16.0 без гибрида). Cherry-pick без конфликтов,
  собственных правок библиотеки нет. Структура ClientHello Safari 26.3 совпала с refraction
  (scratch-сравнение по сырым байтам). Страж `common/tls/utls_firefox148_lx_test.go` расширен:
  `safari` = Safari 26.3, гибрид перед X25519 по разу у `chrome`/`firefox`/`safari`. Стенд на Mac
  2026-09-16 (Xray на loopback): v26.9.9 — `fp=safari` 204 ×3 (ядро lx.2 — `reality verification
  failed` ×3), v26.7.28 и v26.7.11 — 204, `chrome`/`firefox` без регрессии. Решение владельца
  2026-09-16: `edge`, `ios`, `android`, `360`, `qq` остаются без гибрида — пресетов с ним нет ни у
  metacubex, ни у refraction (у самого Xray-core та же граница), подмена на уровне приложений
  (LxBox §281, лаунчер), ядро их не трогает. База апстрима и дрейф — как в lx.2 (`v1.14.1`,
  `upstream/stable` впереди на те же 5 коммитов, не взяты), Go 1.26.8 без изменений.

#### v1.14.1-lx.2

- 🦊 **REALITY `fp=firefox` снова проходит на Xray ≥ v26.9.8**
  ([SPEC 086](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/086-UTLS_FORK/HISTORY.md#task-086),
  продолжение [SPEC 083](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-083),
  issue [#22](https://github.com/Leadaxe/sing-box-lx/issues/22), полевой отчёт
  [singbox-launcher#124](https://github.com/Leadaxe/singbox-launcher/issues/124)). 083 вернула
  гибридный key share `X25519MLKEM768` в ClientHello, но в `metacubex/utls` v1.8.7 он есть только у
  chrome-пресетов: `firefox` там — Firefox 120 без гибрида, и сервер `XTLS/REALITY@8cdf7bf` отсекает
  его так же тихо (`reality verification failed`). metacubex Firefox 148 не несёт и внешних PR не
  принимает, апстрим sing-box сидит на той же библиотеке, а на первоисточник
  `refraction-networking/utls` перейти нельзя — на metacubex-ветке стоят REALITY-сервер и
  `go:linkname` из `common/badtls`/`common/ktls`. Решение — четвёртый форк-сабмодуль
  `submodules/utls` = [Leadaxe/utls-lx](https://github.com/Leadaxe/utls-lx): metacubex `v1.8.7` +
  два cherry-pick из refraction (`fc716b2` — пресет `HelloFirefox_148` и reuse одного X25519-ключа
  между гибридной и классической записями key share, `ddebe39` — та же механика через
  байт-маркеры); собственных правок библиотеки нет, единственный конфликт — блок import
  (`internal/mlkem` metacubex вместо `crypto/mlkem`), путь модуля не менялся, linkname резолвятся
  (сборка полным `LX_TAGS` и кросс-сборка android/arm64). `replace github.com/metacubex/utls =>
  ./submodules/utls` в `go.mod`; `"firefox"` по-прежнему смотрит в `HelloFirefox_Auto`, который
  теперь = 148. Структура ClientHello Firefox 148 совпала с refraction по сырым байтам
  (scratch-сравнение; единственное отличие — случайный AEAD в ECH GREASE, монета у обеих
  библиотек). Страж `common/tls/utls_firefox148_lx_test.go`: `firefox` = Firefox 148; у `chrome` и
  `firefox` `X25519MLKEM768` перед `X25519` по одному разу (это же — проверка 083 §6 на каждом
  мерже, теперь в CI); X25519-хвост гибрида == отдельная запись `X25519`, `Ecdhe` и `MlkemEcdhe` —
  один ключ (контракт `AuthKey` 083 под reuse). Стенд на Mac 2026-09-16 (Xray на loopback, как в
  083): v26.9.9 — `fp=firefox` 204 ×3 (ядро до фикса — `reality verification failed` ×3), v26.7.28
  и v26.7.11 — 204, `fp=chrome` без регрессии на всех трёх, контроль с dest `www.cloudflare.com` —
  204. Остальные не-chrome отпечатки (`safari`, `ios`, `edge`, `android`, `360`, `qq`) не
  трогались — отдельное решение (#22). Сопровождение: дрейф теперь четырёх сабмодулей разбирается
  до мержа ядра (раннбук §1.1 — сверка тега `metacubex/utls` и двух коммитов поверх); условие
  снятия — metacubex выпустит тег с Firefox 148 и reuse. Полевой прогон — за владельцем.
- 🧟 **Отмена dial-контекста прерывает `encryption`-хендшейк VLESS**
  ([SPEC 050](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) §2,
  критерий приёмки 2). `ClientInstance.Handshake` заканчивается блокирующим `io.ReadFull`
  ответа сервера. На узле, который принимает соединение и молчит, этот read не возвращается
  никогда: у голого TCP-conn нет своего read-дедлайна, а в XHTTP тело ответа позднесвязанное —
  `Read` паркуется раньше, чем появляется что таймаутить. Вмешаться сверху нечем: conn ещё не
  отдан наверх, вызывающий всё ещё внутри `DialContext`. Это был последний неограниченный wait
  в dial-пути: write-сторона получила дедлайн ещё в исходной задаче, а read-сторона осталась ни
  с чем после того, как SPEC 077 снял сторож уровня транспорта. Фикс — `guardHandshake`
  (`protocol/vless/lx_encryption.go`): закрытие conn — единственный рычаг, достающий до
  припаркованного read, поэтому guard владеет conn до возврата хендшейка, а заявка атомарна в
  обе стороны (`claimed.CompareAndSwap`) — хендшейк, успевший в момент смерти контекста,
  выигрывает и сохраняет свой conn; сработавший первым guard не отдаёт наверх conn, который лишь
  выглядит здоровым. Двойного закрытия нет ни на одном пути; при неотменяемом контексте горутина
  не запускается. Это **не** возврат dial-context watchdog, снятого SPEC 077: тот жил внутри
  транспорта и продолжал слушать после возврата `DialContext`, ломая пулящих потребителей (пул
  DNS отменяет dial-контекст сразу по возврату диала — контракт `net.Dialer`); этот guard
  останавливается до выхода из `wrapEncryption`, контракт SPEC 077 §2 держится. Red/green:
  `protocol/vless/lx_encryption_guard_test.go` — отмена ctx прерывает хендшейк и закрывает conn,
  guard не переживает хендшейк (граница SPEC 077 §2), при неотменяемом контексте горутина не
  стартует; инстанс `encryption` в тестах настоящий, инициализированный `Init` реальным
  X25519-ключом (у пустого `ClientInstance` `Handshake` возвращает `uninitialized` немедленно,
  до блокирующего чтения дело не доходит, и тест проходил бы по ложной причине); проверено
  откатом guard'а, `-race` чист, утечки горутин нет на 200 прогонах с живым контекстом.
  **Побочно закрыт стенд `lx-test/zombie`**: `TestURLTestZombieDoesNotSurviveRestart` был
  красным на `lx.36` и на выпущенном `v1.14.0-lx.39` (проверено прогоном на самом теге) —
  теперь зелёный, весь `go test ./...` под `LX_TAGS` без падений. Остаток SPEC 050 прежний:
  живой XHTTP-узел и device-верификация по `dumpStacks()` (критерии 3–5).
- 📌 **База апстрима и дрейф.** База без изменений — `v1.14.1` (`9dddbefb2` + 2), мержей
  апстрима в этот тег не было. На момент среза `upstream/stable` впереди на 5 коммитов:
  `10e9f86bc` Fix systemd daemon reload after package installation, `c3074cc48` Fix TestFlight
  publish being skipped on stable, `b6e8d9845` Add App Store review submission command,
  `dbe8c0833` Fix TestFlight publish picking builds of other versions, `103f3af14` Bind network
  reset dispatch to manager lifecycle (`route/network.go`). В хотфикс-релиз намеренно не взяты —
  приедут следующим синком. Go-тулчейн `1.26.8` без изменений (`go.version`). Форк-сабмодулей
  теперь четыре: `wireguard-go`, `sing-tun`, `gvisor` и новый
  [`utls`](https://github.com/Leadaxe/utls-lx) — сборка из исходников требует
  `git clone --recurse-submodules`, дрейф всех четырёх разбирается до мержа ядра
  ([раннбук §1](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lx-release-runbook.ru.md)).

#### v1.14.1-lx.1

Стабильный релиз: перевод форка на новую базу апстрима **sing-box `v1.14.1`** плюс бамп
Go-тулчейна. Наших изменений поведения нет — всё содержимое пришло из апстрима.
Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.1-lx.1.md`](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/releases/v1.14.1-lx.1.md).

**Нумерация.** Апстрим выпустил `v1.14.1`, поэтому `upstream.version` → `1.14.1` и счётчик
линии начинается заново: `1.14.1-lx.1`, а не `1.14.0-lx.40`. Предыдущая линия закрыта на
`v1.14.0-lx.39`.

**Что вошло:**

- ⬆️ **База апстрима: `upstream/stable` b7eb49bb8 (`v1.14.0` + 33) → 9dddbefb2** — тег
  `v1.14.1` (`1ac1a339c`) плюс два коммита апстрима сверху. Мерж `78237b737`, дрейф снова 0.
  Из апстрима приехало: дедупликация DNS-запросов после неудачного обмена (`f2bc7cff5`),
  OOM-killer timer на darwin больше не перезапускается из memory-pressure-колбэка после
  остановки (`b5d5338e5`), пробуждение инстанса после device pause на iOS (`54e5c497b`),
  чтение имени процесса из `comm` в resolved-фолбэке (`c827ec830`), а также бампы
  зависимостей: `bbolt` (краш на битом файле кеша), `sing` v0.9.3 → v0.9.4 (распознавание
  ошибок закрытого соединения на Windows), `tailscale` mod.4 → mod.5 (netmap expiry timer
  держал живым закрытый endpoint).
- 🧩 **Конфликты мержа — два, оба разобраны вручную.**
  - `dns/client.go`: апстрим переписал дедупликацию (`chan struct{}` → `exchangePending`,
    выделен `continueExchange`, `finishExchange` принял `err`). Все наши швы сохранены —
    SPEC 018 (`transport`-аргумент в `log*`, `emitFailedQuery` на loopback / rejected-cached
    / rejected), SPEC 035 (`dnstrack` для `DNSTypeGroup`), SPEC 022 §3 (fresh-hit в
    `questionCache`). Шов SPEC 018 для ошибки обмена **переехал** из `Exchange` и
    `ExchangeAsync` в единую точку `finishExchange`: апстрим централизовал там обработку
    `err`, и дублировать его в двух вызывающих стало нечем. Новый путь `sharedResponse`
    (дедуплицированный ждун получает чужой ответ) идёт через `finishExchange` с `err=nil` и
    эмитит своё событие каждому заявителю — дублей нет, семантика потока SPEC 018 прежняя.
  - `go.sum`: механический, взята upstream-сторона.
- ✅ **Автослияние проверено вручную** (правило «автослияние ломает молча»): `go.mod`
  сохранил все `replace`-блоки на форк-сабмодули, четыре guard'а `early-rpc-guard`
  (SPEC 047) в `experimental/libbox/command_server.go` на месте; новый апстримный
  `endDevicePause` в guard'е не нуждается — сам проверяет `instance`/`PauseManager`.
- 🔒 **Страж SPEC 085 на новом sing.** `TestLxUpstreamSocksClientDialsUnspecifiedBind`
  зелёный на `sing` v0.9.4: апстрим по-прежнему не нормализует BND.ADDR, обёртка
  `relayDialer` остаётся нужна. Условие её снятия не наступило.
- 🧰 **Go-тулчейн `go.version`: go1.26.7 → go1.26.8** (`090f7ce94`, отдельным коммитом от
  мержа — чтобы откатывался независимо). Апстрим поднял тулчейн в `9713a546e`; их workflow
  и `setup_go_for_{windows7,macos1013}.sh` приехали мержем на 1.26.8, наш пин сравнялся с
  ними. У Go на дату релиза есть 1.27.1 — ориентир прежний, `upstream/stable`.
- Форк-сабмодули (`wireguard-go` 6383749, `sing-tun` 6f13ebc, `gvisor` 117243aa) **не
  менялись**: их версии совпадали с `upstream/stable` ещё до мержа. Набор тегов desktop/
  router/AAR прежний.

**Проверено:** `make -f Makefile.lx lx-build` полным `LX_TAGS` на go1.26.8; полный
`go test ./...` под теми же тегами с `-ldflags "-checklinkname=0"`; стенды `lx-test/chain`
и `lx-test/startclose` зелёные; `gofmt` чист; dry run всей релизной матрицы.
`lx-test/zombie` (`TestURLTestZombieDoesNotSurviveRestart`) красный — предсуществующий, не
следствие мержа: проверено прогоном на выпущенном `v1.14.0-lx.39`, падает идентично, и мерж
не тронул ни одного файла в тракте urltest/group.

**Не гонялось:** AAR на реальном устройстве.

#### v1.14.0-lx.39

Стабильный релиз: хотфикс UDP через SOCKS5-прокси с BND.ADDR `0.0.0.0`/`::`. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.0-lx.39.md`](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/releases/v1.14.0-lx.39.md).

**Что вошло:**

- 🛰 **socks5-outbound: TCP ходит, UDP молча нет с серверами, отвечающими на UDP ASSOCIATE
  `0.0.0.0`/`::`** ([SPEC 085](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md)).
  Отчёт Cultsonfire (Telegram, 2026-09-14, LxBox 2.23.1, ядро `lx.34`): публичные socks5-прокси,
  часть через `detour` на MASQUE; в v2rayNG/Xray те же прокси по UDP работают; без MASQUE картина
  та же. Корень в sing (`protocol/socks/client.go:161-167`, v0.9.0…v0.9.3, апстримный `dev` тоже):
  клиент диалит релей по `response.Bind` как есть, а для Go неопределённый хост означает локальную
  систему (документация `net.Dial`; на Mac dial `0.0.0.0:9` → `127.0.0.1:9`) — датаграммы уходили
  на loopback, ошибки нет. Xray подставляет адрес прокси (`proxy/socks/client.go:97-100`). Фикс в
  нашем слое, без форка sing и без копии его кода: `protocol/socks/udp_associate_lx.go` —
  `relayDialer`, обёртка dialer'а для `socks.NewClient`: sing сам делает хендшейк и сам диалит релей
  через переданный dialer (`client.go:162`), обёртка перехватывает этот единственный UDP-dial и
  нормализует адрес (unspecified/пустой BND.ADDR → адрес сервера из конфига с портом из ответа;
  порт 0 — ошибка; адрес из конфига, а не `tcpConn.RemoteAddr()`, который под `detour` — пир
  плеча); один шов `lx:begin socks-udp-bind` в `NewOutbound` (`protocol/socks/outbound.go`, +5
  строк, только `version: 5`; TCP/BIND/UoT проходят через обёртку как есть). Хендшейк, отмена по
  ctx и таймауты остаются в sing — копия его ветки отвергнута, чтобы не разойтись молча на бампе.
  Red/green: `protocol/socks/udp_associate_lx_test.go` — записывающий dialer (независим от ОС: на
  macOS/Linux dial на `0.0.0.0:port` уходит на loopback, и живой релей на 127.0.0.1 получил бы
  датаграмму и на старом коде), контракт с sing `TestLxRelayDialerNormalisesBind` («ровно один
  UDP-dial через переданный dialer, по адресу сервера» — упадёт, если sing начнёт диалить релей
  мимо), живой round-trip через настоящий `NewOutbound` (`[::]:port` при сервере на 127.0.0.1 —
  красный вживую на старом коде; `version: 4` — прежняя ошибка sing), `-race`; страж
  `TestLxUpstreamSocksClientDialsUnspecifiedBind` фиксирует текущее поведение sing и упадёт на
  бампе, когда апстрим починит сам — условие снятия. Реестр 004-HOTFIXES дополнен. Остаток: полевая
  проверка на прокси репортёра (диагноз по коду, дампа UDP-пути нет; дешёвая проверка — снять
  BND.ADDR одним хендшейком). Ноль правок в LxBox/лаунчере.
- База апстрима без изменений: `upstream/stable` b7eb49bb8 (`v1.14.0` + 33), дрейф 0.
  Desktop/router-бинарники и их набор тегов не меняются; AAR — тот же набор тегов, что в lx.38.

#### v1.14.0-lx.38

Стабильный релиз: Tailscale в Android AAR и хотфикс вложенных selector'ов. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.0-lx.38.md`](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/releases/v1.14.0-lx.38.md).

**Что вошло:**

- 🤖 **Android AAR несёт `with_tailscale` + 11 `ts_omit_*`** (коммит 682ae0426; решение
  владельца 2026-09-14 по контракту LxBox `## 13`, D-103: LxBox получает tailscale-узлы от
  лаунчера, поэтому endpoint `tailscale`, DNS-транспорт и сервис `derp` должны быть в
  рантайме). Правка — только `cmd/internal/build_libbox/main.go`: блок `lx:begin no-tailscale`
  заменён на `lx:begin tailscale` с апстримным mobile-набором как есть (`with_tailscale` +
  `ts_omit_logtail/ssh/drive/taildrop/webclient/doctor/capture/kube/aws/synology/bird`);
  комментарий в `Makefile.lx`. AAR теперь совпадает с desktop `LX_TAGS` по tailscale
  (там с 2026-09-04, lx.32). Замер на M1 Pro, go1.26.6, NDK r28c: `make lib_android` 11:58
  с тегом против 12:15 без — разницы нет, tailscale-код и так компилировался через `tailssh`
  под `with_gvisor`; `libbox.aar` 119 351 122 Б против 116 771 335 (+2,58 МБ, +2,2 %),
  arm64 `libbox.so` +1,96 МБ, символов `tsnet` 0 → 157, предупреждений сборки нет.
  LxBox гейтит tailscale-узел по версии ядра ≥ `1.14.0-lx.38` (`kTailscaleMinCoreVersion`).
  Устаревшие упоминания `lx:no-tailscale` поправлены: `lx-ci.yml`, шаблон нот в
  `lx-release.yml`, SPEC 004 (SPEC/PLAN/IMPLEMENTATION_REPORT); исторические записи
  changelog (lx.31, мерж 235) оставлены как есть с пометкой.
- 🔒 **Вложенные selector'ы: переключение внутреннего глушило весь трафик до рестарта —
  ABBA-дедлок `interrupt.Group`** ([SPEC 084](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md),
  [issue #20](https://github.com/Leadaxe/sing-box-lx/issues/20)). Репортёр (OpenWrt, `lx.35`,
  `global-auto-out → eu-auto-out → urltest → нода`, DoH с `detour: global-auto-out`) принёс
  goroutine-дампы с верным диагнозом: 609→981 goroutine, 67 в `sync.Mutex.Lock` внутри
  `common/interrupt` (47 `NewConn`, 11 `NewSingPacketConn`, 6 `Conn.Close`, 2 `Interrupt`).
  Корень: `Group.Interrupt` и три Close-обёртки закрывали нижележащее соединение **под**
  `g.access`; обёртка входящего SPEC 064 v2 (e3ebbbaf9, lx.25) дала вложенным selector'ам
  второй порядок вложенности — входящее `B(A(raw))`, dial через `detour` `A(B(raw))` —
  и `Interrupt(B)` (держит B, закрывает `A(raw)`) встречается с `Close` DoH (держит A,
  ждёт B). Наш регресс: у апстрима inbound-обёртки нет, порядок один, «Close под замком»
  ему безопасен. Фикс в примитиве (`common/interrupt/group.go`, `conn.go`, маркер
  `// lx: SPEC 084`): под замком только снятие записи из списка, нижележащий `Close` после
  `Unlock`; двойной `Close` допустим, как и раньше (`list.Remove` у sing — no-op для снятого
  элемента). Семантика `isExternal` и состав списка не менялись. Red/green:
  `common/interrupt/group_lx_test.go` (три обёртки, детерминирующий «затвор» — на старом коде
  все три подтеста падают по таймауту) и `protocol/group/interrupt_nested_deadlock_lx_test.go`
  (настоящие `Selector`'ы + `route.ConnectionManager`, сценарий репортёра — на старом коде
  виснет `SelectOutbound`); `go test -race` по `common/interrupt`, `protocol/group`,
  `protocol/chain`, компиляция под полным `LX_TAGS`. Обход для старых сборок:
  `interrupt_exist_connections: false` у внутреннего selector'а (закрывает путь через
  `Interrupt`, узкое окно «Close против Close» остаётся). Реестр 004-HOTFIXES дополнен,
  в SPEC 064 — пометка о побочном эффекте v2. Остаток: полевой прогон на конфиге репортёра.
- База апстрима без изменений: `upstream/stable` b7eb49bb8 (`v1.14.0` + 33), дрейф 0.
  Desktop/router-бинарники и их набор тегов не меняются.

#### v1.14.0-lx.37

Стабильный релиз, синхронизация с апстримом. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.0-lx.37.md`](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/releases/v1.14.0-lx.37.md).

**Что вошло:**

- ⬆️ **База апстрима: `upstream/stable` b7eb49bb8 (`v1.14.0` + 33, «Fix cronet-go»,
  2026-09-12)** — мерж de3ac74ff, merge-base a25ad8ce5 (предыдущий мерж 03e309113), 17 коммитов
  полной истории, 35 файлов. Прямой `git merge` дал 2 конфликта: `transport/wireguard/endpoint.go`
  (case-метки `onPauseUpdated`) и `go.sum`. Автослияния `protocol/group/selector.go`,
  `route/route.go`, `daemon/instance.go` сверены построчно — только lx-швы; snap-проверка
  файлов без lx-авторства чистая; маркеры SPEC 053/083 в `common/tls/reality_client.go` на месте.
  Тега у апстрима нет → `upstream.version` остаётся 1.14.0.
- 🔧 **Сабмодули синхронизированы ДО ядра** (раннбук §1):
  `submodules/wireguard-go` — cherry-pick abd9348 «conn: Reopen the bind when a connected
  socket stops working on darwin» (= v0.0.6) → 6383749 на `lx-awg2-v005`; конфликт один —
  апстрим удалил `receiveSingle` в `conn/msgx_darwin.go` вместе с нашей строкой `hasReserved`,
  гейт живёт в `makeReceiveMsgX`, `git diff v0.0.6` по файлу = одна lx-строка; тесты conn/device
  (AWG 3.x, SPEC 026/041/069/080/081) зелёные. `submodules/sing-tun` — merge `up/main` be4ce8d
  (= v0.9.3: netlink overrun в `monitor_linux`, auto-redirect pre-match/L3, bypass verdicts) →
  6f13ebc без конфликтов и без force-push, норма `git diff up/main HEAD` = `stack_system.go` +
  selfheal-тест (SPEC 040) держится. `submodules/gvisor` — пин апстрима не менялся.
- 😴 **WG-эндпоинт: `onPauseUpdated` только на `EventNetworkPause`/`EventNetworkWake`**
  (апстрим 6364d9a5f «Fix WireGuard endpoint stopping on device sleep»); наш guard `suspended`
  (SPEC 020/007) и детачед-диспетчер SPEC 071 сохранены. Тесты `endpoint_pause_dispatch_lx_test`
  шлют device-события как маркеры диспетчера — семантически не задеты.
- 🔁 **Selector: апстрим 515a73e4e пришёл к форме v1 SPEC 064** (в ветке ConnectionManager
  передаётся `s`, не `selected`). Обёртка входящего v2 остаётся ради handler-ветки; на ветке B
  соединение регистрируется дважды (входящее + исходящее), один `Interrupt` закрывает оба
  узла. Заметка в [SPEC 064 §2.1](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md);
  тесты `interrupt_selector_lx_test` зелёные.
- deps: `sing` v0.9.3, `sing-tun` v0.9.3, `wireguard-go` v0.0.6, `cronet-go` 0d28acc4
  (`.github/CRONET_GO_VERSION`; musl-зеркало `lx-musl-toolchain-mirror` запущено вручную под
  новый ключ).

**Проверено:** `go build ./...` (дефолт), `make -f Makefile.lx lx-build` + `lx-check`,
`go test ./...` без тегов и под полным `LX_TAGS` (`-checklinkname=0`), race-набор lx-ci
(`./lxd/ ./cmd/sing-box/`), кросс-сборка linux/amd64, linux/arm64, windows/amd64, android/arm64
(AAR-набор тегов), сборка и тесты обоих сабмодулей под darwin/linux/windows/android.
Единственный красный — стенд `lx-test/zombie` `TestURLTestZombieDoesNotSurviveRestart`, он
красный и на cbcc7935f (lx.36) с прежними сабмодулями (воспроизведено в worktree) — не
регрессия мержа, lx-ci его не гоняет; бисект lx.30…lx.36 — отдельная задача.
Не гонялось: AAR на реальном устройстве, живой AWG/WG-прогон после смены сабмодулей
(раннбук §1.4) — остаток на владельце.

#### v1.14.0-lx.36

Стабильный релиз, хотфикс. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.0-lx.36.md`](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/releases/v1.14.0-lx.36.md).

**Что вошло:**

- 🔐 **REALITY против Xray ≥ v26.9.8: узлы молча уходили на камуфляжный сайт
  (`reality verification failed`)** ([SPEC 083](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-083)).
  `XTLS/REALITY@8cdf7bf` (в Xray-core v26.9.8/v26.9.9) требует key_share `X25519MLKEM768`
  перед необязательным X25519 и без него проксирует соединение на `dest`. У нас гибрида не
  было, потому что апстримный `ClientHandshake` сам вырезал его из `SupportedCurves`/`KeyShare`
  (костыль `dbdcce20a` «Update utls to v1.7.2»); апстрим sing-box сломан так же
  (SagerNet#4520). Фикс в `common/tls/reality_client.go`: фильтр и второй
  `BuildHandshakeState` сняты — спека `HelloChrome_133` шлёт `GREASE, X25519MLKEM768, X25519`;
  `AuthKey` считается по `keyShareKeys.Ecdhe`, при nil — по `MlkemEcdhe` (порядок выбора
  сервера, как у Xray-клиента и mihomo). Стенд на Mac (loopback, Xray darwin/arm64): до патча
  против v26.9.9 все отпечатки — `verification failed`; после — `chrome` 204×3; против v26.7.28
  и v26.7.11 все отпечатки 204 до и после (регрессии нет). Не-Chrome отпечатки гибрида не несут
  и против нового Xray мертвы by design (паритет с Xray) — подмена на уровне LxBox (§281).
- ✅ **SPEC 053 (minClientVer 26.3.27) закрыта полевым прогоном** тем же стендом: Xray v26.7.11
  с незаданным `minClientVer` — 204; контрольная сборка с апстримными `1.8.1` —
  `hs.c.conn == conn: false`, `reality verification failed`.
- База апстрима без изменений: `upstream/stable` a25ad8ce5 (`v1.14.0` + 16). Дрейф 17
  коммитов (`b7eb49bb8`, `common/tls` не трогает) отложен сознательно: хотфикс, мерж — отдельной
  задачей.

#### v1.14.0-lx.35

Стабильный релиз, хотфикс. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.0-lx.35.md`](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/releases/v1.14.0-lx.35.md).

**Что вошло:**

- 🔥 **Issue #14, корень: утечка типа `http2.StreamError` из транспортных conn'ов →
  спин readLoop у потребителя** ([SPEC 082](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.md)).
  Профиль с lx.30: тел кадров 0.1 с из 36, `readRecordOrCCS` без детей, две readLoop в
  `runnable` на `x/net transport.go:1886` — кадров от CDN нет, крутится залипшая в
  `crypto/tls` ошибка, которую `run()` принимает за ошибку своего стрима. SPEC 076/077 к
  этому циклу не относились. Фикс: `common/badh2.HideStreamError` (тот же текст, без
  `Unwrap`) в шести точках XHTTP, в `v2rayhttp.HTTP2Conn` и `v2raygrpclite.GunConn`
  (поверх `baderror.WrapH2`, который пропускал `INTERNAL_ERROR`). Регрессия воспроизводит
  спин на Mac. Полевая проверка репортёром — по критерию §5 спеки.
- База апстрима без изменений: `upstream/stable` a25ad8ce5 (`v1.14.0` + 16), дрейф 0.

#### v1.14.0-lx.34

Стабильный релиз. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.0-lx.34.md`](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/releases/v1.14.0-lx.34.md).

**Что вошло:**

- 🔄 **Дрейф апстрима закрыт: база — `upstream/stable` a25ad8ce5 (`v1.14.0` + 16
  пострелизных коммитов).** Мерж `03e309113`: по subject не хватало 69 коммитов (по хешам
  308 — апстрим переписывает историю, testing-контент лежал у нас с другими хешами),
  реальный объём 207 файлов. Прямой `git merge` дал 125 конфликтов; 74 файла без наших
  коммитов взяты у апстрима как есть, 51 lx-файл прошёл per-file 3-way с чистой апстримной
  базой — настоящих конфликтов осталось 13, все на lx-швах. Три молчаливых автослияния
  (задвоенный `DNSResponseAddresses` в `adapter/inbound.go`, `protocol/tun/inbound.go`,
  `log/factory.go`) сняты сверкой zero-lx файлов с апстримом. `*.pb.go` регенерированы
  `protogen` из разрешённого `.proto` (наш rpc/message-блок + апстримное `certDomains = 15`).
  После мержа `merge-base == tip`, простой замер из
  [раннбука](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lx-release-runbook.md)
  снова работает.
- 📦 **Форк-сабмодули закрыты до мержа ядра** (`f74a67bc3`): `wireguard-go` → `d842fd5`
  = v0.0.5 (cherry-pick `conn: Add I/O activity callbacks to StdNetBind`, merge-base ==
  пин, слился чисто); `sing-tun` перепривит на `up/main` 1bd9bb8 (`8fac85a` — ровно то,
  что требует `go.mod` апстрима): взяты `Fix TCP NAT port reuse across address families`,
  `Fix panic on TCP packets of an unconfigured address family`, `Fix prerouting pre-match
  chain evaluated after DNAT`; SPEC 040 переложен поверх — `acceptLoop(listener, tcpNat,
  isIPv6)` из-за разделения `tcpNat4`/`tcpNat6`, старая линия сохранена как
  `lx-archive-20260905`. gvisor без изменений (пин 20260727 совпадает).
  `go list -m` всех трёх → `./submodules/*`.
- 🧭 **urltest переложен на новый апстримный прогон** (`URLTestOutbounds`/`urlTestBatch`,
  «Test nested groups recursively in URLTest» + «Fix URLTest group hang on unresponsive
  outbound»): пул round_robin и `passive_check`
  ([SPEC 019](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-019)),
  штрафы через хук `onAlive`
  ([SPEC 054](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-054)),
  batch-ctx
  ([SPEC 050](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md))
  сохранены. Сигнатуры приведены к апстримным: `RealTag(outboundManager, detour)`,
  `CheckOutbounds(ctx, force)`, `InterfaceUpdated(ctx)`, `ResetNetwork(ctx)`;
  `adapter.OutboundTag` удалён апстримом → `group.RealTag`. Изменение поведения:
  ручной URL-тест группы теперь всегда тестирует все узлы (апстримная семантика
  `force`), для round_robin — с перестройкой пула.
- ✂️ **Шов `needObservable` в `box.go` снят**: апстрим сам перестал форсить Clash-сервер от
  `PlatformLogWriter` (критерий снятия из
  [SPEC 014](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md)
  §3.3 выполнен). Ротация архива OOM-отчётов
  ([SPEC 039](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/039-REPORT_ARCHIVE_ROTATION/SPEC.md))
  перенесена в `OwnerCallback` нового `oomkiller.Recorder` и в `PromoteOOMDraftAt`.
- 🐛 **Гонка `NetworkManager.started`** (`0df95da5a`): lx-ci (`go test -race ./lxd/`)
  поймал апстримную data race — запись на стадии PostStart против чтения из фоновой
  горутины `updateInterface`, которую апстрим увёл в `go` («Handle network update
  callbacks in background»). Поле стало `atomic.Bool`; в `upstream/testing` фикса нет.
- 📥 **Из апстрима, заметное для форка:** DDR-запросы (`_dns.*` SVCB) отбиваются пустым
  ответом; инвертированные DNS-правила с адресными фильтрами из rule-set снова матчатся;
  fakeip UDP reply mapping; колбэки смены интерфейса в фоне с отменой предыдущего; двойной
  bind UDP-сокета при auto-detect; Clash-режим вынесен в `experimental/clashmode` и живёт
  без Clash-сервера (`GetClashModeStatus` в daemon); QUIC congestion control не проседает
  после простоя (TUIC/naive; из naive убраны `bbr2`-варианты); WG-эндпоинт дропает пакеты
  на не-IP адреса вместо ошибки (`common/iponly`); daemon «Fix start or reload race»;
  меньше аллокаций в правилах/логе/кеше; bbolt flock/recover; power report
  (`service/powerreport`) и непрерывный OOM-рекордер; websocket early data с smux/yamux.
  Зависимости: sing v0.9.0, sing-quic v0.7.0, quic-go mod.7, tailscale mod.4,
  NaiveProxy v150.0.7871.63-2 (`CRONET_GO_VERSION` → 45832ab0, musl-зеркало
  перезапущено).
- 🧰 **Тулчейн:** апстримные workflow и win7-скрипт — go 1.26.7 (взяты как есть), наш пин
  `go.version` остаётся go1.26.6 до девайс-прогона AAR
  ([SPEC 044](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md));
  `release/LDFLAGS` без `tlsunsafeekm`; `Make badlinkname without bad linkname` не снимает
  `-checklinkname=0`.
- ✅ **Проверки:** `go build ./...`, полный `LX_TAGS` (`lx-build` + `lx-check`), `go vet`
  и `go test` горячих пакетов под lx-тегами, `go test -race` lxd с тегами lx-ci (×3),
  lx-ci на пуше и ручной полный прогон (cross, musl, AAR); ядро подменено в лаунчере
  владельца (darwin/arm64).

#### v1.14.0-lx.33

Стабильный релиз. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.0-lx.33.md`](releases/v1.14.0-lx.33.md).

**Что вошло:**

- ✨ **Снифферы VPN/VoIP для LAN-трафика: `wireguard`, `openvpn`, `ike`, `tailscale`,
  `sip`** ([FEATURE 016-SNIFF](../SPECS/FEATURES/016-SNIFF/FEATURE.md),
  [SPEC 078](../SPECS/TASKS/078-WIREGUARD_PACKET_SNIFFER/SPEC.md),
  [SPEC 079](../SPECS/TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md)). Форма первого
  пакета клиента, каждый сниффер — отдельный `common/sniff/*_lx.go`, апстримные
  снифферы не правятся: wireguard — типы 1/2/3 по точным размерам 148/92/64, тип 4
  `len>=32 && (len-32)%16==0`, резервные байты свободны (WARP); openvpn —
  `HARD_RESET_CLIENT_V2/V3` plain/tls-auth/tls-crypt, TCP за 2-байтной длиной; ike —
  ISAKMP `IKE_SA_INIT` (v2) и Main/Aggressive (v1), non-ESP-маркер на 4500; tailscale —
  disco по магии `TS💬`; sip — request-line, `domain` из Request-URI (UDP и TCP).
  Имена работают в `sniffer` sniff-действия и в `protocol` правил. В дефолтные списки
  включены под маркером `lx:begin sniff-lx` (`route/route.go`, `route/rule/rule_action.go`,
  `constant/protocol.go`): packet — после `stun` и **до** uTP (апстримный uTP принимал
  `01 00 …` за ST_DATA, и plain WG с LAN помечался `bittorrent`), stream — после `rdp`.
  Юниты (+race), перекрёстный тест дефолтного порядка, прогон через direct-inbound
  бинаря. Дока: `docs-lx/lx-sniff{,.ru}.md`, строки в `docs/configuration/route/sniff{,.zh}.md`.
- 🐛 **AWG: приём больше не теряет data-пакеты при широких `h1–h4`**
  ([SPEC 081](../SPECS/TASKS/081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.md)).
  Референсный порядок классификации (init → response → cookie → transport) присваивал
  data-датаграмму handshake-кандидату по случайному слову типа: ровно `s1+148` байт у
  AWG2 (≈8 % таких пакетов при диапазонах из экспортов), любой крупнее при
  `random_trailers` AWG 3.1. Теперь датаграмма с одним из наших живых receiver index за
  словом типа transport классифицируется как данные первой; промах — прежний порядок,
  провод не меняется. Uplink (приёмник сервера) — как раньше. Red/green e2e с
  детерминированной коллизией размера (`s1=44`, `s4=0`, `h1=5-4294967295`). Сабмодуль
  `wireguard-go` → `6f0f7a2`.
- 📌 **Дрейф апстрима отложен сознательно** (как в lx.30–lx.32): `upstream/stable` ушёл на
  309 коммитов от нашей базы (`b5ebaa1fc`, `v1.14.0`), появились теги `v1.15.0-alpha.1/2`;
  мерж — отдельная задача класса SPEC 051 (сначала сабмодули, потом ядро). Релиз несёт
  снифферы и фикс приёма AWG поверх прежней базы. Сабмодули против `go.mod` сверены
  (wireguard-go `c6c8a83` ⊂ `lx-awg2-v005`, sing-tun `d677342` ⊂ HEAD, gvisor —
  снапшот 20260727).

#### v1.14.0-lx.32

Стабильный релиз. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.0-lx.32.md`](releases/v1.14.0-lx.32.md).

**Что вошло:**

- ✨ **AmneziaWG 3.0/3.1** ([SPEC 080](../SPECS/TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md)).
  Порт amneziawg-go `v0.2.19 → v3.1.20260828` в прививку `submodules/wireguard-go`:
  защита заголовка `header_protection_key` (ChaCha20, nonce из паддинга `s1–s4`, поэтому
  каждый ≥ 12), `content_padding_addition`, `random_trailers`, `disable_cookies`,
  диапазонные тайминги `rekey_after_time` / `rekey_timeout` / `reject_after_time` /
  `keepalive_timeout` / `max_handshake_attempts` и диапазонный
  `persistent_keepalive_interval` пира (`"25-35"`; число работает как раньше). Все
  поля на корне `wireguard`-endpoint, как и AWG2; экспорт Amnezia `amnezia-awg2`
  (`protocol_version 3.1`) переносится 1:1. Без `with_awg` новые поля (и диапазонный
  keepalive) отвергаются, число проходит. `sing-box check` ловит ключ с коротким
  паддингом и битый ключ с именем поля. Проверено против живого AWG 3.1-сервера:
  хендшейк с первой попытки, TLS, 1 МБ загрузка, rekey по диапазону. Отличие от
  референса: первый батч после старта переносится под актуальный `s4`, а не уезжает
  в старой раскладке. Новый CI-пример `lx-test/config/awg3_full.json`. Доки:
  `protocols-transports{,.ru}.md` §2.10, `lx-config{,.ru}.md`.
  Внутри `option`: `MagicHeader` стал алиасом общего `AWGRange`; тип
  `WireGuardPeer.PersistentKeepaliveInterval` — `AWGRange` (JSON-совместимо).
  Сабмодуль `wireguard-go` → `ba01446` (ветка `lx-awg2-v005`). Прогон перед тегом:
  юниты сабмодуля (в т.ч. `-race` по AWG), option/transport под обоими тегами,
  loopback-e2e двух экземпляров ядра для plain WG / AWG2 (диапазонные `h1–h4`, `s4=9`) /
  AWG3 через реальные UDP-сокеты, живой AWG 3.1-сервер. Android-AAR на устройстве
  не гонялся: протокольный код платформенно-нейтрален, но AWG2-пользователям на
  Android стоит проверить хендшейк на первом старте.
- 📌 **Дрейф апстрима отложен сознательно** (как в lx.30/lx.31): `upstream/stable` ушёл на
  308 коммитов от нашей базы (`b5ebaa1fc`, `v1.14.0`); затронуты все наши зоны
  (`box.go`, `route/`, `dns/`, wireguard-транспорт, `.pb.go`), мерж — отдельная задача
  класса SPEC 051 с проверкой сабмодулей до ядра. Релиз несёт только AWG3 поверх
  прежней базы.

#### v1.14.0-lx.31

Стабильный релиз. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.0-lx.31.md`](releases/v1.14.0-lx.31.md).

**Что вошло:**

- ✨ **`with_tailscale` в desktop- и роутерных бинарях** (решение владельца 2026-09-04,
  SPEC 004). Апстримные endpoint `tailscale`, DNS-транспорт `tailscale`, certificate
  provider и сервис `derp` теперь доступны во всех архивах релиза: darwin/windows ×
  amd64/arm64, Win7-386, linux-amd64/arm64/armv7/mipsle-softfloat (musl) и
  linux-mips-softfloat. Чистый Go, собирается `CGO_ENABLED=0` против наших сабмодулей
  wireguard-go/sing-tun/gvisor; проверено сборкой на всех шести целях и живым стартом
  endpoint'а на darwin (tsnet поднимается, уходит на control-plane в login). Цена — только
  размер: ~+13 МБ darwin/arm64 (49.8 → 63.2), ~+16 МБ mips softfloat (56.2 → 72.2).
  Android-AAR тег по-прежнему **не** несёт (`lx:no-tailscale` в `build_libbox`): у LxBox нет
  UI под tailscale, а это самая тяжёлая зависимость APK *(снято в lx.38 — D-103)*. Тег добавлен в `LX_TAGS`
  (`Makefile.lx`) и `BASE_TAGS` (`lx-ci.yml`); README/SPEC 004 обновлены.
- 📌 **Дрейф апстрима отложен сознательно:** `upstream/stable` ушёл на 308 коммитов от
  merge-base (замер 2026-09-04; 301 на момент lx.30). Мерж — отдельная задача класса
  SPEC 051 (813 файлов, задеты все наши зоны), в этот тег не берётся.

- 🔧 **MASQUE: idle-suspend туннеля по умолчанию выключен** (SPEC 021 B1, решение
  владельца 2026-09-03). Раньше без ключа `idle_timeout` туннель засыпал через 5 минут
  тишины на любой платформе — роутеры и десктопы платили за это полным QUIC-хендшейком +
  CONNECT-IP + новым gVisor-стеком на первом запросе после каждой паузы, а экономили ~6 МБ
  RSS и один keepalive-пакет в 30 с. Теперь suspend включает **только положительное**
  значение (`"5m"`); отсутствие ключа, `"0s"` и отрицательное равнозначны и держат
  туннель до закрытия outbound'а, его живость обеспечивает `keep_alive_period` (30s).
  Кто хочет прежнее поведение (батарейные хосты) — ставит `"idle_timeout": "5m"` явно.
  Ядро: `protocol/masque/outbound.go` (`idleWindow`), комментарий `option/masque.go`;
  тест `idle_default_lx_test.go`; доки §3.8 EN/RU, lx-config, SPEC 021 SPEC/CONFIG.

#### v1.14.0-lx.27

Стабильный релиз линии `lx.27` — сводит rc.1–rc.6. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.0-lx.27.md`](releases/v1.14.0-lx.27.md).

**Что вошло:**

- ✨ **Outbound `chain`** (SPEC 073, FEATURE 015) — виртуальная цепочка хопов из групп и
  узлов: порядок пакета, группы не копируются (хук в 5 точках дозвона), рантайм-звенья
  через штатный `detour` на внутренние теги `<tag>#i`, прозрачный `direct`, авто-MTU
  туннельных звеньев, `strip`/`rewrite`, наблюдаемость (`detourList`, RPC `GetChains`,
  послойные пробы). Тег `with_lx_chain`. Живая проверка: трёхслойная цепочка на реальных
  узлах, послойная локализация медленного хопа за секунды.
- ✨ **MASQUE `vhttp: "auto"`** (SPEC 074) — h3 с отвязанным падением на h2 по таймеру
  (не по возврату ноги); победивший режим запоминается. Живой стенд: 3.3 с вместо
  40–90 с зависания.
- 🐛 **Мёртвый detour-узел** больше не морозит сетевую машинерию процесса (SPEC 072).
- 🐛 **Стоп во время старта** не роняет процесс — гонка Start×Close на WG-эндпоинте
  (SPEC 070/071).
- 🐛 **Windows + снятая галка IPv6** — WG/AWG-узлы поднимаются (SPEC 069).
- 🐛 **XHTTP**: провал поднятия стрима рвёт свой upload-пайп, живой стрим не умирает по
  дедлайну дайла; дедлок «колбэк под замком» в read-deadline (SPEC 050) — QUIC-хендшейк
  поверх XHTTP-хопа больше не висит 20–90 с.
- 🧰 Upstream-синк: `v1.14.0-beta.15` + точечный хвост stable; сабмодуль `sing-tun`
  догнал `sagernet/main`; закрыт gofmt-долг.

**Остаток (в SPEC 073):** полевая проверка WG-звеньев цепочки на устройстве.

#### v1.14.0-lx.28

Стабильный релиз линии `lx.28` — сводит rc.1–rc.5. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.0-lx.28.md`](releases/v1.14.0-lx.28.md).

**Что вошло:**

- ✨ **chain: рантайм вкл/выкл любой позиции** (SPEC 075) — тумблеры по позициям без
  правки конфига: passthrough выключенной середины, direct-fallback входа,
  персистентность по тегам в cache-file, `interrupt_exist_connections`,
  `disabled` в `GetChains`, `GetChainCloneConfig` (эффективный JSON звена).
  RPC `SetChainPositionEnabled`. Приёмка на живом box (три shadowsocks-хопа).
- ✨ **XHTTP `session_table` / `session_length`** (Xray PR 6258, issue #13) — форма
  session id вместо узнаваемого дашед-UUID; наборы Xray байт-в-байт,
  регистрозависимо; половинчатая конфигурация отвергается с ошибкой.
- 🔧 **MASQUE: `vhttp: auto` — дефолт** (SPEC 074 v2) — пустое `vhttp` = auto:
  чистый путь платит 3-секундный бюджет только первым туннелем процесса,
  TCP-only-хоп получает самоспасение в h2; явные `h3`/`h2` — пин, как раньше.
- 🔧 **lxd: `log_file` в daemon.json + дефолт ротации 1 МБ** — настраиваемый путь
  лога (admin-плоскость отдаёт фактический), OpenWrt-инсталлятор уводит лог на
  tmpfs (`/tmp/lxd.log`) — ноль износа overlay.
- 🐛 **MASQUE: причина смерти туннеля в логе** — одна строка
  `masque: tunnel died: <операция>: <причина>` от пампа-первоисточника; штатные
  закрытия молчат.
- 🐛 **Сборка 32-битных целей** — `minSessionIDSpace` в `int64` (регресс rc.2,
  падали 386/armv7/mips/AAR); кросс-сборка 386/arm/mips добавлена в предтеговую
  проверку.
- 📎 **chain: тег-схема хопов `<chain>#<i>` закреплена как публичный контракт**
  (SPEC 073) — клиенты адресуют послойные пробы по этим тегам.

**Остаток (в SPEC 073):** полевая проверка WG-звеньев цепочки на устройстве.

#### v1.14.0-lx.30

Стабильный релиз. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.0-lx.30.md`](releases/v1.14.0-lx.30.md).

**Что вошло:**

- 🐛 **DNS-серверы `udp`/`tcp`/`tls` с `detour` через XHTTP-узел молча падали
  `write request: context canceled`** (SPEC 077) — красные URL-тесты `masque`- и
  `wireguard`-узлов по доменным URL (они резолвят имя через DNS ядра) и мёртвый
  системный DNS через TUN при живом туннеле; DoH через тот же узел работал.
  Связка двух штатных механизмов: апстримный пул DNS-транспорта
  (`dns/transport/conn_pool.go`, `dialAndInstall`) отменяет dial-контекст сразу
  после возврата `dial` — буквальный контракт `net.Dialer`, — а сторож SPEC
  050/072 в `dialStreamOne`/`dialStreamUp` слушал dial-контекст **до `created`**,
  который в `stream-one` приходит лишь после первой записи, то есть всегда после
  возврата. Пул отменял через микросекунды, сторож трактовал это как «клиент
  передумал», первая же запись DNS-запроса получала `context canceled`.
  **Никогда не работало** (до SPEC 072 запрос ездил прямо на dial-контексте), а
  `auto` + REALITY выбирает именно `stream-one` — дефект бил дефолтный конфиг.

  Фикс — смена контракта, а не правка сторожа: `DialContext` для
  `stream-one`/`stream-up` возвращает conn только после того, как HTTP-слой принял
  тело запроса (первый **вызов** `Read` на pipe; x/net http2 делает его сразу
  после отправки заголовков, до ответа). Download-ответ по-прежнему не ждётся —
  инвариант SPEC 061 цел, `TestDialDoesNotBlockOnDownloadResponse` зелёный без
  правок. После возврата dial-контекст на conn не влияет. Провал подъёма до
  принятия тела и полуживой узел на холодном пуле дают ошибку **из `DialContext`**
  с причиной или по дедлайну вызывающего — случай 072-C закрыт штатно, сторож
  `watchDialContext` снят.
- 🐛 **Двойной возврат слота xmux на ошибочном пути дайла** (SPEC 077, найдено при
  реализации) — `fail()` уже освобождал pooled-соединение, а `DialContext` на
  ошибке `dialMode` делал `addOpenUsage(-1)` ещё раз. До 077 dial не мог упасть
  после создания conn, теперь может: `openUsage` ушёл бы в минус, и снятое с
  ротации соединение не закрылось бы никогда. Теперь один once-хэндл
  `newXmuxRelease` на весь дайл.

**Сознательная цена (SPEC 077 §2/§4):** тёплый h2-conn к молча умершему пиру
принимает тело мгновенно, поэтому такой узел ловится не 15-секундным дедлайном
дайла WG-bind, а `ReadIdleTimeout` (`xmux.h_keep_alive_period`), give-up SPEC 041
или read-deadline вызывающего. Отдельный «raise-таймаут после принятия тела» —
решение владельца, в этот релиз не входит.

**Известный дрейф:** `upstream/stable` ушёл вперёд на 301 коммит (813 файлов,
включая релиз upstream v1.14.0, Go 1.26.7, `sing-tun` v0.8.15 и переработку
`dns/client.go`, `route/route.go`, `daemon/`). Мерж сознательно отложен — это
объём отдельной задачи класса SPEC 051, а не часть багфикс-релиза; лента
`upstream/stable` не трогает `transport/v2rayxhttp`, где живёт этот фикс.

**Остаток (в SPEC 077):** полевой прогон на стенде лаунчера — `dig` через TUN при
`dns.final` с detour на XHTTP-узел, URL-тест `masque` по доменному URL,
три `tcp`-DNS-запроса подряд через пул.

#### v1.14.0-lx.29

Стабильный релиз линии `lx.29`. Пользовательские ноты (EN+RU):
[`docs-lx/releases/v1.14.0-lx.29.md`](releases/v1.14.0-lx.29.md).

**Что вошло:**

- 🐛 **XHTTP: 100% CPU до перезапуска ядра, когда путь до сервера рубит стримы**
  (SPEC 076, issue [#14](https://github.com/Leadaxe/sing-box-lx/issues/14)) — CDN,
  отвечающий `INTERNAL_ERROR` на каждый upload-стрим, превращал клиента в
  незатухающий цикл dial→reset→dial на скорости канала: два ядра ARM64-роутера в
  `http2.clientConnReadLoop` (94% выборок — чтение 9-байтных заголовков служебных
  кадров, тел нет), нагрузка не спадала сама. В xmux-пул добавлен circuit breaker:
  3 подряд отказа стрима (ошибка round-trip, статус ≠ 200, удалённая смерть тела
  download'а) снимают соединение с ротации (`evictCause "failing"`), каждый срыв
  удваивает задержку открытия нового транспорта — 100 мс → потолок 3 с. Успехом
  считаются **данные**, не заголовки (дочитанный 200-POST, первый успешный `Read`
  тела): в полевом случае raise проходил с 200, а тело умирало через секунды.
  Backoff гейтит только пустой пул — живое соединение выдаётся без ожидания;
  `io.EOF` и наш собственный `Close`/дедлайн брекер не трогают.
- 🐛 **XHTTP packet-up: upload больше не падает на graceful GOAWAY** (SPEC 076) —
  payload и так лежал копией в `[]byte`, но `request.GetBody` не выставлялся, и
  http2 не мог прозрачно повторить POST на новом соединении
  (`cannot retry err … after Request.Body was written` в полевых логах).
- 🐛 **XHTTP stream-up: pooled-соединение никогда не возвращалось в пул**
  (баг SPEC 059, найден попутно) — `newSplitConn` принимал `xmux *xmuxRelease` и не
  записывал его в структуру, поэтому `release()` в `Close`/`fail` был nil-no-op:
  `openUsage` рос монотонно, снятое с ротации соединение не сносилось никогда
  (отложенный teardown ждёт `openUsage <= 0`), а на `max_concurrency` пул считал
  занятыми давно мёртвые стримы и вытеснял переиспользование.

**Остаток (в SPEC 076):** полевой прогон репортёром issue #14 на CDN-пути.

#### v1.14.0-lx.28-rc.5

### 🔧 lxd: настраиваемый путь лога (`log_file`) + дефолт ротации 1 МБ

Повод: на OpenWrt без extroot `lxd.log` рядом со state-каталогом пишется в
NAND-overlay — износ флеша. Теперь путь настраивается, а инсталлятор сразу
уводит лог на tmpfs.

- **`log_file` в daemon.json** — переопределение пути ротируемого лога
  (пусто = прежний `<родитель state-dir>/lxd.log`; относительный путь
  резолвится в абсолютный при старте — служба живёт с cwd `/`).
- **Admin-плоскость перестала пере-выводить путь из state-dir**: фактический
  путь проносится в контроллер, `GET /admin/info` (`log_path`) и tail-эндпоинт
  `GET /admin/logs` отдают его; dev-запуск без файла отвечает 404
  «лог в терминале», а не фантомным derived-путём.
- **Дефолт `log_max_size_mb` 20 → 1**: страховочный потолок размера; вместе с
  бэкапом максимум ~2 МБ на диске. Ротация по возрасту (24 ч) не тронута.
- **OpenWrt-инсталлятор** пишет `"log_file": "/tmp/lxd.log"` в daemon.json —
  лог на tmpfs, ноль износа overlay (теряется на ребуте — для роутера это
  правильный размен). Старый бинарь неизвестный ключ молча игнорирует.

Юниты: 404 без настроенного файла + прежний 404 на отсутствующий файл;
полный пакет `lxd` зелёный. Доки: таблица daemon.json и раздел OpenWrt в
`docs-lx/lxd-daemon.md` / `.ru.md`.

#### v1.14.0-lx.28-rc.4

### ✨ chain: runtime вкл/выкл любой позиции (SPEC 075)

Запрос владельца: выключать хоп цепочки из UI без правки конфига и перезапуска.
Механика легла на существующую прозрачность SPEC 073: выключенная позиция ≥ 1 —
passthrough в хоп i−1 (группа не опрашивается, звено не создаётся), выключенный
вход — прямой дозвон хопа 0 в реальную сеть дефолтным direct-диалером (привязка к
интерфейсу/марки сохраняются). Любая комбинация валидна: всё выключено = цепочка
вырождается в direct. Клоны верхних позиций не перестраиваются — их `detour`
смотрит на тег хопа, а хоп резолвит на каждом дозвоне.

- **RPC** (`with_lx_command`): `SetChainPositionEnabled(chainTag, position, enabled)` —
  флаг применяется всегда; провал активного прогрева звена при включении едет **данными**
  (`warmupError` в ответе), не статус-ошибкой — тумблер выражает волю пользователя,
  здоровье узла видно в `GetChains`. Прогрев — по правилу preload: только детерминированный
  выбор (узел/selector), urltest остаётся ленивым.
- **Персистентность**: набор выключенных позиций — в cache-file (lx-бакет
  `chain_disabled_lx`), по **тегам** позиций, как selected у селектора: правка конфига
  не сбивает соответствие, ушедший тег молча игнорируется. Загрузка на старте до preload.
- **Живые соединения**: любой тумблер рвёт соединения цепочки по селекторной модели —
  новая опция `interrupt_exist_connections` (default false) гейтит разрыв внешних
  (пользовательских); звено «в отставке» не закрывается принудительно, его забирает
  штатный idle-эвикшн.
- **Диагностика**: `disabled` в `ChainPosition` (`GetChains` / Clash API; `now` у
  выключенной позиции заполнен — видно, ЧТО выключено), `ChainPath` пропускает
  выключенные; новый `GetChainCloneConfig(chainTag, position)` — эффективный JSON звена
  (`{type, tag, …}` после strip → rewrite → MTU → detour), снимок при создании звена
  по модели RunningConfig (SPEC 037).
- Тег-контракт хопов `<chain>#<i>` не тронут; проба выключенного хопа меряет путь без него.

Юниты (`protocol/chain`): выкл середины/входа/всего, обратное включение с прогревом,
провал прогрева, персистентность, interrupt по флагу, пропуск preload, `CloneConfigJSON`.
Приёмка (`lx-test/chain`): живой box на трёх shadowsocks-хопах — трафик во всех
комбинациях тумблера, реальный cache-file через рестарт, реальный direct-fallback входа.
Остаток: полевой прогон на WG-звеньях (вместе с долгом SPEC 073).

#### v1.14.0-lx.28-rc.3

### 🐛 Сборка 32-битных целей (регресс rc.2)

`minSessionIDSpace = 1 << 31` — нетипизированная константа 2147483648, которая не влезает
в 32-битный `int` (потолок 2147483647). На amd64/arm64 `int` 64-битный, поэтому локальная
сборка и тесты проходили; упали ровно 386, armv7, mips, mipsle и AAR. Там же переполнялся
и счётчик `space *= size`.

Константа и накопитель переведены в `int64`. Кросс-сборка под `GOARCH=386/arm/mips`
добавлена в проверку перед тегом — локального `go build` для таких констант мало.

#### v1.14.0-lx.28-rc.2

### ✨ XHTTP: `session_table` / `session_length` — форма session id (Xray PR 6258)

Вопрос из [issue #13](https://github.com/Leadaxe/sing-box-lx/issues/13): при переносе конфига
с Xray не нашлись `sessionIDTable`/`sessionIDLength` — они приехали в
[XTLS/Xray-core#6258](https://github.com/XTLS/Xray-core/pull/6258) (влит 2026-06-09), уже
после того, как наш XHTTP портировался по SPEC 002.

По умолчанию session id — дашед-UUID (`8f14e45f-…-d0b8e5c1a2b7`): 36 символов, hex, дефисы
на фиксированных позициях. Отпечаток узнаётся регуляркой, а в `packet-up` к нему ещё
приклеивается инкрементный `/0`, `/1`, `/2`. Две новые опции заменяют его случайной строкой
заданного вида — `"session_table": "Base62"` + `"session_length": "16-32"` даёт
`/api/v3/k7Qm2XpR9vLdA3wZ/0`.

- Алфавит: имя предопределённого набора (`hex`, `HEX`, `number`, `alphabet`, `Alphabet`,
  `ALPHABET`, `base36`, `BASE36`, `Base62` — байт-в-байт набор Xray, **регистрозависимо**)
  либо свой ASCII-набор. Длина — `"min-max"` или `"n"`.
- **Чисто клиентская ручка**: сервер видит session id как непрозрачный ключ группировки,
  согласование не нужно, Xray-сервер принимает любую форму.
- Дефолт не изменился: без этих полей id остаётся дашед-UUID, как и у ненастроенного Xray.
- Валидация: пол длины > 0 и пространство id (`len(table)^min`) > 2³¹ — иначе два независимых
  клиента вытянут одинаковый id и склеятся в одну сессию на сервере.
- **Отход от Xray, осознанный:** половинчатая конфигурация (одна опция из двух) у нас
  отвергается с ошибкой, а не молча вырождается в UUID. Написавший `session_table` без
  `session_length` хотел не-UUID и молча получил бы ровно то, от чего уходил, — заметно
  только по проводу.
- Имена полей — по нашей конвенции (`session_placement`/`session_key`), не по Xray-camelCase.
  Xray-имена указаны в доках, чтобы следующий переносящий конфиг нашёл их поиском.

Юниты: алфавит, разброс длины в диапазоне, регистрозависимость имён (`hex` ≠ `HEX`), дефолт
= UUID, id едет через тот же placement-движок; 5 negative-кейсов. Живая проверка через
собранное ядро: валидный конфиг принят, четыре невалидные комбинации отклонены внятным
сообщением.

#### v1.14.0-lx.28-rc.1

### ✨ MASQUE: `vhttp: auto` — теперь дефолт (SPEC 074 v2)

Полевой случай LxBox (2026-08-24): цепочка `[WG-WARP, VLESS-tcp-Reality, MASQUE]` — MASQUE
третьим хопом на дефолтном `vhttp: h3` давал **стабильный** deadline: VLESS-звено переносит
только TCP, QUIC-датаграммы уходят в тишину, отказа на проводе нет. Ровно тот класс, ради
которого SPEC 074 делался, — но спасение надо было включать руками.

- Пустое `vhttp` теперь = `auto`: на чистом пути это тот же h3 (3-секундный бюджет платит
  только первый туннель процесса), за TCP-only-хопом — самоспасение в h2.
- `standard`-профиль: дефолт тихо вырождается в h3; предупреждение — только при явном
  `vhttp: "auto"` (дефолт, приземлившийся на standard, — не ошибка пользователя).
- Явные `h3`/`h2` — пин, как раньше, без изменений.
- Резолв поля выделен в `resolveVHTTP` + юниты (дефолт, гейты standard, отказы).

### 🔧 MASQUE: причина смерти туннеля видна в логе

Оба пампа (стек↔туннель) умирали молча: смерть туннеля была видна только следующим
`establishing`, слой-виновник — неразличим (полевой разбор цепочек LxBox, три гипотезы
без единой зацепки в логе). Теперь памп, умирающий сам, оставляет ровно одну строку
`masque: tunnel died: <операция>: <причина>`; штатные закрытия (idle-suspend, `Close`,
эвикшн звена цепочки) молчат — гейт по ctx сессии, Warn пишет только первоисточник.
Юниты: гейт live/cancelled ctx, сквозной путь через памп (Warn + teardown).

### 📎 chain: тег-схема хопов закреплена как контракт

`<chain>#<i>` — публичный контракт (SPEC 073): клиенты (лаунчер, LxBox) адресуют по этим
тегам послойные пробы через CommandClient. Якорь-комментарий у `hopTag()`; смена формата —
только явной правкой SPEC 073 с миграционной заметкой в changelog.

#### v1.14.0-lx.27-rc.6

### ✨ MASQUE `vhttp: "auto"` — h3 с автопадением на h2 (SPEC 074)

Полевой разбор (2026-08-24) вскрыл класс отказов, у которого **нет сообщения об ошибке**:
Cloudflare WARP молча игнорирует QUIC с выходных IP части хостеров. Стенд на живых узлах:
UDP и QUIC через такой узел ходят (`www.google.com` отвечает за 695 мс), а три WARP-эндпоинта
не отвечают вовсе — хендшейк висит до дедлайна вызывающего. TCP:443 при этом принимается
отовсюду (та же цепочка на `h2` — 205 мс).

- Новое значение `vhttp: "auto"`: h3-нога в своей горутине, через **3 с** (или по её
  ранней ошибке) стартует h2 — **не дожидаясь возврата h3**. Застрявшая в чужом
  cleanup-коде нога (см. фикс ниже) не держит дозвон; её поздний успех закрывается в фоне.
- **Победивший режим запоминается** на процесс: таймаут платит только первый туннель,
  дальше дозвон идёт сразу в рабочую ногу.
- **Отмена вызывающим — не вердикт h3:** fallback не делается, память не пишется.
- При падении обеих ног ошибка несёт **обе** причины.
- `standard`-профиль: h2-ноги нет, `auto` вырождается в h3 с предупреждением (не ошибка старта).
- Потолок MTU для h2 применяется и к `auto` — иначе fallback был бы заведомо нерабочим.
- Фиксированные `h3`/`h2` ведут себя ровно как раньше.
- 15 юнитов (`-race`), включая «h3 застряла навсегда → h2 за ~бюджет», «поздний успех
  закрывается», «h2 упал → поздняя h3 спасает»; живой стенд: глухой h3 через xhttp-хоп →
  h2 established за 3.3 с (было 40–90 с зависания).

### 🐛 XHTTP: дедлок «колбэк под замком» в read-deadline

`readDeadline.expireLocked` вызывал закрытие h2-тела под удерживаемым мьютексом; закрытие
блокируется (`x/net/http2` ждёт полного завершения стрима), и на замке вставали остальные
потребители дедлайна — включая quic-go, зовущий `SetReadDeadline` из `Transport.Close` на
своём dial-пути. Наружу: QUIC-хендшейк поверх xhttp-хопа висел 20–90 с. Дамп горутин —
три во взаимном ожидании. Фикс: колбэк выполняется вне замка. Второй слой (блокирующийся
`transportResponseBody.Close` сам по себе) задокументирован в SPEC 050 как открытая
находка — потребители от него отвязаны дизайном `auto`.

#### v1.14.0-lx.27-rc.5

### ✨ Outbound `chain`: виртуальная цепочка хопов из групп и узлов (SPEC 073, FEATURE 015)

Новый тип outbound'а `chain` — многохоповый путь, собираемый в рантайме из того, что
группы выбрали прямо сейчас:

```json
{ "type": "chain", "tag": "virtualisation",
  "outbounds": ["selector-in", "selector-mid", "selector-exit"] }
```

- **Порядок = порядок пакета**: `[0]` — вход (касается реальной сети, используется как
  есть, с его dial-полями), последний — выход. Любая позиция — узел, endpoint или группа
  любой вложенности; длина ≥ 2.
- **Группы не копируются.** Цепочка зовёт оригинальную группу; хук
  `adapter.ResolveChainLeaf` в пяти точках дозвона групп (selector ×2, urltest ×2,
  fallback-дайл SPEC 054) подменяет выбранный узел на его **звено** — рантайм-экземпляр
  узла с `detour` на внутренний тег предыдущей позиции `<tag>#i`, созданный штатным реестром
  из копии опций. Звено несёт тег оригинала: история, штрафы, sticky, `interrupt_exist_connections`
  работают без правок.
- **Звенья ленивые**, плюс прогрев детерминированных позиций на старте (узлы, селекторы;
  urltest-позиции — лениво); удаляются по простою `idle_timeout` (дефолт `5m`) только при
  нуле живых соединений; WG-звенья участвуют в idle-suspend (SPEC 020) и смене сети.
- **`direct` на позиции ≥ 1 прозрачен** (выключатель хопа из селектора), `block` терминален.
- **Авто-MTU туннельных звеньев** (WG −60/−80, MASQUE ≈ −90 от ёмкости IP-туннелей ниже,
  худший случай по группе); над потоковыми/датаграммными прокси MTU не меняется.
- **`strip_evasion: true`** (дефолт) снимает у звеньев односторонние DPI-приёмы —
  `tls.fragment` (пакетная; `record_fragment` SPEC 060 не трогается), `multiplex.padding`,
  `xhttp.padding`; карта `strip` правит каталог (`tls.utls` — по запросу, несовместим с
  reality); **`rewrite`** — merge-patch по типу узла. Порядок strip → rewrite → MTU, сухой
  прогон всех патчей на старте.
- Наблюдаемость: путь в `detourList` (SPEC 017), RPC `GetChains` (`with_lx_command`) и
  Clash API `/proxies/<tag>` → `chain`, ошибки дозвона с позициями
  (`chain[tag] #2 (exit) via #1 (mid): …`), URLTest по `<tag>#i` — задержка по слоям,
  pprof-метки `lx.chain/lx.pos/lx.leaf` на горутинах звеньев.
- Build-tag `with_lx_chain` (в `LX_TAGS` и AAR). Тронутые upstream-файлы — за маркером
  `lx:begin chain`: менеджеры outbound/endpoint (память опций, внутренние теги), selector/urltest
  (хук), tracker (путь), route (звенья в idle-тике и смене сети), clashapi, proto (§3.6).
- Тесты: юниты на фейковых узлах (три формы, переключение/эвикшн, direct/block, strip/rewrite,
  MTU-таблица, валидация) + приёмочный стенд `lx-test/chain` на живых shadowsocks-хопах.
  Дока: `docs-lx/lx-config.md` §9 / `.ru.md` §9.


### 🧰 Upstream-синк сабмодулей: sing-tun догнал `sagernet/main`

Ревизия дрейфа по всем трём форк-сабмодулям. `wireguard-go` и `gvisor` чисты
(первый ровно на вершине `sagernet/dev`, второй — снимок пина
`v0.0.0-20260727.0-sing-box-mod.1`, апстрим его не двигал). В `sing-tun`
нашлись три фикса, вышедших **после** нашей базы `7c73233` и отсутствующих в
ленте `sagernet/dev` (она форкнулась от того же коммита раньше, поэтому
`merge-base` с dev показывал ноль и дрейф был виден только против `main`):

- `2ce8e08` — gVisor lazy-conn больше не выставляет `KeepaliveIdle`/
  `KeepaliveInterval` в 15 с; апстрим признал их источником избыточных
  TCP-keepalive-проб. Единственный конфликт синка: наша строка
  `newGTCPConn(...)` (из dev-ленты) против апстримовой `gonet.NewTCPConn` —
  разрешён вручную, наш конструктор сохранён, удалены только два `SetSockOpt`.
- `ac90f98` — `redirect`: починен поиск `su` на Android.
- `a95f1ae` — `tun_linux`: UDP/ICMP-ответы больше не отбрасываются строгим
  `rp_filter` при включённом `auto_redirect`.

Патч [SPEC 040](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md)
(`acceptLoop` self-heal в `stack_system.go`) цел. Автослияния двух остальных
коммитов сверены с апстрим-версиями — содержимое идентично, разошлись только
номера строк. Проверено: `gofmt`, сборка сабмодуля под linux/android/darwin с
`with_gvisor`, `lx-build` ядра, `go vet` и тесты `dns`/`common`/`route`.

### 🧰 gofmt-долг закрыт

`route/rule/rule_item_rule_set_test.go` пришёл неотформатированным с мержем
`4cc0aec9d` и валил бы gofmt-гейт `lx-ci` при следующем касании; по всему
дереву (вне `build/` и `submodules/`) других нарушений нет.

#### v1.14.0-lx.27-rc.4

> Номер rc.3 пропущен: строка `1.14.0-lx.27-rc.3-dev` уже ушла в полевые
> тест-сборки этого фикса (mac-лаунчер), релиз режется следующим номером,
> чтобы версии полевых бинарей не пересекались с тегом.

### 🐛 Detour-фриз добит: провал поднятия XHTTP-стрима рвёт upload-пайп, живой стрим больше не умирает по дедлайну дайла

([SPEC 072](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md))

Полевой дамп (LxBox 2.20.11, ядро lx.27-rc.2 — **с обоими фиксами rc.2 в
бинаре**): 38 минут фриза, весь трафик мёртв включая direct, пинг-тест
приложения проходит (probe — отдельная сессия), лечит только force-stop.
Цепочка: `ClientBind.connect()` → VLESS-заголовок в upload-пайп stream-one →
`io.Pipe.Write` навсегда, под `connAccess` **и** `device.net.RLock`
(`Peer.SendBuffers`) → BindClose → `pauseOpAccess` → `Endpoint.Close` →
`endpoint.Manager.Close` (reload завис, gomobile-поток занят) → 11 горутин в
`Manager.Get` — все `DetourDialer.init` процесса. Дедлайн дайла SPEC 071 был
взведён и не спас — **две дыры**: (1) сторож SPEC 050 снимается по `created`,
а error-ветки raise (`setupReader(nil, err)`) закрывали `created` при провале
RoundTrip **не разбивая пайп** — x/net http2 не закрывает `req.Body` при
отказе до принятия запроса, Write остаётся навечно без сторожа и без
дедлайна; (2) запросы XHTTP ездили на dial-контексте, и 15-секундный дедлайн,
истекая, **рвал живой стрим** (http2 привязывает жизнь стрима к ctx запроса)
— каждый здоровый detour-conn пересоздавался каждые 15 с, заново бросая кости
на дыру (1) против гниющего XMUX-пула (застрявший дайл дампа — ~4-я генерация
через минуту после старта). Фикс в форк-нативном `transport/v2rayxhttp`
(маркер `// lx: SPEC 072`): все error-ветки raise идут через `fail()` —
разбивает upload-пайп с читающей половины (Write выходит с причиной), гасит
conn-scoped контекст и возвращает XMUX-слот (early-дайлы sing-vmess роняют
conn вместе с ошибкой — на `Close` рассчитывать нельзя); `uploadFailed`
stream-up тоже рвёт с читающей половины (писатель видит причину, а не голый
`ErrClosedPipe`); запросы всех трёх режимов ездят на `WithCancel(transport
ctx)` — dial-контекст ограничивает **только** raise через сторож 050
(stream-up сторож получил впервые), `Close`/`fail` гасят подвисшие RoundTrip'ы
(раньше pending download packet-up тёк до конца процесса); каждый upload-POST
packet-up ограничен собственным бюджетом `C.TCPTimeout` (заклинивший пул
стоит один пост, а не вечный Write в WG-send-пути). Red/green: 8 юнитов
`raise_failure_test.go` (red-прогон на базе rc.2 зафиксирован в SPEC); сюиты
`-race` v2rayxhttp / transport/wireguard (with_gvisor) / protocol/wireguard
зелёные. Полевая валидация — на клиенте дампа.

**Слияние задач:** SPEC 070 и SPEC 071 поглощены задачей
[072](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md)
— единый владелец семьи полевых отказов жизненного цикла WG-эндпоинта
(решение владельца, §3.2). Их механизмы живут без изменений под прежними
маркерами `// lx: SPEC 070` / `// lx: SPEC 071`; каталоги 070/071 —
указатели, реестр HOTFIXES (P11/P12) переведён на 072.

### 🧰 Upstream-синк: точечный хвост stable

Дрейф к `upstream/stable` разобран по subject (merge-base уехал после их
force-push). Черри-пиком взят только `Fix version quoting in Apple project
update script`. `Fix DHCP DNS server search domain handling` **уже в дереве**:
stable несёт его в старой до-async-DNS форме, а testing-линия (наша
контент-база beta.15) вобрала его и переоформила рефактором `Async DNS` —
`dns/transport/dhcp/` у нас байт-в-байт равен tip `upstream/testing`
(пробный перенос stable-формы регрессировал `ExchangeAsync` и валил сборку —
откатан). **Осознанно отложен** `Bump version` (beta.17): он двигает пины
сабмодулей `clients/android`/`clients/apple` на коммиты, которые из их
репозиториев ещё не фетчатся (checkout с сабмодулями ломался бы), а нашим
артефактам не даёт ничего; возьмём со следующим полноценным синком.

#### v1.14.0-lx.27-rc.2

### 🐛 Стоп во время старта больше не роняет процесс (гонка Start×Close на WG-эндпоинте)

([SPEC 070](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/070-WG_START_CLOSE_RACE_CRASH/SPEC.md))

Полевой краш-дамп (LxBox, ядро lx.27-rc.1, 1755 аутбаундов, 18 WG-эндпоинтов):
пользователь нажал «стоп», пока тяжёлый профиль ещё стартовал — SIGSEGV в
`transport/wireguard.(*Endpoint).Start`, в дампе виден второй goroutine,
закрывающий **тот же** `Box`. Демон сознательно отпускает `serviceAccess` на
время `instance.Start()` (чтобы стоп мог перебить медленный старт), но ниже
никто не сериализует `Box.Start` против `Box.Close`; наш SPEC 020
`closeTunDevice` nil-assign делал окно детерминированно фатальным. Фикс —
гейт в `protocol/wireguard.Start` + идемпотентность `Box.Close` на
примитивах SPEC 020/030 (`resumeMu`, `closing`); транспортный слой и
сабмодули не тронуты. Red/green юниты + race-smoke (darwin `-race`) зелёные;
стенд `lx-test/startclose`. Полевая валидация — на клиенте жалобы.

### 🐛 Мёртвый detour-узел больше не замораживает сетевую машинерию процесса

([SPEC 071](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md))

Полевой дамп (LxBox 2.20.7, ядро lx.25-rc.3): 557 goroutine, 12 из них на
мьютексах до **54 минут**, обработка смены сети мертва, финал — force-stop
на RSS 497 МБ. Профиль гонит WG через `detour` (VLESS+XHTTP stream-one);
узел полуживой — TCP принимает, дальше тишина. Кольцо: `ClientBind.connect()`
диалит detour под `connAccess` на **безлимитном** контексте → заголовок VLESS
пишется в upload-pipe stream-one, который никто не читает → `io.Pipe.Write`
навсегда; `Close` не может пробиться (bind-close пути ждут выхода receive-
goroutine под `device.net.Lock`), а pause-manager `sing` гоняет колбэки под
своим локом — замерзает весь процесс. Два фикса: bounded dial в
`client_bind.go` (дедлайн ломает пайп через watchdog SPEC 050) + detached-
применение pause в `transport/wireguard/endpoint.go`. Зависимость `sing`,
wireguard-go и демон не тронуты; юниты red/green + `-race` зелёные. Полевая
валидация — на клиенте жалобы.

### 🔄 Upstream-синк: ветка догнала `v1.14.0-beta.15`

**Upstream-синк 2026-08-17: ветка догнала `v1.14.0-beta.15`.** Формально
«240 коммитов дрейфа» от merge-base, реально новых — 13 (сверка по subject,
runbook §2); взяты cherry-pick'ом, 12 из 13. `077a4a0b5` (DHCP search domain)
пропущен осознанно: его содержимое полностью поглощено более поздним
`14cca98e1` — после синка `dns/transport/dhcp/` совпадает с beta.15
байт-в-байт. Заметное: хвост DNS-партиционирования (`route/network_environment*`
под darwin/linux/windows + stub — первая половина, партиционирование по
сигнатуре интерфейса, была взята в lx.24-rc.2); search-domain-фиксы DNS-транспортов
(`transport.ExchangeNames`); новые DNS-правила `query_client_subnet` /
`query_dnssec` + опция `remove_client_subnet`; `daemon`: полные initial
snapshots в status-подписках и троттлинг push'ей групп/аутбаундов;
Taildrop (+`SubscribeNotifications` RPC); `api` command; Tailscale
`listen_port`; фикс двойного закрытия fd при неудачном bind netlink-сокета.
Конфликты только позиционные: lx-блоки в `started_service.proto` соседствуют
с новым `SubscribeNotifications` — proto смержен, pb.go регенерированы
`lx-proto` (плагины пинованы, SPEC 014 §3.5); в `go.sum` не взяты строки
sing-tun / wireguard-go / gvisor — они у нас local-path replace на
форк-сабмодули, сабмодули дрейфа не имеют (проверено: go.mod-бампы синка их
не трогают). Пины go.mod: netlink `20260814`, tailscale `mod.3`, sing-usbip
`20260813`, + runewidth/term/uax29 (новые depы `api` command).
**`go.version` бампнут go1.26.5 → go1.26.6** вслед за апстримом — патч-бамп,
политика SPEC 044 про минорку не затронута; при следующем AAR — обычный
девайс-прогон. Маркер SPEC 053 (minClientVer 26.3.27 в `reality_client.go`)
сверен — синк tls не трогал. Локально зелёные: полный LX_TAGS-бинарь
(`lx-build`), тесты daemon/dns/route/option/wireguard/tailscale/dialer под
LX_TAGS, gofmt чист. Остаточный дифф с beta.15 — только lx-слой
(в `dns/client.go` дивергенция сжалась 44→6 строк).

#### v1.14.0-lx.27-rc.1

### 🐛 Windows: WG/AWG-узлы мертвы со старта, если у адаптера снята галка IPv6

([SPEC 069](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.md))

Жалоба с поля: **все** WG/AWG-эндпоинты мертвы с первой секунды, хендшейк не
уходит вообще. В логе на каждое сетевое событие пара строк:

```
ERROR endpoint/wireguard[…]: unable to update bind: listen udp6 [::]:55449: An invalid argument was supplied.
ERROR endpoint/wireguard[…]: peer(…) - failed to send handshake initiation: address family not supported by protocol
```

Профиль чисто IPv4, `::/0` в `allowed_ips` ни при чём (проверено снятием).

**Корень.** Ядро привязывает каждый слушающий сокет к default-интерфейсу; для
v6-сокета на Windows это `setsockopt(IPV6_UNICAST_IF, ifIndex)`. Если у
default-адаптера снята галка «IP версии 6» — типовое состояние корпоративных
и «оптимизированных» машин, адаптера просто нет в v6-стеке — вызов
возвращает WSAEINVAL. Апстримный `StdNetBind.Open` считал допустимым провал
одного семейства только при `EAFNOSUPPORT`, поэтому на WSAEINVAL **закрывал
уже открытый живой v4-сокет** и валил `Open` целиком. А `BindUpdate` к этому
моменту успел закрыть старый bind — устройство оставалось вообще без сокетов,
и каждая отправка отвечала «address family not supported by protocol».
Инфо-лог с машины жалобы показал, что первое же route-событие приходит **до**
`sing-box started`: туннель мёртв с нулевой секунды.

**Фикс.** Провал bind одного семейства теперь означает «этого семейства здесь
нет», а не «отменяем весь bind»: соседний сокет остаётся жить. На Windows к
`EAFNOSUPPORT` добавлены `WSAEINVAL` и `WSAEADDRNOTAVAIL`; на остальных
платформах поведение апстрима сохранено байт-в-байт — `EINVAL` на юниксах
по-прежнему валит `Open`. Семейства обрабатываются симметрично, так что
хост без v4 деградирует так же.

Попутно два латентных дефекта в том же блоке: безусловный `v4conn.Close()`
в ветках ошибок (nil-деref, если v4 сам отвалился по деградации) и потеря
порта выжившего сокета — провальный v6-листен возвращает `(nil, 0, err)`, и
множественное присваивание затирало порт нулём.

На машине жалобы туннель поднимается на IPv4 без каких-либо правок настроек
адаптера. Правка только в форке `wireguard-go` (`conn/`), ядро не тронуто.

#### v1.14.0-lx.26

### 🔧 `lxd`: демон отделён от командных RPC — новый build-tag `with_lxd`

([SPEC 067](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/067-LXD_BUILD_TAG_SPLIT/SPEC.md))

Один тег `with_lx_command` гейтил две несвязанные вещи: расширения командного
протокола libbox (`URLTestOutbound`, `GetRules`, `GetGroups` — ими живёт
LxBox) и весь пакет `lxd/` с подкомандой демона. Собрать одно без другого
было нельзя.

Теперь тега два и они независимы:

* **`with_lx_command`** — RPC в `daemon/` и `experimental/libbox/`; десктоп,
  Win7, AAR;
* **`with_lxd`** — пакет `lxd/` и подкоманда `sing-box lxd`.

**Legacy-сборка Windows 7 теперь идёт без демона**: служба Windows там не
реализована и ротация лога тоже, так что подкоманда существовала бы без того,
что делает её демоном. `with_lx_command` при этом остаётся — снять его значило
бы увести RPC в стаб и молча сломать в LxBox тест задержки по узлам и экран
правил. Ради 0.3 МБ из 46.

AAR не затронут: `gomobile` собирает `experimental/libbox`, который `lxd/` не
импортирует — демона там не было и раньше. Правки только в строках
`//go:build`, `LX_TAGS` и наборах тегов CI/релиза; логика не менялась.

### 🆕 `lxd`: телеметрия хоста — CPU, память, температура, диски, интерфейсы

([SPEC 068](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/068-LXD_HOST_TELEMETRY/SPEC.md))

`/admin/memory` показывает память **процесса**. Когда роутер с 256 МБ ОЗУ
начинает тормозить, этого мало: непонятно, упёрлось ли железо и во что.
Оператор шёл по SSH за `top`, `free` и `df` — то есть ровно за тем, ради чего
заводилась плоскость наблюдаемости.

Две новые ручки описывают **машину**, а не процесс:

* **`GET /admin/host`** — `cpu` (общий процент и разрез **по ядрам**: одно ядро
  в полке при трёх свободных среднее прячет, а на четырёхъядерном MT7981 это
  типовой диагноз; плюс `load_1/5/15`), `memory`, `thermal`, `disk`, `fd`.
* **`GET /admin/host/interfaces`** — все интерфейсы с сырыми счётчиками и
  посчитанными скоростями.

Решения, которые видно в ответе:

* **Процент памяти считается от `available`, а не от `free`.** Роутер держит
  почти всю память в page cache; процент от `free` кричал бы «занято» при
  реально свободных 120 МБ.
* **Температура — массивом `zones[]`** плюс `max_celsius` для одного
  индикатора: датчиков на плате обычно несколько (CPU, радиочасть). Нет
  датчиков вовсе → `thermal: null`, а не пустой массив.
* **Диски — массивом `mounts[]`**, у каждого `read_only` и `holds_state_dir`.
  Раздел со state-dir ищется **по device id, а не по префиксу пути**: на
  OpenWrt `/etc` — симлинк в оверлей, и сравнение строк дало бы неверный
  ответ. `max_used_percent` **игнорирует read-only ФС** — корень squashfs
  вечно занят на 100%, а всегда красный индикатор перестают замечать.
* **Дескрипторы в двух уровнях** — свои и системные: упереться в лимит демона
  и в лимит машины это разные баги с одинаковым симптомом «новые соединения не
  открываются».

**Проценты и скорости — дельты, и это видно.** `/proc/stat` и `/proc/net/dev`
отдают монотонные счётчики, поэтому демон хранит предыдущий замер и рядом с
производным числом отдаёт `interval_seconds`: 12.4% за пять секунд и за час
значат разное. Первый запрос после старта отдаёт `usage_percent: null`
и `interval_seconds: 0` — считать не от чего, а ноль читался бы как
«простаивает». Сырые счётчики отдаются **вместе** с производными: счётчик
переживает разрывы, скорость на них врёт.

**Вне Linux форма ответа та же, недоступные поля — `null`** (решение
владельца: берём что можем). На macOS работают память, диски, дескрипторы,
load average и счётчики интерфейсов; термодатчики требуют CGO, проценты CPU —
Mach API, поэтому там `null`. Клиент проверяет `null`, а не разбирает поле
`os`.

⚠️ **Отдельная находка про macOS.** `NET_RT_IFLIST2` отдаёт структуру с именем
`if_data64`, но байтовые счётчики в ней фактически **32-битные** и
переполняются каждые 4 ГБ — проверено на живой машине, значения сходятся с
`netstat -ib` по модулю 2³² (пакеты и ошибки при этом полные 64-битные).
Демон доращивает их до 64 бит по дельтам, иначе график обрывался бы в ноль
каждые несколько часов. На Linux этого не нужно — `/proc/net/dev` 64-битный.

Кеш 500 мс: короче, чем у справочника клиентов (данные меняются постоянно),
длиннее, чем у `/admin/memory` (чтение дюжины файлов дороже одного
`ReadMemStats`). Позволяет UI опрашивать на 2 Гц и каждый раз получать свежий
снимок; на загрузку CPU роутера при такой частоте это не влияет (замерено на
MT7981). Проценты при этом остаются дельтами между замерами, и более короткое
окно делает их шумнее, а не точнее. Ручки за тем же mTLS-пином и отвечают независимо от того,
поднято ли ядро. Ядро не правится.

Проверено на живом OpenWrt-роутере (MT7981) — реальные термозоны,
`/proc/stat` на четырёх ядрах и `squashfs`-корень отработали.

#### v1.14.0-lx.25-rc.10

### 🆕 `lxd`: справочник «IP → устройство» — соединения подписываются именем клиента

([SPEC 066](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/066-LXD_CLIENT_IDENTITY/SPEC.md))

Сетевой инспектор показывал `Client: 192.168.20.238:50558`. Для одного
устройства это читается, для домашней сети из пятнадцати — нет: чтобы понять,
кто качает 4.9 МБ с чужого адреса, приходилось держать карту адресов в голове
или лезть в веб-морду роутера. `Connection.processInfo` тут бесполезен по
построению — он ищет процесс в **локальной** таблице сокетов, а соединение
Wi-Fi-клиента открыл вообще другой хост.

Демон крутится на самом роутере, а роутер — та сторона, которая имена и
раздаёт. Новая ручка `GET /admin/clients-info` отдаёт карту `IP → {name, mac,
ssid, iface, port, source}`. Это **справочник, а не поле в соединении**: имена
меняются раз в часы, поэтому клиент тянет карту раз в минуту и сшивает её сам,
а горячий путь и `SubscribeConnections` не трогаются вовсе.

Карту наполняют пять провайдеров, каждый следующий уточняет предыдущего
(`lease` → `arp` → `bridge` → `wireless` → `label`):

* **`lease`** — DHCP-лизы через апстримный `route.ReloadLeaseFiles`: `name` +
  `mac`. Шесть форматов (dnsmasq/odhcpd, ISC, Kea v4/v6, bootpd) уже разобраны
  ядром — писать свой парсер не пришлось. Пути переопределяются в `daemon.json`
  полем `dhcp_lease_files`.
* **`arp`** — `/proc/net/arp`: `mac` + интерфейс. Закрывает клиентов со
  статическим IP, которых в лизах нет вообще: устройство перестаёт быть голым
  адресом, даже если DHCP-имени у него взять неоткуда. Неполные записи
  (`Flags 0x0`, MAC из нулей) отфильтрованы.
* **`bridge`** — `bridge fdb show`: физический порт (`lan2`) проводного
  клиента. `iface` говорит «в каком сегменте», `port` — «в какую розетку».
  Адреса самого моста (`permanent`/`self`) отброшены.
* **`wireless`** — `ubus call hostapd.*` на OpenWrt: `ssid` и точный
  AP-интерфейс. Идёт после `arp` намеренно — ARP даёт мост `br-lan`, а ubus
  уточняет до `phy0-ap1`. Интерфейсы перечисляются через `ubus list`, а не
  хардкодятся: имя UCI-секции (`wireless.vpn_2g`) не равно имени интерфейса.
* **`label`** — метки оператора через `PUT`/`DELETE
  /admin/clients-info/labels/{ключ}`, ключ = IP или MAC. Последнее слово.
  ⚠️ Метка по MAC переезжает с устройством, но телефоны рандомизируют MAC при
  переподключении — для них надёжнее метка по IP при фиксированной резервации.

Поле `source` есть в каждой записи намеренно: когда устройство теряет имя,
вопрос всегда один — какой источник замолчал. Пустое поле — валидное
состояние, а не ошибка.

**Ядро не тронуто ни строкой** — ни `route/`, ни `adapter/`, ни proto: всё на
уровне внешней обвязки, единственное заимствование — вызов
`route.ReloadLeaseFiles` как библиотечной функции. Платформенные провайдеры
разведены build-тегами (тот же приём, что `currentRSS()`/`peakRSS()` в
SPEC 065); вне Linux они молча возвращают «нечего сказать», и ручка продолжает
отвечать лизами и метками. Отсутствие `ubus`/`bridge` в системе — то же самое
состояние, а не ошибка. Карта кешируется на 60 секунд, запись метки видна
сразу. Маршруты — за тем же mTLS-пином, что вся плоскость наблюдаемости, и
намеренно **не** на операторском loopback-пути: смысл в том, чтобы лаунчер
читал их удалённо. Ручка отвечает и когда ядро не поднято — она от инстанса не
зависит.

#### v1.14.0-lx.25-rc.9

### 🆕 `lxd`: демон научился рассказывать о себе — логи, память, трафик, профили

([SPEC 065](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/065-LXD_OBSERVABILITY_PLANE/SPEC.md))

Демон существует ради того, чтобы управление жило, когда лежит data-plane.
Но когда плохо становилось самому демону, посмотреть на него снаружи было
нечем: gRPC-поток `SubscribeLog` несёт лог **ядра**, а строки самого демона
(`lxd: …`, ошибки бутстрапа, паники) уходят в `lxd.log` на удалённом хосте —
и `GET /admin/info` сообщал лишь путь к этому файлу, для лаунчера бесполезный.
Профилировать можно было только через `experimental.debug.listen` ядра, то
есть подняв второй порт вообще без аутентификации.

Девять маршрутов на том же mTLS-порту и за тем же пином клиентского
сертификата:

| Маршрут | Что даёт |
|---|---|
| `GET /admin/memory` | heap/stack/sys, горутины, GC и **два** RSS |
| `GET /admin/stats` | uptime ядра, `uplink_total`/`downlink_total`, соединения |
| `GET /admin/logs?tail=N` | хвост `lxd.log` — лог самого демона |
| `GET /admin/pprof` | список профилей со счётчиками и `enabled` |
| `GET /admin/pprof/{name}` | `heap`, `allocs`, `goroutine`, `threadcreate`, `block`, `mutex` |
| `GET /admin/pprof/profile?seconds=N` | CPU-профиль (пишет N секунд) |
| `GET /admin/pprof/trace?seconds=N` | runtime trace |
| `POST /admin/pprof/block?rate=N` | вкл/выкл block-профилирования |
| `POST /admin/pprof/mutex?fraction=N` | вкл/выкл mutex-профилирования |

**Отдельного debug-порта нет по построению.** Ручки нужны именно удалённо —
лаунчер снимает профиль с сервера, который странно себя ведёт, — поэтому они
идут за клиентским сертификатом. Это осознанный размен: тот же сертификат уже
разрешает `POST /admin/apply`, то есть исполнение произвольного конфига в
контексте демона.

**RSS отдаётся двумя числами.** Ядро отдаёт `ru_maxrss` под именем `rss` — а
это пик за жизнь процесса, он не убывает, и на графике утечка неотличима от
разового всплеска. Теперь `rss_current_bytes` (на linux — `/proc/self/statm`,
без cgo) и `rss_peak_bytes` раздельно, с единицей в имени поля. На darwin
точный `task_info` требует cgo, поэтому там `-1`.

**`/admin/stats` без ядра отдаёт `null` во всех полях и код 200**, а не 503:
ручка описывает демон и обязана отвечать в `idle` и `fatal` — ровно в тех
состояниях, когда клиент и хочет узнать, что ядра нет.

**Профили-снимки ничего не «начинают».** `heap`, `allocs`, `goroutine`,
`threadcreate` рантайм ведёт непрерывно с самого старта, поэтому GET
возвращается за миллисекунды и уже покрывает всю жизнь процесса; фонового
налога от доступности этих маршрутов нет. Записывают только `profile` и
`trace` (потолок 120 секунд, параллельный запрос — 409). `block` и `mutex`
устроены как снимки, но копятся лишь после явного включения — их учёт
ставит метку времени на каждой операции синхронизации.

Прогон на macOS: `go tool pprof` открыл и heap, и CPU-профиль с настоящей
символизацией; `block` после `rate=1000` набрал 15 событий при нуле до
включения; после `/admin/stop` статистика стала `null`, а `/admin/memory`
продолжил отвечать.

#### v1.14.0-lx.25-rc.8

### 🔧 `selector`: разрыв соединений теперь работает и во вложенных группах

([SPEC 064](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md))

Доработка фикса из rc.7. Тот вариант чинил разрыв только там, где селектор
диалит узел сам, — а если выбранный член группы обрабатывает соединение
целиком (вложенный `selector`/`urltest`, `dns`-аутбаунд), соединение уходило
ему напрямую и в список на разрыв не попадало.

Регистрация переехала на входящее соединение и делается **до** развилки:

```go
conn = s.interruptGroup.NewConn(conn, true)             // TCP
conn = s.interruptGroup.NewSingPacketConn(conn, true)   // UDP
```

Рвётся входящая сторона — копирующий цикл валится и закрывает исходящий
сокет, соединение умирает целиком. Теперь покрыты обе ветки. Заодно ветка
обычных узлов вернулась к апстримной форме — меньше расхождение с upstream
на мержах.

Подход взят из апстримного [PR #4285](https://github.com/SagerNet/sing-box/pull/4285);
в `common/interrupt` портирован `SingPacketConn` для UDP-пути. Сам баг в
апстриме заведён дважды —
[#4281](https://github.com/SagerNet/sing-box/issues/4281) (с полным разбором
корня) и [#2625](https://github.com/SagerNet/sing-box/issues/2625).

Ветка вложенных групп закреплена отдельным тестом: на варианте из rc.7 он
падает, на текущем проходит.

#### v1.14.0-lx.25-rc.7

### 🐞 `selector`: `interrupt_exist_connections` не разрывал соединения

([SPEC 064](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md))

Переключение узла внутри группы `selector` не рвало активные соединения:
трафик продолжал идти через прежний узел до собственного таймаута, и помогал
только Stop/Start ядра. Опция `interrupt_exist_connections: true` при этом была
выставлена — то есть настройка была верной, а эффекта не давала.

Корень — в том, кого `Selector.NewConnection` передавал в `ConnectionManager`
как диалер:

```go
s.connection.NewConnection(ctx, selected, conn, metadata, onClose)  // было
s.connection.NewConnection(ctx, s, conn, metadata, onClose)         // стало
```

`ConnectionManager` вызывает `DialContext` у переданного объекта. С `selected`
диал шёл сразу у конечного узла, **минуя `Selector.DialContext`** — а это
единственное место, где сокет регистрируется в `interruptGroup`. Список
оставался пустым, и `SelectOutbound` дёргал `Interrupt()` по пустоте.

Адресат трафика от правки не меняется: `Selector.DialContext` сам диалит через
выбранный узел, просто по пути кладёт сокет в свою группу. Симметрично
починен UDP-путь.

Дефект **апстримный** и ровесник самой фичи (`c320be75a`, 2023-09-15, вошёл в
v1.10.0); присутствует в актуальном `upstream/stable`. У `urltest` его нет —
там передаётся `s`, поэтому автопереключение узла соединения рвало исправно.
Этим и объясняется, почему баг так долго жил незамеченным: самый ходовой тип
группы вёл себя корректно, а клиенты компенсировали разрыв на своём уровне.

Ветка `ConnectionHandler` намеренно не тронута — в неё попадают только
вложенные группы и `protocol/dns`, чей `DialContext` возвращает `os.ErrInvalid`.

Регресс закреплён тестом на живом `Selector` с настоящим
`route.ConnectionManager`: до фикса переключение оставляло сокет живым, после —
разрывает.

#### v1.14.0-lx.25-rc.6

### 🆕 `lxd`: доставка файловых ресурсов конфига через admin-REST

([SPEC 063](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/063-LXD_RESOURCE_STORE/SPEC.md))

Демон `sing-box lxd` умел принимать только тело конфига (`POST /admin/apply`).
Но конфиг сплошь и рядом ссылается на внешние файлы — скомпилированные rule-set
`.srs` (`type: local`, `format: binary`), geo-базы, — и класть их было некуда:
только мимо демона (scp/rsync прямо в `state_dir`). Теперь у admin-плоскости
есть вторая полезная нагрузка — REST-CRUD над ресурсами:

| Эндпоинт | Семантика |
|---|---|
| `GET /admin/resources` | список `[{name, sha256, size, path}]` |
| `PUT /admin/resources/{name}` | залить/перезаписать; тело = сырые байты |
| `GET /admin/resources/{name}` | метадата по имени (хеш для diff) |
| `GET /admin/resources/{name}/content` | скачать байты |
| `DELETE /admin/resources/{name}` | удалить |

Адресация по имени (стабильный путь для конфига), `sha256` в каждом ответе —
версия, по которой клиент дифает локально и льёт только изменённое. `path`
абсолютный, равен `<info.state_dir>/resources/<name>` (совпадает с
`GET /admin/info` → `state_dir`), — копируется в конфиг как `type: local, path:`
без сборки пути на клиенте.

Клиентский цикл: `GET /admin/resources` → сравнил хеши → `PUT` изменённого →
`POST /admin/apply` с конфигом, где `path` ссылается на ресурс.

**Гуард целостности:** `PUT`/`DELETE` для имени, на которое ссылается активный
или last-good конфиг, отбиваются `409` — иначе перезапись/удаление сделали бы
rollback ядра дырявым (текст конфига откатился бы, а `.srs` под именем уже
другой). Сначала `apply` конфига без ссылки, потом трогать файл. Запись атомарна
(tmp + fsync + rename), имена санитизируются (обход каталога → `400`). Стор,
маршруты и гуард целиком под сборочным тегом `with_lx_command`.

#### v1.14.0-lx.25-rc.5

### ⚠️ `masque`: поле выбора HTTP-версии переименовано — `transport` → `vhttp`

([SPEC 062](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-062))

**Касается только тех, кто успел перейти на `transport` из rc.4.** Поле прожило
один пререлиз и убрано без алиаса:

| в rc.4 | в rc.5 |
|---|---|
| `transport: "h3"` / `"h2"` | `vhttp: "h3"` / `"h2"` |

Причина: у vless/trojan/vmess `transport` — это ключ V2Ray-транспорта, и он
**объект** (`{"type":"ws"}`), а не строка. Одно имя с двумя разными смыслами и
типами — ровно та путаница, которую SPEC 062 и убирает.

Старое `network: "h3"` / `"h2"` работает как прежде — оно deprecated до
`v1.14.0-lx.30`, как и было объявлено в rc.4. Таблица миграции остальных полей
(`sni`, `skip_cert_verify`, `fragment*` → блок `tls`) — в секции rc.4 ниже, она
не изменилась.

### Режим urltest-группы виден клиенту — новое поле `Group.mode`

([SPEC 019](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-019))

Клиент не мог отличить сбалансированную группу от обычной: `type` у обоих
режимов — `"urltest"`. Единственным признаком был побочный эффект `GetPool`
(пустой список слотов = не `round_robin`), а этот RPC живёт за сборочным тегом
`with_lx_command` — в сборке без него режим не определялся никак.

Теперь `Group` несёт поле `mode`:

| значение | что означает |
|---|---|
| `least_test` | обычный urltest — есть один выбранный узел, его отдаёт `selected` |
| `round_robin` | балансировка по пулу — полное состояние даёт `GetPool` |
| пусто | не urltest-группа (например `selector`) |

Поле приходит и в `GetGroups`, и в `SubscribeGroups`, **в любой сборке** —
в отличие от `GetPool`.

**Уточнена семантика `selected`** (поведение не менялось, только описание): в
режиме `round_robin` это не «текущий узел», а тег последнего фактически
выбранного — след предыдущего соединения, а не состояние группы. Следующий
дозвон уйдёт в другой слот. Источник правды для `round_robin` — `GetPool`.

Изменение аддитивное: старые клиенты нового поля просто не видят.

#### v1.14.0-lx.25-rc.4

### ⚠️ Схема конфига `masque` изменилась — старые поля объявлены устаревшими

([SPEC 062](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-062))

**Действий прямо сейчас не требуется: старые конфиги работают без изменений.**
Каждый аутбаунд со старыми полями выводит одно предупреждение в лог.
**Поддержка старых имён будет снята в `v1.14.0-lx.30`** — до этого момента
конфиги нужно перевести на новую схему.

| устарело | заменить на |
|---|---|
| `network: "h3"` / `"h2"` | `vhttp: "h3"` / `"h2"` |
| `sni: "…"` | `tls.server_name: "…"` |
| `skip_cert_verify: true` | `tls.insecure: true` |
| `fragment: true` | `tls.fragment: true` |
| `record_fragment: true` | `tls.record_fragment: true` |
| `fragment_fallback_delay: "…"` | `tls.fragment_fallback_delay: "…"` |

Остальные поля (`server`, `server_port`, `profile`, `private_key`,
`public_key`, `ip`, `ipv6`, `uri`, `mtu`, `idle_timeout`,
`keep_alive_period`, `network_list`) **не менялись**.

```jsonc
// было
{ "type": "masque", "network": "h2", "sni": "example.com", "record_fragment": true }

// стало
{ "type": "masque", "vhttp": "h2",
  "tls": { "server_name": "example.com", "record_fragment": true } }
```

Одно и то же, заданное старым и новым именем с разными значениями — ошибка
запуска с указанием обоих полей. Одинаковые значения конфликтом не считаются.

**Добавлено:** `tls.disable_sni` — ClientHello без SNI (пустой `sni` этого не
давал, он подменялся дефолтом профиля).

**Предупреждение вместо молчания** на неподдерживаемых полях: `tls.alpn`,
`tls.ech`, `tls.reality`, `tls.kernel_*`, фрагментация при `vhttp: h3`.

### Изменился дефолтный SNI у masque

([SPEC 021](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md))

Было `consumer-masque.cloudflareclient.com`, стало `www.cloudflare.com`.
Затрагивает конфиги **без** явного `sni` / `tls.server_name`; заданное в
конфиге значение по-прежнему приоритетнее.

Причина: с прежним именем h3-туннель к эндпоинту не поднимается на российских
каналах (замерено на двух независимых). Cloudflare это имя не проверяет —
эндпоинт аутентифицируется пиннингом ECDSA-ключа.

### Диагностика

`masque: CONNECT-IP timed out` вместо `dial connect-ip: read response: http3:
parsing frame failed: timeout: no recent network activity`, когда эндпоинт
принял QUIC, но не ответил на CONNECT-IP. Исходная причина сохраняется в
цепочке ошибок.

#### v1.14.0-lx.25-rc.3

**Цепочки «через detour» перестали молча не подниматься.** ([SPEC 060](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md),
[SPEC 021](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md))

Клиенты прячут свои VLESS-серверы за WARP и собирают `MASQUE detour VLESS`.
На части узлов такая связка не работала вообще: висела ~15 секунд и падала с
`tls handshake: EOF`, по которому причину не восстановить.

Причина не в ядре и не в SNI. Нижнее плечо пересылает наш ClientHello **от
своего имени**, и если PMTU за этим плечом меньше размера ClientHello —
пакет теряется молча: ICMP «fragmentation needed» до клиента не доходит.
Замер на живых узлах даёт чистый порог по размеру: 1488 B проходит, 1502 B
исчезает, и порог принадлежит пути за плечом, а не протоколу — на других
узлах те же самые байты идут насквозь. Воспроизводится голым `curl` без
sing-box. Бьёт не только по MASQUE: `VLESS detour VLESS` через тот же узел
падает так же.

Лечится фрагментацией первой TLS-записи — механизм в ядре уже был
(`fragment` / `record_fragment`), не хватало умолчания: пользователь не
обязан знать про чужую дыру и помнить, где ставить флаг. Теперь
`record_fragment` включается сам, когда outbound диалит через `detour`.
Точка одна — `NewClientWithOptions`, до выбора движка, поэтому STD, uTLS и
REALITY получают одинаковый дефолт. Явный выбор пользователя всегда сильнее;
`fragment: true` не апгрейдится добавлением record-split. Цена ограничена
хендшейком: переписывается только первая запись, установившийся поток не
трогается. Прямой путь (без `detour`) не затронут.

Отдельно MASQUE перестал быть единственным outbound'ом мимо `common/tls`:
на h2 он вёл TLS голым `crypto/tls.Client` ради pinning'а по ECDSA-ключу
endpoint'а — и вместе с этим не получал ничего из общего слоя. Теперь h2
ходит через общий клиент, pinning переносится поверх него и проверен как
юнит-тестом, так и живым коннектом с подменённым `public_key`. h3 не тронут:
QUIC не несёт TLS поверх TCP.

Проверено на живых узлах подписки: матрица 19 узлов × 2 направления
(`MASQUE-over-VLESS` и `VLESS-over-MASQUE`) — **38/38** по связности и
**38/38** по сквозным 5 МБ, без единого обрыва. Узлы, на которых связка не
поднималась вообще, работают в обе стороны.

**Демон научился слушать несколько адресов сразу.** ([SPEC 055](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/055-LXD_DAEMON_SKELETON/SPEC.md))

`listen` в `daemon.json` принимал ровно один адрес, и это упиралось в
реальную конфигурацию: демон нужен и с LAN-интерфейса, и с loopback
одновременно. Единственным способом было `0.0.0.0` — а он заодно выставляет
наружу все прочие интерфейсы хоста, включая те, на которых слушать не
планировали.

Теперь `listen` принимает объектную форму с общим портом:

```jsonc
"listen": {"address": ["192.168.10.1", "127.0.0.1"], "port": 19091}
```

Обе плоскости (gRPC и admin REST) одинаково доступны на каждом адресе —
это один и тот же сервер на нескольких листенерах, а не копии. Строковая
форма `"127.0.0.1:19091"` не изменилась: существующие файлы править не
нужно, и одиночный адрес записывается обратно строкой, поэтому переустановка
службы не конвертирует конфиг оператора в другую форму.

Бинд — всё или ничего: если хоть один адрес не поднялся, демон падает с
ошибкой, называющей адрес, а уже открытые сокеты закрываются (иначе порт
остался бы занят до перезапуска процесса). Промежуточное состояние
«поднялся наполовину» — снаружи здоров, но недоступен ровно там, где нужен, —
исключено намеренно: молчаливая деградация управляющего канала стоит дороже
громкого отказа на старте.

Масок в адресах нет намеренно: ядро биндит один адрес, а не диапазон, поэтому
`192.168.10.1/32` отвергается с явным сообщением вместо того, чтобы позволить
файлу обещать несуществующее поведение. Ограничение того, *кому* можно
подключаться, остаётся задачей файрвола. Первый адрес в списке — рекламируемый:
на него указывают инвайты регистрации, локальный клиент и сводка установки.

**XMUX — переиспользование HTTP-соединений в XHTTP.** ([SPEC 059](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/059-XHTTP_XMUX/SPEC.md))

Секция `xmux` приходит в конфигах из подписок и до сих пор молча
отбрасывалась — поля не было в опциях. Теперь клиент держит пул
HTTP-соединений и ротирует их по правилам Xray: делает то, что задумал
владелец сервера, и не платит полный TCP+TLS(+REALITY) хендшейк на каждый
поток. Дефолты применяются и без секции.

#### v1.14.0-lx.25-rc.2

**XHTTP packet-up/stream-up больше не залипает на дайле — узел за CDN
поднимается.** ([SPEC 002](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/002-XHTTP_CLIENT_TRANSPORT/SPEC.md))

Xray отдаёт stream-down только после того, как сессия получила первый
uplink-пакет: до этого ему нечего слать вниз. Наш дайл поступал зеркально
наоборот — ждал ответ на download-GET, прежде чем отдать conn наверх и
позволить записать первый uplink. Ни одна сторона не двигалась. Обратный прокси
перед Xray добивал зависший запрос своим upstream-таймаутом, поэтому наружу
это выглядело как **`504 Gateway Timeout`**, а в LxBox — как узел с пингом
`-1`, который «в v2rayN и NekoBox+ работает».

Воспроизведено на проводе по пути VK-CDN → nginx → Xray. Эталонный клиент
([sing-box-extended](https://github.com/shtorm-7/sing-box-extended), ядро
NekoBox+) на том же конфиге живёт: его `OpenStream` возвращается сразу после
установки соединения (`httptrace` `GotConn`), а ответ разбирает асинхронно.
Сверка конфигов узла (наш `/config/running` против бинарного профиля
NekoBox+) показала совпадение всех полей транспорта — расходилось только
поведение дайла, `xmux` в отказе не участвовал.

`dialPacketUp` и `dialStreamUp` теперь отдают conn немедленно, а RoundTrip на
download уходит в горутину и позднее связывает reader (или ошибку). Отсюда —
поздняя привязка reader в `packetConn` и `splitConn`: `Read` синхронизируется
по `created`, `Close` не трогает несвязанный body, а read-дедлайн в
`packetConn` становится настоящим (был `os.ErrInvalid`) — при несвязанном
reader закрывать нечего, и только он способен освободить залипший `Read`.
Регрессионный тест поднимает h2c-сервер с тем же контрактом (stream-down
придерживается до первого uplink) и падает по старому коду в обоих режимах.

Полевая проверка на устройстве обязательна до промоута: узел за VK-CDN
(packet-up, session в header, seq в query) — туннель, URL-тест, реальный
трафик.

**Демон больше не жжёт ядро CPU при открытом лаунчере.**

Лаунчер передавал `Interval:1000`, имея в виду миллисекунды; сервер читал
значение как `time.Duration` (наносекунды) и заводил тикер на 1мкс —
`SubscribeConnections` строил снапшоты соединений на предельной частоте
(`top`: 0.5% ↔ 107%). Оба `Subscribe*`-стрима клампят интервал снизу до 200мс;
положительное значение ниже пола дополнительно оставляет warn в логе демона,
поэтому юнит-баг клиента виден сразу, а не через профилирование.

#### v1.14.0-lx.25-rc.1

**HTTP-пробник узла: `GetURLViaOutbound`** (SPEC 058, фича
[OBSERVABILITY](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/006-OBSERVABILITY/FEATURE.md)).
Диагностика узла до сих пор упиралась в одно число: `URLTestOutbound` отвечает
«жив, N мс» и выбрасывает тело. Класс жалоб «пинг есть, а сайты не открываются»,
«узел работает, но сервисы считают меня другой страной», «WARP подключён,
а `warp=off`» этим не закрывался — нужны данные ответа, а не факт ответа.

Новый unary-RPC делает GET по произвольному URL **через узел, адресуемый тегом**,
и возвращает тело. Адресация тегом принципиальна: проверить участника группы
можно, не переключая активный selector, то есть не ломая живые соединения
пользователя. Снаружи (обычным запросом с устройства) это невыразимо — там
проверяется маршрут целиком, а не конкретный узел.

Контракт:

- `GetURLViaOutbound(outboundTag, link, timeout, maxBytes, headers)` → объект
  `{Status, Content, Truncated, ContentType, RemoteAddr, ElapsedMs}`.
- Тег резолвится **в обоих менеджерах** — outbound и endpoint, — поэтому WG/AWG-узлы
  проверяются тем же вызовом (механика донора `URLTestOutbound`).
- **Не-2xx — результат, а не ошибка**: 403 от Cloudflare это говорящий ответ, ради
  которого пробник и существует. Ошибка (Variant B, в payload) остаётся за
  несостоявшимся обменом: неизвестный тег, отказ dial/TLS, таймаут.
- Тело клампится в ядре: `maxBytes=0` → 256 KiB, потолок 1 MiB, обрезка помечается
  `Truncated` — молчаливого усечения нет. Клиент не может заказать неограниченное
  чтение в память gomobile-процесса.
- `RemoteAddr` — адрес, достигнутый **изнутри туннеля** (куда резолвилась цель через
  этот узел), не exit-IP узла: exit-IP приносит тело.
- `ElapsedMs` включает чтение тела и **в историю urltest не пишется** — иначе фетч
  по произвольному URL испортил бы показания задержек узла в UI. Осознанное
  отличие от донора.
- Отмена — закрытием вызова (fetch дочерен per-call ctx), как у `URLTestOutbound`.
- HTTPS на Android работает через тот же certificate-store, что и собственный
  HTTP-клиент libbox: системный пул x509 в mobile-процессе пуст.

Границы (SPEC 058 §5): только GET — произвольные методы через все туннели
пользователя это уже не диагностика; ядро не парсит тело, поэтому смена формата
`cdn-cgi/trace` или ip2location не становится багом ядра; проба — реальный трафик
и пробуждение спящих WG-узлов, поэтому вызывается по явному действию пользователя,
без фоновых обходов списка узлов.

Форма libbox: возврат — объект с геттерами, опциональные заголовки — nullable
`*HTTPHeaders` с билдером `Add(key, value)` (мост gomobile не несёт ни map,
ни slice пар, ни overload'ов); `Host` перекладывается в поле запроса. Голых
string-возвратов не добавлено (SPEC 038).

Заглушка без `with_lx_command` отвечает `Unimplemented` — безтеговая сборка
остаётся поведенчески эквивалентна апстриму. Юниты покрывают резолв обоих
менеджеров, не-2xx как результат, кламп/усечение (включая границу «ровно
в лимит»), Variant B (тег/dial/таймаут), не-STARTED, отмену, нетронутую историю
urltest и `Host`; прогон чистый под `-race`.

Дрейф upstream на момент среза проверен по merge-base (runbook §2): единственный
расходящийся subject — `Fix oomkiller service stub build` (`9fa673d10`), уже
поглощённый более поздней апстримовой лентой (наш `service/oomkiller/service_stub.go`
несёт и `s.network`, и более новую сигнатуру `newAdaptiveTimer(…, s.writeOOMReport)`),
cherry-pick откатил бы назад — не берётся. Форк-сабмодули на своих пинах.

#### v1.14.0-lx.24

**Промоут линии lx.23 → lx.24-rc.2 в stable.** Свод: демон `lxd` как
устанавливаемая служба с админ-плоскостью и mTLS, два краш-фикса ядра,
upstream-синк 2026-08-11 и переезд сборки на go1.26.5. Инженерные детали — в
секциях ниже (`v1.14.0-lx.24-rc.1`, `v1.14.0-lx.24-rc.2`, `v1.14.0-lx.23`);
пользовательские ноты —
[docs-lx/releases/v1.14.0-lx.24.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/releases/v1.14.0-lx.24.md).

⚠️ **Тег `v1.14.0-lx.23` не срезался** — его содержимое (SPEC 033, SPEC 055,
FEATURE 006) уехало в поле впервые именно здесь, поэтому нумерация релизов
идёт `lx.22 → lx.24`, а секция `#### v1.14.0-lx.23` осталась в этом логе как
инженерная запись без соответствующего тега.

Состав:

- **Фича 014 целиком** (SPEC 055 + 056 + 057): `sing-box lxd` — headless-демон
  за управляющим каналом, переживающим reload и битый конфиг; `POST /admin/apply`
  с валидацией через собственный `sing-box check` и откатом на last-good;
  `rollback`/`start`/`stop`/`config`/`status`/`info`; mTLS-регистрация клиентов
  одноразовым инвайтом (сертификат = полный мандат, Bearer — операторский
  loopback-only мандат `client add/list/remove`); собственный ротируемый
  `lxd.log`; установка службы на macOS (`install` / `install-user`) и печать
  рецепта на Linux. Настройки — только `<state-dir>/daemon.json`,
  connection-флагов нет.
- **Краш-фиксы ядра:** пустой `members` у `dns_group` больше не паникует на
  `rand.IntN(0)` при раннем дайле WG-bind через detour-цепь с доменным узлом
  (SPEC 033, полевой краш lx.22 на android/arm64); `GetRules` в attached-режиме
  берёт роутер из сервисного контекста вместо nil-`*box.Box` (FEATURE 006).
- **Upstream-синк 2026-08-11** (`4902660f8`, свод 1.14.0) с перебазированными
  форк-сабмодулями и **go1.26.5** как единым сборочным тулчейном (SPEC 044).

Дрейф upstream на момент среза тега проверен по merge-base (runbook §2):
единственный расходящийся subject `Fix oomkiller service stub build` (`9fa673d10`)
уже поглощён более поздней апстримовой лентой — наш `service_stub.go` несёт и
`network adapter.NetworkManager` из этого фикса, и более новую сигнатуру
`newAdaptiveTimer(..., s.writeOOMReport)`; cherry-pick конфликтует откатом назад,
поэтому не берётся. Форк-сабмодули (`wireguard-go` `c6c8a831ef70`, `sing-tun`
`d67734281390`, `gvisor`-снапшот) содержат пины `go.mod`, все три `replace`
резолвятся на `./submodules/*`. rc.2 device-verified владельцем.

#### v1.14.0-lx.24-rc.1

**Демон `lxd` дорос до устанавливаемой службы: apply/rollback, mTLS, свой
ротируемый лог, установка на macOS и рецепт для Linux.**
([SPEC 056](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/056-LXD_APPLY_ROLLBACK/SPEC.md),
[SPEC 057](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/057-LXD_MTLS_SERVICE/SPEC.md),
[FEATURE 014](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/014-LXD_DAEMON/FEATURE.md),
руководство оператора — [docs-lx/lxd-daemon.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.md))

Продолжение скелета из lx.23. ⚠️ **Синтаксис изменился:** `lxd run` →
голое `lxd`, а connection-флагов (`--listen`/`--tls`/`--secret`/`--secret-file`)
больше нет вовсе — настройки демона живут в `<state-dir>/daemon.json` (0600), и
вопрос «кто побеждает, файл или флаг» невозможен по построению. Без файла
dev-запуск получает фиксированные дефолты (plain h2c на `127.0.0.1:9091`, без
секрета); файл неявно не создаётся.

**Админ-плоскость с гарантиями (056).** `POST /admin/apply` валидирует кандидата
собственным `sing-box check`, при провале старта откатывается на last-good;
`rollback`/`start`/`stop`/`config`/`status`, память run-состояния и прерванного
apply через рестарты. Инфраструктурный сбой валидатора больше не выдаётся за
вердикт по конфигу: отмена родительского запроса — 500, а не 422 («ваш конфиг
битый» нельзя говорить, когда ничего не проверено); свой таймаут в 10 s —
вердикт. Очередь за `applyAccess` после teardown отвечает «daemon is shutting
down» вместо того, чтобы трогать уже снесённый сервис.

**mTLS и роли (057).** Демон сам себе CA; клиент регистрируется одноразовым
инвайтом `адрес#отпечаток#код` и дальше опознаётся по сертификату — **сертификат
это полный мандат**, Bearer поверх не требуется (клиенты секрета не знают, и
требование обоих запирало бы каждый лаунчер). Bearer — операторский мандат
**loopback-only** маршрутов `client add/list/remove`: минт кода это выдача
доверия, из сети он недоступен в принципе. Новый `GET /admin/info` отдаёт
паспорт демона (версия, state_dir, listen, отпечаток, pid, uptime, log_path) —
клиент не хардкодит пути.

**Свой лог вместо вечного append.** Под службой (stdout не терминал) демон
перехватывает stdout/stderr на `<support>/lxd.log` — туда попадает всё, включая
лог ядра и паники рантайма — и ротирует по возрасту/размеру. Дефолты «≈сутки
истории»: 24 ч, 1 бэкап, 20 МБ страховочный потолок; ключи `log_max_size_mb` /
`log_max_backups` / `log_max_age_hours` в daemon.json. Повод конкретный:
launchd `StandardOutPath` не ротируется — наблюдался рост до 39 МБ за ~1.5 суток
на info-логах ядра, а `newsyslog` не умеет пути с пробелами и не покрывает
user-scope. В терминале лог остаётся на экране.

**Служба.** macOS — `--service=install` (системный LaunchDaemon) и
`install-user` (LaunchAgent без sudo) ставят по-настоящему: сами материализуют
daemon.json (скан свободного порта с 19091, генерация секрета, mTLS), пишут
plist, бутстрапят и печатают сводку с одноразовым инвайтом. **Linux — только
печать рецепта** (принцип: всё, что меняет диск, делает оператор): детект init
по `/proc/1/comm` с фолбэками, печать ссылки на нужный раздел руководства,
готовых к вставке `daemon.json`, unit'а systemd или init-скрипта procd и команд
включения; секрет на экран не попадает — в рецепте стоит подстановка
`$(head -c 32 /dev/urandom | xxd -p -c 64)`, значение рождается на хосте.
`uninstall --purge` там тоже печатает `rm -rf`, а не выполняет. Вместо режима
`--service=print` — флаг `--dry-run`, работающий и с install, и с uninstall.
Windows — по-прежнему заглушка.

CI получил отдельный шаг `go test -race` для `./lxd/` и `./cmd/sing-box/`:
пакет существует только под `with_lx_command`, без явного шага его сьюта была
«[no test files]» и молча гнила.

#### v1.14.0-lx.24-rc.2

**Ветка догнала upstream и переехала на go1.26.5.** Кода lx-слоя это не
меняет — rc.2 нужен, чтобы прогнать на устройстве апстрим-хвост и новый
тулчейн до промоута lx.24 в stable.

**Upstream-синк 2026-08-11.** Ветка снова на вершине `upstream/testing`
(`4902660f8`, changelog-свод 1.14.0). `upstream/testing` был force-push'нут
после нашего мержа 2026-08-07: формально «235 коммитов дрейфа», реально новых —
19, взяты cherry-pick'ом (runbook §2). Заметное: DNS-кеши локального транспорта
партиционируются по сигнатуре интерфейса (смена сети больше не отдаёт чужой
кеш); WireGuard-хендшейк резолвит **все** адреса домен-пира и гонит их
наперегонки (`SetEndpointResolver`, fan-out); `daemon`-подписки эндпоинтов
переживают перезапуск сервиса (`followInstance`); hijacked-DNS получил
process info; фиксы reset network, FakeIP async-save, Android process finder,
unbounded-аллокаций на злом SRS (sing v0.9.0-beta.2, typed varbin) и OOM-стаба.
Форк-сабмодули перебазированы ДО ядра (runbook §1): sing-tun → `d67734281390`
(SPEC 040 сверху), wireguard-go → `c6c8a831ef70` (AWG2 + SPEC 041 сверху;
разрешение `SendHandshakeInitiation` = AWG-паддинг/junk + апстримный fan-out);
gvisor без дрейфа. Пины go.mod выровнены с upstream tip (sing v0.9.0-beta.2,
quic-go mod.4, sing-quic beta.2, openconnect 20260810, cronet-go 20260807 —
⚠️ musl-producer запустить вручную при следующем релизе, SPEC 023).
**Сборочный тулчейн переехал на go1.26.5 вслед за апстримом** (решение
владельца 2026-08-11; go1.26.5 = текущий последний стабильный Go): `go.version`
бампнут, win7-скрипт взят апстримовый (патченный go1.26.5) — принцип SPEC 044
«отгружаем тем же тулчейном, что upstream» восстановлен. Локально на 1.26.5
зелёные: полный LX_TAGS-бинарь (badtls-линковка), оба сабмодуля, тесты ядра.
Девайс-прогон этого rc на реальном устройстве обязателен до промоута в stable
(runbook §1.4 — пере-баз сабмодулей; SPEC 044 — смена тулчейна, профиль
hy2/quic): туннель, DNS, URL-тест, WG/AWG — несколько раз.

#### v1.14.0-lx.23

**Ядро больше не падает на старте с доменным узлом в detour-цепи WireGuard.**
([SPEC 033](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/033-DNS_GROUP_SERVER/SPEC.md))

`box.preStart` поднимает endpoints (вместе с outbounds) раньше DNS-транспортов.
Ранний дайл WG-bind через detour-цепь с доменным узлом уходил резолвиться в ещё
не стартовавшую группу `dns_group`: `members` пуст, survival-ветка выбирала
`best[rand.IntN(0)]` — паника на нулевом аргументе, ядро не поднималось вовсе.
Гейт в `selectTarget`: пустой `members` = группа не стартована → типизированная
ошибка «not started», вызывающий ретраится сам, когда транспорты поднимутся.
Полевой краш LxBox на 1.14.0-lx.22 (android/arm64).

Окно не гонка: при таком конфиге оно открыто на каждом старте, а медленный старт
`fakeip` (bbolt-батч) растягивает его до гарантии. Апстримные транспорты
(`udp`/`tls`/`https`) ранний запрос переживают — паниковала только группа,
поэтому правка локальная. ⚠️ Кольца вида «DNS-сервер → `detour` на узел → его
домен резолвится через тот же сервер» ядро по-прежнему не валидирует: детекторы
циклов работают внутри графа DNS-серверов и внутри графа outbounds по
отдельности, а такое кольцо динамическое — селектор переключился на узел с
IP-адресом, и кольца нет. Это зона приложения
([SPEC 024](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/024-CONFIG_LOOP_GUARD/SPEC.md)).

**RPC `GetRules` роняло ядро в attached-режиме.**
([FEATURE 006](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/006-OBSERVABILITY/FEATURE.md))

При запуске с `services: [{"type": "api"}]` ядро строит `Instance` через
`attachInstance` — прицепляется к уже поднятому box снаружи, и поля `instance`
(`*box.Box`) у него нет: его заполняет только владеющий `newInstance`. `GetRules`
ходил за таблицей правил через `instance.Router()` и получал nil-деref в
`box.go:697` — первый же вызов RPC убивал процесс. Роутер и так лежит в сервисном
контексте (`box.go` регистрирует `adapter.Router`; тем же приёмом его берёт
`clashapi`), поэтому он резолвится в поле `Instance.router` в обоих конструкторах,
а `GetRules` читает поле. Нулевой роутер деградирует в `codes.Unavailable` — та же
дисциплина, что у `GetRunningConfig`. Остальные lx-RPC этого паттерна не имели:
они берут `ctx` и менеджеры, которые `attachInstance` заполняет.

**Сабкоманда `sing-box lxd run` — скелет headless-демона.**
([SPEC 055](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/055-LXD_DAEMON_SKELETON/SPEC.md),
[FEATURE 014](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/014-LXD_DAEMON/FEATURE.md))

Первая задача фичи 014: ядро живёт in-process за долгоживущим управляющим
каналом — модель апстримного десктопного демона (`experimental/boxdd`), но
headless и в форме сабкоманды существующего бинаря (один артефакт, extractor
лаунчера не трогается, version skew невозможен).

`sing-box lxd run -c config.json --listen 127.0.0.1:9091 --secret …` под тегом
`with_lx_command`; без тега сабкоманды нет, пакет — пустой стаб. Порядок внутри:
чтение конфига → `daemon.NewStartedService` (владеющий режим, тот же кодопуть,
что libbox/boxdd) → `daemon.NewServer` (gRPC, Bearer-интерцепторы, health,
reflection) → listener → и только потом `StartOrReloadService`. Несущее свойство
архитектуры: **канал переживает reload и битый конфиг** — провал старта или
reload'а логируется, демон остаётся слушать в FATAL. SIGHUP перечитывает файл и
подменяет инстанс под живым сервером; SIGINT/SIGTERM — `CloseService` →
`grpcServer.Stop` → `Close`. Ни одной правки в апстримных файлах: сабкоманда
самонавешивается через `init()`.

#### v1.14.0-lx.22

**Группа `urltest` больше не сидит на мёртвом узле до следующего прогона.**
([SPEC 054](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/019-URLTEST/HISTORY.md#task-054))

Продолжение [SPEC 052](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/052-NETSTACK_CONNECT_DEADLINE/SPEC.md):
тот дал быстрый сигнал об отказе (ошибка за 15 с вместо 127 с тишины), но
потреблять его было некому. Реакции на ошибку боевого дайла у `least_test` не
было вовсе — ни у нас, ни в апстриме: причина отказа неоднозначна (мёртвый узел
против мёртвого сайта против моргнувшей локальной сети), поэтому выбор группы
пересчитывался только в хвосте пробного прогона, то есть до `interval` (по
умолчанию 3 минуты), а с `passive_check` и дольше.

Теперь отказ класса «путь мёртв» — таймаут дайла (включая 15-секундный дедлайн
SPEC 052), `EHOSTUNREACH`/`ENETUNREACH`/`ETIMEDOUT` — даёт узлу **+1 штраф** и
один запасной дайл через лучшего кандидата. Кап — две попытки на пользовательский
дайл; успех запасного переносит на него выбор группы **без** разрыва живых
соединений. `ECONNREFUSED`/`ECONNRESET` штрафа не дают и фолбэк не запускают:
узел донёс пакет, отказало назначение — через другой узел будет тот же отказ.
Отмена вызывающим (`context.Canceled`) тоже не считается.

Когда лучший-по-скорости набирает **3 штрафа**, группа переходит в аварийный
режим: выбор ранжируется двумя уровнями — сначала по штрафам, затем по задержке.
Победители по штрафам (обычно все с нулём) соревнуются по скорости, как обычный
`least_test`. Штраф обнуляется **только доказательством жизни** — успешным
боевым дайлом или ответом на пробу; сбросов по времени нет. Если штрафы набрали
все кандидаты (умер путь целиком, ранжировать нечего) — принудительный прогон
проб, не чаще раза в 2 минуты, отсчёт от **конца** прошлого прогона. И на время
аварийного режима отключается пропуск проб по `passive_check`: иначе рабочий
запасной пассивно подтверждается, циклы пропускаются, и оштрафованный бывший
лидер никогда не получает пробу, которая сбросила бы ему штрафы.

Ни одного нового таймера: все проверки — дельты по метке времени в момент
события, что переживает и сон устройства, и заморозку процесса. `round_robin`
не затронут (у пула своя машинерия здоровья, SPEC 019 v2); UDP штрафов не
копит, но выбором пользуется общим. Дедупа по назначениям сознательно нет:
один заблокированный сайт может уронить группу в аварийный режим, но тот
деградирует мягко — трафик уходит на здоровые узлы и всё работает, а штрафы
смывает первый же ответивший ретест.

⚠️ **Полевого прогона не было** — шесть юнит-тестов и стенд; проверяется этим выпуском.

**Соединения через WireGuard больше не висят по две минуты без ошибки.**
([SPEC 052](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/052-NETSTACK_CONNECT_DEADLINE/SPEC.md),
выпущено в `v1.14.0-lx.21`)

TCP-дайлы через gVisor-стек были единственным классом путей в ядре без
таймаута: `C.TCPConnectTimeout` (5 с) живёт только в системном `net.Dialer`,
netstack его обходит структурно, и ни один слой выше (route, группы, detour,
tun-инбаунд) не ставит дедлайн. Единственной границей оставался SYN-бэкофф
gVisor: шесть ретрансмитов, 1+2+4+8+16+32+64 — **127 секунд** до ошибки (на
стенде: `2m7.065s`). Для доменных назначений хуже: перебор адресов по очереди,
до N×127 с. Полевой дамп горутин показал 16 дайлов, припаркованных в
`DialTCPWithBind` на одном WARP-эндпоинте.

Это унаследованный апстрим-дизайн (файл байт-в-байт совпадает с upstream), не
регрессия форка; QUIC-аутбаунды спаслись случайно — у `quic-go` свой пятисекундный
дефолт рукопожатия. Ручка `TCPSynRetriesOption` в нашем пине gVisor мертва:
хранится и валидируется, но нигде не читается, — так что единственным рычагом
остаётся дедлайн контекста.

Добавлен одноразовый connect-дедлайн `C.TCPTimeout` (15 с) в листовом шве
`DialTCPWithBind` и в трёх родственных точках (openvpn, openconnect, tailscale),
найденных адверсариальной проверкой диффа. Именно 15, а не 5: столько же длится
проба здоровья, и пользовательский бюджет ниже пробного открыл бы вилку, в
которой медленный-но-живой узел проходит пробы, а все боевые дайлы через него
падают. Замеренный потолок настоящего холодного дайла — 4.8 с при нулевом RTT
(пересборка устройства уровня 3 плюс рукопожатие), в поле с потерянным первым
пакетом инициации 8–10 с; пятисекундный кап резал бы свои же пробуждения.
Дедлайн привязан к фазе установки через `defer cancel()` и физически не может
пережить её в возвращённом соединении — иначе повторился бы класс SPEC 050,
где истёкший дедлайн убивал живой поток XHTTP. Бюджет на каждый адрес отдельный,
поэтому мёртвый первый AAAA не съедает время живого A. UDP не тронут: у
netstack-«дайла» UDP нет сетевой фазы, а любой дедлайн стал бы дедлайном сессии.

Стенд: blackhole-дайл 127 с → 15.05 с; тёплые дайлы и пробуждения не задеты.

**REALITY-узлы на свежих серверах Xray снова ходят.**
([SPEC 053](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.md))

Xray v26.7.11 коммитом [`af7eb68`](https://github.com/XTLS/Xray-core/commit/af7eb68028732a8ee3c0e5d6ab2b8a657bb2e770)
включил `minClientVer` **по умолчанию** — порог `26.3.27`. Раньше незаданное
поле означало «не проверять вовсе», так что операторы получили отсечку без
единого действия со своей стороны. Апстримный sing-box объявляет в
REALITY-рукопожатии версию `1.8.1`, зашитую константой ещё в 2023-м
(`common/tls/reality_client.go`, первые три байта `SessionId`), — и потому
оказывается ниже порога.

**Симптом обманчив: ошибки нет.** Проверка версии — одно из четырёх AND-условий
в `XTLS/REALITY`, и при провале сервер не рвёт соединение, а прозрачно
проксирует его на камуфляжный `dest` с настоящим сертификатом. Так задумано —
иначе пробер отличал бы REALITY-сервер по форме отказа. Для пользователя это
выглядит как «узел не работает, но в логе чисто», и неотличимо от неверного
`short_id`, чужого публичного ключа или разъехавшихся часов.

**Исправление** — объявлять ровно требуемый минимум `26, 3, 27`. Сравнение там
целочисленное и нестрогое (`>=`), поэтому выше порога подниматься незачем.
Со старыми серверами совместимость сохраняется: они либо не сверяют версию
вовсе, либо сверяют с порогом ниже нашего. Ту же правку сделал mihomo
([`d8231b3`](https://github.com/wiktorbgu/mihomo-mikrotik/commit/d8231b36e7a55656d6eff6028783a0412eeb8274)).

Правка живёт в апстримном файле, который апстрим активно трогает (kTLS, ECH,
TLS spoof), — маркер `// lx: SPEC 053` и запись в реестре
[HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/004-HOTFIXES/FEATURE.md)
стоят затем, чтобы встречное изменение не сняло её молча.

⚠️ **Полевого прогона не было** — собрано и сверено с исходниками XTLS
построчно, но против живого сервера Xray ≥ v26.7.11 не проверялось (стенда
нет). Отчёты приветствуются.

#### v1.14.0-lx.20-rc.6

**Исправляет rc.5, который падал на старте.** Полевой tombstone с CPH2411:
SIGABRT в `libbox.so`, стек — `endpoint.go:312 → e.tunDevice.Start() →
stackDevice.Start() → udpForwarder.Start() → f.udpNat.Start()`, nil по
смещению `0x78` (поле `classAccess` структуры `UDPNat`). Падение плавающее:
через раз запускалось нормально.

**Корень — не сам баг, а способ, которым я закрывал дрейф в rc.5.** Из 14
недостающих коммитов `wireguard-go` были взяты 3 — по признаку «на эти
символы ругается компилятор» (`undefined: device.PeerLookupFunc`). Пропущены
оказались, в частности:

- `15b912c device: fix TOCTOU race during session state update (#77)`
- `2ad9837 device: refactor container locking for lock-order clarity`
- `010dd5c device: fix some lock ordering violations, add a test for a deadlock we hit`

То есть ровно исправления гонок и порядка блокировок — они не дают ошибок
компиляции, поэтому выборочный cherry-pick их и не подхватил. Получилось
состояние, которого у апстрима никогда не существовало: `go build`, `go test`
и `lx-check` зелёные, а на устройстве — плавающая паника при старте.

**Исправление.** Форк перепривит на ПОЛНУЮ апстримовую ленту, наши патчи
лежат сверху, а не наоборот:

- `wireguard-go` — база `f39689a` (ровно то, что требует `go.mod`), все 14
  апстримовых коммитов на месте; поверх 7 наших: AWG2-обфускация,
  transport padding (SPEC 025), reserved-vs-magic (SPEC 026),
  egress-provider, IpcGet-паритет, rebind по give-up (SPEC 041). Три прежних
  cherry-pick'а выброшены — их API теперь в базе.
- `sing-tun` — наш SPEC 040 (self-heal acceptLoop) лёг поверх апстримового
  `da24aca`, а не наоборот.

**Инспекция кода перепрививки.** Апстрим вынес тела циклов приёма и отправки
в `processInboundContainer`/`processOutboundContainer` и ввёл
`MessageEncapsulatingTransportSize` — резерв под префикс для
`conn.Bind.Send()`. Наш AWG-паддинг занимает ровно это место, поэтому
константа занулена в `noise-protocol.go` (`// lx:` комментарий там же), а
headroom учтён в `allocLength` обеих функций подготовки пакета. Конфликт в
`receive.go` оказался чисто структурным — в нашей стороне блока не было ни
одной AWG-строки, взята апстримовая версия.

**Процессный вывод, записанный в раннбук (раздел 1).** Проверять сабмодуль
надо не «есть ли у апстрима новые коммиты», а машинно: **содержит ли наша
ветка ровно тот коммит, который требует `go.mod`**. И брать ленту целиком —
выборочный cherry-pick по ошибкам компилятора пропускает именно то, что
чинит гонки.

#### v1.14.0-lx.20-rc.5

Синхронизация с апстримом: **235 коммитов** `upstream/testing` влиты
(merge-base `c9e81856e` → tip `d1e283be4`), дрейфа больше нет. Своих изменений
поверх `rc.4` нет — весь релиз про приведённую базу (SPEC 051,
[SPEC.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-051)).

**Что приехало из апстрима.** 97 исправлений, 54 добавления, 21 обновление
зависимостей. Клиентски значимое:

- `Fix TUN dispatcher deadlock` — через бамп `sing-tun`;
- `dns: Fix completed race rule blocked by earlier armed rule` — гонка в
  DNS-роутере (+85 строк регрессионного теста у апстрима);
- `Fix DNS route suffix matching`, `Fix TCP DNS retry`, `dns: Add namespace and
  parallel support for evaluate`;
- `wg: Fix input packets peer lookup`, `wg: Fix InputPackets exceeding device
  batch size`, `Fix wg detour`, `wireguard: Fix system device configures DNS for
  interface`;
- `Fix inconsistent URLTest results` — учёт мультиплекса при замерах
  (`OutboundWithMultiplex`); нашей задачи 050 не касается, `URLTestGroup.Close()`
  у апстрима по-прежнему не отменяет идущий прогон;
- `Add hysteria2 chrome parrot support`, `Add initial_path option to remote
  rule-sets`, `Add multiple tags support to rule-sets`.

Крупные апстримовые новинки в сборку форка **не входят** по клиентскому профилю:
`openvpn`/`openconnect`, `snell`, USB/IP, bridge-outbound, L3-forwarding, DERP,
desktop/Windows-сборки. Их build-теги в AAR не добавляются (`build_libbox`,
блок `lx:begin no-tailscale` и соседние комментарии).

**Разрешение мержа.** 65 конфликтных файлов. `*.pb.go` регенерированы через
`make -f Makefile.lx lx-proto`, а не слиты руками; 27 файлов без наших коммитов
(проверено по авторству, не по маркерам) взяты апстримовыми целиком; остальные
разобраны поштучно с сохранением SPEC 017/018/019/020/028/046/050.

**Три поломки сделало АВТОслияние, а не конфликты** — git молча склеил обе
стороны:

- `adapter/outbound.go` — потерялся импорт `time`, нужный нашему
  `IdleSuspendable` (SPEC 020);
- `dns/client_log.go` — `logRefreshedResponse` задвоился (наша версия с
  `transport` + апстримовая);
- `transport/wireguard/endpoint.go` — после нашего nil-guard остался апстримовый
  `return e.tunDevice.Close()` ⇒ nil-паника в `TestPortAddressesSurviveTeardown`.

Вывод записан в спеку: список конфликтных файлов — **не** список зон риска,
проверять надо сборкой и тестами под всеми тегами.

**Блокер AAR и как он снят.** Мерж поднял `tailscale` 1.92 → 1.102, а тот
требует из `wireguard-go` API, которого не было в базе нашего AWG2-форка:
`PeerLookupFunc`, `NewPeerConfig`, `SetPeerLookupFunc`, `PeerSessionState`,
`AllowedIPs.LookupFromPacket`. Цепочка —
`libbox/native_shell_session.go` → `protocol/tailscale/tailssh` →
`wgengine/wgcfg` → `wireguard-go/device`; тегами не обходится, так как `tailssh`
гейтится по `with_gvisor`. Ядро при этом собиралось, ломался только AAR.

Закрыто **тремя cherry-pick'ами** в форк-сабмодуль
(`Leadaxe/wireguard-go-awg2-lx`, `1255464` → `ce20e73`): `e924a91`, `f69b247`,
`7c3a736`. Полный re-graft не понадобился. Конфликты во всех трёх — одной
природы (невзятый `70b09a6` переименовал `AllowedIPs.mutex` → `mu` и
`IPv4`/`IPv6` → `ipv4`/`ipv6`): взята их логика с нашими именами полей.
В `device/timers.go` сохранены оба вызова — апстримовый
`noteSessionHandshakeStopped()` идёт **перед** нашим `handleHandshakeGiveUp()`
(SPEC 041), чтобы потребитель видел «handshake stopped» до пересоздания сокета.
Семантика нейтральна: `lookupFunc` ставится только tailscale-движком, при
nil-хуке поведение прежнее. Здесь же снят временный shim `lx:begin awg-lookup`.

**Проверено:** все 94 файла с lx-маркерами сохранили свои блоки, 55 lx-only
файлов на месте, патчи HOTFIXES 028/029/030/039/045/046/047/050 найдены
поимённо; AWG-обфускация цела (8 тестов, включая reserved-vs-magic SPEC 026 и
transport-padding SPEC 025); `go build ./...`, `go test ./...` без тегов,
`lx-check`, оба шага `vet` из CI и тесты 050/WireGuard/route под полным
lx-набором — зелёные. Сабмодуль запушен до суперпроекта.

**Дополнительно в rc.5 (после первичного мержа).**

- **OpenVPN / OpenConnect включены** во все сборки — `LX_TAGS` (desktop/CLI),
  `sharedTags` в `build_libbox` (AAR), `BASE_TAGS` в `lx-ci`. В отличие от
  `with_clash_api` эта пара между сборками не расходится. Клиент и сервер
  неразделимы: апстрим держит их за одним build-тегом на пакет, так что
  включение клиента поставляет и серверную часть. Типы на проводе —
  `openvpn-client`, `openvpn-server`, `openconnect`; регистрируются как endpoint
  + DNS transport.
- **gvisor `20250811` → `20260727`** — новый снапшот форк-сабмодуля под пин,
  которого требует `go.mod` после мержа (upstream `d620bbbf2`). Прежний снапшот
  брался 2026-08-04 ровно с версии апстрима на тот момент, разрыв возник с его
  бампом сутки спустя. За год у апстрима ~14 000 строк в 292 файлах; для нас
  значимы `tcp/connect.go` (PMTU-discovery + начальный RTT/RTO: задержка ACK
  внутри стека завышала стартовый таймаут на несколько RTT), `tcp/snd.go`,
  `tcp/rcv.go`, `stack/conntrack.go`, `stack/packet_buffer.go`. **Баг SPEC 048
  апстрим не исправил** — проверено по коду новой версии, guard перенесён
  вместе с тестом, red/green подтверждён.
- **NDK поднят до `r28c`** (= `28.2.13676358`) в наших трёх workflow. Прежнее
  значение `r28` — не «плавающий» тег, а самостоятельный неизменяемый архив от
  05.02.2025 (проверено по `dl.google.com`: `r28`, `r28b`, `r28c` — три разных
  файла, `r28a`/`r28d` не существуют). То есть CI собирал AAR тулчейном на две
  ревизии старше того, что стоит на машине сопровождающего; теперь CI и
  локальная сборка идут на одном NDK. Апстримовый `build.yml` не тронут —
  zero-diff, его пин сверять вручную при мержах.
- **sing-tun** — cherry-pick апстримового `da24aca "Update gvisor to
  20260727.0"`. Понадобился, потому что новый gvisor удалил
  `stack.CapabilityDisconnectOk`, которую использовал `fdbased_darwin`: без
  этого `lx-build` падал. Конфликтов нет, SPEC 040 (self-heal acceptLoop) цел.


#### v1.14.0-lx.20-rc.4

A URL test that reached a half-alive node hung forever and **survived a full
core restart**, piling up one generation of zombie goroutines per Stop → Start
(SPEC 050,
[SPEC.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md)).

Field dump (Android arm64, `1.14.0-lx.17-rc.3`), taken 40 s after a clean
Stop → Start: two `URLTestGroup.testNodes` runs blocked on `batch.Wait()`, aged
**100 and 43 minutes**, each holding 2806 outbounds from a subscription that was
no longer loaded (592 in the live config). Six goroutines on one stack —
`io.(*pipe).write` ← `v2rayxhttp.(*streamConn).Write` ←
`vless/encryption.(*ClientInstance).Handshake` ← `urltest.URLTest` — plus five
OOM snapshots at 396–428 MB. The group had stopped publishing delays ("the ping
is lost"); only a config rebuild cleared it.

Three defects, lethal only in combination:

- **No deadlines on XHTTP conns.** `streamConn`/`splitConn` returned
  `os.ErrInvalid` from every `Set*Deadline`, while a `Write` goes into an
  `io.Pipe` nobody reads until `RoundTrip` (running in a separate goroutine)
  raises the stream. On a node that accepts TCP but never reads the body, that
  write blocks with nothing able to interrupt it.
- **Cancellation never reached the handshake.** `encryption.Handshake` takes a
  bare `net.Conn` (wire format fixed by SPEC 032) and is invoked *after* the
  conn exists, so the dial context governs only the dial. This is why a single
  `URLTestOutbound` hung despite its per-call context carrying a correct
  timeout (SPEC 015 §3.6).
- **`Close()` did not cancel the run.** It stopped the ticker and closed
  `g.close`, which only `loopCheck` reads; the run inside
  `CheckOutbounds` → `testNodes` knew nothing about it.

Note that level 3 cannot be fixed alone: `batch.Wait()` is a plain `wg.Wait()`
(`sing@v0.8.12.../common/batch/batch.go:76`) and ignores context entirely, so
only the deadlines and the dial watcher can wake a blocked task. That
dependency dictated the whole fix order.

- `transport/v2rayxhttp/conn.go` — real deadlines
  (`// lx:begin 050 deadline-support`) plus a dial-context watcher in
  `dialStreamOne` that exits on `created`, so it can never tear down a live
  stream. The pipe is broken from the **read** half on purpose: `io.Pipe` hands
  a writer only `ErrClosedPipe` for an error set via
  `PipeWriter.CloseWithError`, which would lose `os.ErrDeadlineExceeded`.
  `dialStreamUp` deliberately gets no watcher — its upload `RoundTrip` lives as
  long as the connection does.
- `protocol/vless/lx_encryption.go` — `wrapEncryption(ctx, conn)` bounds the
  handshake with the dial deadline, **write side only**. An XHTTP read deadline
  is one-shot (it closes the late-bound download body and clearing cannot
  reopen it), so arming both directions would hand back a conn whose download
  side is already dead whenever the handshake overran the deadline but still
  succeeded. Two call sites in the upstream-owned `outbound.go`.
- `protocol/group/urltest.go` — owned child context; `Close()` cancels it
  **before** the `ticker == nil` early return, since the `PostStart` run has no
  ticker armed and is exactly the one that used to survive. `testCtx` now
  descends from the batch context instead of `g.ctx`.

`NeedAdditionalReadDeadline` stays `true` on both conns: the read deadline here
is one-shot and does not restore the conn for a later read, which is what
`deadline.NewConn` provides — claiming otherwise would be a lie to consumers.

Verification: `lx-test/zombie` drives a real `box.New`/`Start`/`Close` against a
listener that accepts TCP and stays silent — with the fix reverted it reports
"2 test goroutine(s) survived box.Close", with the fix zero. A/B against 33
live XHTTP nodes taken from a working device config (17 `auto`+REALITY, 16
`packet-up`) showed no regression: 22/33 reachable with the fix versus 20/33
without, medians 151 ms and 154 ms.

#### v1.14.0-lx.20-rc.3

Two nil-pointer crashes that took down the whole process, both reported from
the field on 2026-08-03 and both proven by device crash bundles from
`1.14.0-lx.19-rc.3`.

**A network change during tunnel startup crashed the process (SPEC 047,
[SPEC.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md)).**
`CommandServer` gated early RPCs on `instance.Box() != nil`, but `Box` stops
being nil the moment it is *created*: `s.instance = instance` is assigned
before `instance.Start()`, while `NetworkManager`'s `router`/`endpoint`/
`inbound`/`outbound` are only set at `StartStateInitialize`. The gate is
therefore passed for the whole duration of `Box.Start()`, with the fields
still nil.

- `ResetNetwork` landing in that window died on `r.router.ResetNetwork()`
  (SIGSEGV `addr=0x50`). The shooter is the routine auto-`resetNetwork()` on
  a WiFi↔LTE switch: LxBox §087 registers the network monitor *before*
  `startOrReloadService`, so a network change coinciding with tunnel start
  hits the window exactly. Both sides of the race are visible in one bundle —
  goroutine 17 held the start inside a bbolt transaction on `cache.db`.
- Two layers of defence. `daemon/started_service_ready_lx.go` exports
  `Ready()` (status `ServiceStatus_STARTED` — the predicate upstream already
  keeps package-private for `URLTest`/`SelectOutbound`), and the four
  weakly-gated methods in `experimental/libbox/command_server.go` now use it.
  `route/network.go` additionally bails out early when the fields are nil,
  before `connectionManager.CloseAll()` — three other callers (windows power
  event, clashapi, oomkiller) have no gate of their own.
- All four methods were checked; exactly one was provably vulnerable
  (`ResetNetwork`). `NeedWIFIState`/`UpdateWIFIState`/`NeedFindProcess` are
  nil-safe and were brought to the same gate as a single invariant, not as a
  fix. No build tag: a crash fix must hold in every build.
- `route/early_rpc_guard_lx_test.go`, `daemon/started_service_ready_lx_test.go`:
  red/green plus a concurrent `Ready()` read under `-race`.

**A TCP connection to an unreachable node crashed the process (SPEC 048,
[SPEC.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md)).**
A connection that never reached established killed the core instead of
failing with a timeout. In gvisor, `performHandshake`'s failure branch zeroes
`ep.h` and releases `ep.mu` *before* calling `ep.Close()`; the endpoint state
only changes later, inside `closeLocked`. In that window the endpoint is still
`SynSent`/`SynRecv`, so `connecting()` is true.

- A segment arriving there wakes the dispatcher into `handleConnecting`, whose
  gate checks the state but not `h` — so `ep.h.processSegments()` runs on a
  nil handshake and panics with a nil receiver at `connect.go:534`. The two
  conditions used to coincide; they stopped once zeroing `h` moved ahead of
  `Close()`.
- Fix: a nil-guard on `ep.h` at the top of `handleConnecting`, closing all
  five dereferences at once (`processSegments`, `listenEP` in the error
  branch, and both inside `deliverAccepted`, reachable only from here). The
  guard releases the mutex the same way the state gate does — otherwise the
  panic would become a deadlock against the closing side parked on `LockUser`.
- Requires a **third fork submodule**: gvisor is pulled as a plain module.
  `submodules/gvisor` → [Leadaxe/gvisor-lx](https://github.com/Leadaxe/gvisor-lx),
  a **snapshot of the pin without history** — upstream carries 1.45 GB of it
  and every CI job clones this, while the delta is 12 lines of guard plus 45
  of test. Working tree 7.3 MB, `.git` 4.1 MB. Module path is preserved, or
  the `replace` would not apply.
- Reproduced by running, not only by reading the bundle: the test drives an
  endpoint into the exact window (`SynRecv` with `h == nil`) and calls
  `handleConnecting` with no stubbing — the resulting stack matches the device
  bundle line for line. The test lives in the fork next to the guard, so a
  guard lost while rebasing onto a new pin turns the test red instead of going
  silent.
- Trigger in the field: TCP that never reaches established (silent node, RST,
  timeout) while SYN retransmits keep arriving — subscriptions with dead
  nodes, URL tests, reconnects after a network change. Our lazy-mode sing-tun
  widens the window by driving `CreateEndpoint` from the sniffer.

Both bugs are upstream's and both are alive on `upstream/testing` (checked
line by line at `115dbec2c`); the fork only widens the windows. Registry rows
and removal conditions are in
[HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/004-HOTFIXES/FEATURE.md)
(P8, P9). Field verification of both is still pending — neither class is
reproducible on an emulator.

**The Go toolchain version is now pinned in one readable file (SPEC 049,
[SPEC.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.md)).**
`go.version` in the repository root holds `go1.25.12` — tag-shaped like
`golang/go`, so it serves both a `git checkout` in a toolchain clone and
`actions/setup-go` once the `go` prefix is stripped.

- Packagers building the AAR from source (F-Droid,
  [fdroiddata!44731](https://gitlab.com/fdroid/fdroiddata/-/merge_requests/44731))
  had nothing to read: `go.mod` says `1.24.7`, the language floor, and that is
  exactly the toolchain SPEC 044 device-verified as killing every quic-go
  outbound on some vendor Android kernels.
- 15 `setup-go` steps across the five `lx-*` workflows now read the file. Two
  of them — `lx-rebase` and `lx-musl-toolchain-mirror` — were resolving
  `go-version-file: go.mod`, i.e. building on 1.24.7; for the musl mirror that
  also meant a toolchain different from the release job that restores its
  output. `check-latest` is dropped where an exact patch is pinned.
- `go.mod` is untouched, and so are the upstream workflows and
  `setup_go_for_windows7.sh` — the latter pins the same 1.25.12 upstream-side
  and cannot follow a shared pin anyway, its MetaCubeX patches existing only
  for `release-branch.go1.25`.

#### v1.14.0-lx.20-rc.2

**Hijacked DNS exchanges no longer run on the stack packet loop (SPEC 046,
[SPEC.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md)).**
A DNS server with `detour` to an outbound whose selected node is silently
dropped by the network stalled **all** tunnel forwarding — other DNS servers,
ICMP and new connections of every protocol — not just its own queries. Field
incident: CPH2411 / Android 15 / LxBox 2.19.2, forwarding alive 12–60 s after
each reload, then dead in waves of ~4–5 minutes; core logs stayed clean
(incoming `inbound DNS packet from …`, no matching `dns: exchanged`).

- Root: both tun stacks call `Router.HijackDNSPacket` **synchronously** from
  the packet loop (`sing-tun` `ForwardDispatcher` / gvisor dispatch), and
  `Client.ExchangeAsync` — despite the name — blocks the caller inside
  `ConnPool.acquireShared` until the transport dial completes or the DNS
  timeout (10 s) fires. Every *unique* question therefore froze the loop for
  the full timeout; only exact duplicates dedupe via singleflight. Live
  goroutine dump caught `fdbased.dispatchLoop` itself parked in
  `acquireShared`.
- `route/dns.go`: the exchange moves to its own goroutine, gated by
  `dnsHijackSem` (`semaphore.NewWeighted(256)`, new field in `route/router.go`).
  Over the limit the query is dropped with a debug line — UDP clients retry —
  so a hijack storm cannot grow goroutines without bound.
- Fix sits at the shared entry point, so every caller benefits (tun system,
  tun gvisor, wireguard/openvpn/openconnect/tailscale endpoints).
- `route/dns_hijack_async_lx_test.go`: behaviour guards that a hung exchange
  does not block the caller and that over-limit queries drop instead of
  waiting.
- Emulator verification (AVD, gvisor, synthetic dead detour to `192.0.2.1:443`
  plus a stream of unique `.ru` queries): 6 minutes of hammering the dead path
  → ICMP 120/120, DNS over live paths 117/120 (3 misses are netd-side pool,
  never reached the core), core answers in 30–50 ms. The same scenario on the
  previous core kills ICMP and DNS in waves. Device verification on the
  incident config is still pending.

#### v1.14.0-lx.20-rc.1

**Every build job now pins the Go 1.25.x toolchain (SPEC 044,
[SPEC.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md)).**
No code change on top of `lx.19` — this is a build-environment release.
Desktop, musl and lint jobs used to take the toolchain from `go.mod`
(`go 1.24.7`), which is the language floor upstream keeps for parity, not a
toolchain choice: upstream itself pins **1.25.x** in every release job of its
own `build.yml` (1.25.12; `^1.25.3`/`^1.25.4` for darwin/windows). So the fork
was the only party shipping go1.24 binaries — the same toolchain that made
the AAR's quic-go outbounds hang on vendor Android kernels (`lx.19-rc.2`), and
one where `badtls` compiles as a stub because upstream re-gated it on
`go1.25 && badlinkname`.

- `lx-release.yml`, `lx-build.yml`, `lx-ci.yml`: all `go-version-file: go.mod`
  replaced with `go-version: '1.25.x'` (12 jobs total). `go.mod` keeps
  `go 1.24.x` for upstream parity.
- The AAR pin drops from `1.26.x` to the same `1.25.x` — one toolchain line
  across the whole CI, and the line upstream actually ships. The SPEC 044
  defect threshold is ">= 1.25"; both 1.25.5 and 1.26.5 are device-verified.
- The Windows 7 job is untouched: it builds its own MetaCubeX-patched
  toolchain from `release-branch.go1.25`.
- Desktop binaries therefore gain active `badtls` for the first time.

#### v1.14.0-lx.19

Promotion of the `rc.1`–`rc.3` line with no code changes on top of `rc.3`;
the only commits between `rc.3` and this tag are the release-notes pipeline
rework (`3987cb949`: release body now comes from `docs-lx/releases/v<version>.md`
in the LxBox bilingual format, with the changelog section as pre-release
fallback) and the notes documents themselves. What the line ships:

- **WG/AWG self-heal v2** (SPEC 041 v2, rc.1): early rebind at ~15 s for
  provably dead sessions inside the handshake retry cycle, plus the
  `CommandServer.RebindStaleEndpoints()` wake nudge for consumers — the
  post-wake ERR window collapses from ~90 s to one handshake RTT.
- **Android AAR Go toolchain pin** (SPEC 044, rc.2): AAR jobs pin
  `go-version: '1.26.x'` — a Go 1.24 libbox kills every quic-go outbound
  (hysteria2/tuic/masque-h3) on some vendor Android kernels. Plus static
  libbox exports `SetQuicGSODisabled`/`SetQuicECNDisabled` for field
  diagnostics (LxBox Debug API `/action/quic-knobs`).
- **Trojan/VLESS `tls.enabled: false` nil-dialer crash fix** (SPEC 045,
  rc.3): upstream regression from the ECH-retry commit; the TLS dialer is
  now built only when a TLS config actually exists.

Upstream note: `upstream/testing` tags `v1.14.0-beta.3`/`v1.14.0-beta.4`
(2026-07-29/31) predate our 2026-08-01 merge and their content is already in;
the tags are not ancestors only because upstream force-pushed the branch
afterwards. Subject-level comparison at tag time shows zero genuinely new
commits, so the base stays **v1.14.0-beta.2** (the newest upstream tag in our
ancestry).

#### v1.14.0-lx.19-rc.3

**Trojan/VLESS node with `"tls": {"enabled": false}` crashed the whole core
process with a nil-pointer panic on the first dial, including URL tests
(SPEC 045,
[SPEC.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.md)).**
Field report (4pda, crash bundle from device): a plain-trojan node from a
public subscription (`tls.enabled: false` — a legal config that passes
`check`) took down the VPN the moment a URL test reached it. Upstream
regression from the ECH-retry commit (`1f0308054`): the TLS dialer is built
whenever a `tls` block is present, but the config constructor returns a nil
config for `enabled: false` by contract — so the dialer wraps nil and
SIGSEGVs in `ClientHandshake`. The panic fires only when the TCP connect
succeeds, so such a node can sit dormant in a subscription for months (DPI
drops its TCP) and fire the first time the path becomes passable. Still
unfixed in upstream `testing` at the time of this release.

- `protocol/trojan` and `protocol/vless` now create the TLS dialer only when
  the TLS config was actually built (same guard upstream itself uses in
  vmess); disabled TLS means a plain-TCP dial, as before the regression.
- Red/green regression tests in both packages; registered in the HOTFIXES
  ledger with a removal condition (drop when upstream adds the nil guard).

#### v1.14.0-lx.19-rc.2

**Android AAR: quic-go outbounds (hysteria2 / tuic / masque-h3) dead on
vendor kernels when the AAR is built with Go 1.24 (SPEC 044,
[SPEC.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md)).**
Field report (4pda): hysteria2 nodes never connect in LxBox while the same
server works in other clients on the same phone and provider. Root cause is
the AAR build toolchain, not fork code: a libbox built with Go 1.24.x (what
`go-version-file: go.mod` gave CI) makes every quic-go dial inside the VPN
process hang to `context deadline exceeded` on some vendor Android kernels
(device-verified on OnePlus Nord CE 2 / MTK / Android 15), while TCP
protocols and wireguard-go UDP keep working and generic-kernel emulators
never reproduce. The same source built with Go 1.25.x works on the same
device. GSO/ECN offload paths were explicitly ruled out on-device via the
new knobs below.

- All three AAR jobs (`lx-release.yml`, `lx-build.yml`, `lx-ci.yml`) now pin
  `go-version: '1.26.x'` explicitly (defect threshold is >= 1.25; both 1.25.5
  and 1.26.5 device-verified); `go.mod` stays at upstream's `go 1.24.x`.
- New static libbox exports `SetQuicGSODisabled(bool)` /
  `SetQuicECNDisabled(bool)` (`quic_env_knobs_lx.go`) — runtime toggles of
  quic-go's own env escape hatches, applied on the next reconnect. Consumed
  by the LxBox Debug API (`POST /action/quic-knobs`, LxBox §341) for field
  diagnostics of offload-class failures.

#### v1.14.0-lx.19-rc.1

**WG/AWG self-heal v2: the post-wake ERR window shrinks from ~90 s to
seconds (SPEC 041 v2,
[SPEC.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)).**
The v1 give-up rebind (lx.17-rc.4) proved itself in the field — sockets do get
recreated — but the cure only arrives ~90 s after the first traffic demand,
while users measure ping within the first half-minute after waking the device
and read every node as dead. Two new triggers of the same rebind, sharing one
debounce window:

- **Early rebind.** Inside the existing handshake retry cycle: once ≥3
  initiations went unanswered *and* the session is provably dead (no live
  keypair, or the last handshake is older than 180 s), the socket is rebound
  at ~15 s instead of ~90 s. A live session with transient packet loss keeps
  byte-for-byte upstream behaviour.
- **Wake nudge.** New libbox method `CommandServer.RebindStaleEndpoints()`
  (a mirror of `ResetNetwork`): the consumer calls it when the device wakes
  (LxBox: `USER_PRESENT`), and every WG/AWG endpoint with a provably dead
  session rebinds and re-initiates immediately — no traffic demand needed,
  the ERR window collapses to one handshake RTT. Healthy, sleeping
  (idle-suspended) and stopped endpoints are strict no-ops; the call never
  blocks the gomobile thread.

No config surface is added; a pinned `listen_port` is still preserved. The
mechanism lives in the `wireguard-go` fork submodule
(`device/lx_giveup_rebind.go`). Verified synthetically (red/green stands,
races under `-race`, adversarial uphold 6/6); the field run of the nudge
waits for the LxBox `USER_PRESENT` receiver.

Upstream note: `upstream/testing` was force-pushed again after our 2026-08-01
merge; the subject-level comparison shows zero genuinely new commits,
so this rc carries no upstream delta.

#### v1.14.0-lx.18

Adds the VLESS `encryption` layer on top of `lx.17`, which stays as described
below.

**VLESS nodes using `encryption: mlkem768x25519plus…` now connect (SPEC 032,
feature
[VLESS_ENCRYPTION](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/012-VLESS_ENCRYPTION/FEATURE.md)).**
This is a post-quantum handshake that lives inside VLESS, beneath the transport
and independent of TLS — not to be confused with REALITY's key exchange. The
field did not exist in our schema at all, so such configs were rejected by the
decoder and the nodes were simply unreachable. Where the layer is absent or set
to `none`, behaviour is unchanged.

The failure mode gave nothing away: the transport came up normally — a
WebSocket upgrade completed with `101`, a gRPC server answered its SETTINGS
frame — and then the peer tore the connection down with not one line in the
core log. What settled it was reading the *other* client's stored
configuration, where the same servers appear twice: once plain, once carrying
`mlkem768x25519plus.native.0rtt` with an ML-KEM-768 key. The dead ones here
were exactly the latter.

Rather than implementing the handshake from scratch, the client half is ported
from the sing-box fork at `starifly/sing-box`, which carries the same GPL-3.0
license and the same upstream base as this tree. Provenance is recorded in the
file headers. The server half (`decryption`) is deliberately not included —
this fork is client-focused. No new external dependencies.

Verified on device against the subscription that prompted it: nodes that had
all been dead came back at **6/8 over WebSocket and 4/4 over gRPC**, with no
other transport group moving — so the gain is attributable to the layer itself
rather than to anything incidental. The nodes still not answering in those
groups are placeholders in the subscription rather than servers: three entries
address `0.0.0.0` and serve as section headings in the node list, and two carry
a truncated 43-character key where a working node carries 1579. Against the
subscription's real nodes the layer works everywhere it applies.

Note for client authors: supporting this end to end takes both halves. The
field arrives inside a subscription as `settings.vnext[0].users[0].encryption`
but belongs on the sing-box outbound as a flat `encryption` field beside
`uuid`; a config builder that drops it leaves the core with nothing to act on.

#### v1.14.0-lx.17

First stable tag of the `lx.17` line — a promotion of `rc.1`–`rc.5` plus the
XHTTP fixes below, which never shipped in an rc. The rc sections stay as
written; this entry describes what is new on top of `rc.5`.

The headline is XHTTP `mode: auto` on REALITY servers — the shape most
subscriptions ship, and until now the one that did not work.

**XHTTP `stream-one` no longer sends a path the server refuses to route (SPEC
043, feature
[XHTTP](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/002-XHTTP/FEATURE.md)).**
An XHTTP server normalizes its own path to end in `/` whenever the session id or
sequence number is carried in the path — which is the default — and then serves
only requests whose path starts with that prefix. Our `stream-one` trimmed the
trailing slash, so a node configured as `/api/v1/feed` was dialed at exactly
that, while the server was matching against `/api/v1/feed/`. No prefix match, a
`404`, and the dial hung until the URL-test timeout with nothing logged: no
error, no status, just silence. Every XHTTP node in a subscription looked dead.

`packet-up` was unaffected throughout, because its path continues into
`/<sessionId>` and therefore does carry the slash — which is what made the bug
look like broken mode resolution. It never was: `auto` resolves to `stream-one`
under REALITY exactly as Xray and other sing-box forks do, and that resolution
was correct all along. It simply led into the one broken branch.

The trim dates back to SPEC 011, where dropping the session id out of the
`stream-one` path also dropped the slash. Only the session id belongs gone — an
empty session id is precisely how the server selects the bidirectional branch —
whereas the slash is part of the normalized path. Both properties now hold at
once. Paths whose session id lives in a header, query or cookie are untouched
and still reach the wire exactly as configured, trailing slash included.

Confirmed on the wire against a prefix-checking HTTP/2 server: `REJECT 404:
"/api/v1/feed" lacks prefix "/api/v1/feed/"` before, `ACCEPT: "/api/v1/feed/"`
after — then verified on device against the live subscription that reported the
problem. Two unit tests had been asserting the broken shape and were corrected.

**Streamed-body XHTTP requests carry `Content-Type: application/grpc` (SPEC
042).** Xray sets this header on every request that carries a body — `stream-one`
and `stream-up` — and we never did. The `no_grpc_header` option, previously
accepted as a documented no-op, now genuinely suppresses it, matching Xray's
`NoGRPCHeader`. This restores parity with the Xray wire contract; on its own it
did not resolve the dead-nodes report above, and is shipped as a correctness fix
rather than as that cure.

**Also in this line, from `rc.1`–`rc.5`** (each described in its own section
below): `GetRunningConfig` no longer crashes the core on android/arm64 and
returns the config the running box was actually built from (SPEC 037/038);
report archives are pruned instead of growing without bound — 427 MB had
accumulated on one device (SPEC 039); `Endpoint.Close()` reports tun-device
close failures again; WG/AWG endpoints heal themselves after device sleep
instead of sitting in ERR until a manual reconnect (SPEC 041); system-stack TCP
survives having its listener closed underneath the core (SPEC 040); and roughly
245 upstream commits were merged across the line.

#### v1.14.0-lx.17-rc.5

Upstream sync on top of `rc.4`, which stays as described below. No `lx` changes
of our own — the fork's delta is untouched.

Five upstream fixes were picked up (`SagerNet/sing-box` `testing`, up to
`d2438c2`): a DNS race where a completed rule was blocked by an earlier armed
one, a routing loop to the exact TUN address on darwin, TLS fragment ACK waiting
on Windows without TCP estats, system-device DNS configuration for WireGuard
interfaces, and a naiveproxy bump to `v150.0.7871.63-1`.

The apparent gap was much larger — 215 commits — but `upstream/testing` is
force-pushed, so already-merged work reappears under fresh hashes. Comparing by
commit subject rather than hash showed only six genuinely new commits, five of
which cherry-picked cleanly. The sixth, an `Update sing-tun` bump, was
deliberately **skipped**: it points at a revision older than the one our
`sing-tun` fork is based on, so taking it would have rolled the TCP self-heal
work backwards.

#### v1.14.0-lx.17-rc.4

Adds two fixes on top of `rc.3`, which stays as described below.

**WG/AWG endpoints heal themselves after device sleep instead of staying in ERR
until a manual reconnect (SPEC 041, feature
[HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/004-HOTFIXES/FEATURE.md)).**
While the phone sleeps, the per-flow state of the tunnel's UDP 5-tuple dies on
the path (the NAT mapping expires and/or a DPI flow entry goes stale). Upstream
wireguard-go then retries handshakes into that same dead socket forever — same
source port, same dead 5-tuple — which is exactly what the field dumps showed:
receive workers alive for half an hour, socket never reopened, zero replies.
Reconnecting "fixed" it purely by opening a new socket with a fresh ephemeral
port. The device now does that by itself: when a peer's handshake retry cycle
exhausts (~90 s of unanswered initiations — the existing give-up event, which
only fires under traffic demand), the bind is reopened once with a fresh
ephemeral port and a new handshake is kicked immediately. For masquerade
profiles the `i1` decoy rides out with the first initiation of the new 5-tuple,
re-opening the flow on the DPI. Debounced to one rebind per give-up cycle; an
explicitly pinned `listen_port` is preserved (self-heal via port change is then
unavailable, by design); both bind paths (plain and `detour`) heal through the
same mechanism. Zero cost while healthy, asleep or closed: no timers, no
goroutines, no traffic — on a down device the rebind degrades to a no-op, so it
never fights idle-suspend (SPEC 020).

**System-stack TCP no longer dies forever when its listener is killed out from
under the core (SPEC 040, feature
[HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/004-HOTFIXES/FEATURE.md)).**
With `stack: "system"` every new TCP connection from the TUN is NAT-rewritten
onto a local forwarder listener. Its accept loop treated *any* `Accept` error as
terminal and silently returned — so when something else in the shared Android
process closed the listener's fd (a stray close on a reused descriptor number —
the LxBox §047 "browser dead, QUIC alive" failure), the stack kept running and
kept rewriting every new SYN onto a dead port. The OS answered each one with an
instant RST: every app got `ECONNREFUSED` in ~16 ms until the VPN was restarted,
while UDP, QUIC and DNS worked fine. Reproduced on device: ~1 in 8–36 fast VPN
restarts, worse on a "dirty" process — which is why it had floated uncaught for
months.

sing-tun is now a fork submodule (`submodules/sing-tun`, pinned at the exact
upstream revision from go.mod) with a single-file patch: an unexpected `Accept`
error is logged with the errno (which names the killer path), the listener is
recreated on the same address, the forwarder port is republished atomically, and
the loop keeps serving. A deliberate `System.Close()` stays silent as before.
If the rebind itself fails, the loop logs an error and gives up — no worse than
upstream. A recovery counter is kept as telemetry: if it ever ticks, the
fd-closing trigger on the client side is still alive.

#### v1.14.0-lx.17-rc.3

One-line fix on top of `rc.2`, which stays as described below.

**`Endpoint.Close()` reports tun-device close failures again.** Our teardown
support (SPEC 020) wrapped the final `tunDevice.Close()` in a nil check — the
device may already be gone when a torn-down endpoint is closed — but discarded
its error and returned `nil`, where upstream returns it. A device that failed to
close therefore looked like a clean shutdown in the logs. The nil guard stays;
only the error is propagated now, matching upstream. The endpoint manager already
wraps and logs this error, so the sole visible change is that a real failure is
no longer silent.

#### v1.14.0-lx.17-rc.2

Adds one fix on top of `rc.1`, which stays as described below.

**Report archives grew without bound — 427 MB of them on one device (SPEC 039,
feature
[HOTFIXES](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/004-HOTFIXES/FEATURE.md)).**
Every OOM and crash report goes into a fresh directory under `files/oom_reports`
/ `files/crash_reports`, and nothing ever deleted the old ones — upstream leaves
that to the client, which only cleans up what it has exported. A single report
is heavy (two pprof profiles plus a config copy, ~750 KB), so a recurring fault
quietly eats the disk. Found on device: **575 directories / 427 MB accumulated
over 19 days**, peaking at 94 reports in one day, none of them ever removed.

The archive is now trimmed before each new report is written, on both the OOM
and the crash path:

- **32 directories** and **64 MB**, whichever bites first. The count limit is
  what usually holds (32 × ~750 KB ≈ 24 MB); the byte budget covers a handful of
  unusually fat reports.
- Trimming targets `cap-1`, so the archive holds exactly the cap once the
  incoming report lands, rather than overshooting by one every time.
- Oldest go first, ordered by **modification time, not by name** — collision
  suffixes (`-1`…`-1000`) break lexicographic order, since `…-05-2` sorts after
  `…-05-10`, and a name sort would delete the wrong reports.
- Best-effort by design: this runs while the process is already dying, so any
  failure is skipped rather than propagated. Losing one report beats losing the
  report that mattered. Loose files sharing the directory are neither deleted nor
  counted against the budget.

Report format, naming and export are unchanged — only deletion of old reports is
new. Note this does **not** reclaim what has already piled up: rotation runs when
the next report is written, so an archive that grew before this build shrinks on
the next OOM or crash, not at upgrade time.

**240 upstream commits merged** — drift accumulated since the `beta.2` base and
is now closed (upstream has not tagged a release past `beta.2` yet, so the
reported base stays `v1.14.0-beta.2`). Notable for this fork: URLTest now *requires* a history
storage in the context instead of silently creating one, DNS gained
namespace/parallel `evaluate` support and client-subnet-aware caching,
`rule_set` matching semantics were simplified, JSON schema generation landed, and
a TUN dispatcher deadlock plus a local-DNS block on cancelled queries were fixed.
New upstream protocols (snell, usbip, openvpn, openconnect) are present in the
tree but stay out of the AAR tag set, as before.

Most of the 56 merge conflicts were textual, not semantic: our branch already
carried the upstream code from earlier merges, and upstream force-pushes
`testing`, so the same commits reappeared under new hashes against a stale
merge base. Two were real and are fixed here — a dropped `time` import that
broke the whole tree, and a duplicated DNS log function that upstream added
independently of ours. Fork-specific behaviour was re-verified against the merge
rather than assumed: idle-suspend still iterates endpoints, the detour tail still
reaches the client, WireGuard addresses still come from the cache rather than a
possibly-torn-down device, and the AAR tag set is unchanged.

One config-schema addition rides along: the `servers` field of a `group` DNS
server is now declared as a DNS-server reference, so upstream's new JSON schema
cross-links it instead of emitting a plain string list.

#### v1.14.0-lx.17-rc.1

Single fix, and it is a hard one: on Android, calling `GetRunningConfig`
killed the core outright. Cut as a release candidate because the fix changes
the libbox API and wants a device check from the client before promotion.

**`GetRunningConfig` crashed the core on android/arm64 (SPEC 038, feature
[OBSERVABILITY](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/006-OBSERVABILITY/FEATURE.md)).**
Every call ended in `fatal error: bulkBarrierPreWrite: unaligned arguments`
— a runtime `throw`, not a recoverable panic, so the process died and the
tunnel dropped. The RPC shipped in `rc.3` and in stable `v1.14.0-lx.16`,
which means the feature was unusable on Android in both.

The cause is the **return type**, not the RPC logic. `GetRunningConfig` was
the only exported `CommandClient` method returning a bare `(string, error)`:

- gomobile encodes a Go string as the C struct `nstring{void *chars; jsize
  len}` — a value **carrying a pointer**.
- cgo builds the callback's combined argument/result frame and marks it
  `__attribute__((__packed__))`, which drops the struct's alignment
  requirement to 1, so the C local lands 4-byte aligned on arm64.
- The generated Go wrapper assigns that pointer-bearing result slot, which
  compiles to a GC write barrier — and the barrier requires 8-byte
  alignment. 4 ≠ 8, so the runtime throws.

Every other method returns a refnum, an iterator or a scalar, none of which
puts a pointer in the frame — hence no barrier and no crash. Strings in
*struct fields* (`Rule.Type`, `PoolSlot.Tag`) are equally safe: those cross
as objects with getters.

**API change (breaking for clients):**

```go
// before — killed the process on Android
func (c *CommandClient) GetRunningConfig() (string, error)

// now
func (c *CommandClient) GetRunningConfig() (*RunningConfig, error)
func (c *RunningConfig) Content() string
```

Callers read the document via `.Content()`. The wire protocol, the proto
definition and the whole `daemon/` side are unchanged — the defect lived
purely in the libbox binding.

Note for anyone hitting this elsewhere: returning `[]byte` does **not** fix
it. That binds to `nbyteslice{void *ptr; jsize len}` — the same
pointer-in-a-packed-frame shape, the same crash. Only returning an object
removes the pointer from the frame. A reflection test now guards the entire
`CommandClient` surface against both return shapes, since any future method
with one would reintroduce the same kill.

Upstream `testing` had no new commits at cut time.

#### v1.14.0-lx.16

First stable tag of the `lx.16` line — a promotion of `rc.1`–`rc.3` with no
code changes on top of `rc.3`. Upstream is now on the **v1.14.0 beta** line
(`v1.14.0-beta.2` merged), so the fork resumes cutting non-prerelease tags.
Two features land here.

**DNS server type `group`: DNS resolution no longer dies with one failed
server (SPEC 033/034/035, feature
[DNS_GROUP](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/013-DNS_GROUP/FEATURE.md)).**
Previously `dns.final` was a *default*, not a fallback, and a rule routing to
a server returned its transport directly — any network error, timeout or
SERVFAIL failed the query outright even with healthy servers in the config.
A `group` puts several servers behind one tag with a selection strategy:

```json
{ "type": "group", "tag": "public",
  "servers": ["google", "cloudflare", "quad9"],
  "mode": "stable", "error_ttl": "2m", "win_ttl": "5m" }
```

Servers carry no states; two expiring record tables drive everything: an
**error** record (`error_ttl`, default 2m — written by any failed exchange,
erases the server's live wins) and a **win** record (`win_ttl`, default 5m —
only the first success of a fan-out; any success erases the server's live
errors). *Clean* = zero live errors; a network change amnesties both tables.

- `mode: stable` (default) — stickiness before randomness: stay on the
  current server while it is clean, re-elect a random clean one only when it
  is not. Server order is NOT meaningful; there is no return-to-primary.
- `mode: fastest` — the clean server with the most live wins; when nobody
  has one, the query becomes an election fan-out to all clean members
  (single-flight — a burst never multiplies fans). Re-election rhythm is
  `win_ttl` expiry. No timers, no synthetic probes.
- `mode: parallel` — every query fans to all clean members (N× traffic by
  design; no wins recorded).
- Unified flow: the single target gets HALF the remaining request budget —
  the rescue fan is guaranteed the rest, so a blackholed server can no
  longer eat the whole deadline. With **no clean member** every mode makes
  exactly one attempt via the least dirty server and never fans (anti-storm
  on a dead network).
- A group is a first-class server: accepted in `final`, in rules and inside
  other groups (cycles are rejected at load, not at runtime). `fakeip` and
  `hosts` members are rejected — local sources cannot fail over.
- Observability: the DNS query stream attributes each answer to the member
  that actually produced it, events carry `fanned` and `survival` flags on
  top of the probe trace, and `GetDNSGroups` returns the live records per
  member (clean, live errors + age, live wins, current, last rtt).
- The implementation survived a 24-agent adversarial review; all six
  confirmed defects (nil fan result, leaky Reset amnesty, election-window
  target trashing, and more) are fixed with regression tests.

Note for anyone who ran the **rc.1** pre-release: the rc.1 config contract
(`mode: failover|race`, `interval`, `down_time`) was replaced during the rc
line and such configs **fail to load** with an explicit error. The group was
redesigned around the TTL record model before any consumer shipped, so no
compatibility bridge is kept. Stable users are unaffected — `group` is new
in this tag.

**New RPC `GetRunningConfig`: the core now answers "what is actually
running" (SPEC 037, feature
[OBSERVABILITY](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/006-OBSERVABILITY/FEATURE.md)).**
Until now the core kept no config after start — `GetOutbounds` returns only
tag/type/delay, so after a profile edit without restart the client had no
source of truth for node details. The new unary RPC returns the canonical
JSON of the options the running box was actually built from: a **post-override
snapshot** (including what the service layer injected at start), captured
**once at service start**, so serving the RPC is a plain string handoff with
zero per-request work. Per-node JSON is derived client-side by extracting the
tag from this document. The document is a **re-marshal**, not the original
bytes (field order, omitempty, `[] → null`) — compare it with the stored
profile semantically, not as a textual diff. Behind `with_lx_command`; a
tag-less build answers `Unimplemented`, not-started → `FailedPrecondition`,
started without a snapshot → `Unavailable`.

Also in this line: the `lx_idle_teardown` explicit-`"0"` kill switch is now
distinguishable from an absent key (SPEC 020), docs were reconciled with the
code (AWG2 masquerade `id`/`ib`/`sip`, XHTTP GET fallback, DNS stream rcode
semantics), and upstream **v1.14.0-beta.2** is merged — upstream left alpha
(platform options restored, TLS/acme fixes, JSON schema, client-subnet DNS
cache, rule-level race/speculative evaluate actions).

#### v1.14.0-lx.16-rc.3

**New RPC `GetRunningConfig`: the core now answers "what is actually
running" (SPEC 037, feature
[OBSERVABILITY](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/006-OBSERVABILITY/FEATURE.md)).**
Until now the core kept no config after start — `GetOutbounds` returns only
tag/type/delay, so after a profile edit without restart the client had no
source of truth for node details. The new unary RPC returns the canonical
JSON of the options the running box was actually built from:

- **Post-override snapshot** — includes what the service layer injected at
  start (tun `auto_redirect`/package lists, the OOM-killer service), i.e.
  exactly what went into the box, not the profile text the client sent.
- Captured **once at service start** (same encoder as config formatting);
  serving the RPC is a plain string handoff — zero per-request work, zero
  cost when never called.
- **Per-node JSON is derived client-side** by extracting the tag from this
  document — "View details" / "Copy JSON" need no per-tag RPC.
- The document is a **re-marshal**, not the original bytes (field order,
  omitempty, `[] → null`): compare with the stored profile semantically,
  not as a textual diff.
- Behind `with_lx_command` as usual; a tag-less build captures nothing and
  answers `Unimplemented`. Not-started → `FailedPrecondition`; started but
  no snapshot (the attached-service path) → `Unavailable`.

No other changes vs rc.2; upstream `testing` had no new commits at cut time.

#### v1.14.0-lx.16-rc.2

**⚠️ BREAKING (vs rc.1 only): the DNS group config contract is replaced.**
`mode: failover|race` and the `interval`/`down_time` fields from rc.1 are
GONE and such configs now **fail to load** with an explicit error. The group
was redesigned around a TTL record model before any consumer shipped — no
compatibility bridge is kept.

**DNS group v2 — TTL record model (SPEC 033/035, feature
[DNS_GROUP](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/013-DNS_GROUP/FEATURE.md)).**
Servers carry no states; two expiring record tables drive everything: an
**error** record (`error_ttl`, default 2m — written by any failed exchange,
erases the server's live wins) and a **win** record (`win_ttl`, default 5m —
only the first success of a fan-out; any success erases the server's live
errors). *Clean* = zero live errors; a network change amnesties both tables.

```json
{ "type": "group", "tag": "public",
  "servers": ["google", "cloudflare", "quad9"],
  "mode": "stable", "error_ttl": "2m", "win_ttl": "5m" }
```

- `mode: stable` (default) — stickiness before randomness: stay on the
  current server while it is clean, re-elect a random clean one only when it
  is not. Server order is NOT meaningful; there is no return-to-primary.
- `mode: fastest` — the clean server with the most live wins; when nobody
  has one, the query becomes an election fan-out to all clean members
  (single-flight — a burst never multiplies fans). Re-election rhythm is
  `win_ttl` expiry. No timers, no synthetic probes.
- `mode: parallel` — every query fans to all clean members (N× traffic by
  design; no wins recorded).
- Unified flow: the single target gets HALF the remaining request budget —
  the rescue fan is guaranteed the rest, so a blackholed server can no
  longer eat the whole deadline. With **no clean member** every mode makes
  exactly one attempt via the least dirty server and never fans (anti-storm
  on a dead network).
- Observability: events now carry `fanned` and `survival` flags on top of
  the probe trace; `GetDNSGroups` returns the live records per member
  (clean, live errors + age, live wins, current, last rtt). The rc.1 trace
  field `racer` and the v2 state fields (winner/ranking/…) are replaced —
  they never shipped to a consumer.
- The implementation survived a 24-agent adversarial review; all six
  confirmed defects (nil fan result, leaky Reset amnesty, election-window
  target trashing, and more) are fixed with regression tests.

Also in this build: the `lx_idle_teardown` explicit-`"0"` kill switch is now
distinguishable from an absent key (SPEC 020), docs were reconciled with the
code (AWG2 masquerade `id`/`ib`/`sip`, XHTTP GET fallback, DNS stream rcode
semantics), and upstream **v1.14.0-beta.2** is merged — upstream left alpha
(platform options restored, TLS/acme fixes, JSON schema, client-subnet DNS
cache, rule-level race/speculative evaluate actions).

#### v1.14.0-lx.16-rc.1

**New DNS server type `group`: DNS resolution no longer dies with one failed
server (SPEC 033/034/035, feature
[DNS_GROUP](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/FEATURES/013-DNS_GROUP/FEATURE.md)).**
Previously `dns.final` was a *default*, not a fallback, and a rule routing to
a server returned its transport directly — any network error, timeout or
SERVFAIL failed the query outright even with healthy servers in the config.
A `group` puts several servers behind one tag with a selection strategy:

```json
{ "type": "group", "tag": "public",
  "servers": ["google", "cloudflare"],
  "mode": "failover", "down_time": "30s" }
```

- `mode: failover` (default) walks `servers` in order; a transport error,
  timeout or SERVFAIL marks the member down for `down_time` (subsequent
  queries skip it), NXDOMAIN and empty answers are valid responses. With
  every member down, each query makes exactly one attempt via the member
  whose failure is the oldest.
- `mode: race` picks the fastest member by racing a **real** query: the
  first query after the previous race aged past `interval` (default 3m)
  fans out to all live members, the first success answers the query and
  becomes the pinned winner; arrival order forms the fallback ranking.
  No timers, no synthetic probe traffic — idle costs nothing (ENERGY
  invariant), and only the winner's answer is cached.
- A group is a first-class server: accepted in `final`, in rules and inside
  other groups (cycles are rejected at load, not at runtime). `fakeip` and
  `hosts` members are rejected — local sources cannot fail over.
- The DNS query stream (`SubscribeDNSQueries`) now attributes each answer to
  the member that actually produced it; cache hits and total-failure events
  keep the group tag. The protocol schema is unchanged — existing clients
  are compatible as-is.

This build also merges upstream `testing` (31 commits), including rule-level
`race`/`speculative` evaluate actions, client-subnet-aware DNS cache, a TCP
DNS retry fix, search-domain expansion fix, JSON schema support and the
openconnect/openvpn DNS server types. Upstream's `race` orchestrates queries
*within one resolution* and holds no state between queries; the lx `group` is
a composite *server* with health memory (`down_time`, pinned winner) — the
mechanisms live on different layers and compose.

#### v1.14.0-lx.15

**XHTTP no longer breaks behind a reverse proxy when the session id is carried
off-path (SPEC 002).** A VLESS + XHTTP config routed through nginx/CDN with
`mode: packet-up`, a trailing-slash `path` (e.g. `/upload/`) and the session id
placed in a header (`session_placement: header`) failed to connect with
`unexpected download status: 301 Moved Permanently`, while the same config
worked in v2rayNG. The client was unconditionally stripping the path's trailing
slash for every mode. That is only needed for stream-one's bare path; when the
session id is not placed in the path, the base path reaches the wire verbatim,
so `/upload/` became `/upload` — and an nginx `location /upload/ {}` answers a
301 redirect to the bare path, which the download request (a raw HTTP/2
round-trip that does not follow redirects) surfaces as a dial error. Default
configs (session id in the path) were unaffected. The fix keeps the configured
path as-is and trims the trailing slash only on stream-one's bare-path request,
so reverse-proxy routing matches for every other mode. Covered by a new
url_test case; details in
[SPEC 002 §9](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/002-XHTTP_CLIENT_TRANSPORT/SPEC.md).

This build also merges upstream `testing` (13 commits: async DNS refactor, a
WireGuard detour fix that converges with our SPEC 029, the OpenConnect
auth-challenge rework, and assorted fixes). The lx observability, detour and
urltest layers were reconciled on top and verified against their test suites.

#### v1.14.0-lx.14

**Stopping the tunnel no longer hangs 10+ seconds with many WireGuard endpoints
(SPEC 030).** On Android, stopping an instance with ~30 WG/AmneziaWG endpoints —
especially just after a health-check ping woke them from idle-suspend — could
hang for ten seconds or more. The cause was an ordering interaction:
`box.Close()` tore endpoints down while the idle/urltest tick was still issuing
wakes, so each endpoint's close blocked waiting for an in-flight ping-wake to
finish a full device rebuild and handshake (up to several seconds each), and
those waits added up serially across every endpoint. The fix quiesces the tick
and closes every WireGuard UDP socket up front (so the per-endpoint teardown no
longer blocks on a socket read), makes an in-flight wake abort the moment its
endpoint starts closing, and closes endpoints concurrently instead of one at a
time. No teardown step is skipped — sessions are still closed cleanly, keys
zeroed, sockets and the userspace netstack released — only the pointless waiting
is removed, so there is no risk of the crash a hard "drop everything" would
cause. Stop now completes in a fraction of a second. Covered by unit tests for
the close-abort gate (red without the fix, green with it) and a smoke stand that
times the concurrent close of many live endpoints; the SPEC 020 idle-suspend and
SPEC 028/029 detour stands still pass.

#### v1.14.0-lx.13

**Fixed a WireGuard/AmneziaWG endpoint dying permanently when its `detour`
provider is declared later in the config (SPEC 029).** An endpoint with
`detour: X` resolved that detour eagerly inside its own constructor — a
UDP-egress-anchor type-assertion (SPEC 020) walks the dialer's `Upstream()`
chain, and the detour dialer's `Upstream()` resolves the detour on the spot.
Endpoints are constructed in config-array order and only registered at the end
of their own construction, so an endpoint whose detour pointed at a provider
declared *after* it resolved that provider before it existed, and the dialer
cached "outbound detour not found" forever — the tunnel then never sent a single
packet (repeating `connect to server: outbound detour not found: X` in the log).
Reordering the config so the provider came first masked it by luck. The core
already starts nodes in dependency order (a node isn't started until every tag
in its `detour` chain has started), but the resolution was leaking out of that
barrier into the construction phase. The fix stops resolving the detour at
construction (the egress-anchor probe is skipped when a detour is set — it never
applies through a detour anyway) and instead resolves it in `Start`, after the
dependency topo-sort has brought the provider up. Config array order no longer
matters; a genuinely missing detour now fails loudly at startup instead of being
silently cached. Covered by an end-to-end stand that declares the consumer
before the provider and asserts traffic flows (red without the fix, green with
it); the SPEC 020 idle-suspend and SPEC 028 nested-tunnel stands still pass.

**Nested tunnels through `detour` now work — stop forcing DF on the outer UDP
socket (SPEC 028).** A `wireguard`/AmneziaWG endpoint or a `masque` outbound
opens its real (bottom-of-chain) UDP socket through `common/dialer`, which by
default disables IP fragmentation (`IP_MTU_DISCOVER=IP_PMTUDISC_DO` on
Linux/Android, `IP_DONTFRAG` on macOS). For a nested tunnel the outer datagram
is routinely oversize — encapsulation adds WireGuard's ~32 bytes plus AWG's
per-packet `s4` junk on top of an already full-size inner packet — so with DF
forced the OS silently drops it (`sendmsg: message too long`) instead of
fragmenting, and the inner tunnel never comes up or comes up and cannot carry
data. This is why `masque`/`wireguard`/AWG chained through `detour` failed on
device while direct nodes over the same detour worked. The endpoint and the
MASQUE outbound now default to `UDPFragmentDefault=true` (the same opt-out
direct/hysteria2/tuic already use), so the OS fragments an oversize outer
datagram and the far end reassembles it. An explicit `"udp_fragment": false` on
the node restores DF; other protocols and listener inbounds are unchanged.
Covered by a socket-flag unit test (both bind paths, both directions of the
explicit override) and an end-to-end AmneziaWG-over-AmneziaWG-through-detour
stand exercising both the fits and the IP-fragmenting (same-MTU) regime with
TCP/UDP ping-pong and large-data in both directions.

#### v1.14.0-lx.11

**Removed the AmneziaWG-over-WireGuard guard (SPEC 007).** The guard refused to
start an AmneziaWG endpoint whose `detour` chain reached a WireGuard-based
endpoint, because that combination used to hang the kernel on Android. That root
cause is gone on the current graft: the re-graft of AmneziaWG 2.0 onto
`sagernet/wireguard-go` v0.0.5 (lx.8), the transport-padding overrun fix (SPEC
025), and the reserved-clear gate that repaired the detour path (SPEC 026, lx.9)
together let AmneziaWG-over-WireGuard come up and carry traffic. Verified
end-to-end on a two-process loopback stand (upper AWG endpoint with `jc/s4` +
ranged `h1..h4` detouring through a plain WireGuard endpoint; handshake,
keepalive and HTTP-over-socks all flow). Both guards are deleted — the static
Start-guard (`protocol/wireguard`) and the runtime selector/urltest guard
(`protocol/group/awg_selector_guard.go`), along with the `OutboundManager.ConsumersOf`
and `AmneziaWGSuspendable` adapter hooks and every guard test. SPEC 020
idle-suspend is untouched: it shares the transport `Suspend`/`Resume` and the
`suspended` flag, and the "a deliberately-stopped endpoint is never resurrected
by a dial" invariant still holds (its tests were reworded from `guardSuspended`
to `stopped`). An Android field-test is still owed — the historical hang was an
Android-only symptom the mac stand cannot fully reproduce. The matching app-side
gate in LxBox (§130) is removed in step.

#### v1.14.0-lx.10

**Merge: upstream `testing` (tun udpnat, endpoint-listen refactor, OpenVPN /
OpenConnect).** Pulled 15 upstream commits. The load-bearing part is an upstream
WireGuard endpoint refactor: the dialer interface was generalised
(`WireGuardListener` → `UDPListener`, now returning an egress flag), a UDP-NAT
config surface was added (`udp_mapping` / `udp_filtering` / `udp_nat_max`), and an
egress-anchoring path (`EgressPool` / `SetEgressProvider`) was introduced. Our AWG
`NewClientBind` path and SPEC 020 idle-teardown guards are preserved; the new
UDP-NAT fields flow through the SPEC 020 rebuild recipe. OpenVPN and OpenConnect
land as new upstream transports but are **not** enabled in the fork's tag set
(endpoint/server-capable, out of the client-focused scope — same stance as
`with_usbip` / `with_clash_api` on the AAR).

**Re-graft: wireguard-go egress-provider API onto the AWG2 base.** Upstream's
`StdNetBind` gained `SetEgressProvider`, so the fork's submodule (one revision
behind) failed to build. Applied the upstream delta and extended SPEC 026: the new
egress receive path re-introduced an unconditional reserved-byte clear, now gated
behind `hasReserved()` like the other five sites — so a small-padding AmneziaWG
magic survives when no WARP reserved value is set, while WARP-over-egress still
clears (its bind sets a reserved value). (SPEC 026 §3.2 registry: 5 → 6 sites.)

#### v1.14.0-lx.9

**Fix: the WARP reserved-byte clear destroyed AmneziaWG magic headers.** Bytes
1-3 of every received datagram (the Cloudflare WARP "reserved" field) were
zeroed unconditionally in every bind. AmneziaWG reads its magic header as
`Uint32(packet[padding:])`, so with a small `s1`/`s2`/`s4` padding (0-3) the
magic sits in bytes 1-3 and the clear collapses it out of the ranged `h1`-`h4`
window — the packet, handshake included, is dropped and the endpoint never comes
up. Plain WireGuard (types 1-4, bytes 1-3 already zero) and AWG with padding ≥ 4
are unaffected, which is why it went unnoticed. All five receive-side clears
(`bind_std` receiveIP, `msgx_darwin` ×2, `bind_windows` ×2) plus the detour
`ClientBind` receive now zero bytes 1-3 only when a WARP reserved value is
actually configured. WARP behaviour is unchanged. Red/green tests bring up a
device pair with zero padding over both bind paths and assert delivery. (SPEC 026.)

Also fixes a data race in `ClientBind.connect()`: the lock-free fast-path read
of the cached connection raced the locked write (the send and receive goroutines
call it concurrently at tunnel start). The field is now an `atomic.Pointer`; the
double-checked-locking logic is unchanged. `go test -race` is clean.

#### v1.14.0-lx.8

Promoted to stable. Same code as `v1.14.0-lx.8-rc.1`, device-verified on
Android (CPH2411): the AmneziaWG endpoint that crashed on every data packet
(`s4=60`) now carries traffic under load, and the AWG download counter no
longer double-counts. No code change from rc.1.

#### v1.14.0-lx.8-rc.1

**Fix: AmneziaWG transport padding (`s4`) crashed the whole process.** Any
AWG endpoint with `s4 > 0` aborted with `SIGABRT` on its first data packet —
device-verified (CPH2411, AWG endpoint with `s4=60`): `panic: runtime error:
index out of range [123] with length 76` in `RoutineSequentialSender`. The
injection paths (`InputPacket`/`InputPackets`) sized the outbound buffer with
no headroom for the random prefix that `s4` prepends in-buffer, so the
right-shift ran off the end. The alloc sites now reserve `paddings.transport`,
the manual byte loop is an overlap-safe `copy`, and a defensive grow drops
packets that cannot fit a single WG message instead of overrunning. A
red/green device-level test reproduces the exact crash and pins the fix.

Four further defects in the AWG graft, same "config value crashes a
send/receive goroutine" class, fixed alongside:

* **RX byte accounting doubled** — the re-graft pasted the `rxBytes` / timers
  block twice on the receive hot path, so every AWG download byte was counted
  twice (and `keepKeyFreshReceiving` fired twice per batch). Deduplicated.
* **Swapped `jmin`/`jmax` panicked the first handshake** — UAPI validates the
  junk fields only individually; an inverted pair fed a non-positive bound to
  `rand.Int`. Bounds are swapped when inverted.
* **Out-of-range `i1`–`i5` obfuscator lengths** — a negative length panicked
  on a slice bound, a huge one OOMed the handshake `make`. Lengths are bounded
  to `[0, MaxMessageSize]`.
* **Full-range magic header wrapped to a zero bound** — `end-start+1` computed
  in `uint32` wrapped to 0 for a `0-4294967295` range, panicking `rand.Int`;
  widened to `int64` before the arithmetic.

Plain WireGuard (`s4=0`) was never affected — the broken branch does not run.

#### v1.14.0-lx.7

**Idle-suspend level 3, promoted to stable.** Same code as `v1.14.0-lx.7-rc.2`,
device-verified on Android (CPH2411, 3 WG/AWG endpoints): the full cycle
`suspend (idle=43s) → teardown (slept=5m19s) → rebuild (by=dial)` ran exactly on
model, including an AmneziaWG endpoint with junk obfuscation. The goroutine
profile confirms each stage — every Device goroutine gone after the teardown,
all back (recv-workers included) after the rebuild — and the node serves traffic
through the fresh netstack (161–252 ms). Details: SPEC 020 `TEST_PLAN §L3
RESULT`; what the levels are and how to tune them: [lx-energy.md](lx-energy.md)
([RU](lx-energy.ru.md)).

* **Expectation check on RAM (measured, worth knowing).** Level 3 frees exactly
  what it owns — netstack, Device objects, goroutines. But the *global*
  `sing/common/buf` pool (`GetOutboundBuffer → buf.Get`) is process-wide and
  survives `Close` by design; on the test config it held 63% of the heap
  (23.4 MB), so tearing down 3 sleeping nodes barely moved the total
  (36.7 → 36.3 MB). The bulk of the RAM win still comes from **level 1**
  (recv-buffers: −134 MB with 8 nodes measured earlier); level 3 reclaims the
  netstack (~5.9 MB/node) and pays off with *many* nodes, not three.

#### v1.14.0-lx.7-rc.2

**Self-review of rc.1's level 3** — a line-by-line re-read of the teardown
implementation found three defects, all in paths a device test would hit:

* **Crash: `PortAddresses()` on a torn-down endpoint** — the L3 layer
  (sing-tun preferred routes) may ask for port addresses at any moment; they
  are now served from a cached copy instead of the released tun device
  (nil-dereference before).
* **Silent L3 downlink break after a rebuild** — the attached sing-tun return
  path lived in the device wrapper that `Rebuild()` recreated; it is now
  carried over (sing-tun knows nothing about our teardown cycle and never
  re-attaches).
* **Dial hang after a failed rebuild** — a half-rebuilt endpoint (fresh tun
  device, `Start` failed, e.g. peer-domain resolution offline) would block the
  retry forever on the device's one-slot event channel, under the wake mutex —
  hanging every dial through the node. A failed rebuild now rolls back to the
  clean torn-down state via an idempotent `Teardown()`, so the next dial
  retries from scratch.

Spec synced to as-built (the teardown gate needs no live-traffic re-check —
`idleAsleep` already guarantees it; documented why), docs gained the level-3
column (lx-energy RU/EN, lx-config). New tests pin all three fixes, including
the partial-rebuild rollback.

#### v1.14.0-lx.7-rc.1

**Idle-suspend level 3: sleeping endpoints are now released completely.**
`Down()` (levels 1–2) frees the recv-workers and silences the timers, but the
gVisor netstack (~5.9 MB per endpoint) stays alive. The new third window tears
that down too — a node that has been *asleep* long enough is closed outright and
rebuilt on the next dial. Model and timelines: [lx-energy.md](lx-energy.md)
([RU](lx-energy.ru.md)); mechanism: SPEC 020 §"Третий уровень".

* **New `route.lx_idle_teardown`** — how long an already-sleeping endpoint may
  stay asleep before it is torn down: device closed, netstack/peers/queues
  freed, only its config left in memory. Counted **from the moment it fell
  asleep** (not from the last dial), so the window does not depend on which
  threshold put it to sleep. Absent → defaults to `lx_idle_suspend_reachable`;
  `0` disables teardown; requires `lx_idle_suspend` (start error otherwise, like
  the reachable window).
* **Wake = rebuild.** The device and its netstack are one-shot objects (their
  Close runs under a `sync.Once` and closes channels), so waking a torn-down
  endpoint recreates them from the stored recipe and re-runs both Start stages —
  roughly 0.5–1 s on the first dial, versus the ~1 RTT a merely-suspended
  endpoint pays. Concurrent dials serialise on one rebuild; a failed rebuild
  (e.g. peer-domain resolution) leaves the state untouched so the next dial
  retries.
* **Invariants preserved.** A guard-suspended AmneziaWG endpoint is never torn
  down and never rebuilt by a dial (the AWG-over-WG guard now clears the
  teardown flag too, SPEC 007); pause/wake over a torn-down endpoint is a no-op
  rather than a nil-deref; `Close` is idempotent over any sleep depth; a dial
  reaching the transport with no device fails cleanly instead of panicking; the
  transport's `Close` now also releases the tun device (a teardown/rebuild cycle
  used to leak it).
* Why it pays: beyond the RAM, fewer live objects mean more headroom under
  `SetMemoryLimit` — i.e. less GC pressure for the endpoints that are actually
  in use.

⚠️ Pre-release: level 3 is unit-tested (including a real teardown→rebuild cycle
over a live gVisor stack) but **not yet device-verified** — live plan in SPEC 020
`TEST_PLAN §L3`. Levels 1–2 are unchanged and were device-verified in lx.5.

#### v1.14.0-lx.6

Small maintenance release: one reported log-noise fix, plus an upstream merge.

* **`urltest`: the legacy-`tolerance` warning no longer fires once
  `balancer.pool_tolerance` is set** ([#7](https://github.com/Leadaxe/sing-box-lx/issues/7)).
  The `round_robin` startup hint — *"tolerance is ignored in round_robin mode;
  use balancer.pool_tolerance"* — was unconditional: it appeared on every start
  even for configs that already carry `pool_tolerance`, i.e. exactly where the
  hint carries no information. It now fires only while `pool_tolerance` is unset
  (there the user plausibly still expects `tolerance` semantics). An explicit
  `pool_tolerance: 0` is indistinguishable from an absent one (numeric field) and
  keeps warning — deliberate: `0` means first-live-fill, where the delay ranking
  `tolerance` would imply genuinely does not happen. Behaviour of `round_robin`
  itself is unchanged; this is log noise only.
* **Upstream `testing` merged** — docs/changelog, tailscale doc touch-ups, a Farsi
  locale fix, and `boxdd` insecure-mode/locale churn (upstream's own desktop
  daemon, not shipped by this fork). No lx seam touched.

#### v1.14.0-lx.5

**Energy revision (stable)** — a multi-agent audit of the idle-suspend ×
urltest combination (26 adversarially verified findings) with every confirmed
defect fixed, plus two new opt-in knobs. The full model is documented in
[docs-lx/lx-energy.md](lx-energy.md) ([RU](lx-energy.ru.md)). Same code as
pre-release `v1.14.0-lx.4-rc.2`, promoted to stable after on-device
verification (CPH2411, LxBox v2.15.4: prior behaviour and the new
suspend/wake/probe semantics confirmed working live).

* **Fixed: screen-off/on (or a network change) permanently resurrected every
  suspended WG/AWG tunnel** — pause-wake now skips devices the idle/guard state
  machine holds down; waking stays dial-only.
* **Fixed: AWG-over-WG guard holes** — a cache-restored WireGuard selection
  slipped past the guard on app restart (Android kernel hang), and urltest
  groups (auto-switch, round_robin pool) had no guard at all. The Start walk
  now resolves groups through their current choice; both urltest paths guard
  before committing.
* **Fixed: idle-suspend could cut live connections** — an endpoint carrying an
  established download but evicted from the active route was downed
  mid-transfer. The tick now consults the device's established-TCP gauge
  (keepalive-immune) and a ≥4 KiB transfer delta before suspending; peers with
  `persistent_keepalive` still fall asleep.
* **Fixed: the 30-minute probe tail** — after a selector switched away, the
  abandoned group kept probing (and waking) its members until `idle_timeout`;
  probe cycles are now skipped while the group is unreachable.
* **New: `route.lx_idle_suspend_reachable`** — a second, longer idle window
  after which even *reachable* endpoints (pool members, the selected node,
  final, DNS detours) suspend; they wake lazily on the next dial (+1 RTT).
* **New: `urltest.passive_check`** — a recent successful TCP dial through a
  node counts as proof of liveness; while fresh, least_test skips whole probe
  cycles and the round_robin first-live path skips confirmed slots.
* Smaller fixes: first auto-selection now invalidates the reachability cache;
  DNS-server detours are seeded reachable (no Down/Up flap around quiet gaps);
  `listen_port` endpoints are never suspended; DNS resolves before wake;
  32-bit rotation-counter overflow (index panic) and uint16 `pool_tolerance`
  overflow; `pool_tolerance` validated ≤ 15000 ms; manual URLTest of a
  balancer group is force again; Touch/Close and tick-shutdown races.
* Specs 007/019/020 synced (incl. a full state-machine model with diagrams in
  SPEC 020); unit-tested with `-race` across tag combinations and
  device-verified via LxBox v2.15.4.
* Merges upstream `testing` (start-lifecycle fix, boxdd insecure mode /
  reworked data protection, tailscale Windows SSH sessions).

#### v1.14.0-lx.4

**NaïveProxy release** — it was broken on **both** desktop platforms and is now
fixed on both: Windows archives were missing `libcronet.dll`, and the darwin
binaries could never load cronet at all. Also merges upstream `testing`
(incl. a naive slow-open fix and a cronet-go bump).

* **darwin now builds with CGO on a macOS runner — NaïveProxy works there for
  the first time.** The darwin binaries were cross-compiled from ubuntu with
  `with_purego`, which loads `libcronet.dylib` at runtime — but cronet-go
  publishes **no macOS dylib at all** (its darwin lib modules carry only a
  static `libcronet.a`), so the tag was on and the outbound was dead. Darwin
  moved to its own `macos-latest` job with `CGO_ENABLED=1` and the tag set
  minus `with_purego` — upstream `build_darwin` parity — so `libcronet.a` is
  linked statically and there is nothing to install next to the binary. The
  job's verify step runs a `naive` config through `sing-box check` on the
  runner (arm64 natively, amd64 under Rosetta).
* **Windows archives now ship `libcronet.dll` next to `sing-box.exe`.** The
  desktop build uses `with_purego`: cronet is not baked into the binary — the
  loader dlopens `libcronet.dll` from the exe's directory at startup. The
  upstream "Extract libcronet.dll" packaging step was lost when the release
  workflow was ported, so **every previously released windows zip lacked the
  dll** and any config with a `naive` outbound failed at startup with
  `cronet: library not found`. The dll is now extracted from the cronet-go lib
  module pinned in `go.mod` (go.sum-verified — not upstream's `extract-lib`,
  which resolves the latest `go`-branch commit and can skew ahead of the purego
  bindings) and packed into the zip. Keep it next to `sing-box.exe`.
  Contract recorded in SPECS/004 (§2.4 per-target table + HISTORY.md).
* **Upstream `testing` merged** (real delta since the last integration; upstream
  force-pushed testing, so most of the 180 incoming commits were re-delivered
  content we already carried): netns/unshare support, windivert driver
  lifecycle hardening, `boxdd` platform daemon, OOM report, **naive slow-open
  fix**, hysteria2 realm `ip_version`/`port_mapping`, cronet-go bump
  (`CRONET_GO_VERSION` 98d539ce → 617d38f4) and dep bumps (sing-tun, sing-quic,
  sing-snell, tailscale, nftables), plus `boxdd` data protection (upstream's own
  desktop daemon — not part of what this fork ships). All lx seams re-anchored
  (SPEC 014/015 command extensions, SPEC 017 detour chain, SPEC 018 DNS stream,
  SPEC 020 idle-suspend, AWG plumbing); upstream's `with_usbip` AAR-tag addition
  not taken (client focus). The AmneziaWG graft needed no re-graft — upstream did
  not move the `wireguard-go` pin.

No runtime change to the AAR payload: this release is about how the desktop
binaries are built and packaged. Both `libbox.aar` and `libbox-legacy.aar` are
rebuilt from the merged base.

#### v1.14.0-lx.3

**Stable release** (published as "Latest", not a pre-release) — a promotion of
`v1.14.0-lx.3-rc.2`, **device-verified**. Functionally identical to that rc; no
runtime change since it.

This release carries two payloads accumulated across the rc line:

* **DNS-query stream re-architected onto the command multiplex** (from `rc.1`) —
  the §180 structured DNS stream (`SubscribeDNSQueries`) moved from a standalone
  client subscription to a first-class member of the CommandClient multiplex,
  laid out identically to `CommandConnections`. It now auto-reconnects with the
  profiler client and dies with it, fixing the field bug where the DNS stream went
  silent after the app was backgrounded (Doze) and never recovered while TCP/UDP
  kept flowing. Requires the matching LxBox client migration (task §261).
* **AmneziaWG re-grafted onto wireguard-go v0.0.5 + upstream merge** (from `rc.2`) —
  merges upstream `testing` (L3-forwarding, snell, bridge outbound) and rebases the
  AWG 2.0 obfuscation graft onto the wireguard-go bump it carried. SPEC 020
  idle-suspend was re-homed onto the new L3-forwarding endpoint API (the
  `resumeOnDial` wake guard moved to `WritePackets`, the single point every
  L3-forwarded packet transits). No config or behaviour change for AWG endpoints.
  The new `PlatformInterface` bridge methods (`usePlatformBridge`/`createBridge`)
  are stubbed off on the client — the Android VPN uses its single VpnService TUN,
  not a platform bridge.

Both `libbox.aar` and `libbox-legacy.aar` are shipped; the LxBox client builds
against this AAR (the bridge-interface stubs land with it).

#### v1.14.0-lx.3-rc.2

**Pre-release** — merges upstream `testing` (14 commits, incl. L3-forwarding,
snell, bridge outbound) and re-grafts AmneziaWG onto the wireguard-go bump that
came with it. Carries the `rc.1` DNS-multiplex payload forward unchanged. Ships a
new `libbox.aar`.

* **AmneziaWG re-grafted onto wireguard-go v0.0.5.** Upstream bumped
  `sagernet/wireguard-go` v0.0.3 → v0.0.5 for L3-forwarding (batched
  `InputPackets`, a size-based outbound buffer pool, Darwin batch UDP I/O). The
  AWG 2.0 obfuscation graft was rebased onto that base (submodule
  `e5feca7` → `1adc4c7`): 15 of 16 grafted files applied clean, only `send.go`
  conflicted on a single backpressure line. The `MessageEncapsulatingTransportSize
  = 0` invariant is preserved, so upstream's rewritten `InputPacket`/`InputPackets`
  and buffer pool compose with the obfuscation hooks without a manual re-weave.
  No config or behaviour change for AWG endpoints.
* **SPEC 020 idle-suspend re-homed onto the new L3-forwarding endpoint API.**
  Upstream replaced the direct-route endpoint interface
  (`PrepareConnection`/`NewDirectRouteConnection`) with a flow API
  (`PreMatchFlow`/`PortAddresses`/`PortMTU`/`AttachReturn`/`DetachReturn`/`JudgeFlow`).
  The idle-suspend wake guard (`resumeOnDial`) moved to `WritePackets` — the single
  point every L3-forwarded packet (including established flows that bypass
  `DialContext`) transits — so a suspended WG/AWG endpoint still wakes lazily on
  first traffic. `Down`/`Up`/`BindUpdate` are unchanged on v0.0.5; the mechanism is
  otherwise untouched.
* **Docs (SPEC 003, SPEC 020) rewritten to current-state methodology.** Both
  SPEC.md files now describe the current architecture top-down; the chronology
  (graft-base evolution, the idle-tick bug, the rejected GRO experiment, the
  v0.0.3→v0.0.5 delta) moved to per-spec `HISTORY.md`.

#### v1.14.0-lx.3-rc.1

**Pre-release** — DNS-query stream (SPEC 018) re-architected onto the command
multiplex. Ships a new `libbox.aar`; the LxBox client must migrate (task §261).

* **DNS stream is now a multiplexed command, uniform with connections** — the §180
  structured DNS-query stream (`SubscribeDNSQueries`) moved from a standalone
  client subscription to a first-class member of the CommandClient multiplex, laid
  out identically to `CommandConnections`: `addCommand(CommandDNS)`, a
  `handleDNSStream` on the shared client context, and `WriteDNSQuery` on
  `CommandClientHandler`. The stream now auto-reconnects with the profiler client
  and dies with it — no per-stream subscription, no bespoke reconnect. This fixes
  the field bug where the DNS stream went silent after the app was backgrounded
  (Doze) and never recovered, while TCP/UDP kept flowing. The core emission layer
  (`common/dnstrack`, `HasSubscribers` gate, event shape) is unchanged; only the
  client transport moved. Removes the standalone `SubscribeDNSQueries` client
  method, `DnsQuerySubscription` and `DnsQueryHandler`. Server/proto untouched.

#### v1.14.0-lx.2

**Stable release** (published as "Latest", not a pre-release) — a promotion of
`v1.14.0-lx.2-rc.1`, **device-verified**. Functionally identical to that rc; no
runtime change since it (only CI/docs commits — the SPEC 023 toolchain mirror).

The `rc.1` payload is a **correctness/stability pass** over the whole lx delta
(SPEC 022 deep-audit remediation) — no new features, no config changes. Two
behavioural fixes headline it:

* **MASQUE (h2): a stalled CONNECT could wedge the outbound forever** — the h2
  CONNECT-IP handshake ignored the dial context, so a peer that completed TCP+TLS
  but never returned the CONNECT HEADERS parked the dial with no timeout (and the
  outbound could then be neither reused nor closed). The handshake is now bounded
  by the dial ctx.
* **AmneziaWG: a guard-suspended endpoint could be resurrected by a dial** — the
  AmneziaWG-over-WireGuard guard (which prevents an Android kernel hang) now clears
  the SPEC 020 idle flag under the shared lock, so a guard-suspended endpoint stays
  down.

Plus the full SPEC 022 batch (IPv4 checksum over header options, an XHTTP reader
data race, DNS query events on fresh cache hits, `GetPool` nested-group delay, the
AmneziaWG `s4`-only MTU budget, robust MASQUE h3 login-failure matching) and doc /
comment / dead-code hygiene. Full register:
[`SPECS/TASKS/022-LX_DEEP_AUDIT`](../SPECS/TASKS/022-LX_DEEP_AUDIT/SPEC.md).

Build infrastructure: the musl router builds now restore the Chromium toolchain
from a durable release-asset mirror before falling back to `snapshot.debian.org`,
so a Debian-snapshot outage no longer blocks releases
([`SPECS/TASKS/023`](../SPECS/TASKS/023-MUSL_TOOLCHAIN_MIRROR/SPEC.md)).

#### v1.14.0-lx.2-rc.1

**Pre-release.** SPEC 022 deep-audit remediation — a correctness/stability pass
over the whole lx delta, no new features and no config changes. A full audit of
the fork's code (10 axes, adversarial verification) surfaced 27 real findings; 24
are fixed here, 3 skipped by design. Upstream base is unchanged (already carries
`v1.14.0-alpha.37`). **Not yet device-verified** — staged as a pre-release before
promotion to a stable `lx.2`; the two behavioural fixes below want a live check.

* **MASQUE (h2): a stalled CONNECT could wedge the outbound forever.** The h2
  CONNECT-IP handshake ignored the dial context, so a peer that completed TCP+TLS
  but never returned the CONNECT `:status` HEADERS parked the dial in `ReadFrame`
  with no timeout — and because establishment is serialized, the outbound could no
  longer be reused *or* closed. The handshake is now bounded by the dial ctx (a
  watcher trips the conn deadline on timeout/cancel and is retired before the
  long-lived read loop starts).
* **AmneziaWG: a guard-suspended endpoint could be resurrected by a dial.** The
  AmneziaWG-over-WireGuard guard (which keeps such an endpoint down because that
  combination hangs the Android kernel) shared state with SPEC 020 idle-suspend;
  if the endpoint was idle-suspended *before* the guard fired, the next dial woke
  it back up. `SuspendAmneziaWG` now clears the idle flag under the shared lock, so
  a guard-suspended endpoint stays down.
* **Other fixes.** IPv4 checksum recomputed over the full header incl. options
  (CONNECT-IP TTL path); a data race in the XHTTP stream reader removed; DNS query
  events now emitted on a fresh cache hit in the Lookup path (SPEC 018 parity);
  `GetPool` reads a nested-group member's delay under the right history key; the
  AmneziaWG MTU budget counts only `s4` (transport padding), not `s3` (cookie
  padding); the MASQUE h3 login-failure hint matches the TLS alert robustly; plus
  documentation corrections (`ip=sip` decoy shape, `s4`/MTU, `no_grpc_header`) and
  a batch of comment/dead-code hygiene. Full register in
  [`SPECS/TASKS/022-LX_DEEP_AUDIT`](../SPECS/TASKS/022-LX_DEEP_AUDIT/SPEC.md).

#### v1.14.0-lx.1

**First full release of the 1.14 lx line** (published as "Latest", not a
pre-release) — a promotion of the `rc.1`–`rc.22` series. Functionally identical
to rc.22 plus the new MIPS asset below; carries the whole rc-line feature set:
MASQUE CONNECT-IP outbound (Cloudflare WARP), AmneziaWG 2.0, XHTTP, native
CommandClient extensions, `urltest` round_robin + sticky, WG idle suspend, and
the static musl router builds. Upstream base is still `v1.14.0-alpha.*` —
pinned at the merge noted in the release notes header.

* **New release asset: `linux-mips-softfloat`** (big-endian MIPS — OpenWrt
  `mips_24kc`, e.g. Atheros AR93xx) — requested in
  [#6](https://github.com/Leadaxe/sing-box-lx/issues/6). Pure-Go static build:
  runs on musl/OpenWrt as-is, but **without NaïveProxy** — Chromium/cronet has
  no big-endian MIPS toolchain, so `with_naive_outbound`/`with_purego` are
  dropped for this target only. Everything else (AWG, XHTTP, MASQUE, Clash API,
  …) matches the desktop tag set.

#### v1.14.0-lx.1-rc.22

**Pre-release.** MASQUE diagnostics + the lx branch is now the release branch. No
behaviour change to the tunnel itself vs rc.21 — MASQUE (CONNECT-IP over h3/h2)
works exactly as before.

* **MASQUE: transport-phase debug logging.** The dial path now logs its phases
  (`establishing <h3|h2> tunnel to <server> (sni=…)` → `udp socket up, starting QUIC
  handshake` → `tunnel established` / `tunnel failed: <err>`), so a stuck dial is
  diagnosable from the core log alone — no goroutine dump needed. This pinpoints
  whether a hang is the UDP socket or the QUIC handshake: on networks that filter
  inbound UDP:443, h3 hangs in the handshake (ClientHello left, no ServerHello back)
  while h2 (CONNECT-IP over TCP:443) works — use `network: "h2"` there.

* **Release branch moved to `lx`.** rc-tags are now cut from the `lx` branch (which
  carries the full 1.14 line + all SPECs); release notes/links reference `lx`.

#### v1.14.0-lx.1-rc.21

**Pre-release.** New outbound: **MASQUE (CONNECT-IP / RFC 9484)** for Cloudflare WARP
(SPEC 021). Tunnels whole IP packets over HTTP/3 or HTTP/2 to a WARP endpoint via a
userspace gVisor stack — device-verified end-to-end (`warp=on`) on both transports.
No change to any existing feature; MASQUE is a new `type: masque` outbound, gated on the
already-shipped `with_quic` + `with_gvisor` tags (both in `LX_TAGS`).

* **`type: masque` outbound — CONNECT-IP over h3 and h2.** One outbound with a `profile`
  field (`cloudflare` default | `standard`) and a `network` transport selector
  (`h3` QUIC default | `h2` HTTP/2). The Cloudflare profile carries WARP's non-RFC
  quirks (`cf-connect-ip`, tolerates the missing Extended-CONNECT settings, ECDSA
  public-key pinning, WARP SNI/URI defaults). Key material (`private_key` / `public_key`
  / `ip` / `ipv6`) is taken ready from config — device registration stays client-side.
  Full config reference in [SPECS/021/CONFIG.md](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/021-MASQUE_CONNECT_IP_OUTBOUND/CONFIG.md).

* **h2 via a manual HTTP/2 framer, no extra dependency.** WARP never advertises
  `SETTINGS_ENABLE_CONNECT_PROTOCOL`, so the high-level h2 clients refuse the request;
  the h2 path is driven directly on `golang.org/x/net/http2`'s public `Framer` + `hpack`
  (already a dependency). `connect-ip-go` is vendored under `transport/masque/connectip`
  (ported onto `sagernet/quic-go`) rather than pulled as an external module.

* **Stateless when idle + self-healing.** The tunnel is an ephemeral session: after
  `idle_timeout` (default 5m) of no traffic it is fully torn down — gVisor netstack,
  pump goroutines and QUIC keepalive all released — and rebuilt lazily on the next dial.
  A dropped tunnel (WARP idle-timeout, GOAWAY, network change) likewise self-heals on
  the next dial. Both `idle_timeout` and `keep_alive_period` are configurable.

* **Hardening (post-implementation audit).** A single malformed inbound datagram no
  longer blackholes the tunnel (drop-and-continue); the paired pump can no longer leak
  on teardown; the ICMP "packet too big" reply quotes the pre-mutation header; the h2
  path bounds peer-declared capsule sizes and uses real flow-control backpressure; and
  the hot path reuses send scratch buffers instead of allocating per packet.

#### v1.14.0-lx.1-rc.20

**Pre-release.** A small XHTTP robustness fix, an upstream sync, and documentation
closing out the SPEC 020 no-GRO experiment. No behaviour change to the shipped
idle-suspend (rc.19) — `route.lx_idle_suspend` works exactly as before.

* **XHTTP: `uplink_http_method: "GET"` outside packet-up no longer aborts.** When a
  config sets `GET` as the uplink method but the stream mode is not packet-up (where
  GET is meaningful), the core now soft-falls-back to POST instead of failing the
  config load. A misconfigured method degrades gracefully rather than taking the
  whole instance down.

* **Docs — SPEC 020 no-GRO experiment recorded and REJECTED.** The idea of a global
  "GRO off + receive batch 8" as a simpler alternative to Down/Up idle-suspend was
  measured on a real device and rejected for three reasons (SPEC.md §14): the main
  Android RAM holder is `messageBuffers` (`PreallocatedBuffersPerPool`, ~100 MB),
  which does **not** depend on the receive batch (the batch-sized `bufsArrs` held
  only ~14 MB); the env switch never reaches Go's `os.Getenv` on Android; and a
  hardcoded batch=8 crashed at start (SIGABRT — `device.BatchSize()=max(bind,tun)`
  clamped back to 128 via the TUN offload). Down/Up (rc.19) stays the only viable
  mechanism. Report + raw pprof/crash artifacts under
  `SPECS/020-MULTI_WG_IDLE_BUFFER_HEAT/ANDROID_RESEARCH/nogro-experiment/`; the
  experiment code was NOT merged (kept only on the now-deleted `-nogro-*` branches,
  documented for the record).

* **Upstream sync.** Merged `upstream/testing`: "Fix udpnat2 buffer size" (go.mod/go.sum
  bump) and "release: Fix update apple version script". No lx zones touched.

#### v1.14.0-lx.1-rc.19

**Pre-release.** Gates **idle-suspend (SPEC 020) behind a new build tag
`with_lx_idle_suspend`** and confirms the memory win **on real Android hardware**.
Idle-suspend (rc.18) frees the recv-worker `bufsArrs` of idle+unreachable WG/AmneziaWG
endpoints — but those buffers are only large where `BatchSize=128` (Android/Linux). This
release makes that platform scope explicit in the build.

* **`with_lx_idle_suspend` — mobile-only build tag.** The idle-suspend tick now compiles
  only with this tag, which is baked into the **Android/iOS AAR** (`build_libbox`) but
  **not** the desktop/CLI `LX_TAGS` (`Makefile.lx`). A desktop build has a small
  `BatchSize`, so the feature would save almost nothing there; to prevent a silent
  mismatch, a binary built **without** the tag that is handed a config with
  `route.lx_idle_suspend` now **fails fast at start** — `route.lx_idle_suspend is set but
  this build lacks idle-suspend support; rebuild with -tags with_lx_idle_suspend
  (mobile-only feature)` — instead of a silent no-op. The gate is a single function
  (`startIdleSuspend`), so the dial hot path and the upstream group files are untouched.
  When the option is unset the tag is a clean no-op either way (byte-for-byte upstream
  behaviour).

* **On-device Android verification (closes the RESEARCH.md device gap).** Measured on a
  physical CPH2411 (Android 15, arm64) via the app's pprof passthrough: with 9 WG
  endpoints (1 reachable + 8 idle/unreachable), suspending the 8 dropped
  `PopulatePools.func3` (`bufsArrs`) live heap from **223.9 MB → 89.9 MB (−134 MB,
  −60 %)** and recv-worker goroutines **18 → 2**, matching the `~8.4 MB/worker` model
  exactly — roughly 10× the desktop RSS delta, on the platform the feature was built for.
  Suspend/wake/no-flap/kill-switch all confirmed on-device. Full report + raw pprof
  artifacts in `SPECS/020-MULTI_WG_IDLE_BUFFER_HEAT/ANDROID_RESEARCH/`.

* Docs: `SPEC.md` rewritten as the as-built implementation spec; the original
  root-cause/measurement doc renamed `SPEC.md → RESEARCH.md`; `lx-config.md` (+ ru)
  document the new tag and its mobile-only scope. Added unit tests for the no-tag stub
  (option set → error, unset → no-op) plus reachability tests for the production
  nested-group topology.

* CI: pin `gh release create --repo` to this fork — the base-version step adds an
  `upstream` remote for git-describe, which made `gh` target SagerNet/sing-box (403).

* Upstream: synchronised — `upstream/testing` is 0 commits ahead of this base.

#### v1.14.0-lx.1-rc.18

**Pre-release.** Adds **idle-suspend for WireGuard / AmneziaWG endpoints** (SPEC 020) — on
Android, many live WG/AWG endpoints pin the CPU because each holds a recv-worker `bufsArrs`
(`128 × 65535 × 2` per device ≈ 16 MB) that keeps the Go GC scan-bound even with no traffic.
Idle-suspend brings **idle *and* unreachable** endpoints `Down` to free those buffers, and
wakes them on the next dial. Opt-in via one route field; off by default (byte-for-byte
upstream behaviour when unset).

* **`route.lx_idle_suspend` — suspend idle, unreachable WG/AWG endpoints.** Set it to a
  duration (e.g. `"5m"`); `0`/omitted disables the feature (kill-switch). An endpoint is
  suspended only when it is **both** idle past the threshold **and** unreachable from the
  active routing tree — i.e. nothing can currently route to it: not the `final` outbound, not
  a routing-rule target, not a selector's active pick, not a member of a `urltest` group's
  current pool, and not detoured-to by any of those. A suspended endpoint's recv-workers exit
  and its `bufsArrs` are freed; the next dial through it wakes it (`Up`, a fresh handshake —
  expected, the Down model zeroes the crypto session). Edge-triggered INFO logs
  `lx idle: suspend <tag>` / `wake <tag> by=dial`.

* **Reachability is resolved by an event-driven walk, not per-tick.** The reachable set is
  recomputed only when the active routing tree changes — a selector switch, a `urltest`
  auto-switch / pool rebuild, or a config reload each invalidate a cached set; between events
  the idle tick does one comparison per endpoint. The walk descends selectors via `Now()`,
  a `round_robin` pool via its whole active set, and static detours transitively, with a
  cycle guard.

* **Why suspend and not a smaller receive batch.** SPEC.md's first-cut fix was to shrink
  `StdNetBind.BatchSize()` (128→8) to make `bufsArrs` smaller. Code recon of the wireguard-go
  submodule rejected it: GRO receive is enabled on Android and its coalesced-packet split
  hardcodes `IdealBatchSize`=128 (the message array must hold a 64-datagram expansion), so a
  smaller batch panics / overflows and GRO can't be dropped (it's needed for download
  throughput, §010). `Down` is the only lever that frees the buffers whole while leaving the
  active node's batch — and its GRO — intact.

* **Concurrency & correctness.** The idle goroutine is stopped and joined before endpoints are
  torn down (no use-after-close race on the device); `SuspendIfIdle` and the dial-path wake are
  mutually excluded by a per-endpoint mutex (no dial-lands-on-a-suspending-device drop); the
  legacy `least_test` cold-start auto-switch now invalidates reachability (so a freshly-selected
  active node is never wrongly suspended); AWG-over-WG guard-suspended endpoints are never
  idle-woken. Unit tests cover the walk, the idle logic, the event cache, and the
  endpoint-manager iteration seam.

* **Device-verified (2026-07-01, all 8 test nodes):** suspend fires for idle+unreachable
  endpoints and never for reachable ones (final / rule target / selector pick / urltest pool);
  wake-on-dial works; a selector switch dynamically re-suspends the deselected node and wakes
  the new one; the kill-switch (`0`) runs zero ticks. Resource win measured: recv-worker
  goroutines 16→0, RSS −31%. See `SPECS/020-MULTI_WG_IDLE_BUFFER_HEAT/TEST_PLAN_idle_suspend.md`
  §RESULTS.

#### v1.14.0-lx.1-rc.17

**Pre-release.** Fixes a build-tag regression that shipped in every desktop/CLI release
since rc.1: `with_clash_api` was dropped from **all** platforms, not just the Android AAR
it was meant for. No data-path change; desktop binaries only.

* **Desktop/CLI binaries get the Clash API back.** SPEC 014 dropped `with_clash_api`
  because LxBox (Android) manages the core over the native libbox `CommandClient` — so on
  the **AAR** the Clash REST server is dead weight. But the drop landed in the shared
  `Makefile.lx` `LX_TAGS`, which also feeds every desktop/CLI release build
  (mac/windows/linux-musl, via `make -s lx-print-tags`). A CLI binary has **no native
  CommandClient channel** — it is driven by external dashboards (yacd, MetaCubeXD,
  clash-dashboard) over the Clash REST API — so dropping the tag left desktop users with
  no way to manage the core: a config with `experimental.clash_api` failed fast. CI stayed
  green the whole time (`lx-ci.yml` kept `with_clash_api` in its check tags), so the bug
  was invisible outside the release artifact. **Fix:** `with_clash_api` is restored to the
  desktop `LX_TAGS`; the AAR tag set (`build_libbox`) still drops it. The two sets now
  diverge by design — desktop = with Clash API, AAR = without. Verified: the desktop
  binary builds with `with_clash_api`, `check` accepts an `experimental.clash_api` config,
  and the Clash REST server comes up live (all endpoints answer instead of the stub's
  fail-fast).

#### v1.14.0-lx.1-rc.16

**Pre-release.** Full client-side support for the extended Xray/sing-box-extended **XHTTP**
parameters (SPEC 002 v2), on the existing lean-native client — no Xray vendoring. The default
(non-obfs) wire shape is unchanged and stays byte-identical to the live-verified v1, so existing
configs behave exactly as before; the new fields are all opt-in.

* **12 client-relevant XHTTP params + 2 tuning fields.** On a `xhttp` transport you can now set:
  - **session/seq placement** — `session_placement` / `seq_placement` (`path` default, or
    `query`/`header`/`cookie`) with `session_key` / `seq_key`.
  - **uplink-data placement** — `uplink_data_placement` (`body`/`auto` default, or `header`/`cookie`
    with chunked base64) + `uplink_data_key` + `uplink_chunk_size`.
  - **`uplink_http_method`** — upper-cased; `GET` allowed only in packet-up.
  - **X-Padding obfuscation** — `x_padding_obfs_mode` + `x_padding_placement`
    (`cookie`/`header`/`query`/`queryInHeader`) + `x_padding_key` / `x_padding_header` +
    `x_padding_method` (`repeat-x` or `tokenish`, the latter HPACK-Huffman-length-tuned).
  - **packet-up tuning** — `sc_max_each_post_bytes` (POST split threshold) and
    `sc_min_posts_interval_ms` (anti-burst throttle).
  Range fields use the `"min-max"` string form. Four server-only fields
  (`server_max_header_bytes`, `no_sse_header`, `sc_max_buffered_posts`, `sc_stream_up_server_secs`)
  and the legacy `sc_max_concurrent_posts` are accepted but ignored by the client.

* **Wire-protocol audit: 0 confirmed mismatches.** Every new param was checked byte-for-byte
  against `PARAM_MAP.md` (an audit of Xray-core `splithttp` + sing-box-extended) — base64 variant
  (`RawURLEncoding`), chunk naming (`X-Data-<i>` / `x_data_<i>`), default keys (`X-Session` header
  vs `x_session` query/cookie), path-segment order, and the `["none"]`-style defaults all match
  Xray's normalizers. 16/16 unit tests, `sing-box check` on the full-obfs config, `go vet`/`gofmt`
  clean.

* **Verification status.** The default path (packet-up + `auto`→stream-one on reality) is
  **live-verified** on 4 real public nodes (1 MB download each), which also closes the task-011
  stream-one TODO. The non-default obfs/placement modes are covered by unit tests + `check` + the
  wire audit but are **not yet live-tested** against an Xray server configured for them (no public
  node uses them).

Also merges upstream/testing (version bump, linux ping fix).

#### v1.14.0-lx.1-rc.15

**Pre-release.** Device verification of SPEC 019 v2 `round_robin` on a real pool surfaced
**three** bugs, all fixed here. The headline one: with the default `sticky_hash:
["process","domain"]`, **every connection collapsed onto a single pool node** — the domain
component was always empty at selection time, so the key degenerated to the process alone and one
browser pinned all its traffic to one slot. On a device this measured 28/1/1 across a 3-node pool
(uniformity 0.27); after the fix the same traffic spreads across the pool (0.95+).

* **The sticky key's `domain` component was always empty, collapsing all traffic to one node.**
  The router resolves a domain destination to an IP and overwrites `metadata.Destination` *before*
  a group's `DialContext` runs, so `destination.Fqdn` is empty when the balancer builds the sticky
  key. `stickyComponent("domain")` read `destination.Fqdn` and got `""`, so a single process's key
  was `process + "\0"` for every site — one fixed slot. The original domain survives in
  `metadata.Domain` (set by sniffing / reverse mapping); the key now reads that, falling back to
  `destination.Fqdn` only for a direct dial. `dest_ip` was unaffected (the IP *is* present at dial
  time), so adding it to `sticky_hash` is a viable workaround on an already-built core.

* **Living pool nodes could change slot index during a health-check, moving sticky keys.** The
  SPEC invariant is *replace-in-slot*: a living node always keeps its exact slot index; only an
  evicted slot's occupant changes (sticky binds keys to `slot[hash(key) % pool]`). Two code paths
  broke it:
  - `balancePoolFirstLive` (`pool_tolerance: 0`) rebuilt the pool with a filtering `append`, so a
    transiently-dead slot left no placeholder and every living node *after* it shifted left one
    slot. On a device this produced a single `DE→FI→DE` outlier for one key.
  - `planTolerantPool` (`pool_tolerance > 0`) did `delete(inPool, occupant)` on eviction, letting
    the evicted-but-living node re-enter a *later* slot — relocating it (and cascading across
    slots from one fast newcomer).
  - the manual `URLTest` rebuild ran through the tolerant planner even at `pool_tolerance: 0`,
    re-ranking a stable first-live pool by delay and reshuffling living nodes.

  All three now preserve slot index (fixed-length `copy(current)`, only dead/empty slots rewritten
  in place; manual rebuild at `pool_tolerance: 0` uses a dedicated first-live planner). Regression
  tests pin survivors to their slot indices (they fail against the pre-fix code).

* **Stickiness could not be disabled — `sticky_hash: []` was silently ignored.** The design used a
  bare `[]` to mean "off" (vs. omitted = default), relying on `encoding/json` distinguishing a nil
  slice from an empty one. But the sing-box config decoder (`badjson.UnmarshallExcludedContext`)
  re-marshals each outbound, and an empty JSON array does not survive that round-trip — it arrives
  as nil, indistinguishable from "omitted", so the default `["process", "domain"]` always kicked in
  and a `round_robin` group never actually rotated. A local run pinned every connection to one node
  until this was found. **Fix:** disabling stickiness now uses the explicit sentinel
  `sticky_hash: ["none"]`, which survives any re-marshal. Omitted or `[]` → default; `["none"]` →
  off (pure even rotation); `"none"` mixed with a real component → error. Confirmed locally:
  `["none"]` rotates 10/10/10, `["domain"]` pins each domain to one node.

#### v1.14.0-lx.1-rc.14

**Pre-release.** Desktop smoke-test follow-up to rc.13's SPEC 019 v2. No behaviour change to
the pool/sticky logic — one validation fix found by running the rc.13 binary locally.

* **`balancer.pool: 0` is now the default, not an error.** A Go `int` with `omitempty` cannot
  distinguish `0` from an omitted field, so `pool: 0` reaching `< 1` validation rejected a
  config that should have used the default. Now `pool` `0`/omitted → default `3`; only a
  negative `pool` is rejected. Verified on the rc.13 desktop binary alongside the round_robin
  pool fill (`pool_tolerance: 0` tests only pool-many nodes; `> 0` tests all), config
  fail-fast, and live routing.

#### v1.14.0-lx.1-rc.13

**Pre-release.** Reworks `urltest` `round_robin` (SPEC 019 v2) to scale to large node lists
(hundreds–thousands) and exposes the rotation pool to clients. **Breaking** for the rc.11/12
`round_robin` shape — config moved under a `balancer` object; `least_test` (the default) is
untouched. Not yet device-verified.

* **Fixed-size rotation pool.** `round_robin` no longer rotates over *all* live nodes (which
  meant URL-testing every node each interval — unworkable at 1000 nodes). Instead it keeps a
  fixed pool of `balancer.pool` nodes (default 3) and rotates only within it. The pool is
  lazily health-checked: with `pool_tolerance: 0` (cheap mode) the core tests no more nodes
  than needed to keep the pool full of live nodes and then stops; with `pool_tolerance > 0`
  it tests all nodes and keeps the fastest, evicting a pool member only when an outsider beats
  it by more than the tolerance (ms). A dead pool node keeps its slot until a live replacement
  is found — the pool never empties. A dial error never changes the pool (the cause — dead
  node vs. dead destination vs. local network drop — is unknowable from one failure); only the
  health-check does.
* **New config shape.** Balancing options moved into a `balancer` object on `urltest`:
  `{ "mode": "round_robin", "balancer": { "pool": 3, "pool_tolerance": 0, "sticky_hash": ["process","domain"] } }`.
  `balancer` is only valid with `round_robin` (error otherwise); the upstream `tolerance`
  field is ignored in `round_robin` (warned). `sticky_hash` omitted → defaults to
  `["process","domain"]`; explicit `[]` disables stickiness.
* **Sticky via fixed slots (strict zero reconnects).** Stickiness now binds a flow's key to a
  fixed *slot index* (`slot[hash(key) % pool]`), not a node position. Because slot indices
  never move and a replacement takes the exact slot it evicts, a node that stays in its slot
  keeps **all** its keys when other slots churn — zero needless reconnects, zero per-key state
  (no table to grow or sweep). Replaces both rc.11 sticky mechanisms (`jumphash` over the live
  list — which broke on mid-list eviction — and `ttl_map`), which are removed.
* **`GetPool` RPC.** New `CommandClient.GetPool(groupTag)` returns the current pool — one
  `PoolSlot{slot, tag, delay}` per slot — so the client can show which N nodes are actually in
  rotation, with their delays, instead of the full config list. `delay` is `0` only for a
  dead/unmeasured node (a live sub-ms node is clamped to 1). A non-`round_robin` group returns
  an empty pool, not an error. Additive proto/libbox, behind `with_lx_command`.
* **`least_connection` dropped** from the roadmap: `round_robin` is statistically even, and
  per-node active-connection counting (with decrement-on-close, leak risk) was not worth its
  complexity.

#### v1.14.0-lx.1-rc.12

**Pre-release.** One UI-facing fix on top of rc.11's SPEC 019 load-balancing: the
`urltest` group now reports the node it actually dials during the cold-start window,
instead of showing blank. No data-path change.

* **`urltest` `Now()` cold-start fallback** (SPEC 019). Before the first URL-test fills
  the delay history, `selectedOutbound*` is still nil — but traffic already flows through
  the `Select()` fallback (the first usable outbound). Previously `Now()` returned `""` in
  that window, so the UI showed no server even though connections were live. `Now()` now
  falls through to `Select(tcp)`/`Select(udp)` and reports the same node the next
  `DialContext` will pick — the same source of truth the dial path uses, not a guess. Only
  `least_test` (the default) is affected; `round_robin`/`ttlmap` already reported the
  last-picked tag and are unchanged. (Note: when the process is not unloaded from memory —
  a fast config restart on Android — the in-memory history survives, so `Now()` shows the
  prior pick immediately with no warm-up; that's upstream behaviour.)

#### v1.14.0-lx.1-rc.11

**Pre-release.** Adds load-balancing to the `urltest` group (SPEC 019, live-verified on
5 vless nodes — see `SPECS/019-URLTEST_MODE_STICKY/TEST_REPORT.md`) and lands the SPEC 016
connections-map mutex. No data-path change for existing configs — `urltest` without `mode`
behaves exactly as before.

* **`urltest` gains a `mode`.** `least_test` (default, unchanged: pick the lowest-delay node)
  plus `round_robin` (rotate across the live nodes — those with a fresh URL-test result that
  support the network). Selection runs once per connection, so a UDP/QUIC session stays on one
  node; the existing health ticker is the single source of liveness; when nothing is live the
  first usable outbound is the fallback. `least_connection` is reserved (phase 2) and currently
  rejected at config time. Implemented as a separate branch in `DialContext`/`ListenPacket`
  (`protocol/group/urltest_balance_lx.go`) so the legacy `selectedOutbound*` cache path is
  untouched.
* **`sticky` binds one flow to one node.** Optional object `{mode, timeout, cap, hash}` for the
  balanced modes. `hash` selects key components (`process`, `domain`, `source_ip`, `dest_ip`,
  `dest_port`), concatenated in order; an absent component contributes `""`, and an all-empty
  key maps to a single fixed node so keyless flows never rotate. `mode` is `jumphash` (default,
  stateless consistent hash over the live set — adding/removing a node remaps only ~1/n of keys)
  or `ttlmap` (a `key→node` table with lazy + ticker eviction, a `2000`-entry LRU cap, and a
  `10m` TTL; a dead bound node re-pins to a survivor). `Now()` reports the last-picked tag in
  balanced modes.
* **SPEC 016 — `sync.Mutex` on `Connections`** (libbox `command_types.go`). The client-side
  connections accumulator raced its `connectionMap` across per-subscriber goroutines
  (`ApplyEvents` iterating while another writes → `fatal error: concurrent map iteration and map
  write` → process abort with ≥2 `CommandConnections` subscribers). Guarded all map/slice
  mutators; `FilterState` split into public-locks / private-body for non-reentrancy; `Iterator`
  returns a copy so the gomobile caller walks a snapshot, not a live slice. Verified with a
  writer-∥-3-readers race test.

#### v1.14.0-lx.1-rc.10

**Pre-release — not device-verified.** Adds the DNS server + outbound channel to the
DNS-query stream (SPEC 018, LxBox feedback) and gates event construction on an active
subscriber. Behind `with_lx_command`; no data-path change.

* **`DnsQuery` now carries `dnsServer` / `dnsServerType` / `outbound`.** A DNS rule selects a
  *server* (`dns/router.go` matchDNS by `action.Server`), not an outbound; the channel a query
  goes out through is the server's own detour, fixed at config time. `dnsServer` = the
  resolving transport's `Tag()`, `dnsServerType` its `Type()` (udp/tls/https/quic) — both
  available on every emit path because `transport` is the `Exchange` parameter. `outbound` is
  the server's detour tag, captured once at transport creation (`TransportAdapter.OutboundTag()`
  from `DialerOptions.Detour`); the server expands a selector tag to its live node via `Now()`
  when streaming to a subscriber (consistent with `Connection.Detour`, SPEC 017). Empty on
  cached/optimistic — the query never left the device.
* **Events are built only when a profiler is attached.** `dnstrack.Manager` now tracks live
  subscriptions; the emit sites check `HasSubscribers()` before constructing anything. Without
  an open `SubscribeDNSQueries` stream the DNS hot path does zero work — no event, no answers
  slice, no outbound lookup (previously every resolution built an event that was then dropped
  for lack of a listener). The selector `Now()` resolution thus never touches the hot path.
* Wire: additive `dnsServer`/`dnsServerType`/`outbound` on `DnsQueryEvent`; new `OutboundTag()`
  on the `DNSTransport` interface (satisfied by the embedded `TransportAdapter`, no per-transport
  change). libbox `DnsQuery.DNSServer`/`DNSServerType`/`Outbound()`. No client change needed for
  §180 — fields the client reads as soon as the core fills them.

#### v1.14.0-lx.1-rc.9

**Pre-release — not device-verified.** Fixes DNS-query attribution (LxBox §180-2: 0/119
events had a package) and the answer `rdata` format. SPEC 018; behind `with_lx_command`.

* **DNS queries now carry `ProcessInfo`.** On a TUN VPN, DNS is hijacked on a fast-path
  (`route/route.go` — TUN+DNS protocol returns before `matchRule`), and `searchProcessInfo`
  (which fills `metadata.ProcessInfo`) lives *inside* `matchRule`. So every fast-path DNS
  query reached the resolver — and the `SubscribeDNSQueries` emit — with a nil ProcessInfo,
  i.e. unattributed (the bulk of DNS on a VPN, especially UDP). Now `searchProcessInfo` is
  called before both fast-path hijacks (stream + packet). It's idempotent and cached
  (`findProcessInfoCached`), so the cost is one lookup per flow. This corrects SPEC 018's
  пункт 3, whose earlier "cached attribution is correct" claim was wrong — it checked the
  ctx was consistent inside `Exchange` but not that ProcessInfo was populated before it.
* **`DnsAnswer.rdata` is now the bare value.** It was the full RR string
  (`"google.com. 29 IN A 64.233.165.139"`) from `RR.String()`; now the header prefix is
  stripped so clients get `"64.233.165.139"` / the CNAME target directly, no last-field
  parsing. CNAME chain order unchanged.
* No proto/wire change; rc.7 contract intact. LxBox §180 needs no client change — both fixes
  populate fields the client already reads.

#### v1.14.0-lx.1-rc.8

**Pre-release — not device-verified.** Fixes SPEC 018 `SubscribeDNSQueries` returning
`Unimplemented` on device (LxBox §180) — the DNS stream never delivered a single event in
rc.7. Behind `with_lx_command`; no data-path change.

* **DNS query stream was dead in rc.7 — service-registry key mismatch.** `dnstrack.Manager`
  is registered with `service.MustRegisterPtr` (keys on `*dnstrack.Manager`), but both the
  server (`SubscribeDNSQueries`) and the emit sites (`dns/client_log.go`) read it with
  `service.FromContext[*dnstrack.Manager]`, which keys on `**dnstrack.Manager` — so the
  lookup always returned nil. Server-side that surfaced as `codes.Unimplemented "DNS query
  tracking not available"`; emit-side it silently dropped every event (double failure).
  Fixed all three readers to `service.PtrFromContext[dnstrack.Manager]`, the pair of
  `MustRegisterPtr` — exactly how `trafficManager` is resolved (`daemon/instance.go`).
  Verified: the manager now resolves to the same pointer box.go registered.
* No proto/wire change — rc.7's `DnsQueryEvent`/`SubscribeDNSQueries` contract is intact;
  this only fixes the core wiring so the stream actually starts. LxBox §180 needs no client
  change (subscription already in place, was catching the Unimplemented gracefully).

#### v1.14.0-lx.1-rc.7

**Pre-release — not device-verified.** Adds a structured, process-attributed DNS-query
stream (SPEC 018) so a client can observe DNS resolutions with app attribution, instead of
parsing the text log. New `SubscribeDNSQueries` RPC behind `with_lx_command`; no data-path
change.

* **`SubscribeDNSQueries` — live DNS-query stream with `processInfo`.** Hijacked DNS (the
  norm on an Android VPN) is answered before a connection becomes a traffic tracker, so DNS
  queries never appear in the connections stream — the only egress was the text log, which
  carries no package attribution. New `common/dnstrack` (a `Subscriber[QueryEvent]` mirror
  of `trafficcontrol`) emits one event per resolution from `dns/client.go`, attributed via
  `adapter.ContextFrom(ctx).ProcessInfo` (already populated by the router's process search,
  so cache-hits are attributed too, not just cache-misses).
* **Failures are first-class.** Timeout / loopback / rejected-cached / SERVFAIL-reject emit
  a `failed=true` event with `error` and `rcode=-1` (no response) — without this the stream
  would be blind to DNS failures, the primary "DNS is being throttled" signal. Successful
  resolutions carry `source` (exchanged/cached/optimistic/refreshed), `qtype`, `rcode`,
  `ttl`.
* **CNAME chains preserved.** With `includeAnswers` on the subscription, each event carries
  the full `response.Answer` in wire order — CNAME hops AND final A/AAAA, not filtered to
  IPs — so a client rebuilds the CNAME chain from one event. Off by default (size); the
  field exists in proto from v1 for later DNS↔TCP IP-attribution without a proto bump.
* Wire: `rpc SubscribeDNSQueries(SubscribeDNSQueriesRequest) returns (stream DnsQueryEvent)`
  plus `DnsAnswer` (additive); server stream mirrors `SubscribeConnections` (event-driven,
  no ticker); libbox `SubscribeDNSQueries(includeAnswers, handler) → DnsQuerySubscription`.
  Tag-less core answers `codes.Unimplemented` (graceful fallback). `Detour`/`Chain` and all
  other streams unchanged.
* Docs: `SPECS/018-DNS_QUERY_STREAM`.

#### v1.14.0-lx.1-rc.6

**Pre-release — not device-verified.** Adds the transport detour tail of a connection's
final outbound as a new connection field (SPEC 017), so the client can show the real
physical packet path. Additive proto field; `Chain` / Clash-API unchanged. **Also merges
upstream `v1.14.0-alpha.35`** (114 commits since alpha.33) — the lx layer rebased on top.

* **Merged upstream `testing` → `v1.14.0-alpha.35`.** Conflicts resolved keeping all lx
  patches: `box.go` observable gate (`needObservable`, the rc.3 Android-fatal fix),
  trimmed AAR build tags (no `with_clash_api` / `with_usbip`; keeps `with_lx_command` /
  `with_awg` / `with_xhttp`), the lx command-RPC block, and the new `detourList` field.
  AmneziaWG submodule re-graft (`wireguard-go` → `./submodules`, pinned `e5feca7`) was
  preserved against upstream's "Rebase wireguard-go to official". Dependency versions
  (`sing` 0.8.12, `sing-tun`, `sing-cloudflared`) taken from upstream. Generated `.pb.go`
  regenerated; `go build ./...` green, package tests pass. Notable upstream additions now
  in tree: TLS spoof, optimistic DNS cache, USB/IP service (build-tag-gated off for the
  AAR), hysteria2 realm, certificate CGO JNI bridge, oom-killer improvements.
* **Verify on device:** the trimmed AAR omits `with_usbip` by design — confirm no lx
  config references a usbip endpoint (a missing tag fails fast at runtime, no silent
  fallback). Also exercise the WG/AWG path (submodule + dependency churn) and the
  connection stream (`detourList`).

* **`Connection.Detour` — the detour tail `Chain` omits by design.** Upstream `chain`
  answers "how routing picked the final outbound" (selector groups + the chosen node) and
  stops there (`common/trafficcontrol/tracker.go`): its loop only unwinds `OutboundGroup`
  via `Now()` and breaks on the first non-group, so a node's own `detour` (e.g. a node
  detouring through WARP) never appears. That is by design, not a bug — `detour` is a
  transport detail, not a routing choice. New `Detour []string` on `TrackerMetadata`
  unwinds the final outbound's detour tail via `Dependencies()` (which for a non-group
  outbound is exactly its detour, `adapter/outbound/adapter.go`), descending into groups
  through `Now()` against the **same atomic snapshot** so a detour-into-a-group reflects
  the live selection. A `seen` guard prevents detour cycles.
* **Resolved in the core, not reassembled on the client.** Because a detour can point at a
  group whose active node changes at runtime, building the path client-side would mean
  stitching `chain` + `GetOutbounds` + `GetGroups` snapshots that can drift between calls.
  The core resolves it once at connection-creation time (consistent `Now()` across all
  groups); the per-tick `SubscribeConnections` stream just carries the ready field. Wire
  cost is +1 short tag list per connection (usually 1 element); no extra RPC or channel.
* Wire: `repeated string detourList = 23` added to the `Connection` proto message
  (additive — old clients ignore it); mapped in `connectionToProto`; surfaced on the
  libbox `Connection` as `Detour() StringIterator` next to `Chain()`. Order: final
  outbound → outward; full path from the node = `Chain().first ⊕ Detour()`.
* Docs: `SPECS/017-CONNECTION_DETOUR_CHAIN`.

#### v1.14.0-lx.1-rc.5

**Pre-release — not device-verified.** Fixes in-flight cancellation of the per-node
delay test (SPEC 015 §3.6). Behind `with_lx_command`; client/command-side only — no
data-path change.

* **`URLTestOutbound` now honours cancellation of the gRPC call.** The handler parented
  the delay test to the long-lived `boxService.ctx` instead of the gRPC per-call ctx, so
  a cancelled call could not reach the in-flight dial — the test outlived it and the only
  lever was tearing down the whole connection. Now parented to the call ctx (`testCtx :=
  ctx`): dropping the call aborts that single test at its `DialContext`/`client.Do`,
  before `C.TCPTimeout`, without touching other streams. This restores the granular
  per-node cancel the Clash API had implicitly via `r.Context()` (there was never a
  `cancelDelays` endpoint — the cancel lived in the per-request HTTP context).
* **Mass-cancel of a ping batch** is unblocked on the existing gomobile binding with no
  native-surface change: run the ping worker-pool on a *separate* `CommandClient` instance
  and call `Disconnect()` on it — its `cancel()` + `conn.Close()` reach the test ctx and
  kill the in-flight dials, while the main client's Connections/Groups streams stay up.
  No per-call cancel handle and no server-side batch RPC are added (see SPEC 015 §3.6/§5).
* Docs: SPEC 015 §3.6 (cancellation), SPEC 014 (#4240 was deleted upstream — switch the
  `box.go` seam-removal criterion from issue-status to upstream-code).

#### v1.14.0-lx.1-rc.4

**Pre-release — not device-verified.** Completes the command-protocol work (SPEC 015)
needed for the Clash-API → CommandClient migration. All behind `with_lx_command`.

* **`GetGroups` / `GetOutbounds` — unary pull-snapshots of outbound groups and the
  flat outbound/endpoint list.** The native CommandClient was push-only: groups arrived
  solely via the `SubscribeGroups` stream, whose initial snapshot is lost if the stream
  never opened (service not yet `STARTED` at subscribe) or broke. The client then had no
  cheap way to re-read group state — the main screen could stay empty (tunnel connected,
  traffic flowing, `groups=[]`). These two getters fetch the current snapshot on demand,
  Clash-`GET /proxies`-style, without recreating the whole client / tearing down other
  streams. Both are needed: `SubscribeGroups` covers only in-group nodes, whereas
  standalone outbounds and endpoints (WG/AWG/Tailscale) appear only in the flat list.
* **Single-node / empty groups no longer disappear.** `readGroups()` silently dropped
  any group with fewer than 2 items (upstream commit `5bc0dfa9`), hiding single-node
  selectors — a regression vs Clash, whose `/proxies` returned `group.All()` unfiltered.
  `readGroups()` is the single source feeding both the `SubscribeGroups` startup
  broadcast and the new `GetGroups`, so the fix covers both paths.

#### v1.14.0-lx.1-rc.3

**Pre-release — not device-verified.** Fixes a fatal Android start regression
introduced by the `with_clash_api` drop (`rc.1`).

* **Android start no longer fails with "clash api is not included in this build".**
  Upstream `box.go` forced `needClashAPI` whenever a `PlatformLogWriter` was set
  (always true on Android/libbox), because the Clash server used to be the only
  log/traffic observer. With `with_clash_api` dropped that turned every Android
  start into a fatal — even with no `clash_api` in the config. Split the concern
  (`// lx:` seam): the platform writer now requests *observability* (Observable
  log factory + connection/traffic tracker), served by the native CommandClient
  (`SubscribeLog` / `SubscribeConnections`), **not** the Clash server. Only an
  explicit `experimental.clash_api` block still creates the Clash server (and
  still fails fast without the tag). The daemon is already nil-safe to a missing
  Clash server, so Clash-mode degrades gracefully. Desktop was unaffected.

#### v1.14.0-lx.1-rc.2

**Pre-release — not device-verified.** Adds the SPEC 014 libbox command-protocol
extensions on top of `rc.1`; the §010 Android download-stall path is still pending
on-device re-verification, so this stays a `-rc` tag. Client/command-side only — no
data-path change.

* **Native `CommandClient` per-node delay test + rule-table snapshot** (`SPECS/014`).
  Two new RPCs restore, over the native libbox `CommandClient`, what upstream only
  exposed through the (now-dropped) Clash API:
    * **`URLTestOutbound`** — measures the latency of a single node (an outbound **or**
      a WG/AWG/Tailscale endpoint) with a caller-supplied URL and timeout, returning a
      synchronous `{delay, error}`. Unlike the group-level `URLTest` it never requires
      an `OutboundGroup`; mass-pinging stays a client-side worker pool. Errors travel in
      the response payload (not as a gRPC error), and `delay==0 && error==""` is a
      successful 0 ms test — parity with Clash `/proxies/{name}/delay`.
    * **`GetRules`** — a snapshot of the routing rule table, **route and DNS** rules,
      split by `isDNS`. Route fields match Clash `/rules`; DNS rules go beyond Clash,
      which never exposed them (needs a new `adapter.DNSRouter.Rules()` getter).
  Both handlers are gated by the **`with_lx_command`** build-tag (real handler vs a
  `codes.Unimplemented` stub twin, mirroring `started_service_usbip{,_stub}.go`); the
  tag is baked into the Android AAR (`build_libbox` `sharedTags`) and the desktop
  `LX_TAGS`. A tag-less build is behaviourally equivalent to upstream.
* **Pinned, reproducible proto regeneration** (`Makefile.lx`: `lx-proto` /
  `lx-proto-install`). The codegen plugins are pinned — `protoc-gen-go` v1.36.11
  (= go.mod) and `protoc-gen-go-grpc` v1.5.1 — so `*.pb.go` regenerates idempotently
  across a rebase instead of drifting on `@latest`. The `.proto` seam sits under a
  `// lx:` marker; the generated code carries no markers.

#### v1.14.0-lx.1-rc.1

**Pre-release — not device-verified.** First build on the upstream 1.14 base. The
WireGuard-endpoint GRO fix (§010) now lands at the submodule source on AmneziaWG
`v0.0.3` (no downstream guard), but the Android download-stall path has **not** been
re-verified on real hardware yet — hence the `-rc.1` tag. Promote to a plain
`v1.14.0-lx.1` tag once on-device verification passes.

* **Migrated onto upstream sing-box 1.14** (merge of `v1.14.0-alpha.33` into the lx
  layer + AmneziaWG `wireguard-go` submodule re-grafted on `v0.0.3`). Brings the full
  1.14 feature set: the native sing-box API service / remote control, the DNS rework
  (`evaluate` action + `match_response`, optimistic cache, `store_dns`,
  per-evaluation `ip_version`/`query_type`), native Apple/Windows TLS engines, TLS
  spoof, Hysteria2 BBR/NAT-traversal, and closed-connection history in the
  CommandClient connection tracker (1000 entries / 5 min). See upstream
  [changelog.md](../docs/changelog.md) for the per-alpha breakdown.
* **`with_clash_api` dropped from the Android AAR and the desktop `LX_TAGS`.** LxBox
  is moving to manage the core over the native libbox `CommandClient`
  (group / url-test / select / connections streams), so the Clash REST API is dead
  weight on the client. A config that references `experimental.clash_api` now fails
  fast (`clash api is not included in this build, rebuild with -tags with_clash_api`)
  rather than silently degrading. lx configs do not use it.
* **`lx-release.yml`: `-rc.N` / `-alpha.N` / `-beta.N` tags publish as pre-releases**
  (`gh release create --prerelease`), so an unverified build can never displace the
  stable `lx` release as "Latest".

#### v1.13.13-lx.15

* **`package_name_regex` route/DNS/headless rule item.** Backport of the upstream
  1.14 feature onto the stable 1.13.13 base — matches the Android package name by
  regular expression (e.g. `"package_name_regex": ["^com\\.termux.*"]`), the regex
  counterpart of the existing exact-match `package_name`. Works in route rules, DNS
  rules and rule-set headless rules. See `SPECS/013`.
* The full 1.14 migration is **deferred to v1.14.0 stable** (the feature exists only
  in 1.14-alpha upstream; a feasibility pass put the migration at ~1.5–2 days, the
  main cost being the AmneziaWG `wireguard-go` submodule rebase). `lx-rebase.yml`
  excludes alpha/beta/rc by design, so it will pick up 1.14 only once it is stable.

#### v1.13.13-lx.14

* **WireGuard-endpoint GRO split-brain on Android — fixed.** A WireGuard *endpoint*
  without a `detour` killed download throughput on Android (UDP_GRO was enabled, but
  the GRO receive path is linux-only — packets coalesced on send, never un-coalesced
  on receive). Fix gates `UDP_GRO` behind `!android` in the `wireguard-go` submodule
  (`conn/`). Device-verified on real hardware (download 0.44 → 20.7 Mbps). UDP/WG-only.
  See `SPECS/010`.

#### v1.13.13-lx.13

* `ip=quic`: **`ib` now drives a real browser TLS fingerprint.** `ib=chrome`/`firefox`
  build the ClientHello via uTLS (the lib Reality uses) — genuine browser JA3/JA4
  (Chrome 120 / Firefox 120 shape, ALPN h3, PQ key_share stripped to fit one Initial).
  `ib=""`/`curl` keep the generic device-proven ClientHello. Without the `with_utls`
  build tag, `ib` degrades gracefully to the generic CH.
* `ip=quic`: stays a **single** Initial. The brief two-Initial (i1+i2) experiment was
  reverted — two different DCIDs read as two abandoned connections, more anomalous to a
  DCID-tracking DPI, not less; realism comes from the ClientHello, not packet count.
* `ip=dns`: `id` is now **optional** — when absent, the QNAME is a generated
  pronounceable pseudo-domain (no IP, no `sip.`), removing the hardcoded-default
  signature. `id` is now required only for `quic`.
* `ip=sip`: rebuilt as an INVITE + matching `100 Trying` (one dialog, shared
  branch/tag/Call-ID/CSeq) across i1+i2. Still expected to be blocked on the WARP DPI
  (protocol-to-destination class); kept for other providers.
* Docs: dropped internal/AI-voice phrasing from the 009 spec & comments.

#### v1.13.13-lx.12

* **AmneziaWG masquerade (`id`/`ip`/`ib`) — `ip=quic` reworked for real DPI bypass.**
* `ip=quic`: out-of-order fragmented QUIC Initial (RFC 9001) — a realistic
  ClientHello (`id` = SNI) split across CRYPTO frames in a shuffled wire order
  (first frame offset≠0), so a line-rate DPI parses garbage and fails open.
  Replaces the device-blocked 1-RTT short header. **Device-proven on a real
  LTE/WARP DPI (~330 ms)** — the only profile that passes there.
* `ip=quic`: per-call randomized fragment layout (no fixed cross-user signature)
  plus robustness knobs (fragment/PING count, packet size).
* `ip=quic`: multi-packet — fills **both `i1` and `i2`** with two independent
  fragmented Initials, so the flow reads as a developing QUIC session.
  Device-verified to bring the WARP tunnel up with no latency regression.
* `ip=dns`/`stun`/`sip`: rebuilt into correct client-initiated requests (DNS query,
  WebRTC STUN Binding Request, SIP INVITE+SDP with pseudo names). These time out on
  the WARP DPI (it blocks raw DNS/STUN/SIP to a datacenter IP as a protocol class),
  so they are kept for other providers whose DPI only checks packet well-formedness.
* `id` is required for `quic`/`dns` (SNI / QNAME), optional for `sip` (pseudo-host
  generated when absent) and `stun`.
* No submodule changes. See `SPECS/009-WIRESOCK_MASQUERADE_PROFILES`.

#### v1.13.13-lx.11

* AmneziaWG masquerade `id`/`ip`/`ib` (009): declarative WireSock-style sugar over
  `I1` for quic/dns/stun/sip. Live-verified (tunnel + traffic). First release of the
  feature; `ip=quic` later reworked in lx.12.

---

Older releases of the `1.13.13` line (`v1.13.13-lx.1` … `v1.13.13-lx.10`; the
`-lx.2` tag was never cut) predate this changelog and are not documented here —
see the git history and `SPECS/TASKS/` reports of that period.
