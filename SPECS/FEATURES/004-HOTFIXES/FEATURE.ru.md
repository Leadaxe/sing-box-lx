# FEATURE 004 — HOTFIXES — что мы чиним за апстримом

> 🌐 English version: **[FEATURE.md](FEATURE.md)**.

| Поле | Значение |
|------|----------|
| Тип | Процессная фича (постоянная работа форка) |
| Build-tag | — (фиксы встроены в ядро) |
| Состояние | Живой реестр |

Форк не пишется с нуля — он дорабатывает продукт SagerNet. Часть работы
поэтому не «добавить своё», а **починить чужое**: баги апстрима, которые
бьют по нашим пользователям, чинятся у нас, потому что ждать апстрим дороже.

Отсюда обязанность, которой нет у обычной фичи: каждый хотфикс — это патч
поверх чужой базы, и у него должен быть **срок годности**. Пока апстрим
не починил то же самое, мы держим фикс и платим за него на каждом мерже;
как только починил — фикс надо снять, иначе он начнёт конфликтовать
или тихо расходиться с новой логикой.

Поэтому каждая запись несёт **условие снятия**. Реестр того, что уже снято
и за чем следить, — [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.ru.md).

## Обещания

<!-- backfill 2026-07-31 · утверждено владельцем 2026-08-01 -->

- **P1. У каждого держащегося фикса есть условие снятия.** Запись реестра без
  условия снятия — долг без срока: на каждом мерже апстрима мы платим за патч,
  не зная, когда перестать. Держатель ожидания — сопровождающий форка.
  Свидетель: тот случай, когда при бампе submodule или мерже апстрима по
  строке реестра видно, что именно проверить и когда фикс снять (010 снят
  ровно так). Мутация: новая запись «держим» без условия снятия.
- **P2. Вложенные туннели через `detour` несут трафик.** Инкапсуляция
  раздувает внешнюю датаграмму; без фикса она молча дропалась из-за DF.
  Свидетель: тот случай, когда AWG-over-AWG через `detour` поднимается и
  качает данные; тот случай, когда явный `"udp_fragment": false` возвращает
  DF. Мутация: нижнее плечо туннельного outbound снова форсит DF по умолчанию.
- **P3. Опечатка в `detour` видна на старте.** Нода с несуществующим
  провайдером падает при запуске с внятной ошибкой, а не живёт «мёртвой,
  в логах пусто». Свидетель: тот случай, когда конфиг с опечаткой в теге
  отвергается на старте. Мутация: возврат ленивого резолва с кэшированием
  промаха.
- **P4. Остановка туннеля завершается быстро.** `box.Close()` при десятках
  WG/AWG-нод — доли секунды, ничего не остаётся недозакрытым. Свидетель:
  тот случай, когда профиль с ~20-30 пропингованными нодами останавливается
  без 10-секундного зависания. Мутация: снятие quiesce-этапа или гейта
  in-flight wake.
- **P5. WG/AWG-узел с умершим путём чинит себя сам — и быстро.** Если
  состояние потока на пути умерло (сон устройства → протухший NAT/DPI
  5-tuple), узел сам пересоздаёт сокет и восстанавливается без реконнекта
  пользователя: страховочно по give-up (~90 с), досрочно при доказуемо
  мёртвой сессии (нет keypair / handshake старше 180 с → ~15 с) и мгновенно
  по событийному нуджу потребителя (`RebindStaleEndpoints()` на пробуждении
  устройства) *(v2, 2026-08-02 — расширено по полевому остатку, см.
  HISTORY.md задачи 041)*; в здоровом/спящем состоянии любой триггер ничего
  не стоит; пиновый `listen_port` не меняется (самолечение тогда ограничено).
  Свидетель: тот случай, когда узел с мёртвым первым сокетом восстанавливается
  после give-up сам; тот случай, когда второй give-up в окне не даёт второго
  пересоздания; тот случай, когда после пробуждения устройства пинг узла
  зелёный в первые секунды, а не на второй минуте. Мутация: rebind без смены
  порта при непинованном `listen_port`; фоновый опрос/таймер вместо
  событийных триггеров; нудж, будящий idle-спящие узлы.

- **P6. Смерть acceptLoop system-стека не фатальна.** Если acceptLoop
  умирает из-за чужого вмешательства в listener-fd (реальный кейс — reload:
  `errno=EINVAL`, сокет разлушен shutdown'ом, а не закрыт), стек логирует
  warn с errno, переоткрывает listener и продолжает принимать TCP — новый
  TCP не остаётся навсегда с мгновенным RST при живом QUIC/UDP. Свидетель:
  два живых восстановления, зафиксированных на устройстве. Мутация: тихий
  выход из acceptLoop без relisten.

- **P7. Узел с выключенным TLS — это plain-TCP, а не краш.** Trojan/VLESS-нода
  с `"tls": {"enabled": false}` (легальный конфиг, типовой для публичных
  подписок) дозванивается плоским TCP; она не может уронить процесс ядра —
  ни на URL-тесте, ни на живом трафике. Свидетель: тот случай, когда конфиг
  с plain-trojan нодой проходит `check`, а её дозвон не рождает TLS-рукопожатие;
  red/green юниты обоих пакетов. Мутация: создание TLS-dialer без проверки,
  что TLS-конфиг реально построен.

- **P8. RPC, пришедший до готовности сервиса, — no-op, а не краш.** Команда
  управления ядром (сброс сети на смену интерфейса, опрос WiFi-состояния),
  доставленная в окно между созданием box и завершением его старта, тихо
  игнорируется; процесс не падает. Свидетель: тот случай, когда смена
  WiFi↔LTE ровно в момент запуска туннеля не роняет приложение; red/green
  юнит на `ResetNetwork` без пройденной стадии инициализации. Мутация: гейт
  ранних RPC по наличию объекта (`Box() != nil`) вместо статуса готовности.

- **P9. Неудачный TCP-дозвон не роняет процесс.** Соединение, не дошедшее до
  established (узел молчит, RST, таймаут), отваливается по таймауту как
  обычная ошибка — оно не может убить ядро вместе с туннелем, сколько бы
  ретрансмитов SYN ни пришло следом. Свидетель: тот случай, когда поток
  коннектов на «чёрную дыру» при включённом сниффинге переживается без
  паники; red/green юнит в форке gvisor на endpoint с занулённым handshake
  в состоянии `connecting`. Мутация: разыменование `ep.h` в
  `handleConnecting` под гейтом, проверяющим только состояние endpoint'а.

- **P10. Провал bind одного адресного семейства не гасит второе.** WG/AWG-узел
  на машине, где default-интерфейс не участвует в IPv6-стеке (типовой случай —
  снятая галка «IP версии 6» на адаптере: `IPV6_UNICAST_IF` → WSAEINVAL),
  живёт на IPv4: v6-сокет молча не открывается — как при EAFNOSUPPORT, —
  вместо того чтобы провалить весь `Open`, закрыть уже открытый v4-сокет и
  оставить устройство вообще без сокетов («address family not supported by
  protocol» на каждой инициации). Порт выжившего сокета при деградации
  сохраняется. Свидетель: юнит «v6-fail → v4 жив и носит пакеты» (кросс-
  платформенный) и windows-юнит на WSAEINVAL (red на базе до фикса); тот
  случай, когда на машине жалобы туннель поднимается без правки настроек
  адаптера. Мутация: возврат фильтра деградации к одному EAFNOSUPPORT;
  безусловный `v4conn.Close()` в ветках ошибок v6; потеря порта выжившего
  сокета при деградации.

- **P11. Остановка во время запуска не роняет процесс.** Демон намеренно
  разрешает `CloseService` пока `instance.Start()` ещё идёт (стоп не должен
  ждать медленный старт), поэтому `Box.Close` легален в любой точке
  `Box.Start` — и WG/AWG-эндпоинт обязан это переживать: стадия старта,
  накрытая закрытием, либо атомарно доделывается и тут же корректно
  закрывается, либо чисто отказывает (`os.ErrClosed`), но не трогает
  обнулённый tun-device. Двойной конкурентный `Box.Close` — чистый отказ,
  не паника double-close. Свидетель: red/green юнит «Close, затем Start» на
  nil-device харнесе (red = nil-паника в транспортном Start); смоук
  `Box.Start` ∥ `Box.Close` с прогонкой закрытия по всей траектории старта
  (без `-race`: детектор дополнительно видит три известные апстрим-гонки вне
  WG — debugHTTPServer, монитор интерфейсов, Router — они вне обещания и
  задокументированы в SPEC 072). Мутация: вызов транспортного `Start` вне
  `resumeMu`; возврат select-then-close идемпотентности `Box.Close`.

- **P12. Один мёртвый detour-узел не замораживает сетевую машинерию процесса.**
  Дозвон WG-бинда через detour ограничен по времени (`C.TCPTimeout`; XHTTP-dial
  сам паркуется, пока HTTP-слой не принял тело запроса — SPEC 077, прежде
  сторож dial-контекста SPEC 050): полумёртвая нода стоит своему
  эндпоинту ретрай-цикла в 15 с, а не вечного захвата `connAccess` со всей
  очередью за ним (Send, Close, rebind). ПРОВАЛ поднятия стрима (ошибка
  RoundTrip, не-200, мёртвый pooled-conn XMUX) до принятия тела валит сам
  dial с причиной (SPEC 077), после — рвёт upload-пайп сам: заблокированный
  Write выходит с причиной отказа, а не висит на пайпе, который никто не
  прочтёт (дыра дампа 2026-08-17: сторож 050 снимался по `created`, а
  `created` закрывается и при провале). После возврата из dial dial-контекст
  на conn не влияет — контракт `net.Dialer`, на который опирается пул
  DNS-транспорта (SPEC 077). Жизнь стрима не
  привязана к dial-контексту: истёкший дедлайн дайла НЕ убивает живое
  соединение (иначе — реконнект-цикл каждые 15 с), каждый upload-POST
  packet-up ограничен собственным бюджетом, `Close` обрывает подвисшие
  RoundTrip'ы. Реакция эндпоинта на pause-события (`Down`/`Up`) исполняется
  вне замка pause-менеджера — подписчик, упёршийся в мьютексы устройства,
  больше не останавливает доставку pause/wake/смены сети всему процессу;
  всплеск событий сходится к последнему (latest-wins), закрытие инвалидирует
  очередь. Свидетель: red/green юнит «дозвон в чёрную дыру возвращается в
  пределах бюджета и отпускает `connAccess`» (red = вечное зависание);
  red/green юниты raise-провалов и conn-жизни (`raise_failure_test.go`: провал
  raise валит dial с причиной; conn переживает дедлайн дайла; пост ограничен;
  Close рвёт pending RoundTrip) и dial-контракта (`dial_ctx_contract_test.go`:
  отмена сразу после возврата не трогает conn; dial ждёт принятия тела;
  полуживой узел — ошибка из dial в дедлайн; слот пула отдаётся ровно раз); юниты механики диспатча (не блокирует,
  latest-wins, инвалидация штампом закрытия); полевые дампы 2026-08-12 и
  2026-08-17 как эталоны симптома. Мутация: dial под `connAccess` без
  дедлайна; error-ветка raise без разбития пайпа (только `setupReader`);
  возврат запросов XHTTP на dial-контекст; возврат conn из XHTTP-dial до
  принятия тела (сторож снаружи dial в любой форме — пул DNS отменяет
  контекст раньше любого подъёма); безлимитный upload-POST; возврат
  синхронного `Down`/`Up` в pause-колбэк.

- **P13. Молчащий HTTP-прокси не удерживает CONNECT-запросы навсегда.** После
  установки нижележащего соединения обмен CONNECT ограничен 15 с. При истечении
  сокет освобождается и возвращается ошибка `CONNECT handshake timeout`; при
  успехе ограничение снимается. Более ранняя отмена вызывающего сохраняется,
  контекст нижележащей сессии не получает нового дедлайна. Свидетель: тот
  случай, когда loopback-прокси молчит или присылает неполный ответ, а дозвон
  завершается таймаутом и прокси видит закрытие сокета; тот случай, когда
  туннель через `detour` передаёт данные после истечения порога; тот случай,
  когда ответ приходит одновременно с истечением и вызывающий получает либо
  рабочий туннель, либо таймаут. На стенде: три волны по 256 запросов, число
  горутин и fd возвращается к исходному. Мутация: убрать ограничение CONNECT
  либо оставить сторож на успешном соединении (SPEC 161). То же — для рукопожатия SOCKS, обмена
  `httpupgrade` и TLS-рукопожатия ShadowTLS v3 на стандартном TLS: 15 с от установки TCP с
  сервером узла или отмена вызывающего, ошибка `handshake timeout` с `os.ErrDeadlineExceeded`,
  успешное соединение без сторожа. Свидетель: тесты на loopback-серверах с молчащим сервером,
  отменой, более ранним дедлайном вызывающего и успешным туннелем после порога.

**Не-обещания:** снятые и закрытые записи (010 — снят апстримом; 012 —
не воспроизводится) гарантий не несут. Отправка issue апстриму не обещана —
условия снятия пассивные, проверяются нами на мержах.

## Реестр

| Задача | Симптом | Где патч | Условие снятия | Статус |
|---|---|---|---|---|
| [010](../../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.ru.md) | WG-endpoint без `detour` режет download на Android (0.44 Mbps) | submodule `conn/` | ✅ **выполнено** — upstream `24ea133` | **СНЯТ** |
| [028](../../TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.ru.md) | Вложенные туннели через `detour` не ходят | `protocol/masque/outbound.go`, endpoint | Апстрим сам выставит `UDPFragmentDefault` для туннельных outbound'ов | держим; на Linux/Android действует с синка 109 (до него флаг не снимал DF) |
| [029](../../TASKS/029-ENDPOINT_DETOUR_START_ORDER/SPEC.ru.md) | Endpoint с `detour` мёртв, если провайдер объявлен позже | `protocol/wireguard/endpoint.go` | ✅ причина устранена — upstream `f39ab0e9` (lx.15). Остаток: апстрим сам введёт ранний резолв detour с fail-fast | **частично снят** — держим только fail-fast |
| [030](../../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.ru.md) | `box.Close()` виснет 10 с+ при ~30 узлах; зависший stop (issue #50) не оставляет улик | `box.go`, `route/reachability_common_lx.go`, `adapter/shutdown_quiesce_lx.go`, `protocol/wireguard/endpoint_quiesce_lx.go`, `transport/wireguard/endpoint_quiesce_lx.go`, `adapter/endpoint/manager_close_lx.go`; сторож закрытия — `common/lxclosewatch/`, `box_close_watchdog_lx.go` | Апстрим введёт свой quiesce-этап при остановке и свой дамп горутин при зависшем `Close` | держим; пре-пасс восстановлен 2026-10-23 явным обходом endpoint'ов (с lx.37 broadcast паузы его не делал — апстрим `6364d9a5f`); сторож закрытия добавлен 2026-10-23, в поле ещё не срабатывал |
| [012](../../TASKS/012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/SPEC.ru.md) | ↑517 ↓0, приложения «висят» | — (кода нет) | — | закрыт: не воспроизводится |
| [039](../../TASKS/039-REPORT_ARCHIVE_ROTATION/SPEC.ru.md) | Архивы отчётов растут без предела — 427 МБ / 575 папок за 19 дней | `experimental/libbox/report.go` + вызов в OOM- и crash-путях | Апстрим введёт свою ротацию архивов отчётов | держим |
| [040](../../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.ru.md) | acceptLoop system-стека молча умирает от чужого close fd → весь новый TCP получает мгновенный RST до рестарта VPN (LxBox §047: «браузер мёртв, QUIC жив») | форк `submodules/sing-tun` (`stack_system.go`: warn с errno + relisten с повторами + счётчик; `EMFILE` и родственные — ожидание на том же listener'е) | Апстрим сделает acceptLoop устойчивым (или заменит механику system-стека) | держим |
| [041](../../TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md) | WG/AWG-узлы после сна устройства навсегда в ERR (мёртвый 5-tuple), лечит только реконнект; v2 — лечение за ~90 с юзер читает как «протухли» | форк `submodules/wireguard-go` (`device/`: rebind по give-up + досрочный по стале-предикату) + маркер-блок `transport/wireguard/endpoint.go` + lx-файлы `protocol/wireguard/`, `experimental/libbox/` (нудж `RebindStaleEndpoints`) | Триггеры give-up/досрочный: апстрим введёт своё пересоздание bind по провалу цикла рукопожатий (следить за give-up веткой `device/timers.go` при бампах submodule). Нудж: апстрим даст собственный wake-API | держим |
| [045](../../TASKS/045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.ru.md) | Trojan/VLESS-нода с `"tls": {"enabled": false}` роняет весь процесс nil-паникой на первом дозвоне (вкл. URL-тест) | `protocol/trojan/outbound.go`, `protocol/vless/outbound.go` (`// lx: tls-disabled-dialer`) | Апстрим добавит nil-гейт при создании TLS-dialer (как у vmess) или сменит контракт `NewClientWithOptions`; проверять оба файла на мерже | **снят** синком [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26): апстрим `ef408a1e1` вносит тот же nil-гейт байт-в-байт, `trojan/outbound.go` равен апстримному |
| [046](../../TASKS/046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.ru.md) | DNS-сервер с `detour` на мёртвый outbound останавливает ВЕСЬ форвардинг: hijack-DNS ставится синхронно из пакетного цикла стека, а постановка висит в `ConnPool.acquireShared` до DNS-таймаута на каждый уникальный запрос | `route/dns.go`, `route/router.go` (`// lx: dns-hijack-async`, semaphore 256 + go-wrap) | Апстрим сделает постановку exchange неблокирующей (следить за `Client.ExchangeAsync` / `ConnPool` при мержах) | держим |
| [048](../../TASKS/048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.ru.md) | TCP, не дошедший до established (узел молчит/RST/таймаут), роняет весь процесс nil-паникой: `performHandshake` зануляет `ep.h` и отпускает мьютекс до `Close()`, а гейт `handleConnecting` проверяет состояние, но не `h` | на линии 1.15 — нигде: форк-сабмодуль `submodules/gvisor` снят вместе с gVisor ([155](../../TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md)); на линии 1.14 — форк-сабмодуль `submodules/gvisor` ([Leadaxe/gvisor-lx](https://github.com/Leadaxe/gvisor-lx), `// lx:begin handshake-nil-guard`) | ✅ на линии 1.15 апстрим убрал gVisor; в его собственном стеке `tun.Go` класса дефекта нет (проверено по коду 2026-11-05). На линии 1.14: апстрим добавит nil-guard в `handleConnecting` либо занулит `h` под тем же удержанием мьютекса, что и смена состояния; проверять при каждом бампе `sagernet/gvisor` | **СНЯТ** на линии 1.15 |
| [047](../../TASKS/047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.ru.md) | `ResetNetwork` по command-протоколу (смена WiFi↔LTE на старте туннеля) роняет весь процесс nil-паникой: гейт проверяет `Box() != nil`, а `Box` публикуется до `Start()` — поля `NetworkManager` ещё не присвоены | `route/network.go` (`// lx:begin early-rpc-guard`), `experimental/libbox/command_server.go` (4 гейта на `Ready()`), новый `daemon/started_service_ready_lx.go` | Апстрим введёт гейт готовности на ранних command-RPC либо перестанет публиковать `s.instance` до завершения `Start()`; проверять оба файла на мерже | держим |
| [050](../../TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.ru.md) | URL-тест на полуживом узле `vless + xhttp + encryption` виснет навсегда и **переживает остановку ядра**: у XHTTP-conn нет дедлайнов (`Set*Deadline` → `os.ErrInvalid`), `encryption.Handshake` работает без ctx, а `URLTestGroup.Close()` не отменяет идущий прогон — зомби копятся с каждым перезапуском, держат весь массив outbound'ов (2806 узлов при 396–428 МБ) и группа перестаёт публиковать замеры («утерялся пинг») | `transport/v2rayxhttp/conn.go` (дедлайны; сторож ctx снят SPEC 077 — dial паркуется до принятия тела), `protocol/vless/lx_encryption.go` + одна строка `protocol/vless/outbound.go`, `protocol/group/urltest.go` (child-ctx + `cancel` в `Close`) — метка `// lx: 050` | Апстрим даст `net.Conn` с рабочими дедлайнами в потоковых HTTP-транспортах и отменяемый жизненный цикл urltest-прогона (`Close()` гасит идущий тест); проверять `urltest.go` и потребителей `NeedAdditionalReadDeadline` на мержах | держим — фикс в дереве, red/green проверен откатом; read-сторона `encryption`-хендшейка ограничена `guardHandshake` (критерий 2 SPEC 050), стенд `lx-test/zombie` зелёный — был красным на lx.36 и на выпущенном `v1.14.0-lx.39`; живой узел и device-прогон не делались, в поле без жалоб — закрыто владельцем 2026-09-24 |
| [052](../../TASKS/052-NETSTACK_CONNECT_DEADLINE/SPEC.ru.md) | TCP-дайлы через собственный userspace-стек эндпоинта (`tun.Go` из sing-tun: WG/AWG, openvpn, openconnect, MASQUE, tailscale, tailcat) — единственный класс путей дайла без таймаута: на тихой чёрной дыре (Wi-Fi зарезал UDP, мёртвый узел) каждый дайл молча висит всё расписание SYN стека (~63с по константам sing-tun; на 1.14 — ~127с бэкоффа gVisor; домены — до N раз дольше), группе не на что реагировать; полевой дамп — 16 дайлов, припаркованных в `DialTCPWithBind` | `transport/device/connect_deadline_lx.go` (`ConnectContextLx`: бюджет + обоснование) + 2-строчные швы перед `DialTCP` стека в `transport/device/stack.go` (openvpn, openconnect, MASQUE), `transport/wireguard/device_stack.go`, `protocol/tailscale/endpoint.go`, `protocol/tailscale/tailcat_outbound.go` (везде маркер `// lx: SPEC 052`): одноразовый connect-дедлайн `C.TCPTimeout` (15s = бюджет проб), умирает с connect через `defer cancel()` | Апстрим ограничит connect стека сам (следить за вызовами `DialTCP` у `tun.Go` и расписанием SYN в `stack_go_dial.go` при мержах) | держим — стенд (1.14, gVisor): blackhole `2m7.065s`→`15.050s`, warm/wake не задеты; на 1.15 — юнит-тест blackhole через `transport/device` (15с) |
| [053](../../TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.ru.md) | REALITY-узлы на сервере Xray ≥ v26.7.11 **молча** уходят на камуфляжный сайт вместо туннеля: сервер там по умолчанию требует `minClientVer` ≥ 26.3.27, а апстрим объявляет зашитую версию (`1.8.1` с 2023 года, `1.8.2` с 2026-11-14); отказ не даёт ошибки (проброс на `dest` — намеренно, чтобы пробер не отличил REALITY по форме отказа) | `common/tls/reality_client.go` (`// lx: SPEC 053`) — три байта `SessionId[0..2]` = `26, 3, 27` | Апстрим сам поднимет константу (или начнёт брать её из версии билда); файл апстримный и активно трогается (kTLS/ECH/TLS spoof) — проверять на каждом мерже, встречное изменение молча снимет правку | держим — field ✅ 2026-09-13 на стенде SPEC 083 (v26.7.11: `26.3.27` ходит, `1.8.1` отсекается) |
| [083](../../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-083) | REALITY-узлы на сервере Xray ≥ v26.9.8 **молча** уходят на камуфляжный сайт (`reality verification failed`): сервер (`XTLS/REALITY@8cdf7bf`) требует key_share `X25519MLKEM768` перед X25519, а апстрим сам вырезает гибрид из ClientHello (костыль под utls 1.7.2) | `common/tls/reality_client.go` (`// lx: SPEC 083`) — фильтр снят, `AuthKey` по `Ecdhe`, при nil — `MlkemEcdhe` | Апстрим уберёт фильтр сам (issue #4520); проверять на мерже, что **безусловный** фильтр не вернулся (после [089](../../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089) фильтр в файле есть — под `key_share: classical`; страж `TestLxRealityKeyShareDefaultKeepsHybrid`) и `HelloChrome_Auto` несёт гибрид перед X25519 | держим — DEVICE-VERIFIED на стенде (v26.9.9 ходит, v26.7.11/v26.7.28 без регрессии); не-chrome отпечатки гибрида в `metacubex/utls` не несут — `firefox` закрыт форком [086](../../TASKS/086-UTLS_FORK/HISTORY.md#task-086), `safari` — [087](../../TASKS/086-UTLS_FORK/HISTORY.md#task-087); `edge`/`ios`/`android`/`360`/`qq` — по решению владельца остаются, подмена в приложениях |
| [084](../../TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.ru.md) | Переключение вложенного selector'а (Clash API / `SelectOutbound`) при живом соединении через внешнюю группу (DoH с `detour`) — ABBA-дедлок `interrupt.Group`: `Interrupt` внутренней группы держит свой замок и закрывает обёртку внешней, `Close` DoH держит внешний и ждёт внутренний; дальше каждый новый conn через группу виснет в `NewConn` — трафик мёртв до рестарта (issue #20, OpenWrt `lx.35`: 67 goroutine в `Mutex.Lock`). **Наш регресс** с `lx.25`: inbound-обёртка 064 v2 дала второй порядок захвата, у апстрима его нет | `common/interrupt/group.go`, `common/interrupt/conn.go` (`// lx: SPEC 084`) — под замком только снятие записи, нижележащий `Close` после `Unlock` | Апстрим сам вынесет `Close` из-под `access` либо уйдёт inbound-обёртка 064 v2; на каждом мерже проверять, что `Interrupt` и три `Close` не держат замок на время нижележащего `Close` | **снят** синком 109 (2026-09-28): апстрим принял тот же фикс (`0ed951aa0`), `group.go` и `conn.go` равны апстримным, нашего кода от 084 в них не осталось |
| [085](../../TASKS/085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.ru.md) | socks5-outbound: TCP ходит, UDP **молча** нет с серверами, отвечающими на UDP ASSOCIATE BND.ADDR `0.0.0.0`/`::` (типично для публичных прокси; отчёт Cultsonfire 2026-09-14, в Xray те же прокси работают). Клиент sing (`protocol/socks/client.go:161-167`, v0.9.0…v0.9.3, апстримный `dev` тоже) диалит релей по этому адресу как есть, а для Go неопределённый хост = локальная система — датаграммы уходят на `127.0.0.1`, ошибки нет | `protocol/socks/udp_associate_lx.go` (новый: `relayDialer` — обёртка dialer'а для `socks.NewClient`, перехватывает UDP-dial релея; кода sing не копируем, хендшейк остаётся в библиотеке) + `protocol/socks/outbound.go` (`lx:begin socks-udp-bind`, один шов в `NewOutbound`, +5 строк) — unspecified/пустой BND.ADDR → адрес сервера из конфига с портом из ответа (как Xray, `proxy/socks/client.go:97-100`); порт 0 — ошибка; только `version: 5` | Апстрим sing начнёт нормализовать `response.Bind` в `Client.DialContext` — страж `TestLxUpstreamSocksClientDialsUnspecifiedBind` упадёт на бампе sing; тогда снять шов, файл и тесты. **Следить** за контрактом: релей диалится через переданный dialer с сырым BND.ADDR (`client.go:162`) — если sing начнёт диалить мимо dialer'а, фикс отвалится молча; ловит `TestLxRelayDialerNormalisesBind`. На мерже `outbound.go` — шов на месте (`TestLxNewOutboundUDPThroughUnspecifiedBind`) | держим (`lx.39`, задача C) — red/green юнит (записывающий dialer, контракт с sing) + живой round-trip через настоящий `NewOutbound`, `-race`; на узлах репортёра: у выбранного BND `0.0.0.0` (фикс по адресу), но UDP-релей сервера мёртв для любого клиента — остаток жалобы серверный; TUN → socks UDP на AVD подтверждён STUN; через `detour` WARP MASQUE не проверено. **Снят 2026-12-14**, после выпуска lx.56: апстрим закрыл сам синком 2026-12-13: sing [`d8ca16fe2`](https://github.com/SagerNet/sing/commit/d8ca16fe28c6f52beed3007e86fa6589af4419f6), бамп [`4226bb92c`](https://github.com/SagerNet/sing-box/commit/4226bb92c3619ed7b0a877683c01a7a516dfe020) — сделано иначе с тем же эффектом, порт 0 больше не ошибка ([§6](../../TASKS/085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.ru.md#6-чем-закрыто-в-апстриме)); шов и файл патча удалены, тесты поведения остались |
| [086](../../TASKS/086-UTLS_FORK/HISTORY.md#task-086) | REALITY-узлы с `fp=firefox` на Xray ≥ v26.9.8 **молча** уходят на камуфляжный сайт (`reality verification failed`) и после 083: гибридный key_share `X25519MLKEM768` есть только в chrome-пресетах `metacubex/utls` v1.8.7, `HelloFirefox_Auto` там = Firefox 120 без гибрида; metacubex Firefox 148 не несёт (issues закрыты, внешние PR не принимает), апстрим sing-box сидит на той же библиотеке; провайдеры отдают `fp=firefox` прямо в ссылке (singbox-launcher#124) | четвёртый форк-сабмодуль `submodules/utls` = [Leadaxe/utls-lx](https://github.com/Leadaxe/utls-lx): metacubex/utls `v1.8.7` + два cherry-pick из refraction — `fc716b2` (пресет `HelloFirefox_148` + reuse одного X25519-ключа в гибридной и классической записях key share) и `ddebe39` (reuse через байт-маркеры); собственных правок библиотеки нет, единственный конфликт — блок import; `replace` в `go.mod` (`lx:begin utls-firefox148`), путь модуля прежний — linkname `badtls`/`ktls` резолвятся; страж `common/tls/utls_firefox148_lx_test.go` (`"firefox"` = Firefox 148; гибрид перед X25519 по разу у `chrome`/`firefox`; reuse + контракт `AuthKey` 083) | metacubex выпустит тег с Firefox 148 и reuse, либо апстрим sing-box переедет на библиотеку, где он есть, — снять `replace` и сабмодуль (`"firefox"` уже смотрит в `HelloFirefox_Auto`). До тех пор каждый бамп `metacubex/utls` в апстриме = переезд ветки `lx` форка на новый тег с теми же коммитами — с [087](../../TASKS/086-UTLS_FORK/HISTORY.md#task-087) их три (раннбук §1.1); страж-тест упадёт, если `replace` съедет на голый metacubex | держим — стенд на Mac 2026-09-16 (Xray v26.9.9: `fp=firefox` 204, ядро до фикса — `reality verification failed`; v26.7.28/v26.7.11 и `chrome` без регрессии; контроль с dest `www.cloudflare.com` — 204); оба AAR — dry run `lx-release` ✅; field ✅ узел репортёра singbox-launcher#124 через лаунчер (lx.1 — падал, lx.2 — 204); выпущено в v1.14.1-lx.2; остаток — AAR на AVD (LxBox после бампа) |
| [087](../../TASKS/086-UTLS_FORK/HISTORY.md#task-087) | REALITY-узлы с `fp=safari` на Xray ≥ v26.9.8 **молча** уходят на камуфляжный сайт (`reality verification failed`) и после 086: в `metacubex/utls` v1.8.7 `HelloSafari_Auto = HelloSafari_16_0` — гибридного key_share `X25519MLKEM768` у него нет; отпечаток приходит из подписки, пользователь его не меняет | тот же форк-сабмодуль `submodules/utls` ([Leadaxe/utls-lx](https://github.com/Leadaxe/utls-lx)) — третий `cherry-pick -x` из refraction: `aa6edf4` «feat: add safari 26.3» (`HelloSafari_Auto = HelloSafari_26_3` + пресет, +110 строк); конфликтов не было, reuse ключа пресет не использует, собственных правок библиотеки по-прежнему нет; в ядре — только гитлинк, `replace` и маппинг `"safari"` не менялись; страж `common/tls/utls_firefox148_lx_test.go` расширен (`safari` = Safari 26.3; гибрид перед X25519 по разу у `chrome`/`firefox`/`safari`) | metacubex выпустит тег с Firefox 148 + reuse **и** Safari 26.3, либо апстрим sing-box переедет на библиотеку, где они есть, — снять `replace` и сабмодуль. До тех пор каждый бамп `metacubex/utls` в апстриме = переезд ветки `lx` форка на новый тег с теми же **тремя** коммитами (раннбук §1.1); страж-тест упадёт, если `replace` съедет на голый metacubex | держим — стенд на Mac 2026-09-16 (Xray v26.9.9: `fp=safari` 204 ×3, ядро lx.2 — `reality verification failed` ×3; v26.7.28/v26.7.11 — 204, `chrome`/`firefox` без регрессии); выпущено в v1.14.1-lx.3; остаток — AAR на AVD (LxBox после бампа) |
| [088](../../TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.ru.md) | REALITY-узлы **молча** игнорируют `fragment` / `record_fragment`: `RealityClientConfig.ClientHandshake` строит `utls.UClient` на голом соединении, минуя обёртку `tlsfragment` uTLS-клиента; дефолт [060](../../TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md) до REALITY не доходил. После 083 ClientHello = 1720–1885 байт, два TCP-сегмента — на сети репортёра LxBox #142 теряется | `common/tls/utls_client.go` (`wrapClientConn`, `// lx: SPEC 088`), `common/tls/reality_client.go` (`prepareClientHello` — обёртка перед `utls.UClient`) | Апстрим проведёт фрагментацию в REALITY сам — снять helper в пользу его формы. Проверять на мерже: `utls.UClient(` в `reality_client.go` получает результат `wrapClientConn`, а не входной `conn`; страж `TestLxRealityClientHelloGoesThroughFragmentConn` | держим — стражи зелёные, red-check пройден, `lx-build` ✅ (2026-09-17); выпущено в v1.14.1-lx.4; полевой прогон на сети #142 впереди — фрагментация там может и не помочь |
| [089](../../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089) | *(опция, противовес 083)* Нет способа вернуть классический REALITY ClientHello на одном узле: 083 сняла апстримный фильтр `X25519MLKEM768` целиком, а сети, где двухсегментное приветствие теряется, требуют выбора у узла; `fp=edge` даёт эффект как побочный | `option/tls.go` (`reality.key_share`), `constant/tls.go`, `common/tls/reality_client.go` (`// lx: SPEC 089`: `classical` = Build → фильтр → Build, `hybrid` = проверка шара) | Не хотфикс — снимать нечего. Сторожить: фильтр только под `case C.RealityKeyShareClassical`, безусловный уронит `TestLxRealityKeyShareDefaultKeepsHybrid`; появится апстримная опция того же смысла — переехать на её имя | держим — стражи зелёные, `lx-build` ✅ (2026-09-17); выпущено в v1.14.1-lx.4; остаток — проводка в LxBox/лаунчер, стенд по 083 §2 |
| [090](../../TASKS/090-REALITY_SHORT_ID_OVERFLOW_PANIC/SPEC.ru.md) | REALITY `short_id` длиннее 16 hex-символов роняет **весь процесс** паникой `index out of range [8] with length 8` вместо ошибки конфигурации — и в клиенте, и в сервере: `hex.Decode` пишет `len(src)/2` байт в `dst`, не сверяясь с его ёмкостью, поэтому запись уходит за границы `[8]byte` **внутри** `hex.Decode`, а стоящая следом апстримная проверка `decodedLen > 8` мёртвая (до неё управление не доходит). Код апстримный, ровесник REALITY (2023-02/03), в текущем `upstream/stable` дословно тот же. Нечётная длина и не-hex ловятся самим `hex.Decode` ошибкой — уязвима только длина | `common/tls/reality_client.go` + `common/tls/reality_server.go` (`// lx: SPEC 090`) — проверка `len(short_id) > 16` **до** `hex.Decode`, текст ошибки апстримный (`invalid short_id`, на сервере `invalid short_id[<i>]: <value>`); мёртвая проверка после декодирования снята | Апстрим добавит проверку длины до `hex.Decode` (или перейдёт на `hex.DecodeString` + `len`) в обоих файлах. Файлы апстримные и активно трогаются (kTLS/ECH/key_share) — проверять маркер `// lx: SPEC 090` на каждом мерже, встречное переписывание блока молча снимет патч | держим — red/green юниты в `common/tls/reality_client_lx_test.go` (`TestLxRealityShortIDTooLongRejected`, `TestLxRealityServerShortIDTooLongRejected`): до фикса оба роняли процесс тестов паникой в `hex.Decode`, после — 18 hex → `invalid short_id`, 16 hex/пусто → ок, `"abc"`/`"zz"` → `decode short_id`. Найдено DRIFT-инвентарём контракта LxBox на пине `v1.14.1-lx.4`; приложения (LxBox §343, лаунчер) такое значение отбрасывают сами, поэтому их пользователей не било |
| [091](../../TASKS/091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.ru.md) (§1) | `tuic.udp_relay_mode` с опечаткой молча означает `native`: в апстримном `switch` нет ветки `default`, поэтому `"qiuc"`, `"Native"`, `"udp"` и любое другое значение проходят как документированный дефолт, а пользователь, написавший `quic` с опечаткой, получает не тот режим UDP-релея и никакого сигнала об этом. Соседняя опция `congestion_control` при опечатке даёт ошибку `unknown congestion control algorithm: <value>` (из `sing-quic`) — поведение расходится внутри одного outbound'а. Документация апстрима знает ровно два значения. Код апстримный, `switch` без `default` там с появления tuic-outbound'а | `protocol/tuic/outbound.go` (`// lx: SPEC 091`) — ветка `default` с `unknown udp_relay_mode: <value> (expected native or quic)`; `""` по-прежнему = `native`, проверка конфликта с `udp_over_stream` осталась выше | Апстрим добавит `default` в `switch` (или валидацию значения в `option`). Файл апстримный — проверять маркер `// lx: SPEC 091` на каждом мерже: встречное переписывание блока молча вернёт тихий дефолт | держим — юниты `protocol/tuic/udp_relay_mode_lx_test.go` (`TestLxTUICUnknownUDPRelayModeRejected`, `TestLxTUICKnownUDPRelayModesAccepted`, `TestLxTUICUDPOverStreamConflictStillWinsOverTypo`), red-check пройден — до фикса `"qiuc"` конструировался без ошибки. Найдено DRIFT-инвентарём контракта лаунчера (DRIFT 131 §8.3) |
| [092](../../TASKS/092-INIT_ERROR_NAMES_TAG/SPEC.ru.md) | Отказ `box.New` на конфиге называет элемент **только индексом**: `initialize outbound[0]: invalid short_id`. Приложения-потребители (LxBox §455, лаунчер, `lxd apply`) показывают текст ядра дословно, а у пользователя в подписке сотня узлов с тегами, а не с номерами, — по индексу он не находит, какой именно узел чинить. При этом тип и тег в каждом из шести циклов инициализации **уже вычислены** рядом, для имени логгера (`outbound/vless[proxy-de-1]`), и ошибка просто их не использует. Код апстримный, форма ошибки не менялась с появления менеджеров | `box.go` (`// lx: SPEC 092`, шесть строк) — хвост ` <type>[<tag>]` перед двоеточием во всех шести индексированных циклах (DNS server, endpoint, inbound, service, outbound, certificate provider): `E.Cause(err, "initialize outbound[", i, "] ", outboundOptions.Type, "[", tag, "]")`. Апстримный префикс `initialize <kind>[<i>]` сохранён дословно — на него могут матчить существующие парсеры; ошибки внутри конструкторов не тронуты | Апстрим включит тип и/или тег в текст ошибок инициализации `box.New` (в любой форме — хвостом, префиксом, полем структуры). Файл апстримный и несёт швы других SPEC — проверять маркер `// lx: SPEC 092` на каждом мерже: встречное переписывание цикла молча вернёт голый индекс | держим — страж `lx-test/initerr/init_error_names_tag_lx_test.go` (`with_utls`): outbound `vless` с тегом → `initialize outbound[0] vless[proxy-de-1]: `, без тега → `outbound[0] vless[0]`, inbound `mixed` → `initialize inbound[0] mixed[in-local]: `; red-check пройден — до фикса все три давали голый индекс. Пожелание LxBox от 2026-09-18 после приёма lx.5 |
| [093](../../TASKS/093-GRPC_SERVICE_NAME_CUSTOM_PATH/SPEC.ru.md) | gRPC-транспорт не умеет **многосегментный** путь: `service_name: "a/b"` уходит на провод как `/a%2Fb/Tun`, и сервер Xray, у которого `serviceName` задан формой абсолютного пути (`"/a/b/Tun"` — документированная конвенция Xray, сравнение пути строгое), отвечает `v2ray-grpc: unexpected status: 404 Not Found`. Формы `/a/b/Tun` у нас не было вовсе: ведущий `/` просто экранировался вместе со всем именем. Заявка лаунчера #130 (2026-09-18), тот же класс жалоб разбирался 2026-09-03 | `transport/v2raygrpclite/client.go` + `transport/v2raygrpclite/server.go` + `transport/v2raygrpc/custom_name.go` (`// lx: SPEC 093`) — путь и имя стрима берутся из форк-нативного helper'а `common/grpcname` (дословный порт `getServiceName`/`getTunStreamName` Xray): ведущий `/` = custom path (посегментный `PathEscape`, последний сегмент = имя стрима, хвост `\|…` отброшен), без ведущего `/` — байт в байт прежнее поведение. Опции не добавлялись, валидации нет — форму задаёт содержимое `service_name`, как у Xray | Апстрим примет конвенцию custom path (или эквивалент — любой способ задать многосегментный путь) в `v2raygrpclite`. Файлы апстримные — проверять маркер `// lx: SPEC 093` на каждом мерже: встречное переписывание строки пути молча вернёт `%2F` и 404 против Xray. Helper `common/grpcname` — форк-нативный пакет, снятию не подлежит (после снятия патча просто останется неиспользуемым) | держим — стражи `transport/v2raygrpclite/service_name_lx_test.go` (h2-стенд «lite client → lite server» на loopback + путь на проводе), `common/grpcname/grpcname_test.go` (табличный юнит по §1.1 целиком) и `transport/v2raygrpc/custom_name_lx_test.go`; red-check пройден — до фикса `/a/b/Tun` давал «bad path». ⚠️ Против **живого Xray** не прогонялось (сверка по исходникам Xray/grpc-go, SPEC §1.0); выпущено в `v1.14.1-lx.8`, жалоб нет — закрыто владельцем 2026-09-24 |
| [060](../../TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md) | TLS-outbound (VLESS/trojan/vmess/anytls/shadowtls/http/masque h2) через `detour` молча не поднимается на части релеев: `tls handshake: EOF` через 12–17 с или чужой ключ. Релей (Xray `sniffing.destOverride` без `routeOnly`) читает SNI из ClientHello и уводит соединение по этому имени; разрезанный на TLS-записи ClientHello сниффер не разбирает. Причина **вне ядра** — настройка чужого релея; route-action `tls_fragment` до внутреннего дайла не достаёт. До 2026-11-12 объяснялось PMTU-дырой — см. HISTORY задачи | `common/tls/client.go` (`// lx: SPEC 060`) — `record_fragment` включается по умолчанию, когда `DialedThroughDetour`; +1 поле в семи протокольных outbound'ах | Снимается вместе с реализацией [019-SNIFF_GUARD](../019-SNIFF_GUARD/FEATURE.ru.md) (задача 060 переписана 2026-11-13): в новой модели дефолта нет, защита включается явно. До неё — файлы апстримные, проверять на каждом мерже. Явный `"record_fragment": false` — отказ от дефолта ([156](../../TASKS/156-RECORD_FRAGMENT_EXPLICIT_FALSE/SPEC.ru.md)). С [165](../../TASKS/073-CHAIN/HISTORY.md#task-165) пакетный разрез `fragment` узла на соединении без сокета ядра снимает фильтр `lx.detour.strip`; `record_fragment` он не трогает | держим до реализации 019 — матрица 38/38 на живых узлах |
| [064](../../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.ru.md) | `interrupt_exist_connections` у `selector` мёртв для пользовательского трафика: переключение узла внутри группы не рвёт активные соединения, старый узел доживает до своего таймаута, помогает только Stop/Start. У `urltest` бага нет. Дефект апстримный и ровесник самой фичи (`c320be75a`, 2023-09-15, v1.10.0); в апстриме заведён дважды (issues #4281, #2625), фикс-PR #4285 завис с раздутым диффом | Было: `protocol/group/selector.go` — обёртка входящего conn в `interruptGroup` (`NewConn`/`NewSingPacketConn`, подход PR #4285) и порт `SingPacketConn` в `common/interrupt`. Сейчас нашего кода нет | Выполнено: апстрим `03335338a` (v1.14.4) убрал `Selector.NewConnection`/`NewPacketConnection`, группы разворачивает роутер и крепит соединение через `AttachConnection` | снято — вставка ушла с синком v1.14.4, `SingPacketConn` удалён 2026-11-12; страж `interrupt_selector_lx_test.go` |
| [069](../../TASKS/069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.ru.md) | Windows: default-адаптер вне v6-стека (снятая галка «IP версии 6» — типовая корпоративная/«оптимизированная» машина) → `IPV6_UNICAST_IF` даёт WSAEINVAL на каждом bind, `Open` закрывает уже открытый v4-сокет, `BindUpdate` к этому моменту закрыл старый bind — устройство без сокетов, **все** WG/AWG-эндпоинты мертвы со старта («address family not supported by protocol»); ребинды SPEC 041 бьют в ту же стену | форк `submodules/wireguard-go` (`conn/bind_std.go` + `conn/lx_family_{default,windows}.go`, `// lx: SPEC 069`) | Апстрим научит `Open` переживать пофамильный провал bind шире EAFNOSUPPORT (или перестанет ронять соседний сокет); следить за обработкой ошибок вокруг `listenNet` в `conn/bind_std.go` при каждом бампе сабмодуля — переписывание блока молча снимет патч | держим — юниты зелёные (darwin `-race`), windows cross-build/vet чистые; на машине репортёра не гонялось, в поле с `lx.27-rc.1` без жалоб — закрыто владельцем 2026-09-24; синк [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166): апстрим `afd160a` закрыл затирание порта, наша подстановка снята; Windows-предикат и nil-guard держим |
| [072](../../TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.ru.md) (поглотила 070 + 071) | Семья полевых отказов жизненного цикла WG-эндпоинта, три дампа: (1) стоп во время долгого старта ронял процесс SIGSEGV'ом (`CloseService` конкурентно с `Box.Start`, nil tun-device); (2) полумёртвый detour-узел (VLESS+XHTTP) замораживал сетевую машинерию процесса на десятки минут — dial без дедлайна в непрочитанном upload-пайпе под `connAccess`, pause-колбэки под замком `sing`; (3) на rc.2 с обоими фиксами — снова 38-мин фриз: error-ветки raise закрывали `created` (сторож 050 снимался), не разбивая пайп, а 15-с дедлайн дайла, ездивший на ctx запроса, рвал живые detour-conn'ы (реконнект-цикл, умножавший заходы в дыру); лечит только force-stop | `protocol/wireguard/endpoint.go` + `box.go` (`// lx: SPEC 070`: `Start` под `resumeMu` + гейт `closing`, CAS в `Close`), `transport/wireguard/client_bind.go` + `endpoint.go` (`// lx: SPEC 071`: дедлайн `C.TCPTimeout` на dial + async latest-wins pause-диспатч), `transport/v2rayxhttp/conn.go` (`// lx: SPEC 072`: `fail()` рвёт upload-пайп на провале raise; conn-scoped ctx запросов; per-post бюджет packet-up; `Close` рвёт pending RoundTrip) | Механизм 1: апстрим сериализует жизненный цикл (следить за локами вокруг `instance.Start()` в `daemon/started_service.go`). Механизм 2: апстрим ограничит dial в `connect()`; `sing` перестанет звать pause-колбэки под `d.access` (следить при бампах). Механизмы 3–4 — постоянный контракт форк-нативного пакета `v2rayxhttp`, снятия нет (инварианты пришпилены `raise_failure_test.go`) | держим — юниты red/green всех четырёх механизмов + `-race` сюиты зелёные; на профиле дампа не гонялось, в поле с `lx.27-rc.4` без жалоб — закрыто владельцем 2026-09-24; в окне start/close живут ещё 3 апстрим-гонки без крашей (см. SPEC 072) |
| [111](../../TASKS/111-TAILSCALE_CONTROL_NOISE_443/SPEC.ru.md) | Tailscale-узел за DPI после каждого старта ~15 мин без связи с координатором (консоль: offline; exit node живёт на старой карте через DERP): канал на порт 80 замерзает после `Upgrade`, tailscale шлёт запросы в тот же мёртвый сокет и уходит на 443 только когда ОС закроет сокет | `protocol/tailscale/control_https_lx.go` (новый файл): `TS_FORCE_NOISE_443=true`, если не задан явно | tailscale рвёт соединение по таймауту долгого опроса, или переходит на 443 сам, или sing-box даёт опцию транспорта координатора (проверять при бампе `sagernet/tailscale`) | держим — юнит зелёный; полевая проверка на роутере после выката |
| [113](../../TASKS/113-TAILSCALE_ALWAYS_DERP_REBIND_LEAK/SPEC.ru.md) | `TS_DEBUG_ALWAYS_USE_DERP=true` + любой `Rebind()` magicsock: прежняя заглушка-сокет не закрывается, приёмная горутина wireguard-go виснет, `device.Close()` ждёт её вечно — lxd Stop/Apply не возвращаются | нет патча (понадобился бы форк `sagernet/tailscale` или lx-опция `force_derp` в endpoint'е) | апстрим tailscale закрывает прежний pconn в ветке `debugAlwaysDERP()` `bindSocket` (проверять при бампе `sagernet/tailscale`) | **не планируется** — переменную на стендах со штатным Stop/Apply не использовать |
| [130](../../TASKS/130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC/SPEC.ru.md) | Windows 7: ядро с lx.14 не стартует — `watch registry key …Tcpip\Parameters\Interfaces: The parameter is incorrect` ([issue #38](https://github.com/Leadaxe/sing-box-lx/issues/38)): апстримный DNS-наблюдатель sing-tun `bca4bf0` регистрирует `RegNotifyChangeKeyValue` с `REG_NOTIFY_THREAD_AGNOSTIC` (Win8+) | форк `submodules/sing-tun` (`monitor_windows.go`: фоллбэк без флага + регистрация на прибитом потоке, `// lx: SPEC 130`) | Апстрим sing-tun перестанет требовать флаг либо сборки sing-box откажутся от Win7 | **снят** синком [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26, решение владельца): апстрим sing-tun `0f4b046` удалил наблюдатель реестра, `monitor_windows.go` форка равен апстримному, патчить нечего |
| [136](../../TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.ru.md) | `Box.Start` стоит 10–16 с на стадии `Started` ([issue #49](https://github.com/Leadaxe/sing-box-lx/issues/49)): апстримный `ReferenceManager.Start` синхронно вызывает `update()` → `SetKeepIdleConnections(false)` неиспользуемому mux-outbound'у → sing-mux `Client.CloseIdleConnections` → `c.access.Lock()`, а замок держит URL-тест с `PostStart` — `Client.offer` не отпускает `access` на весь `offerNew()` (сетевой dial); старт ядра ждёт чужой handshake | `route/reference.go` (`// lx: SPEC 136`: первый `update()` в горутине перед `loop()`, `update` остаётся однопоточным) | Апстрим перестанет вызывать `update()` на стартовом пути **или** sing-mux перестанет держать `access` поверх `offerNew()` | держим; юнит red/green + `-race`; на устройстве репортёра не прогонялось |
| [139](../../TASKS/139-CONNECTION_TEST/SPEC.ru.md) | Гонка данных на `selectedOutboundTCP/UDP` группы urltest: `performSelectionUpdate` пишет под `updateAccess`, а `Select`/`Now`/`References` читают без замка (апстрим); после SPEC 136 первый `update()` идёт в горутине, и `References` ловит гонку на старте — стенд SPEC 139 под `-race` красный на критерии 9 | `protocol/group/urltest.go` (`// lx: SPEC 139`: поля читаются через `selectedLx()`, пишутся через `setSelected*Lx()` под отдельным `selectedAccess sync.RWMutex` — читатели не ждут пробу под `updateAccess`), хелперы в `urltest_selected_lx.go` | Апстрим защитит чтения `selectedOutbound*` замком или атомиком | **снят** синком [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26): апстрим `37fffa325` сделал `selectedOutboundTCP/UDP` атомиками, `selectedAccess` удалён, `selectedLx`/`setSelected*Lx` — обёртки над `Load`/`Store` |
| [147](../../TASKS/147-CACHEFILE_RELEASE_TAKEOVER/SPEC.ru.md) | Старт после зависшей остановки падает с `initialize cache-file: timeout` ([issue #61](https://github.com/Leadaxe/sing-box-lx/issues/61)): апстримный `cachefile` держит `cache.db` до последнего шага `Scope.Close` (первый внутренний сервис — закрывается последним), bbolt держит `flock` на собственном открытом файловом описании, и второй `Open` в том же процессе конфликтует; зависший Box того же процесса (LxBox, следствие 146) держит файл навсегда, новый ждёт 10 с и падает, самолечение блокировку не лечит | `experimental/cachefile/release_lx.go` (новый: идемпотентный `Release()`, процессный реестр по пути, перехват перед `bbolt.Open`, засев метаданных FakeIP), вставки `// lx: SPEC 147` в `cache.go` (`releaseState`, `scope.Add(c.Release)`, флаг `released` в `view`/`batch`/`update`/`resetDB`) и `fakeip.go` (`FakeIPMetadata`/`FakeIPReset`); `box.go` не тронут | Апстрим перестанет держать `cache.db` до конца `Scope.Close` (освободит файл раньше компонентов или даст cachefile собственный перехват) **или** даст `bbolt.Open` путь без ожидания при блокировке из того же процесса; на мерже конфликт в `Start`/`start` cachefile — сверить SPEC §2 | держим; пять юнитов под `-race`, пакет в lx-ci; на устройстве не прогонялось; синк [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166): FakeIP-половина (досыл и засев метаданных) снята — апстрим `e13e6ce67` пишет метаданные синхронно и не стирает их при чтении; перехват `cache.db` держим |
| [150](../../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.ru.md) | `hysteria2`/`tuic` через потоковый `detour` (vless UDP/XUDP над ws, gRPC, XHTTP): quic-go читает датаграмму в буфер 1452 байта и закрывает транспорт на любой ошибке чтения, кроме временной и `EMSGSIZE`; сокет ядра датаграмму длиннее молча усекает, а читатели sing (`vless.PacketConn.Read`, `XUDPConn.ReadPacket`) отдают `io.ErrShortBuffer` — PMTUD-зонд сервера или датаграмма с заголовком обфускации сверх 1452 убивает сессию. Тот же дефект у нашего `masque` h3 замерен на стенде 2026-11-01 (двенадцать зондов WARP 1453–1462 байт); для hysteria2/tuic выведен из кода, живого сервера за релеем не было | `protocol/hysteria2/outbound.go`, `protocol/tuic/outbound.go` — по одной строке `Dialer: lxdatagram.Dialer(outboundDialer, logger)` (`// lx: SPEC 150`); логика в `common/lxdatagram` (сокет ядра проходит нетронутым, потоковый conn читается в буфер 65535 и усекается до буфера вызывающего) | Апстрим (sing-quic или quic-go) начнёт переживать `io.ErrShortBuffer` на detour-conn — либо `qtls.Dial`/`CreateTransport` обернут conn сами, либо `Transport.listen` перестанет закрываться на нём; на мерже сверять маркер в обоих `outbound.go` и чтение в `basicConnectedConn.ReadFrom` | держим; юниты `common/lxdatagram`, red/green на пути `masque`; `protocol/hysteria2` и `protocol/tuic` добавлены в lx-ci; живого сервера hysteria2/tuic за релеем не прогонялось |
| [152](../../TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.ru.md) | Туннель (`masque`, `trusttunnel`, `hysteria2`, `tuic`) с `detour` на селектор остаётся на старом узле после смены выбора, пока жива сессия: подложка сессии дайлится в контексте первого пользовательского соединения, роутер пометил его внешним, и селектор без `interrupt_exist_connections` её не рвёт. Апстрим закрыл это у mux/anytls/ssh/snell (`ContextForMultiplexSession`), у hysteria2/tuic — нет; наши masque/trusttunnel повторяли паттерн. WG/AWG не затронуты (bind дайлит из своего контекста) | `common/dialer/session_lx.go` (`NewSessionDialerLx`), обёртка внутри `lxdatagram.Dialer` (шов hysteria2/tuic — строка SPEC 150, новых правок в апстримных файлах нет), конструкторы `protocol/masque` и `protocol/trusttunnel` | Апстрим применит `ContextForMultiplexSession` к подложке hysteria2/tuic — шов в `lxdatagram.Dialer` снять; masque/trusttunnel — наш код, остаётся | держим; юниты `common/dialer`, `common/lxdatagram`; живой стенд смены узла не прогонялся |
| [157](../../TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.ru.md) | DNS-сервер `tcp` с `detour` через прокси теряет запросы пачками — в логе серии `dns: short read` до 190 в секунду ([issue #77](https://github.com/Leadaxe/sing-box-lx/issues/77)): потоковый DNS пишется в одно соединение из многих горутин без замка с обеих сторон туннеля, а прокси-соединения VLESS / sing-mux (и shadowsocks на клиенте) пишут заголовок протокола первым `Write` под голым `bool`. Клиент (`queryMultiplexer.exchangeAsync`) шлёт заголовок запроса дважды — поток рвётся молча (`EOF`); сервер (`HandleStreamDNSRequest`, ответы из `go writeStreamResponse`) шлёт заголовок ответа дважды — клиент читает длину 0, это и есть `short read` | `dns/transport/multiplexer.go` (`// lx: SPEC 157`: `writeAccess` в `multiplexConn`, `options.write` под ним); `protocol/dns/stream_write_lock_lx.go` (новый: `serialWriteConn`), обёртка перед циклом в `route/dns.go`, `protocol/dns/outbound.go`, `service/resolved/service.go` (`// lx: SPEC 157`) | Клиент: апстрим сериализует запись в `queryMultiplexer` сам или перестанет писать в одно соединение из нескольких горутин. Сервер: апстрим сериализует запись ответов в `HandleStreamDNSRequest` или sing-vmess / sing-mux сделают первый `Write` потокобезопасным. Стражи — `multiplexer_write_lock_lx_test.go`, `handle_write_lock_lx_test.go` (через настоящий `Outbound.NewConnection`), `route/dns_stream_write_lock_lx_test.go`, `service/resolved/stream_write_lock_lx_test.go` | **снят** синком [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26): апстрим `3d071e6e4` сериализует запись и в мультиплексоре, и в ответах потокового DNS; `stream_write_lock_lx.go` удалён, четыре файла равны апстримным, стражи 157 оставлены и проходят на апстримном коде |
| [158](../../TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.ru.md) | WG/AWG-туннель под нагрузкой раздувает память процесса на десятки и сотни МБ: апстримный `wireguard-go` читает датаграмму и пакет из TUN в буфер 64 КБ, и этот буфер едет с пакетом через очередь шифрования или расшифровки и очередь пира; 1,4-КБ пакет в очереди держит 64 КБ, тысяча пакетов — 64 МБ в каждом направлении. Видно, когда канал быстрее процессора (роутеры, телефоны); отчёт KeenProxy — около 300 МБ на Keenetic при 300–400 Мбит/с ([wireguard-go-awg2-lx#5](https://github.com/Leadaxe/wireguard-go-awg2-lx/pull/5)). NanoPi: очередь в ~1000 пакетов — 66 МБ на приёме (117–130 МБ на настоящих сокетах) и 64 МБ на отправке | форк `submodules/wireguard-go` (`f1e73df`, [PR №6](https://github.com/Leadaxe/wireguard-go-awg2-lx/pull/6)): новый `device/lx_packet_sized.go` + помеченные вставки в `receive.go`, `send.go`, `pools.go`, `device.go` (+43 −13). На приёме сообщение копируется в 2-КБ буфер при чтении, слот остаётся у приёмной рутины; на отправке буфер чтения из TUN берётся по MTU. В ядре — `transport/wireguard/port_merge_lx.go`: метод `MergesWrites` обёртки устройства, чтобы TUN со склейкой получал полные буферы | Апстрим (`WireGuard/wireguard-go` или `sagernet/wireguard-go`) перестанет возить буфер `MaxMessageSize` с пакетом в очереди — в `RoutineReceiveIncoming` и `RoutineReadFromTUN` появится своё выделение по размеру; проверять на каждом мерже апстрима в форк | держим; выходит в lx.36. После правки очередь стоит 4 и 2 МБ; пик RSS между двумя экземплярами ядра на NanoPi ниже на 30–45 МБ при той же скорости; `-race` на darwin, полный набор `device`/`conn` на linux/arm64, живой прогон релиз-кандидата (10 циклов старт/стоп, SOCKS и TUN). На Linux с GSO на TUN-входе приём остаётся в слотах (защита склейки). Не проверено: Android-устройство, живой канал |
| [160](../../TASKS/160-WG_DIRECT_SEND_COST/SPEC.ru.md) | Отдача WG/AWG-туннеля без `detour` примерно на 22 % медленнее и на 29 % дороже по процессору на байт, чем того же туннеля через `detour` → `direct` (NanoPi: 120 против 154 Мбит/с). Слой сокета апстримного `wireguard-go` после каждой отправки и каждого чтения обнуляет все 128 заготовленных сообщений, хотя стек туннеля отдаёт по одному пакету: около 7 % процессора узла. Заодно: повтор отправки после отказа системы в UDP GSO отправлял первую датаграмму с хвостом из склеенных сегментов ([issue №81](https://github.com/Leadaxe/sing-box-lx/issues/81)) | форк `submodules/wireguard-go` (`34269a2`, [PR №7](https://github.com/Leadaxe/wireguard-go-awg2-lx/pull/7)): новый `conn/lx_messages.go` + три помеченные вставки в `conn/bind_std.go` — уборка идёт до первого нетронутого сообщения, чтение без склейки ядра — только в сообщения с буфером, при повторе список буферов сообщения заменяется. Второй причиной разрыва, неподключённым сокетом, занимается необязательный ключ `lx.wg.connected_socket` той же задачи (`012c2e9`) — это наша настройка, не исправление | Апстрим (`sagernet/wireguard-go`) перестанет обнулять всю заготовку при возврате — или слой сокета будет заменён другим; проверять на каждом мерже апстрима в форк | держим; выходит в lx.36. Готовая сборка на NanoPi против прежней: скачивание 103,1 → 118,9 Мбит/с, отдача 127,0 → 140,0, процессор клиента на байт −13 % и −8 %; полный набор `conn`/`device` на linux/arm64. Не проверено: настоящая сетевая карта, живой туннель на Windows и macOS |
| [161](../../TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.ru.md) | HTTP outbound держит горутины и сокеты без предела, если прокси принял TCP и CONNECT и замолчал ([issue #74](https://github.com/Leadaxe/sing-box-lx/issues/74)): `ConnectionManager.NewConnection` дозванивается без дедлайна, а HTTP-клиент из `sing` прерывает ожидание ответа только по отмене контекста — закрытие клиентского соединения до него не доходит. Стенд на lx.33: 768 попыток → 780 горутин и 1546 fd, после восстановления прокси не освобождаются | На линии 1.15 `transport/http/handshake_lx.go` (`handshakeContextLx`, предел контекстом 15 с) + три помеченных места в `transport/http/client_h2.go` и `tunnel_client.go` (`// lx: SPEC 161`); на линии 1.14 `protocol/http/handshake_lx.go` (обёртка дайлера ставит сторож после нижележащего дозвона, 15 с) + два помеченных места в `protocol/http/outbound.go` | Апстрим или `sagernet/sing` ограничит обмен CONNECT сам — закрывая сокет при отказе и не трогая время жизни успешного туннеля; на мерже сверять `Client.DialContext` в `sing/protocol/http` и оба маркера, перед снятием прогнать `handshake_lx_test.go` (линия 1.14; для 1.15 см. статус) | **снят** синком [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26, решение владельца): `sing` `963f5b53e` ограничивает CONNECT сам (`HandshakeTimeout` = `C.TCPTimeout` после нижележащего дозвона, сокет закрывается по контексту); `handshake_lx.go` удалён, `outbound.go` равен апстримному. `TestLxHTTPConnectOutage` и `TestLxHTTPConnectWatchdogRace` стерегут апстримный механизм. **Возвращён** синком [171](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171) (2026-12-01): апстрим v1.14.7 (`67e6c92cd`) убрал `HandshakeTimeout`, в `sing` его тоже нет; `handshake_lx.go` и оба маркера на месте — **держим**, выходит в lx.44. **На линии 1.15** форма другая: HTTP-outbound там на апстримном `transport/http`, обёртка над клиентом `sing` неприменима; апстрим в `1.15.0-alpha.18` убрал свои ограничения обмена CONNECT, вместо них шов `handshakeContextLx` (`transport/http/handshake_lx.go`, `C.TCPTimeout`) в трёх помеченных местах — `connectAndClose` и `roundTripHTTP2` в `client_h2.go`, `openTunnelHTTP1AndClose` в `tunnel_client.go`; стражи — `TestLXConnectHandshakeBounded` и `TestLXConnectHandshakeBoundLeavesTunnel` (CONNECT по HTTP/1). Снимать, когда апстрим вернёт ограничение сам |
| [161](../../TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.ru.md#рукопожатия-других-прокси-узлов) (расширение) | `socks`, `httpupgrade` (VLESS/VMess/Trojan) и `shadowtls` v3 на стандартном TLS держат открытие соединения без предела, если сервер узла принял TCP и замолчал: рукопожатие SOCKS и TLS ShadowTLS ждут на контексте без дедлайна, обмен upgrade идёт вовсе без дедлайна и контекста; уход клиента дозвон не отменяет. На стенде SPEC 138 — socks-сервер под `kill -STOP` | `common/lxhandshake/` (ограничение по контексту после TCP-дозвона и сторож на соединении, 15 с) + помеченные места `// lx: handshake-timeout`: обёртка дайлера и блоки в `DialContext`/`ListenPacket` `protocol/socks/outbound.go`, блок в `DialContext` `transport/v2rayhttpupgrade/client.go`, строка в `protocol/shadowtls/outbound.go` (+ `protocol/shadowtls/handshake_lx.go`) | По месту: SOCKS-клиент `sing` сам ограничит рукопожатие по времени; клиент `httpupgrade` сам ограничит обмен upgrade по времени и контексту; `sing-shadowtls` или вызов в `outbound.go` применит таймаут к `DefaultTLSHandshakeFunc`. На мерже сверять маркеры; перед снятием прогнать `*handshake*_lx_test.go` этого места | **снят** синком [166](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26, решение владельца): апстрим ограничил все три места сам (`8a1ddcebd` SOCKS, `27c872d81` httpupgrade, `c7f675a68` ShadowTLS); `common/lxhandshake/` и `protocol/shadowtls/handshake_lx.go` удалены, `socks`/`httpupgrade`/`shadowtls` равны апстримным по этим местам. Тесты socks и httpupgrade остались стражами апстримного механизма. SOCKS **возвращён** синком [171](../../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171) (2026-12-01): апстрим v1.14.7 (`67e6c92cd`) убрал `SetHandshakeTimeout`; `common/lxhandshake` (`Context` + `Dialer`) и швы в `protocol/socks/outbound.go` на месте — **держим**, выходит в lx.44. httpupgrade и ShadowTLS v3 по-прежнему ограничивает апстрим, наших швов там нет |
| [162](../../TASKS/162-HTTP_FORWARD_CLIENT_GONE/SPEC.ru.md) | Режим прокси (`http`, `mixed`): обычный `http://`-запрос к молчащему сайту держит соединение через узел без предела, хотя клиент уже ушёл, — пока прокси ждёт ответа, сокет клиента никто не читает ([issue #84](https://github.com/Leadaxe/sing-box-lx/issues/84)). CONNECT, SOCKS, TUN, HTTP/2 и HTTP/3 не затронуты | линия 1.15: `transport/http/forward_watch_lx.go` + вставки `// lx: SPEC 162` в `transport/http/forward.go` и `server_h2.go`; на 1.14 патча нет | Апстрим сам начнёт следить за клиентом во время ожидания ответа в HTTP/1.x `serveForward` (как делает для HTTP/2 через контекст запроса); на мерже сверять `forward.go` | держим на `lx-1.15` (2026-11-26, тесты пакета на loopback под `-race`, red/green); на 1.14 не чиним — решение владельца 2026-11-25; HTTP/2 и HTTP/3 — как у апстрима |
| [163](../../TASKS/163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.ru.md) | Узел с `tls.fragment`: если сервер принял TCP, но не подтверждает данные, рукопожатие висит до закрытия box ([issue #85](https://github.com/Leadaxe/sing-box-lx/issues/85)). Ожидание ACK между кусками ClientHello слушает только контекст TLS-конфига, а закрытие соединения по таймауту рукопожатия ждёт, пока цикл ожидания отпустит дескриптор | `common/tlsfragment/conn_lx.go` (`Close` обрывает ожидание до закрытия сокета, бюджет 10 с на первую запись) + поле и вызов в `common/tlsfragment/conn.go` (`// lx: SPEC 163`) | Апстрим начнёт прерывать ожидание ACK по контексту рукопожатия или по закрытию соединения; на мерже сверять `conn.go` и `wait_*.go`, перед снятием прогнать `conn_ackwait*_lx_test.go` | держим — red/green тест на darwin под `-race`; Linux на стенде не проверен, в lx-ci тесты не бегут (нет macOS-джобы) |
| [170](../../TASKS/170-STUN_NAT_TYPE_RTO_CAP/SPEC.ru.md) | Определение типа NAT в STUN-тесте через холодный узел ждёт дольше таймаута клиента: интервал повтора `3 × задержка первого запроса` без верхней границы, а первый запрос включает рукопожатие прокси; два молчащих шага фильтрации — `14·RTO`, 33 с при задержке 0,8 с. RTO ограничен 1 с и после проверки mapping пересчитывается по наименьшей задержке; повторы не урезаны. | `common/stun/rto_lx.go` + вставки `// lx: SPEC 170` в `common/stun/stun.go` | апстрим ограничит RTO или станет считать его без рукопожатия | держим; loopback-тест, с живым сервером через узел не прогонялось; выпущено в `v1.14.6-lx.43` |
| [173](../../TASKS/173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.ru.md) | Linux с `auto_redirect`: после остановки sing-box `rp_filter` остаётся 0 на всех интерфейсах, `all` и `default` до перезагрузки — защита от подмены адреса выключена. Ненулевые значения запоминаются до обнуления и возвращаются при закрытии последнего auto-redirect, если ключ всё ещё 0; смена, возврат и «запоминать нечего» пишутся в лог; forwarding и `accept_ra` как у апстрима | форк `submodules/sing-tun` (`redirect_rpfilter_linux.go` + вставки `// lx:` в `redirect_linux.go`) | апстрим начнёт возвращать `rp_filter` при закрытии auto-redirect или перестанет его обнулять | держим; netns-стенд на ubuntu-раннере: lx.45 оставляет 0, с правкой значения исходные |
| [175](../../TASKS/175-TAILSCALE_STATE_RECOVERY/SPEC.ru.md) | Tailscale-endpoint с испорченным `tailscaled.state` (обрезан, мусор, `null`) не даёт стартовать всему box: tsnet не разбирает файл, `Start` возвращает ошибку `json.Unmarshal`, и ядро останавливает всё. Так же весь box роняет любая другая ошибка старта tailscale-endpoint'а | `protocol/tailscale/start_failure_lx.go`; вставки в `endpoint.go`, `status.go`, `ping.go`, `certificate_provider.go` | Апстрим сам начнёт переживать битое состояние и отказ одного endpoint'а | держим с lx.50 |
| [177](../../TASKS/177-DNS_UDP_QUERY_RETRANSMIT/SPEC.ru.md) | DNS-сервер типа `udp`: одна потерянная датаграмма подвешивает запрос на весь таймаут 10 с. Транспорт пишет запрос один раз, а повторный вопрос клиента ждёт за первым обменом и до сервера не доходит. Неотвеченный запрос повторяется через 1, 2 и 4 с по тому же соединению, побеждает первый ответ ([алгоритм](../../TASKS/177-DNS_UDP_QUERY_RETRANSMIT/ALGORITHM.ru.md)); `tcp`, `tls`, `https`, `h3`, `quic` не затронуты | `dns/transport/udp_retransmit_lx.go` + две вставки `// lx: SPEC 177` в `dns/transport/udp.go` | Апстрим сам начнёт повторять неотвеченный UDP-запрос | держим с lx.51; тесты правил под `-race`, пакет в lx-ci; стенд NanoPi 2026-12-08: без правки первый запрос после старта висит 10 с, с правкой отвечен за 1 с, шесть стартов из шести |
| [178](../../TASKS/178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.ru.md) | Применение конфига с endpoint'ом `tailscale` не возвращается: закрытие endpoint'а встаёт в `netstack.Impl.Close` из tailscale v1.102.1, который отменяет единственного читателя исходящей очереди на 512 пакетов, а потом `Stack.Close` из gVisor пишет в неё по RST на каждое TCP-соединение блокирующей записью; очередь закрывается только позже, в `Stack.Wait`, и RST, которому не хватило места, ждёт вечно | `protocol/tailscale/close_netstack_lx.go` (новый: снять сетевой интерфейс netstack до `tsnet.Server.Close`), одна строка `// lx: SPEC 178` в `endpoint.go` (`postStart`, `scope.Add`) | Линия 1.15 (в её tailscale нет gVisor-netstack) **или** tailscale сам закроет очередь до обрывов в `Impl.Close`; сверять на каждом бампе `github.com/sagernet/tailscale` | держим; три юнита, пакет в lx-ci под `-race`; на роутере не прогонялось. **Снят 2026-12-14**, после выпуска lx.56: апстрим закрыл сам синком 2026-12-13: бэкпорт исправления самого Tailscale в SagerNet/tailscale [`c303525bc`](https://github.com/SagerNet/tailscale/commit/c303525bc0f0370c516f81c34621eeca21a5db49), бамп [`e57ec9b9f`](https://github.com/SagerNet/sing-box/commit/e57ec9b9f36b31161930024a8216678fe7c89341) — сделано иначе, источник назван, и это не мы ([§7](../../TASKS/178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.ru.md#7-чем-закрыто-в-апстриме)); шов и файл патча удалены, тесты поведения остались На линию 1.15 правка не переносилась. |
| [179](../../TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.ru.md) | *(изменение поведения без опции, решение владельца 2026-12-10)* UDP-сессии из tailnet не закрываются никогда: UDP-обработчик endpoint'а `tailscale` (`GetUDPHandlerForFlow` в `postStart`) отдаёт потоки маршрутизатору без срока, `route/conn.go` ставит таймер простоя только по сроку из правила или известному протоколу, а `udp_timeout` endpoint'а нигде не используется; роутер за 4 суток накопил 1097 сессий | `protocol/tailscale/inbound_udp_timeout_lx.go` (новый: `canceler.NewPacketConn` со сроком `udp_timeout` на соединении из netstack, не в `metadata.UDPTimeout`), одна строка `// lx: SPEC 179` в `endpoint.go` (UDP-обработчик) | Апстрим сам начнёт применять `udp_timeout` к потокам этого обработчика; сверять на каждом мерже `upstream/stable` | держим; тесты стенда в пакете, lx-ci под `-race`; на роутере не прогонялось. **Снят 2026-12-14**, после выпуска lx.56: апстрим закрыл сам синком 2026-12-13: [`dcd228151`](https://github.com/SagerNet/sing-box/commit/dcd22815181454fdc9d68a64b931a70321782207), 2026-12-15 переписан [`810351fd0`](https://github.com/SagerNet/sing-box/commit/810351fd0367971bf7dbd90772ca860b32952d7e) в тот же приём, что у нас, источник неизвестен; на `lx-1.15` снято [`3c376d02f`](https://github.com/Leadaxe/sing-box-lx/commit/3c376d02f77ef06a9ed3ffd95178241b5474cf03) ([§7](../../TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.ru.md#7-чем-закрыто-в-апстриме)); шов и файл патча удалены, тесты поведения остались. На линии 1.15 снят 2026-12-19 синком с `cabe4b238`: апстрим сам оборачивает UDP-поток из tailnet в `canceler.NewPacketConn` с `udp_timeout`; тесты поведения зелёные. |
| [184](../../TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.ru.md) | Каждый старт ядра в том же процессе (Android: сервер команд на каждый старт, проверка задержек при выключенном VPN, быстрые Stop/Start, перезапуски сторожем) оставляет живым прежний экземпляр, 9–10 МБ при ~1000 узлов: std-логгер на закрытии не возвращается, рекордеры отчётов нового сервера захватывают логгер прежнего экземпляра, объекты, отданные платформе, достают до экземпляра | `daemon/instance_stdlogger_lx.go`, `experimental/libbox/platform_retain_lx.go` + строки `// lx:` в `daemon/instance.go`, `experimental/libbox/{monitor,service,dns,command_server,oom_report,power_report}.go` | Апстрим возвращает std-логгер на закрытии, перестаёт захватывать `log.StdLogger()` в рекордерах и отдаёт платформе объекты, не достающие до экземпляра; каждую часть можно снять отдельно | держим — красно-зелёные тесты; стенд на хосте с 986 узлами, сервер на старт: без исправления 18 → 63 МБ и 6 живых экземпляров, с ним 6 → 7 МБ и ни одного; проверка на эмуляторе впереди. Части 1–2 (std-логгер, рекордеры отчётов) **сняты 2026-12-14**: апстрим с синка 2026-12-13 не ставит логгер экземпляра в std-логгер ([`402569b6f`](https://github.com/SagerNet/sing-box/commit/402569b6f98b8c55774343b19d3455f01128d0bd), сделано иначе с тем же эффектом; `log.StdLogger()` в libbox больше не пишет в журнал экземпляра); `daemon/instance_stdlogger_lx.go` и `stdLoggerLx` удалены, часть 3 (`platform_retain_lx.go`: объекты, которые ядро отдаёт приложению Android или Apple — слушатель интерфейсов, опции tun, контекст DNS-запроса, сетевой менеджер, — достают до остановленного экземпляра; апстрим это не трогал) держим ([чем закрыто в апстриме](../../TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.ru.md#чем-закрыто-в-апстриме)). На линии 1.15 (синк 2026-12-19, libbox на sing-ffi) из части 3 ушли и копия опций tun, и отвязанный контекст DNS-обмена: sing-ffi отдаёт платформе копию опций tun по значению и токен отмены вместо контекста; прокси слушателя и освобождение network manager остаются. |
| [185](../../TASKS/185-OPENVPN_INLINE_PEM_CR/SPEC.ru.md) | Узел `openvpn` со встроенным сертификатом или ключом, заданным строками из файла с CRLF, не стартует: у каждой строки остаётся `\r`, строка END становится `-----END …-----\r` без перевода строки за ней, и `encoding/pem` не находит блок — `tls: failed to find any PEM data` | `protocol/openvpn/material_lx.go` + блок `// lx:` в `protocol/openvpn/endpoint.go` | Апстрим приводит `\r\n` и голый `\r` к `\n` при склейке встроенного материала | держим — тесты пакета; на живом сервере не проверялось |
| [186](../../TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/SPEC.ru.md) | *(смена поведения без опции, решение владельца 2026-12-13)* TCP-соединение, одна сторона которого закончила, держится без срока: после чистого окончания одного направления `finishConnectionCopy` полузакрывает другую сторону и ждёт второе направление вечно, так что живая сторона, не закрывающая своё, держит горутину копировщика и оба сокета. У пользователя ядро дошло до 351 МБ и 4665 горутин; стенд NanoPi держал 200 из 200 соединений через 5 минут на `direct`, WireGuard и MASQUE. Теперь после чистого полузакрытия 2 минуты без байта в любую сторону закрывают соединение; данные начинают отсчёт заново; UDP не трогается ([алгоритм](../../TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/ALGORITHM.ru.md)). Не покрыто: `tun.GoConn.Splice` линии 1.15 | `route/conn_halfclose_idle_lx.go` + две строки `// lx: SPEC 186` в `route/conn.go` (`NewConnection`, `finishConnectionCopy`) | Апстрим сам ограничивает полузакрытое соединение в `route/conn.go` или в копировании `sing`; на мерже смотреть `finishConnectionCopy` и запуск копировщиков | держим; тесты правил под `-race`, `./route/` в lx-ci; стенд NanoPi 2026-12-13 на обеих линиях: после срока 0 висящих, данные держат соединение; короткие соединения — CPU +4–5 % |
| [188](../../TASKS/188-HOST_INGRESS_RULES/SPEC.ru.md) | Только линия 1.15: соединение пира туннеля к собственному туннельному адресу устройства уходит в tun, не спрашивая `route.rules` (апстримный «Forward endpoint local flows to tun»), поэтому `reject` для endpoint'а, включая пресет `tunnel-ingress`, не закрывает устройство с собственным стеком sing-tun | `adapter/host.go` (два места `// lx: SPEC 188`), `adapter/host_ingress_lx.go`, `route/host_ingress_lx.go`, `route/rule/rule_unknown_lx.go` | Апстримная `JudgeHostFlow` или её вызовы спрашивают роутер. Проверять на мерже: убрать помеченные места и прогнать `lx-test/hostingress`, см. «Когда снимаем» в SPEC; новое действие или условие правил требует взгляда на два файла `route` | вышло в v1.15.0-lx.1-rc.6 |
| [190](../../TASKS/190-UPSTREAM_1_14_10_REVERTS_WATCH/SPEC.ru.md) | *(наблюдение без кода, только 1.14)* Апстрим в v1.14.10 откатил два исправления, пришедшие в lx.56: WireGuard, у которого не прошёл `device.Up()` после смены сети, больше не отвечает ошибкой на соединение и не повторяет подъём (1d29ca925); HTTP-прокси больше не закрывает обычный `http://`-запрос при ошибке чтения клиента (`sing` 46dcc7828494) | нет: свои версии поверх выкинутого апстримом кода не держим | закрывается переходом на 1.15; раньше — только если апстрим вернёт поведение (проверять на каждом синке) или по полевой жалобе владелец решит чинить на 1.14 | наблюдаем (AI PM 2026-12-19, команда владельца 2026-12-19) |
| [191](../../TASKS/191-QUIC_REFUSAL_MEMORY/SPEC.ru.md) | *(смена поведения без опции, решение владельца 2026-12-19)* QUIC-соединение, которому отказало правило `reject` по домену, проходит, когда клиент его повторяет: отказ забывается вместе с сессией, повтор несёт только часть ClientHello, домен остаётся неизвестным, и правило не подходит. Запрещённый сайт открылся в Chrome 4 раза из 4. Теперь отказанное соединение запоминается по адресу и порту отправителя и получателя, пока не пройдёт 30 секунд без новой попытки, и на повторы отвечает то же правило ([алгоритм](../../TASKS/191-QUIC_REFUSAL_MEMORY/ALGORITHM.ru.md)) | `route/udp_refusal_lx.go` + вставки `// lx: SPEC 191` в `route/route.go` (`routePacketConnection`, `PreMatch`), поле в `route/router.go` | Апстрим хранит решение по отказанной UDP-сессии или не пропускает QUIC-сессию с неполным ClientHello мимо правил по домену; на мерже смотреть `routePacketConnection`, `actionSniff` и UDP-часть диспетчера sing-tun | держим; тесты правил под `-race` на настоящих фрагментах ClientHello, `./route/` в lx-ci; на эмуляторе не проверено |
| [193](../../TASKS/193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.ru.md) | Клиенты `hysteria2`, `tuic` и `hysteria` в `sing-quic` запускают горутину на каждую входящую QUIC-датаграмму, и пакеты одной пачки UDP попадают в очередь сессии в порядке планировщика: на loopback 759 из 1000 пакетов по 900 байт вне порядка, потерь нет; ~9,7 % переставленных на живом игровом сервере (обращение [#97](https://github.com/Leadaxe/sing-box-lx/issues/97), Grey0808); в апстримном `main` и пинах `stable`/`testing` исправления нет, шва в ядре, видящего порядок, нет | пятый форк-сабмодуль `submodules/sing-quic` = [Leadaxe/sing-quic-lx](https://github.com/Leadaxe/sing-quic-lx): пин линии + правка `hysteria2` от Grey0808 (SagerNet/sing-quic#28) + та же правка для `tuic`/`hysteria`, ветки `lx` и `lx-1.15`; `replace` в `go.mod` (`lx:begin sing-quic-order`); размер очереди и правило отбрасывания не меняются | апстримный `sing-quic` обрабатывает датаграммы клиента по порядку, и это есть в пине `upstream/stable` — снять `replace` и сабмодуль. До тех пор каждый апстримный бамп `sing-quic` = те же два коммита поверх нового пина (раннбук §1.1) | держим — стенд loopback 2026-12-21 на обеих линиях: до 759/1000 (900 Б) и 275/1000 (2000 Б), после 0/1000; `tuic` 776 → 0; тесты форка под `-race` в lx-ci; живая проверка автора на его правке |
| [054](../../TASKS/019-URLTEST/HISTORY.md#task-054) | *(изменение поведения без опции, решение владельца 2026-11-26; редакция 2026-12-07)* `fastest` (бывший least_test) без lx-опций, в том числе с `tolerance: false`, реагирует на ошибку открытия боевого соединения TCP и UDP. Ошибка запись узла не стирает и выбор сама не меняет; соединение один раз открывается через другой узел; открылось — первый узел получает штраф, выбор на второй не переходит; не открылось — штрафа нет, приложению первая ошибка; на узел идёт проверка вне очереди. С трёх штрафов узел плохой и выбирается, только если хороших нет; выбор уходит с него без `Interrupt`. Потолок 12, половинение за каждый `interval`, обнуление ручной перепроверкой, сменой сети, клапаном «все плохие» и перезапуском. Апстрим на той же ошибке, кроме закрытия, отмены и таймаута, стирает history листа и сразу переизбирает с `Interrupt`; второго дозвона в соединении у него нет | `protocol/group/urltest_penalty_lx.go` (шапка помечена `SPEC 168`), `urltest_policy_lx.go`; стирание history — одна функция `deleteHistoryOnDialError` (`protocol/group/conntest_lx.go`), её вызовы `// lx:` в `URLTest.DialContext` и `URLTest.ListenPacket` (`protocol/group/urltest.go`) | Апстрим сам начнёт повторять несостоявшееся соединение через другой узел или перестанет стирать history по ошибке дозвона. На мерже сверять обработку ошибки в `URLTest.DialContext` / `ListenPacket` и переизбор в `performUpdateCheck`. Это одна проверка на TCP и UDP: обе ветки идут через `deleteHistoryOnDialError`, ветку UDP строка 168 больше не сверяет | держим; юниты `urltest_penalty_lx_test.go`; редакция 2026-12-07 выпущена в `v1.14.7-lx.49`; модель до неё — [HISTORY](../../TASKS/019-URLTEST/HISTORY.md#task-054-history) §4 |
| [125](../../TASKS/019-URLTEST/HISTORY.md#task-125) | *(изменение поведения без опции, решение владельца 2026-11-26)* Тиковый прогон least_test пропускает узел, если его history моложе `interval`. History пишется после ответа пробы, поэтому на следующем тике узел ещё «свежий», и апстрим пробует узлы раз в 2×`interval`. У нас два изменения: порог свежести — время с конца прошлого тикового прогона (не больше `interval`), узлы пробуются каждый `interval`; тик, пришедший раньше `interval/2` после конца прошлого тикового прогона, пропускается целиком, и группа с прогоном длиннее `interval/2` пробует раз в 2×`interval`. Ручной тест и клапан SPEC 054 не затронуты | `protocol/group/urltest_tick_lx.go`, порог свежести в `testNodes` (`protocol/group/urltest_hooks_lx.go`) + сводные пометки `// lx: … SPEC 125` в `protocol/group/urltest.go` (`urlTest`) | Апстрим сам перестанет пропускать узлы, пробованные прошлым тиком: сменит порог `time.Since(history.Time) < interval` в `urlTestBatch.test` или отсчёт тикера. На мерже сверять это условие и цикл тикера в `urlTest`. Пауза `interval/2` у апстрима не имеет пары (там прогон длиннее `interval` сменяется следующим сразу); при снятии порога её судьбу решает владелец. Окно свежести читает и срочный уход 168 (`urltest_urgent_lx.go`): при снятии его заменяют на `interval`, а не удаляют | держим; юниты `urltest_tick_lx_test.go` падали до правки; A/B в аудите 2026-11-26: тик раньше `interval/2` после прошлого апстрим прогоняет, мы пропускаем |
| [168](../../TASKS/019-URLTEST/HISTORY.md#task-168) | *(изменение поведения без опции, решение владельца 2026-11-30)* Проверки `urltest` у конфига без lx-ключей идут по правилам общего слоя: селектор — член группы — проверяется одним запросом через активный пункт, а не раскрывается с проверкой всех пунктов; вложенная `urltest`-группа в плановом прогоне получает один запрос вместо запуска её собственного прогона; ошибка открытия UDP не стирает history узла и не перевыбирает сразу, а запускает проверку узла по TCP, не чаще раза в 60 с; принудительные прогоны одной группы сходятся в один (присоединение к идущему, результат моложе 5 с берётся без проб), и группа вне активного дерева маршрутизации пропускает прогон по смене сети. Редакция 2026-12-07 (решение владельца 2026-12-07): в `fastest` ошибка TCP-соединения не стирает history узла, у ошибки открытия есть вторая попытка (строка 054); выбранный узел пробуется первым; выбор срочно уходит с узла без history до конца прогона, с `Interrupt` по `interrupt_exist_connections`, и ответы прогона с этого момента пишутся сразу. Апстрим пробует узлы по порядку списка и выбирает только после конца прогона. Вторая редакция 2026-12-07 (`v1.14.8-lx.51`): список групп `GetGroups` и каждый кадр `SubscribeGroups` несут не больше 10 узлов на группу (сначала выбранный, затем узел для UDP, затем по порядку конфига) и не несут состояния проверки, штрафов и настроек; полный набор отдаёт новый `GetGroup(tag)`. Апстрим шлёт в кадре все узлы группы | `protocol/group/urltest_runs_lx.go`, `urltest_complaint_lx.go`, `urltest_policy_lx.go` + помеченные места `// lx: SPEC 168` в `protocol/group/urltest.go` (`urlTestBatch.test`, `CheckOutbounds`, `URLTest`, `ListenPacket`, `InterfaceUpdated`); список групп — `daemon/started_service_command_lx.go` + `// lx: SPEC 168 §6.1` в `SubscribeGroups` (`daemon/started_service.go`) | Две проверки, снимаются независимо; это хотфиксы внутри задачи-фичи urltest. (1) Апстрим сам перестанет раскрывать группы в пакетной пробе — сверять `urlTestBatch.test` (`testGroupMemberLx`). (2) Апстрим сам начнёт сводить параллельные прогоны группы — сверять флаг `checking` в `URLTestGroup.urlTest`. Стирание history по ошибке UDP сверяется в строке 054 | держим; юниты `urltest_runs_lx_test.go`, `urltest_ordered_lx_test.go`; стенд на loopback с собранным ядром; на устройстве не прогонялось. Редакция 2026-12-07 выпущена в `v1.14.7-lx.49`. Список групп — юниты `daemon/started_service_group_lx_test.go` |
| [194](../../TASKS/194-CLASH_API_DELAY_CORE_CONTEXT/SPEC.ru.md) ([issue #96](https://github.com/Leadaxe/sing-box-lx/issues/96)) | Корню из секции `certificate` доверяют трафик и собственные проверки групп, но не проверка задержки Clash API: `/proxies/{name}/delay` отвечает 503, `/group/{name}/delay` — пустым `{}`, как для мёртвого узла. Обработчики меряют вне контекста ядра (нет `BaseContext`, одиночная проверка от `context.Background()`), и HTTPS-проверка теряет хранилище сертификатов и часы NTP | `experimental/clashapi/server.go` (`BaseContext` — контекст ядра), `experimental/clashapi/proxies.go` (одиночная проверка от `server.ctx`), `// lx: SPEC 194`; страж `experimental/clashapi/delay_lx_test.go` | Апстрим сам даёт обработчикам задержки контекст ядра (базовый контекст сервера или проверки); на мерже сверять оба маркера, перед снятием прогнать `delay_lx_test.go` | держим; юниты красный/зелёный, стенд на loopback с самоподписанным корнем на обеих линиях; вышло в v1.14.10-lx.59 и v1.15.0-lx.1-rc.8 |
| [195](../../TASKS/195-WG_WARP_SESSION_REFUSAL/SPEC.ru.md) | Узел WARP через WireGuard молчит 15–20 секунд после возврата на Wi-Fi: WARP отказывает старой сессии с нового адреса 16-байтной датаграммой, библиотека WireGuard выбрасывает её непрочитанной. Ядро читает отказ и сразу начинает новое рукопожатие; текущие ключи остаются | форк-сабмодуль `submodules/wireguard-go`: `device/lx_warp_refusal.go`, вставка в `RoutineReceiveIncoming` в `device/receive.go` и поле в `device/peer.go` (`// lx: sing-box-lx SPEC 195`); страж `device/lx_warp_refusal_test.go` | Cloudflare принимает сессию с нового адреса, или апстримный `wireguard-go` сам обрабатывает отказ — снять файл, вставку и поле. На каждом мерже форка смотреть проверку размера в начале `RoutineReceiveIncoming` | держим; тесты форка под `-race` на обеих линиях; живой WARP на библиотеке 1.14 2026-12-21: после смены порта ответ через 0,27 с в 7 сменах из 8, было молчание дольше 4 с в 6 из 8; в lx.59 |
| [198](../../TASKS/198-TOOLS_ENDPOINT_START/SPEC.ru.md) ([issue #102](https://github.com/Leadaxe/sing-box-lx/issues/102)) | `sing-box tools … -o <туннельный endpoint>` сразу падает с «not ready yet»: команды `tools` останавливаются после pre-start, а туннельный endpoint поднимается на post-start (на 1.15 туннель `masque-client` ещё и поднимается в фоне) | `cmd/sing-box/cmd_tools.go` (`// lx: SPEC 198` в `createPreStartedClient()`), `box_lx_tools_endpoint.go`, `adapter/endpoint/manager_stage_lx.go`, `adapter/endpoint_ready_lx.go`, на 1.15 `protocol/masque/tools_ready_lx.go`; страж `lx-test/startclose/tools_endpoint_start_lx_test.go`, на 1.15 `protocol/masque/tools_ready_lx_test.go` | Команды `tools` апстрима сами поднимают endpoint из `-o`, или endpoint становятся готовыми на стадии start; на мерже сверять `createPreStartedClient()` и стадию старта `protocol/wireguard/endpoint.go` и `protocol/masque/client.go`, перед снятием прогнать тесты-стражи | держим; тесты на обеих линиях; плата с живым WARP 2026-12-22: `masque-client` на 1.15 и `wireguard` на 1.14 отдают страницу за 1–2 с, было «not ready yet» |
| [199](../../TASKS/199-MASQUE_RESTART_VERSION_MARKS/SPEC.ru.md) | Endpoint `masque-client`, ушедший на HTTP/2, после смены сети снова открывает туннель по HTTP/2, хотя в новой сети HTTP/3 работает: `RestartSession` будит цикл переподключения раньше, чем `ResetConnections` забывает прошлый отказ. На петлевом стенде — 11 и 15 прогонов из 20 | одна строка `// lx: SPEC 199` в `transport/masque/client.go` (`RestartSession`) | Апстрим сам сбрасывает соединения до того, как будит цикл; сверять `RestartSession` на каждом мерже, перед снятием прогнать `TestRestartSessionRetriesHTTP3` | держим; только линия 1.15 |
| [200](../../TASKS/200-SOCKS4_UDP_NETWORK/SPEC.ru.md) ([issue #98](https://github.com/Leadaxe/sing-box-lx/issues/98)) | Outbound `socks` версии 4 или 4a сообщает сети из поля `network` как есть (пустое = TCP и UDP), хотя в SOCKS4 нет команды для UDP: UDP, направленный на него, падает при каждом соединении с `socks4: udp unsupported`, группа `urltest` может выбрать его под UDP, Clash API показывает `"udp": true`, а `network: "udp"` стартует. `udp_over_tcp` помогает только версии 4a: он обращается к серверу по доменному имени, которое SOCKS4 передать не может | `protocol/socks/outbound_network_lx.go` + одна вставка `// lx: SPEC 200` в `NewOutbound` (`protocol/socks/outbound.go`); страж `protocol/socks/outbound_network_lx_test.go` | Апстрим сам убирает UDP из сетей outbound SOCKS4 (для версии 4 всегда, для 4a без `udp_over_tcp`); на мерже сверять вызов `NewAdapterWithDialerOptions` в `NewOutbound`, перед снятием прогнать страж | держим; тесты на обеих линиях; loopback-стенд с живым SOCKS4-сервером на обеих линиях |

## Разбор записей

Разбор пишется только для записей, из которых есть урок, — вывода, который выходит
за пределы самого фикса и пригодится на других записях или на мерже. Остальные
записи разбора не получают: их суть — в строке реестра и в задаче. Решение
владельца 2026-12-21; разборы, написанные до него, остаются.

**010 — GRO split-brain.** UDP_GRO включался, а приёмный путь был
linux-only, из-за чего Android получал склеенные пакеты и не разбирал их.
Наш фикс — гейт за `!android`. При миграции на wireguard-go v0.0.3 апстрим
сделал то же самое (`24ea133 «conn: harmonize GOOS checks…»`), наш патч
удалён. Но остался **след**: GRO на Android теперь полностью рабочий и
требует большого `MaxSegmentSize` как топлива — см. запись CONSTRAINT
в [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.ru.md).

**028 — DF во вложенных туннелях.** Нижний UDP-сокет открывается через
`common/dialer`, который по умолчанию ставит DF. При вложении внешняя
датаграмма штатно великовата (инкапсуляция +32 WG, +`s4` AWG на каждый пакет) —
с DF она молча дропается вместо фрагментации. Direct-узлы через тот же detour
работали, потому что их датаграммы мелкие. Фикс: endpoint и masque ставят
`UDPFragmentDefault=true` (opt-out, как у direct/hysteria2/tuic); явный
`"udp_fragment": false` возвращает DF.

**029 — порядок старта.** Ядро упорядочивает старт по зависимостям, и `detour`
в этих зависимостях участвует: провайдер гарантированно стартует раньше
потребителя независимо от порядка в конфиге. Ломалось не упорядочивание —
резолв **обходил** его, утекая в фазу создания, которая идёт до старта. Провайдер,
объявленный в конфиге позже, на тот момент ещё не был зарегистрирован, промах
кэшировался навсегда, и эндпоинт молча не пропускал ни байта; перестановка строк
в конфиге «чинила» его случайно.

Причина устранена **апстримом** (`f39ab0e9`, приехал с мержем в lx.15): преждевременный
резолв из фазы создания убран, проба перенесена в старт. Наша половина фикса,
делавшая то же самое, при мерже растворилась — держать её больше незачем.

Держим только вторую половину: **ранний резолв detour на старте вместо ленивого
при первом дайле**. Это не исправление бага, а защита от тихого отказа — при
опечатке в теге `detour` (или удалённом провайдере) конфиг падает на старте
с внятной ошибкой, тогда как ленивый резолв закэшировал бы промах навсегда
и дал бы ровно тот же симптом «нода мёртвая, в логах пусто», с отладки которого
началась вся задача. Условие снятия: апстрим введёт такой же ранний резолв
с fail-fast сам.

**030 — медленная остановка.** `box.Close` рвал endpoints, пока idle/urltest-тик
ещё слал wake-пинги; каждый `Endpoint.Close()` блокировался на `resumeMu`,
дожидаясь полного device-rebuild с хендшейком (~0.5–5 с), и это суммировалось
последовательно. Фикс из четырёх шагов; drain намеренно **не трогаем** —
иначе use-after-free в gVisor netstack (обоснование 1.14; на 1.15 правило в силе — `Device.Close` ждёт
своих воркеров, — а был бы пропуск ожидания use-after-free в `tun.Go`, не проверено, см. 030 §3). Пре-пасс (закрытие сокетов вперёд)
с 2026-10-23 — явный обход endpoint'ов через `adapter.ShutdownQuiescer`, а не
broadcast `DevicePause()`: апстрим снял реакцию WG на паузу устройства
(CONSTRAINT в [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.ru.md)). Поверх прохода
закрытия с 2026-10-23 стоит сторож (issue #50): если endpoint'ы или весь
`Box.Close` не вернулись за 20 с, ядро один раз пишет в лог на `Warn` полный
дамп горутин кусками ≤ 3 КиБ (под logcat) и теги endpoint'ов, ещё не
вернувших `Close`, — и ждёт дальше. Закрытие не прерывается; это сбор
доказательства, не фикс.

**012 — зонтик, а не баг.** Симптом наблюдался на разных узлах, включая WG,
то есть за ним стояло несколько причин. WG-долю закрыл 010. Для не-WG
(VLESS/reality) отдельного фикса нет — симптом не воспроизводится, и закрывать
его выдуманным объяснением мы не стали. Артефакт: зонд `LX_CONN_TRACE`
(в бою не прогонялся; сам зонд глушил `ReadWaiter` и маскировал баг —
перед живым прогоном сделать прозрачным).

**039 — архивы отчётов без ротации.** Апстрим пишет каждый OOM/crash-отчёт в новую
папку и не удаляет старые никогда: удаление подразумевается на стороне клиента, а тот
чистит только выгруженное. Отчёт тяжёлый (два pprof-профиля + копия конфига, ~750 КБ),
поэтому регулярный сбой превращается в сотни МБ — на устройстве нашлось 575 папок и
427 МБ, накопленных за 19 дней, пик 94 отчёта в сутки. Фикс — подрезка архива перед
записью нового отчёта, по количеству и по объёму, общая для обоих путей. Тонкость:
порядок удаления только по mtime — суффиксы коллизий (`-1..-1000`) ломают
лексикографический порядок имён, и сортировка по имени удаляла бы не те папки.
Накопленное фикс не подчищает сам: ротация срабатывает лишь при следующем отчёте.

**040 — смерть acceptLoop system-стека.** system-стек sing-tun принимает весь
TCP одним listener'ом; когда его fd разлушивает чужой код (триггер — reload
VPN; `errno=EINVAL` в живых логах показывает, что сокет именно разлушен
shutdown'ом, а не закрыт — fdsan виновника поэтому не ловит), acceptLoop
молча завершался, и весь новый TCP получал мгновенный RST до рестарта VPN
при живом QUIC/UDP — симптом «браузер мёртв, Telegram/YouTube живы» (LxBox
§047). Фикс в форке `submodules/sing-tun`: warn с errno + relisten + счётчик
восстановлений. Девайс-верифицирован: два живых восстановления в поле.
Нехватка дескрипторов (`EMFILE` и родственные ошибки) смертью listener'а не
считается: петля ждёт с паузой 5 мс → 1 с на том же listener'е, а неудачный
relisten повторяется, пока стек жив. Повод — роутер lex 2026-12-01: процесс
упёрся в `nofile`, петля вышла, TCP через tun лежал 9 часов при живом UDP
([HISTORY](../../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/HISTORY.md)).

**041 — мёртвый 5-tuple после сна.** За время сна per-flow-состояние на пути
(NAT-маппинг и/или классификация DPI) умирает, а `wireguard-go` после провала
цикла рукопожатий (90 с ретраев, ветка give-up) навсегда продолжает ретраить
в тот же сокет — тот же исходящий порт, тот же мёртвый 5-tuple. Ручной
реконнект «лечил» ровно сменой ephemeral-порта. Фикс — пассивное
самовосстановление: событие give-up (существующий таймерный путь, срабатывает
только под спросом трафика) один раз переоткрывает bind — со свежим портом,
если `listen_port` не пинован, — и сразу повторяет рукопожатие; masquerade-
приманка `i1` уходит с первой же инициацией нового 5-tuple. В здоровом,
спящем и закрытом состоянии цена нулевая: ни таймеров, ни горутин; на
down-девайсе rebind вырождается в no-op (совместимость со сном SPEC 020 —
из state machine девайса).

**045 — nil TLS-dialer при выключенном TLS.** Апстримный ECH-коммит
(`1f0308054`) заменил дозвонную проверку `tlsConfig != nil` на
`tlsDialer != nil`, а dialer стал создаваться в конструкторе под гейтом
`options.TLS != nil` — без учёта того, что для `enabled: false` конструктор
конфига по контракту возвращает `(nil, nil)`. Итог: живой dialer с nil-конфигом,
SIGSEGV на первом рукопожатии, гибнет весь процесс (паника в горутине ядра).
Уязвимы trojan и vless; vmess апстрим сам защитил тем же гейтом, который мы
и распространили. Стреляет только при удавшемся TCP-коннекте — поэтому
нода-мина из подписки может месяцами молчать (ТСПУ дропает её TCP) и выстрелить,
когда путь внезапно проходим. Диагностирован по крашбандлу 4PDA: порт в кадре
стека совпал с единственной `enabled:false`-нодой конфига. На момент фикса баг
жив в upstream `testing`.

**046 — DNS-hijack морозил пакетный цикл.** Обе ветки tun-стека зовут
DNS-hijack **синхронно из пакетного цикла** (system — из `ForwardDispatcher`,
gvisor — из UDP-forwarder'а), а дальше цепочка синхронна до самого
`ConnPool.acquireShared`, который ждёт завершения dial. Метод `ExchangeAsync`
вопреки имени блокирует вызывающего: асинхронна доставка ответа, а не
постановка запроса. Поэтому один DNS-сервер с `detour` на молча дропаемую
ноду останавливал **весь** форвардинг туннеля — гасли чужие DNS, ICMP и новые
соединения любых протоколов, при полностью чистых логах (входящие
`inbound DNS packet` идут, ответных `dns: exchanged` нет). Фонового потока
ru-запросов от Android-приложений (каждые ~5 с при 10-секундном таймауте)
хватало, чтобы цикл стоял почти непрерывно; волны «оживает на 4–5 минут и
снова умирает» — это отпускающие dial-таймауты. Фикс — увести exchange
в горутину под семафором (256, `TryAcquire` без блокировки: переполнение
дропает запрос, а UDP-клиент ретрайнет). Баг не стеко-специфичен —
воспроизведён на обоих стеках. Вторичный эффект, удлиняющий видимый отказ:
netd после серии таймаутов метит DNS-сервер VPN unresponsive и ещё минуты
отвечает «unknown host» уже после оживания ядра.

**047 — RPC обгоняет старт box.** `NetworkManager.router` присваивается
единственный раз, на стадии `StartStateInitialize`, а `Box` публикуется
раньше — до `Start()`. Гейт ранних command-RPC проверял `Box() != nil`, то
есть факт создания, а не готовности: `ResetNetwork`, прилетевший в это окно
(смена WiFi↔LTE ровно на старте туннеля), разыменовывал nil-поле и убивал
весь процесс. Фикс — гейтить по статусу сервиса (`ServiceStatus_STARTED`),
как это уже делали `URLTest` и все наши lx-RPC, плюс ранний nil-guard в самом
`ResetNetwork` на случай другого пути входа. Окно узкое и открывается только
под внешним событием, поэтому баг выглядел как случайный краш на старте.

**048 — гонка nil-хендшейка в gvisor.** `performHandshake` в ветке провала
зануляет `ep.h`, отпускает мьютекс и лишь потом идёт в `Close()`; состояние
endpoint'а в этом окне ещё `SynSent`/`SynRecv`, поэтому гейт
`handleConnecting` — он проверяет состояние, но не `h` — пропускает пришедший
сегмент на `ep.h.processSegments()`. Триггер бытовой: недостижимый узел
(молчит или шлёт RST) при живых ретрансмитах SYN. Баг апстримный, но наш путь
**расширяет окно** — lazy-режим sing-tun дёргает `CreateEndpoint` отложенно,
из сниффера, то есть уже из роутинг-пайплайна. Защита на нашей стороне
невозможна: паника рождается во внутренней горутине gvisor, `recover()` в
чужой горутине не работает, а окно целиком лежит между двумя точками внутри
зависимости — наша единственная точка входа к тому моменту уже за ним. Отсюда
третий форк-сабмодуль, взятый **снапшотом пина без истории**: вся тяжесть
апстрима оказалась в истории (1.45 ГБ против 7.3 МБ рабочего дерева). Тест
едет вместе с патчем — если при переносе на новый пин guard потеряется, будет
красный, а не тишина. На линии 1.15 патч снят вместе с gVisor и сабмодулем
([155](../../TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md)): собственный стек апстрима `tun.Go` разбирает
входящие сегменты одной горутиной движка, и класса дефекта там по коду нет.

**050 — зомби-прогон urltest.** Три дефекта, смертельных только вместе:
у XHTTP-conn нет дедлайнов (`Set*Deadline` → `os.ErrInvalid`, а `Write` идёт
в `io.Pipe`, который никто не читает, пока `RoundTrip` из соседней горутины
не поднял поток); `encryption.Handshake` работает с голым `net.Conn` без ctx
и вызывается уже после создания conn, так что отмена до него не доходит;
`URLTestGroup.Close()` гасит только ticker и не отменяет идущий прогон.
Ключевое здесь — что третий дефект **нельзя чинить в одиночку**:
`batch.Wait()` это чистый `wg.Wait()`, отмену ctx он не слушает вовсе,
поэтому разбудить задачу способны только дедлайны и сторож ctx на диале.
Итог в поле: прогоны переживают полную остановку ядра, копятся поколениями
с каждым перезапуском, держат массив outbound'ов от прежней подписки
(2806 узлов при 592 в конфиге) и не публикуют замеры — пользователь читает
это как «утерялся пинг», а лечит только ребилд конфига.

**053 — протухшая версия клиента REALITY.** Редкий для реестра случай: чужой код
не сломан, в нём протухла константа. REALITY возит версию клиента в первых трёх
байтах `SessionId`, апстрим зашил туда `1.8.1` в 2023-м (2026-11-14 поднял до `1.8.2`),
а Xray коммитом `af7eb68` (v26.7.11) включил отсечку `minClientVer` **по умолчанию** —
раньше незаданное поле означало «не проверять вовсе». Порог там `26.3.27`,
сравнение целочисленное (`Value()` пакует три байта в одно число), так что и
`1.8.1`, и `1.8.2` мимо с запасом.

Диагностическая ловушка здесь важнее самой правки: отказ по версии — одно из
четырёх AND-условий, и при провале сервер не рвёт соединение, а прозрачно
проксирует его на камуфляжный `dest` с настоящим сертификатом. Так задумано —
иначе пробер отличал бы REALITY-сервер по форме отказа. Для пользователя это
«узел не работает, но ошибки нет», для нас — симптом, неотличимый от неверного
shortId, чужого публичного ключа или разъехавшихся часов. Отсюда правило: жалобу
такого вида на REALITY-узле сверять с версией сервера **до** того, как искать
причину у себя.

Условие снятия здесь пассивное вдвойне. Апстрим однажды поднимет константу сам —
но файл `common/tls/reality_client.go` он активно правит (kTLS, ECH, TLS spoof),
поэтому встречное изменение способно откатить наши три байта молча. И порог
на стороне Xray может подняться снова: автоматически это не отслеживается,
сигналом будут те же беспричинно-мёртвые узлы.

**083 — ClientHello без постквантового шара.** Продолжение 053 через два месяца:
Xray снова ужесточил вход, и снова тихо. Коммит `8cdf7bf` (v26.9.8) требует в
приветствии key_share `X25519MLKEM768` **перед** необязательным X25519 и без него
проксирует соединение на `dest` — та же неотличимая подмена. Ирония в том, что
utls-спека Chrome этот шар несёт, а отрезает его наш собственный код: апстрим
sing-box в мае 2025-го вырезал гибрид из ClientHello, потому что utls 1.7.2 не
различала ключ гибрида и чистого X25519 при расчёте `AuthKey`. С utls 1.8 ключи
лежат в раздельных полях (`Ecdhe` / `MlkemEcdhe`), костыль давно был мёртвым
грузом — и стал причиной отказа. Снятие фильтра плюс fallback на `MlkemEcdhe`
повторяет выбор сервера один в один.

Урок реестра: костыль под конкретную версию зависимости должен уходить вместе
с ней, иначе он переживёт свою причину и однажды сам станет багом. И второй,
уже знакомый: тихие отсечки REALITY надо ловить стендом, а не догадкой —
поэтому 053 закрыта здесь же, тем же прогоном.

**084 — ABBA-дедлок вложенных групп.** Редкая для реестра запись: сломали мы
сами. Обёртка входящего соединения из 064 v2 нужна была, чтобы
`interrupt_exist_connections` доставал до трафика из inbound, но она же дала
вложенным selector'ам второй порядок вложенности обёрток: входящее закрывается
изнутри наружу, исходящее через `detour` — снаружи внутрь. Пока `interrupt.Group`
держал свой мьютекс на время чужого `Close`, двух порядков хватало на классический
ABBA: `Interrupt` внутренней группы (переключение по Clash API) стоит на замке
внешней, `Close` DoH-соединения — на замке внутренней, а следом на тех же замках
виснет регистрация каждого нового соединения — «трафик мёртв до рестарта».
Апстриму его «Close под замком» ничего не стоит: вложенности inbound-стороны у
него нет, и порядок один. Нам он стал ценой за 064. Фикс снят с симптома на
инвариант: примитив не держит замок на время чужого `Close` — и порядок обёрток
перестаёт иметь значение вовсе.

Урок реестра: чужой примитив, безопасный в чужой топологии, надо перечитывать
при каждом расширении топологии — обёртка поверх обёртки меняет порядок замков,
даже если в самом примитиве не тронута ни одна строка. И второй: репортёр принёс
готовый диагноз с дампами — стенд построен по его стекам один в один, красный до
фикса и зелёный после.

**085 — релей, которого нет.** Запись про чужой код, который формально
следует RFC и именно поэтому не работает с половиной реальных серверов. RFC
1928 велит серверу назвать в ответе на UDP ASSOCIATE адрес релея, и клиент sing
ему верит буквально: диалит UDP ровно туда, куда сказали. Но серверы за NAT и
публичные прокси массово отвечают `0.0.0.0` — «тот же хост, к которому ты
подключился», — а Go по документации шлёт такое на локальную систему. Итог
тихий: хендшейк успешен, сокет «подключён», `WriteTo` доволен, ответ не
приходит никогда, в логе пусто. Снаружи это «TCP ходит, UDP нет», и первое
подозрение падает на `detour`, MASQUE, что угодно, только не на пять строк в
библиотеке. Xray эту развилку прошёл давно и подставляет адрес прокси.

Решение повторяет Xray, но с одной поправкой к очевидному: адрес берётся из
конфига, а не из `RemoteAddr()` управляющего соединения — под `detour` тот
адрес принадлежит плечу, а не SOCKS-серверу. И с одной добавкой: порт 0 в
ответе — ошибка, а не адрес. Форк sing ради этого не заводится, и код sing не
копируется: правило живёт в обёртке dialer'а, которую библиотека получает в
`socks.NewClient`, — хендшейк остаётся в sing и меняется вместе с ним, а нам
достаётся ровно один UDP-dial релея. Первый вариант фикса был копией ветки
клиента и отвергнут владельцем сразу: апстрим правит хендшейк, копия разошлась
бы молча. За чем следить — за контрактом «релей диалится через переданный
dialer с сырым BND.ADDR»: тест на это стоит рядом со стражем.

Урок реестра — про точность диагноза. Механизм был доказан по первоисточникам
(код sing, документация Go, код Xray, эксперимент), а привязка к отчёту — нет,
и релиз ушёл раньше, чем сняли BND.ADDR с узлов репортёра. Проверка после
релиза разложила жалобу на два слоя: выбранный у него узел действительно
отвечает `0.0.0.0` — фикс по адресу, — но UDP-релей того же сервера не отвечает
никому, в том числе по адресу, который подставляет Xray. `urltest` выбирает узел
по TCP и такой узел охотно делает активным. Отсюда правило: хендшейк с сервером
репортёра стоит пяти минут и снимается до тега, а не после. Второй урок — страж
на апстрим: тест, который фиксирует чужой дефект и падает, когда его починят,
превращает условие снятия из строки в реестре в сигнал на бампе зависимости.

**060 — ClientHello, который читает чужой релей.** Единственная запись реестра,
где сломан не код — ни наш, ни апстрима, — а **чужой сервер на пути**. Когда
TLS-outbound ходит через `detour`, релей с Xray-сниффингом (`destOverride` без
`routeOnly`) читает SNI из нашего приветствия и уводит соединение по этому имени.
Для цели, у которой SNI — маскировка (WARP с чужим именем, REALITY), это
соединение не туда: наружу `tls handshake: EOF` через 12–17 с, то есть как
мёртвый узел, или чужой ключ. Та же связка через другой релей работает — сниффинг
настраивается на каждом сервере отдельно.

Задачу закрыли в августе с другим объяснением — PMTU-дырой за релеем, — и лечение
оказалось верным при неверной причине: разрез ClientHello на TLS-записи ломает и
разбор сниффером. Механизм разобрали позже на стенде SPEC 150 (собственный Xray
владельца) и сверили по коду Xray: его TLS-сниффер читает только первую TLS-запись,
а у разрезанного ClientHello она обрывается посреди расширений и признаётся «не
ClientHello» сразу. Решение не изменилось: резать по умолчанию именно под `detour`, одной
точкой в общем слое; режется только хендшейк, постоянного налога на трафик нет.

С 2026-11-13 это больше не хотфикс. Сниффер может стоять и в локальной сети (роутер
с VPN), а разрез мешает сетям, где DPI считает его сигнатурой (LxBox#215), поэтому
защита стала отдельной фичей [019-SNIFF_GUARD](../019-SNIFF_GUARD/FEATURE.ru.md): вместе
с QUIC-приманкой, включается явно и сама учится, на каких путях она нужна. Запись
снимается, когда фича будет реализована.

**086 — отпечаток, у которого не было шара.** Продолжение 083 через три дня, и уже
не про наш код. 083 сняла фильтр, который вырезал гибрид из ClientHello, — но вырезать
можно только то, что есть, а в `metacubex/utls` гибридный key share несут одни
chrome-пресеты; `firefox` там — Firefox 120 без него, и сервер отсекает его так же
тихо. Ждать библиотеку нечего: metacubex внешних PR не принимает, а апстрим sing-box
сидит на ней же. У Xray `fp=firefox` работает потому, что у него другая ветка utls —
первоисточник refraction, где Firefox 148 есть; нам первоисточник закрыт: на
metacubex-ветке стоят REALITY-сервер и linkname-экспорты `badtls`/`ktls`. Отсюда
четвёртый форк-сабмодуль: metacubex как база, два коммита refraction поверх.
Переносится не только декларативный пресет, но и reuse одного X25519-ключа между
гибридной и классической записями — это логика внутри `ApplyPreset`, в нашем слое её
не собрать, а без неё приветствие не совпадёт с настоящим Firefox.

Урок реестра: граница чужого фикса может проходить по зависимости, а не по коду, —
тогда патч не «правка», а переезд на другую ветку библиотеки, и его цена —
сопровождение ещё одного форка на каждом мерже. И второй, из самой 083: «мертво by
design, паритет с Xray» оказалось неверным выводом — паритета не было, у Xray просто
другая utls; сверять надо библиотеки, а не выводы о них.

**087 — та же дыра, второй отпечаток.** Через день после 086 выяснилось, что её граница
(«только Firefox 148») держалась не на решении, а на том, что дальше никто не смотрел: `safari` в
`metacubex/utls` — Safari 16.0, гибрида нет, сервер отсекает его тем же молчанием. Форк уже стоял,
метод сверки уже был написан, поэтому весь фикс — один `cherry-pick -x` и две строки в страже.
Заодно закрылся и вопрос «а остальные?»: у refraction гибридный шар несут ровно три пресета —
Chrome 131/133, Firefox 148 и Safari 26.3, а `edge`/`ios`/`android`/`360`/`qq` там застряли на
Edge 106, iOS 14, 360 11.0, QQ 11.1 и Android 11 OkHttp. Xray-core сидит на тех же пресетах, значит
по этим именам мы с ним в равном положении, и решение владельца — не тащить в ядро то, чего нет и у
первоисточника: подмену делают приложения (LxBox §281, лаунчер).

Урок реестра: когда патч оказывается дешёвым (чужой коммит, чужая проверка, наш гитлинк), граница
записи стоит ровно столько, сколько стоит её перепроверить. 086 закрылась на «только firefox»,
потому что цена входа была высокой — но после того как форк заведён, эта цена больше не
аргумент, и остаток границы надо разбирать сразу, а не ждать второй жалобы. И обратное: граница,
которая совпала с границей первоисточника, — уже не долг, а факт; её можно закрыть решением, а не
задачей.

**088/089 — обратная сторона 083.** Через день после 087 пришла жалоба с другого конца: 083 сделала
приветствие принимаемым новыми серверами — и вдвое длиннее, из одного TCP-сегмента оно стало двумя,
и на одном мобильном операторе такие сегменты не доходят (Xray-клиент там же не проходит, XTLS#6256
закрыт «not planned»). Ядро не может выбрать за пользователя между «сервер отвергнет» и «сеть потеряет»,
поэтому 089 отдаёт выбор узлу (`reality.key_share`), возвращая апстримный фильтр под флагом. Разбор
жалобы заодно вскрыл 088: единственная защита от потери длинного ClientHello — фрагментация — до REALITY
никогда не доходила, потому что апстрим строит его UConn мимо обёртки; 060 записала «REALITY получает тот
же дефолт», проверив helper, а не путь.

Урок реестра: фикс, меняющий размер первого пакета, надо сразу проверять на другом конце — там, где
пакет режут, а не только там, где его принимают. И второй: «одна точка для всех движков» верна ровно
до того движка, который берёт данные из этой точки, но применяет их сам; страж должен смотреть на
провод, а не на поле структуры.

**090/091 — дефекты, которые прятали приложения.** Обе записи пришли не из жалобы, а
из DRIFT-инвентаря: сессии LxBox и лаунчера сверяли, какие значения принимают сами,
с тем, что принимает ядро. 090 — `short_id` REALITY длиннее 16 hex-символов роняет
весь процесс: `hex.Decode` пишет за границу `[8]byte`, а стоящая следом апстримная
проверка длины мёртвая — до неё управление не доходит. Код ровесник REALITY, больше
трёх лет в апстриме, и наших пользователей не било только потому, что LxBox и лаунчер
такое значение отбрасывают сами. 091 — опечатка в `tuic.udp_relay_mode` молча
означает `native`: в `switch` нет ветки `default`, а соседняя `congestion_control`
на ту же опечатку отвечает ошибкой.

Урок реестра: проверка в приложении не закрывает дефект ядра — у ядра есть
потребители без неё: конфиг, написанный руками, другой клиент. Сверка контрактов
потребителей находит то, что жалоба не принесёт никогда: пока приложение защищает
своих пользователей, жаловаться некому. И второй, про чтение кода: проверка, стоящая
после операции, которую она должна охранять, ничего не охраняет; проверку читают
вместе с тем, что идёт перед ней.

**072 — закрыто окно, а не класс.** Семья полевых отказов WG-эндпоинта с `detour`
пришла тремя дампами. По первым двум (фриз на 54 минуты 2026-08-12 и SIGSEGV
2026-08-16) rc.2 отгрузил два фикса: гейт старта и остановки и дедлайн на дозвон
бинда. Третий дамп снят на rc.2 с обоими фиксами в бинаре — и снова фриз, на 38 минут.
«Добавить таймаут на дозвон» уже было сделано и не сработало из-за двух дыр в XHTTP.
Сторож 050 снимался по `created`, а `created` закрывается и при провале подъёма
стрима: Write хендшейка VLESS висел в пайпе, который никто не прочтёт, уже без
сторожа. А запросы XHTTP ездили на контексте дозвона, и 15-секундный дедлайн из rc.2,
отработав, рвал живой стрим: каждый здоровый detour-conn пересоздавался раз в 15 с и
заново бросал кости на ту же дыру. Через две недели (077) тот же контекст ударил с
другой стороны: пул DNS апстрима отменяет контекст дозвона сразу после возврата, как
разрешает контракт `net.Dialer`, и получал разорванный conn.

Урок реестра: дамп, снятый после фикса, проверяет класс, а не окно; фикс по одному
дампу закрывает ровно ту траекторию, которая в нём видна. И второй: дедлайн и отмена
принадлежат той жизни, которую ограничивают. Контекст дозвона кончается вместе с
дозвоном; соединение, сторож или общая сессия, привязанные к нему, либо гибнут вместе
с ним, либо живут чужой жизнью. Тот же класс позже вскрылся в 152: подложка общей
сессии туннеля дайлилась в контексте первого пользовательского соединения, получала
его пометку «внешнее», и селектор при смене узла её не рвал.

**136/139 — правка сдвинула время, а гонка была чужой.** `Box.Start` стоял 10–16 с
(issue #49): апстримный `ReferenceManager.Start` синхронно звал `update()`, и тот
через неиспользуемый mux-outbound упирался в замок sing-mux, который URL-тест держит
на всё время сетевого дозвона. 136 увела первый `update()` в горутину, и её юнит, в
том числе под `-race`, был зелёным. Через неделю стенд 139 под `-race` покраснел в
другом месте: апстримная группа `urltest` пишет выбранный узел под замком, а
`Select`, `Now` и `References` читают его без замка. Гонка жила в апстримном коде и
раньше, но молчала; после 136 чтение `References` на старте совпало по времени с
записью выбора. Закрыли отдельным замком (139); синк 166 его снял — апстрим сделал
поля атомиками.

Урок реестра: правка, которая меняет, когда и в какой горутине выполняется апстримный
код, меняет не свой код, а расписание соседей. Её собственный юнит проверяет то, ради
чего она сделана, — что старт не ждёт, — и не видит, кто ещё читает те же поля. Такую
правку гоняют под `-race` на сценарии целиком, с соседями. Родственно 084: там обёртка
поменяла порядок замков, здесь горутина — порядок доступа, а в чужом коде не тронута
ни одна строка.

**147/184 — второй старт в том же процессе.** Апстрим думает о ядре как о процессе:
CLI завершает процесс вместе с Box, и всё, что принадлежит процессу, уходит вместе с
ним. У нас ядро стартует заново внутри живого процесса: LxBox на Android, сервер
команд на каждую проверку задержек, автоперезапуск сторожем. 147 (issue #61): bbolt
держит `flock` на собственном открытом файле, поэтому второй `Open` в том же процессе
конфликтует; `cache.db` закрывается последним шагом `Scope.Close`, и Box, зависший в
любом месте остановки, держит файл навсегда. Новый Box ждёт его 10 с и не стартует —
пользователям помогали только force-stop и удаление файла с потерей кеша. 184: каждый
старт оставлял живым прежний экземпляр, 9–10 МБ при тысяче узлов: std-логгер процесса
показывал на экземпляр, рекордеры отчётов нового сервера захватывали логгер прежнего,
объекты, отданные платформе, держали экземпляр. На стенде с 986 узлами шесть стартов
давали 18 → 63 МБ и шесть живых экземпляров. Две части из трёх апстрим потом закрыл
сам.

Урок реестра: всё процессное — замок файла, глобальный логгер, ссылки, ушедшие в
платформу, — в нашей модели переносит прежний экземпляр в следующий, замком или
памятью. Тест «старт и остановка» этого класса не видит; стенд для него — несколько
стартов подряд в одном процессе, в том числе после остановки, которая не вернулась.

**150/157 — detour-conn не сокет.** Код апстрима написан и проверен против сокета
ядра и опирается на его контракт, даже не называя его. `detour` подставляет вместо
сокета прокси-соединение с тем же интерфейсом и другим поведением. 150: сокет ядра
молча усекает датаграмму, не влезшую в буфер, а пакетные читатели sing поверх
потокового detour отвечают `io.ErrShortBuffer`; quic-go считает это фатальной
ошибкой и закрывает транспорт. WARP через секунды после установки h3-сессии шлёт
PMTU-зонды на 1–10 байт длиннее 1452 — и каждый MASQUE h3-туннель через такой detour
умирал; апстримные `hysteria2` и `tuic` несут тот же дефект. 157: голый TCP переживает
параллельные `Write` (`net.TCPConn` держит свой замок), а VLESS и sing-mux пишут
заголовок протокола первым `Write` под голым `bool`, и потоковый DNS из многих
горутин слал его дважды — `short read` до 190 в секунду. Третий пункт того же
контракта — дедлайны: его закрыла 146 в нашем MASQUE.

Урок реестра: апстримные тесты на `net.Dial` и loopback такой дефект не видят по
построению — сокет ядра выполняет контракт сам. Новый потребитель соединения через
`detour` проверяется по трём пунктам — дедлайны, чтение в короткий буфер,
параллельная запись, — а стенд идёт через потоковый detour, не через сокет. Фикс
ставится у потребителя или в обёртке, которая даёт detour-conn семантику ядра:
библиотеки, нарушающие контракт `net.Conn`, ради этого не форкаются.

**158/160 — цена на пакет зависит от железа.** 158 пришла от KeenProxy: на Keenetic
WG-туннель на 300–400 Мбит/с раздувал память до ~300 МБ — апстримный `wireguard-go`
возит с пакетом через очереди буфер в 64 КБ. Первая наша переработка копировала
пакет в малый буфер только при длинной очереди: замер на Mac M1 Pro показал, что
копия стоит +7–8 % на пакет. На NanoPi (Cortex-A55) та же копия оказалась от −3,7 до
+0,9 % к базе — слот остаётся в кэше, — и механизм с бюджетом покупал скорость,
которой на целевом классе устройств нет, ценой 8 МБ и счётчика, на котором ревью уже
нашло утечку. Профиль, присланный KeenProxy в ответ, показал ещё, что чинили меньшую
половину: самое большое пятно было на отправке. 160 нашлась тем же стендом: туннель
без `detour` отдавал на 22 % медленнее, чем тот же туннель через `detour` → `direct`.
Лишний слой не делает путь быстрее, значит, лишнюю работу делает короткий путь: слой
сокета обнулял все 128 заготовленных сообщений после каждой отправки.

Урок реестра: цену правки на пакет мерят на целевом классе железа, не на машине
разработчика — на M1 знак бывает обратный; варианты сравнивают переключателем в
одном бинарнике, потому что перекомпоновка сама сдвигает результат на проценты. И до
правки берут у репортёра профиль: он показывает, какую половину чинить.

**161/162/163 — ожидание, которое не слышит ухода, и снятие, которое не навсегда.**
Три записи подряд об одном классе: сервер принял TCP и замолчал, а ресурсы держатся
без предела. 161: HTTP-клиент `sing` прерывает ожидание ответа на CONNECT только по
отмене контекста, закрытие клиентского соединения до него не доходит — 768 попыток
на стенде оставили 777 горутин и 1546 fd. 162: пока прокси ждёт ответа сайта, сокет
клиента никто не читает, и уход клиента не замечен. 163: ожидание ACK между кусками
ClientHello слушает только контекст TLS-конфига, а закрытие по таймауту рукопожатия
ждёт, пока этот цикл отпустит дескриптор. Везде уход приходит по одному каналу, а
ожидание слушает другой.

161 сняли синком 166: `sing` начал ограничивать CONNECT сам. Тесты оставили стражами
апстримного механизма, и на синке 171 они перестали собираться — v1.14.7 убрал
`HandshakeTimeout`; патч вернули. С возвратом выяснилось, что удалённый файл патча
уносил чужую ношу: перевод отказа назначения SPEC 138 в HTTP-outbound вызывался
только из `handshake_lx.go`, синк 166 эту часть потерял, и ни в один стабильный релиз
она не попала. В v1.14.10 апстрим откатил ещё два своих исправления, пришедших в
lx.56, — одно из них частично закрывало 162 на 1.14; за ними следит запись 190.

Урок реестра: про каждое сетевое ожидание спрашивают, что его прервёт, если пир
молчит, а клиент ушёл, — и проверяют, что этот сигнал до ожидания доходит. И второй:
снятие — не конец записи. Апстрим может убрать своё исправление следующей версией;
при снятии тесты поведения остаются стражами апстримного механизма, а перед удалением
файла патча проверяется, кто ещё его вызывает.

## Особенности сопровождения

- **Апстрим-issue мы не заводили.** По 028/029/030/039/040/041/045 наверх ничего
  не отправлялось — значит условие снятия у них пассивное («апстрим
  однажды сам»), и проверять его нужно нам на каждом мерже. Если политику
  менять, отправка issue сделает срок снятия предсказуемым.
- **Фиксы в submodule — отдельный случай.** 010 жил в `wireguard-go`,
  041 живёт там же, 040 — в форке `sing-tun`; там снятие происходит
  не мержем апстрима, а бампом версии submodule — и заметить его сложнее
  (а встречный upstream-bump гитлинка на мерже нельзя принимать вслепую,
  иначе фикс молча откатится).
- **Field-подтверждение — часть работы.** Стенд воспроизводит механизм, а
  не условия, поэтому хотфикс считается закрытым либо прогоном на устройстве
  (040 — живыми восстановлениями), либо решением владельца по факту
  эксплуатации: 028/029/030/041 давно в релизах, а хвост задач `I`/`O`
  закрыт так 2026-09-24.
- **Новый хотфикс — отдельная задача.** Хотфикс со своей причиной получает
  свой номер в `SPECS/TASKS/` и строку реестра со ссылкой на эту задачу, даже
  если код лежит рядом с существующей: записанный в чужую задачу, он теряется
  в её журнале. Номер выдаётся сразу, вместе с заданием. Веткой существующей
  задачи хотфикс идёт только при той же причине: 087 (Safari) — ветка 086
  (Firefox), вторая строка 161 — те же рукопожатия без дедлайна на других
  прокси. Код по соседству, общий файл или общая область поводом не служат.
  Правка нашего собственного кода, найденная по пути, идёт в журнал той
  задачи, где её нашли.
- **Строка реестра — на каждую проверку снятия.** Учёт ведётся по проверкам,
  а не по папкам. Каждая правка апстрима, которая снимается отдельно, получает
  свою строку со своим условием снятия, даже внутри одной задачи (две строки
  161). Одна проверка с несколькими ветками — одна строка (054: стирание
  истории на TCP и UDP). Хотфикс внутри задачи-фичи помечается в своей строке
  как хотфикс (168 в urltest).
- **Действует с 2026-12-21.** Записи, заведённые раньше по правилу «одна зона —
  одна задача» (054, 125 и 168 в журнале urltest), в отдельные папки не
  переносятся, их строки разложены по проверкам. Решение владельца
  2026-12-21: так заведены 193 и 194.
