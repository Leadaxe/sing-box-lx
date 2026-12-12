// Layers 4-6: routing, DNS, groups.
ARCHMAP.layers.push(
  {
    id: "route",
    hero: "Роутер",
    title: "Маршрутизация",
    lead: "Решает, через какой выход пойдёт соединение.",
    nodes: [
      {
        id: "route.entry", title: "Вход в роутер",
        brief: "Одна точка для соединений от всех входов.",
        what: [
          "Любой вход, получив соединение, вызывает один из двух методов роутера: для потока байтов (TCP) или для пакетов (UDP). Дальше путь не зависит от того, откуда соединение пришло.",
          "Роутер не пересылает данные. Он принимает решение, записывает его в паспорт и передаёт соединение тому, кто будет его обслуживать."
        ],
        iface: "adapter.ConnectionRouterEx: RouteConnectionEx, RoutePacketConnectionEx",
        src: ["core:route/route.go#routeConnection", "core:route/route.go#routePacketConnection"],
        inside: [
          { t: "DNS из TUN — без правил", d: "Соединение на адрес перехвата DNS сразу уходит во встроенный DNS, минуя обход правил.", src: "core:route/dns.go#hijackDNSStream" },
          { t: "Обход правил", d: "Возвращает правило с конечным действием или ничего.", src: "core:route/route.go#matchRule" },
          { t: "Выбор выхода", d: "Из правила — названный в нём выход. Без правила — выход по умолчанию (route.final).", src: "core:route/route.go#routeConnection" },
          { t: "Разворот групп", d: "Если выход — группа, роутер строит цепочку до конечного узла.", src: "core:route/group_resolve_lx.go#resolveOutboundLx", lx: true },
          { t: "Учёт", d: "Трекеры оборачивают соединение, чтобы считать трафик и показывать его в списке соединений.", src: "core:common/trafficcontrol/tracker.go#RoutedConnection" },
          { t: "Передача", d: "Соединение уходит менеджеру соединений вместе с выбранным выходом.", src: "core:route/conn.go#NewConnection" }
        ]
      },
      {
        id: "route.prepare", title: "Дополнение паспорта",
        brief: "Процесс, сосед по сети, домен по fakeip — до первого правила.",
        what: [
          "Перед обходом правил роутер дописывает в паспорт то, что можно узнать без чтения данных: какой процесс открыл соединение, MAC-адрес и имя устройства в локальной сети.",
          "Здесь же раскрывается fakeip: если адрес назначения — выданный ядром поддельный адрес, он заменяется на домен, для которого был выдан. Если адрес настоящий, включён dns.reverse_mapping и ядро недавно отвечало приложению на DNS-запрос с этим адресом, домен берётся из обратной таблицы."
        ],
        iface: "prepareMatchMetadata",
        src: ["core:route/route.go#prepareMatchMetadata", "core:route/process_cache.go#searchProcessInfo"]
      },
      {
        id: "route.rules", title: "Обход правил", lx: "part",
        brief: "Правила проверяются по порядку. Одни действия дополняют паспорт, другие завершают обход.",
        what: [
          "Правило — это условие и действие. Роутер идёт по списку сверху вниз и для каждого правила, чьё условие совпало с паспортом, выполняет действие.",
          "Действия делятся на два вида. Промежуточные (sniff, resolve, route-options) меняют паспорт, и обход продолжается: следующие правила видят уже дополненный паспорт. Конечные (route, reject, hijack-dns) останавливают обход.",
          "Поэтому порядок правил важен: правило по домену сработает только после правила с действием sniff."
        ],
        iface: "matchRule → (selectedRule, buffers)",
        src: ["core:route/route.go#matchRule", "core:route/rule/rule_action.go"],
        inside: [
          { t: "Совпало ли условие", d: "Правило сравнивает свои поля с паспортом.", src: "core:route/rule/rule_default.go" },
          { t: "Счётчик срабатываний", d: "Наше добавление: ядро считает, сколько раз сработало каждое правило.", src: "core:route/rule_hits_lx.go#countRuleHit", lx: true },
          { t: "Опции маршрута", d: "override_address и override_port меняют адрес назначения в паспорте. Прежний адрес сохраняется.", src: "core:route/route.go#applyRouteOptionsOverride" },
          { t: "sniff", d: "Прочитать первые байты, вписать протокол и домен. Обход продолжается.", src: "core:route/route.go#actionSniff" },
          { t: "resolve", d: "Разрешить домен в адреса через DNS. Обход продолжается.", src: "core:route/route.go#actionResolve" },
          { t: "route, reject, hijack-dns", d: "Конечные действия. Обход останавливается, правило возвращается наверх.", src: "core:route/route.go#matchRule" },
          { t: "bypass", d: "С названным выходом — конечное. Без выхода — обход продолжается.", src: "core:route/route.go#matchRule" }
        ]
      },
      {
        id: "route.ruleset", title: "Условия и наборы правил", lx: "part",
        brief: "Домен, адрес, порт, процесс, протокол, сеть — и готовые наборы.",
        what: [
          "Каждое поле условия — отдельный элемент со своей проверкой. Набор правил (rule-set) — это внешний список условий, локальный файл или загружаемый по ссылке, на который правило ссылается по имени."
        ],
        iface: "adapter.Rule, adapter.RuleSet",
        src: ["core:route/rule/rule_default.go", "core:route/rule/rule_set.go", "core:route/rule/rule_set_local_lx.go"]
      },
      {
        id: "route.prematch", title: "Вердикт по первому пакету",
        brief: "Тот же обход правил, но для пакета, до сборки соединения.",
        what: [
          "Стек TUN спрашивает роутер о новом потоке раньше, чем соединение собрано. Роутер проходит те же правила с паспортом из одного пакета и отвечает, можно ли решить судьбу потока прямо сейчас.",
          "Если правило ведёт на выход, который принимает IP-пакеты, роутер отвечает «пересылать пакетами» и передаёт новое назначение, если правило его меняло. Если для решения не хватает данных — например, нужен домен, а в первом пакете TCP данных нет, — ответ «продолжать», и стек собирает соединение обычным путём.",
          "Правило reject срабатывает здесь же: поток отклоняется, не дойдя до сборки соединения.",
          "Для TCP действие sniff на этом этапе невыполнимо: в первом пакете нет данных. Поэтому, встретив совпавшее правило sniff, роутер сразу отвечает «продолжать». Правило, которое должно отправить TCP в туннель пакетами, ставят выше sniff."
        ],
        iface: "Router.PreMatch(metadata, firstPacket) → PreMatchResult",
        src: ["core:route/route.go#PreMatch", "core:route/route.go#preMatchFlow", "core:adapter/router.go#JudgeFlow"]
      },
      {
        id: "route.resolve", title: "Разворот групп", lx: "part",
        brief: "Выход из правила может быть группой. Кто выбирает узел?",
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
          "После решения роутер оборачивает соединение в трекеры. Трекер считает байты в обе стороны и держит запись о соединении: откуда, куда, по какому правилу, через какой выход. Эти записи показывает клиент."
        ],
        iface: "adapter.ConnectionTracker: RoutedConnection, RoutedFlow",
        src: ["core:common/trafficcontrol/tracker.go#RoutedConnection", "core:common/trafficcontrol/tracker_lx.go"]
      }
    ]
  },
  {
    id: "dns",
    title: "DNS",
    lead: "Собственный DNS ядра: свои правила, свои серверы, свой кэш.",
    nodes: [
      {
        id: "dns.router", title: "DNS-роутер",
        brief: "Для каждого запроса выбирает сервер по своим правилам.",
        what: [
          "У DNS свой список правил, отдельный от правил маршрутизации. Запрос сравнивается с ними так же, по порядку, и уходит на сервер, названный в совпавшем правиле, или на сервер по умолчанию.",
          "DNS-роутер обслуживает два вида запросов: внешние, перехваченные у приложений, и внутренние — когда самому ядру нужно разрешить домен, например адрес прокси-сервера."
        ],
        iface: "adapter.DNSRouter: Exchange, Lookup",
        src: ["core:dns/router.go#Exchange", "core:dns/router.go#Lookup", "core:dns/router.go#matchDNS"]
      },
      {
        id: "dns.hijack", title: "Перехват DNS", lx: "part",
        brief: "DNS-запросы приложений не уходят наружу — на них отвечает ядро.",
        what: [
          "Запрос приложения к любому DNS-серверу приходит в ядро как обычный трафик. Действие hijack-dns в правилах маршрутизации забирает его и передаёт DNS-роутеру. Приложение получает ответ и не замечает подмены.",
          "Запрос на адрес DNS самого туннеля (следующий за адресом TUN) вход TUN при auto_route перехватывает сам, не спрашивая правила.",
          "Наша вставка: запрос обрабатывается в отдельной горутине. В апстриме медленный DNS-сервер останавливал цикл чтения пакетов, и на время ожидания замирал весь трафик."
        ],
        iface: "hijackDNSStream, HijackDNSPacket",
        src: ["core:route/dns.go#hijackDNSStream", "core:route/dns.go#HijackDNSPacket"]
      },
      {
        id: "dns.client", title: "Клиент и кэш",
        brief: "Отправляет запрос через транспорт и запоминает ответ.",
        what: [
          "Общий для всех серверов слой: проверяет кэш, отправляет запрос выбранному транспорту, сохраняет ответ на время его жизни."
        ],
        iface: "adapter.DNSClient",
        src: ["core:dns/client.go"]
      },
      {
        id: "dns.transports", title: "Транспорты DNS",
        brief: "UDP, TCP, TLS, HTTPS, QUIC, системный, hosts, DHCP.",
        what: [
          "Транспорт — это способ доставить запрос серверу. Каждый сервер из конфига — экземпляр транспорта. Транспорт открывает соединения через обычный диалер ядра, поэтому DNS-запрос можно отправить через любой выход."
        ],
        iface: "adapter.DNSTransport: Exchange",
        src: ["core:dns/transport/udp.go", "core:dns/transport/https.go", "core:dns/transport_manager.go"]
      },
      {
        id: "dns.fakeip", title: "fakeip",
        brief: "Вместо настоящего адреса приложение получает поддельный, а ядро помнит домен.",
        what: [
          "Сервер fakeip отвечает на запрос мгновенно: выдаёт адрес из служебного диапазона и запоминает пару «адрес — домен». Когда приложение откроет соединение на этот адрес, роутер по таблице восстановит домен и будет работать с ним.",
          "Так ядро узнаёт домен без сниффинга и не ждёт настоящего DNS-ответа до начала соединения."
        ],
        iface: "adapter.FakeIPTransport, adapter.FakeIPStore",
        src: ["core:dns/transport/fakeip/fakeip.go", "core:dns/transport/fakeip/store.go", "core:route/route.go#prepareMatchMetadata"]
      },
      {
        id: "dns.group", title: "Группа DNS-серверов", lx: true,
        brief: "Несколько серверов под одним именем: не ответил один — отвечает другой.",
        what: [
          "В апстриме запрос, который правило направило на сервер, при сетевой ошибке или таймауте падает без повтора. Тип group объединяет несколько серверов под одним тегом: если один не отвечает, запрос уходит к другим."
        ],
        iface: "dns.servers[].type = group",
        src: ["core:dns/transport/group/group.go", "core:dns/transport/group/fan.go"]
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
        brief: "Узел выбирает человек.",
        what: [
          "Группа с ручным выбором: клиент показывает список и переключает текущий узел через API."
        ],
        iface: "adapter.OutboundGroup: Selected, AttachConnection",
        src: ["core:protocol/group/selector.go"]
      },
      {
        id: "group.urltest", title: "urltest",
        brief: "Узел выбирает ядро по результатам проверок.",
        what: [
          "Группа периодически открывает через каждый узел проверочный адрес и замеряет задержку. В апстриме выбирается узел с наименьшей задержкой."
        ],
        iface: "adapter.OutboundGroup",
        src: ["core:protocol/group/urltest.go#URLTest"]
      },
      {
        id: "group.modes", title: "Режимы urltest", lx: true,
        brief: "Удержание узла, пул для распределения соединений, резерв по порядку.",
        what: [
          "Мы добавили к выбору по задержке три вещи: удержание: группа держит выбранный узел, пока он отвечает, даже если другие стали быстрее; пул узлов, по которому распределяются соединения; резерв по порядку: работает первый живой узел списка, при отказе группа спускается ниже и возвращается наверх, когда верхний снова отвечает."
        ],
        iface: "urltest.mode: fastest, balancer, failover",
        src: ["core:protocol/group/urltest_policy_lx.go", "core:protocol/group/urltest_hold_lx.go", "core:protocol/group/urltest_pool_lx.go", "core:protocol/group/urltest_ordered_lx.go"]
      },
      {
        id: "group.pick", title: "Выбор на соединение", lx: true,
        brief: "Узел выбирается в момент открытия каждого соединения.",
        what: [
          "Группа получает соединение целиком и выбирает узел сама, когда его открывает. Если узел не открыл соединение, группа делает одну вторую попытку на другом узле. Если она удалась, приложение отказа не видит."
        ],
        iface: "URLTest.DialContext",
        src: ["core:protocol/group/urltest.go#DialContext", "core:protocol/group/urltest_selected_lx.go#SelectsPerConnectionLx"]
      },
      {
        id: "group.interrupt", title: "Обрыв при смене узла",
        brief: "Группа помнит свои соединения и может закрыть их, когда выбор изменился.",
        what: [
          "Роутер прикрепляет соединение к каждой группе в цепочке. Когда группа меняет узел и в конфиге включено interrupt_exist_connections, она закрывает прикреплённые соединения, и приложения переподключаются уже через новый узел."
        ],
        iface: "OutboundGroup.AttachConnection",
        src: ["core:route/route.go#registerInterrupt"]
      },
      {
        id: "group.chain", title: "chain", lx: true,
        brief: "Многохоповый путь из существующих узлов и групп.",
        what: [
          "Выход chain строит путь через несколько серверов. На каждой позиции стоит узел или группа. При загрузке конфига ядро прописывает узлам каждой следующей позиции detour на предыдущую. Узлы не копируются, и группа на позиции выбирает как обычно."
        ],
        iface: "type: chain",
        src: ["core:protocol/chain/chain.go", "core:protocol/chain/hop.go"]
      }
    ]
  }
);
