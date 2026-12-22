// Layers 4-6: routing, DNS, groups.
ARCHMAP.layers.push(
  {
    id: "route",
    hero: "Роутер",
    title: "Маршрутизация",
    lead: "Решает, через какой выход пойдёт соединение.",
    nodes: [
      {
        id: "route.entry", title: "Вход в роутер", lx: "part",
        brief: "Одна точка для соединений от всех входов.",
        what: [
          "Любой вход, получив соединение, вызывает один из двух методов роутера: для потока байтов (TCP) или для пакетов (UDP). Дальше путь не зависит от того, откуда соединение пришло.",
          "Роутер не пересылает данные. Он принимает решение, записывает его в метаданные и передаёт соединение тому, кто будет его обслуживать."
        ],
        iface: "adapter.ConnectionRouterEx: RouteConnectionEx, RoutePacketConnectionEx",
        src: ["core:route/route.go#routeConnection", "core:route/route.go#routePacketConnection"],
        inside: [
          { t: "DNS из TUN — без правил", d: "Соединение на адрес перехвата DNS сразу уходит во встроенный DNS, минуя обход правил.", src: "core:route/dns.go#hijackDNSStream" },
          { t: "Повтор отклонённого QUIC", d: "Роутер помнит поток QUIC, который отклонило правило, 30 секунд после последней попытки. Когда клиент присылает тот же поток снова, его сразу отклоняет то же правило, даже если имени сервера в этом пакете уже нет.", src: "core:route/udp_refusal_lx.go#refuseRepeatLx", lx: true },
          { t: "Обход правил", d: "Возвращает правило с конечным действием или ничего.", src: "core:route/route.go#matchRule" },
          { t: "Выбор выхода", d: "Из правила — названный в нём выход. Без правила — выход по умолчанию (route.final).", src: "core:route/route.go#routeConnection" },
          { t: "Разворот групп", d: "Если выход — группа, роутер строит цепочку до узла. На группе urltest цепочка останавливается: узел она выберет сама.", src: "core:route/group_resolve_lx.go#resolveOutboundLx", lx: true },
          { t: "Учёт", d: "Трекеры оборачивают соединение, чтобы считать трафик и показывать его в списке соединений.", src: "core:common/trafficcontrol/tracker.go#RoutedConnection" },
          { t: "Передача", d: "Соединение уходит менеджеру соединений вместе с выбранным выходом.", src: "core:route/conn.go#NewConnection" },
          { t: "Выход без менеджера", d: "Выход, который обслуживает соединение сам (таков chain), получает его напрямую, минуя менеджер соединений.", src: "core:route/route.go#ConnectionHandler" }
        ]
      },
      {
        id: "route.prepare", title: "Дополнение метаданных",
        brief: "Процесс, сосед по сети, домен по fakeip — до первого правила.",
        what: [
          "Перед обходом правил роутер дописывает в метаданные то, что можно узнать без чтения данных: какой процесс открыл соединение, MAC-адрес и имя устройства в локальной сети.",
          "Здесь же раскрывается fakeip: если адрес назначения — выданный ядром поддельный адрес, он заменяется на домен, для которого был выдан. Если адрес настоящий, включён dns.reverse_mapping и ядро недавно отвечало приложению на DNS-запрос с этим адресом, домен берётся из обратной таблицы. Если записи о поддельном адресе нет, соединение закрывается с ошибкой.",
          "Поиск процесса стоит дорого. Роутер ищет его, только когда о процессе спрашивает правило или поиск включён в конфиге, а результат кеширует. На Android приложение-владелец определяется всегда."
        ],
        iface: "prepareMatchMetadata",
        src: ["core:route/route.go#prepareMatchMetadata", "core:route/process_cache.go#searchProcessInfo", "core:route/router.go#findProcessLevel"]
      },
      {
        id: "route.rules", title: "Обход правил", lx: "part",
        brief: "Правила проверяются по порядку. Одни действия дополняют метаданные, другие завершают обход.",
        what: [
          "Правило — это условие и действие. Роутер идёт по списку сверху вниз и для каждого правила, чьё условие совпало с метаданными, выполняет действие.",
          "Действия делятся на два вида. Промежуточные (sniff, resolve, route-options) меняют метаданные, и обход продолжается: следующие правила видят их уже дополненными. Конечные (route, reject, hijack-dns) останавливают обход.",
          "Поэтому результат зависит от порядка правил: если домен может узнать только сниффер, правило по домену ставят ниже правила с действием sniff."
        ],
        iface: "matchRule → (selectedRule, buffers)",
        src: ["core:route/route.go#matchRule", "core:route/rule/rule_action.go"],
        inside: [
          { t: "Сравнение условия", d: "Правило сравнивает свои поля с метаданными.", src: "core:route/rule/rule_default.go" },
          { t: "Счётчик срабатываний", d: "Наше добавление: ядро считает, сколько раз сработало каждое правило.", src: "core:route/rule_hits_lx.go#countRuleHit", lx: true },
          { t: "Опции маршрута", d: "override_address и override_port меняют адрес назначения в метаданных. Прежний адрес сохраняется.", src: "core:route/route.go#applyRouteOptionsOverride" },
          { t: "sniff", d: "Прочитать первые байты, вписать протокол и домен. Обход продолжается.", src: "core:route/route.go#actionSniff" },
          { t: "resolve", d: "Разрешить домен в адреса через DNS. Обход продолжается. С route_only адреса нужны только правилам, а выход получает домен, если умеет его принять.", src: "core:route/route.go#actionResolve" },
          { t: "route, reject, hijack-dns", d: "Конечные действия. Обход останавливается, правило возвращается наверх.", src: "core:route/route.go#matchRule" },
          { t: "bypass", d: "С названным выходом — конечное. Без выхода — обход продолжается.", src: "core:route/route.go#matchRule" },
          { t: "Учёт отказов", d: "Наше добавление: срабатывание reject запоминается, и клиент может показать, что отклонено и каким правилом.", src: "core:route/refusal_lx.go#recordRefusalLx", lx: true }
        ]
      },
      {
        id: "route.ruleset", title: "Условия и наборы правил", lx: "part",
        brief: "Домен, адрес, порт, процесс, протокол, сеть — и готовые наборы.",
        what: [
          "Каждое поле условия — отдельный элемент со своей проверкой. Набор правил (rule-set) — это внешний список условий, локальный файл или загружаемый по ссылке, на который правило ссылается по имени.",
          "Условие может смотреть и на сеть, в которой находится устройство: gateway_mac_address проверяет MAC-адрес шлюза, dns_server_address и dns_search_domain — адреса DNS-серверов и поисковые домены, которые получил DNS-сервер системы, DHCP или VPN."
        ],
        iface: "adapter.Rule, adapter.RuleSet",
        src: ["core:route/rule/rule_default.go", "core:route/rule/rule_set.go", "core:route/rule/rule_set_local_lx.go", "core:route/rule/rule_item_gateway_mac_address.go#Match", "core:route/rule/rule_item_dns_server_address.go#Match", "core:route/rule/rule_item_dns_search_domain.go#Match"]
      },
      {
        id: "route.prematch", title: "Вердикт по первому пакету", lx: "part",
        brief: "Тот же обход правил, но для пакета, до сборки соединения.",
        what: [
          "Стек TUN спрашивает роутер о новом потоке раньше, чем соединение собрано. Роутер проходит те же правила с метаданными из одного пакета и отвечает, можно ли уже сейчас решить, что делать с потоком.",
          "Если правило ведёт на выход, который принимает IP-пакеты, роутер отвечает «пересылать пакетами» и передаёт новое назначение, если правило его меняло. Если для решения не хватает данных (нужен домен, а в первом пакете TCP данных нет), ответ — «продолжать», и стек собирает соединение обычным путём.",
          "Правило reject срабатывает здесь же: поток отклоняется, не дойдя до сборки соединения.",
          "Для TCP действие sniff на этом этапе невыполнимо: в первом пакете нет данных. Поэтому, встретив совпавшее правило sniff, роутер сразу отвечает «продолжать». Правило, которое должно отправить TCP в туннель пакетами, ставят выше sniff. Наша опция tcp_lookahead у правила sniff разрешает роутеру заглянуть в правила ниже, но только чтобы отказать раньше."
        ],
        iface: "Router.PreMatch(metadata, firstPacket) → PreMatchResult",
        src: ["core:route/route.go#PreMatch", "core:route/route.go#preMatchFlow", "core:adapter/router.go#JudgeFlow"],
        inside: [
          { t: "Повтор отклонённого QUIC", d: "Ответ — «продолжать»: поток отклонит то же правило в полном обходе.", src: "core:route/udp_refusal_lx.go#refusedBeforeLx", lx: true },
          { t: "Метаданные", d: "Метаданные дополняются так же, как перед полным обходом: процесс, сосед, fakeip.", src: "core:route/route.go#prepareMatchMetadata" },
          { t: "sniff", d: "UDP: сниффер читает первый пакет. Если одного пакета мало, ответ — «продолжать». TCP: сразу «продолжать». ICMP: правило пропускается.", src: "core:route/route.go#PreMatch" },
          { t: "resolve", d: "Домен разрешается прямо здесь. Если DNS вернул ошибку, поток отклоняется.", src: "core:route/route.go#actionResolve" },
          { t: "reject, hijack-dns", d: "reject отклоняет поток или молча отбрасывает его. hijack-dns забирает запросы UDP пакетами; TCP идёт в полный обход.", src: "core:route/route.go#PreMatchHijackDNS" },
          { t: "bypass", d: "Без названного выхода поток при auto_redirect идёт мимо ядра, а стек TUN собирает соединение. Если назначение — домен или его изменило правило, ответ — «продолжать».", src: "core:route/route.go#PreMatchBypass" },
          { t: "Доставит ли выход", d: "Если включён lx.fast_fail, поток, который выход не сможет доставить, отклоняется до пересылки и до сборки соединения.", src: "core:route/fast_fail_lx.go#preMatchFlowLx", lx: true },
          { t: "Берёт ли выход пакеты", d: "Группа разворачивается до текущего узла. Если узел не возит IP-пакеты, ответ — «продолжать».", src: "core:route/route.go#preMatchFlow" },
          { t: "fakeip нужен адрес", d: "Пакет нельзя отправить на поддельный адрес. Если правило resolve не дало настоящего адреса той же версии IP, поток отклоняется.", src: "core:route/route.go#preMatchFlow" }
        ]
      },
      {
        id: "route.fastfail", title: "Быстрый отказ", lx: true,
        brief: "Ядро сразу отказывает соединению, которое выбранный выход не сможет доставить.",
        what: [
          "При быстром отказе приложение сразу получает «connection refused» и берёт следующий адрес, например IPv4. Пример: приложение идёт на адрес IPv6, а в туннеле IPv6 нет. Без быстрого отказа TUN соединение примет, ядро попробует его открыть, а приложение будет ждать таймаута.",
          "Проверка работает в вердикте по первому пакету и включается настройкой lx.fast_fail. Она опирается на два источника: что выход знает о себе из конфига и проба, которая показывает, проходит ли через узел IPv6.",
          "Роутер проверяет адрес из пакета. Назначение, известное только доменом, не проверяется. Исключение — fakeip: там проверяется версия IP самого пакета.",
          "Такой отказ не считается срабатыванием правила reject. Правило reject после 50 отказов за 30 секунд начинает молча отбрасывать пакеты, а быстрый отказ всегда остаётся отказом."
        ],
        iface: "lx.fast_fail: auto, ipv6_probe; tcp_lookahead у правила sniff",
        src: ["core:route/fast_fail_lx.go#preMatchFlowLx", "core:route/fast_fail_lx.go#fastFailAutoLx", "core:route/fast_fail_probe_lx.go", "core:option/lx_fast_fail.go#LXFastFail"],
        inside: [
          { t: "TCP или UDP", d: "Выход, который возит только TCP, отказывает UDP. Таков SOCKS4, если не включён udp_over_tcp.", src: "core:route/fast_fail_auto_lx.go#FastFailNetworksLx", lx: true },
          { t: "Версия IP", d: "Туннель (wireguard, openvpn, openconnect, masque-client) берёт только те версии, для которых у него есть адрес. Для IPv6 нужен ещё MTU не меньше 1280. У SOCKS4 нет IPv6. Для direct проверяются адреса его сетевого интерфейса.", src: "core:protocol/wireguard/fast_fail_lx.go#FastFailAddressesLx", lx: true },
          { t: "Разрешённые адреса", d: "Адрес вне allowed_ips туннеля WireGuard или вне маршрутов Tailscale получает отказ.", src: "core:protocol/wireguard/fast_fail_lx.go#FastFailAllowedLx", lx: true },
          { t: "Проба IPv6", d: "Проба нужна, потому что адрес в конфиге ещё не значит, что IPv6 работает. Ядро открывает через узел TLS к адресам публичных DNS (Cloudflare, Google, Alibaba): по IPv6 и, для контроля, по IPv4. Ответил IPv6 — он проходит. Ответил только IPv4 — IPv6 получает отказ. Соединение пробу не ждёт, оно читает последний результат. По умолчанию wireguard, openvpn, openconnect и masque-client не пробуются (exclude).", src: "core:route/fast_fail_probe_lx.go#judge", lx: true },
          { t: "На пробу никто не ответил", d: "Пока первая проба не закончилась, IPv6 получает отказ. Если не ответил ни IPv6, ни IPv4, прокси-узел отказывает и дальше, а direct и туннели IPv6 пропускают: у них тишина ничего не доказывает. Дальше ядро повторяет пробу одной парой адресов по очереди, не чаще раза в 5 минут; любой ответ запускает полную пробу.", src: "core:route/fast_fail_probe_lx.go#fastFailRetryLx", lx: true },
          { t: "Группы", d: "urltest отказывает, только если отказал бы каждый её узел. selector проверяется по текущему узлу.", src: "core:route/fast_fail_lx.go#fastFailJudgeLx", lx: true },
          { t: "TCP за правилом sniff", d: "В первом пакете TCP домена нет, и обход обычно останавливается на sniff. С tcp_lookahead роутер идёт дальше без домена и может только одно из двух: отказать или ответить «продолжать».", src: "core:route/fast_fail_lx.go#fastFailStepLx", lx: true }
        ]
      },
      {
        id: "route.refusals", title: "Отказы", lx: true,
        brief: "Ядро помнит, что отклонили правила, и показывает это клиенту.",
        what: [
          "Ядро хранит отклонённые соединения отдельно от живых: до 1000 записей, одинаковые сливаются в одну со счётчиком. В обычный список они не попадают: такое соединение не получает выхода, и трекеры его не видят.",
          "Туда попадают отказы правил маршрутизации, по первому пакету и в полном обходе, и отказы DNS-правил. Клиент, который попросил отказы, получает их в одном потоке с соединениями, не чаще раза в секунду."
        ],
        iface: "SubscribeConnections",
        src: ["core:common/refusal/store.go#Record", "core:route/refusal_lx.go#recordRefusalLx", "core:dns/refusal_lx.go#recordRefusalLx", "core:daemon/started_service_refused_lx.go#refusedEventsLx"]
      },
      {
        id: "route.hostingress", title: "Пир туннеля к устройству", lx: true,
        brief: "Правила маршрутизации решают, дойдёт ли пир туннеля до самого устройства.",
        what: [
          "Пир туннеля может открыть соединение на адрес устройства в туннеле, то есть к программе на самом устройстве. Прежде чем пустить его, ядро проходит тот же список правил.",
          "Правило reject отказывает пиру. Правило, ведущее на direct, или отсутствие подходящего правила пропускает пакеты к устройству как есть. Выход по умолчанию важен, только если это block. Правило, которое ведёт на другой выход или которому нужны данные соединения, отправляет его в полный обход."
        ],
        iface: "JudgeHostIngressLx → accept, reject, hijack-dns, flow",
        src: ["core:route/host_ingress_lx.go#JudgeHostIngressLx", "core:adapter/host_ingress_lx.go#HostIngressRouterLx"]
      },
      {
        id: "route.resolve", title: "Разворот групп", lx: "part",
        brief: "Роутер доводит соединение до узла или до группы urltest, которая выбирает узел сама.",
        what: [
          "Апстрим разворачивает цепочку групп прямо в роутере: спрашивает у каждой группы текущий узел и отдаёт соединение конечному узлу.",
          "Наша группа urltest выбирает узел для каждого соединения отдельно и умеет повторить попытку на другом узле. Поэтому мы останавливаем разворот на ней: роутер отдаёт соединение самой группе, а она выбирает узел в момент открытия."
        ],
        iface: "resolveOutbound, resolveOutboundLx",
        src: ["core:route/route.go#resolveOutbound", "core:route/group_resolve_lx.go#resolveOutboundLx"]
      },
      {
        id: "route.trackers", title: "Трекеры", lx: "part",
        brief: "Учёт трафика и список живых соединений.",
        what: [
          "После решения роутер оборачивает соединение в трекеры. Трекер считает байты в обе стороны и держит запись о соединении: откуда, куда, по какому правилу, через какой выход. Эти записи показывает клиент.",
          "Наше добавление: запись показывает весь путь. Цепочка идёт через группы до узла, который открыл соединение, и дальше по его detour."
        ],
        iface: "adapter.ConnectionTracker: RoutedConnection, RoutedFlow",
        src: ["core:common/trafficcontrol/tracker.go#RoutedConnection", "core:common/trafficcontrol/tracker_lx.go", "core:common/trafficcontrol/tracker_lx.go#displayChainLx"]
      }
    ]
  },
  {
    id: "dns",
    title: "DNS",
    lead: "Собственный DNS ядра: свои правила, свои серверы, свой кеш.",
    nodes: [
      {
        id: "dns.router", title: "DNS-роутер",
        brief: "Для каждого запроса выбирает сервер по своим правилам.",
        what: [
          "У DNS свой список правил, отдельный от правил маршрутизации. Запрос сравнивается с ними так же, по порядку, и уходит на сервер, названный в совпавшем правиле, или на сервер по умолчанию.",
          "DNS-правило умеет не только назвать сервер: оно может отклонить запрос, дать готовый ответ или сначала спросить сервер, чтобы следующие правила проверили его ответ (evaluate, respond). Правила, ведущие на fakeip, для внутренних запросов пропускаются.",
          "DNS-роутер обслуживает два вида запросов: внешние, перехваченные у приложений, и внутренние — когда самому ядру нужно разрешить домен, например адрес прокси-сервера.",
          "При включённом dns.reverse_mapping роутер запоминает адреса из ответов A и AAAA и домен, которому они принадлежат. Потом роутер соединений находит по адресу домен."
        ],
        iface: "adapter.DNSRouter: Exchange, ExchangeAsync, Lookup",
        src: ["core:dns/router.go#ExchangeAsync", "core:dns/router.go#Lookup", "core:dns/router.go#walkDNSRules", "core:dns/router.go#resolveDNSRoute", "core:dns/router.go#recordReverseMapping"]
      },
      {
        id: "dns.hijack", title: "Перехват DNS", lx: "part",
        brief: "DNS-запросы приложений не уходят наружу — на них отвечает ядро.",
        what: [
          "Запрос приложения к любому DNS-серверу приходит в ядро как обычный трафик. Действие hijack-dns в правилах маршрутизации забирает его и передаёт DNS-роутеру. Приложение получает ответ и не замечает подмены.",
          "Запрос на адрес DNS самого туннеля (следующий за адресом TUN) TUN-вход при auto_route перехватывает сам, не спрашивая правила.",
          "Наша вставка: запрос обрабатывается в отдельной горутине. В апстриме медленный DNS-сервер останавливает цикл чтения пакетов, и на время ожидания замирает весь трафик."
        ],
        iface: "hijackDNSStream, HijackDNSPacket",
        src: ["core:route/dns.go#hijackDNSStream", "core:route/dns.go#HijackDNSPacket"]
      },
      {
        id: "dns.client", title: "Клиент и кеш",
        brief: "Отправляет запрос через транспорт и запоминает ответ.",
        what: [
          "Общий для всех серверов слой: проверяет кеш, отправляет запрос выбранному транспорту, сохраняет ответ на время его жизни.",
          "Кеш у каждого сервера свой, а если ответы сервера зависят от сети — ещё и свой для каждой сети. Если такой же запрос уже в пути, второй ждёт его ответа. При включённом optimistic-кеше устаревший ответ отдаётся сразу, а обновляется в фоне."
        ],
        iface: "adapter.DNSClient",
        src: ["core:dns/client.go", "core:dns/client.go#environmentHash", "core:dns/client.go#cacheLock", "core:dns/client.go#backgroundRefreshDNS"]
      },
      {
        id: "dns.transports", title: "Транспорты DNS",
        brief: "UDP, TCP, TLS, HTTPS, QUIC, системный, hosts, DHCP, DNS из VPN.",
        what: [
          "Транспорт — это способ доставить запрос серверу. Каждый сервер из конфига — экземпляр транспорта. Транспорт открывает соединения через диалер, как любой выход, поэтому DNS-запрос можно отправить через любой выход.",
          "Адрес сервера не всегда задан в конфиге. Сервер dhcp берёт его из сети, серверы tailscale, openvpn, openconnect, sstp и ikev2 — из своего туннеля. Туннель может передать и поисковые домены: имя без точки сначала проверяется с каждым из них.",
          "Запросы делят одно соединение с сервером. Запрос, не дождавшийся ответа, завершается один, остальные в том же соединении продолжаются."
        ],
        iface: "adapter.DNSTransport: Exchange",
        src: ["core:dns/transport/udp.go", "core:dns/transport/https.go", "core:dns/transport_manager.go", "core:dns/transport/dhcp/dhcp.go", "core:protocol/openvpn/dns_transport.go#NewDNSTransport", "core:protocol/ikev2/dns_transport.go#NewDNSTransport", "core:dns/transport/exchange_strategy.go#ExchangeWithSearchDomains", "core:dns/transport/multiplexer.go#completeContextDone"]
      },
      {
        id: "dns.fakeip", title: "fakeip",
        brief: "Вместо настоящего адреса приложение получает поддельный, а ядро помнит домен.",
        what: [
          "Сервер fakeip отвечает на запрос сам, никуда не обращаясь: выдаёт адрес из служебного диапазона и запоминает пару «адрес — домен». Когда приложение откроет соединение на этот адрес, роутер по таблице восстановит домен и будет работать с ним.",
          "Так ядро узнаёт домен без сниффинга и не ждёт настоящего DNS-ответа до начала соединения.",
          "Адрес закрепляется за доменом: на повторный запрос выдаётся тот же. При включённом store_fakeip пара пишется в файл кеша раньше, чем ответ уходит приложению, поэтому адреса, которые запомнили приложения, работают и после перезапуска. Когда диапазон кончается, самые старые адреса выдаются заново."
        ],
        iface: "adapter.FakeIPTransport, adapter.FakeIPStore",
        src: ["core:dns/transport/fakeip/fakeip.go", "core:dns/transport/fakeip/store.go", "core:route/route.go#prepareMatchMetadata", "core:dns/transport/fakeip/store.go#createNew"]
      },
      {
        id: "dns.group", title: "Группа DNS-серверов", lx: true,
        brief: "Несколько серверов под одним именем: не ответил один — отвечает другой.",
        what: [
          "Сервер типа group объединяет несколько серверов под одним тегом: если один не отвечает, запрос уходит к другим. В апстриме запрос при сетевой ошибке или таймауте падает без повтора. Серверы типа hosts перечисляют отдельно, в поле hosts: на имена, которые они знают, группа отвечает из них, не выходя в сеть.",
          "Кого спрашивать, решает режим. stable (по умолчанию) держится одного сервера, пока он отвечает. fastest время от времени спрашивает всех и остаётся с тем, кто чаще выигрывает. parallel отправляет каждый запрос всем и берёт первый ответ.",
          "Сервер, который ошибся, откладывается на срок error_ttl, по умолчанию 2 минуты, а неудавшийся запрос сразу уходит остальным. Если отложены все, запрос делает одну попытку через сервер, у которого ошибок меньше. Смена сети эти отметки стирает."
        ],
        iface: "dns.servers[].type = group",
        src: ["core:dns/transport/group/group.go", "core:dns/transport/group/fan.go", "core:dns/transport/group/hosts.go", "core:dns/transport/group/group.go#selectTarget"]
      }
    ]
  },
  {
    id: "group",
    title: "Группы и выбор узла",
    lead: "Выход, который сам не соединяется, а выбирает другой выход.",
    nodes: [
      {
        id: "group.selector", title: "selector",
        brief: "Узел выбирает пользователь.",
        what: [
          "Группа с ручным выбором: клиент показывает список и переключает текущий узел через API. При включённом файле кеша (cache_file) выбор переживает перезапуск. Пока выбора нет, работает узел default, а без него — первый в списке."
        ],
        iface: "adapter.OutboundGroup: Selected, AttachConnection",
        src: ["core:protocol/group/selector.go", "core:protocol/group/selector.go#SelectOutbound"]
      },
      {
        id: "group.urltest", title: "urltest",
        brief: "Узел выбирает ядро по результатам проверок.",
        what: [
          "Группа периодически открывает через каждый узел проверочный адрес и замеряет задержку. В апстриме выбирается узел с наименьшей задержкой.",
          "Проверки идут, пока группой пользуются: их запускает первое соединение, а после idle_timeout без соединений они останавливаются. Когда устройство переходит в другую сеть, группа проверяет узлы вне очереди.",
          "Замер задержки может попросить и клиент через API. Он доверяет тем же корневым сертификатам, что и ядро, поэтому из-за сертификатов его результат не расходится с проверкой самой группы."
        ],
        iface: "adapter.OutboundGroup",
        src: ["core:protocol/group/urltest.go#URLTest", "core:protocol/group/urltest.go#Touch", "core:protocol/group/urltest.go#InterfaceUpdated", "core:common/urltest/urltest.go#URLTest"]
      },
      {
        id: "group.modes", title: "Режимы urltest", lx: true,
        brief: "По задержке, пул для распределения соединений, резерв по порядку.",
        what: [
          "Настройка urltest.mode решает, как группа использует результаты проверок. Одни и те же узлы могут работать по одному, по задержке или в заданном порядке, либо по нескольку сразу."
        ],
        iface: "urltest.mode: fastest, balancer, failover",
        src: ["core:protocol/group/urltest_policy_lx.go", "core:protocol/group/urltest_hold_lx.go", "core:protocol/group/urltest_pool_lx.go", "core:protocol/group/urltest_ordered_lx.go"],
        inside: [
          { t: "fastest", d: "По умолчанию. Работает узел с наименьшей задержкой; узел, который быстрее меньше чем на tolerance, его не вытесняет. Узел, который не открыл соединения, открытые другими, получает штрафы и уступает хорошим.", src: "core:protocol/group/urltest_policy_lx.go#fastestPolicy", lx: true },
          { t: "fastest с tolerance: false", d: "Удержание: группа держит выбранный узел, пока он отвечает, даже если другие стали быстрее.", src: "core:protocol/group/urltest_policy_lx.go#holdPolicy", lx: true },
          { t: "balancer", d: "Одновременно работают несколько узлов: соединения распределяются по слотам пула. Замолчавший узел заменяется запасным.", src: "core:protocol/group/urltest_policy_lx.go#balancerPolicy", lx: true },
          { t: "failover", d: "Работает первый живой узел списка. При отказе группа спускается ниже и возвращается наверх, когда верхний узел ответил дважды подряд.", src: "core:protocol/group/urltest_ordered_lx.go#orderedPolicy", lx: true }
        ]
      },
      {
        id: "group.pick", title: "Выбор на соединение", lx: true,
        brief: "Узел выбирается в момент открытия каждого соединения.",
        what: [
          "Группа получает соединение целиком и выбирает узел сама, когда его открывает. Если узел не открыл соединение, группа делает одну вторую попытку на другом узле. Если она удалась, приложение отказа не видит.",
          "В режиме failover вторая попытка делается только для TCP. Соединение, которое открылось и потом оборвалось, не переносится: приложение открывает новое."
        ],
        iface: "URLTest.DialContext",
        src: ["core:protocol/group/urltest.go#DialContext", "core:protocol/group/urltest_selected_lx.go#SelectsPerConnectionLx", "core:protocol/group/urltest_ordered_lx.go#dialFailed", "core:protocol/group/urltest_penalty_lx.go"]
      },
      {
        id: "group.sticky", title: "В какой слот попадёт соединение", lx: true,
        brief: "В режиме balancer один сайт ходит через один узел.",
        what: [
          "Ядро считает ключ соединения, и один ключ всегда ведёт в один и тот же слот пула. Так запросы одной сессии приходят на сайт с одного адреса. Если раздавать узлы по кругу, адреса меняются, и сайт может прервать сессию.",
          "Ключ задаёт sticky_hash. Элемент может быть цепочкой через «|»: берётся первая часть, которая известна. По умолчанию ключ — приложение или адрес устройства плюс базовый домен. Базовый домен — часть имени, которую зарегистрировал владелец сайта: у www.example.com и api.example.com он один. Со значением none ключа нет, и пул раздаёт живые узлы по кругу.",
          "Если сайт не открывается через свой узел, но отвечает через другой, он переезжает туда целиком: следом идут все имена с этим базовым доменом. Между двумя проверками сайт переезжает не больше раз, чем слотов в пуле."
        ],
        iface: "balancer.sticky_hash: base_domain, process, source_ip, dest_ip…",
        src: ["core:protocol/group/urltest_balance_lx.go#pickKeyed", "core:protocol/group/urltest_balance_lx.go#defaultStickyHash", "core:protocol/group/urltest_base_domain_lx.go#stickyBaseDomain", "core:protocol/group/urltest_rr_shift_lx.go#moveBase"],
        inside: [
          { t: "Ключ", d: "Известные части соединения сворачиваются в одно число.", src: "core:protocol/group/urltest_rr_shift_lx.go#stickyHashOf", lx: true },
          { t: "Слот", d: "Число даёт слот с учётом переезда сайта, если он был.", src: "core:protocol/group/urltest_rr_shift_lx.go#slotShift", lx: true },
          { t: "Мёртвый слот", d: "Если узел слота не отвечает, его соединения по тому же ключу расходятся по живым слотам. Остальные остаются на месте.", src: "core:protocol/group/urltest_balance_lx.go#liveSlot", lx: true },
          { t: "Замена", d: "Замолчавший узел проверяется вне очереди. Если он не ответил, а другие отвечают, его слот занимает запасной.", src: "core:protocol/group/urltest_rr_heal_lx.go#rrWriteSlot", lx: true }
        ]
      },
      {
        id: "group.interrupt", title: "Обрыв при смене узла",
        brief: "Группа помнит свои соединения и может закрыть их, когда выбор изменился.",
        what: [
          "Роутер прикрепляет соединение к каждой группе в цепочке. Когда группа меняет узел и в конфиге включено interrupt_exist_connections, она закрывает прикреплённые соединения, и приложения переподключаются уже через новый узел. Соединения, которые ядро открыло для себя, закрываются при любой смене узла."
        ],
        iface: "OutboundGroup.AttachConnection",
        src: ["core:route/route.go#registerInterrupt", "core:common/interrupt/group.go#Interrupt"]
      },
      {
        id: "group.chain", title: "chain", lx: true,
        brief: "Многохоповый путь из существующих узлов и групп.",
        what: [
          "Выход chain строит путь через несколько серверов. На каждой позиции стоит узел или группа. При загрузке конфига ядро прописывает узлам каждой следующей позиции detour на предыдущую. Узлы не копируются, и группа на позиции выбирает как обычно.",
          "Клиент может выключить позицию, не меняя конфиг: тогда путь идёт мимо неё. Выбор переживает перезапуск."
        ],
        iface: "type: chain",
        src: ["core:protocol/chain/chain.go", "core:protocol/chain/hop.go", "core:protocol/chain/chain.go#SetPositionEnabled", "core:protocol/chain/rewrite.go"]
      }
    ]
  }
);
