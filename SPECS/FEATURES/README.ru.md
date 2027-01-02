# FEATURES — фичи sing-box-lx

> 🌐 English version: **[README.md](README.md)**.

Крупные блоки работы форка. Фича описывает текущее состояние предметной области целиком,
поверх всех задач, которые её строили; задачи — в [../TASKS/](../TASKS/).

Форк дорабатывает продукт SagerNet, поэтому фичи здесь двух родов: продуктовые (то, что
пользователь видит в конфиге) и процессные (постоянная работа, без которой форк не живёт:
чинить за апстримом, синхронизироваться с ним, собирать, проверять себя, исследовать, беречь root).

Под каждой фичей: что она такое, её build-tag и все задачи, которые её строили, по строке на
задачу. Ссылка задачи ведёт на её `SPEC.md`. Задача, слитая в сводную, ведёт на свою запись
в `HISTORY.md` сводной и стоит под ней. Задача с двумя ролями числится в обеих фичах.

## Оглавление

- [Продуктовые фичи](#продуктовые-фичи)
  - [002 XHTTP](#002-xhttp)
  - [003 AWG](#003-awg)
  - [006 OBSERVABILITY](#006-observability)
  - [007 URLTEST_BALANCE](#007-urltest_balance)
  - [008 ENERGY](#008-energy)
  - [009 MASQUE_WARP](#009-masque_warp)
  - [012 VLESS_ENCRYPTION](#012-vless_encryption)
  - [013 DNS_GROUP](#013-dns_group)
  - [014 LXD_DAEMON](#014-lxd_daemon)
  - [015 CHAIN](#015-chain)
  - [016 SNIFF](#016-sniff)
  - [017 REALITY](#017-reality)
  - [018 TRUSTTUNNEL](#018-trusttunnel)
  - [019 SNIFF_GUARD](#019-sniff_guard)
  - [020 IMPAIR](#020-impair)
  - [021 PLUGINS](#021-plugins)
  - [023 FAST_FAIL](#023-fast_fail)
- [Процессные фичи](#процессные-фичи)
  - [001 BUILD_CI_CD](#001-build_ci_cd)
  - [004 HOTFIXES](#004-hotfixes)
  - [005 UPSTREAM_SYNC](#005-upstream_sync)
  - [010 AUDITS](#010-audits)
  - [011 RESEARCH](#011-research)
  - [022 SECURITY](#022-security)
- [Шаблон продуктовой фичи](#шаблон-продуктовой-фичи)
- [Соглашения](#соглашения)

## Продуктовые фичи

### [002 XHTTP](002-XHTTP/FEATURE.ru.md)

Транспорт XHTTP из Xray для VLESS и VMess: туннель идёт внутри обычных HTTP-запросов, режимы
`packet-up`, `stream-one` и `auto`, obfs и переиспользование соединений через `xmux`.
Build-tag: `with_xhttp`.

- [002 клиентский транспорт XHTTP](../TASKS/002-XHTTP_CLIENT_TRANSPORT/SPEC.ru.md) — клиентская половина XHTTP против Xray с размещением uplink-данных; проверена на живых узлах 3x-ui и на нодах подписки.
- [011 нисходящий поток stream-one](../TASKS/011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.ru.md) — `vless + reality + xhttp` с `mode: auto` не работал: `stream-one` слал ID сессии, а Xray роутит `stream-one` только без него.
- [042 gRPC Content-Type у потоковых запросов](../TASKS/042-XHTTP_STREAM_GRPC_CONTENT_TYPE/SPEC.ru.md) — потоковые запросы несут `Content-Type: application/grpc`, как у Xray, и опция `no_grpc_header` стала действующей.
- [043 префикс пути stream-one](../TASKS/043-XHTTP_STREAM_ONE_PATH_PREFIX/SPEC.ru.md) — корень жалобы «XHTTP-ноды подписки мертвы»: сервер отвечает 404 на путь без завершающего слэша, а `stream-one` его срезал.
- [059 переиспользование соединений XMUX](../TASKS/059-XHTTP_XMUX/SPEC.ru.md) — переиспользование HTTP-соединений по секции `xmux`, совместимо с Xray: пул с вытеснением по четырём критериям и отложенное закрытие при живых потоках.
- [061 взаимное ожидание дайла и download](../TASKS/061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.ru.md) — дайл `packet-up` и `stream-up` ждал ответ download, а сервер ждал первого uplink-пакета; соединение теперь отдаётся вызывающему сразу.
- [076 предохранитель XMUX](../TASKS/076-XHTTP_XMUX_BREAKER/SPEC.ru.md) — защита пула `xmux` от шторма переподключений: три отказа подряд вытесняют соединение, открытие транспорта отступает до 3 с.
- [077 контракт dial-контекста](../TASKS/077-XHTTP_DIAL_CTX_CONTRACT/SPEC.ru.md) — DNS-серверы с `detour` через XHTTP падали с `context canceled`: контекст дайла слушался и после возврата из `DialContext`.
- [082 утечка типа `http2.StreamError`](../TASKS/082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.ru.md) — транспортные соединения отдавали наверх `http2.StreamError`, HTTP/2-клиент принимал её за ошибку своего стрима и крутил цикл чтения на 100 % CPU до перезапуска.
- [094 своё закрытие — не сбой](../TASKS/094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.ru.md) — предохранитель `xmux` считал сбоем наш же `Close()` и вытеснял здоровые соединения, а лог забивался ошибками.
- [104 паритет версий HTTP](../TASKS/104-XHTTP_HTTP_VERSION_PARITY/SPEC.ru.md) — версия HTTP выбирается по правилу Xray по `tls.alpn`: HTTP/3 поверх QUIC для `["h3"]`, HTTP/1.1 для `["http/1.1"]` и без TLS, HTTP/2 под REALITY.
- [119 query в `path`](../TASKS/119-XHTTP_PATH_QUERY/SPEC.ru.md) — `?query` в `path` отделяется, как у Xray, и релеи на Cloudflare Worker получают свои параметры вместо 502.
- [141 пайплайн packet-up](../TASKS/141-XHTTP_PACKET_UP_PIPELINE/SPEC.ru.md) — `packet-up` больше не ждёт ответа на каждый upload-POST перед следующей записью и склеивает мелкие записи, как Xray.
- [142 аудит клиента](../TASKS/142-XHTTP_CLIENT_AUDIT/SPEC.ru.md) — инспекция клиента против Xray, которая нашла и починила шесть расхождений.
- [213 паддинг XHTTP из X](../TASKS/213-XHTTP_PADDING_X/SPEC.ru.md) — серверы, которые проверяют символ паддинга, отвечали на наши нули `400`; теперь паддинг и `Referer` с ним как у Xray. Проверено тестами, на живом сервере — нет.
- [216 ответ посреди отправки](../TASKS/216-XHTTP_UPLOAD_409/SPEC.ru.md) — сайт, который отказал в большой загрузке и закрыл соединение, терял свой ответ; теперь он доходит целиком. Проверено на стенде с сервером Xray и с сервером, который отвечает `409`.
- [220 пределы полей](../TASKS/220-OPTION_LIMITS/SPEC.ru.md) — слишком большое число в поле приводится к пределу, конфиг загружается; `rewrite` цепочки не меняет адрес, учётные данные и проверку сервера.

### [003 AWG](003-AWG/FEATURE.ru.md)

AmneziaWG 2.0 и 3.x: WireGuard-endpoint, чьи пакеты не похожи на WireGuard, с полным
клиентским паритетом с amneziawg-go v3.1 (16 из 16 параметров AWG2 и 9 ключей AWG3) и профилями
маскировки `id`, `ip` и `ib`. Build-tag: `with_awg`.

- [003 клиентский endpoint AmneziaWG 2.0](../TASKS/003-AWG2_CLIENT_ENDPOINT/SPEC.ru.md) — endpoint AWG 2.0 (`Jc`/`Jmin`/`Jmax`, `S1`–`S4`, `H1`–`H4`, `I1`–`I5`) слоем вокруг модуля WireGuard, проверен живым AWG2-сервером.
- [005 диапазонные magic-заголовки](../TASKS/005-AWG2_RANGED_MAGIC_HEADERS/SPEC.ru.md) — `H1`–`H4` принимают диапазоны `"N-M"` из awg2-экспортов.
- [007 guard AWG поверх WireGuard](../TASKS/007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.ru.md) — guard от зависания AWG поверх WireGuard, снят в lx.11, когда re-graft с фиксами [025](../TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.ru.md) и [026](../TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.ru.md) заставил связку нести трафик.
- [008 проверка junk-параметров](../TASKS/008-AWG_JUNK_PARAM_VALIDATION/SPEC.ru.md) — `jmin > jmax` паниковал в timer-горутине; такие значения теперь отвергаются на `check` и на старте.
- [009 профили маскировки в стиле WireSock](../TASKS/009-WIRESOCK_MASQUERADE_PROFILES/SPEC.ru.md) — профили `id`, `ip` и `ib` над `I1`, в том числе свежая приманка QUIC Initial перед каждым хендшейком и пресеты Chrome и Firefox.
- [025 выход паддинга за буфер](../TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.ru.md) — `s4 > 0` писал за границу исходящего буфера и ронял процесс на первом пакете данных; рядом починены четыре дефекта того же вида.
- [026 magic против reserved-байтов](../TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.ru.md) — обнуление reserved-байтов WARP на каждом принятом пакете затирало AWG magic при `s1`, `s2` или `s4` меньше 4, и узел не вставал.
- [031 сверка паритета и AdvancedSecurity](../TASKS/031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.ru.md) — сверка с `amneziawg-tools` подтвердила полный паритет; `AdvancedSecurity` оказалось серверным полем.
- [080 защита заголовков и тайминги AWG 3](../TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.ru.md) — AmneziaWG 3.0 и 3.1: шифрование заголовка, паддинг содержимого, случайные хвосты, отключение cookie, диапазонные тайминги и keepalive.
- [081 сначала receiver index](../TASKS/081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.ru.md) — пакет данных с нашим живым receiver index классифицируется как transport раньше кандидатов в хендшейк, и пакеты совпадающих размеров больше не теряются.
- [101 шум в логе при повторе без GSO](../TASKS/101-WG_HANDSHAKE_GSO_RETRY_LOG_NOISE/SPEC.ru.md) — пути хендшейка больше не пишут пугающий ERROR, когда bind уже переотправил пакет без GSO.
- [112 запас в буфере для прямого пути Tailscale](../TASKS/112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.ru.md) — графт AWG убрал 8 байт запаса, которые нужны Tailscale на прямом UDP-пути: пиры были видны, но недостижимы; запас возвращён.
- [153 маскировка AWG через detour](../TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.ru.md) — AWG-endpoint с `ip=quic` через `detour` на VLESS у Xray не поднимался: QUIC-сниффер Xray уводил всю ассоциацию на SNI приманки.
- [209 счётчик `<c>`](../TASKS/209-AWG_COUNTER_TAG/SPEC.ru.md) — тег AmneziaWG 1.5, который amneziawg-go убрал, а в живых подписках он остался; узел с ним теперь загружается.

### [006 OBSERVABILITY](006-OBSERVABILITY/FEATURE.ru.md)

Канал управления и наблюдения для UI через нативный gRPC libbox вместо REST-интерфейса Clash:
дополнительные RPC, `detourList` соединения, поток DNS-запросов, HTTP-пробник узла, статус
endpoint'ов и счётчики срабатываний правил. Build-tag: `with_lx_command`.

- [014 переезд с Clash API на CommandClient](../TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.ru.md) — LxBox на Android перешёл с REST-интерфейса Clash на нативный gRPC-канал libbox, а AAR-сборка лишилась `with_clash_api`.
- [015 расширения RPC command-протокола](../TASKS/015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.ru.md) — единый дом доработок, доведших нативный CommandClient до того, что нужно UI LxBox.
- [016 мьютекс карты соединений](../TASKS/016-CONNECTIONS_MAP_MUTEX/SPEC.ru.md) — мьютекс для карты соединений, которая гонялась в `ApplyEvents`, `Filter` и `Iterator`.
- [017 `detourList` соединения](../TASKS/017-CONNECTION_DETOUR_CHAIN/SPEC.ru.md) — соединение отдаёт `detour`-хвост своего outbound отдельным полем `detourList`, потому что `chain` показывает только путь маршрутизации.
- [018 поток DNS-запросов](../TASKS/018-DNS_QUERY_STREAM/SPEC.ru.md) — структурированный живой поток DNS-запросов через command-мультиплекс.
- [035 наблюдаемость DNS-группы](../TASKS/035-DNS_GROUP_OBSERVABILITY/SPEC.ru.md) — трасса и состояние DNS-группы в наблюдаемости: `fanned`, `survival` и state-RPC.
- [037 GetRunningConfig](../TASKS/037-RUNNING_CONFIG_RPC/SPEC.ru.md) — канонический JSON, из которого реально построен box после override'ов: приложение видит, совпадает ли его профиль с ядром.
- [038 string-возврат gomobile убивает ядро](../TASKS/038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.ru.md) — метод libbox с голым `string` в возврате ронял ядро на android/arm64; такие возвраты теперь объекты, и reflection-страж стережёт весь `CommandClient`.
- [058 GetURLViaOutbound](../TASKS/058-GET_URL_VIA_OUTBOUND/SPEC.ru.md) — HTTP GET через outbound или endpoint по тегу с телом ответа: exit-IP, гео, проверка WARP.
- [099 паника на nil-адресе naive в GetURL](../TASKS/099-GETURL_NAIVE_NIL_REMOTEADDR_PANIC/SPEC.ru.md) — пробник ронял приложение на naive-узле, чьё соединение отдаёт nil вместо адреса; поле теперь остаётся пустым.
- [114 статус пиров WireGuard](../TASKS/114-WG_PEER_STATUS/SPEC.ru.md) — сводная задача: `GetWireGuardStatus(tag)` с состоянием пиров WG и AWG и их сессий.
  - [145 статус сессии пира](../TASKS/114-WG_PEER_STATUS/HISTORY.md#task-145) — после тумблера, пробуждения или паузы сети карточка пира показывала хендшейк уничтоженной сессии.
- [115 путь к пиру Tailscale](../TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.ru.md) — `GetTailscaleStatus(tag)` показывает путь, который Tailscale выбрал к каждому пиру: напрямую, peer relay, DERP или никакой.
- [139 StartConnectionTest](../TASKS/139-CONNECTION_TEST/SPEC.ru.md) — активная проверка соединения: запрос через весь пайплайн ядра от имени источника, с трассой стадий и корневой причиной отказа.
- [148 OOM-killer по памяти рантайма](../TASKS/148-OOM_KILLER_RUNTIME_MEMORY/SPEC.ru.md) — в LxBox ядро делит процесс с приложением, а лимит памяти сравнивался с RSS всего процесса; флаг теперь заставляет мерить память самого ядра.
- [149 вход Tailscale](../TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.ru.md) — `TailscaleLogin(tag, authKey)` повторяет вход на живом узле, и выпавший узел получает новый ключ без перезапуска сервиса.
- [167 счётчики срабатываний правил](../TASKS/167-RULE_MATCH_COUNTERS/SPEC.ru.md) — ядро считает совпадения каждой записи `route.rules` и `dns.rules`, а для правил маршрутизации — их трафик, для вкладки Rules в LxBox.
- [172 RPC ClearDNSCache](../TASKS/172-CLEAR_DNS_CACHE_RPC/SPEC.ru.md) — RPC очистки DNS-кэша в режиме демона, где у лаунчера нет `clash_api`.
- [174 просмотр набора правил](../TASKS/174-RULE_SET_INSPECT/SPEC.ru.md) — `InspectRuleSet` в libbox отдаёт счётчики по видам условий и обрезанное дерево набора правил для окна просмотра, не загружая его в память второй раз.
- [189 отказанные соединения](../TASKS/189-REFUSED_CONNECTIONS/SPEC.ru.md) — ядро запоминает, чему отказало правило `reject`, и отдаёт клиентам в потоке соединений.
- [192 строка лога объектом](../TASKS/192-PLATFORM_LOG_ENTRY/SPEC.ru.md) — программа, которая встраивает ядро, и каждый клиент `SubscribeLog` получают строку лога отдельными значениями: время, уровень, тег, номер соединения и текст.
- [203 состояние туннеля MASQUE](../TASKS/203-MASQUE_STATUS/SPEC.ru.md) — `GetMasqueStatus(tag)` говорит, поднят ли туннель узла WARP, по какой версии HTTP и почему не удалась последняя попытка.

### [007 URLTEST_BALANCE](007-URLTEST_BALANCE/FEATURE.ru.md)

Три режима группы `urltest` вместо «всё в самый быстрый узел»: `fastest` с реакцией на отказы
боевых соединений, `balancer` с распределением нагрузки по пулу узлов и sticky-слотами
и `failover` по порядку списка. Build-tag нет; состояние пула для UI требует `with_lx_command`.

- [019 URLTEST](../TASKS/019-URLTEST/SPEC.ru.md) — сводная задача области: режимы `urltest`, общий слой проверок, формальные [ALGORITHM.md](../TASKS/019-URLTEST/ALGORITHM.ru.md) и [ALGORITHM_BALANCER.md](../TASKS/019-URLTEST/ALGORITHM_BALANCER.ru.md).
  - [054 штраф и вторая попытка в `fastest`](../TASKS/019-URLTEST/HISTORY.md#task-054) — `fastest` реагирует на ошибки открытия боевых соединений: ещё одна попытка через другой узел и штраф первому.
  - [116 режим failover](../TASKS/019-URLTEST/HISTORY.md#task-116) — `passive_check` склеивал энергетическую ручку с политикой выбора; его удалили, а удержание рабочего узла стало явным режимом.
  - [125 пропуск тика проверок](../TASKS/019-URLTEST/HISTORY.md#task-125) — `urltest` проверял узлы раз в два интервала вместо одного; исправлено во всех режимах.
  - [126 деградация в failover](../TASKS/019-URLTEST/HISTORY.md#task-126) — `failover` уходил с удерживаемого узла, если тот больше чем вдвое медленнее лучшего соседа; [168](../TASKS/019-URLTEST/HISTORY.md#task-168) сняла правило: узел, который отвечает, считается живым.
  - [138 balancer обходит мёртвый слот](../TASKS/019-URLTEST/HISTORY.md#task-138) — `round_robin` (теперь `balancer`) больше не шлёт новые соединения в слот, чей узел провалил последнюю пробу.
  - [168 политики режимов](../TASKS/019-URLTEST/HISTORY.md#task-168) — режимы стали `fastest`, `balancer` и `failover` по порядку списка: основные серверы по порядку, резерв — только когда все упали.

### [008 ENERGY](008-ENERGY/FEATURE.ru.md)

Простаивающие WireGuard- и AmneziaWG-endpoint'ы засыпают: сокеты закрываются, таймеры
стоят, и телефон меньше греется и тратит батарею. Build-tag: `with_lx_idle_suspend` (только мобильные сборки).

- [020 idle-suspend](../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) — WG- или AWG-endpoint, недостижимый из активного дерева маршрутизации и простаивающий дольше порога, гасится и просыпается на следующем дайле через него.
- [041 rebind после отказа WG-хендшейка](../TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md) — WG- или AWG-узел, потерявший путь за время сна, переоткрывает сокет и запускает хендшейк заново.
- [096 пул движков naive](../TASKS/096-NAIVE_ENGINE_POOL/SPEC.ru.md) — черновик в ожидании: каждый naive-outbound поднимает свой движок Cronet, задача взвешивает общий движок, ленивый старт и сон.
- [097 ленивая сборка WG-устройства](../TASKS/097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md) — WG- и AWG-endpoint'ы стартуют разобранными и собирают устройство на первом дайле, с потолком одновременно собранных.
- [098 корневой блок конфига `lx`](../TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.ru.md) — корневой блок `lx` держит все глобальные ручки форка по подсистемам: `lx.wg`, `lx.masque`, `lx.trusttunnel`, `lx.detour`, `lx.sniff_guard`, `lx.fast_fail`, `lx.impair_profiles`.
- [106 тумблер WG-endpoint'а](../TASKS/106-WG_ENDPOINT_TOGGLE/SPEC.ru.md) — ручное выключение и включение WG- или AWG-endpoint'а по gRPC `SetEndpointEnabled`; выключенный спит и отвергает дайлы.
- [158 буферы пакетов в очереди WG](../TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.ru.md) — на линии 1.14 `lx.wg.buffers` задаёт, сколько буферов приёма по 64 КБ держит туннель; на 1.15 пакет занимает буфер по своему размеру, и блок ничего не делает.
- [210 нижний узел цепочки WG](../TASKS/210-WG_CHAIN_LOWER_NODE_SLEEP/SPEC.ru.md) — WG- или AWG-узел не засыпает, пока над ним не спит другой WG- или AWG-узел: первый сайт после тишины висел около 15 с.

### [009 MASQUE_WARP](009-MASQUE_WARP/FEATURE.ru.md)

Туннель CONNECT-IP ([RFC 9484](https://www.rfc-editor.org/rfc/rfc9484)), который несёт IP-пакеты
внутри HTTP/3 или HTTP/2, в основном для Cloudflare WARP. Туннель — апстримный endpoint
`masque-client`; фича добавляет короткую форму конфига для WARP и сон по простою. Собственный
outbound `masque` удалён, задачи о нём ниже остаются как история. Своего build-tag нет;
для HTTP/3 нужен `with_quic`.

- [021 outbound MASQUE CONNECT-IP](../TASKS/021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.ru.md) — сам outbound поверх HTTP/3 и HTTP/2 с профилем Cloudflare WARP.
- [062 схема конфига MASQUE](../TASKS/062-MASQUE_CONFIG_SCHEMA/SPEC.ru.md) — сводная задача: схема конфига `masque` (`vhttp`, блок `tls`, алиасы).
  - [131 снятие старого `network`](../TASKS/062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-131) — `network` больше не читается как версия HTTP, конфиг с ним отвергается.
- [074 `vhttp: auto`](../TASKS/074-MASQUE_VHTTP_AUTO/SPEC.ru.md) — HTTP/3 с откатом на HTTP/2 через 3 с без ответа, потому что за частью промежуточных узлов QUIC до WARP глох; победивший режим запоминается.
- [091 проверка конфига tuic и masque](../TASKS/091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.ru.md) — опечатка в `tuic.udp_relay_mode` теперь ошибка, а `masque` сначала сообщает об отсутствии `uri`.
- [098 корневой блок конфига `lx`](../TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.ru.md) — `lx.masque.idle_timeout` — одно окно простоя на все endpoint'ы `masque-client`, и `lx.masque.receive_queue` — размер их очереди приёма по HTTP/3.
- [107 сравнение с апстримом 1.15](../TASKS/107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.ru.md) — исследование: апстрим 1.15 добавил `masque-client` и `masque-server` по тем же путям; его клиент не работает с WARP без трёх швов.
- [108 ожидания без предела](../TASKS/108-MASQUE_UNBOUNDED_WAITS/SPEC.ru.md) — починены три зависания без ошибки: запомненный h2 не возвращался к h3, закрытие зависшего h2-туннеля ждало таймаута TCP, ответ на CONNECT-IP по h3 ждали без контекста дайла.
- [110 MASQUE на апстримном транспорте](../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md) — на линии 1.15 MASQUE работает на апстримном endpoint `masque-client` с ключами форка `profile`, `private_key` и `public_key`.
- [120 выравнивание MTU](../TASKS/120-MTU_ALIGN/SPEC.ru.md) — QUIC-прокси поверх `masque-client` получает размер пакета под MTU туннеля, и WARP не теряет внутренние IPv6-фрагменты; см. CHAIN.
- [121 окно памяти h2 в `auto`](../TASKS/121-MASQUE_AUTO_MEMORY_TTL/SPEC.ru.md) — один случайный сбой h3 больше не привязывает узел к h2 до рестарта: память h2 — окно времени, которое растёт ступенями.
- [137 утечка drainH3](../TASKS/137-MASQUE_DRAINH3_LEAK/SPEC.ru.md) — каждый apply в `lxd` оставлял старый box живым, и через несколько дней демон на роутере съедал оба ядра процессора без трафика.
- [146 зависание Close на дедлайне detour](../TASKS/146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.ru.md) — `Box.Close` висел за h3-дайлом через `detour`, чьё соединение отвергало дедлайны чтения.
- [150 крупная QUIC-датаграмма через detour](../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.ru.md) — зонды path MTU от WARP больше пути через релей за секунды убивали h3 через релеи `[BL]`; крупные датаграммы теперь усекаются, как это делает ядро ОС.
- [152 внутренняя подложка сессий туннеля](../TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.ru.md) — сессии `masque`, `trusttunnel`, `hysteria2` и `tuic` больше не принадлежат первому пользовательскому соединению, и смена узла в их `detour` больше не требует ручного перезапуска.
- [153 маскировка AWG через detour](../TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.ru.md) — тот же QUIC-сниффинг Xray, что ломал AWG `ip=quic` через VLESS-`detour`; см. AWG.
- [196 предел MTU по HTTP/3](../TASKS/196-MASQUE_H3_MTU_LIMIT/SPEC.ru.md) — только линия 1.15: `masque-client` по HTTP/3 с большим `mtu` молча терял крупные пакеты; теперь по HTTP/3 его MTU не выше 1408.
- [197 закачки по IPv6 через WARP на узком пути](../TASKS/197-MASQUE_PATH_PROBE/SPEC.ru.md) — по HTTP/3 узел просит у серверов меньшие сегменты TCP, пока не узнает, что путь широкий.
- [199 HTTP/3 после смены сети](../TASKS/199-MASQUE_RESTART_VERSION_MARKS/SPEC.ru.md) — смена сети забывает прошлый отказ HTTP/3 до переподключения; см. HOTFIXES.
- [204 открытие туннеля WARP через другой узел](../TASKS/204-MASQUE_HANDSHAKE_DETOUR/SPEC.ru.md) — с `handshake.detour` страна выхода — страна другого узла, а трафик идёт напрямую; только линия 1.15, выпущено с `v1.15.0-lx.1-rc.10`.
- [221 узел MASQUE после сна телефона](../TASKS/221-MASQUE_PAUSE_CUT/SPEC.ru.md) — после неудачных попыток узел до минуты отказывал соединениям; теперь соединение сразу начинает следующую попытку. Туннель, умерший во сне, открывается заново через 3 с без ответа. В релизах с `v1.15.0-lx.1-rc.18`, проверка после сна — с `v1.15.0-lx.1-rc.19`. Проверено тестами; только линия 1.15.
- [211 формат официального клиента WARP](../TASKS/211-WARP_PROFILE/SPEC.ru.md) — `profile: cloudflare` у endpoint'а `wireguard`: открытые соединения через WARP переживают смену сети в пределах одного дата-центра; только линия 1.15, в релизах с `v1.15.0-lx.1-rc.15`.

### [012 VLESS_ENCRYPTION](012-VLESS_ENCRYPTION/FEATURE.ru.md)

Постквантовый слой шифрования `mlkem768x25519plus` внутри VLESS: трафик, записанный
сегодня, не вскроет квантовый компьютер завтра. Выпущено в `v1.14.0-lx.18`,
проверено на устройствах. Build-tag нет.

- [032 клиент VLESS Encryption](../TASKS/032-VLESS_ENCRYPTION_MLKEM768/SPEC.ru.md) — клиентская сторона `encryption: mlkem768x25519plus…`, портирована из `starifly/sing-box`; сервер не брали.
- [105 Vision поверх VLESS-шифрования](../TASKS/105-VISION_OVER_VLESS_ENCRYPTION/SPEC.ru.md) — `flow: xtls-rprx-vision` вместе с VLESS-шифрованием падал; соединение шифрования теперь известно Vision, как в Xray.

### [013 DNS_GROUP](013-DNS_GROUP/FEATURE.ru.md)

Группа DNS-серверов в режиме `stable`, `fastest` или `parallel` на TTL-модели: сбой одного
сервера больше не роняет резолв; трасса и состояние в наблюдаемости, а ключ `hosts` отвечает на
локальные имена раньше сетевых серверов. Build-tag нет; состояние группы для UI требует
`with_lx_command`.

- [033 DNS-сервер типа group](../TASKS/033-DNS_GROUP_SERVER/SPEC.ru.md) — тип DNS-сервера `group`: TTL-записи ошибок и побед, веер по чистым серверам, анти-шторм и single-flight выборов.
- [035 наблюдаемость DNS-группы](../TASKS/035-DNS_GROUP_OBSERVABILITY/SPEC.ru.md) — трасса и состояние группы: `fanned`, `survival` и state-RPC.
- [143 оверлей hosts](../TASKS/143-DNS_GROUP_HOSTS_OVERLAY/SPEC.ru.md) — локальные имена из `hosts` доходят и до адресов серверов outbound и endpoint, которые резолвятся через `domain_resolver` мимо DNS-правил.

### [014 LXD_DAEMON](014-LXD_DAEMON/FEATURE.ru.md)

Headless-демон `sing-box lxd`: ядро in-process за каналом, который переживает перезагрузку
(gRPC и admin-REST на одном порту), apply с автооткатом на last-good, mTLS с регистрацией
клиентов, системная служба, хранилище файловых ресурсов, диагностика и телеметрия хоста.
Build-tag: `with_lxd`.

- [055 скелет демона](../TASKS/055-LXD_DAEMON_SKELETON/SPEC.ru.md) — ядро in-process за gRPC-каналом `StartedService`; SIGHUP подменяет box, битый конфиг оставляет демон в FATAL с живым каналом.
- [056 apply и откат](../TASKS/056-LXD_APPLY_ROLLBACK/SPEC.ru.md) — admin-плоскость на том же порту: `POST /admin/apply` проверяет конфиг, подменяет инстанс и откатывается на last-good, если Start упал.
- [057 mTLS и системная служба](../TASKS/057-LXD_MTLS_SERVICE/SPEC.ru.md) — демон сам себе CA, клиент регистрируется одноразовым кодом из приглашения, демон ставится системной службой.
- [063 хранилище ресурсов](../TASKS/063-LXD_RESOURCE_STORE/SPEC.ru.md) — REST-CRUD над файловыми ресурсами конфига (`.srs`, geo-базы) по имени с sha256.
- [065 наблюдаемость демона](../TASKS/065-LXD_OBSERVABILITY_PLANE/SPEC.ru.md) — диагностика самого демона за тем же mTLS: память, статистика, логи и pprof.
- [066 опознание клиентов](../TASKS/066-LXD_CLIENT_IDENTITY/SPEC.ru.md) — справочник «IP → устройство» для инспектора (имя, MAC, SSID, интерфейс) с лейблами оператора.
- [067 разделение build-тегов](../TASKS/067-LXD_BUILD_TAG_SPLIT/SPEC.ru.md) — `with_lx_command` теперь гейтит только RPC, а `with_lxd` — демон, и сборка для Windows 7 несёт RPC без демона.
- [068 телеметрия хоста](../TASKS/068-LXD_HOST_TELEMETRY/SPEC.ru.md) — `GET /admin/host`: процессор, память, термозоны, диски, дескрипторы и счётчики интерфейсов.
- [100 бинарь во владении root](../TASKS/100-LXD_ROOT_OWNED_BINARY/SPEC.ru.md) — служба на macOS исполняла бинарь от root по пути, доступному пользователю на запись; теперь она исполняет копию во владении root.
- [103 служба Windows](../TASKS/103-LXD_WINDOWS_SERVICE/SPEC.ru.md) — `lxd` как служба Windows, которая исполняет защищённую копию в Program Files.
- [124 создание каталога исполнения](../TASKS/124-LXD_DEFAULT_EXEC_DIR_CREATE/SPEC.ru.md) — на чистой macOS нет `/Library/PrivilegedHelperTools`, и установка службы падала; install и copy теперь создают его сами.
- [127 платформа в `/admin/info`](../TASKS/127-LXD_INFO_PLATFORM/SPEC.ru.md) — демон сообщает ОС, архитектуру, релизный ассет и init-систему, и лаунчер больше не спрашивает пользователя.
- [128 именованные команды](../TASKS/128-LXD_COMMANDS/SPEC.ru.md) — админ перечисляет именованные команды в `daemon.json`, клиент запускает их по имени без аргументов, и машину можно обслуживать без SSH.
- [129 `lxd update`](../TASKS/129-LXD_UPDATE/SPEC.ru.md) — `sing-box lxd update` обновляет ядро на Linux из последнего релиза: checksum, проверка нового бинаря и откат.
- [132 самопроверка только там, где службу ставит ядро](../TASKS/132-LXD_SELFCHECK_SERVICE_PLATFORMS_ONLY/SPEC.ru.md) — самопроверка при старте идёт только на macOS и Windows; на Linux она давала ложное предупреждение.
- [135 хуки](../TASKS/135-LXD_HOOKS/SPEC.ru.md) — скрипты админа на границах жизни ядра (`pre_start`, `post_start`, `post_reload`, `post_stop`) с фактами о ядре в окружении.
- [159 замена набора правил, который использует конфиг](../TASKS/159-LXD_RESOURCE_REPLACE/SPEC.ru.md) — демон отказывался заменять набор правил, на который ссылается работающий конфиг; `PUT` теперь заменяет его с проверкой загрузкой и прежней копией до подтверждения ядром.
- [176 уборка состояния Tailscale](../TASKS/176-LXD_TAILSCALE_STATE_GC/SPEC.ru.md) — демон владеет каталогами состояния Tailscale под `<state_dir>/tailscale` и убирает незанятые через 7 суток.
- [180 секции daemon.json](../TASKS/180-LXD_DAEMON_JSON_SECTIONS/SPEC.ru.md) — `daemon.json` по секциям с автопереводом, своя рабочая папка ядра, настраиваемые папки ресурсов и Tailscale, предел файла лога ядра.
- [181 владелец файлов Taildrop](../TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.ru.md) — файлы, принятые через Taildrop, принадлежат `tailscale.taildrop_owner` (по умолчанию `nobody`), а не root.
- [182 срок на закрытие ядра](../TASKS/182-LXD_CORE_CLOSE_DEADLINE/SPEC.ru.md) — закрытие ядра, которое не возвращается, завершает демон после отчёта сторожа, не позже 31 с; система служб поднимает его с последним рабочим конфигом.
- [183 чужие папки](../TASKS/183-LXD_FOREIGN_DIRS/SPEC.ru.md) — функция, в чью папку может писать другой пользователь, пропускается с `WARN` и записью в `/admin/info.path_problems`.
- [208 владелец данных на Windows](../TASKS/208-LXD_WINDOWS_DATA_OWNER/SPEC.ru.md) — первая команда службы из Git Bash оставляла `logs\` самой учётной записи, и лаунчер не запускал ядро; теперь папки с первого запуска принадлежат Administrators.
- [218 проверки на хосте](../TASKS/218-LXD_LOCAL_AUTH/SPEC.ru.md) — команды хоста узнают демона по сертификату, у демона с mTLS всегда есть секрет оператора, а без секрета и mTLS канал отвечает только программам.

### [015 CHAIN](015-CHAIN/FEATURE.ru.md)

Outbound `chain`: упорядоченный список позиций, каждая — группа или узел, через которые
соединение идёт хоп за хопом; цепочка перезаписывает `detour` узлов на своих позициях, поэтому
группы не копируются. Блок `lx.detour` добавляет фильтры `strip` и выравнивание MTU для любого
узла с `detour`. Build-tag: `with_lx_chain`.

- [073 CHAIN](../TASKS/073-CHAIN/SPEC.ru.md) — сводная задача области: `chain` как перезапись `detour`, блок `lx.detour`, выключение позиций, ручки итогового конфига и формальный [ALGORITHM.md](../TASKS/073-CHAIN/ALGORITHM.ru.md).
  - [075 выключатель позиций](../TASKS/073-CHAIN/HISTORY.md#task-075) — позиции цепочки выключаются и включаются на ходу через `SetChainPositionEnabled`.
  - [165 перезапись detour](../TASKS/073-CHAIN/HISTORY.md#task-165) — копия WireGuard-узла внутри цепочки не проходила хендшейк под тем же ключом, и цепочка теперь перехватывает `detour` исходных узлов вместо копий.
- [120 выравнивание MTU](../TASKS/120-MTU_ALIGN/SPEC.ru.md) — сводная задача: выравнивание MTU туннеля по пути `detour` (теперь `lx.detour.mtu_align`).
  - [144 граница потоковых протоколов](../TASKS/120-MTU_ALIGN/HISTORY.md#task-144) — выравнивание зажимало туннель ниже 1280 через ограничение, которого на пути нет, и внутри туннеля пропадал IPv6.

### [016 SNIFF](016-SNIFF/FEATURE.ru.md)

Снифферы для чужих туннелей и звонков (`wireguard`, `openvpn`, `ike`, `tailscale-disco`, `sip`) по
форме первого пакета, чтобы правила маршрутизации могли их ловить; апстримные файлы не правим.
Build-tag нет.

- [078 сниффер пакетов WireGuard](../TASKS/078-WIREGUARD_PACKET_SNIFFER/SPEC.ru.md) — пакеты `wireguard`, которые апстримный сниффер оставляет (Cloudflare WARP с ненулевыми резервными байтами, transport-пакеты), получают имя раньше, чем апстримный uTP-сниффер примет их за `bittorrent`.
- [079 снифферы VPN и VoIP](../TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.ru.md) — снифферы `openvpn`, `ike` и `sip`; `tailscale-disco` — апстримный; RTP, L2TP, PPTP, KCP и VNC отвергнуты.
- [222 сниффер DHT](../TASKS/222-DHT_SNIFFER/SPEC.ru.md) — Mainline DHT (KRPC, BEP 5), поиск пиров торрент-клиентов, получает апстримное имя `bittorrent`; отдельного имени `dht` нет.

### [017 REALITY](017-REALITY/FEATURE.ru.md)

Клиент REALITY, совместимый с актуальным Xray: версия клиента, гибридный key share
`X25519MLKEM768` на `chrome`, `firefox` и `safari` (наш форк-сабмодуль uTLS), ручка узла
`tls.reality.key_share` и фрагментация ClientHello. Проверено на
стендах с живым Xray. Собственного build-tag нет (внутри `with_utls`).

- [053 минимальная версия клиента REALITY](../TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.ru.md) — REALITY на Xray v26.7.11 и новее уходил на камуфляжный сайт: сервер требует клиента не ниже 26.3.27, и теперь мы объявляем эту версию.
- [083 key share REALITY](../TASKS/083-REALITY_KEY_SHARE/SPEC.ru.md) — сводная задача: гибридный key share REALITY и ручка `tls.reality.key_share`.
  - [089 опция key share](../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089) — `tls.reality.key_share` выбирает `hybrid` или `classical` по узлу для сетей, где теряется двухсегментный гибридный ClientHello; автоотката нет.
- [086 форк uTLS](../TASKS/086-UTLS_FORK/SPEC.ru.md) — сводная задача: форк uTLS `submodules/utls` и пресеты отпечатков; сюда идёт каждый бамп форка.
  - [087 Safari 26.3](../TASKS/086-UTLS_FORK/HISTORY.md#task-087) — `fp=safari` получает гибридный key share из пресета Safari 26.3, взятого в форк.
  - [118 Chrome 155](../TASKS/086-UTLS_FORK/HISTORY.md#task-118) — отпечаток Chrome 155 по явному имени `fp=chrome_155`; просто `chrome` остаётся Chrome 133.
  - [122 освобождение состояния рукопожатия](../TASKS/086-UTLS_FORK/HISTORY.md#task-122) — после рукопожатия TLS 1.3 соединение больше не держит ClientHello и ключи key share (7,8 КиБ для ML-KEM-768) до закрытия.
  - [123 согласованный `randomized`](../TASKS/086-UTLS_FORK/HISTORY.md#task-123) — `randomized` и `random` решали гибридные части независимыми монетами, и часть процессов получала отпечаток, который новый Xray отвергает; выбор теперь согласован.
- [088 REALITY мимо фрагментации](../TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.ru.md) — REALITY игнорировал `fragment` и `record_fragment`; uTLS и REALITY теперь делят одну обёртку соединения.
- [090 паника на длинном `short_id`](../TASKS/090-REALITY_SHORT_ID_OVERFLOW_PANIC/SPEC.ru.md) — `short_id` длиннее 16 hex-цифр ронял процесс; длина проверяется до декодирования.

### [018 TRUSTTUNNEL](018-TRUSTTUNNEL/FEATURE.ru.md)

Протокол TrustTunnel от AdGuard: outbound и inbound `trusttunnel`, TCP и UDP поверх HTTP/2
и HTTP/3, в самостоятельном пакете апстримной формы. В релизных бинарях с `v1.14.3-lx.21`;
совместимость с официальным endpoint 1.1.0 и клиентом 1.1.11 проверена на стенде; обсуждение
открыто в [#46](https://github.com/Leadaxe/sing-box-lx/issues/46). Build-tag: `with_trusttunnel`.

- [133 outbound `trusttunnel`](../TASKS/133-TRUSTTUNNEL_OUTBOUND/SPEC.ru.md) — TCP как `CONNECT host:port` и UDP как `CONNECT _udp2`, поверх HTTP/2 с TLS или HTTP/3 поверх QUIC.
- [134 inbound `trusttunnel`](../TASKS/134-TRUSTTUNNEL_INBOUND/SPEC.ru.md) — серверная половина: принимает сессии официальных клиентов и нашего outbound, Basic auth по `users[]`.
- [152 внутренняя подложка сессий туннеля](../TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.ru.md) — сессия `trusttunnel` больше не принадлежит первому пользовательскому соединению, и смена узла в её `detour` действует без перезапуска.

### [019 SNIFF_GUARD](019-SNIFF_GUARD/FEATURE.ru.md)

Защита TLS и QUIC от релея или локальной сети, которые читают SNI и отправляют соединение по
этому имени, а не туда, куда его отправили (Xray `sniffing`): разрез ClientHello, задержка,
байт-приманка перед QUIC Initial. Включается явно (`lx.sniff_guard`) и учится по паре исходов
на одном узле, какие пути защищать. Вышло в `v1.14.4-lx.34` и `v1.15.0-lx.1-rc.2`. Build-tag нет.

- [060 `lx.sniff_guard`](../TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md) — блок защиты: выключен по умолчанию, метка пути по тегу релея и протоколу, переходы по паре исходов; прежний разрез ClientHello по умолчанию под `detour` — в её HISTORY.
- [088 REALITY мимо фрагментации](../TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.ru.md) — REALITY не участвовал в разрезе ClientHello, пока uTLS и REALITY не стали делить одну обёртку соединения.
- [150 крупная QUIC-датаграмма через detour](../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.ru.md) — стенд этой задачи отделил QUIC-сниффинг Xray на релеях от нашего собственного дефекта.
- [153 маскировка AWG через detour](../TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.ru.md) — QUIC-приманка AWG `ip=quic` уводила всю ассоциацию на свой SNI за сниффером Xray.
- [156 явный `record_fragment: false`](../TASKS/156-RECORD_FRAGMENT_EXPLICIT_FALSE/SPEC.ru.md) — явный `"record_fragment": false` был неотличим от отсутствия ключа, и узел не мог отказаться от разреза ClientHello; теперь `lx.sniff_guard` этот отказ учитывает.

### [020 IMPAIR](020-IMPAIR/FEATURE.ru.md)

Тестовый outbound `impair` ухудшает линию в самом бинарнике, без root и netem: узкое место
с очередью, задержка и разброс, потери сериями, скачки скорости, остановки и обрывы по
расписанию. Есть в релизных сборках и AAR, без `type: impair` в конфиге ничего не делает.
Build-tag: `with_lx_impair`.

- [164 outbound `impair`](../TASKS/164-IMPAIR_OUTBOUND/SPEC.ru.md) — соединяется как `direct` или через `detour` и ухудшает свои соединения в обе стороны, с профилями и `seed` для повторяемых прогонов.

### [021 PLUGINS](021-PLUGINS/FEATURE.ru.md)

Идея, кода нет: протоколы отдельной программой рядом с ядром. Ядро само
запускает плагин из каталога плагинов по явной записи с checksum файла, связывается с ним парой
сокетов и само держит сокеты к сети; тип плагина в конфиге работает как встроенный (группы,
`urltest`, цепочки, статус). Build-tag: `with_lx_plugin` (рабочее имя).

- Задач пока нет.

### [023 FAST_FAIL](023-FAST_FAIL/FEATURE.ru.md)

Отказ вместо «соединено, потом обрыв»: узел, который не может доставить соединение по настройкам (нет
адреса версии IP, назначение вне `allowed_ips`, нет такой сети) или по пробе IPv6 через него,
отказывает ему в раннем проходе, и программа сама переходит к следующему адресу. `lx.fast_fail` и ключ
`tcp_lookahead` у `sniff`; по умолчанию выключено. Без build-tag.

- [187 `lx.fast_fail`](../TASKS/187-FAST_FAIL/SPEC.ru.md) — блок, ключ `tcp_lookahead` и формальный [ALGORITHM.md](../TASKS/187-FAST_FAIL/ALGORITHM.ru.md), выпущено в `v1.14.10-lx.57` и `v1.15.0-lx.1-rc.6`; на линии 1.15 блок разделён на `auto` (по настройкам) и `ipv6_probe` (по пробе узла), эта редакция — в релизах с `v1.15.0-lx.1-rc.9`.

## Процессные фичи

### [001 BUILD_CI_CD](001-BUILD_CI_CD/FEATURE.ru.md)

Сборка, теги, musl-таргеты, пайплайны, релизы, зеркало тулчейна и пин Go в `go.version`.

- [001 запуск форка](../TASKS/001-FORK_BOOTSTRAP/SPEC.ru.md) — remotes, ветка `lx`, `Makefile.lx`, версия `-lx` в ldflags, скелет CI и `lx-test/config`.
- [004 сборка, CI и релиз](../TASKS/004-BUILD_CI_RELEASE/SPEC.ru.md) — теги libbox, CI на push и по dispatch, `lx-release.yml` с desktop-архивами и AAR, поставка libcronet.
- [006 статические musl-сборки для роутеров](../TASKS/006-LINUX_MUSL_STATIC_ROUTER_BUILDS/SPEC.ru.md) — статические musl-сборки под роутеры amd64, arm64, armv7 и mipsle-softfloat после отсутствия `libdl.so.2` на AsusWRT.
- [023 зеркало musl-тулчейна](../TASKS/023-MUSL_TOOLCHAIN_MIRROR/SPEC.ru.md) — надёжное зеркало musl-тулчейна Chromium в релизном ассете, потому что `snapshot.debian.org` отвечал 503 и блокировал релиз.
- [044 Android AAR на Go 1.24 убивает QUIC](../TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.ru.md) — AAR на Go 1.24.x убивал все quic-go-аутбаунды на вендорских ядрах Android; AAR-джобы пинят тулчейн.
- [049 файл-пин Go-тулчейна](../TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.ru.md) — единый пин версии Go в `go.version`, его читают все шаги `setup-go` в workflow `lx-*`.
- [067 разделение build-тегов](../TASKS/067-LXD_BUILD_TAG_SPLIT/SPEC.ru.md) — `with_lx_command` для RPC и `with_lxd` для демона; правки только в build-ограничениях, `LX_TAGS` и CI.

### [004 HOTFIXES](004-HOTFIXES/FEATURE.ru.md)

Реестр того, что мы чиним за апстримом; у каждого патча — условие снятия.

- [010 GRO split-brain у WG-endpoint](../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.ru.md) — WG-endpoint без `detour` резал download на Android до 0,44 Мбит/с; патч снят на 1.14, когда апстрим починил сам.
- [012 застревание TCP download](../TASKS/012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/SPEC.ru.md) — сталлы «↑517 ↓0», WhatsApp и Telegram висят; WireGuard-долю закрыла [010](../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.ru.md), остальное закрыто как невоспроизводимое.
- [028 фрагментация UDP во вложенных туннелях](../TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.ru.md) — вложенные туннели через `detour` не ходили, потому что нижний UDP-сокет ставил DF; endpoint'ы WireGuard и `masque-client` теперь по умолчанию разрешают фрагментацию.
- [029 порядок старта endpoint с detour](../TASKS/029-ENDPOINT_DETOUR_START_ORDER/SPEC.ru.md) — WG- или AWG-endpoint с `detour` был мёртв, если провайдер объявлен в конфиге позже; резолв detour перенесён в `Start`.
- [030 быстрое закрытие box](../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.ru.md) — `box.Close()` на Android занимал 10 с и больше при ~30 WG- и AWG-узлах; теперь доли секунды.
- [039 ротация архивов отчётов](../TASKS/039-REPORT_ARCHIVE_ROTATION/SPEC.ru.md) — `oom_reports` и `crash_reports` росли без предела; теперь не больше 32 папок и 64 МБ.
- [040 самолечение acceptLoop в sing-tun](../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.ru.md) — system-стек TCP умирал после первой ошибки `Accept` до перезапуска VPN; наш форк sing-tun переоткрывает листенер.
- [041 rebind после отказа WG-хендшейка](../TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md) — WG- и AWG-узлы после сна оставались в ошибке до реконнекта; отказ теперь переоткрывает сокет и запускает хендшейк заново.
- [045 nil-dialer при выключенном TLS](../TASKS/045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.ru.md) — Trojan и VLESS с `tls.enabled: false` роняли процесс на первом дозвоне; патч снят, когда апстрим добавил ту же проверку.
- [046 DNS hijack останавливает пакетный цикл](../TASKS/046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.ru.md) — один DNS-сервер с `detour` на мёртвый outbound замораживал весь форвардинг туннеля; обмен вынесен из пакетного цикла.
- [047 ранний RPC и nil-роутер](../TASKS/047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.ru.md) — смена сети во время `Box.Start()` роняла процесс в `ResetNetwork`.
- [048 nil в хендшейке gVisor](../TASKS/048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.ru.md) — недостижимый узел при живых ретрансмитах SYN ронял gVisor; починено в третьем форк-сабмодуле на линии 1.14. На 1.15 gVisor нет, а с ним и сабмодуля.
- [050 прогон urltest переживает рестарт](../TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.ru.md) — URL-тест на полуживом узле висел навсегда и переживал Stop и Start; починены три дефекта, которые давали это только вместе.
- [052 дедлайн соединения в netstack](../TASKS/052-NETSTACK_CONNECT_DEADLINE/SPEC.ru.md) — TCP-дайлы через собственный userspace-стек эндпоинта были единственным путём без таймаута и ждали расписание SYN (около 63 с на `tun.Go`, 127 с бэкоффа gVisor на линии 1.14); теперь у них таймаут, как у остальных.
- [053 минимальная версия клиента REALITY](../TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.ru.md) — REALITY-узлы на Xray v26.7.11 и новее молча уходили на камуфляжный сайт; версия клиента задаётся в апстримном файле.
- [054 штраф и вторая попытка в `fastest`](../TASKS/019-URLTEST/HISTORY.md#task-054) — изменение поведения апстрима без опции: `fastest` реагирует на ошибки открытия боевых соединений TCP и UDP.
- [060 `lx.sniff_guard`](../TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md) — TLS-outbound'ы через `detour` молча не поднимались на части релеев, которые читают SNI и уводят соединение по этому имени; причина — настройка релея, защита — наша.
- [064 interrupt у selector не работал для входящего трафика](../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.ru.md) — `interrupt_exist_connections` у `selector` не действовал на пользовательский трафик, апстримный дефект с 2023 года; снято, когда апстримный роутер стал разворачивать группы сам.
- [069 провал IPv6-бинда убивает IPv4](../TASKS/069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.ru.md) — на Windows провал IPv6-бинда валил IPv4-сокет, а с ним все WG- и AWG-endpoint'ы.
- [070 гонка Start и Close в WG](../TASKS/070-WG_START_CLOSE_RACE_CRASH/SPEC.ru.md) — поглощена задачей [072](../TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md); механизм жив.
- [071 взаимная блокировка dial бинда и паузы в WG](../TASKS/071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md) — поглощена задачей [072](../TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md); механизмы живы.
- [072 зависание жизненного цикла WG с detour](../TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md) — семья полевых отказов WG-endpoint'а с `detour`, закрыта четырьмя механизмами.
- [083 key share REALITY](../TASKS/083-REALITY_KEY_SHARE/SPEC.ru.md) — REALITY-узлы на Xray v26.9.8 и новее молча уходили на камуфляжный сайт, потому что апстрим вырезал гибридный key share из ClientHello.
- [084 ABBA-дедлок interrupt.Group](../TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.ru.md) — переключение вложенного selector'а глушило трафик до рестарта; дедлок внесла наша [064](../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.ru.md); снято, когда апстрим взял тот же фикс.
- [085 SOCKS5 UDP ASSOCIATE с неуказанным адресом](../TASKS/085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.ru.md) — UDP через socks5-outbound уходил в localhost, когда сервер отвечал `0.0.0.0`; теперь берётся адрес сервера из конфига; снято, когда апстрим сделал то же.
- [086 форк uTLS](../TASKS/086-UTLS_FORK/SPEC.ru.md) — узлы с `fp=firefox` и после [083](../TASKS/083-REALITY_KEY_SHARE/SPEC.ru.md) уходили на камуфляжный сайт: в библиотеке uTLS не было пресета Firefox с гибридным key share.
  - [087 Safari 26.3](../TASKS/086-UTLS_FORK/HISTORY.md#task-087) — то же для `fp=safari`.
- [088 REALITY мимо фрагментации](../TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.ru.md) — REALITY-узлы молча игнорировали `fragment` и `record_fragment`: апстрим строил рукопожатие REALITY на голом соединении.
- [089 опция key share](../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089) — после [083](../TASKS/083-REALITY_KEY_SHARE/SPEC.ru.md) не было способа вернуть классический ClientHello REALITY на одном узле; `classical` возвращает апстримный фильтр для этого узла.
- [090 паника на длинном `short_id`](../TASKS/090-REALITY_SHORT_ID_OVERFLOW_PANIC/SPEC.ru.md) — апстримная проверка длины стояла после декодирования, от которого должна была защищать.
- [091 проверка конфига tuic и masque](../TASKS/091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.ru.md) — `tuic` принимал опечатки в `udp_relay_mode` как `native`.
- [092 ошибка инициализации называет тег](../TASKS/092-INIT_ERROR_NAMES_TAG/SPEC.ru.md) — ошибка инициализации называет элемент типом и тегом, например `initialize outbound[0] vless[proxy-de-1]`.
- [093 свой путь gRPC в `service_name`](../TASKS/093-GRPC_SERVICE_NAME_CUSTOM_PATH/SPEC.ru.md) — `service_name` с ведущим `/` читается как свой путь, как у Xray.
- [111 управление Tailscale через порт 443](../TASKS/111-TAILSCALE_CONTROL_NOISE_443/SPEC.ru.md) — за DPI узел Tailscale после каждого старта ~15 минут не видел координатора; ядро теперь по умолчанию ставит Noise поверх HTTPS.
- [113 утечка при rebind в режиме always-DERP](../TASKS/113-TAILSCALE_ALWAYS_DERP_REBIND_LEAK/SPEC.ru.md) — не планируется: с `TS_DEBUG_ALWAYS_USE_DERP=true` любой rebind вешает `device.Close()`; на 1.15 переменная не читается.
- [125 пропуск тика проверок](../TASKS/019-URLTEST/HISTORY.md#task-125) — изменение поведения апстрима без опции: апстрим проверял узлы раз в два интервала, мы — каждый.
- [130 уведомления реестра на Windows 7](../TASKS/130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC/SPEC.ru.md) — сборка `windows-7` не стартовала: апстримный sing-tun ставил флаг реестра, появившийся в Windows 8; патч снят, когда апстрим удалил наблюдатель.
- [136 замок на старте ReferenceManager](../TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.ru.md) — `Box.Start` стоял 10–16 с на стадии Started в ожидании замка, который держал URL-тест.
- [139 StartConnectionTest](../TASKS/139-CONNECTION_TEST/SPEC.ru.md) — гонка данных на выбранном outbound апстримной группы `urltest`, пойманная стендом этой задачи под `-race`.
- [147 освобождение и перехват cache-file](../TASKS/147-CACHEFILE_RELEASE_TAKEOVER/SPEC.ru.md) — после зависшей остановки следующий старт падал с `initialize cache-file: timeout`: старый box всё ещё держал `cache.db`.
- [150 крупная QUIC-датаграмма через detour](../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.ru.md) — крупные QUIC-датаграммы через `detour` рвали соединение вместо усечения.
- [152 внутренняя подложка сессий туннеля](../TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.ru.md) — апстримные сессии `hysteria2` и `tuic` тоже принадлежали первому пользовательскому соединению.
- [157 замок записи в DNS-мультиплексоре](../TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.ru.md) — DNS-сервер `tcp` с `detour` терял запросы пачками: много горутин писали в одно соединение без замка; снято, когда апстрим сериализовал запись.
- [158 буферы пакетов в очереди WG](../TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.ru.md) — `wireguard-go` линии 1.14 возил с каждым пакетом в очереди буфер на 64 КБ, и очередь в тысячу пакетов стоила 64 МБ в каждом направлении; на 1.15 вместо него `sing-wireguard`.
- [160 цена отправки WG на прямом пути](../TASKS/160-WG_DIRECT_SEND_COST/SPEC.ru.md) — туннель WireGuard без `detour` был на 22 % медленнее и на 29 % дороже по процессору на байт, чем через `detour` на `direct`.
- [161 утечка при молчании прокси на CONNECT](../TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.ru.md) — HTTP-outbound держал горутины и сокеты без предела, если прокси принял CONNECT и замолчал.
- [162 HTTP-форвардинг после ухода клиента](../TASKS/162-HTTP_FORWARD_CLIENT_GONE/SPEC.ru.md) — в режиме прокси обычный `http://`-запрос к молчащему сайту держит соединение и после ухода клиента; исправлено только на линии 1.15.
- [163 зависание ожидания ACK при `tls.fragment`](../TASKS/163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.ru.md) — с `tls.fragment` узел, который принял TCP и не подтверждает данные, висел до закрытия box.
- [168 политики режимов](../TASKS/019-URLTEST/HISTORY.md#task-168) — изменение поведения апстрима без опции: проверки конфига без lx-ключей идут по правилам общего слоя проверок.
- [170 потолок повторов STUN](../TASKS/170-STUN_NAT_TYPE_RTO_CAP/SPEC.ru.md) — определение типа NAT через узел ждало дольше таймаута клиента: у интервала повтора не было потолка.
- [173 возврат rp_filter после auto_redirect](../TASKS/173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.ru.md) — `auto_redirect` выключал `rp_filter` на всех интерфейсах и не возвращал; значения теперь сохраняются и восстанавливаются.
- [175 восстановление состояния Tailscale](../TASKS/175-TAILSCALE_STATE_RECOVERY/SPEC.ru.md) — битый `tailscaled.state` больше не роняет box, а любая другая ошибка старта роняет только этот endpoint.
- [177 повтор DNS-запроса по UDP](../TASKS/177-DNS_UDP_QUERY_RETRANSMIT/SPEC.ru.md) — DNS-сервер `udp` слал запрос один раз и ждал до дедлайна; теперь неотвеченный запрос повторяется через 1, 2 и 4 с, и одна потерянная датаграмма больше не стоит 10 с.
- [178 зависание закрытия Tailscale на полной очереди netstack](../TASKS/178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.ru.md) — закрытие endpoint'а `tailscale` висло, когда RST при закрытии не помещались в очередь netstack, и применение конфига не возвращалось; снято, когда tailscale стал закрывать очередь сам.
- [179 срок простоя входящего UDP Tailscale](../TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.ru.md) — UDP-сессии из tailnet не закрывались и копились сутками, потому что `udp_timeout` endpoint'а не применялся; снято, когда апстрим стал применять срок сам, на обеих линиях.
- [184 перезапуск ядра держит прежний экземпляр](../TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.ru.md) — каждый старт ядра в том же процессе приложения оставлял прежний экземпляр, 9–10 МБ при ~1000 узлов; теперь остановленный экземпляр освобождается; часть про std-логгер снята, когда её исправил апстрим.
- [185 встроенный материал OpenVPN с переводами строк CR](../TASKS/185-OPENVPN_INLINE_PEM_CR/SPEC.ru.md) — сертификат или ключ, вставленный строками из файла Windows, больше не останавливает узел ошибкой «failed to find any PEM data».
- [186 срок простоя полузакрытого TCP-соединения](../TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/SPEC.ru.md) — соединение, одна сторона которого закончила, держалось без срока и копило горутины и память; теперь его закрывают 2 минуты без байта.
- [188 правила для соединений пира туннеля к устройству](../TASKS/188-HOST_INGRESS_RULES/SPEC.ru.md) — на линии 1.15 они доходили до устройства, не спрашивая `route.rules`, и закрытый туннель был открыт; теперь сначала спрашивают правила.
- [190 наблюдение за откатами v1.14.10](../TASKS/190-UPSTREAM_1_14_10_REVERTS_WATCH/SPEC.ru.md) — наблюдение без кода: апстрим в v1.14.10 откатил два исправления, своих версий на линии 1.14 не держим.
- [191 память об отказанном QUIC-соединении](../TASKS/191-QUIC_REFUSAL_MEMORY/SPEC.ru.md) — сайт, запрещённый по домену, открывался по QUIC, когда браузер повторял отказанную попытку; теперь повторы получают отказ, пока не пройдёт 30 секунд без них.
- [193 порядок входящих UDP-пакетов в QUIC-клиентах](../TASKS/193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.ru.md) — Hysteria 2, TUIC и Hysteria отдавали приложению пакеты пачки UDP не по порядку; исправлено в форк-сабмодуле `sing-quic`; на 1.15 порядок держит апстрим.
- [194 проверка задержки Clash API и секция `certificate`](../TASKS/194-CLASH_API_DELAY_CORE_CONTEXT/SPEC.ru.md) — проверка задержки из панели больше не показывает узел мёртвым, если адрес проверки подписан корнем из секции `certificate` конфига.
- [195 отказ WARP сессии WireGuard после смены адреса](../TASKS/195-WG_WARP_SESSION_REFUSAL/SPEC.ru.md) — узел WARP молчал 15–20 секунд после возврата на Wi-Fi; ядро читает 16-байтный отказ WARP и сразу начинает новое рукопожатие. Проверено на живом WARP; на эмуляторе нет.
- [198 команды `tools` через туннельный endpoint](../TASKS/198-TOOLS_ENDPOINT_START/SPEC.ru.md) — `tools fetch -o <туннельный endpoint>` падал с «not ready yet»; теперь команда поднимает этот endpoint и его цепочку `detour` и ждёт туннель. Проверено тестами и на плате с живым WARP.
- [199 HTTP/3 после смены сети в `masque-client`](../TASKS/199-MASQUE_RESTART_VERSION_MARKS/SPEC.ru.md) — endpoint, ушедший на HTTP/2, после смены сети часто оставался на нём, хотя HTTP/3 там работал; теперь прошлый отказ HTTP/3 забывается до переподключения. Проверено тестом.
- [200 outbound SOCKS4 и UDP](../TASKS/200-SOCKS4_UDP_NETWORK/SPEC.ru.md) — узел `socks` версии 4 или 4a сообщал, что несёт UDP, и UDP на него падал при каждом соединении; теперь узел версии 4 только TCP, а узел 4a только TCP, пока не включён `udp_over_tcp`. Проверено на стенде с живым SOCKS4-сервером.
- [201 cache-file без базы](../TASKS/201-CACHEFILE_LOST_DATABASE_FLUSH_LOOP/SPEC.ru.md) — на линии 1.15, если повреждённый `cache.db` не удалось пересоздать, очередь записей DNS-кэша росла без предела и засоряла лог; теперь она отбрасывается. Проверено тестом.
- [202 скорость после перезапуска ядра](../TASKS/202-STATUS_TRAFFIC_AFTER_RESTART/SPEC.ru.md) — после перезапуска или перезагрузки конфига приложение могло на миг показать отрицательную скорость; теперь она считается от нуля нового ядра.
- [212 сначала IPv4 в цепочке WG](../TASKS/212-WG_CHAIN_IPV4_FIRST/SPEC.ru.md) — узел WireGuard или AmneziaWG поверх другого мог выйти на свой сервер по IPv6, и HTTPS через цепочку не открывался; теперь его рукопожатия начинаются с IPv4. Проверено тестами, на живом WARP — нет.
- [215 шифр VMess под TLS](../TASKS/215-VMESS_AUTO_CIPHER/SPEC.ru.md) — `auto` под TLS превращался в `zero`, а серверы Xray начиная с v26.7.11 его не принимают; теперь `auto` остаётся настоящим шифром. Проверено на живых серверах.
- [223 устаревшие инициации в цепочке WG](../TASKS/223-WG_CHAIN_STALE_INITIATION/SPEC.ru.md) — узел WireGuard поверх другого мог ждать ещё пять секунд после того, как нижний поднялся; теперь повтор рукопожатия ждёт сессию нижнего. Проверено на loopback; только линия 1.15, не на живом WARP.
- [224 правило брандмауэра Windows](../TASKS/224-WINDOWS_FIREWALL_REAL_PATH/SPEC.ru.md) — на Windows ядро, запущенное по короткому пути, по ссылке или по одному имени, не пропускало TCP на стеках `system` и `mixed`; теперь правило брандмауэра называет настоящий файл, а неудача видна в журнале. Проверено на Windows с включённым брандмауэром.
- [228 устаревшие правила брандмауэра Windows](../TASKS/228-WINDOWS_FIREWALL_STALE_RULES/SPEC.ru.md) — на Windows каждая папка, из которой запускали ядро, оставляла правило в брандмауэре; теперь запуск удаляет правила файлов, которых больше нет. Проверено на Windows с включённым брандмауэром.
- [226 узел WireGuard без маршрута по умолчанию](../TASKS/226-WG_START_WITHOUT_ROUTE/SPEC.ru.md) — сервер или клиент в локальной сети без интернета не поднимался, теперь поднимается. Проверено на стенде Linux; на роутере нет.
- [230 шесть небольших дефектов](../TASKS/230-SMALL_DEFECTS/SPEC.ru.md) — разрез ClientHello в начале имени сервера, `tls.certificate` и `disable_sni` у своего сервера MASQUE, сон узла, выбранного только для UDP, и два неверных текста. Проверено тестами; на живых сетях нет.
- [205 исчезнувший клиент с закрытым окном](../TASKS/205-GO_STACK_ZERO_WINDOW_PROBES/SPEC.ru.md) — на линии 1.15 закачки исчезнувшего клиента WireGuard оставались на сервере открытыми до остановки ядра; теперь они закрываются через 9–16 минут без ответа.

### [005 UPSTREAM_SYNC](005-UPSTREAM_SYNC/FEATURE.ru.md)

Watchlist нашей дельты против апстрима (DROP / REWORK / HOLD / CONSTRAINT) и ритуал мержа
апстрима.

- [051 мержи апстрима](../TASKS/051-UPSTREAM_MERGES/SPEC.ru.md) — постоянная задача на каждый мерж `upstream/stable` в `lx`: текущая база, действующие изменения поведения апстрима и зона конфликтов, запись на каждый мерж в HISTORY.
  - [095 синк до v1.14.1 + 34](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-095) — мерж `1bcec4bc5`.
  - [102 синк до v1.14.2](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-102) — мерж `bfb3a73c9`.
  - [109 синк до v1.14.2 + 15](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-109) — мерж `741d5ffa1`.
  - [117 синк до v1.14.2 + 26](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-117) — переезд жизненного цикла на `adapter.Scope`, мержи `eb4c507c2` и `299223f81`.
  - [140 синк до v1.14.4](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-140) — мерж `3ff086951`.
  - [154 синк до v1.14.4 + 9](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-154) — мерж `eb1c58d1d`.
  - [166 синк до v1.14.4 + 146](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) — мерж `eee84c384`, в `lx` — `1831b0e29`.
  - [169 синк до v1.14.6 + 6](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-169) — мерж `169c60e4a`.
  - [171 синк до v1.14.7](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171) — мерж `7be691602`.
  - [Синк до v1.14.8 + 5](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-177) — мерж `474f5c2f3`; его прежний номер [177](../TASKS/177-DNS_UDP_QUERY_RETRANSMIT/SPEC.ru.md) теперь у хотфикса повтора DNS-запросов.
- [010 GRO split-brain у WG-endpoint](../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.ru.md) — запись watchlist: наш патч снят, когда апстрим починил баг.
- [013 элемент правила `package_name_regex`](../TASKS/013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.ru.md) — бэкпорт апстримного элемента правила 1.14 на базу 1.13.13; после перехода на 1.14 от него остался только тест — запись watchlist.
- [110 MASQUE на апстримном транспорте](../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md) — на линии 1.15 наш MASQUE переезжает на апстримный endpoint, и его швы отслеживаются здесь.
- [155 переход на апстрим 1.15](../TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md) — база переезжает на линию 1.15 в отдельной ветке `lx-1.15`, только пререлизы.

### [010 AUDITS](010-AUDITS/FEATURE.ru.md)

Сплошная проверка своей дельты с адверсариальной верификацией находок.

- [022 глубокий аудит lx-дельты](../TASKS/022-LX_DEEP_AUDIT/SPEC.ru.md) — многоагентный аудит всей дельты по 10 осям: 27 находок подтверждены, 24 из них исправлены.

### [011 RESEARCH](011-RESEARCH/FEATURE.ru.md)

Исследования и проработка решений; отрицательный результат — тоже результат.

- [012 застревание TCP download](../TASKS/012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/SPEC.ru.md) — расследование сталлов, не-WireGuard-часть которых так и не воспроизвелась; оставшийся зонд описан в её PROBE.md.
- [024 guard от колец в рантайме](../TASKS/024-RUNTIME_LOOP_GUARD/SPEC.ru.md) — отложена: кольцо detour и selector, собранное в рантайме, роняет процесс, а guard в ядре негерметичен, поэтому защита ушла в приложение.
- [027 uTLS поверх QUIC](../TASKS/027-UTLS_OVER_QUIC/SPEC.ru.md) — `tls.utls` поверх hysteria2 и tuic блокируется в трёх зависимостях; отложено до их поддержки.
- [107 MASQUE против апстрима 1.15](../TASKS/107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.ru.md) — сравнение нашего `masque` с апстримным, реестр дефектов обеих реализаций и пути перехода на 1.15.
- [214 HTTP-заголовок Xray](../TASKS/214-TCP_HTTP_HEADER/SPEC.ru.md) — ссылки с `headerType=http` без TLS работают и так, с TLS и REALITY не поддержаны; форма поля для них записана.

### [022 SECURITY](022-SECURITY/FEATURE.ru.md)

Правила для всего, что демон делает от root: от кого защищаемся, что root может запускать,
где писать и удалять и что делать с пришедшим снаружи.

- [100 бинарь во владении root](../TASKS/100-LXD_ROOT_OWNED_BINARY/SPEC.ru.md) — root запускает только файл, принадлежащий root по всему пути; служба запускает копию во владении root.
- [181 владелец файлов Taildrop](../TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.ru.md) — файл от участника сети не принадлежит root; папки остаются за root, а папка, которой нельзя пользоваться, выключает Taildrop.
- [183 чужие папки](../TASKS/183-LXD_FOREIGN_DIRS/SPEC.ru.md) — root пишет и удаляет только в надёжной папке; без неё функция пропускается с `WARN`.
- [219 разрешения платформы](../TASKS/219-SECURITY_FEATURES/SPEC.ru.md) — поля, которым нужно разрешение хоста: администратор разрешает их в `daemon.json`, приложение Android не разрешает ни одного; отказ стоит одной возможности или одного узла, а не конфига.

## Шаблон продуктовой фичи

Фича пишется до задач и до кода и держит полный скоуп. Порядок работы и правило
«что, а не как» — [../README.md](../README.ru.md).

Продуктовая фича описывает систему как чёрный ящик. Названия и порядок разделов такие:

| Раздел | Содержание |
|--------|------------|
| **Назначение** | Что даёт пользователю и зачем существует |
| **Контролируемые параметры** | Все ручки: конфиг-ключи с типом, значениями и дефолтом; build-теги; переменные окружения |
| **Входы** | Что ящик принимает: конфиг, трафик, внешние события |
| **Выходы** | Что отдаёт: провод, RPC и UI, наблюдаемое поведение, ошибки |
| **Data flow** | Путь данных от входа до выхода, по стадиям, а не по файлам |
| **Правила и гарантии** | Инварианты, взаимоисключения, что и когда валидируется |
| **Границы** | Что фича намеренно не делает; ограничения платформ |
| **Задачи фичи** | Таблица: задача со ссылкой на `../TASKS/NNN-*`, что сделала, статус |
| **Документация** | Ссылки на читательские документы в `docs-lx/` |
| **Особенности сопровождения** | Грабли, которые стоят дорого; что проверить на мерже |

Первой идёт таблица шапки (тип, build-тег, состояние); у документа длиннее 150 строк за ней стоит
раздел `Оглавление`. Раздел, в котором нечего сказать, пропускают; собственные разделы фича ставит
между общими.

> ⚠️ Имён файлов, функций и пакетов в фиче нет: с ними она устаревает при первом рефакторинге.
> Реализации место в `PLAN.md` задачи.

Проверка: если реализацию переписать с нуля, `FEATURE.md` не должен измениться, пока не
изменилось поведение.

Процессные фичи под этот шаблон не подпадают: их форма — реестры и watchlist. Разделы, общие с
продуктовыми фичами, называются так же.

## Соглашения

- **Папка фичи — `NNN-NAME`**, как и у задач. `NNN` — сквозной номер, стабильный якорь: он
  присвоен по хронологии появления фичи в форке (по её первой задаче) и после присвоения не
  меняется никогда — даже если фича переезжает между продуктовыми и процессными. Новая фича
  получает следующий свободный номер, а не вставляется в середину.
- **Одна фича — один `FEATURE.md`** с актуальным состоянием сверху, по тому же правилу, что
  и `SPEC.md` (см. [../README.md](../README.ru.md)). Хронология — в задачах, не здесь.
- **Задача может числиться в двух фичах**, если у неё две роли: [010](../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.ru.md) — и хотфикс, и запись
  watchlist; [012](../TASKS/012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/SPEC.ru.md) — и хотфикс, и расследование.
- **Ссылаться лучше на фичу, а не на задачу.** Фича переживает рефакторинг и передел задач под
  ней; ссылка на задачу уместна, когда нужен конкретный разбор внутри фичи.
- **Не всякая задача принадлежит продуктовой фиче.** [013](../TASKS/013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.ru.md) — апстрим-функциональность, от
  которой у нас остался только тест; она числится в `UPSTREAM_SYNC` как запись watchlist, а не
  как продуктовая фича.
- **Этот индекс перечисляет все задачи каждой фичи.** Новая задача добавляет строку под своей
  фичей (или под каждой из двух) в том же коммите, что и её `SPEC.md`.
